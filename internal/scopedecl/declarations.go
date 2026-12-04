package scopedecl

// Declarations is the single source of the per-resource authoritative scope —
// rendered into every resource page by Summary and asserted against the live
// provider schema by internal/provider/scope_declarations_test.go. Every
// registered resource has an entry, even an empty one: adding a resource
// without declaring its scope fails the suite.
//
// The reasons matter more than the lists. Immutable paths and Observes labels
// are derivable from the schema (and the test derives them); WHY a field is
// create-immutable, WHAT the platform may do to an observed field, and WHICH
// policy a platform-invented default carries are what the schema cannot say.
//
// Observes is deliberately selective, and its exclusion has a policy: plain
// lifecycle `status` fields are NOT labelled. They are the provider's
// reconciliation read-back doing its job — refresh picks the truth up by
// design — so a label would add noise without honesty. The labels are for
// the fields where out-of-band change or one-time-only issuance would
// otherwise surprise: platform-managed constructs, platform-assigned
// addresses, once-only secrets, platform-metered counters.
var Declarations = map[string]Decl{
	"frostmoln_apache_instance": {
		ImmutableWhy: "the managed offer has no in-place migration for it — a change re-creates the instance",
		Immutable: []Field{
			{Path: "php_enabled"},
			{Path: "php_version"},
			{Path: "require_tls", Why: "the TLS requirement (port 80 redirecting to https) is fixed at create (the platform refuses a change with require_tls_immutable); a change re-creates the instance, and an instance whose state predates the attribute is never replaced for it"},
			{Path: "subnet_id"},
			{Path: "version"},
			{Path: "vpc_id"},
		},
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "private_ip", Why: "platform-assigned from the subnet at create"},
			{Path: "public_ip", Why: "platform-allocated and attached when `public` is true"},
			{Path: "security_group_id", Why: "the platform creates and owns the managed group; reads succeed but every write is refused (`409 resource_in_use`), permanently"},
			{Path: "hostname", Why: "platform-derived at create from `name`'s DNS label, the VPC, tenant and organization; the only name the certificate carries, fixed for life, null on an instance built without TLS"},
		},
		Defaults: []PlatformDefault{
			maintenanceWindowDefault,
			{
				Name:   "security group provisioned for the managed web server",
				Policy: KeepWithDocs,
				Why:    "Platform-provisioned and platform-owned; do not import it as a `frostmoln_security_group` — applies including destroy are refused",
			},
		},
	},
	"frostmoln_api_key": {
		ImmutableWhy: "the key's expiry is fixed when it is minted",
		Immutable:    fields("expires_at"),
		Observes: []Field{
			tagsAllObserved,
			{Path: "key", Why: "returned once at create and never again — only this configuration's copy survives; a refresh cannot recover it"},
		},
	},
	"frostmoln_appgw_backend": {
		Observes:     []Field{tagsAllObserved},
		ImmutableWhy: "the API has no update route for a backend — a change destroys and re-creates it",
		Immutable:    fields("address", "gateway_id", "pool_id", "port", "source_id", "source_kind", "weight"),
	},
	"frostmoln_appgw_backend_authorization": {
		Observes: []Field{tagsAllObserved},
		Immutable: []Field{
			{Path: "adopt_existing", Why: "it decides whether this resource may take over an ingress rule that already exists — changing it changes what a destroy will do to other backends, so it is create-only"},
			{Path: "backend_id", Why: "the authorization is identified by its backend, pool, gateway and security group; changing one is a different authorization"},
			{Path: "gateway_id", Why: "the authorization is identified by its backend, pool, gateway and security group; changing one is a different authorization"},
			{Path: "pool_id", Why: "the authorization is identified by its backend, pool, gateway and security group; changing one is a different authorization"},
			{Path: "security_group_id", Why: "the authorization is identified by its backend, pool, gateway and security group; changing one is a different authorization"},
		},
	},
	"frostmoln_appgw_backend_pool": {
		Observes: []Field{tagsAllObserved},
		Immutable: []Field{
			{Path: "gateway_id", Why: "the pool belongs to its gateway; moving it is a different pool"},
			{Path: "name", Why: "the pool's name is its identity on the gateway"},
		},
	},
	"frostmoln_appgw_certificate": {
		Observes:     []Field{tagsAllObserved},
		ImmutableWhy: "certificate material and its name are fixed once uploaded — changing one uploads a new certificate",
		Immutable:    fields("chain_pem", "gateway_id", "name", "private_key_pem", "private_key_pem_wo_version"),
		EnactsExcept: []Field{
			{Path: "private_key_pem_wo", Why: "write-only: sent, never stored or read back — the `private_key_pem_wo_version` companion carries change detection"},
		},
	},
	"frostmoln_appgw_config_apply": {
		Immutable:    fields("gateway_id"),
		ImmutableWhy: "the apply belongs to its gateway",
	},
	"frostmoln_appgw_health_check": {
		ImmutableWhy: "the check belongs to its pool on its gateway; moving it is a different check",
		Immutable:    fields("gateway_id", "pool_id"),
	},
	"frostmoln_appgw_listener": {
		Observes:     []Field{tagsAllObserved},
		ImmutableWhy: "the API has no update route for a listener — the server registers POST, GET and DELETE and nothing else — so any change destroys and re-creates it",
		Immutable: fields("allowed_cidrs", "backend_pool_id", "default_certificate_id", "denied_cidrs",
			"gateway_id", "geo_block_mode", "geo_countries", "max_connections", "name", "port",
			"port_range_end", "protocol", "rate_limit_burst", "rate_limit_rps", "redirect_to_https",
			"sni_certificate_ids", "tls_cipher_profile", "tls_min_version"),
	},
	"frostmoln_appgw_route": {
		Observes:     []Field{tagsAllObserved},
		ImmutableWhy: "the API has no update route for a route — the server registers POST, GET and DELETE and nothing else — so any change destroys and re-creates it",
		Immutable: fields("action", "backend_pool_id", "gateway_id", "host", "listener_id", "name",
			"path", "path_match_type", "priority", "request_headers_remove", "request_headers_set",
			"response_headers_set", "rewrite_path_prefix"),
	},
	"frostmoln_appgw_waf_exclusion": {
		ImmutableWhy: "the exclusion is identified by its key within its policy; changing one is a different exclusion",
		Immutable:    fields("gateway_id", "policy_id", "rule_key"),
	},
	"frostmoln_appgw_waf_policy": {
		Observes: []Field{tagsAllObserved},
		Immutable: []Field{
			{Path: "gateway_id", Why: "the policy belongs to its gateway; moving it is a different policy"},
			{Path: "name", Why: "the policy's name is its identity on the gateway"},
			{Path: "scope", Why: "scope decides what the policy is COMPILED FROM — a gateway policy carries the managed ruleset, an overlay does not; the server's update body has no scope field at all"},
		},
	},
	"frostmoln_appgw_waf_policy_attachment": {
		ImmutableWhy: "the attachment is identified by where it attaches — gateway, listener or route; moving it is a different attachment (`policy_id` itself swaps in place)",
		Immutable:    fields("gateway_id", "listener_id", "route_id"),
	},
	"frostmoln_appgw_waf_policy_publication": {
		ImmutableWhy: "a publication belongs to its policy on its gateway",
		Immutable:    fields("gateway_id", "policy_id"),
	},
	"frostmoln_appgw_waf_rule": {
		ImmutableWhy: "the rule is identified by its key within its policy; changing one is a different rule",
		Immutable:    fields("gateway_id", "policy_id", "rule_key"),
	},
	"frostmoln_application_gateway": {
		ImmutableWhy: "the platform has no in-place migration for it — a change destroys and re-creates the gateway",
		Immutable:    fields("flavor_id", "public_ip_id", "public_ip_mode", "subnet_id", "vpc_id"),
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "public_ip", Why: "pool-allocated by the platform when the configuration names no `public_ip_id`"},
			{Path: "version", Why: "platform-managed: chosen by the server at create and upgraded by the platform, never by configuration"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_bucket": {
		Immutable: []Field{
			{Path: "name", Why: "the bucket's name IS its identity on the wire — buckets are addressed by name"},
			{Path: "region", Why: "the platform pins it at create; there is no in-place migration"},
			{Path: "storage_class", Why: "the platform pins it at create; there is no in-place migration"},
		},
		Observes: []Field{tagsAllObserved},
	},
	"frostmoln_bucket_cors_configuration": {
		ImmutableWhy: "the configuration document belongs to its bucket — the bucket IS the resource's identity",
		Immutable:    fields("bucket"),
	},
	"frostmoln_bucket_lifecycle_configuration": {
		ImmutableWhy: "the configuration document belongs to its bucket — the bucket IS the resource's identity",
		Immutable:    fields("bucket"),
	},
	"frostmoln_container_registry": {
		Observes: []Field{
			tagsAllObserved,
			{Path: "endpoint", Why: "platform-assigned when the registry is provisioned for the tenant"},
			{Path: "namespace", Why: "platform-assigned when the registry is provisioned for the tenant"},
			{Path: "storage_used_bytes", Why: "grows and shrinks as images are pushed and deleted — the platform meters it"},
		},
	},
	"frostmoln_container_registry_cache": {
		ImmutableWhy: "the cache's upstream and its credentials are fixed at create — a change re-creates the cache",
		Immutable:    fields("password", "password_wo_version", "upstream", "username"),
		Observes:     []Field{tagsAllObserved},
		EnactsExcept: []Field{
			{Path: "password_wo", Why: "write-only: sent, never stored or read back — the `password_wo_version` companion carries change detection"},
		},
	},
	"frostmoln_container_registry_credential": {
		ImmutableWhy: "a registry credential's name and capability are fixed when minted — a change replaces the credential and issues a new secret",
		Immutable:    fields("capability", "name"),
		Observes: []Field{
			tagsAllObserved,
			{Path: "secret", Why: "returned once at create and never again — a refresh cannot read it back"},
		},
	},
	"frostmoln_container_registry_retention": {},
	"frostmoln_dns_record": {
		ImmutableWhy: "a record is identified by its zone, name and type; changing one is a different record",
		Immutable:    fields("name", "type", "zone_id"),
		Observes:     []Field{tagsAllObserved},
	},
	"frostmoln_dns_zone": {
		ImmutableWhy: "the zone's name is its identity — the zone IS the name",
		Immutable:    fields("name"),
		Observes: []Field{
			tagsAllObserved,
			{Path: "name_servers", Why: "platform-assigned when the zone is created; delegate to these"},
			{Path: "serial", Why: "the platform bumps it on every record change, including changes made out of band"},
		},
	},
	"frostmoln_gateway": {
		ImmutableWhy: "a gateway belongs to its VPC; moving it is a new gateway",
		Immutable:    fields("vpc_id"),
		EnactsExcept: []Field{
			{Path: "acknowledge_connectivity_loss", Why: "an acknowledgement flag for a destroy that severs the VPC's connectivity — carried in state, not a platform setting the apply pushes"},
		},
		Observes: []Field{
			tagsAllObserved,
			{Path: "origin", Why: "records whether the gateway was declared or platform-attached (`implicit_public_ip`) — the platform set it, not the configuration"},
			{Path: "source_address", Why: "a platform-attached gateway carries whatever address the platform chose for it"},
		},
	},
	"frostmoln_iam_policy": {
		Observes: []Field{tagsAllObserved},
	},
	"frostmoln_iam_policy_attachment": {
		EnactsNone:   true,
		ImmutableWhy: "the attachment is identified by its policy and attachee; changing one is a different attachment",
		Immutable:    fields("attachee_id", "attachee_type", "policy_id"),
	},
	"frostmoln_image": {
		ImmutableWhy: "the image's content and format are fixed once imported — changing one imports a new image",
		Immutable:    fields("architecture", "container_format", "disk_format", "os_distro", "os_version", "source_file", "source_file_hash"),
		Observes:     []Field{tagsAllObserved},
	},
	"frostmoln_instance": {
		ImmutableWhy: "the platform has no in-place update for it — a change destroys and re-creates the instance",
		Immutable: []Field{
			{Path: "console_password"},
			{Path: "console_password_wo_version"},
			{Path: "image_id"},
			{Path: "instance_access", Why: "the in-guest agent is installed at first boot; enabling or disabling it later means a new instance"},
			{Path: "ssh_key_names"},
			{Path: "subnet_id"},
			{Path: "user_data", Why: "it runs at first boot only — changing it later cannot affect the running instance, so a change re-creates it"},
			{Path: "user_data_wo_version", Why: "it versions the first-boot user data — bumping it re-creates the instance so the new document runs"},
			{Path: "vpc_id"},
			{Path: "zone", Why: "the platform pins the zone at create; there is no in-place migration between zones"},
		},
		EnactsExcept: []Field{
			{Path: "console_password_wo", Why: "write-only: sent, never stored or read back — the `console_password_wo_version` companion carries change detection"},
			{Path: "user_data_wo", Why: "write-only: sent, never stored or read back — the `user_data_wo_version` companion carries change detection"},
		},
		Observes: []Field{
			tagsAllObserved,
			{Path: "private_ip", Why: "platform-assigned from the subnet at create"},
			{Path: "public_ip", Why: "platform-attached; an association made out of band is read back, not fought"},
			{Path: "hostname", Why: "platform-derived from `name` (its DNS label, unique per VPC); moves with a rename"},
			{Path: "fqdn", Why: "`hostname` plus the VPC's `dns_domain`; absent while the VPC has no domain, so a change to the VPC changes it"},
		},
	},
	"frostmoln_instance_port_security_groups": {
		ImmutableWhy: "the resource is identified by its instance and port; changing one is a different attachment",
		Immutable:    fields("instance_id", "port_id"),
	},
	"frostmoln_kubernetes_cluster": {
		ImmutableWhy: "the platform has no in-place migration for it — a change destroys and re-creates the cluster",
		Immutable: []Field{
			{Path: "control_plane_tier"},
			{Path: "initial_node_pool.flavor_id"},
			{Path: "initial_node_pool.labels", Why: "node labels are fixed when the pool is created; the platform applies them only as each node registers"},
			{Path: "initial_node_pool.name"},
			{Path: "initial_node_pool.taints", Why: "node taints are fixed when the pool is created; the platform applies them only as each node registers"},
			{Path: "public_ip_id", Why: "retained and deprecated: every new cluster's apiserver is a private VIP and the API refuses any value with a 400 — the attribute exists so a stale configuration is told so"},
			{Path: "region"},
			{Path: "subnet_id"},
			{Path: "vpc_id"},
		},
		EnactsExcept: []Field{
			{Path: "version", Why: "enacted by an in-place upgrade, one minor at a time, and never lowered (a lower value is warned about at plan and refused at apply, before anything changes); while it is set, a refresh does not raise it when the cluster was upgraded outside Terraform, and warns instead (unset, it follows the cluster once an apply has updated this resource)"},
			{Path: "addon_versions", Why: "a refresh reads a pin back only for an addon this attribute already names, and only when the platform can report pins (not while the cluster is still being created, or during a platform deployment or outage, when the recorded value is kept); a pin set outside Terraform for any other addon is neither read into state nor sent"},
		},
		Defaults: []PlatformDefault{
			{
				Name:   "maintenance window assigned at create when `maintenance_window` is unset",
				Policy: KeepWithDocs,
				Why:    "Every cluster has exactly one, so removing the attribute keeps the stored window; it only changes when you set another",
			},
		},
		Observes: []Field{
			{Path: "control_plane_version", Why: "the platform chooses Kubernetes patches and rolls them, in the maintenance window on a single control-plane node"},
			{Path: "endpoint", Why: "platform-issued once the apiserver is up"},
			{Path: "initial_node_pool.kubernetes_version", Why: "the platform chooses Kubernetes patches and rolls them in the maintenance window"},
			{Path: "kubeconfig", Why: "platform-issued once the apiserver is up"},
			{Path: "load_balancer_id", Why: "the platform provisions the load balancer the cluster rides on"},
		},
	},
	"frostmoln_kubernetes_node_pool": {
		Immutable: []Field{
			{Path: "cluster_id", Why: "the pool belongs to its cluster; moving it is a different pool"},
			{Path: "flavor_id", Why: "the platform does not re-flavor a pool in place"},
			{Path: "labels", Why: "node labels are fixed when the pool is created; the platform applies them only as each node registers"},
			{Path: "name", Why: "the pool's name is its identity within the cluster"},
			{Path: "taints", Why: "node taints are fixed when the pool is created; the platform applies them only as each node registers"},
		},
		Observes: []Field{
			{Path: "kubernetes_version", Why: "the platform chooses Kubernetes patches and rolls them in the maintenance window"},
		},
	},
	"frostmoln_launch_template": {
		EnactsExcept: []Field{
			{Path: "user_data_wo", Why: "write-only: sent, never stored or read back — the `user_data_wo_version` companion carries change detection"},
		},
		Observes: []Field{tagsAllObserved},
	},
	"frostmoln_lb_health_monitor": {
		ImmutableWhy: "the monitor's identity is its pool and check type; changing one is a different monitor",
		Immutable:    fields("load_balancer_id", "pool_id", "type"),
		Observes:     []Field{tagsAllObserved},
	},
	"frostmoln_lb_listener": {
		ImmutableWhy: "the listener's identity is its load balancer, protocol and port; changing one is a different listener",
		Immutable:    fields("load_balancer_id", "protocol", "protocol_port"),
		Observes:     []Field{tagsAllObserved},
	},
	"frostmoln_lb_member": {
		ImmutableWhy: "the member is identified by its pool and address:port; changing one is a different member",
		Immutable: []Field{
			{Path: "address"},
			{Path: "cross_vpc", Why: "an acknowledgement flag carried in state, never returned by the API — changing it between two known values forces a new member (a first apply that supplies it after import reconciles instead)"},
			{Path: "load_balancer_id"},
			{Path: "pool_id"},
			{Path: "protocol_port"},
			{Path: "subnet_id"},
		},
		Observes: []Field{tagsAllObserved},
	},
	"frostmoln_lb_pool": {
		ImmutableWhy: "the pool's identity is its listener, load balancer and protocol; changing one is a different pool",
		Immutable:    fields("listener_id", "load_balancer_id", "protocol"),
		Observes:     []Field{tagsAllObserved},
	},
	"frostmoln_load_balancer": {
		ImmutableWhy: "the platform has no in-place migration for it — a change destroys and re-creates the load balancer",
		Immutable:    fields("public_ip_id", "scheme", "subnet_id", "type", "vpc_id"),
		Observes: []Field{
			tagsAllObserved,
			{Path: "public_ip_address", Why: "platform-allocated when `scheme` is `public` and the configuration names no `public_ip_id`"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_messaging_instance": {
		ImmutableWhy: "the platform has no in-place migration for it — a change re-creates the instance",
		Immutable: []Field{
			{Path: "require_tls", Why: "the TLS requirement is fixed at create (the platform refuses a change with REQUIRE_TLS_IMMUTABLE); a change re-creates the instance, and an instance whose state predates the attribute is never replaced for it"},
			{Path: "type", Why: "the type is chosen at create — one type's instance does not become another's in place"},
			{Path: "subnet_id"},
			{Path: "version"},
			{Path: "vpc_id"},
		},
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "private_ip", Why: "platform-assigned from the subnet at create"},
			{Path: "tls_enabled", Why: "whether the platform issued the instance a certificate at create; false for an instance without a certificate"},
			{Path: "hostname", Why: "platform-derived at create from `name`'s DNS label, the VPC, tenant and organization; fixed for life (a rename does not move it), null on an instance without a certificate"},
			{Path: "public_name", Why: "platform-derived from the DNS label at create and frozen; present only while the instance has a public IP"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_messaging_permission": {
		ImmutableWhy: "a permission is identified by its instance, user and vhost; changing one is a different grant (the three regexes update in place)",
		Immutable:    fields("instance_id", "user", "vhost"),
	},
	"frostmoln_messaging_user": {
		ImmutableWhy: "a user is identified by its name on its instance, and the broker has no rename; changing either creates a new user with a new password",
		Immutable:    fields("instance_id", "name"),
		EnactsNone:   true,
		Observes: []Field{
			{Path: "password", Why: "generated by the platform and re-read on every refresh while the user is ready"},
		},
	},
	"frostmoln_messaging_vhost": {
		ImmutableWhy: "a vhost is identified by its name on its instance, and the broker has no rename; changing either creates a new, empty vhost and deletes every message in this one",
		Immutable:    fields("instance_id", "name"),
		EnactsNone:   true,
	},
	"frostmoln_mysql_backup": {
		Observes:     []Field{tagsAllObserved},
		ImmutableWhy: "a backup is a point-in-time artefact of its instance; changing one is a different backup",
		Immutable:    fields("instance_id", "name", "type"),
	},
	"frostmoln_mysql_instance": {
		ImmutableWhy: "the platform has no in-place migration for it — a change re-creates the instance",
		Immutable: []Field{
			{Path: "ha_enabled"},
			{Path: "require_tls", Why: "the TLS requirement is fixed at create (the platform refuses a change with REQUIRE_TLS_IMMUTABLE); a change re-creates the instance, and an instance whose state predates the attribute is never replaced for it"},
			{Path: "subnet_id"},
			{Path: "version"},
			{Path: "vpc_id"},
		},
		ImmutableWithoutReplace: []Field{
			{Path: "parameter_group_id", Why: "the platform stores the parameter group reference but its parameter-apply is an unimplemented stub — the values never reach the running server on create or on update, so any value is refused outright at plan and apply instead of recorded as intent that is not enacted"},
		},
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "private_ip", Why: "platform-assigned from the subnet at create"},
			{Path: "public_ip", Why: "platform-assigned where the offer exposes one"},
			{Path: "tls_enabled", Why: "whether the instance serves a Frostmoln-issued certificate: set when the platform issues one at create, false for an instance built before TLS"},
			{Path: "hostname", Why: "platform-derived at create from `name`'s DNS label, the VPC, tenant and organization; fixed for life (a rename does not move it), null on an instance built before TLS"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_mysql_read_replica": {
		ImmutableWhy: "a replica's source, name and flavor are fixed at create — a change re-creates the replica",
		Immutable:    fields("flavor_id", "instance_id", "name"),
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "replication_lag_bytes", Why: "the live replication position as the platform reports it — it moves continuously"},
			{Path: "require_tls", Why: "the primary's TLS requirement, inherited at create and fixed"},
			{Path: "tls_enabled", Why: "whether the platform issued the replica its own certificate at create; false for a replica built before TLS"},
			{Path: "hostname", Why: "platform-derived at create from the replica's `name`, the VPC, tenant and organization; fixed for life, null on a replica built before TLS"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_nginx_instance": {
		ImmutableWhy: "the managed offer has no in-place migration for it — a change re-creates the instance",
		Immutable: []Field{
			{Path: "php_enabled"},
			{Path: "php_version"},
			{Path: "require_tls", Why: "the TLS requirement (port 80 redirecting to https) is fixed at create (the platform refuses a change with require_tls_immutable); a change re-creates the instance, and an instance whose state predates the attribute is never replaced for it"},
			{Path: "subnet_id"},
			{Path: "version"},
			{Path: "vpc_id"},
		},
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "private_ip", Why: "platform-assigned from the subnet at create"},
			{Path: "public_ip", Why: "platform-allocated and attached when `public` is true"},
			{Path: "security_group_id", Why: "the platform creates and owns the managed group; reads succeed but every write is refused (`409 resource_in_use`), permanently"},
			{Path: "hostname", Why: "platform-derived at create from `name`'s DNS label, the VPC, tenant and organization; the only name the certificate carries, fixed for life, null on an instance built without TLS"},
		},
		Defaults: []PlatformDefault{
			maintenanceWindowDefault,
			{
				Name:   "security group provisioned for the managed web server",
				Policy: KeepWithDocs,
				Why:    "Platform-provisioned and platform-owned; do not import it as a `frostmoln_security_group` — applies including destroy are refused",
			},
		},
	},
	"frostmoln_postgres_backup": {
		Observes:     []Field{tagsAllObserved},
		ImmutableWhy: "a backup is a point-in-time artefact of its instance; changing one is a different backup",
		Immutable:    fields("instance_id", "name", "type"),
	},
	"frostmoln_postgres_instance": {
		ImmutableWhy: "the platform has no in-place migration for it — a change re-creates the instance",
		Immutable: []Field{
			{Path: "ha_enabled"},
			{Path: "require_tls", Why: "the TLS requirement is fixed at create (the platform refuses a change with REQUIRE_TLS_IMMUTABLE); a change re-creates the instance, and an instance whose state predates the attribute is never replaced for it"},
			{Path: "subnet_id"},
			{Path: "version"},
			{Path: "vpc_id"},
			{Path: "restore_from", Why: "(maintainer note: if TestScopeDeclarations reports this path is \"not an attribute of this resource\", the plan modifier was deleted, not the attribute renamed — the walk only records a nested object that carries its own modifiers) a restore is how the instance came into existence, not a setting on it — the platform never reports one back and nothing can re-run it in place, so changing it from one source or point in time to another can only mean a different database. Removing it clears the record in a single in-place update, and importing an instance that was restored records nothing — neither is a replacement"},
		},
		ImmutableWithoutReplace: []Field{
			{Path: "parameter_group_id", Why: "the platform stores the parameter group reference but its parameter-apply is an unimplemented stub — the values never reach the running server on create or on update, so any value is refused outright at plan and apply instead of recorded as intent that is not enacted"},
		},
		EnactsExcept: []Field{
			{Path: "restore_from.source_instance_id", Why: "create-time input recorded in state, not a setting the apply pushes — the restore reads it once and the platform has nothing to reconcile it against afterwards"},
			{Path: "restore_from.point_in_time", Why: "create-time input recorded in state, not a setting the apply pushes — the restore reads it once and the platform has nothing to reconcile it against afterwards"},
			{Path: "restore_from.backup_id", Why: "create-time input recorded in state, not a setting the apply pushes — the restore reads it once and the platform has nothing to reconcile it against afterwards"},
		},
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "private_ip", Why: "platform-assigned from the subnet at create"},
			{Path: "public_ip", Why: "platform-assigned where the offer exposes one"},
			{Path: "pitr_capable", Why: "stamped by the platform when the instance is created and never changed afterwards — it says whether point-in-time recovery can ever be turned on, which no configuration can grant"},
			{Path: "pitr_archive_paused_reason", Why: "the platform pauses write-ahead log archiving under the customer (a tenant storage cap, or a fleet-wide pause) and clears it again on its own"},
			{Path: "earliest_restorable_time", Why: "the platform moves it as write-ahead log is reaped and as newer base backups supersede older ones"},
			{Path: "latest_restorable_time", Why: "the platform advances it with every archived write-ahead log segment, continuously, whether or not anything is being applied"},
			{Path: "tls_enabled", Why: "whether the instance serves a Frostmoln-issued certificate: set when the platform issues one at create, false for an instance built before TLS; for a high-availability pair the platform clears and restores it across standby rebuilds"},
			{Path: "hostname", Why: "platform-derived at create from `name`'s DNS label, the VPC, tenant and organization; fixed for life (a rename does not move it), null on an instance built before TLS"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_postgres_read_replica": {
		ImmutableWhy: "a replica's source, name and flavor are fixed at create — a change re-creates the replica",
		Immutable:    fields("flavor_id", "instance_id", "name"),
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "replication_lag_bytes", Why: "the live replication position as the platform reports it — it moves continuously"},
			{Path: "require_tls", Why: "the primary's TLS requirement, inherited at create and fixed"},
			{Path: "tls_enabled", Why: "whether the platform issued the replica its own certificate at create; false for a replica built before TLS"},
			{Path: "hostname", Why: "platform-derived at create from the replica's `name`, the VPC, tenant and organization; fixed for life, null on a replica built before TLS"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_public_ip": {
		EnactsExcept: []Field{
			{Path: "acknowledge_address_loss", Why: "an acknowledgement flag for a destroy that would drop the address — carried in state, not a platform setting the apply pushes"},
		},
		Observes: []Field{
			tagsAllObserved,
			{Path: "address", Why: "platform-assigned at allocation"},
			{Path: "attachment.kind", Why: "the platform attaches addresses for load balancers, clusters and managed web servers under the customer — an attachment made out of band is read back, not fought"},
			{Path: "attachment.resource_id", Why: "the platform attaches addresses for load balancers, clusters and managed web servers under the customer — an attachment made out of band is read back, not fought"},
			{Path: "attachment.vpc_id", Why: "the platform attaches addresses for load balancers, clusters and managed web servers under the customer — an attachment made out of band is read back, not fought"},
		},
	},
	"frostmoln_public_ip_association": {
		EnactsNone:   true,
		ImmutableWhy: "the attachment is identified by its three endpoints — address, instance and port; changing one is a different attachment",
		Immutable:    fields("instance_id", "port_id", "public_ip_id"),
	},
	"frostmoln_redis_instance": {
		ImmutableWhy: "the platform has no in-place migration for it — a change re-creates the instance",
		Immutable: []Field{
			{Path: "require_tls", Why: "the TLS requirement is fixed at create (the platform refuses a change with REQUIRE_TLS_IMMUTABLE); a change re-creates the instance, and an instance whose state predates the attribute is never replaced for it"},
			{Path: "subnet_id"},
			{Path: "version"},
			{Path: "vpc_id"},
		},
		ImmutableWithoutReplace: []Field{
			{Path: "eviction_policy", Why: "the value reaches the running server only in the create render and no workflow re-renders it — a change is validated, stored and echoed while the running server keeps its previous behaviour, so it is warned about at plan and refused at apply; replace the instance to change it"},
			{Path: "persistence_mode", Why: "the value reaches the running server only in the create render and no workflow re-renders it — a change is validated, stored and echoed while the running server keeps its previous behaviour, so it is warned about at plan and refused at apply; replace the instance to change it"},
		},
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "private_ip", Why: "platform-assigned from the subnet at create"},
			{Path: "tls_enabled", Why: "whether the instance serves TLS on `tls_port` with a Frostmoln-issued certificate: set when the platform issues one at create, false for an instance built before TLS"},
			{Path: "hostname", Why: "platform-derived at create from `name`'s DNS label, the VPC, tenant and organization; fixed for life (a rename does not move it), null on an instance built before TLS"},
			{Path: "tls_port", Why: "the TLS listener (6380) while the instance serves TLS, null otherwise"},
			{Path: "port", Why: "the plaintext listener (6379), null when `require_tls` is true (the platform closes it)"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_s3_credential": {
		ImmutableWhy: "a credential's update route takes its tags alone — changing what it may do re-mints it and issues a new secret",
		Immutable:    fields("allowed_actions", "allowed_buckets", "description", "ip_whitelist", "name"),
		Observes: []Field{
			tagsAllObserved,
			{Path: "secret_access_key", Why: "returned once at create and never again — a refresh cannot read it back"},
		},
	},
	"frostmoln_scale_group": {
		Observes: []Field{
			tagsAllObserved,
			{Path: "current_size", Why: "the autoscaler moves it continuously under the customer — `desired_capacity` is the intent, this is the truth"},
		},
	},
	"frostmoln_secret": {
		ImmutableWhy: "the secret's name is its identity — unique per tenant",
		Immutable:    fields("name"),
		ImmutableWithoutReplace: []Field{
			{Path: "content_type", Why: "a delete is a soft delete and the name stays taken for the recovery window, so replacing would destroy the secret and then fail to re-create it under the same name — a change is warned about at plan and refused at apply instead"},
			{Path: "max_versions", Why: "a delete is a soft delete and the name stays taken for the recovery window, so replacing would destroy the secret and then fail to re-create it under the same name — a change is warned about at plan and refused at apply instead"},
			{Path: "recovery_window_days", Why: "a delete is a soft delete and the name stays taken for the recovery window, so replacing would destroy the secret and then fail to re-create it under the same name — a change is warned about at plan and refused at apply instead"},
		},
		EnactsExcept: []Field{
			{Path: "secret_value", Why: "sensitive: sent, never read back — new versions are what a change creates"},
			{Path: "secret_value_wo", Why: "write-only: sent, never stored or read back — the `secret_value_wo_version` companion carries change detection"},
		},
		Observes: []Field{tagsAllObserved},
	},
	"frostmoln_security_group": {
		ImmutableWhy: "the network API has no in-place update for it, so a change destroys and re-creates the group",
		Immutable:    fields("vpc_id"),
		EnactsExcept: []Field{
			{Path: "delete_default_egress", Why: "a create-time directive: it applies when the group is created, and changing it on an existing group is a documented no-op (the plan warns to that effect)"},
		},
		Defaults: []PlatformDefault{
			{
				Name:   "allow-all egress pair (IPv4 + IPv6, empty remote prefix, injected by the network service on every new group)",
				Policy: DeleteOnCreate,
				Why: "The pair is not load-bearing; `delete_default_egress = true` removes it at create " +
					"(opt-in today, the default flips to `true` at provider v2 with a deprecation notice ahead of it)",
			},
			{
				Name:   "the tenant's default security group (`is_default`)",
				Policy: KeepWithDocs,
				Why:    "Readable as the computed `is_default`; no `default_*` resource exists to adopt it today",
			},
		},
		Observes: []Field{tagsAllObserved},
	},
	"frostmoln_security_group_rule": {
		EnactsNone:   true,
		ImmutableWhy: "a rule has no in-place update — the platform registers POST and DELETE and nothing else — so a change destroys and re-creates it",
		Immutable: fields("description", "direction", "port_range_max", "port_range_min", "protocol",
			"remote_cidr", "remote_group_id", "security_group_id"),
	},
	"frostmoln_snapshot": {
		ImmutableWhy: "a snapshot's content is fixed when it is taken, and so are its name, description and source volume here — changing one destroys it and takes a new snapshot of the volume (its tags change in place)",
		Immutable:    fields("description", "name", "volume_id"),
		Observes:     []Field{tagsAllObserved},
	},
	"frostmoln_ssh_key": {
		ImmutableWhy: "the platform stores the key material under its name, and its update route takes tags alone — a change re-creates the key",
		Immutable:    fields("name", "public_key"),
		Observes:     []Field{tagsAllObserved},
	},
	"frostmoln_subnet": {
		ImmutableWhy: "the network service has no in-place update for it — a change destroys and re-creates the subnet",
		Immutable: []Field{
			{Path: "cidr"},
			{Path: "dns_servers"},
			{Path: "gateway_ip"},
			{Path: "vpc_id"},
			{Path: "zone", Why: "the platform pins the zone at create; there is no in-place migration between zones"},
		},
		Observes: []Field{tagsAllObserved},
	},
	"frostmoln_tag_color": {
		Immutable: []Field{
			{Path: "organization_id", Why: "a colour rule belongs to one organization and the platform has no move between organizations — a change deletes the rule and creates it in the other organization"},
		},
	},
	"frostmoln_tenant_default_tags": {
		EnactsExcept: []Field{
			{Path: "apply_to_existing_on_change", Why: "a behaviour flag carried in state, not a platform setting the apply pushes: it decides whether an apply that changes `tags` also adds the new defaults to the tenant's existing resources, and a refresh keeps it as configured"},
		},
		Defaults: []PlatformDefault{
			{
				Name:   "the tenant's default-tag set",
				Policy: AdoptAsManaged,
				Why: "Every tenant has exactly one set, empty until someone sets it in the portal, the fm CLI or here. " +
					"This resource adopts it: creating it replaces whatever set the tenant has (the apply warns, naming " +
					"the keys it replaced), every apply writes the whole set, and destroying it clears the set",
			},
		},
	},
	"frostmoln_valkey_instance": {
		ImmutableWhy: "the platform has no in-place migration for it — a change re-creates the instance",
		Immutable: []Field{
			{Path: "require_tls", Why: "the TLS requirement is fixed at create (the platform refuses a change with REQUIRE_TLS_IMMUTABLE); a change re-creates the instance, and an instance whose state predates the attribute is never replaced for it"},
			{Path: "subnet_id"},
			{Path: "version"},
			{Path: "vpc_id"},
		},
		ImmutableWithoutReplace: []Field{
			{Path: "eviction_policy", Why: "the value reaches the running server only in the create render and no workflow re-renders it — a change is validated, stored and echoed while the running server keeps its previous behaviour, so it is warned about at plan and refused at apply; replace the instance to change it"},
			{Path: "persistence_mode", Why: "the value reaches the running server only in the create render and no workflow re-renders it — a change is validated, stored and echoed while the running server keeps its previous behaviour, so it is warned about at plan and refused at apply; replace the instance to change it"},
		},
		Observes: []Field{
			imageVersionObserved,
			tagsAllObserved,
			{Path: "private_ip", Why: "platform-assigned from the subnet at create"},
			{Path: "tls_enabled", Why: "whether the instance serves TLS on `tls_port` with a Frostmoln-issued certificate: set when the platform issues one at create, false for an instance built before TLS"},
			{Path: "hostname", Why: "platform-derived at create from `name`'s DNS label, the VPC, tenant and organization; fixed for life (a rename does not move it), null on an instance built before TLS"},
			{Path: "tls_port", Why: "the TLS listener (6380) while the instance serves TLS, null otherwise"},
			{Path: "port", Why: "the plaintext listener (6379), null when `require_tls` is true (the platform closes it)"},
		},
		Defaults: []PlatformDefault{maintenanceWindowDefault},
	},
	"frostmoln_volume": {
		ImmutableWhy: "the platform has no in-place migration for it — re-typing, re-zoning or re-encrypting a volume means a new volume",
		Immutable: []Field{
			{Path: "encrypted"},
			{Path: "snapshot_id", Why: "a volume's origin is fixed at create"},
			{Path: "volume_type"},
			{Path: "zone", Why: "the platform pins the zone at create; there is no in-place migration between zones"},
		},
		Observes: []Field{tagsAllObserved},
	},
	"frostmoln_volume_attachment": {
		EnactsNone:   true,
		ImmutableWhy: "the attachment is identified by its volume, instance and device path; changing one is a different attachment",
		Immutable:    fields("device_path", "instance_id", "volume_id"),
	},
	"frostmoln_vpc": {
		ImmutableWhy: "the platform does not renumber a VPC in place",
		Immutable:    fields("cidr"),
		ImmutableWithoutReplace: []Field{
			{Path: "dns_label", Why: "the platform freezes the label at create and refuses any other value, and replacing a VPC destroys everything in it — so a change is warned about at plan and refused at apply instead (unset, the platform derives it from the name)"},
		},
		Defaults: []PlatformDefault{
			{
				Name:   "the tenant's default VPC (`is_default`)",
				Policy: KeepWithDocs,
				Why:    "Readable as the computed `is_default`; no `default_*` resource exists to adopt it today",
			},
		},
		Observes: []Field{
			tagsAllObserved,
			{Path: "dns_domain", Why: "platform-assigned from the DNS label and the tenant and organization; null until assigned, fixed once it is"},
		},
	},
	"frostmoln_vpc_route": {
		EnactsNone:   true,
		ImmutableWhy: "a route has no server-side identity beyond its destination and there is no in-place update for one, so a change destroys and re-creates the route",
		Immutable:    fields("destination", "next_hop", "vpc_id"),
		Defaults: []PlatformDefault{
			{
				Name:   "platform-owned VPC routes (the system routes DNS and managed services ride)",
				Policy: KeepWithDocs,
				Why: "Invisible by design — not listed, cannot be created, cannot be imported; the " +
					"`frostmoln_vpc_routes` data source sees exactly the tenant-visible table",
			},
		},
	},
	"frostmoln_webserver_domain": {
		Observes:     []Field{tagsAllObserved},
		ImmutableWhy: "the domain binding is identified by its name on its instance; changing one is a different binding",
		Immutable: []Field{
			{Path: "domain_name"},
			{Path: "instance_id"},
			{Path: "is_default"},
			{Path: "tls_enabled", Why: "the binding row is stored but nothing consumes it — no vhost is rendered from it and no certificate path exists, so `tls_enabled = true` promises TLS the platform does not serve on create or on update; the provider refuses it at plan time (leaving or clearing the flag plans fine, and a change that plans re-creates the inert row)"},
		},
	},
	"frostmoln_webserver_deployment": {
		ImmutableWhy: "the deployment belongs to its instance",
		Immutable:    fields("instance_id"),
		Observes: []Field{
			tagsAllObserved,
			{Path: "deploy_id", Why: "platform-issued for each deploy the pipeline runs"},
			{Path: "status", Why: "the platform's deploy pipeline moves it"},
		},
	},
	"frostmoln_workload_identity_binding": {
		ImmutableWhy: "the binding is identified by its cluster, namespace and service account; changing one is a different binding",
		Immutable:    fields("cluster_id", "namespace", "service_account"),
		Observes:     []Field{tagsAllObserved},
	},
}

