package routeros

import (
	"context"
	"sort"
	"sync"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// placeBeforeTestClient answers a read with one item, records the item of an
// update, and calls onUpdate while the update request is in flight.
type placeBeforeTestClient struct {
	mu       sync.Mutex
	onUpdate func()
	updated  MikrotikItem
}

func (c *placeBeforeTestClient) GetExtraParams() *ExtraParams { return &ExtraParams{} }

func (c *placeBeforeTestClient) GetTransport() TransportType { return TransportREST }

func (c *placeBeforeTestClient) SendRequest(method crudMethod, _ *URL, item MikrotikItem, result interface{}) error {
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

// placeBeforeResources returns every provider resource with a place_before
// attribute, so that a resource added later is tested without a change here.
func placeBeforeResources(t *testing.T) map[string]*schema.Resource {
	t.Helper()
	found := map[string]*schema.Resource{}
	for name, r := range Provider().ResourcesMap {
		if _, ok := r.Schema[KeyPlaceBefore]; ok {
			found[name] = r
		}
	}
	if len(found) == 0 {
		t.Fatal("no provider resource has a place_before attribute")
	}
	return found
}

// usePlaceBeforeTestVersion sets the RouterOS version that serialization reads
// for the attribute drift of each resource, and restores it after the test.
func usePlaceBeforeTestVersion(t *testing.T) {
	t.Helper()
	previous := RouterOSVersion
	RouterOSVersion = "7.23.7"
	t.Cleanup(func() { RouterOSVersion = previous })
}

// placeBeforeData returns resource data whose configuration sets place_before
// and comment, and leaves every other attribute null.
func placeBeforeData(t *testing.T, r *schema.Resource, comment string) *schema.ResourceData {
	t.Helper()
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

// runPlaceBeforeUpdate runs the update of r and reports a panic or an error as
// a test error.
func runPlaceBeforeUpdate(t *testing.T, r *schema.Resource, d *schema.ResourceData, c Client) (ok bool) {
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

// RouterOS accepts place-before only when it adds an item. An update of any
// resource must not send it, and a create serialized while an update runs must
// still send it.
func TestUpdateNeverSendsPlaceBefore(t *testing.T) {
	usePlaceBeforeTestVersion(t)
	resources := placeBeforeResources(t)
	names := make([]string, 0, len(resources))
	for name := range resources {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		r := resources[name]
		t.Run(name, func(t *testing.T) {
			create := placeBeforeData(t, r, "created")
			update := placeBeforeData(t, r, "updated")

			control, _ := TerraformResourceDataToMikrotik(r.Schema, create)
			if control["place-before"] != "*5" {
				t.Fatalf("control: a create does not send place-before: %v", control)
			}

			var during MikrotikItem
			client := &placeBeforeTestClient{onUpdate: func() {
				during, _ = TerraformResourceDataToMikrotik(r.Schema, create)
			}}
			if !runPlaceBeforeUpdate(t, r, update, client) {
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
		})
	}
}

// Updates and creates that run at the same time, as Terraform runs them, keep
// place-before out of every update and in every create. Run it with -race.
func TestConcurrentUpdatesAndCreatesKeepPlaceBefore(t *testing.T) {
	usePlaceBeforeTestVersion(t)
	r := Provider().ResourcesMap["routeros_ip_firewall_filter"]
	const rounds = 200

	updateData := make([]*schema.ResourceData, rounds)
	createData := make([]*schema.ResourceData, rounds)
	for i := range rounds {
		updateData[i] = placeBeforeData(t, r, "updated")
		createData[i] = placeBeforeData(t, r, "created")
	}

	var wg sync.WaitGroup
	updates := make(chan MikrotikItem, rounds)
	creates := make(chan MikrotikItem, rounds)
	failures := make(chan string, rounds)
	for i := range rounds {
		wg.Add(2)
		go func() {
			defer wg.Done()
			client := &placeBeforeTestClient{}
			if diags := r.UpdateContext(context.Background(), updateData[i], client); diags.HasError() {
				failures <- "an update failed"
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
	close(failures)

	for msg := range failures {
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
