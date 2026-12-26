package routeros

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func stateMigrationNameToId(resourcePath string) schema.StateUpgradeFunc {
	return func(ctx context.Context, rawState map[string]interface{}, m interface{}) (map[string]interface{}, error) {
		ColorizedMessage(ctx, INFO, fmt.Sprintf("ID attribute before migration: %#v", rawState["id"]))

		if rawState["id"] != nil {
			res, err := ReadItems(&ItemId{Name, rawState["id"].(string)}, resourcePath, m.(Client))
			if err != nil {
				return nil, err
			}
			items := configuredItems(*res)

			// Resource not found.
			if len(items) == 0 {
				rawState["id"] = ""
				ColorizedMessage(ctx, WARN, "No resource found, but the scheme has been updated.",
					map[string]interface{}{"path": resourcePath, "id": rawState["id"]})
				return rawState, nil
			}

			rawState["id"] = items[0].GetID(Id)
		}

		ColorizedMessage(ctx, INFO, fmt.Sprintf("ID attribute after migration: %#v", rawState["id"]))

		return rawState, nil
	}
}

// stateMigrationClearInjectedDefault resets an attribute to an empty string if the state contains the given
// value. It is used to drop an obsolete schema-injected default from previously recorded states so that the
// attribute is no longer serialized unless it is explicitly configured.
func stateMigrationClearInjectedDefault(key, value string) schema.StateUpgradeFunc {
	return func(ctx context.Context, rawState map[string]interface{}, m interface{}) (map[string]interface{}, error) {
		if rawState[key] == value {
			rawState[key] = ""
		}

		return rawState, nil
	}
}

// stateMigrationBgpInstanceMultipath removes the boolean `multipath` of version
// 0 state. Version 1 holds `multipath` as a number of paths, and a boolean names
// no number. The next read sets the number that the router reports.
func stateMigrationBgpInstanceMultipath(_ context.Context, rawState map[string]interface{}, _ interface{}) (map[string]interface{}, error) {
	if _, ok := rawState["multipath"].(bool); ok {
		delete(rawState, "multipath")
	}
	return rawState, nil
}

func stateMigrationScalarToList(keys ...string) schema.StateUpgradeFunc {
	return func(ctx context.Context, rawState map[string]interface{}, m interface{}) (map[string]interface{}, error) {
		for _, key := range keys {
			if rawState[key] == nil {
				continue
			}

			value := reflect.ValueOf(rawState[key])
			if value.IsZero() {
				rawState[key] = []interface{}{}
			}

			if reflect.ValueOf(value).Kind() == reflect.String {
				rawState[key] = strings.Split(rawState[key].(string), ",")
			}

			slice := reflect.MakeSlice(reflect.SliceOf(value.Type()), 0, 1)
			reflect.Append(slice, value)
			rawState[key] = slice.Interface()
		}

		return rawState, nil
	}
}
