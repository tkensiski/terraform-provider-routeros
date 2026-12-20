package routeros

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const testIpServiceAddress = "routeros_ip_service.telnet"
const testIpServiceApiSslAddress = "routeros_ip_service.api_ssl"

func TestAccIpServiceTest_basic(t *testing.T) {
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
						Config: testAccIpServiceConfig(),
						Check: resource.ComposeTestCheckFunc(
							testResourcePrimaryInstanceId(testIpServiceAddress),
							resource.TestCheckResourceAttr(testIpServiceAddress, "name", "telnet"),
							resource.TestCheckResourceAttr(testIpServiceAddress, "numbers", "telnet"),
							resource.TestCheckResourceAttr(testIpServiceApiSslAddress, "numbers", "api-ssl"),
						),
					},
					{
						ResourceName:      testIpServiceAddress,
						ImportState:       true,
						ImportStateId:     "telnet",
						ImportStateVerify: true,
					},
					// The API subtest connects to api-ssl. RouterOS 7.20 and later list a dynamic api-ssl row for
					// that connection, so the import by name also finds that row.
					{
						ResourceName:      testIpServiceApiSslAddress,
						ImportState:       true,
						ImportStateId:     "api-ssl",
						ImportStateVerify: true,
					},
				},
			})
		})
	}
}

func testAccIpServiceConfig() string {
	return providerConfig + `

resource "routeros_ip_service" "telnet" {
	numbers  = "telnet"
	disabled = true
	port     = 23
}

resource "routeros_ip_service" "api_ssl" {
	numbers = "api-ssl"
	port    = 8729
}
`
}
