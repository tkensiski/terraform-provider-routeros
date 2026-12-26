package routeros

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const testBgpInstanceMinVersion = "7.20"
const testRoutingBgpInstance = "routeros_routing_bgp_instance.test"

func TestAccRoutingBgpInstanceTest_basic(t *testing.T) {
	if !testCheckMinVersion(t, testBgpInstanceMinVersion) {
		t.Logf("Test skipped, the minimum required version is %v", testBgpInstanceMinVersion)
		return
	}

	t.Parallel()
	for _, name := range testNames {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t)
					testSetTransportEnv(t, name)
				},
				ProviderFactories: testAccProviderFactories,
				CheckDestroy:      testCheckResourceDestroy("/routing/bgp/instance", "routeros_routing_bgp_instance"),
				Steps: []resource.TestStep{
					{
						Config: testAccRoutingBgpInstanceConfig(),
						Check: resource.ComposeTestCheckFunc(
							testResourcePrimaryInstanceId(testRoutingBgpInstance),
							resource.TestCheckResourceAttr(testRoutingBgpInstance, "as", "65000"),
							resource.TestCheckResourceAttr(testRoutingBgpInstance, "name", "bgp-instance-1"),
						),
					},
				},
			})

		})
	}
}

func TestRoutingBgpInstance_multipathValidation(t *testing.T) {
	r := ResourceRoutingBgpInstance()

	// HCL gives a number to a string attribute as its decimal text.
	for value, wantError := range map[string]bool{"3": false, "1": false, "0": true, "yes": true, "true": true, "-1": true} {
		diags := r.Validate(terraform.NewResourceConfigRaw(map[string]interface{}{"name": "bgp-instance-1", "multipath": value}))
		if diags.HasError() != wantError {
			t.Errorf("validation of multipath = %s: error %t, want %t (%v)", value, diags.HasError(), wantError, diags)
		}
	}
}

// RouterOS installs one path for an instance without multipath, and no path for
// an instance with multipath=0. So the plan of a configuration without multipath
// shows no change for the first and a change for the second.
func TestRoutingBgpInstance_multipathZeroIsNotUnset(t *testing.T) {
	setTestRouterOSVersion(t, "7.23.7")
	r := ResourceRoutingBgpInstance()
	config := map[string]cty.Value{KeyName: cty.StringVal("bgp-instance-1")}

	for name, tc := range map[string]struct {
		row        MikrotikItem
		wantChange bool
	}{
		"unset": {row: MikrotikItem{".id": "*1", "name": "bgp-instance-1"}},
		"zero":  {row: MikrotikItem{".id": "*1", "name": "bgp-instance-1", "multipath": "0"}, wantChange: true},
		"three": {row: MikrotikItem{".id": "*1", "name": "bgp-instance-1", "multipath": "3"}, wantChange: true},
	} {
		t.Run(name, func(t *testing.T) {
			d := r.TestResourceData()
			if diags := MikrotikResourceDataToTerraform(tc.row, r.Schema, d); len(diags) != 0 {
				t.Fatalf("read of the row: %v", diags)
			}
			if got := d.Get("multipath"); got != tc.row["multipath"] {
				t.Errorf("multipath reads as %#v, want %q", got, tc.row["multipath"])
			}

			d.SetId("*1")
			state := d.State()
			state.RawConfig = rawConfigFor(r, config)
			diff, err := schema.InternalMap(r.Schema).Diff(context.Background(), state,
				terraform.NewResourceConfigRaw(map[string]interface{}{"name": "bgp-instance-1"}), nil, nil, true)
			if err != nil {
				t.Fatalf("plan: %v", err)
			}
			changed := diff != nil && diff.Attributes["multipath"] != nil
			if changed != tc.wantChange {
				t.Errorf("the plan changes multipath: %t, want %t", changed, tc.wantChange)
			}
		})
	}
}

