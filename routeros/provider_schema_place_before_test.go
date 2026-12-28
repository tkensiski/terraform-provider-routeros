package routeros

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// Dropping place_before from a configuration changes nothing on the router. Changing it moves the item, so it must
// not replace the resource.
func TestPlaceBeforeDiff(t *testing.T) {
	// The value the SDK uses in a raw config for something not known until apply.
	const unknown = "74D93920-ED26-11E3-AC10-0800200C9A66"

	cases := []struct {
		name    string
		old     string
		config  map[string]interface{}
		changes bool
	}{
		{"removed", "*2", map[string]interface{}{}, false},
		{"unchanged", "*2", map[string]interface{}{KeyPlaceBefore: "*2"}, false},
		{"changed", "*2", map[string]interface{}{KeyPlaceBefore: "*3"}, true},
		{"added", "", map[string]interface{}{KeyPlaceBefore: "*3"}, true},
		{"unknown", "*2", map[string]interface{}{KeyPlaceBefore: unknown}, true},
	}

	resources := 0
	for name, res := range Provider().ResourcesMap {
		if res.Schema[KeyPlaceBefore] != PropPlaceBefore {
			continue
		}
		resources++

		for _, c := range cases {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				state := &terraform.InstanceState{ID: "*1", Attributes: map[string]string{"id": "*1"}}
				if c.old != "" {
					state.Attributes[KeyPlaceBefore] = c.old
				}
				// Only place_before is of interest, leave the rest of the resource out.
				subject := &schema.Resource{Schema: map[string]*schema.Schema{KeyPlaceBefore: res.Schema[KeyPlaceBefore]}}

				diff, err := subject.SimpleDiff(context.Background(), state, terraform.NewResourceConfigRaw(c.config), nil)
				if err != nil {
					t.Fatal(err)
				}

				if changes := diff != nil && !diff.Empty(); changes != c.changes {
					t.Errorf("the plan changes place_before: %t, want %t. Diff: %v", changes, c.changes, diff)
				}
				if diff != nil && diff.RequiresNew() {
					t.Errorf("the plan replaces the resource. Diff: %v", diff)
				}
			})
		}
	}

	if resources == 0 {
		t.Fatal("no resources use PropPlaceBefore")
	}
}
