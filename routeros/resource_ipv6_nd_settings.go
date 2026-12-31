package routeros

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

/*
{
  "router-advertisement-ignored-options": "",
  "router-advertisement-route-distance": "1"
}
*/

// ResourceIpv6NdSettings https://manual.mikrotik.com/docs/cli-reference/ipv6/nd/settings/
func ResourceIpv6NdSettings() *schema.Resource {
	resSchema := map[string]*schema.Schema{
		MetaResourcePath: PropResourcePath("/ipv6/nd/settings"),
		MetaId:           PropId(Id),

		"router_advertisement_ignored_options": {
			Type:     schema.TypeSet,
			Optional: true,
			Description: "Options of a received router advertisement that the router ignores: `dns` (the DNS servers) " +
				"and `mtu`. By default, the router ignores none. Available in RouterOS starting from version 7.23.",
			Elem: &schema.Schema{
				Type:         schema.TypeString,
				ValidateFunc: validation.StringInSlice([]string{"dns", "mtu"}, false),
			},
		},
		"router_advertisement_route_distance": {
			Type:     schema.TypeInt,
			Optional: true,
			Description: "Distance of the default route that the router installs from a received router " +
				"advertisement. Available in RouterOS starting from version 7.23.",
			ValidateFunc:     validation.IntBetween(1, 255),
			DiffSuppressFunc: AlwaysPresentNotUserProvided,
		},
	}

	return &schema.Resource{
		CreateContext: DefaultSystemCreate(resSchema),
		ReadContext:   DefaultSystemRead(resSchema),
		UpdateContext: DefaultSystemUpdate(resSchema),
		DeleteContext: DefaultSystemDelete(resSchema),

		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: resSchema,
	}
}
