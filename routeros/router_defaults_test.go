package routeros

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// defaultsTestClient answers the two questions of router_defaults.go as RouterOS does.
type defaultsTestClient struct {
	parameters map[string][]string // Menu of the set command -> parameters.
	export     string
	asked      []string
	err        error
}

func (c *defaultsTestClient) GetExtraParams() *ExtraParams { return &ExtraParams{} }
func (c *defaultsTestClient) GetTransport() TransportType  { return TransportAPI }
func (c *defaultsTestClient) SendRequest(method crudMethod, url *URL, item MikrotikItem, result interface{}) error {
	c.asked = append(c.asked, url.Path)
	if c.err != nil {
		return c.err
	}
	if method != crudCommand {
		return errors.New("only commands are expected")
	}
	switch url.Path {
	case "/console/inspect":
		rows := []MikrotikItem{{"type": "self", "name": "set"}}
		for _, name := range c.parameters[item["path"]] {
			rows = append(rows, MikrotikItem{"type": "child", "name": name})
		}
		*result.(*[]MikrotikItem) = rows
	case "/execute":
		(*result.(*MikrotikItem))["ret"] = c.export
	default:
		return errors.New("unexpected path " + url.Path)
	}
	return nil
}

// planAttribute returns the value that Terraform plans for an attribute, and the error of the plan. A resource without a
// state is new.
func planAttribute(t *testing.T, client Client, resourceType, name string, state, config map[string]cty.Value) (cty.Value, string) {
	t.Helper()
	provider := NewProvider()
	provider.SetMeta(client)
	r := provider.ResourcesMap[resourceType]
	ty := r.CoreConfigSchema().ImpliedType()
	encode := func(attributes map[string]cty.Value) *tfprotov5.DynamicValue {
		value := cty.NullVal(ty)
		if attributes != nil {
			value = rawConfigFor(r, attributes)
		}
		raw, err := msgpack.Marshal(value, ty)
		if err != nil {
			t.Fatal(err)
		}
		return &tfprotov5.DynamicValue{MsgPack: raw}
	}

	// Terraform proposes the old value of a computed attribute that the configuration does not set.
	proposed := map[string]cty.Value{}
	for attribute, value := range state {
		if s, ok := r.Schema[attribute]; !ok || s.Computed {
			proposed[attribute] = value
		}
	}
	for attribute, value := range config {
		if !value.IsNull() {
			proposed[attribute] = value
		}
	}

	res, err := schema.NewGRPCProviderServer(provider).PlanResourceChange(context.Background(), &tfprotov5.PlanResourceChangeRequest{
		TypeName: resourceType, PriorState: encode(state), Config: encode(config), ProposedNewState: encode(proposed),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		return cty.NilVal, d.Summary + " " + d.Detail
	}
	planned, err := msgpack.Unmarshal(res.PlannedState.MsgPack, ty)
	if err != nil {
		t.Fatal(err)
	}
	return planned.GetAttr(name), ""
}

func TestPlanOfAttributeThatDependsOnTheRouter(t *testing.T) {
	services := func(names ...string) cty.Value {
		var values []cty.Value
		for _, name := range names {
			values = append(values, cty.StringVal(name))
		}
		return cty.SetVal(values)
	}
	const vlans = "# 2026-12-28 22:32:26 by RouterOS 7.24.8\r\n#\r\n" +
		"/interface vlan add comment=\"a l3-hw-offloading=yes\" interface=bridge name=vlan20 vlan-id=20\r\n"
	const offloadingIsOff = vlans + "/interface vlan add interface=bridge l3-hw-offloading=no name=vlan10 vlan-id=10\r\n"
	certificate := map[string]cty.Value{"name": cty.StringVal("ca"), "common_name": cty.StringVal("ca")}
	vlan := map[string]cty.Value{"name": cty.StringVal("vlan10"), "interface": cty.StringVal("bridge"), "vlan_id": cty.NumberIntVal(10)}
	notSet := cty.NullVal(cty.DynamicPseudoType)

	for _, tc := range []struct {
		desc, resourceType, attribute string
		base                          map[string]cty.Value
		supported                     bool
		export                        string
		state, config, want           cty.Value // The state notSet: the router does not return the attribute.
		err                           string
	}{
		{"removed, limited", "routeros_system_certificate", "trust_store", certificate, true, "", services("fetch", "www"), notSet, services("all"), ""},
		{"removed, has the default", "routeros_system_certificate", "trust_store", certificate, true, "", services("all"), notSet, services("all"), ""},
		{"not set, not supported", "routeros_system_certificate", "trust_store", certificate, false, "", notSet, notSet, notSet, ""},
		{"set", "routeros_system_certificate", "trust_store", certificate, true, "", services("all"), services("fetch"), services("fetch"), ""},
		{"set, not supported", "routeros_system_certificate", "trust_store", certificate, false, "", notSet, services("fetch"), notSet,
			"this router does not support trust_store"},

		{"removed, off", "routeros_interface_vlan", "l3_hw_offloading", vlan, true, offloadingIsOff, cty.False, notSet, cty.True, ""},
		{"removed, has the default", "routeros_interface_vlan", "l3_hw_offloading", vlan, true, vlans, cty.True, notSet, cty.True, ""},
		{"another VLAN is off", "routeros_interface_vlan", "l3_hw_offloading", vlan, true, offloadingIsOff, cty.True, notSet, cty.True, ""},
		{"RouterOS changes its default", "routeros_interface_vlan", "l3_hw_offloading", vlan, true,
			strings.ReplaceAll(offloadingIsOff, "l3-hw-offloading=no", "l3-hw-offloading=yes"), cty.True, notSet, cty.False, ""},
		{"not set, not supported", "routeros_interface_vlan", "l3_hw_offloading", vlan, false, vlans, notSet, notSet, notSet, ""},
		{"set", "routeros_interface_vlan", "l3_hw_offloading", vlan, true, vlans, cty.True, cty.False, cty.False, ""},
		{"set, not supported", "routeros_interface_vlan", "l3_hw_offloading", vlan, false, vlans, notSet, cty.False, notSet,
			"this router does not support l3_hw_offloading"},
		{"no export", "routeros_interface_vlan", "l3_hw_offloading", vlan, true, "not enough permissions", cty.True, notSet, notSet,
			"not enough permissions"},
	} {
		for _, isNew := range []bool{false, true} {
			if isNew && tc.config.RawEquals(notSet) {
				continue
			}
			name := tc.resourceType + "/" + tc.desc
			if isNew {
				name += ", new"
			}
			t.Run(name, func(t *testing.T) {
				client := &defaultsTestClient{parameters: map[string][]string{"certificate,set": {"trusted"}, "interface,vlan,set": {"mvrp"}}, export: tc.export}
				if tc.supported {
					menu := map[string]string{"trust_store": "certificate,set", "l3_hw_offloading": "interface,vlan,set"}[tc.attribute]
					client.parameters[menu] = append(client.parameters[menu], SnakeToKebab(tc.attribute))
				}
				ty := attributeType(t, tc.resourceType, tc.attribute)
				typed := func(value cty.Value) cty.Value {
					if value.RawEquals(notSet) {
						return cty.NullVal(ty)
					}
					return value
				}
				state, config := map[string]cty.Value{"id": cty.StringVal("*1")}, map[string]cty.Value{}
				for attribute, value := range tc.base {
					state[attribute], config[attribute] = value, value
				}
				state[tc.attribute], config[tc.attribute] = typed(tc.state), typed(tc.config)
				if isNew {
					state = nil
				}

				got, planErr := planAttribute(t, client, tc.resourceType, tc.attribute, state, config)
				if tc.err != "" {
					if !strings.Contains(planErr, tc.err) {
						t.Errorf("the plan reports %q, want an error with %q", planErr, tc.err)
					}
					return
				}
				if planErr != "" {
					t.Fatalf("the plan reports %q", planErr)
				}
				if !got.RawEquals(typed(tc.want)) {
					t.Errorf("the plan sets %s to %#v, want %#v", tc.attribute, got, tc.want)
				}
			})
		}
	}
}

func attributeType(t *testing.T, resourceType, attribute string) cty.Type {
	t.Helper()
	return Provider().ResourcesMap[resourceType].CoreConfigSchema().ImpliedType().AttributeType(attribute)
}

// The plan asks the router only if it needs an answer.
func TestPlanAsksTheRouterOnlyIfNecessary(t *testing.T) {
	vlan := map[string]cty.Value{"name": cty.StringVal("vlan10"), "interface": cty.StringVal("bridge"), "vlan_id": cty.NumberIntVal(10)}
	client := &defaultsTestClient{err: errors.New("no question is expected")}
	if _, err := planAttribute(t, client, "routeros_interface_vlan", "l3_hw_offloading", nil, vlan); err != "" {
		t.Errorf("new VLAN without the attribute: %s", err)
	}
	state := map[string]cty.Value{"id": cty.StringVal("*1")}
	for attribute, value := range vlan {
		state[attribute] = value
	}
	if _, err := planAttribute(t, client, "routeros_interface_vlan", "l3_hw_offloading", state, vlan); err != "" {
		t.Errorf("VLAN on a router that does not return the attribute: %s", err)
	}
	if len(client.asked) != 0 {
		t.Errorf("the plan asked for %v", client.asked)
	}
}

// Checks both questions on a real router. A bridge has a boolean that is on by default and one that is off by default.
func TestAccRouterDefaults(t *testing.T) {
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("Acceptance tests skipped unless env '%s' set", resource.EnvTfAcc)
	}

	for _, name := range testNames {
		t.Run(name, func(t *testing.T) {
			testAccPreCheck(t)
			testSetTransportEnv(t, name)
			provider := Provider()
			if diags := provider.Configure(context.Background(), terraform.NewResourceConfigRaw(map[string]interface{}{"insecure": true})); diags.HasError() {
				t.Fatalf("provider configuration: %v", diags)
			}
			client := provider.Meta().(Client)

			for parameter, want := range map[string]bool{"fast-forward": true, "no-such-parameter": false} {
				if got, err := routerSupports("/interface/bridge", parameter, client); err != nil || got != want {
					t.Errorf("the router supports %s: %t, want %t (%v)", parameter, got, want, err)
				}
			}

			created := MikrotikItem{}
			item := MikrotikItem{"name": "router-defaults-" + name, "fast-forward": "no", "igmp-snooping": "yes"}
			if err := client.SendRequest(crudCreate, &URL{Path: "/interface/bridge"}, item, &created); err != nil {
				t.Fatal(err)
			}
			id := created.GetID(Id)
			if id == "" {
				id = created["ret"]
			}
			t.Cleanup(func() {
				if err := DeleteItem(&ItemId{Id, id}, "/interface/bridge", client); err != nil {
					t.Error(err)
				}
			})
			for parameter, want := range map[string]string{"fast-forward": "no", "igmp-snooping": "yes"} {
				values, err := changedValues("/interface/bridge", parameter, client)
				if err != nil || !slices.Contains(values, want) {
					t.Errorf("values of %s that are not the default: %v, want %q (%v)", parameter, values, want, err)
				}
			}
			if values, err := changedValues("/interface/bridge", "auto-mac", client); err != nil || slices.Contains(values, "yes") {
				t.Errorf("auto-mac=yes is the default, and the router reports it as changed: %v (%v)", values, err)
			}
		})
	}
}
