package routeros

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const testInterfaceWirelessCapAddress = "routeros_interface_wireless_cap.settings"

func TestAccInterfaceWirelessCapTest_basic(t *testing.T) {
	if !testCheckMaxVersion(t, testCapsManChannelMaxVersion) {
		t.Logf("Test skipped, the maximum supported version is %v", testCapsManChannelMaxVersion)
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
				Steps: []resource.TestStep{
					{
						Config: providerConfig + `

resource "routeros_interface_wireless_cap" "settings" {
	caps_man_names = ["capsman"]
	enabled        = false
}
`,
						Check: resource.TestCheckResourceAttr(testInterfaceWirelessCapAddress, "caps_man_names.0", "capsman"),
					},
					{
						ResourceName:      testInterfaceWirelessCapAddress,
						ImportState:       true,
						ImportStateId:     ".",
						ImportStateVerify: true,
					},
				},
			})
		})
	}
}
