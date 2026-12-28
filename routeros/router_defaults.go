package routeros

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Some attributes exist only in some RouterOS versions or on some devices. The functions in this file ask the router
// instead of a list in the provider: the console names the parameters that the router supports, and an export contains
// only the values that are not the default.

var reExportValue = regexp.MustCompile(` ([a-z0-9.-]+)=("(?:[^"\\]|\\.)*"|[^\s"]*)`)

// planWithRouter is for a computed attribute that not every router supports.
//   - The attribute is in the configuration: the plan fails if the router does not support it.
//   - The attribute is not in the configuration: the plan shows the change to the value that standard returns.
func planWithRouter(path, name string, standard func(*schema.ResourceDiff, Client) (interface{}, error)) schema.CustomizeDiffFunc {
	return func(_ context.Context, d *schema.ResourceDiff, m interface{}) error {
		client, connected := m.(Client)
		if !connected {
			return nil
		}
		// The state has a value only if the router returned one.
		returned := false
		if d.Id() != "" {
			value := d.GetRawState().GetAttr(name)
			returned = !value.IsNull() && (!value.CanIterateElements() || value.LengthInt() > 0)
		}

		if d.GetRawConfig().GetAttr(name).IsNull() {
			if d.Id() == "" {
				return nil
			}
			if !returned {
				return d.Clear(name)
			}
			value, err := standard(d, client)
			if err != nil {
				return err
			}
			return d.SetNew(name, value)
		}

		if returned {
			return nil
		}
		supported, err := routerSupports(path, SnakeToKebab(name), client)
		if err != nil {
			return err
		}
		if !supported {
			return fmt.Errorf("this router does not support %s: %s has no parameter %s. "+
				"The parameter depends on the RouterOS version and on the device. Remove %s from the configuration",
				name, path, SnakeToKebab(name), name)
		}
		return nil
	}
}

// defaultOfBool returns the RouterOS default of a boolean. A value that is not the default is the opposite of it.
func defaultOfBool(path, name string) func(*schema.ResourceDiff, Client) (interface{}, error) {
	return func(d *schema.ResourceDiff, client Client) (interface{}, error) {
		changed, err := changedValues(path, SnakeToKebab(name), client)
		if err != nil {
			return nil, err
		}
		value := d.GetRawState().GetAttr(name).True()
		if slices.Contains(changed, BoolToMikrotikJSON(value)) {
			return !value, nil
		}
		return value, nil
	}
}

// routerSupports reports if the router has a parameter in the set command of a menu.
func routerSupports(path, parameter string, client Client) (bool, error) {
	menu := strings.ReplaceAll(strings.Trim(path, "/"), "/", ",") + ",set"
	var rows []MikrotikItem
	err := client.SendRequest(crudCommand, &URL{Path: "/console/inspect"}, MikrotikItem{"request": "child", "path": menu}, &rows)
	if err != nil {
		return false, fmt.Errorf("cannot read the parameters of %s: %w", path, err)
	}
	return slices.ContainsFunc(rows, func(row MikrotikItem) bool {
		return row["type"] == "child" && row["name"] == parameter
	}), nil
}

// changedValues returns the values of a parameter in a menu that are not the default. An item does not need to be found
// in the export: a value that is not the default for one item is not the default for another item of the menu.
func changedValues(path, parameter string, client Client) ([]string, error) {
	res := MikrotikItem{}
	script := MikrotikItem{"script": path + "/export terse", "as-string": ""}
	if err := client.SendRequest(crudCommand, &URL{Path: "/execute"}, script, &res); err != nil {
		return nil, fmt.Errorf("cannot export %s: %w", path, err)
	}
	// RouterOS returns a script error as a normal reply. An export starts with a comment.
	if !strings.HasPrefix(res["ret"], "#") {
		return nil, fmt.Errorf("cannot export %s: RouterOS returned %q", path, res["ret"])
	}

	var values []string
	menu := "/" + strings.ReplaceAll(strings.Trim(path, "/"), "/", " ")
	for _, line := range strings.Split(res["ret"], "\n") {
		// The export also contains the menus below this one, for example "/interface bridge port add".
		if !strings.HasPrefix(line, menu+" add ") && !strings.HasPrefix(line, menu+" set ") {
			continue
		}
		for _, match := range reExportValue.FindAllStringSubmatch(line, -1) {
			if match[1] == parameter {
				values = append(values, strings.Trim(match[2], `"`))
			}
		}
	}
	return values, nil
}
