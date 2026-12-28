package routeros

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const testTrustStoreMinVersion = "7.21"

func TestSystemCertificate_trustStoreIsRead(t *testing.T) {
	setTestRouterOSVersion(t, "7.24.8")

	for value, want := range map[string][]string{"all": {"all"}, "fetch,www": {"fetch", "www"}} {
		t.Run(value, func(t *testing.T) {
			r := ResourceSystemCertificate()
			d := r.TestResourceData()

			diags := MikrotikResourceDataToTerraform(MikrotikItem{".id": "*1", "name": "ca", "trust-store": value}, r.Schema, d)
			for _, diag := range diags {
				t.Errorf("the read of a certificate reports %q", diag.Summary)
			}

			set, ok := d.Get("trust_store").(*schema.Set)
			if !ok {
				t.Fatalf("trust_store reads as %#v, want a set", d.Get("trust_store"))
			}
			var got []string
			for _, service := range set.List() {
				got = append(got, service.(string))
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("trust_store reads as %v, want %v", got, want)
			}
		})
	}
}

// RouterOS before 7.21 rejects trust-store, so an update of a certificate there must not send it.
func TestSystemCertificate_trustStoreIsNotSentToOldRouterOS(t *testing.T) {
	setTestRouterOSVersion(t, "7.20.8")

	r := ResourceSystemCertificate()
	d, err := schema.InternalMap(r.Schema).Data(
		&terraform.InstanceState{ID: "*1", Attributes: map[string]string{"name": "ca", "trusted": "false"}},
		&terraform.InstanceDiff{
			Attributes: map[string]*terraform.ResourceAttrDiff{"trusted": {Old: "false", New: "true"}},
			RawConfig:  rawConfigFor(r, map[string]cty.Value{"name": cty.StringVal("ca"), "trusted": cty.True}),
		},
	)
	if err != nil {
		t.Fatalf("resource data: %v", err)
	}

	item, _ := TerraformResourceDataToMikrotik(r.Schema, d)
	if got, ok := item["trust-store"]; ok {
		t.Errorf("trust-store is sent as %q, want it left out", got)
	}
	if got := item["trusted"]; got != "yes" {
		t.Errorf("trusted is sent as %q, want yes", got)
	}
}

func TestAccSystemCertificatesTest_trustStore(t *testing.T) {
	if !testCheckMinVersion(t, testTrustStoreMinVersion) {
		t.Logf("Test skipped, the minimum required version is %v", testTrustStoreMinVersion)
		return
	}

	const address = "routeros_system_certificate.trust_store"
	config := func(trustStore string) string {
		return providerConfig + `
resource "routeros_system_certificate" "trust_store" {
	name        = "Trust-Store-CA"
	common_name = "Trust Store CA"
	key_usage   = ["key-cert-sign", "crl-sign"]
	` + trustStore + `
	sign {
	}
}
`
	}

	for _, name := range testNames {
		t.Run(name, func(t *testing.T) {
			var cert MikrotikItem
			step := func(trustStore, want string) resource.TestStep {
				checks := []resource.TestCheckFunc{
					testCheckResourceExists(address, "/certificate", &cert),
					testCheckMikrotikItemAttr(address, &cert, "trust-store", want),
				}
				for _, service := range strings.Split(want, ",") {
					checks = append(checks, resource.TestCheckTypeSetElemAttr(address, "trust_store.*", service))
				}
				return resource.TestStep{Config: config(trustStore), Check: resource.ComposeTestCheckFunc(checks...)}
			}

			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t)
					testSetTransportEnv(t, name)
				},
				ProviderFactories: testAccProviderFactories,
				CheckDestroy:      testCheckResourceDestroy("/certificate", "routeros_system_certificate"),
				// RouterOS returns the services in its own order, which is not the order of the configuration.
				Steps: []resource.TestStep{
					step(``, "all"),
					step(`trust_store = ["www", "fetch"]`, "fetch,www"),
					step(``, "all"),
				},
			})
		})
	}
}

func TestAccSystemCertificatesTest_trustStoreNotSupported(t *testing.T) {
	if testCheckMinVersion(t, testTrustStoreMinVersion) {
		t.Logf("Test skipped, RouterOS %v and later support trust_store", testTrustStoreMinVersion)
		return
	}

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
						Config: providerConfig + `
resource "routeros_system_certificate" "trust_store" {
	name        = "Trust-Store-CA"
	common_name = "Trust Store CA"
	trust_store = ["fetch"]
}
`,
						PlanOnly:    true,
						ExpectError: regexp.MustCompile("does not support trust_store"),
					},
				},
			})
		})
	}
}

func TestAccPlanRestoresTrustStore(t *testing.T) {
	if !testCheckMinVersion(t, testTrustStoreMinVersion) {
		t.Logf("Test skipped, the minimum required version is %v", testTrustStoreMinVersion)
		return
	}

	config := func(trustStore string) string {
		return providerConfig + `
resource "routeros_system_certificate" "test" {
	name        = "Trust-Store-By-Hand"
	common_name = "Trust Store By Hand"
	` + trustStore + `
}
`
	}
	changedByHand(t, "routeros_system_certificate", "/certificate", "trust-store", "all",
		MikrotikItem{"trust-store": "dns"}, config(`trust_store = ["fetch"]`), config(``))
}

func TestAccSystemCertificatesTest_importTrustStore(t *testing.T) {
	if !testCheckMinVersion(t, testTrustStoreMinVersion) {
		t.Logf("Test skipped, the minimum required version is %v", testTrustStoreMinVersion)
		return
	}

	const address = "routeros_system_certificate.external"

	for _, name := range testNames {
		t.Run(name, func(t *testing.T) {
			var cert MikrotikItem

			resource.Test(t, resource.TestCase{
				PreCheck: func() {
					testAccPreCheck(t)
					testSetTransportEnv(t, name)
				},
				ProviderFactories: testAccProviderFactories,
				CheckDestroy:      testCheckResourceDestroy("/certificate", "routeros_system_certificate"),
				Steps: []resource.TestStep{
					{
						PreConfig: func() { testSystemCertificatesUploadFiles(t) },
						Config: providerConfig + `
data "routeros_x509" "cert" {
	data = <<EOT
` + testSystemCertificatesImportCert + `EOT
}

resource "routeros_system_certificate" "external" {
	name        = "trust-store.crt"
	common_name = data.routeros_x509.cert.common_name
	trust_store = ["www", "fetch"]
	import {
		cert_file_name = "external.crt"
		key_file_name  = "external.key"
		passphrase     = "11111111"
	}
}
`,
						Check: resource.ComposeTestCheckFunc(
							testCheckResourceExists(address, "/certificate", &cert),
							testCheckMikrotikItemAttr(address, &cert, "trust-store", "fetch,www"),
							testCheckMikrotikItemAttr(address, &cert, "private-key", "true"),
							resource.TestCheckResourceAttr(address, "trust_store.#", "2"),
						),
					},
				},
			})
		})
	}
}
