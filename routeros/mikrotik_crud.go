package routeros

import (
	"context"
	"fmt"
)

// resource path is '/interface/vlan' etc.
// resource query is '/id' or '?.id=*39'.
var (
	errEmptyId   = fmt.Errorf("the resource id not defined")
	errEmptyItem = fmt.Errorf("the item is null")
	errEmptyPath = fmt.Errorf("the resource path not defined")
)

// https://help.mikrotik.com/docs/display/ROS/REST+API

func CreateItem(ctx context.Context, item MikrotikItem, resourcePath string, c Client) (MikrotikItem, error) {
	if item == nil {
		return nil, errEmptyItem
	}
	if resourcePath == "" {
		return nil, errEmptyPath
	}

	var crud = crudCreate

	if cm := ctxGetCrudMethod(ctx); cm != crudUnknown {
		crud = cm
		if c.GetTransport() == TransportREST {
			// apiMethodName[crud] is CLI path
			resourcePath += apiMethodName[crud]
		}
	}

	res := MikrotikItem{}
	err := c.SendRequest(crud, &URL{Path: resourcePath}, item, &res)

	return res, err
}

func ReadItems(id *ItemId, resourcePath string, c Client) (*[]MikrotikItem, error) {
	// id can be empty.

	if resourcePath == "" {
		return nil, errEmptyPath
	}

	url := &URL{Path: resourcePath}

	// If the 'id' is nil, then this is a Datasource reading (resource Path only).
	if id != nil {
		// REST: prevent 404 'Not Found' error by direct resource request (/interface/vlan/*39).
		// Error occurs when a resource has been deleted outside terraform control.
		// But in the case below we have an empty [] or non-empty array [{...}].

		// /interface/vlan?.id=*39
		url.Query = []string{"?" + id.Type.String() + "=" + id.Value}
	}

	var res []MikrotikItem
	err := c.SendRequest(crudRead, url, nil, &res)

	return &res, err
}

// configuredItems removes the dynamic items from the result of a lookup when the result also holds an item that is not
// dynamic. RouterOS can list dynamic items with the name of a configured item: RouterOS 7.20 and later list a dynamic
// /ip/service row, with the name of the service, for each connection to that service.
func configuredItems(items []MikrotikItem) []MikrotikItem {
	var configured []MikrotikItem
	for _, item := range items {
		if item[KeyDynamic] != "true" {
			configured = append(configured, item)
		}
	}
	if len(configured) == 0 {
		return items
	}
	return configured
}

func ReadItemsFiltered(filter []string, resourcePath string, c Client) (*[]MikrotikItem, error) {
	if resourcePath == "" {
		return nil, errEmptyPath
	}

	// Filter format: name=value
	// REST query: name=value; name=value
	// API  query: ?=name=value; ?=name=value
	if c.GetTransport() == TransportAPI {
		for i, s := range filter {
			filter[i] = "?=" + s
		}
	}
	url := &URL{Path: resourcePath, Query: filter}

	var res []MikrotikItem
	err := c.SendRequest(crudRead, url, nil, &res)

	return &res, err
}

// ReadOrder returns the IDs of all items, in the order in which the router lists them.
func ReadOrder(resourcePath string, c Client) ([]string, error) {
	// A list with all fields takes much longer.
	query := ".proplist=.id"
	if c.GetTransport() == TransportAPI {
		query = "=" + query
	}

	var items []MikrotikItem
	if err := c.SendRequest(crudRead, &URL{Path: resourcePath, Query: []string{query}}, nil, &items); err != nil {
		return nil, err
	}

	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.GetID(Id)
	}
	return ids, nil
}

// UpdateItem changes an item and returns the item as RouterOS holds it after the change.
func UpdateItem(id *ItemId, resourcePath string, item MikrotikItem, c Client) (MikrotikItem, error) {
	if id.Value == "" {
		return nil, errEmptyId
	}
	if resourcePath == "" {
		return nil, errEmptyPath
	}

	if c.GetTransport() == TransportREST {
		// The reply of a PATCH request to /interface/vlan/*39 holds the updated item.
		res := MikrotikItem{}
		err := c.SendRequest(crudUpdate, &URL{Path: resourcePath + "/" + id.Value}, item, &res)
		return res, err
	}

	// The reply of an API set request holds no fields, so read the item back.
	item[".id"] = id.Value
	if err := c.SendRequest(crudUpdate, &URL{Path: resourcePath}, item, &MikrotikItem{}); err != nil {
		return nil, err
	}

	res, err := ReadItems(id, resourcePath, c)
	if err != nil {
		return nil, err
	}
	if len(*res) == 0 {
		return nil, fmt.Errorf("%v %v: %w", resourcePath, id.Value, errorNoLongerExists)
	}

	return (*res)[0], nil
}

// MoveItem moves an item to the position before the item destination.
func MoveItem(id, destination, resourcePath string, c Client) error {
	if c.GetTransport() == TransportREST {
		resourcePath += "/move"
	}

	return c.SendRequest(crudMove, &URL{Path: resourcePath}, MikrotikItem{"numbers": id, "destination": destination}, nil)
}

func DeleteItem(id *ItemId, resourcePath string, c Client) error {
	if id.Value == "" {
		return errEmptyId
	}
	if resourcePath == "" {
		return errEmptyPath
	}

	url := &URL{Path: resourcePath}

	if c.GetTransport() == TransportREST {
		// This method is used to delete the record with a specified ID from the menu encoded in the URL.
		// If the deletion has been succeeded, the server responds with an empty response.
		// For example, call to delete the record twice, on second call router will return 404 error.

		// /interface/vlan/*39
		url.Path += "/" + id.Value
	} else {
		url.Query = []string{"=.id=" + id.Value}
	}

	return c.SendRequest(crudDelete, url, nil, &MikrotikItem{})
}
