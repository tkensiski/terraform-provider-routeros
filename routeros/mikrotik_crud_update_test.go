package routeros

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// updateTestClient answers as RouterOS does: the reply of an API set request holds no fields, and
// the reply of a REST PATCH request holds the updated row.
type updateTestClient struct {
	transport TransportType
	row       MikrotikItem
	removed   bool
	readErr   error
	reads     int
}

func (c *updateTestClient) GetExtraParams() *ExtraParams { return &ExtraParams{} }

func (c *updateTestClient) GetTransport() TransportType { return c.transport }

func (c *updateTestClient) SendRequest(method crudMethod, url *URL, item MikrotikItem, result interface{}) error {
	switch method {
	case crudUpdate:
		for k, v := range item {
			if k != ".id" {
				c.row[k] = v
			}
		}
		if c.transport == TransportREST {
			for k, v := range c.row {
				(*result.(*MikrotikItem))[k] = v
			}
		}
	case crudRead:
		c.reads++
		if c.readErr != nil {
			return c.readErr
		}
		if !c.removed && reflect.DeepEqual(url.Query, []string{"?.id=" + c.row[".id"]}) {
			*result.(*[]MikrotikItem) = []MikrotikItem{c.row}
		}
	}
	return nil
}

func TestUpdateItemReturnsTheUpdatedRow(t *testing.T) {
	want := MikrotikItem{".id": "*1", "comment": "new", "gateway": "10.0.0.1"}

	for name, tc := range map[string]struct {
		transport TransportType
		reads     int
	}{
		"API":  {transport: TransportAPI, reads: 1},
		"REST": {transport: TransportREST, reads: 0},
	} {
		t.Run(name, func(t *testing.T) {
			c := &updateTestClient{
				transport: tc.transport,
				row:       MikrotikItem{".id": "*1", "comment": "old", "gateway": "10.0.0.1"},
			}

			got, err := UpdateItem(&ItemId{Id, "*1"}, "/ip/route", MikrotikItem{"comment": "new"}, c)
			if err != nil {
				t.Fatalf("UpdateItem: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("UpdateItem returned %v, want %v", got, want)
			}
			if c.reads != tc.reads {
				t.Errorf("UpdateItem sent %d read requests, want %d", c.reads, tc.reads)
			}
		})
	}
}

// RouterOS lists fib on a routing table only when it is set. An update over the API of another field
// keeps fib, so the next plan does not replace the table.
func TestRoutingTableUpdateOverAPIKeepsFib(t *testing.T) {
	previous := RouterOSVersion
	RouterOSVersion = "7.23.7"
	t.Cleanup(func() { RouterOSVersion = previous })

	r := Provider().ResourcesMap["routeros_routing_table"]
	config := map[string]cty.Value{}
	for name, attrType := range r.CoreConfigSchema().ImpliedType().AttributeTypes() {
		config[name] = cty.NullVal(attrType)
	}
	config["name"] = cty.StringVal("to_ISP2")
	config["fib"] = cty.True
	config[KeyComment] = cty.StringVal("second")
	d := r.Data(&terraform.InstanceState{
		ID:         "*1",
		Attributes: map[string]string{"id": "*1", "name": "to_ISP2", "fib": "true", KeyComment: "second"},
		RawConfig:  cty.ObjectVal(config),
	})
	c := &updateTestClient{
		transport: TransportAPI,
		row:       MikrotikItem{".id": "*1", "name": "to_ISP2", "fib": "", "comment": "first"},
	}

	if diags := r.UpdateContext(context.Background(), d, c); diags.HasError() {
		t.Fatalf("the update failed: %v", diags)
	}
	if !d.Get("fib").(bool) {
		t.Errorf("fib = false after the update, want true")
	}
}

func TestUpdateItemOverAPIReportsAFailedReadBack(t *testing.T) {
	errRead := errors.New("read failed")

	for name, tc := range map[string]struct {
		client *updateTestClient
		want   error
	}{
		"row removed after the set": {
			client: &updateTestClient{transport: TransportAPI, row: MikrotikItem{".id": "*1"}, removed: true},
			want:   errorNoLongerExists,
		},
		"read request fails": {
			client: &updateTestClient{transport: TransportAPI, row: MikrotikItem{".id": "*1"}, readErr: errRead},
			want:   errRead,
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := UpdateItem(&ItemId{Id, "*1"}, "/ip/route", MikrotikItem{"comment": "new"}, tc.client)
			if !errors.Is(err, tc.want) {
				t.Errorf("UpdateItem returned error %v, want %v", err, tc.want)
			}
		})
	}
}
