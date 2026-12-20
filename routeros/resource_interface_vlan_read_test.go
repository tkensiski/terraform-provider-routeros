package routeros

import "testing"

// RouterOS 7.21 and later return l3-hw-offloading on /interface/vlan. The read
// keeps the value and reports no unknown field.
func TestInterfaceVlanReadsL3HwOffloading(t *testing.T) {
	previous := RouterOSVersion
	RouterOSVersion = "7.23.7"
	t.Cleanup(func() { RouterOSVersion = previous })

	for value, want := range map[string]bool{"true": true, "false": false} {
		t.Run(value, func(t *testing.T) {
			r := ResourceInterfaceVlan()
			d := r.TestResourceData()
			item := MikrotikItem{".id": "*1", "name": "vlan10", "interface": "bridge", "vlan-id": "10", "l3-hw-offloading": value}

			if diags := MikrotikResourceDataToTerraform(item, r.Schema, d); len(diags) != 0 {
				t.Fatalf("read reported %v, want no diagnostics", diags)
			}
			if got := d.Get("l3_hw_offloading").(bool); got != want {
				t.Errorf("l3_hw_offloading = %v, want %v", got, want)
			}
		})
	}
}
