package routeros

// PropFirewallMatchers lists the matchers and the NAT targets of a firewall rule as set/unset fields. RouterOS leaves a
// field that is not set out of its reply, so the plan shows a field that was cleared on the router. A rule without its
// dst-port, for example, matches every port. A resource ignores the fields that are not in its schema.
var PropFirewallMatchers = PropSetUnsetFields(
	"connection_bytes", "connection_limit", "connection_mark", "connection_nat_state", "connection_rate",
	"connection_state", "connection_type", "content", "dscp", "dst_address", "dst_address_list", "dst_address_type",
	"dst_limit", "dst_port", "headers", "hop_limit", "hotspot", "icmp_options", "in_bridge_port", "in_bridge_port_list",
	"in_interface", "in_interface_list", "ingress_priority", "ipsec_policy", "ipv4_options", "layer7_protocol", "limit",
	"nth", "out_bridge_port", "out_bridge_port_list", "out_interface", "out_interface_list", "packet_mark",
	"packet_size", "per_connection_classifier", "port", "priority", "protocol", "psd", "random", "route_dst",
	"routing_mark", "routing_table", "src_address", "src_address_list", "src_address_type", "src_mac_address",
	"src_port", "tcp_flags", "tcp_mss", "time", "tls_host", "to_address", "to_addresses", "to_ports", "ttl",
)
