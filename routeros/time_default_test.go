package routeros

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// A field with a default that is not in the configuration changes to the default. The plan must not hide that.
func TestPlanShowsTheChangeToADefault(t *testing.T) {
	fields := 0
	for name, r := range Provider().ResourcesMap {
		d := r.Data(&terraform.InstanceState{ID: "*1", RawConfig: rawConfigFor(r, nil)})
		for field, attribute := range r.Schema {
			if reMetadataFields.MatchString(field) || attribute.Default == nil || attribute.DiffSuppressFunc == nil {
				continue
			}
			fields++
			old := map[schema.ValueType]string{schema.TypeBool: "true", schema.TypeInt: "12345", schema.TypeString: "7m13s"}[attribute.Type]
			standard := fmt.Sprint(attribute.Default)
			if attribute.Type == schema.TypeBool && standard == "true" {
				old = "false"
			}
			if attribute.DiffSuppressFunc(field, old, standard, d) {
				t.Errorf("%v.%v: the plan hides the change from %v to the default %v", name, field, old, standard)
			}
		}
	}
	if fields == 0 {
		t.Fatal("no resource has a field with a default and a DiffSuppressFunc")
	}
}

func TestTimeEqual(t *testing.T) {
	r := ResourceDhcpServerConfig()
	for _, tc := range []struct {
		desc, old, new string
		configured     bool
		equal          bool
	}{
		{"equal times", "5m", "300s", true, true},
		{"different times", "5m", "10m", true, false},
		{"change to the default", "10m", "5m", false, false},
		{"RouterOS holds the default", "5m", "5m", false, true},
		{"no default, RouterOS selects the value", "10m", "", false, true},
		// RouterOS accepts these words in place of a time.
		{"word to time", "never", "5m", true, false},
		{"time to word", "5m", "disabled", true, false},
		{"equal words", "never", "never", true, true},
		{"word to the default", "never", "5m", false, false},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			config := map[string]cty.Value{}
			if tc.configured {
				config["store_leases_disk"] = cty.StringVal(tc.new)
			}
			d := r.Data(&terraform.InstanceState{ID: "*1", RawConfig: rawConfigFor(r, config)})
			if got := TimeEqual("store_leases_disk", tc.old, tc.new, d); got != tc.equal {
				t.Errorf("TimeEqual(%q, %q) = %v, want %v", tc.old, tc.new, got, tc.equal)
			}
		})
	}
}

