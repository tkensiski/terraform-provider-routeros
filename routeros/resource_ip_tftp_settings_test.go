package routeros

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const testIpTftpSettingsAddress = "routeros_ip_tftp_settings.settings"

func TestAccIpTftpSettingsTest_basic(t *testing.T) {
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

resource "routeros_ip_tftp_settings" "settings" {
	max_block_size = 4096
}
`,
						Check: resource.TestCheckResourceAttr(testIpTftpSettingsAddress, "max_block_size", "4096"),
					},
					{
						ResourceName:      testIpTftpSettingsAddress,
						ImportState:       true,
						ImportStateId:     ".",
						ImportStateVerify: true,
					},
				},
			})
		})
	}
}
