resource "routeros_ipv6_nd_settings" "settings" {
  router_advertisement_ignored_options = ["dns", "mtu"]
}