// The default of RouterOS is 300ms in some versions and 1s100ms in others, so the provider must not select one.
func TestRadiusTimeoutHasNoDefault(t *testing.T) {
	r := ResourceRadius()
	config := rawConfigFor(r, map[string]cty.Value{"address": cty.StringVal("10.0.0.1"), "service": cty.SetVal([]cty.Value{cty.StringVal("ppp")})})
	state := &terraform.InstanceState{ID: "*1", RawConfig: config, Attributes: map[string]string{
		"address": "10.0.0.1", "service.#": "1", "service.0": "ppp", "timeout": "1s100ms",
	}}
	diff, err := r.Diff(context.Background(), state, terraform.NewResourceConfigShimmed(config, r.CoreConfigSchema()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if diff != nil && diff.Attributes["timeout"] != nil {
		t.Errorf("the plan changes the timeout that RouterOS selected: %v", diff.Attributes["timeout"])
	}
}

func TestAccTimeDefaultTest_removedField(t *testing.T) {
	const ospf = `
resource "routeros_routing_ospf_instance" "i" {
  name = "time-default"
}
resource "routeros_routing_ospf_area" "a" {
  name     = "time-default"
  instance = routeros_routing_ospf_instance.i.name
}`
	bgp, bgpInstance := `
 name = "time-default"
 as   = "65000"
 local {
   role = "ebgp"
 }
 remote {
   address = "10.0.0.9"
 }`, ""
	if testCheckMinVersion(t, testBgpInstanceMinVersion) {
		bgp += "\n instance = routeros_routing_bgp_instance.i.name"
		bgpInstance = "\nresource \"routeros_routing_bgp_instance\" \"i\" {\n  name = \"time-default\"\n  as   = \"65000\"\n}"
	}
	for _, tc := range []struct {
		name, required, other, maxVersion string
		fields                            map[string]string // field: value that is not the default
	}{
		{name: "routeros_interface_bonding", required: "name = \"time-default\"\n slaves = [\"ether3\", \"ether4\"]",
			fields: map[string]string{"arp_interval": "200ms", "down_delay": "200ms", "mii_interval": "200ms", "up_delay": "200ms"}},
		{name: "routeros_interface_dot1x_server", required: "interface = \"ether3\"\n auth_types = [\"dot1x\"]",
			fields: map[string]string{"auth_timeout": "2m", "interim_update": "1m", "retrans_timeout": "40s"}},
		{name: "routeros_interface_l2tp_server", fields: map[string]string{"keepalive_timeout": "disabled"}},
		{name: "routeros_interface_sstp_client", required: "name = \"time-default\"\n connect_to = \"10.0.0.9\"\n user = \"u\"\n password = \"p\"\n disabled = true",
			fields: map[string]string{"keepalive_timeout": "90"}},
		{name: "routeros_interface_sstp_server", fields: map[string]string{"keepalive_timeout": "disabled"}},
		{name: "routeros_ip_dhcp_server_config", fields: map[string]string{"interim_update": "1m", "store_leases_disk": "never"}},
		{name: "routeros_ovpn_server", maxVersion: "7.17", required: "enabled = false", fields: map[string]string{"keepalive_timeout": "90"}},
		{name: "routeros_ppp_aaa", fields: map[string]string{"interim_update": "1m"}},
		{name: "routeros_system_user_aaa", fields: map[string]string{"interim_update": "1m"}},
		{name: "routeros_routing_bgp_connection", required: bgp, other: bgpInstance, fields: map[string]string{"keepalive_time": "1m"}},
		{name: "routeros_routing_bgp_template", required: "name = \"time-default\"\n as = \"65000\"",
			fields: map[string]string{"keepalive_time": "1m"}},
		{name: "routeros_routing_ospf_interface_template", required: "area = routeros_routing_ospf_area.a.name", other: ospf,
			fields: map[string]string{"dead_interval": "1m", "hello_interval": "20s", "retransmit_interval": "6s", "transmit_delay": "2s"}},
	} {
		if tc.maxVersion != "" && !testCheckMaxVersion(t, tc.maxVersion) {
			t.Logf("%v skipped, the maximum supported version is %v", tc.name, tc.maxVersion)
			continue
		}
		config := func(fields map[string]string) string {
			body := tc.required
			for field, value := range fields {
				body += fmt.Sprintf("\n %s = %q", field, value)
			}
			return providerConfig + tc.other + fmt.Sprintf("\nresource %q \"test\" {\n %s\n}\n", tc.name, body)
		}
		s := Provider().ResourcesMap[tc.name].Schema
		var set, defaults []resource.TestCheckFunc
		for field, value := range tc.fields {
			set = append(set, resource.TestCheckResourceAttr(tc.name+".test", field, value))
			defaults = append(defaults, resource.TestCheckResourceAttrWith(tc.name+".test", field, func(got string) error {
				standard := fmt.Sprint(s[field].Default)
				if got == standard || got == standard+"ms" {
					return nil
				}
				return fmt.Errorf("the router holds %v, want the default %v", got, standard)
			}))
		}

		for _, transport := range testNames {
			t.Run(tc.name+"/"+transport, func(t *testing.T) {
				resource.Test(t, resource.TestCase{
					PreCheck: func() {
						testAccPreCheck(t)
						testSetTransportEnv(t, transport)
					},
					ProviderFactories: testAccProviderFactories,
					Steps: []resource.TestStep{
						{Config: config(tc.fields), Check: resource.ComposeTestCheckFunc(set...)},
						{
							Config: config(nil),
							ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction(tc.name+".test", plancheck.ResourceActionUpdate),
							}},
							Check: resource.ComposeTestCheckFunc(defaults...),
						},
					},
				})
			})
		}
	}
}