// An update that removes multipath unsets it. It must not send 0.
func TestRoutingBgpInstance_multipathUpdate(t *testing.T) {
	setTestRouterOSVersion(t, "7.23.7")
	r := ResourceRoutingBgpInstance()

	cases := map[string]struct {
		config  map[string]cty.Value
		changed map[string]*terraform.ResourceAttrDiff
		state   map[string]string
		want    MikrotikItem
	}{
		"removed": {
			config:  map[string]cty.Value{KeyName: cty.StringVal("bgp-instance-1")},
			changed: map[string]*terraform.ResourceAttrDiff{"multipath": {Old: "3", NewRemoved: true}},
			state:   map[string]string{KeyName: "bgp-instance-1", "multipath": "3"},
			want:    MikrotikItem{"name": "bgp-instance-1", "!multipath": ""},
		},
		"set": {
			config:  map[string]cty.Value{KeyName: cty.StringVal("bgp-instance-1"), "multipath": cty.StringVal("3")},
			changed: map[string]*terraform.ResourceAttrDiff{"multipath": {New: "3"}},
			state:   map[string]string{KeyName: "bgp-instance-1"},
			want:    MikrotikItem{"name": "bgp-instance-1", "multipath": "3"},
		},
		"changed": {
			config:  map[string]cty.Value{KeyName: cty.StringVal("bgp-instance-1"), "multipath": cty.StringVal("2")},
			changed: map[string]*terraform.ResourceAttrDiff{"multipath": {Old: "3", New: "2"}},
			state:   map[string]string{KeyName: "bgp-instance-1", "multipath": "3"},
			want:    MikrotikItem{"name": "bgp-instance-1", "multipath": "2"},
		},
		"another attribute changed, multipath not set": {
			config:  map[string]cty.Value{KeyName: cty.StringVal("bgp-instance-1"), "as": cty.StringVal("65001")},
			changed: map[string]*terraform.ResourceAttrDiff{"as": {Old: "65000", New: "65001"}},
			state:   map[string]string{KeyName: "bgp-instance-1", "as": "65000"},
			want:    MikrotikItem{"name": "bgp-instance-1", "as": "65001"},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d, err := schema.InternalMap(r.Schema).Data(
				&terraform.InstanceState{ID: "*1", Attributes: tc.state},
				&terraform.InstanceDiff{Attributes: tc.changed, RawConfig: rawConfigFor(r, tc.config)},
			)
			if err != nil {
				t.Fatalf("resource data: %v", err)
			}

			got, _ := TerraformResourceDataToMikrotik(r.Schema, d)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("the update sends %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRoutingBgpInstance_upgradeV0(t *testing.T) {
	kept := map[string]interface{}{"id": "*1", "name": "bgp-instance-1", "as": "65000", "disabled": false}
	cases := map[string]map[string]interface{}{
		"false":  {"multipath": false},
		"true":   {"multipath": true},
		"null":   {"multipath": nil},
		"absent": {},
	}

	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			state := maps.Clone(kept)
			maps.Copy(state, extra)

			got, err := stateMigrationBgpInstanceMultipath(context.Background(), state, nil)
			if err != nil {
				t.Fatalf("upgrade: %v", err)
			}
			if value, ok := got["multipath"].(bool); ok {
				t.Fatalf("the upgraded state still holds the boolean multipath = %t", value)
			}
			// The SDK decodes the upgraded state against the current schema.
			if _, err := schema.JSONMapToStateValue(got, ResourceRoutingBgpInstance().CoreConfigSchema()); err != nil {
				t.Errorf("the upgraded state does not load: %v", err)
			}
			delete(got, "multipath")
			if !reflect.DeepEqual(got, kept) {
				t.Errorf("the other keys are %#v, want %#v", got, kept)
			}
		})
	}
}

func TestRoutingBgpInstance_upgradeV0Type(t *testing.T) {
	r := ResourceRoutingBgpInstance()

	if r.SchemaVersion != 1 {
		t.Errorf("SchemaVersion is %d, want 1", r.SchemaVersion)
	}
	if len(r.StateUpgraders) != 1 || r.StateUpgraders[0].Version != 0 {
		t.Fatalf("want one state upgrader, for version 0, have %d", len(r.StateUpgraders))
	}

	v0 := r.StateUpgraders[0].Type
	current := r.CoreConfigSchema().ImpliedType()
	if got := v0.AttributeType("multipath"); !got.Equals(cty.Bool) {
		t.Errorf("version 0 multipath is %s, want bool", got.FriendlyName())
	}
	if got := current.AttributeType("multipath"); !got.Equals(cty.String) {
		t.Errorf("version 1 multipath is %s, want string", got.FriendlyName())
	}
	for name := range current.AttributeTypes() {
		if !v0.HasAttribute(name) {
			t.Errorf("the version 0 type has no attribute %q", name)
		}
	}

	got, err := r.StateUpgraders[0].Upgrade(context.Background(), map[string]interface{}{"multipath": true}, nil)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if _, ok := got["multipath"]; ok {
		t.Errorf("the upgrader of the resource keeps multipath = %#v", got["multipath"])
	}
}

func testAccRoutingBgpInstanceConfig() string {
	return fmt.Sprintf(`%v

resource "routeros_routing_bgp_instance" "test" {
  as   = "65000"
  name = "bgp-instance-1"
}
`, providerConfig)
}
