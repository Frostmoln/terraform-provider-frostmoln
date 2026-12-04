# An l7 load balancer.
#
# type is ForceNew: there is no in-place migration between the
# l7 (default; terminates HTTP/HTTPS and TLS, can insert headers) and l4
# (TCP/UDP/SCTP only, preserves the client source IP) types. Switching types
# destroys and recreates the load balancer. Choose l7 unless you specifically
# need the source-IP-preserving L4 behaviour.
#
# Import IDs for the load balancer and its child resources:
#   frostmoln_load_balancer:    <lb_id>
#   frostmoln_lb_listener:      <lb_id>/<listener_id>
#   frostmoln_lb_pool:          <lb_id>/<pool_id>
#   frostmoln_lb_member:        <lb_id>/<pool_id>/<member_id>
#   frostmoln_lb_health_monitor:<lb_id>/<pool_id>
resource "frostmoln_load_balancer" "web" {
  name      = "web-lb"
  vpc_id    = frostmoln_vpc.main.id
  subnet_id = frostmoln_subnet.public.id
  type      = "l7"

  description = "Internal ingress load balancer (private VIP only — the default scheme)"

  tags = {
    environment = "production"
  }

  # When the platform may update the load balancer (l7 only), such as moving it onto a newer platform
  # image (image_version). Omit the block for the default: nightly 02:00-03:00
  # Europe/Stockholm. Removing it later keeps the stored window.
  maintenance_window = {
    mode       = "nightly"
    start_time = "01:00"
  }
}

# A PUBLIC load balancer: attach a pre-allocated, unassociated public IP to
# the VIP for external reachability. scheme and public_ip_id are ForceNew
# (there is no in-place internal<->public migration). public_ip_id is REQUIRED
# when scheme = "public" and must be omitted when scheme = "internal".
resource "frostmoln_public_ip" "ingress" {}

# The depends_on is not decoration. Attaching the address makes this load
# balancer depend on the VPC having a gateway, and nothing here refers to
# frostmoln_gateway, so Terraform runs the two concurrently: on teardown the
# gateway can go first and its delete is refused (GATEWAY_IN_USE), stopping the
# destroy half way. Point it at the gateway resource, on the LOAD BALANCER —
# written the other way about it reverses the order and fails every time.
resource "frostmoln_load_balancer" "public_web" {
  name         = "public-web-lb"
  vpc_id       = frostmoln_vpc.main.id
  subnet_id    = frostmoln_subnet.public.id
  scheme       = "public"
  public_ip_id = frostmoln_public_ip.ingress.id

  # public_ip_address is computed (the attached public IP's address).

  depends_on = [frostmoln_gateway.main]
}
