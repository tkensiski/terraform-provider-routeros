package routeros

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// routeResources are the route resources that accept a blackhole route.
var routeResources = map[string]string{
	"routeros_ip_route":   "192.0.2.0/24",
	"routeros_ipv6_route": "2001:db8:ff::/48",
}

// useRouteTestVersion sets the RouterOS version that serialization reads for
// the attribute drift of each resource, and restores it after the test.
func useRouteTestVersion(t *testing.T) {
	t.Helper()
	previous := RouterOSVersion
	RouterOSVersion = "7.23.7"
	t.Cleanup(func() { RouterOSVersion = previous })
}

// A route needs a gateway unless it is a blackhole route.
func TestRouteNeedsGatewayOrBlackhole(t *testing.T) {
	for name, dst := range routeResources {
		r := Provider().ResourcesMap[name]
		cases := []struct {
			desc    string
			config  map[string]interface{}
			wantErr bool
		}{
			{"blackhole without gateway", map[string]interface{}{"dst_address": dst, "blackhole": true}, false},
			{"gateway without blackhole", map[string]interface{}{"dst_address": dst, "gateway": "ether1"}, false},
			{"neither gateway nor blackhole", map[string]interface{}{"dst_address": dst}, true},
		}
		for _, tc := range cases {
			t.Run(name+"/"+tc.desc, func(t *testing.T) {
				diags := r.Validate(terraform.NewResourceConfigRaw(tc.config))
				if diags.HasError() != tc.wantErr {
					t.Errorf("validation errors = %v, want error = %v", diags, tc.wantErr)
				}
			})
		}
	}
}

// RouterOS returns the blackhole flag of a blackhole route with an empty value.
func TestRouteReadsBlackholeFlag(t *testing.T) {
	useRouteTestVersion(t)
	for name, dst := range routeResources {
		t.Run(name, func(t *testing.T) {
			r := Provider().ResourcesMap[name]
			d := r.TestResourceData()
			item := MikrotikItem{".id": "*1", "blackhole": "", "dst-address": dst}
			if diags := MikrotikResourceDataToTerraform(item, r.Schema, d); diags.HasError() {
				t.Fatalf("read failed: %v", diags)
			}
			if !d.Get("blackhole").(bool) {
				t.Errorf("blackhole = false, want true for a returned blackhole flag")
			}
		})
	}
}
