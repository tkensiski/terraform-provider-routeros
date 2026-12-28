package routeros

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

const testBgpInstanceMinVersion = "7.20"
const testBgpInstanceMultipathMinVersion = "7.22"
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

func TestAccRoutingBgpInstanceTest_multipath(t *testing.T) {
	if !testCheckMinVersion(t, testBgpInstanceMultipathMinVersion) {
		t.Logf("Test skipped, the minimum required version is %v", testBgpInstanceMultipathMinVersion)
		return
	}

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
						Config: testAccRoutingBgpInstanceMultipathConfig("multipath = 3"),
						Check:  resource.TestCheckResourceAttr(testRoutingBgpInstance, "multipath", "3"),
					},
					{
						ResourceName:      testRoutingBgpInstance,
						ImportState:       true,
						ImportStateVerify: true,
					},
					{
						PreConfig: func() { testUnsetBgpInstanceMultipath(t) },
						Config:    testAccRoutingBgpInstanceMultipathConfig("multipath = 3"),
						ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(testRoutingBgpInstance, plancheck.ResourceActionUpdate),
						}},
					},
					// The plan after this step is empty only if RouterOS returns no multipath.
					{
						Config: testAccRoutingBgpInstanceMultipathConfig(""),
						Check:  resource.TestCheckResourceAttr(testRoutingBgpInstance, "multipath", ""),
					},
				},
			})
		})
	}
}

// testUnsetBgpInstanceMultipath removes multipath on the router, as an administrator does.
func testUnsetBgpInstanceMultipath(t *testing.T) {
	const path = "/routing/bgp/instance"
	client := testAccProvider.Meta().(Client)

	items, err := ReadItemsFiltered([]string{"name=bgp-instance-multipath"}, path, client)
	if err != nil || len(*items) != 1 {
		t.Fatalf("read of the instance: %v, %v", items, err)
	}
	if _, err := UpdateItem(&ItemId{Id, (*items)[0].GetID(Id)}, path, MikrotikItem{"!multipath": ""}, client); err != nil {
		t.Fatal(err)
	}
}

func TestRoutingBgpInstance_multipathValidation(t *testing.T) {
	// Terraform gives a number or a boolean to a string attribute as text.
	for value, wantError := range map[string]bool{"1": false, "3": false, "0": true, "true": true} {
		config := terraform.NewResourceConfigRaw(map[string]interface{}{KeyName: "bgp1", "multipath": value})
		if diags := ResourceRoutingBgpInstance().Validate(config); diags.HasError() != wantError {
			t.Errorf("multipath = %v: error %t, want %t", value, diags.HasError(), wantError)
		}
	}
}

// RouterOS installs one path for an instance without multipath, and no path for
// an instance with multipath=0. So only the second one shows in a plan.
func TestRoutingBgpInstance_multipathZeroIsNotUnset(t *testing.T) {
	setTestRouterOSVersion(t, "7.25")
	r := ResourceRoutingBgpInstance()

	for name, item := range map[string]MikrotikItem{
		"unset": {"name": "bgp1"},
		"zero":  {"name": "bgp1", "multipath": "0"},
	} {
		t.Run(name, func(t *testing.T) {
			d := r.TestResourceData()
			d.SetId("*1")
			if diags := MikrotikResourceDataToTerraform(item, r.Schema, d); len(diags) != 0 {
				t.Fatalf("read: %v", diags)
			}

			diff, err := r.SimpleDiff(context.Background(), d.State(), terraform.NewResourceConfigRaw(map[string]interface{}{KeyName: "bgp1"}), nil)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := diff != nil && diff.Attributes["multipath"] != nil, name == "zero"; got != want {
				t.Errorf("the plan changes multipath: %t, want %t", got, want)
			}
		})
	}
}

func TestRoutingBgpInstance_multipathRemovalUnsetsIt(t *testing.T) {
	setTestRouterOSVersion(t, "7.25")
	r := ResourceRoutingBgpInstance()

	d, err := schema.InternalMap(r.Schema).Data(
		&terraform.InstanceState{ID: "*1", Attributes: map[string]string{KeyName: "bgp1", "multipath": "3"}},
		&terraform.InstanceDiff{
			Attributes: map[string]*terraform.ResourceAttrDiff{"multipath": {Old: "3", NewRemoved: true}},
			RawConfig:  rawConfigFor(r, map[string]cty.Value{KeyName: cty.StringVal("bgp1")}),
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	got, _ := TerraformResourceDataToMikrotik(r.Schema, d)
	if want := (MikrotikItem{"name": "bgp1", "!multipath": ""}); !reflect.DeepEqual(got, want) {
		t.Errorf("the update sends %v, want %v", got, want)
	}
}

func TestRoutingBgpInstance_upgradeV0RemovesBooleanMultipath(t *testing.T) {
	state := map[string]interface{}{"id": "*1", "name": "bgp1", "multipath": true}

	got, err := ResourceRoutingBgpInstance().StateUpgraders[0].Upgrade(context.Background(), state, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := (map[string]interface{}{"id": "*1", "name": "bgp1"}); !reflect.DeepEqual(got, want) {
		t.Errorf("the upgraded state is %v, want %v", got, want)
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

func testAccRoutingBgpInstanceMultipathConfig(multipath string) string {
	return fmt.Sprintf(`%v

resource "routeros_routing_bgp_instance" "test" {
  as   = "65000"
  name = "bgp-instance-multipath"
  %v
}
`, providerConfig, multipath)
}
