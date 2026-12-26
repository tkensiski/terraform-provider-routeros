package routeros

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

/*
  {
    ".id": "*0",
    "dynamic": "true",
    "fib": "",
    "invalid": "false",
    "name": "main"
  },
*/

// https://help.mikrotik.com/docs/display/ROS/Policy+Routing
func ResourceRoutingTable() *schema.Resource {
	resSchema := map[string]*schema.Schema{
		MetaResourcePath:   PropResourcePath("/routing/table"),
		MetaId:             PropId(Id),
		MetaSetUnsetFields: PropSetUnsetFields("fib"),

		KeyComment:  PropCommentRw,
		KeyDisabled: PropDisabledRw,
		KeyDynamic:  PropDynamicRo,
		"fib": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     true,
			ForceNew:    true,
			Description: "fib parameter should be specified if the routing table is intended to push routes to the FIB.",
		},
		KeyInvalid: PropInvalidRo,
		"name": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: "Routing table name.",
		},
	}

	return &schema.Resource{
		CreateContext: DefaultCreate(resSchema),
		ReadContext:   DefaultRead(resSchema),
		UpdateContext: DefaultUpdate(resSchema),
		DeleteContext: DefaultDelete(resSchema),

		Importer: &schema.ResourceImporter{
			StateContext: ImportStateCustomContext(resSchema),
		},

		Schema: resSchema,
	}
}
