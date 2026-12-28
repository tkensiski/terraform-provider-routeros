package routeros

import (
	"fmt"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// An update keeps the position of an item, and an item that stands in the wrong
// place shows in the plan and is moved back.
func TestAccPlaceBeforeTest_update(t *testing.T) {
	for _, tc := range []struct{ name, path, attributes, minVersion, maxVersion string }{
		{"routeros_interface_bridge_filter", "/interface/bridge/filter", `chain = "forward"`, "7.0", "8.0"},
		{"routeros_ip_firewall_filter", "/ip/firewall/filter", `chain = "forward"`, "7.0", "8.0"},
		{"routeros_ip_firewall_mangle", "/ip/firewall/mangle", `chain = "forward"`, "7.0", "8.0"},
		{"routeros_ip_firewall_nat", "/ip/firewall/nat", `chain = "srcnat"`, "7.0", "8.0"},
		{"routeros_ip_firewall_raw", "/ip/firewall/raw", `chain = "prerouting"`, "7.0", "8.0"},
		{"routeros_ipv6_firewall_filter", "/ipv6/firewall/filter", `chain = "forward"`, "7.0", "8.0"},
		{"routeros_ipv6_firewall_mangle", "/ipv6/firewall/mangle", `chain = "forward"`, "7.0", "8.0"},
		{"routeros_ipv6_firewall_nat", "/ipv6/firewall/nat", `chain = "srcnat"`, "7.0", "8.0"},
		{"routeros_wifi_access_list", "/interface/wifi/access-list", "", "7.13", "8.0"},
		{"routeros_capsman_access_list", "/caps-man/access-list", "", "7.0", testCapsManChannelMaxVersion},
	} {
		if !testCheckMinVersion(t, tc.minVersion) || !testCheckMaxVersion(t, tc.maxVersion) {
			t.Logf("%v skipped, it needs RouterOS %v to %v", tc.name, tc.minVersion, tc.maxVersion)
			continue
		}

		config := func(comment string) string {
			return providerConfig + fmt.Sprintf(`
resource %[1]q "anchor" {
	action  = "accept"
	comment = "anchor"
	%[2]v
}

resource %[1]q "placed" {
	action       = "accept"
	comment      = %[3]q
	place_before = %[1]v.anchor.id
	%[2]v
}
`, tc.name, tc.attributes, comment)
		}

		testPlaceBefore(t, tc.name, tc.path, []resource.TestStep{
			{
				Config: config("created"),
				Check:  testCheckOrder(tc.path, "created", "anchor"),
			},
			{
				Config: config("updated"),
				Check:  testCheckOrder(tc.path, "updated", "anchor"),
			},
			{
				PreConfig: func() { testMoveBefore(t, tc.path, "anchor", "updated") },
				Config:    config("updated"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(tc.name+".placed", plancheck.ResourceActionUpdate),
				}},
				Check: testCheckOrder(tc.path, "updated", "anchor"),
			},
		})
	}
}

// Rules can name each other. One apply must put all of them in place, also when
// only one of them stands after the rule that it names.
func TestAccPlaceBeforeTest_chain(t *testing.T) {
	const rule, path = "routeros_ip_firewall_filter", "/ip/firewall/filter"
	config := func(firstBefore string) string {
		return providerConfig + fmt.Sprintf(`
resource "routeros_ip_firewall_filter" "last" {
	action  = "accept"
	chain   = "forward"
	comment = "last"
}

resource "routeros_ip_firewall_filter" "middle" {
	action       = "accept"
	chain        = "forward"
	comment      = "middle"
	place_before = routeros_ip_firewall_filter.last.id
}

resource "routeros_ip_firewall_filter" "first" {
	action       = "accept"
	chain        = "forward"
	comment      = "first"
	place_before = routeros_ip_firewall_filter.%v.id
}
`, firstBefore)
	}
	planUpdates := func(names ...string) resource.ConfigPlanChecks {
		checks := resource.ConfigPlanChecks{}
		for _, name := range []string{"first", "middle", "last"} {
			action := plancheck.ResourceActionNoop
			if slices.Contains(names, name) {
				action = plancheck.ResourceActionUpdate
			}
			checks.PreApply = append(checks.PreApply, plancheck.ExpectResourceAction(rule+"."+name, action))
		}
		return checks
	}

	testPlaceBefore(t, rule, path, []resource.TestStep{
		{
			Config: config("middle"),
			Check:  testCheckOrder(path, "first", "middle", "last"),
		},
		{
			PreConfig:        func() { testMoveBefore(t, path, "last", "first") },
			Config:           config("middle"),
			ConfigPlanChecks: planUpdates("first", "middle"),
			Check:            testCheckOrder(path, "first", "middle", "last"),
		},
		{
			Config:           config("last"),
			ConfigPlanChecks: planUpdates("first"),
			Check:            testCheckOrder(path, "middle", "first", "last"),
		},
	})
}

// Terraform creates and updates rules at the same time. RouterOS adds a rule
// without place-before at the end of the chain and reports no error.
func TestAccPlaceBeforeTest_createDuringUpdates(t *testing.T) {
	const rules, path = 20, "/ip/firewall/filter"
	config := func(comment string, created int) string {
		return providerConfig + fmt.Sprintf(`
resource "routeros_ip_firewall_filter" "anchor" {
	action  = "accept"
	chain   = "forward"
	comment = "anchor"
}

resource "routeros_ip_firewall_filter" "updated" {
	count   = %d
	action  = "accept"
	chain   = "forward"
	comment = %q
}

resource "routeros_ip_firewall_filter" "created" {
	count        = %d
	action       = "accept"
	chain        = "forward"
	comment      = "created"
	place_before = routeros_ip_firewall_filter.anchor.id
}
`, rules, comment, created)
	}

	testPlaceBefore(t, "routeros_ip_firewall_filter", path, []resource.TestStep{
		{
			Config: config("first", 0),
		},
		{
			Config: config("second", rules),
			Check:  testCheckOrder(path, append(slices.Repeat([]string{"created"}, rules), "anchor")...),
		},
	})
}

func testPlaceBefore(t *testing.T, resourceType, path string, steps []resource.TestStep) {
	for _, name := range testNames {
		t.Run(resourceType+"/"+name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t)
					testSetTransportEnv(t, name)
				},
				ProviderFactories: testAccProviderFactories,
				CheckDestroy:      testCheckResourceDestroy(path, resourceType),
				Steps:             steps,
			})
		})
	}
}

// testCheckOrder checks that the router lists the items with these comments in
// this order. It ignores items with other comments.
func testCheckOrder(path string, comments ...string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		items, err := ReadItems(nil, path, testAccProvider.Meta().(Client))
		if err != nil {
			return err
		}

		var listed []string
		for _, item := range *items {
			if slices.Contains(comments, item[KeyComment]) {
				listed = append(listed, item[KeyComment])
			}
		}
		if !slices.Equal(listed, comments) {
			return fmt.Errorf("%v: the order is %v, want %v", path, listed, comments)
		}
		return nil
	}
}

// testMoveBefore moves an item on the router, as an administrator does.
func testMoveBefore(t *testing.T, path, comment, destination string) {
	client := testAccProvider.Meta().(Client)
	items, err := ReadItems(nil, path, client)
	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]string{}
	for _, item := range *items {
		ids[item[KeyComment]] = item.GetID(Id)
	}
	if err := MoveItem(ids[comment], ids[destination], path, client); err != nil {
		t.Fatal(err)
	}
}
