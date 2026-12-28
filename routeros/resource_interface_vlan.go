package routeros

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ResourceInterfaceVlan https://help.mikrotik.com/docs/spaces/ROS/pages/88014957/VLAN
func ResourceInterfaceVlan() *schema.Resource {
	resSchema := map[string]*schema.Schema{
		MetaResourcePath:   PropResourcePath("/interface/vlan"),
		MetaSetUnsetFields: PropSetUnsetFields("forced_mac_address"),
		MetaId:             PropId(Id),

		KeyArp:        PropArpRw,
		KeyArpAccept:  PropArpAcceptRw(),
		KeyArpTimeout: PropArpTimeoutRw,
		KeyComment:    PropCommentRw,
		KeyDisabled:   PropDisabledRw,
		"forced_mac_address": {
			Type:     schema.TypeString,
			Optional: true,
			Description: "Static MAC address to use instead of the one of the parent interface." +
				" Available in RouterOS starting from version 7.25.",
			DiffSuppressFunc: MacAddressEqual,
		},
		KeyInterface: PropInterfaceRw,
		KeyL2Mtu:     PropL2MtuRo,
		"l3_hw_offloading": {
			Type:     schema.TypeBool,
			Optional: true,
			Computed: true,
			Description: "Enables or disables L3 hardware offloading for the VLAN interface, on by default. Only for " +
				"devices that support it. Available in RouterOS starting from version 7.21.",
		},
		KeyLoopProtect:             PropLoopProtectRw,
		KeyLoopProtectDisableTime:  PropLoopProtectDisableTimeRw,
		KeyLoopProtectSendInterval: PropLoopProtectSendIntervalRw,
		KeyLoopProtectStatus:       PropLoopProtectStatusRo,
		KeyMacAddress:              PropMacAddressRo,
		KeyMtu:                     PropMtuRw(),
		"mvrp": {
			Type:     schema.TypeBool,
			Optional: true,
			//Default:  false,
			Description: "Specifies whether this VLAN should declare its attributes through Multiple VLAN Registration Protocol (MVRP) as an applicant (available since RouterOS 7.15). " +
				"It can be used to register the VLAN with connected bridges that support MVRP. " +
				"This property only has an effect when use-service-tag is disabled.",
			DiffSuppressFunc: AlwaysPresentNotUserProvided,
		},
		KeyName:    PropNameForceNewRw,
		KeyRunning: PropRunningRo,
		"use_service_tag": {
			Type:     schema.TypeBool,
			Optional: true,
		},
		KeyHwOffloaded: {
			Type:     schema.TypeBool,
			Optional: true,
		},
		KeyVlanId: PropVlanIdRw("Virtual LAN identifier or tag that is used to distinguish VLANs. Must be equal for all computers that belong to the same VLAN.", false),
	}

	return &schema.Resource{
		CreateContext: DefaultCreate(resSchema),
		ReadContext:   DefaultRead(resSchema),
		UpdateContext: DefaultUpdate(resSchema),
		DeleteContext: DefaultDelete(resSchema),
		CustomizeDiff: planWithRouter(resSchema[MetaResourcePath].Default.(string), "l3_hw_offloading",
			defaultOfBool(resSchema[MetaResourcePath].Default.(string), "l3_hw_offloading")),

		Importer: &schema.ResourceImporter{
			StateContext: ImportStateCustomContext(resSchema),
		},

		SchemaVersion: 1,
		StateUpgraders: []schema.StateUpgrader{
			{
				Type:    ResourceInterfaceVlanV0().CoreConfigSchema().ImpliedType(),
				Upgrade: stateMigrationNameToId(resSchema[MetaResourcePath].Default.(string)),
				Version: 0,
			},
		},

		Schema: resSchema,
	}
}
