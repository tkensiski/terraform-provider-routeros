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

// bgpInstanceData is the data of an instance whose configuration sets the name
// and, when multipath is not nil, multipath. The serializer reads the raw
// configuration of each attribute, so the state carries one.
func bgpInstanceData(t *testing.T, r *schema.Resource, multipath *int) *schema.ResourceData {
	t.Helper()
	config := map[string]cty.Value{}
	for name, attrType := range r.CoreConfigSchema().ImpliedType().AttributeTypes() {
		config[name] = cty.NullVal(attrType)
	}
	config[KeyName] = cty.StringVal("bgp-instance-1")
	if multipath != nil {
		config["multipath"] = cty.NumberIntVal(int64(*multipath))
	}
	d := r.Data(&terraform.InstanceState{
		ID:         "*1",
		Attributes: map[string]string{"id": "*1", KeyName: "bgp-instance-1"},
		RawConfig:  cty.ObjectVal(config),
	})
	if multipath != nil {
		if err := d.Set("multipath", *multipath); err != nil {
			t.Errorf("multipath does not take the number %d: %v", *multipath, err)
		}
	}
	return d
}

func TestRoutingBgpInstance_multipathSerializesAsNumber(t *testing.T) {
	useRouterOSVersion(t)
	r := ResourceRoutingBgpInstance()

	three := 3
	item, _ := TerraformResourceDataToMikrotik(r.Schema, bgpInstanceData(t, r, &three))
	if got := item["multipath"]; got != "3" {
		t.Errorf(`multipath = 3 is sent as %q, want "3"`, got)
	}

	item, _ = TerraformResourceDataToMikrotik(r.Schema, bgpInstanceData(t, r, nil))
	if got, ok := item["multipath"]; ok {
		t.Errorf("an instance that does not set multipath sends %q, want no key", got)
	}
	if got := item["name"]; got != "bgp-instance-1" {
		t.Errorf("name is sent as %q, so the item of the unset case is not complete", got)
	}

	for value, wantError := range map[int]bool{3: false, 1: false, 0: true} {
		config := map[string]interface{}{"name": "bgp-instance-1", "multipath": value}
		diags := r.Validate(terraform.NewResourceConfigRaw(config))
		if diags.HasError() != wantError {
			t.Errorf("validation of multipath = %d: error %t, want %t (%v)", value, diags.HasError(), wantError, diags)
		}
	}
}

func TestRoutingBgpInstance_multipathReadsNumber(t *testing.T) {
	useRouterOSVersion(t)
	r := ResourceRoutingBgpInstance()
	d := r.TestResourceData()

	item := MikrotikItem{".id": "*1", "name": "bgp-instance-1", "multipath": "3"}
	if diags := MikrotikResourceDataToTerraform(item, r.Schema, d); diags.HasError() {
		t.Fatalf("read of the device item: %v", diags)
	}

	if got := d.Get("multipath"); got != 3 {
		t.Errorf("a device value of 3 reads as %#v, want 3", got)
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
	if got := current.AttributeType("multipath"); !got.Equals(cty.Number) {
		t.Errorf("version 1 multipath is %s, want number", got.FriendlyName())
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
