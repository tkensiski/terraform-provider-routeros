package routeros

import (
	"errors"
	"maps"
	"testing"
)

// updateReplyTestClient answers like RouterOS: an update returns the item over REST, and nothing over the API.
type updateReplyTestClient struct {
	transport TransportType
	items     []MikrotikItem
	readErr   error
	requests  []crudMethod
}

func (c *updateReplyTestClient) GetExtraParams() *ExtraParams { return &ExtraParams{} }

func (c *updateReplyTestClient) GetTransport() TransportType { return c.transport }

func (c *updateReplyTestClient) SendRequest(method crudMethod, url *URL, _ MikrotikItem, result interface{}) error {
	c.requests = append(c.requests, method)

	switch method {
	case crudUpdate:
		if c.transport == TransportREST {
			*result.(*MikrotikItem) = c.items[0]
		}
	case crudRead:
		if url.Path != "/ipv6/address" || len(url.Query) != 1 || url.Query[0] != "?.id=*1" {
			return errors.New("the read does not select the updated item")
		}
		*result.(*[]MikrotikItem) = c.items
		return c.readErr
	}
	return nil
}

func TestUpdateItem_returnsTheItemOfTheRouter(t *testing.T) {
	stored := MikrotikItem{".id": "*1", "address": "2001:db8:100:e::1/64"}
	readErr := errors.New("connection closed")

	tests := []struct {
		name    string
		client  updateReplyTestClient
		want    MikrotikItem
		wantErr error
		reads   int
	}{
		{"REST", updateReplyTestClient{transport: TransportREST, items: []MikrotikItem{stored}}, stored, nil, 0},
		{"API", updateReplyTestClient{transport: TransportAPI, items: []MikrotikItem{stored}}, stored, nil, 1},
		{"API, the item is gone", updateReplyTestClient{transport: TransportAPI}, nil, errorNoLongerExists, 1},
		{"API, the read fails", updateReplyTestClient{transport: TransportAPI, readErr: readErr}, nil, readErr, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := MikrotikItem{"address": "::e:0:0:0:1/64"}
			got, err := UpdateItem(&ItemId{Id, "*1"}, "/ipv6/address", item, &tt.client)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("item = %v, want %v", got, tt.want)
			}
			if reads := len(tt.client.requests) - 1; reads != tt.reads {
				t.Errorf("reads after the update = %v, want %v", reads, tt.reads)
			}
		})
	}
}
