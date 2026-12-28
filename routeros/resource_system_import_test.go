package routeros

import (
	"context"
	"errors"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// settingsTestClient answers each request with an error, and records if a
// request asked for one object and not for a list of items.
type settingsTestClient struct{ readsObject bool }

func (c *settingsTestClient) GetExtraParams() *ExtraParams { return &ExtraParams{} }

func (c *settingsTestClient) GetTransport() TransportType { return TransportREST }

func (c *settingsTestClient) SendRequest(_ crudMethod, _ *URL, _ MikrotikItem, result interface{}) error {
	if _, ok := result.(*MikrotikItem); ok {
		c.readsObject = true
	}
	return errors.New("no router")
}

// A settings resource reads one object, which has no identifier to look up. So
// `terraform import <address> .` must import it without a request.
func TestSettingsResourcesImportWithDot(t *testing.T) {
	setTestRouterOSVersion(t, "7.25")

	dotData := func(r *schema.Resource) *schema.ResourceData {
		d := r.TestResourceData()
		d.SetId(".")
		return d
	}

	resources := 0
	for name, r := range Provider().ResourcesMap {
		client := &settingsTestClient{}
		r.ReadContext(context.Background(), dotData(r), client)
		if !client.readsObject {
			continue
		}
		resources++

		t.Run(name, func(t *testing.T) {
			if r.Importer == nil {
				t.Fatal("the resource has no importer")
			}
			if _, err := r.Importer.StateContext(context.Background(), dotData(r), client); err != nil {
				t.Fatalf("the import of '.' failed: %v", err)
			}
		})
	}

	if resources == 0 {
		t.Fatal("no resource reads a settings object")
	}
}
