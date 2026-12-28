package routeros

import (
	"regexp"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestInterfaceVlan_l3HwOffloadingIsRead(t *testing.T) {
	setTestRouterOSVersion(t, "7.24.8")

	for value, want := range map[string]bool{"true": true, "false": false} {
		t.Run(value, func(t *testing.T) {
			r := ResourceInterfaceVlan()
			d := r.TestResourceData()

			diags := MikrotikResourceDataToTerraform(MikrotikItem{".id": "*1", "name": "vlan10", "l3-hw-offloading": value}, r.Schema, d)
			for _, diag := range diags {
				t.Errorf("the read of a VLAN reports %q", diag.Summary)
			}
			if got := d.Get("l3_hw_offloading"); got != want {
				t.Errorf("l3_hw_offloading reads as %#v, want %t", got, want)
			}
		})
	}
}

func TestInterfaceVlan_l3HwOffloadingIsSent(t *testing.T) {
	setTestRouterOSVersion(t, "7.24.8")

	for name, tc := range map[string]struct {
		old, new string
		config   cty.Value
		want     string
	}{
		"on":  {old: "false", new: "true", config: cty.True, want: "yes"},
		"off": {old: "true", new: "false", config: cty.False, want: "no"},
	} {
		t.Run(name, func(t *testing.T) {
			r := ResourceInterfaceVlan()
			d, err := schema.InternalMap(r.Schema).Data(
				&terraform.InstanceState{ID: "*1", Attributes: map[string]string{"name": "vlan10", "l3_hw_offloading": tc.old}},
				&terraform.InstanceDiff{
					Attributes: map[string]*terraform.ResourceAttrDiff{"l3_hw_offloading": {Old: tc.old, New: tc.new}},
					RawConfig:  rawConfigFor(r, map[string]cty.Value{"name": cty.StringVal("vlan10"), "l3_hw_offloading": tc.config}),
				},
			)
			if err != nil {
				t.Fatalf("resource data: %v", err)
			}

			item, _ := TerraformResourceDataToMikrotik(r.Schema, d)
			if got := item["l3-hw-offloading"]; got != tc.want {
				t.Errorf("l3-hw-offloading is sent as %q, want %q", got, tc.want)
			}
		})
	}
}

// A CHR has no L3 hardware offloading and rejects the parameter, so a create or an update that sends it fails.
func TestAccInterfaceVlanTest_noL3HwOffloading(t *testing.T) {
	const address = "routeros_interface_vlan.no_l3hw"
	config := func(comment, offloading string) string {
		return providerConfig + `
resource "routeros_interface_vlan" "no_l3hw" {
	name      = "VLAN_901_TEST"
	vlan_id   = 901
	disabled  = true
	interface = "bridge"
	comment   = "` + comment + `"
	` + offloading + `
}
`
	}
	notSupported := regexp.MustCompile("does not support l3_hw_offloading")

	for _, name := range testNames {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t)
					testSetTransportEnv(t, name)
				},
				ProviderFactories: testAccProviderFactories,
				CheckDestroy:      testCheckResourceDestroy("/interface/vlan", "routeros_interface_vlan"),
				Steps: []resource.TestStep{
					{Config: config("created", "l3_hw_offloading = true"), PlanOnly: true, ExpectError: notSupported},
					{Config: config("created", ""), Check: resource.TestCheckResourceAttr(address, "comment", "created")},
					{Config: config("updated", ""), Check: resource.TestCheckResourceAttr(address, "comment", "updated")},
					{Config: config("updated", "l3_hw_offloading = false"), PlanOnly: true, ExpectError: notSupported},
				},
			})
		})
	}
}
