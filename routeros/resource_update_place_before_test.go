package routeros

import (
	"context"
	"errors"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// placeBeforeTestClient lists items in the given order, records the item of an
// update, calls onUpdate while the update request is in flight, and rejects a move.
type placeBeforeTestClient struct {
	order    []string
	onUpdate func()
	updated  MikrotikItem
}

func (c *placeBeforeTestClient) GetExtraParams() *ExtraParams { return &ExtraParams{} }

func (c *placeBeforeTestClient) GetTransport() TransportType { return TransportREST }

func (c *placeBeforeTestClient) SendRequest(method crudMethod, url *URL, item MikrotikItem, result interface{}) error {
	switch method {
	case crudRead:
		for _, id := range c.order {
			if url.Query[0] == "?.id="+id || url.Query[0] == ".proplist=.id" {
				*result.(*[]MikrotikItem) = append(*result.(*[]MikrotikItem), MikrotikItem{".id": id})
			}
		}
	case crudUpdate:
		c.updated = item
		if c.onUpdate != nil {
			c.onUpdate()
		}
	case crudMove:
		return errors.New("no such item")
	}
	return nil
}

// Terraform creates and updates resources at the same time. An update must not
// send place-before, and a create that runs during the update must still send it.
func TestUpdateNeverSendsPlaceBefore(t *testing.T) {
	setTestRouterOSVersion(t, "7.25")

	for name, res := range Provider().ResourcesMap {
		if _, ok := res.Schema[KeyPlaceBefore]; !ok {
			continue
		}

		t.Run(name, func(t *testing.T) {
			data := func() *schema.ResourceData {
				return res.Data(&terraform.InstanceState{
					ID:         "*1",
					Attributes: map[string]string{KeyPlaceBefore: "*5"},
					RawConfig:  rawConfigFor(res, map[string]cty.Value{KeyPlaceBefore: cty.StringVal("*5")}),
				})
			}

			var created MikrotikItem
			client := &placeBeforeTestClient{order: []string{"*1", "*5"}, onUpdate: func() {
				created, _ = TerraformResourceDataToMikrotik(res.Schema, data())
			}}
			if diags := res.UpdateContext(context.Background(), data(), client); diags.HasError() {
				t.Fatalf("the update failed: %v", diags)
			}

			if _, ok := client.updated["place-before"]; ok {
				t.Errorf("the update sent place-before: %v", client.updated)
			}
			if created["place-before"] != "*5" {
				t.Errorf("a create during the update did not send place-before: %v", created)
			}
		})
	}
}

func TestFailedMoveKeepsTheOldState(t *testing.T) {
	setTestRouterOSVersion(t, "7.25")
	res := ResourceIPFirewallFilter()

	d, err := schema.InternalMap(res.Schema).Data(
		&terraform.InstanceState{ID: "*1", Attributes: map[string]string{"id": "*1"}},
		&terraform.InstanceDiff{
			Attributes: map[string]*terraform.ResourceAttrDiff{KeyPlaceBefore: {New: "*5"}},
			RawConfig:  rawConfigFor(res, map[string]cty.Value{KeyPlaceBefore: cty.StringVal("*5")}),
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if diags := res.UpdateContext(context.Background(), d, &placeBeforeTestClient{order: []string{"*5", "*1"}}); !diags.HasError() {
		t.Fatal("the update reported no error for the failed move")
	}
	if got := d.State().Attributes[KeyPlaceBefore]; got != "" {
		t.Errorf("the state holds place_before = %q, want none", got)
	}
}

func TestReadClearsPlaceBeforeOfMisplacedItem(t *testing.T) {
	setTestRouterOSVersion(t, "7.25")
	res := ResourceIPFirewallFilter()

	for name, tc := range map[string]struct {
		order []string
		want  string
	}{
		"directly before":          {[]string{"*1", "*5"}, "*5"},
		"before, with one between": {[]string{"*1", "*3", "*5"}, "*5"},
		"after":                    {[]string{"*5", "*3", "*1"}, ""},
		"anchor is not listed":     {[]string{"*3", "*1"}, "*5"},
	} {
		t.Run(name, func(t *testing.T) {
			d := res.Data(&terraform.InstanceState{ID: "*1", Attributes: map[string]string{KeyPlaceBefore: "*5"}})
			if diags := res.ReadContext(context.Background(), d, &placeBeforeTestClient{order: tc.order}); diags.HasError() {
				t.Fatalf("the read failed: %v", diags)
			}
			if got := d.Get(KeyPlaceBefore); got != tc.want {
				t.Errorf("place_before = %q, want %q", got, tc.want)
			}
		})
	}
}
