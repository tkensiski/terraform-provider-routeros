package routeros

import (
	"context"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// usesDefaultSystemRead reports whether read is the closure of
// DefaultSystemRead. The compiler inlines DefaultSystemRead into each resource
// constructor, so each copy of the closure has its own code, and its name is
// "<constructor>.DefaultSystemRead.funcN".
func usesDefaultSystemRead(read schema.ReadContextFunc) bool {
	if read == nil {
		return false
	}
	name := runtime.FuncForPC(reflect.ValueOf(read).Pointer()).Name()
	return strings.Contains(name, ".DefaultSystemRead.func")
}

// A settings resource has one object on the router and no identifier to look
// up, so `terraform import <address> .` must import it without a request.
func TestSystemResourcesImportWithDot(t *testing.T) {
	var names []string
	for name, r := range Provider().ResourcesMap {
		if usesDefaultSystemRead(r.ReadContext) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		t.Fatal("no provider resource reads with DefaultSystemRead")
	}
	sort.Strings(names)

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			r := Provider().ResourcesMap[name]
			if r.Importer == nil || r.Importer.StateContext == nil {
				t.Fatal("the resource has no importer")
			}
			d := r.TestResourceData()
			d.SetId(".")

			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("the import of '.' sent a request or panicked: %v", p)
				}
			}()
			res, err := r.Importer.StateContext(context.Background(), d, nil)
			if err != nil {
				t.Fatalf("the import of '.' failed: %v", err)
			}
			if len(res) != 1 || res[0].Id() != "." {
				t.Fatalf("the import of '.' returned %d items, want one with id '.'", len(res))
			}
		})
	}
}
