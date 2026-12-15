package routeros

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// placeBeforeResources are the resources whose update must not send place_before.
var placeBeforeResources = map[string]func() *schema.Resource{
	"routeros_capsman_access_list":     ResourceCapsManAccessList,
	"routeros_interface_bridge_filter": ResourceInterfaceBridgeFilter,
	"routeros_ip_firewall_filter":      ResourceIPFirewallFilter,
	"routeros_ip_firewall_mangle":      ResourceIPFirewallMangle,
	"routeros_ip_firewall_nat":         ResourceIPFirewallNat,
	"routeros_ip_firewall_raw":         ResourceIPFirewallRaw,
	"routeros_ipv6_firewall_filter":    ResourceIPv6FirewallFilter,
	"routeros_ipv6_firewall_mangle":    ResourceIPv6FirewallMangle,
	"routeros_ipv6_firewall_nat":       ResourceIPv6FirewallNat,
	"routeros_wifi_access_list":        ResourceWifiAccessList,
}

// skipFieldsTestClient answers a read with one item, records the item of an
// update, and calls onUpdate while the update request is in flight.
type skipFieldsTestClient struct {
	mu       sync.Mutex
	onUpdate func()
	updated  MikrotikItem
}

func (c *skipFieldsTestClient) GetExtraParams() *ExtraParams { return &ExtraParams{} }

func (c *skipFieldsTestClient) GetTransport() TransportType { return TransportREST }

func (c *skipFieldsTestClient) SendRequest(method crudMethod, _ *URL, item MikrotikItem, result interface{}) error {
	switch method {
	case crudRead:
		*result.(*[]MikrotikItem) = []MikrotikItem{{".id": "*1"}}
	case crudUpdate:
		c.mu.Lock()
		c.updated = item
		c.mu.Unlock()
		if c.onUpdate != nil {
			c.onUpdate()
		}
		*result.(*MikrotikItem) = MikrotikItem{".id": "*1"}
	}
	return nil
}

// useRouterOSVersion sets the RouterOS version that serialization reads for
// the attribute drift of each resource, and restores it after the test.
func useRouterOSVersion(t *testing.T) {
	t.Helper()
	previous := RouterOSVersion
	RouterOSVersion = "7.23.7"
	t.Cleanup(func() { RouterOSVersion = previous })
}

func placeBeforeData(t *testing.T, r *schema.Resource, comment string) *schema.ResourceData {
	t.Helper()
	// The serializer reads the raw configuration of each attribute, so the
	// state carries one: place_before and comment are set, the rest is null.
	config := map[string]cty.Value{}
	for name, attrType := range r.CoreConfigSchema().ImpliedType().AttributeTypes() {
		config[name] = cty.NullVal(attrType)
	}
	config[KeyPlaceBefore] = cty.StringVal("*5")
	config[KeyComment] = cty.StringVal(comment)
	return r.Data(&terraform.InstanceState{
		ID: "*1",
		Attributes: map[string]string{
			"id":           "*1",
			KeyPlaceBefore: "*5",
			KeyComment:     comment,
		},
		RawConfig: cty.ObjectVal(config),
	})
}

// sharedSkipFields prints the skip-field entry of the schema that every call of
// the resource shares, or "absent".
func sharedSkipFields(r *schema.Resource) string {
	entry, ok := r.Schema[MetaSkipFields]
	if !ok {
		return "absent"
	}
	return fmt.Sprintf("%q", entry.Default)
}

// runUpdate runs the update of r, and reports a panic as a test error.
func runUpdate(t *testing.T, r *schema.Resource, d *schema.ResourceData, c Client) (ok bool) {
	t.Helper()
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("the update panicked: %v", p)
			ok = false
		}
	}()
	if diags := r.UpdateContext(context.Background(), d, c); diags.HasError() {
		t.Errorf("the update failed: %v", diags)
		return false
	}
	return true
}

// An update leaves place_before out of its own request, and a create that is
// serialized while the update runs still sends place_before. The update must
// not change the schema that every call of the resource shares.
func TestUpdateKeepsPlaceBeforeOfACreateThatRunsDuringIt(t *testing.T) {
	useRouterOSVersion(t)
	for name, newResource := range placeBeforeResources {
		t.Run(name, func(t *testing.T) {
			r := newResource()
			create := placeBeforeData(t, r, "created")
			update := placeBeforeData(t, r, "updated")
			skipBefore := sharedSkipFields(r)

			control, _ := TerraformResourceDataToMikrotik(r.Schema, create)
			if control["place-before"] != "*5" {
				t.Fatalf("control: a create outside an update does not send place-before: %v", control)
			}

			var during MikrotikItem
			client := &skipFieldsTestClient{onUpdate: func() {
				during, _ = TerraformResourceDataToMikrotik(r.Schema, create)
			}}
			if !runUpdate(t, r, update, client) {
				return
			}

			if _, ok := client.updated["place-before"]; ok {
				t.Errorf("the update sent place-before: %v", client.updated)
			}
			if client.updated["comment"] != "updated" {
				t.Errorf("the update did not send the changed comment: %v", client.updated)
			}
			if during["place-before"] != "*5" {
				t.Errorf("a create serialized during the update lost place-before: %v", during)
			}
			if after := sharedSkipFields(r); after != skipBefore {
				t.Errorf("the update left the shared skip fields at %s, was %s", after, skipBefore)
			}
		})
	}
}

// Updates and creates that run at the same time, as Terraform runs them, keep
// place_before out of every update and in every create. Run it with -race: an
// update that writes to the shared schema is a data race.
func TestConcurrentUpdatesAndCreatesKeepPlaceBefore(t *testing.T) {
	useRouterOSVersion(t)
	r := ResourceIPFirewallFilter()
	const rounds = 200

	// Each goroutine gets its own resource data, so the only state that they
	// share is the resource and its schema.
	updateData := make([]*schema.ResourceData, rounds)
	createData := make([]*schema.ResourceData, rounds)
	for i := range rounds {
		updateData[i] = placeBeforeData(t, r, "updated")
		createData[i] = placeBeforeData(t, r, "created")
	}

	var wg sync.WaitGroup
	updates := make(chan MikrotikItem, rounds)
	creates := make(chan MikrotikItem, rounds)
	errs := make(chan string, rounds)
	for i := range rounds {
		wg.Add(2)
		go func() {
			defer wg.Done()
			client := &skipFieldsTestClient{}
			if diags := r.UpdateContext(context.Background(), updateData[i], client); diags.HasError() {
				errs <- "update failed"
			}
			updates <- client.updated
		}()
		go func() {
			defer wg.Done()
			item, _ := TerraformResourceDataToMikrotik(r.Schema, createData[i])
			creates <- item
		}()
	}
	wg.Wait()
	close(updates)
	close(creates)
	close(errs)

	for msg := range errs {
		t.Fatal(msg)
	}
	for item := range updates {
		if _, ok := item["place-before"]; ok {
			t.Fatalf("an update sent place-before: %v", item)
		}
	}
	for item := range creates {
		if item["place-before"] != "*5" {
			t.Fatalf("a create lost place-before: %v", item)
		}
	}
}