// fields builds Immutable entries that share the resource-level ImmutableWhy.
func fields(paths ...string) []Field {
	out := make([]Field, 0, len(paths))
	for _, p := range paths {
		out = append(out, Field{Path: p})
	}
	return out
}

// tagsAllObserved is the Observes label every taggable resource carries:
// tags_all is where keys set outside the configuration land, and they are kept
// rather than fought (internal/tftags).
// imageVersionObserved labels a managed offer's image_version: the platform moves it
// inside the resource's maintenance window (MANAGED-OFFER-IMAGE-UPDATE-PLAN).
var imageVersionObserved = Field{
	Path: "image_version",
	Why:  "the platform replaces the server with one on a newer platform image inside `maintenance_window`, without an apply",
}

// maintenanceWindowDefault is the policy on the window a managed offer gets when
// `maintenance_window` is unset.
var maintenanceWindowDefault = PlatformDefault{
	Name:   "maintenance window assigned at create when `maintenance_window` is unset (`nightly`, 02:00-03:00 `Europe/Stockholm`)",
	Policy: KeepWithDocs,
	Why:    "Every resource has exactly one, so removing the block keeps the stored window; it only changes when you set another",
}

var tagsAllObserved = Field{
	Path: "tags_all",
	Why: "keys set outside Terraform — in the portal, by the fm CLI, or stamped by the platform — appear only " +
		"here and are kept on every apply, never removed",
}
