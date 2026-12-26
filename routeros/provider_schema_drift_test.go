package routeros

import (
	"context"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// A change that somebody makes on the router must show in the plan, also for an
// attribute that the configuration does not set. Each case holds a value of the
// router that is not the default.
func TestPlanShowsAChangeOfAnUnsetAttribute(t *testing.T) {
	setTestRouterOSVersion(t, "7.23.7")

	for name, tc := range map[string]struct {
		resource  *schema.Resource
		config    map[string]cty.Value
		attribute string
		changed   string
		standard  string
	}{
		"bridge ingress_filtering": {ResourceInterfaceBridge(), map[string]cty.Value{"name": cty.StringVal("b")}, "ingress_filtering", "false", "true"},
		"bridge pvid":              {ResourceInterfaceBridge(), map[string]cty.Value{"name": cty.StringVal("b")}, "pvid", "20", "1"},
		"bridge vlan_filtering":    {ResourceInterfaceBridge(), map[string]cty.Value{"name": cty.StringVal("b")}, "vlan_filtering", "true", "false"},
		"bridge filter log":        {ResourceInterfaceBridgeFilter(), map[string]cty.Value{"action": cty.StringVal("accept"), "chain": cty.StringVal("input")}, "log", "true", "false"},
		"bridge port frame_types":  {ResourceInterfaceBridgePort(), map[string]cty.Value{"bridge": cty.StringVal("b"), "interface": cty.StringVal("ether1")}, "frame_types", "admit-only-vlan-tagged", "admit-all"},
		"ip filter log":            {ResourceIPFirewallFilter(), map[string]cty.Value{"action": cty.StringVal("accept"), "chain": cty.StringVal("input")}, "log", "true", "false"},
		"ip nat log":               {ResourceIPFirewallNat(), map[string]cty.Value{"action": cty.StringVal("accept"), "chain": cty.StringVal("srcnat")}, "log", "true", "false"},
		"ip raw log":               {ResourceIPFirewallRaw(), map[string]cty.Value{"action": cty.StringVal("accept"), "chain": cty.StringVal("prerouting")}, "log", "true", "false"},
		"ipv6 nat log":             {ResourceIPv6FirewallNat(), map[string]cty.Value{"action": cty.StringVal("accept"), "chain": cty.StringVal("srcnat")}, "log", "true", "false"},
	} {
		t.Run(name, func(t *testing.T) {
			if !plansChange(t, tc.resource, tc.config, tc.attribute, tc.changed) {
				t.Errorf("the router holds %s = %s, and the plan shows no change", tc.attribute, tc.changed)
			}
			if plansChange(t, tc.resource, tc.config, tc.attribute, tc.standard) {
				t.Errorf("the router holds the default %s = %s, and the plan shows a change", tc.attribute, tc.standard)
			}
		})
	}
}

func TestPlanShowsAnAddedMdnsRepeatInterface(t *testing.T) {
	setTestRouterOSVersion(t, "7.23.7")
	r := ResourceDns()

	d := r.TestResourceData()
	d.SetId("ip.dns")
	if err := d.Set("mdns_repeat_ifaces", []interface{}{"vlan10"}); err != nil {
		t.Fatal(err)
	}
	state := d.State()
	state.RawConfig = rawConfigFor(r, nil)

	diff, err := schema.InternalMap(r.Schema).Diff(context.Background(), state, terraform.NewResourceConfigRaw(nil), nil, nil, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if diff == nil || diff.Attributes["mdns_repeat_ifaces.#"] == nil {
		t.Error("the router repeats mDNS on vlan10, the configuration does not, and the plan shows no change")
	}
}

// plansChange plans a resource whose state holds value for an attribute that the
// configuration does not set, and reports if the plan changes the attribute.
func plansChange(t *testing.T, r *schema.Resource, config map[string]cty.Value, attribute, value string) bool {
	t.Helper()
	attributes := map[string]string{attribute: value}
	raw := map[string]interface{}{}
	for name, v := range config {
		attributes[name] = v.AsString()
		raw[name] = v.AsString()
	}

	state := &terraform.InstanceState{ID: "*1", Attributes: attributes, RawConfig: rawConfigFor(r, config)}
	diff, err := schema.InternalMap(r.Schema).Diff(context.Background(), state, terraform.NewResourceConfigRaw(raw), nil, nil, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if diff == nil {
		return false
	}
	_, ok := diff.Attributes[attribute]
	return ok
}
