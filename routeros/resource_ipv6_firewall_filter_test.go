package routeros

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const testIPv6FirewallFilterAddress = "routeros_ipv6_firewall_filter.rule"

func TestAccIPv6FirewallFilterTest_basic(t *testing.T) {
	for _, name := range testNames {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t)
					testSetTransportEnv(t, name)
				},
				ProviderFactories: testAccProviderFactories,
				CheckDestroy:      testCheckResourceDestroy("/ipv6/firewall/filter", "routeros_ipv6_firewall_filter"),
				Steps: []resource.TestStep{
					{
						Config: testAccIPv6FirewallFilterConfig(),
						Check: resource.ComposeTestCheckFunc(
							testResourcePrimaryInstanceId(testIPv6FirewallFilterAddress),
							resource.TestCheckResourceAttr(testIPv6FirewallFilterAddress, "action", "drop"),
						),
					},
				},
			})

		})
	}
}

// RouterOS accepts place-before only when it adds a rule, so an update of a
// rule that has place_before must not send it.
func TestAccIPv6FirewallFilterTest_updateWithPlaceBefore(t *testing.T) {
	for _, name := range testNames {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t)
					testSetTransportEnv(t, name)
				},
				ProviderFactories: testAccProviderFactories,
				CheckDestroy:      testCheckResourceDestroy("/ipv6/firewall/filter", "routeros_ipv6_firewall_filter"),
				Steps: []resource.TestStep{
					{
						Config: testAccIPv6FirewallFilterPlaceBeforeConfig("placed rule"),
						Check:  resource.TestCheckResourceAttr("routeros_ipv6_firewall_filter.placed", "comment", "placed rule"),
					},
					{
						Config: testAccIPv6FirewallFilterPlaceBeforeConfig("placed rule, updated"),
						Check:  resource.TestCheckResourceAttr("routeros_ipv6_firewall_filter.placed", "comment", "placed rule, updated"),
					},
				},
			})
		})
	}
}

func testAccIPv6FirewallFilterPlaceBeforeConfig(comment string) string {
	return providerConfig + fmt.Sprintf(`

resource "routeros_ipv6_firewall_filter" "anchor" {
	action      = "drop"
	chain       = "forward"
	comment     = "anchor rule"
	src_address = "2001:db8:a::/48"
}

resource "routeros_ipv6_firewall_filter" "placed" {
	action       = "drop"
	chain        = "forward"
	comment      = %q
	src_address  = "2001:db8:b::/48"
	place_before = routeros_ipv6_firewall_filter.anchor.id
}
`, comment)
}

func testAccIPv6FirewallFilterConfig() string {
	return providerConfig + `

resource "routeros_ipv6_firewall_filter" "rule" {
	// add action=drop chain=forward comment="" hop-limit= protocol=icmpv6
	action 		= "drop"
	chain   	= "forward"
	comment 	= "Check drop hop-limit=1 + ipv6 multicast"
	src_address = "ff00::/8"
	hop_limit	= "equal:1"
	protocol 	= "icmpv6"
  }

`
}
