package routeros

import (
	"context"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// setUnsetTestValue returns a value that is not the zero value of the type of s.
func setUnsetTestValue(t *testing.T, s *schema.Schema) interface{} {
	t.Helper()
	switch s.Type {
	case schema.TypeBool:
		return true
	case schema.TypeString:
		return "set"
	case schema.TypeInt:
		return 1
	case schema.TypeSet, schema.TypeList:
		return []interface{}{"set"}
	default:
		t.Fatalf("no test value for type %v", s.Type)
		return nil
	}
}

// RouterOS leaves a set/unset field out of a row when the field is not set.
func TestReadOfSetUnsetFieldsThatRouterOSLeavesOut(t *testing.T) {
	previous := RouterOSVersion
	RouterOSVersion = "7.23.7"
	t.Cleanup(func() { RouterOSVersion = previous })

	for name, r := range Provider().ResourcesMap {
		suf, ok := r.Schema[MetaSetUnsetFields]
		if !ok {
			continue
		}
		fields := loadSkipFields(suf.Default.(string))
		for f := range fields {
			if _, ok := r.Schema[f]; !ok {
				delete(fields, f)
			}
		}
		t.Run(name, func(t *testing.T) {
			d := r.TestResourceData()
			for f := range fields {
				if err := d.Set(f, setUnsetTestValue(t, r.Schema[f])); err != nil {
					t.Fatalf("set %s: %v", f, err)
				}
			}
			row := MikrotikItem{".id": "*1", "comment": "row"}
			if diags := MikrotikResourceDataToTerraform(row, r.Schema, d); diags.HasError() {
				t.Fatalf("read failed: %v", diags)
			}
			for f := range fields {
				if _, isSet := d.GetOk(f); isSet {
					t.Errorf("%s = %v after a read of a row without it, want it unset", f, d.Get(f))
				}
			}
		})
	}
}

// The state after an update over the API keeps a set/unset field that the router holds.
func TestUpdateOverAPIKeepsSetUnsetFields(t *testing.T) {
	previous := RouterOSVersion
	RouterOSVersion = "7.23.7"
	t.Cleanup(func() { RouterOSVersion = previous })

	r := Provider().ResourcesMap["routeros_ip_route"]
	config := map[string]cty.Value{}
	for name, attrType := range r.CoreConfigSchema().ImpliedType().AttributeTypes() {
		config[name] = cty.NullVal(attrType)
	}
	config["dst_address"] = cty.StringVal("10.0.0.0/24")
	config["blackhole"] = cty.True
	config[KeyComment] = cty.StringVal("new")
	d := r.Data(&terraform.InstanceState{
		ID:         "*1",
		Attributes: map[string]string{"id": "*1", "dst_address": "10.0.0.0/24", "blackhole": "true", KeyComment: "new"},
		RawConfig:  cty.ObjectVal(config),
	})
	c := &updateTestClient{
		transport: TransportAPI,
		row:       MikrotikItem{".id": "*1", "dst-address": "10.0.0.0/24", "blackhole": "", "comment": "old"},
	}

	if diags := r.UpdateContext(context.Background(), d, c); diags.HasError() {
		t.Fatalf("the update failed: %v", diags)
	}
	if !d.Get("blackhole").(bool) {
		t.Errorf("blackhole = false after the update, want true")
	}
	if d.Get(KeyComment) != "new" {
		t.Errorf("comment = %q after the update, want %q", d.Get(KeyComment), "new")
	}
}
