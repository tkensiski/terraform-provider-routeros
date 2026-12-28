# Terraform Provider RouterOS

![module testing workflow](https://github.com/the-maldridge/terraform-provider-routeros/actions/workflows/release.yml/badge.svg?branch=master)

## About this fork

This is a fork of [terraform-routeros/terraform-provider-routeros](https://github.com/terraform-routeros/terraform-provider-routeros), made because of a lack of upstream activity.

> [!IMPORTANT]
> **This fork is developed with extensive use of agentic (AI) tooling.** Take that into account when deciding whether to use it, and review plans carefully before applying them to your routers.

> [!WARNING]
> **Testing is done on real hardware running long-term (LTS) releases of RouterOS. Other RouterOS versions are not tested.**

### Switching from the upstream provider

Change the `source` in `required_providers` to `the-maldridge/routeros`, then update your existing state:

```shell
terraform state replace-provider terraform-routeros/routeros the-maldridge/routeros
terraform init
```

## Upgrading from release 1.100.0 or earlier

**Note**: These releases could ignore `place_before` when one apply created some rules and updated others. RouterOS then added the new rules at the end of the list, and the apply reported no error. This affected these resources:
* `routeros_interface_bridge_filter`
* `routeros_ip_firewall_filter`, `routeros_ip_firewall_mangle`, `routeros_ip_firewall_nat` and `routeros_ip_firewall_raw`
* `routeros_ipv6_firewall_mangle` and `routeros_ipv6_firewall_nat`

After the upgrade, the plan shows `place_before` for each rule that stands after the rule that it names. The apply moves the rule and does not delete it:

```
  # routeros_ip_firewall_filter.accept_dns will be updated in-place
  ~ resource "routeros_ip_firewall_filter" "accept_dns" {
      + place_before = "*5"
    }

  # routeros_ipv6_firewall_mangle.mark_video will be updated in-place
  ~ resource "routeros_ipv6_firewall_mangle" "mark_video" {
      + place_before = "*A"
    }
```

Read this plan before you apply it, because the order of the rules decides which traffic the router accepts. To keep the current order, remove `place_before` from the rule.

If [`routeros_move_items`](docs/resources/move_items.md) also orders these rules, its `sequence` must agree with `place_before`. If they disagree, the plan is never empty.

## Upgrading from releases before 1.43

**Note**: In release 1.43, the resource schemas have been changed:
* `routeros_routing_bgp_connection`
* `routeros_ipv6_neighbor_discovery`
* `routeros_interface_wireguard_peer`

For the first two to work correctly, you must remove the resource state (`terraform state rm <name>`) and import it again (`terraform import [options] <name> <id>`).

## Purpose

This provider allows you to configure Mikrotik routers using [old API](https://help.mikrotik.com/docs/display/ROS/API) or [REST API](https://help.mikrotik.com/docs/display/ROS/REST+API), using or not using TLS.
Only RouterOS 7.x is supported; see [About this fork](#about-this-fork) for what is tested.

From version 1.0.0, the provider has been rewritten by [vaerh](https://github.com/vaerh), and their [fork](https://github.com/vaerh/terraform-provider-routeros) has now been merged. This version drastically improves adding new endpoints to the provider, enabling significantly easier development. [vaerh](https://github.com/vaerh) was added as a maintainer of the upstream project.

_We are not affiliated in any way with Mikrotik or the development of RouterOS_
## Using the provider

To get started with the provider, you first need to enable the REST API on your router. [You can follow the Mikrotik documentation on this](https://help.mikrotik.com/docs/display/ROS/REST+API), but the gist is to create an SSL cert (in `/system/certificates`) and enable the `web-ssl` service (in `/ip/services`) which uses that certificate. After that, include the following in your Terraform manifests:

```terraform
terraform {
  required_providers {
    routeros = {
      source = "the-maldridge/routeros"
    }
  }
}

provider "routeros" {
  hosturl  = "(http|https|api|apis)://my.router.local[:port]"
  username = "my_username"
  password = "my_super_secret_password"
}

```

For more in-depth documentation about each of the resources and datasources, please read the [documentation on Hashicorp's Provider registry](https://registry.terraform.io/providers/the-maldridge/routeros/latest/docs)

## Changelog

For a detailed changelog, please see the [changelog.md](CHANGELOG.md).

## Contributing
This version of the module greatly simplifies the process of adding new resources.
You are welcome!

### Testing

You can build the provider locally to test fixes by following these intructions:
- Build and copy the provider where Terraform reads it
```
go build *.go && \
mkdir -p ~/.terraform.d/plugins/terraform.local/local/routeros/1.0.0/$(uname -s | tr '[:upper:]' '[:lower:]')_$(uname -m) && \
mv main ~/.terraform.d/plugins/terraform.local/local/routeros/1.0.0/$(uname -s | tr '[:upper:]' '[:lower:]')_$(uname -m)/terraform-provider-routeros_v1.0.0
```
- Change provider from 
```hcl
required_providers {
  routeros = {
    source  = "the-maldridge/routeros"
    version = "1.85.1"
  }
}
```

to
```hcl
required_providers {
  routeros = {
    source  = "terraform.local/local/routeros"
    version = "1.0.0"
  }
}
```
- Clean your providers, init and apply
- Alternatively, you can edit/create ~/.terraformrc add add a provider installation block like:
```hcl
provider_installation {
  dev_overrides {
     "the-maldridge/routeros" = "/path/to/your/git/clone"
  }

  direct {
  }
}
```

and then build the provider using
```
go build -o terraform-provider-routeros *.go
```
in order for Terraform to find it.

### Fixing RouterOS property drift

Sometimes RouterOS might introduce a breaking change on a property. You can easilfy contribute to the provider by following these intructions:

- Edit `routeros/mikrotik_resource_drift.yaml`. Add the resource used as well as the old property name and the new one
- Perform the generator. It should edit file `routeros/mikrotik_resource_drift.go`.
```bash
cd routeros/
go run ../tools/drift/main.go
```
- Submit your changes!

[Here](https://github.com/terraform-routeros/terraform-provider-routeros/pull/758/files) is a example of pull request.
