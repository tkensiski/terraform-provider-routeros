package routeros

import (
	"context"
	"path"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// ipServiceTestClient answers a read with the rows that match every filter of
// the query, as RouterOS does, and records the path of each update request.
type ipServiceTestClient struct {
	rows    []MikrotikItem
	updates []string
}

func (c *ipServiceTestClient) GetExtraParams() *ExtraParams { return &ExtraParams{} }

func (c *ipServiceTestClient) GetTransport() TransportType { return TransportREST }

func (c *ipServiceTestClient) SendRequest(method crudMethod, url *URL, item MikrotikItem, result interface{}) error {
	switch method {
	case crudRead:
		var found []MikrotikItem
		for _, row := range c.rows {
			if rowMatches(row, url.Query) {
				found = append(found, row)
			}
		}
		*result.(*[]MikrotikItem) = found
	case crudUpdate:
		c.updates = append(c.updates, url.Path)
		for _, row := range c.rows {
			if row[".id"] == path.Base(url.Path) {
				*result.(*MikrotikItem) = row
			}
		}
	}
	return nil
}

// rowMatches applies the filters of a query, such as "name=ssh" or "?.id=*1".
func rowMatches(row MikrotikItem, filters []string) bool {
	for _, f := range filters {
		key, value, _ := strings.Cut(strings.TrimPrefix(f, "?"), "=")
		if row[key] != value {
			return false
		}
	}
	return true
}

// RouterOS 7.20 and later list a dynamic row, with the name of the service, for
// each connection to a service. A service such as dhcpclient has only a dynamic
// row. The connection row comes first, so a lookup that takes the first row
// gets the wrong one.
var ipServiceRows = []MikrotikItem{
	{".id": "*A", "name": "ssh", "port": "22", "dynamic": "true", "connection": "true"},
	{".id": "*1", "name": "ssh", "port": "22", "dynamic": "false"},
	{".id": "*E", "name": "dhcpclient", "port": "68", "dynamic": "true"},
	{".id": "*7", "name": "reverse-proxy", "port": "443", "dynamic": "false"},
}

// RouterOS before 7.20 has no dynamic rows and no dynamic property.
var ipServiceRowsBefore720 = []MikrotikItem{
	{".id": "*1", "name": "ssh", "port": "22"},
}

func useIpServiceTestVersion(t *testing.T) {
	t.Helper()
	previous := RouterOSVersion
	RouterOSVersion = "7.23.7"
	t.Cleanup(func() { RouterOSVersion = previous })
}

// ipServiceCreateData returns the resource data of a create whose
// configuration sets numbers and port, and leaves every other attribute null.
// The serializer reads the raw configuration, so the data carries one.
func ipServiceCreateData(t *testing.T, r *schema.Resource, numbers string, port int) *schema.ResourceData {
	t.Helper()
	config := map[string]cty.Value{}
	for name, attrType := range r.CoreConfigSchema().ImpliedType().AttributeTypes() {
		config[name] = cty.NullVal(attrType)
	}
	config["numbers"] = cty.StringVal(numbers)
	config["port"] = cty.NumberIntVal(int64(port))
	return r.Data(&terraform.InstanceState{
		Attributes: map[string]string{"numbers": numbers, "port": strconv.Itoa(port)},
		RawConfig:  cty.ObjectVal(config),
	})
}

func TestIpServiceCreateUpdatesTheConfiguredRow(t *testing.T) {
	useIpServiceTestVersion(t)
	for desc, rows := range map[string][]MikrotikItem{
		"with dynamic rows":    ipServiceRows,
		"before RouterOS 7.20": ipServiceRowsBefore720,
	} {
		t.Run(desc, func(t *testing.T) {
			r := ResourceIpService()
			d := ipServiceCreateData(t, r, "ssh", 22)
			client := &ipServiceTestClient{rows: rows}

			if diags := r.CreateContext(context.Background(), d, client); diags.HasError() {
				t.Fatalf("create failed: %v", diags)
			}
			if d.Id() != "*1" {
				t.Errorf("id = %q, want *1, the .id of the configured ssh row", d.Id())
			}
			if len(client.updates) != 1 || client.updates[0] != "/ip/service/*1" {
				t.Errorf("update requests = %v, want one to /ip/service/*1", client.updates)
			}
		})
	}
}

// An import sets only the id. The read sets numbers, so the next plan does not
// replace the service.
func TestIpServiceReadSetsNumbersFromName(t *testing.T) {
	useIpServiceTestVersion(t)
	r := ResourceIpService()
	d := r.Data(&terraform.InstanceState{ID: "*1", Attributes: map[string]string{"id": "*1"}})

	if diags := r.ReadContext(context.Background(), d, &ipServiceTestClient{rows: ipServiceRows}); diags.HasError() {
		t.Fatalf("read failed: %v", diags)
	}
	if d.Id() != "*1" || d.Get("numbers") != "ssh" {
		t.Errorf("read gave id %q and numbers %q, want *1 and ssh", d.Id(), d.Get("numbers"))
	}
}

func TestIpServiceImportsByNameOrId(t *testing.T) {
	for importId, wantId := range map[string]string{"ssh": "*1", "name=ssh": "*1", "*1": "*1", "dhcpclient": "*E"} {
		t.Run(importId, func(t *testing.T) {
			r := ResourceIpService()
			d := r.TestResourceData()
			d.SetId(importId)
			res, err := r.Importer.StateContext(context.Background(), d, &ipServiceTestClient{rows: ipServiceRows})
			if err != nil {
				t.Fatalf("import failed: %v", err)
			}
			if len(res) != 1 || res[0].Id() != wantId {
				t.Fatalf("import of %q gave %d items, want one with id %s", importId, len(res), wantId)
			}
		})
	}
}

func TestIpServiceImportOfAnUnknownNameFails(t *testing.T) {
	r := ResourceIpService()
	d := r.TestResourceData()
	d.SetId("no-such-service")
	if _, err := r.Importer.StateContext(context.Background(), d, &ipServiceTestClient{rows: ipServiceRows}); err == nil {
		t.Fatal("import of an unknown service name succeeded, want an error")
	}
}

// The provider does not keep its own list of service names: RouterOS adds
// services, such as reverse-proxy, and reports an unknown name itself.
func TestIpServiceAcceptsAnyServiceName(t *testing.T) {
	r := ResourceIpService()
	config := terraform.NewResourceConfigRaw(map[string]interface{}{"numbers": "reverse-proxy", "port": 443})
	if diags := r.Validate(config); diags.HasError() {
		t.Fatalf("validation of numbers = reverse-proxy failed: %v", diags)
	}
}

// State from a provider that used the service name as the id moves to the .id
// of the configured row.
func TestIpServiceUpgradesNameStateToId(t *testing.T) {
	r := ResourceIpService()
	if r.SchemaVersion != 1 || len(r.StateUpgraders) != 1 {
		t.Fatalf("schema version %d with %d upgraders, want 1 and 1", r.SchemaVersion, len(r.StateUpgraders))
	}
	state, err := r.StateUpgraders[0].Upgrade(context.Background(), map[string]interface{}{"id": "ssh", "numbers": "ssh"},
		&ipServiceTestClient{rows: ipServiceRows})
	if err != nil {
		t.Fatalf("upgrade failed: %v", err)
	}
	if state["id"] != "*1" {
		t.Errorf("upgrade of id ssh gave %v, want *1", state["id"])
	}
}
