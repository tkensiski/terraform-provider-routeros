package routeros

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var firewallResources = map[string]string{
	"routeros_ip_firewall_filter":   "/ip/firewall/filter",
	"routeros_ip_firewall_mangle":   "/ip/firewall/mangle",
	"routeros_ip_firewall_nat":      "/ip/firewall/nat",
	"routeros_ip_firewall_raw":      "/ip/firewall/raw",
	"routeros_ipv6_firewall_filter": "/ipv6/firewall/filter",
	"routeros_ipv6_firewall_mangle": "/ipv6/firewall/mangle",
	"routeros_ipv6_firewall_nat":    "/ipv6/firewall/nat",
}

// A matcher that is not in PropFirewallMatchers can be cleared on the router, and no plan shows it.
func TestFirewallMatchersAreSetUnsetFields(t *testing.T) {
	notMatchers := []string{
		"address_list", "address_list_timeout", KeyComment, "jump_target", "log_prefix", KeyPlaceBefore, "reject_with",
		"socks5_port", "socks5_server", "socksify_service",
	}

	for name := range firewallResources {
		s := Provider().ResourcesMap[name].Schema
		matchers := loadSkipFields(s[MetaSetUnsetFields].Default.(string))
		for field, attribute := range s {
			if reMetadataFields.MatchString(field) || !attribute.Optional || attribute.Type == schema.TypeBool ||
				strings.HasPrefix(field, "new_") || slices.Contains(notMatchers, field) {
				continue
			}
			if _, ok := matchers[field]; !ok {
				t.Errorf("%v: %v is not in PropFirewallMatchers", name, field)
			}
		}
	}
}

func TestAccFirewallMatchersTest_clearedOnTheRouter(t *testing.T) {
	for name, path := range firewallResources {
		chain := "forward"
		switch {
		case strings.HasSuffix(name, "_nat"):
			chain = "srcnat"
		case strings.HasSuffix(name, "_raw"):
			chain = "prerouting"
		}
		config := providerConfig + fmt.Sprintf(`
resource %q "rule" {
	action   = "accept"
	chain    = %q
	dst_port = "443"
	protocol = "tcp"
}
`, name, chain)

		for _, transport := range testNames {
			t.Run(name+"/"+transport, func(t *testing.T) {
				var rule MikrotikItem
				resource.Test(t, resource.TestCase{
					PreCheck: func() {
						testAccPreCheck(t)
						testSetTransportEnv(t, transport)
					},
					ProviderFactories: testAccProviderFactories,
					CheckDestroy:      testCheckResourceDestroy(path, name),
					Steps: []resource.TestStep{
						{
							Config: config,
							Check:  testCheckResourceExists(name+".rule", path, &rule),
						},
						{
							PreConfig: func() {
								id := &ItemId{Id, rule.GetID(Id)}
								if _, err := UpdateItem(id, path, MikrotikItem{"!dst-port": ""}, testAccProvider.Meta().(Client)); err != nil {
									t.Fatal(err)
								}
							},
							Config: config,
							ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction(name+".rule", plancheck.ResourceActionUpdate),
							}},
							Check: resource.ComposeTestCheckFunc(
								testCheckResourceExists(name+".rule", path, &rule),
								func(*terraform.State) error {
									if rule["dst-port"] != "443" {
										return fmt.Errorf("the router holds dst-port=%q, want 443", rule["dst-port"])
									}
									return nil
								},
							),
						},
					},
				})
			})
		}
	}
}
