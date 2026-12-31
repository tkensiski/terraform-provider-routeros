package routeros

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const (
	testIpv6NdSettings           = "routeros_ipv6_nd_settings.settings"
	testIpv6NdSettingsMinVersion = "7.23"
)

func TestIpv6NdSettings_ignoredOptionsValidation(t *testing.T) {
	r, ok := Provider().ResourcesMap["routeros_ipv6_nd_settings"]
	if !ok {
		t.Fatal("the provider has no resource routeros_ipv6_nd_settings")
	}

	option := r.Schema["router_advertisement_ignored_options"].Elem.(*schema.Schema)
	for value, valid := range map[string]bool{"dns": true, "mtu": true, "prefix": false, "": false} {
		if _, errs := option.ValidateFunc(value, "option"); (len(errs) == 0) != valid {
			t.Errorf("option %q: valid = %v, want %v", value, len(errs) == 0, valid)
		}
	}
}

func TestAccIpv6NdSettingsTest_basic(t *testing.T) {
	if !testCheckMinVersion(t, testIpv6NdSettingsMinVersion) {
		t.Skipf("Test skipped, the minimum required version is %v", testIpv6NdSettingsMinVersion)
	}

	for _, name := range testNames {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t)
					testSetTransportEnv(t, name)
				},
				ProviderFactories: testAccProviderFactories,
				Steps: []resource.TestStep{
					{
						Config: testAccIpv6NdSettingsConfig(`
  router_advertisement_ignored_options = ["dns", "mtu"]
  router_advertisement_route_distance  = 5`),
						Check: resource.ComposeTestCheckFunc(
							testResourcePrimaryInstanceId(testIpv6NdSettings),
							resource.TestCheckResourceAttr(testIpv6NdSettings, "router_advertisement_ignored_options.#", "2"),
							resource.TestCheckTypeSetElemAttr(testIpv6NdSettings, "router_advertisement_ignored_options.*", "dns"),
							resource.TestCheckTypeSetElemAttr(testIpv6NdSettings, "router_advertisement_ignored_options.*", "mtu"),
							resource.TestCheckResourceAttr(testIpv6NdSettings, "router_advertisement_route_distance", "5"),
						),
					},
					{
						Config: testAccIpv6NdSettingsConfig(`
  router_advertisement_ignored_options = ["mtu"]
  router_advertisement_route_distance  = 1`),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr(testIpv6NdSettings, "router_advertisement_ignored_options.#", "1"),
							resource.TestCheckTypeSetElemAttr(testIpv6NdSettings, "router_advertisement_ignored_options.*", "mtu"),
							resource.TestCheckResourceAttr(testIpv6NdSettings, "router_advertisement_route_distance", "1"),
						),
					},
					{
						// Without the argument, the router ignores no option, which is the RouterOS default.
						Config: testAccIpv6NdSettingsConfig(""),
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr(testIpv6NdSettings, "router_advertisement_ignored_options.#", "0"),
						),
					},
				},
			})
		})
	}
}

func testAccIpv6NdSettingsConfig(arguments string) string {
	return fmt.Sprintf(`%v

resource "routeros_ipv6_nd_settings" "settings" {%v
}
`, providerConfig, arguments)
}
