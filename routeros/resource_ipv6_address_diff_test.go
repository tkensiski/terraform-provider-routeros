package routeros

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestIPv6Address_addressDiffSuppress(t *testing.T) {
	const pool = "pool1"

	tests := []struct {
		name     string
		fromPool string
		old      string
		new      string
		want     bool
	}{
		{"host part from a pool", pool, "2001:db8:100::1/64", "::1/64", true},
		{"subnet number from a pool", pool, "2001:db8:100:f::1/64", "::f:0:0:0:1/64", true},
		{"subnet number in another notation", pool, "2001:db8:100:f::1/64", "0:0:0:f::1/64", true},
		{"subnet number while the pool is empty", pool, "::f:0:0:0:1/64", "0:0:0:f::1/64", true},
		{"long host part from a pool", pool, "2001:db8:100:0:1:2:3:4/64", "::1:2:3:4/64", true},
		{"subnet 0 while the pool is empty", pool, "::f:0:0:0:1/64", "::1/64", false},
		{"another subnet number while the pool is empty", pool, "::f:0:0:0:1/64", "::e:0:0:0:1/64", false},
		{"another subnet number", pool, "2001:db8:100:e::1/64", "::f:0:0:0:1/64", false},
		{"another host part", pool, "2001:db8:100:f::2/64", "::f:0:0:0:1/64", false},
		{"another host part in subnet 0", pool, "2001:db8:100::2/64", "::1/64", false},
		{"another prefix length", pool, "2001:db8:100:f::1/80", "::f:0:0:0:1/64", false},
		{"subnet number without a pool", "", "2001:db8:100:f::1/64", "::f:0:0:0:1/64", false},
		{"new address without a pool", "", "fc00:3::1/64", "fc00:4::1/64", false},
		{"not an address", pool, "2001:db8:100:f::1/64", "f", false},
	}

	s := ResourceIPv6Address().Schema
	fields := map[string]*schema.Schema{"address": s["address"], "from_pool": s["from_pool"]}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, fields, map[string]interface{}{
				"address":   tt.new,
				"from_pool": tt.fromPool,
			})
			if got := s["address"].DiffSuppressFunc("address", tt.old, tt.new, d); got != tt.want {
				t.Errorf("suppress %q -> %q = %v, want %v", tt.old, tt.new, got, tt.want)
			}
		})
	}
}
