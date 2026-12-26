package routeros

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestSystemCertificate_trustStoreIsRead(t *testing.T) {
	setTestRouterOSVersion(t, "7.23.7")
	r := ResourceSystemCertificate()
	d := r.TestResourceData()

	diags := MikrotikResourceDataToTerraform(MikrotikItem{".id": "*1", "name": "ca", "trust-store": "all"}, r.Schema, d)
	for _, diag := range diags {
		t.Errorf("the read of a certificate reports %q", diag.Summary)
	}
	if got := d.Get("trust_store"); got != "all" {
		t.Errorf("trust_store reads as %#v, want all", got)
	}
}

// RouterOS before 7.21 does not know trust-store, so an update sends it only
// when the configuration sets it.
func TestSystemCertificate_trustStoreIsSentOnlyFromTheConfiguration(t *testing.T) {
	setTestRouterOSVersion(t, "7.23.7")
	r := ResourceSystemCertificate()

	for name, tc := range map[string]struct {
		config map[string]cty.Value
		want   string
		sent   bool
	}{
		"not set": {config: map[string]cty.Value{"name": cty.StringVal("ca"), "trusted": cty.True}},
		"set": {
			config: map[string]cty.Value{"name": cty.StringVal("ca"), "trusted": cty.True, "trust_store": cty.StringVal("all")},
			want:   "all",
			sent:   true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := schema.InternalMap(r.Schema).Data(
				&terraform.InstanceState{ID: "*1", Attributes: map[string]string{"name": "ca", "trusted": "false", "trust_store": "all"}},
				&terraform.InstanceDiff{
					Attributes: map[string]*terraform.ResourceAttrDiff{"trusted": {Old: "false", New: "true"}},
					RawConfig:  rawConfigFor(r, tc.config),
				},
			)
			if err != nil {
				t.Fatalf("resource data: %v", err)
			}

			item, _ := TerraformResourceDataToMikrotik(r.Schema, d)
			if got, ok := item["trust-store"]; ok != tc.sent || got != tc.want {
				t.Errorf("trust-store is sent as %q (%t), want %q (%t)", got, ok, tc.want, tc.sent)
			}
			if got := item["trusted"]; got != "yes" {
				t.Errorf("trusted is sent as %q, want yes", got)
			}
		})
	}
}
