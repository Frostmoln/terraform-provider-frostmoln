# Changelog

All notable changes to this project will be documented in this file.

## [0.108.0] - 2026-12-04

### 🚀 Features

- Maintenance_window and image_version on the managed offers (#963)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.64 (#949)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.65 (#953)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.66 (#957)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.67 (#961)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.21.0 (#947)
- *(deps)* Update dependency frostmoln/workflows to v0.22.0 (#950)
- *(deps)* Update dependency frostmoln/workflows to v0.22.1 (#955)
- *(deps)* Update dependency frostmoln/workflows to v0.23.0 (#959)

## [0.107.4] - 2026-12-02

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.63 (#943)
- *(kubernetes_cluster)* Maintenance_window says worker replacement drains (#945)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.20.0 (#941)

## [0.107.3] - 2026-11-30

### 🐛 Bug Fixes

- *(kubernetes_node_pool)* Drained removals wait 2h by default, and node_count says what a scale-down and a pool delete do (#931)

## [0.107.2] - 2026-11-30

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.62 (#934)
- *(test)* Make the create-timeout adopt tests' listed flag atomic (#936)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.18.1 (#932)
- *(deps)* Update dependency frostmoln/workflows to v0.19.0 (#938)

## [0.107.1] - 2026-11-27

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.61 (#927)
- *(kubernetes-cluster)* Tell an add-on refusal apart from a bad upgrade target (#929)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.18.0 (#925)

## [0.107.0] - 2026-11-27

### 🚀 Features

- *(kubernetes_cluster)* Window_ended upgrade pause diagnostic (#920)

## [0.106.0] - 2026-11-26

### 🚀 Features

- *(image,flavor)* Min_disk_bytes and disk_bytes at the true size (#922)

### 🐛 Bug Fixes

- *(dns_record)* Keep a quoted CAA value's configured spelling (#919)

## [0.105.0] - 2026-11-26

### 🚀 Features

- *(storage)* Add size_bytes and state sizes as GB (10^9 bytes) (#917)

## [0.104.0] - 2026-11-25

### 🚀 Features

- *(kubernetes_cluster)* Say who may upgrade, and refuse a 403 upgrade with a clear diagnostic (#915)

## [0.103.1] - 2026-11-24

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.59 (#889)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.60 (#893)
- *(kubernetes_cluster)* A version change is never reported as a replacement (#913)

### 📚 Documentation

- *(postgres_instance)* Pitr_enabled works on high-availability instances (#911)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.17.3 (#891)
- *(deps)* Update module github.com/yuin/goldmark to v1.7.17 [security] (#896)
- *(deps)* Update module golang.org/x/sys to v0.44.0 [security] (#900)
- *(deps)* Update module golang.org/x/crypto to v0.59.0 [security] (#897)
- *(deps)* Update module google.golang.org/grpc to v1.83.1 [security] (#902)
- *(deps)* Update dependency goreleaser/goreleaser to v2.20.3 (#908)
- *(deps)* Update module google.golang.org/grpc to v1.83.2 [security] (#907)

## [0.103.0] - 2026-11-20

### 🚀 Features

- *(kubernetes_cluster)* Upgrade version in place, never replace (#887)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.17.2 (#885)

## [0.102.1] - 2026-11-19

### 📚 Documentation

- *(kubernetes_cluster)* The maintenance window is in force (#883)

## [0.102.0] - 2026-11-19

### 🚀 Features

- *(kubernetes)* Node pool labels and taints (#881)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.58 (#879)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.17.1 (#877)

## [0.101.0] - 2026-11-18

### 🚀 Features

- *(kubernetes_cluster_addons)* Readiness attribute (#875)

## [0.100.3] - 2026-11-18

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.54 (#856)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.55 (#859)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.56 (#865)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.57 (#871)

### 📚 Documentation

- Point fm hints at fm network load-balancer and fm network appgw (#873)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.16.15 (#853)
- *(deps)* Update dependency frostmoln/workflows to v0.16.16 (#855)
- *(deps)* Update dependency goreleaser/goreleaser to v2.20.2 (#861)
- *(deps)* Update dependency frostmoln/workflows to v0.16.17 (#863)
- *(pubid)* Drop the never-minted earlier Kontor kinds from the kinds copy (#867)
- *(deps)* Update dependency frostmoln/workflows to v0.17.0 (#869)

## [0.100.2] - 2026-11-14

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.52 (#842)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.53 (#845)

### 📚 Documentation

- *(kubernetes)* Describe the version list as it is since kubernetes v6.29.0 (#851)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.16.14 (#841)
- *(deps)* Update dependency goreleaser/goreleaser to v2.20.1 (#847)
- *(deps)* Update dependency hashicorp/terraform to v1.17.2 (#849)

## [0.100.1] - 2026-11-13

### 📚 Documentation

- Trim CLAUDE.md to purpose and non-obvious traps (#837)
- *(postgres_instance)* Raise timeouts.create for a restore_from restore (#839)

## [0.100.0] - 2026-11-13

### 🚀 Features

- *(kubernetes)* Expose running control-plane and node-pool patch versions (#834)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.47 (#817)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.48 (#824)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.49 (#827)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.50 (#831)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.16.9 (#815)
- Purge NordicLight naming (#819)
- *(deps)* Update dependency frostmoln/workflows to v0.16.10 (#821)
- *(deps)* Update dependency frostmoln/workflows to v0.16.11 (#823)
- *(deps)* Update dependency frostmoln/workflows to v0.16.12 (#829)
- *(deps)* Update dependency frostmoln/workflows to v0.16.13 (#833)

## [0.99.4] - 2026-11-10

### 📚 Documentation

- *(kubernetes_versions)* Document the five-value status vocabulary (#813)

## [0.99.3] - 2026-11-09

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.42 (#794)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.43 (#797)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.44 (#802)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.45 (#805)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.46 (#811)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.16.5 (#793)
- *(deps)* Update dependency frostmoln/workflows to v0.16.6 (#799)
- *(deps)* Update dependency frostmoln/workflows to v0.16.7 (#801)
- *(deps)* Update dependency goreleaser/goreleaser to v2.20.0 (#807)
- *(deps)* Update dependency frostmoln/workflows to v0.16.8 (#809)

## [0.99.2] - 2026-11-05

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.16.4 (#791)

## [0.99.1] - 2026-11-03

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.41 (#787)

### 📚 Documentation

- *(kubernetes-cluster)* Pending is computed while enforced is false (#789)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.16.2 (#785)

## [0.99.0] - 2026-11-02

### 🚀 Features

- *(kubernetes_cluster)* Add maintenance_window, sent only when it changes (#779)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.35 (#759)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.36 (#763)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.37 (#767)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.38 (#771)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.39 (#775)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.40 (#782)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency hashicorp/terraform to v1.17.0 (#755)
- *(deps)* Update dependency frostmoln/workflows to v0.14.8 (#757)
- *(deps)* Update dependency frostmoln/workflows to v0.14.9 (#761)
- *(deps)* Update dependency frostmoln/workflows to v0.15.0 (#765)
- *(ai-review)* Run the shared AI PR review (#769)
- *(deps)* Update dependency frostmoln/workflows to v0.15.1 (#773)
- *(deps)* Update dependency hashicorp/terraform to v1.17.1 (#777)
- *(deps)* Update dependency frostmoln/workflows to v0.16.1 (#780)

## [0.98.5] - 2026-10-23

### 🐛 Bug Fixes

- *(ci)* Pin the goreleaser v2.19.0 digest (#753)

## [0.98.4] - 2026-10-23

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency goreleaser/goreleaser to v2.19.0 (#751)

## [0.98.3] - 2026-10-23

### 🐛 Bug Fixes

- *(ci)* Pin the goreleaser v2.18.3 digest (#749)

## [0.98.2] - 2026-10-23

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.33 (#737)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.34 (#741)
- *(vpc)* Retire enable_dns_hostnames (#747)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.14.7 (#739)
- *(deps)* Update dependency goreleaser/goreleaser to v2.18.3 (#743)
- *(deps)* Update dependency hashicorp/terraform to v1.16.6 (#744)

## [0.98.1] - 2026-10-22

### 🐛 Bug Fixes

- *(bucket)* Keep the last known versioning when the platform could not read it (#733)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.14.6 (#734)

## [0.98.0] - 2026-10-22

### 🚀 Features

- *(load_balancer)* [**breaking**] Retire flavor_id; customers choose only type (#731)

## [0.97.0] - 2026-10-21

### 🚀 Features

- *(tls)* MySQL, Redis/Valkey and webserver TLS (Phases 4c/4d/4e) (#729)

## [0.96.1] - 2026-10-21

### 🐛 Bug Fixes

- *(webserver)* Tls_enabled is read-only until TLS is served (01a10bc7) (#727)

## [0.96.0] - 2026-10-21

### 🚀 Features

- *(api_key)* Retire flat scopes — deprecation + apply-time migration diagnostic (retire-scopes step 3) (#725)

## [0.95.0] - 2026-10-21

### 🚀 Features

- *(postgres)* Require_tls, tls_enabled, hostname (Phase 4b) (#723)

## [0.94.0] - 2026-10-21

### 🚀 Features

- *(bucket)* Manage acl (private | public-read) on frostmoln_bucket (#721)

## [0.93.0] - 2026-10-21

### 🚀 Features

- *(iam)* WI binding scopes retired — scopes attr Optional+deprecated, apply-time migration diagnostic (retire-scopes step 2) (#718)

## [0.92.0] - 2026-10-21

### 🚀 Features

- *(messaging)* RequireTls (TLS required by default) - no plaintext endpoint for TLS-required instances (#717)

## [0.91.0] - 2026-10-21

### 🚀 Features

- *(messaging)* TLS fields (tlsEnabled, hostname, server-built URIs), DNS-name 409 (#715)

## [0.90.0] - 2026-10-20

### 🚀 Features

- *(vpc,instance)* Internal DNS attributes (dns_label, dns_domain, enable_dns_hostnames, hostname, fqdn) (#713)

## [0.89.0] - 2026-10-20

### 🚀 Features

- *(datasource)* Frostmoln_ca_bundle data source (#709)

### 📚 Documentation

- *(guides)* Drop the 0.87 rollback advice now that 0.88.0 is required (#711)

## [0.88.0] - 2026-10-20

### 🚀 Features

- [**breaking**] Public ids in state; for_each keys and sorted count lists of ids re-key and REPLACE - add moved blocks first (guides/public-ids-upgrade) (#706)

## [0.87.7] - 2026-10-20

### 🐛 Bug Fixes

- *(volume)* Send snapshot_id under the key the create API accepts (#705)

## [0.87.6] - 2026-10-20

### 🐛 Bug Fixes

- *(client)* Keep resource ids as UUIDs when the API default changes (#703)

## [0.87.5] - 2026-10-19

### 🐛 Bug Fixes

- *(release)* Publish the CHANGELOG section as the GitHub Release body (#701)

## [0.87.4] - 2026-10-19

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.32 (#697)
- *(iam_policy)* Compare policy documents with FRN ids in either form (#699)

## [0.87.3] - 2026-10-19

### 🐛 Bug Fixes

- *(auth)* Bind fm CLI credentials to their context's endpoint; resolve them by fm-cli's rule (#695)

## [0.87.2] - 2026-10-18

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.30 (#687)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.31 (#691)

### 📚 Documentation

- ADR corpus audit plan + b1 - stubs for retired ADRs, index drift (#682)
- ADR corpus audit b11 - gateway-edge ADRs retired into service CLAUDE.md (#683)
- ADR corpus audit b9 - public client distribution (ADR-0076/0077/0083 into ADR-0079) (#681)
- *(volume)* Describe volume_type as a tier key, not a fixed list (#693)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.14.5 (#689)

## [0.87.1] - 2026-10-16

### 📚 Documentation

- *(messaging)* Build the user example's URL as amqp:// on the AMQP port (#679)

## [0.87.0] - 2026-10-16

### 🚀 Features

- *(messaging)* LavinMQ vhost, user and permission resources (#677)

## [0.86.0] - 2026-10-16

### 🚀 Features

- *(kubernetes_cluster)* Manage the initial node pool's tags (initial_node_pool.tags / tags_all) (#675)

## [0.85.2] - 2026-10-15

### 🐛 Bug Fixes

- *(lifecycle)* Keep rules in configured order on read (#673)

## [0.85.1] - 2026-10-14

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.29 (#669)
- *(kubernetes_cluster)* Send retainedSetToken with keep and name newly-deleted volumes on 409 (#671)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.14.4 (#667)

## [0.85.0] - 2026-10-12

### 🚀 Features

- *(kubernetes_cluster)* Retained_volumes_on_destroy (#662)

## [0.84.0] - 2026-10-12

### 🚀 Features

- Tags on API keys, IAM, WIF bindings, SSH keys, images, snapshots, S3 credentials (#661)
- Tags on container registry, caches and credentials (#663)

## [0.83.0] - 2026-10-12

### 🚀 Features

- Tags on gateway, dns_record, lb_listener and lb_member (#659)

## [0.82.0] - 2026-10-12

### 🚀 Features

- Tags and tags_all on managed database, cache, messaging, webserver and appgw resources (#657)

## [0.81.0] - 2026-10-11

### 🚀 Features

- *(kubernetes)* Tags and tags_all on clusters and node pools (#655)

## [0.80.1] - 2026-10-06

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.28 (#652)

### 📚 Documentation

- Drop entitlement wording for features open to every tenant (#651)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.14.3 (#649)

## [0.80.0] - 2026-10-06

### 🚀 Features

- *(container-registry)* Add retention policy resource (#643)

## [0.79.1] - 2026-10-06

### 🐛 Bug Fixes

- *(messaging_instance)* Wait for the running row after a completed create (#646)

## [0.79.0] - 2026-10-06

### 🚀 Features

- *(client)* The refusal diagnostic reads the edge family-form demand (rung 9 SURFACES-C / D5b) (#644)

## [0.78.1] - 2026-10-04

### 📚 Documentation

- *(lb_listener)* Allowed_cidrs accepts only allow-all on an l4 load balancer (#641)

## [0.78.0] - 2026-10-04

### 🚀 Features

- *(kubernetes_cluster)* Status_reason, status_message and failed_step on initial_node_pool (#639)

## [0.77.0] - 2026-10-02

### 🚀 Features

- *(datasource)* Frostmoln_tenant_quotas (#637)

## [0.76.0] - 2026-10-02

### 🚀 Features

- *(kubernetes)* Surface why a cluster or node pool failed (#635)

## [0.75.3] - 2026-09-28

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.27 (#633)

## [0.75.2] - 2026-09-27

### 🐛 Bug Fixes

- *(postgres_instance)* Actionable destroy error while a restore from the instance is running (merge together with database#698) (#631)

## [0.75.1] - 2026-09-25

### 🐛 Bug Fixes

- *(s3_credential)* Fail plan for ip_whitelist (unavailable) instead of destroy-then-fail (H-12) (#629)

## [0.75.0] - 2026-09-25

### 🚀 Features

- *(authz)* Name the demanded permission on an org-role refusal (Human-axis IAM P2) (#627)

## [0.74.3] - 2026-09-25

### 🐛 Bug Fixes

- *(postgres_instance)* A capped tenant has no restore window (#625)

## [0.74.2] - 2026-09-24

### 🚜 Refactor

- *(kubernetes)* Drop the retired legacy control plane addon wording (#623)

## [0.74.1] - 2026-09-24

### ⚙️ Miscellaneous Tasks

- *(deps)* Update pre-commit hook alessandrojcm/commitlint-pre-commit-hook to v9.27.0 (#619)
- *(acceptance)* Give the acctest key api_keys:read/write (#621)

## [0.74.0] - 2026-09-23

### 🚀 Features

- *(kubernetes)* Drop the kubernetes-entitlement skip probe and wording — the entitlement is retired (GA) (#613)

## [0.73.5] - 2026-09-23

### 🐛 Bug Fixes

- *(appgw_backend_authorization)* Record adopted = false on a create that did not adopt (#616)

## [0.73.4] - 2026-09-23

### 🐛 Bug Fixes

- *(postgres_instance)* Never leave an unknown in state on a failed create (#614)

## [0.73.3] - 2026-09-22

### 🐛 Bug Fixes

- *(tags)* Plan updated_at unknown on tags-only updates (#2) (#611)

## [0.73.2] - 2026-09-21

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.26 (#609)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.14.2 (#607)

## [0.73.1] - 2026-09-20

### 🐛 Bug Fixes

- *(postgres)* Correct two PITR descriptions that publish to the docs reference (#605)

## [0.73.0] - 2026-09-20

### 🚀 Features

- *(kubernetes_cluster)* Say minutes, not the reconciliation period, for addon changes (#603)

## [0.72.0] - 2026-09-20

### 🚀 Features

- *(postgres)* Point-in-time recovery — pitr_enabled, restorable window, restore_from (PITR P8f) (#601)

## [0.71.4] - 2026-09-19

### 📚 Documentation

- *(postgres_instance)* Qualify the extensions restart window to the preload-required set (#599)

## [0.71.3] - 2026-09-19

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.25 (#597)

## [0.71.2] - 2026-09-19

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.24 (#594)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.14.0 (#591)
- *(deps)* Update dependency frostmoln/workflows to v0.14.1 (#593)

## [0.71.1] - 2026-09-18

### 🐛 Bug Fixes

- *(flavors)* Stop documenting flavor ids the realignment deleted (#587)
- *(docs)* The flavor data-source example named a flavor that does not exist (#589)

## [0.71.0] - 2026-09-18

### 🚀 Features

- Extensions set on frostmoln_postgres_instance — declarative, catalog-checked (P2) (#585)

## [0.70.2] - 2026-09-17

### 🐛 Bug Fixes

- *(appgw_config_apply)* Correct the ModifyPlan comment teaching the retracted framework premise (#583)

## [0.70.1] - 2026-09-17

### 🐛 Bug Fixes

- *(scale_group)* Correct the example's LB pool type and health check enum (#581)

## [0.70.0] - 2026-09-17

### 🚀 Features

- *(provider)* Add name-id instance data sources for the eight offers (audit S3) (#579)

## [0.69.6] - 2026-09-16

### 🐛 Bug Fixes

- *(audit-s2)* Retry the documented 409s the provider hard-failed; never record an in-flight expose saga green (#576)
- *(backup)* Accept only type full on postgres/mysql backups (#575)

## [0.69.5] - 2026-09-16

### 🐛 Bug Fixes

- *(class-a)* Refuse at plan time the attributes the platform never enacts (audit A1/A2/A3) (#573)

## [0.69.4] - 2026-09-16

### 🐛 Bug Fixes

- *(dns_zone)* Pin server-owned computed fields through update (audit B1) (#571)

## [0.69.3] - 2026-09-16

### 🐛 Bug Fixes

- *(timeouts)* Raise wait ceilings below the platform budgets (D3-D8, D1 default) (#569)

## [0.69.2] - 2026-09-16

### 🐛 Bug Fixes

- *(import)* Guard the ten hand-rolled importers against dot-segment IDs (S1) (#567)

## [0.69.1] - 2026-09-16

### 🐛 Bug Fixes

- *(orphan)* Adopt-and-track the six remaining create-orphan families (D2 residue) (#565)

## [0.69.0] - 2026-09-16

### 🚀 Features

- *(instance)* Refuse subnet_id-without-security_groups at plan time (#563)

## [0.68.1] - 2026-09-16

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.23 (#560)

### 📚 Documentation

- *(tag-colors)* An API key reaches only its tenant's organization (#559)

### 🧪 Testing

- *(launch-templates)* Pin the vpc_id update contract end to end (#557)

## [0.68.0] - 2026-09-15

### 🚀 Features

- *(appgw)* Destroying a WAF policy attachment never detaches a policy Terraform does not manage (#555)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.13.0 (#553)

## [0.67.1] - 2026-09-14

### 🐛 Bug Fixes

- *(provider)* Send explicit clears for scale-group/launch-template lists; warmup default 300 (#551)

## [0.67.0] - 2026-09-14

### 🚀 Features

- *(tenant_default_tags)* Apply_to_existing_on_change (#549)

## [0.66.0] - 2026-09-14

### 🚀 Features

- *(kubernetes_cluster)* Send addon_versions in the create request (merge only after kubernetes create-with-pin is deployed) (#547)

## [0.65.1] - 2026-09-14

### 🐛 Bug Fixes

- *(security_group)* Description is persisted; name and description lengths are checked at plan (#545)

## [0.65.0] - 2026-09-14

### 🚀 Features

- *(provider)* Frostmoln_tenant_default_tags resource and data source (#543)

## [0.64.1] - 2026-09-14

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.22 (#541)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.12.0 (#539)

## [0.64.0] - 2026-09-13

### 🚀 Features

- *(appgw)* [**breaking**] Route header values are sensitive and survive a names-only read (#537)

## [0.63.0] - 2026-09-13

### 🚀 Features

- *(provider)* Frostmoln_tag_color resource and frostmoln_tag_colors data source (#535)

## [0.62.0] - 2026-09-13

### 🚀 Features

- *(provider)* Default_tags and computed tags_all on every taggable resource (#533)

## [0.61.1] - 2026-09-13

### 🐛 Bug Fixes

- *(tags)* Read-back hides drift on bucket, five resources cannot clear tags (#531)

## [0.61.0] - 2026-09-13

### 🚀 Features

- *(kubernetes)* Pin cluster addon versions and read pinned vs applied (#529)

## [0.60.1] - 2026-09-12

### 📚 Documentation

- *(appgw_waf_rule)* Document the allow and log actions, and fix the operators (#527)

## [0.60.0] - 2026-09-12

### 🚀 Features

- *(provider)* Enforce the description-behavior contract — walker + honest drift-prone descriptions (#525)

### 🧪 Testing

- *(appgw)* Cover the attachment's null effective_mode leg, and correct what the pin actually closes (#523)

## [0.59.0] - 2026-09-11

### 🚀 Features

- *(kubernetes_cluster)* Remove an addon in place instead of replacing the cluster (#520)

## [0.58.0] - 2026-09-11

### 🚀 Features

- *(provider)* [**breaking**] Remove "engine" — the customer chooses a type (#519)

## [0.57.0] - 2026-09-11

### 🚀 Features

- *(provider)* Convergence wall leg A — async shim, orphan contract, discovery-adopt, timeouts blocks (#517)

## [0.56.0] - 2026-09-10

### 🚀 Features

- *(appgw)* The health check's proxy_protocol, and a refresh guard the plan tests could not give (#513)
- *(provider)* Per-resource authoritative-scope declarations (Mechanic 1) (#515)

## [0.55.0] - 2026-09-09

### 🚀 Features

- *(appgw)* Tcp listeners, a configurable backend probe, and PROXY protocol (#508)
- *(vpc_routes)* Add a read-only listing data source for route drift visibility (#507)
- *(security_group_rules)* Add a read-only listing data source for rule drift visibility (#511)

## [0.54.0] - 2026-09-09

### 🚀 Features

- *(security_group)* Pin the surface contract and add opt-in delete_default_egress (#505)

## [0.53.0] - 2026-09-07

### 🚀 Features

- *(webserver)* Expose the platform-managed security group id read-only (#503)

## [0.52.3] - 2026-09-06

### 🐛 Bug Fixes

- A plan-time error diagnostic blocks terraform destroy (#501)

## [0.52.2] - 2026-09-06

### 📚 Documentation

- *(kubernetes-cluster)* State the addon egress requirement on `addons` (#499)

## [0.52.1] - 2026-09-06

### 📚 Documentation

- *(kubernetes_cluster)* Name the VPC-private endpoint and the --exec tunnel (#497)

## [0.52.0] - 2026-09-06

### 🚀 Features

- *(kubernetes_cluster)* Add an addon in place; only a REMOVAL replaces the cluster (#492)

## [0.51.3] - 2026-09-06

### 🐛 Bug Fixes

- *(postgres)* Write the instance id to state before waiting, so a timeout cannot orphan it (#494)

## [0.51.2] - 2026-09-06

### 📚 Documentation

- *(api_key)* The session scopes are enforced as their own class (#491)

## [0.51.1] - 2026-09-06

### 📚 Documentation

- *(instance)* Name `fm shell` (formerly `fm ssh`) on instance_access (#489)

## [0.51.0] - 2026-09-06

### 🚀 Features

- *(appgw)* The WAF body limit range rises to 1 MiB (#487)

## [0.50.0] - 2026-09-06

### 🚀 Features

- *(container_registry)* Report storage as the tenant aggregate, add cache used_bytes (#485)

## [0.49.1] - 2026-09-06

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.21 (#481)

### 📚 Documentation

- *(appgw)* The WAF body limit is a request CAP, not an inspection budget (#482)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.11.0 (#479)

## [0.49.0] - 2026-09-05

### 🚀 Features

- *(registry)* Frostmoln_container_registry_cache (#477)

### 🐛 Bug Fixes

- *(appgw_route)* Validate headers at plan time on every route, not only regex ones (#475)

## [0.48.4] - 2026-09-05

### 📚 Documentation

- Drop the retired instance-access entitlement from instance_access (#473)

## [0.48.3] - 2026-09-05

### 🐛 Bug Fixes

- *(subnet)* Drop UseStateForUnknown from available_ips, a live gauge (#471)

## [0.48.2] - 2026-09-05

### 📚 Documentation

- *(container_registry)* Scope the storage claims to the namespace (#469)

## [0.48.1] - 2026-09-05

### 🐛 Bug Fixes

- *(appgw)* Never pin an effective_mode this resource does not decide (#463)
- *(api_key)* Build the tenant-scoped API-key path, and guard the id against traversal (#467)

### 📚 Documentation

- *(appgw)* The connection ceiling IS a hard cap, the provider told practitioners the opposite (#465)

## [0.48.0] - 2026-09-04

### 🚀 Features

- *(appgw)* Carry the six composed-WAF fields (#461)

## [0.47.1] - 2026-09-04

### 🐛 Bug Fixes

- *(network)* Filter the reserved frostmoln_ namespace out of tags on read-back (#459)

### 📚 Documentation

- *(security-group)* A platform-managed group cannot be managed by Terraform (#457)

## [0.47.0] - 2026-09-03

### 🚀 Features

- *(provider)* Write-only console_password and private_key_pem (#449)

### 🐛 Bug Fixes

- *(secret)* Refuse create-time attribute changes at plan time, and correct the empty-value docs (#455)

### 📚 Documentation

- *(client)* Record the FLAT provisioning producer on the IsNotFound path (#453)

### ⚙️ Miscellaneous Tasks

- *(client)* Drop a scratch diagnostic swept in by #449 (#451)

## [0.46.0] - 2026-09-03

### 🚀 Features

- *(secret)* Write-only secret_value_wo with a version companion (#431)
- *(instance)* Write-only user_data_wo with a version companion (#440)
- *(launch_template)* Write-only user_data_wo with a version companion (#443)
- *(appgw)* Scope, inherit and effective_mode on WAF policies (#445)

### 🐛 Bug Fixes

- *(provider)* Converge the write-only contract and pin it across every resource (#447)

### 📚 Documentation

- *(container_registry)* List every cause of a null storage cap (#439)

## [0.45.0] - 2026-09-03

### 🚀 Features

- *(client)* Wait on the tenant event stream instead of a timer (#434)

### 🐛 Bug Fixes

- *(client)* The stream client kept no redirect policy (#436)

## [0.44.2] - 2026-09-03

### 🐛 Bug Fixes

- *(postgres)* Raise the create poll budget for an HA pair (#432)

### 📚 Documentation

- Say plainly that sensitive attributes are stored in Terraform state in plaintext (#429)

## [0.44.1] - 2026-09-01

### 📚 Documentation

- *(registry)* Say why there is no artifact resource (#427)

## [0.44.0] - 2026-09-01

### 🚀 Features

- *(database)* Expose ha_status, and reject MySQL ha_enabled at plan time (#418)
- *(registry)* Add repositories and artifacts data sources (#417)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.19 (#421)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.20 (#425)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.20 (#425)

### 📚 Documentation

- Correct the "403 carries no number" claim — it carries the figures (#415)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.10.2 (#420)

## [0.43.1] - 2026-08-31

### 🐛 Bug Fixes

- *(image)* Call the tenant-scoped image API and validate the image id (#413)

## [0.43.0] - 2026-08-29

### 🚀 Features

- *(registry)* Show the storage cap a push is refused against (#411)

## [0.42.0] - 2026-08-29

### 🚀 Features

- *(appgw)* Make terraform apply actually apply the gateway configuration (#409)

## [0.41.0] - 2026-08-29

### 🚀 Features

- *(appgw)* [**breaking**] The flavor catalog describes the appliance, not its VM (#407)

### 🐛 Bug Fixes

- *(appgw)* [**breaking**] Read the flavor catalog per tenant; version becomes read-only (#405)

## [0.40.0] - 2026-08-28

### 🚀 Features

- *(registry)* Container registry resources and data source (#403)

## [0.39.0] - 2026-08-28

### 🚀 Features

- *(appgw)* Add the Application Gateway resources and data sources (#401)

## [0.38.1] - 2026-08-27

### 🐛 Bug Fixes

- *(ci)* Never let a release rerun rewind the public GitHub mirror (#397)

### 📚 Documentation

- *(k8s)* Stop naming external-secrets as the platform default addon (#399)

## [0.38.0] - 2026-08-27

### 🚀 Features

- *(kubernetes_cluster)* [**breaking**] Refuse public_ip_id at plan time; stop sending it (#395)

## [0.37.10] - 2026-08-27

### 🐛 Bug Fixes

- *(network)* In-place updates are PUT, not PATCH — nothing routes PATCH (#393)

## [0.37.9] - 2026-08-26

### 🐛 Bug Fixes

- *(iam)* Honour provider tenant_id for policies, attachments and bindings (#391)

## [0.37.8] - 2026-08-26

### 🐛 Bug Fixes

- *(gateway)* Name every cause of the default-route refusal diagnostic (#389)

## [0.37.7] - 2026-08-26

### 🐛 Bug Fixes

- *(instance)* Resize awaited a status vocabulary the API never speaks, and raced its own workflows (#387)

## [0.37.6] - 2026-08-26

### 🐛 Bug Fixes

- *(vpc_route)* ValidateConfig was inert for the config it exists to warn about (#385)

### 📚 Documentation

- Drop references to a withdrawn ADR (#383)

## [0.37.5] - 2026-08-25

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.18 (#379)
- *(client)* Require a flat envelope for IsNotFound so a routing 404 stops destroying state (#381)

## [0.37.4] - 2026-08-24

### 🐛 Bug Fixes

- *(vpc_route)* Never drop state on a gateway routing failure (#377)

## [0.37.3] - 2026-08-24

### 🐛 Bug Fixes

- *(examples)* Stop publishing the storage backend to the Terraform Registry (#373)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.10.0 (#375)

## [0.37.2] - 2026-08-23

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.17 (#368)
- *(lb)* Stop nulling a configured flavor_id when the API omits it (#371)

### 📚 Documentation

- *(image)* BYOI no longer requires the custom-images entitlement (#367)

## [0.37.1] - 2026-08-23

### ⚙️ Miscellaneous Tasks

- *(lb)* Drop the legacy provider compatibility from the live paths (#365)

## [0.37.0] - 2026-08-23

### 🚀 Features

- *(lb)* Rename provider_type to type; values l7/l4; add state upgrader (#363)

### 🐛 Bug Fixes

- *(docs)* Remove internal technology names from published schema descriptions (#361)

## [0.36.2] - 2026-08-22

### ⚙️ Miscellaneous Tasks

- Replace the NordicLight WIP name with Frostmoln (#357)

## [0.36.1] - 2026-08-22

### 🐛 Bug Fixes

- *(image)* Validate architecture at plan time, x86_64 only (#358)

## [0.36.0] - 2026-08-22

### 🚀 Features

- *(image)* Add the default_user attribute (#355)

## [0.35.0] - 2026-08-21

### 🚀 Features

- *(vpc_route)* Warn at plan time that a default route takes Public IPs down (#353)

## [0.34.1] - 2026-08-20

### 🐛 Bug Fixes

- *(vpc_route)* Operation-aware diagnostics on the Delete path (#351)

## [0.34.0] - 2026-08-20

### 🚀 Features

- *(vpc_route)* Add the frostmoln_vpc_route resource (#349)

## [0.33.0] - 2026-08-20

### 🚀 Features

- *(image)* Name the reason an import failed (#343)

### 📚 Documentation

- *(gateway)* Stop naming the retired cluster ingress in the example (#347)

## [0.32.0] - 2026-08-20

### 🚀 Features

- *(kubernetes_cluster)* [**breaking**] Remove the worker ingress load balancer attributes (#344)

## [0.31.0] - 2026-08-18

### 🚀 Features

- *(image)* Retry a destroy while an import still holds the image (#341)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.16 (#339)

## [0.30.3] - 2026-08-17

### 🐛 Bug Fixes

- *(images)* Wait out the platform's concurrent-import cap instead of failing the apply (#337)

## [0.30.2] - 2026-08-17

### 📚 Documentation

- *(gateway-ordering)* Complete the set of attaching surfaces, and guard it (#335)

## [0.30.1] - 2026-08-17

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.15 (#332)

### 📚 Documentation

- *(public-ip)* Say where the gateway depends_on goes, and correct what it prevents (#329)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.9.4 (#331)

## [0.30.0] - 2026-08-16

### 🚀 Features

- *(public-ip)* Attach an already-reserved Public IP to an instance (#326)

### 📚 Documentation

- *(provider)* A Terraform VPC is isolated, user_data must be plain text, and SG rule drift is invisible (#325)

## [0.29.0] - 2026-08-15

### 🚀 Features

- *(provider)* Say which credential the provider authenticated with (#323)

## [0.28.3] - 2026-08-15

### 🐛 Bug Fixes

- *(clicreds)* Stop deleting the fm CLI's per-context tenant on token write-back (#321)

## [0.28.2] - 2026-08-15

### 🐛 Bug Fixes

- *(provider)* Default the API endpoint to the gateway's /api prefix (#319)

## [0.28.1] - 2026-08-15

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.14 (#316)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.14 (#316)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.9.3 (#315)

## [0.28.0] - 2026-08-14

### 🚀 Features

- *(datasource)* Add frostmoln_api_key_scopes for scope discovery (#313)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.13 (#309)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.9.2 (#311)

## [0.27.1] - 2026-08-13

### 🐛 Bug Fixes

- *(client)* Poll the tenant-scoped operations route (#303)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.12 (#306)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.9.0 (#301)
- *(deps)* Update dependency frostmoln/workflows to v0.9.1 (#305)

## [0.27.0] - 2026-08-12

### 🚀 Features

- *(image)* Refuse the import when the uploaded bytes did not arrive intact (#299)

## [0.26.0] - 2026-08-11

### 🚀 Features

- *(kubernetes_cluster)* [**breaking**] Ingress_scheme / ingress_public_ip_id; remove scheme (#296)

### 📚 Documentation

- *(image)* Correct the 403 caveat and document the destroy 409 (#295)

## [0.25.0] - 2026-08-11

### 🚀 Features

- *(workload-identity-binding)* Make scopes optional for policy-granted bindings (#293)

## [0.24.0] - 2026-08-09

### 🚀 Features

- *(lb)* Give lb_pool and lb_health_monitor a tags attribute (#287)

### ⚙️ Miscellaneous Tasks

- *(gateway)* Stop documenting a mode and a name nobody ever used (#289)
- *(gateway)* Stop shipping a mode and a name that no longer exist (#291)

## [0.23.2] - 2026-08-09

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.11 (#283)

### 🚜 Refactor

- *(gateway)* Rename frostmoln_egress_gateway to frostmoln_gateway (#285)

## [0.23.1] - 2026-08-07

### 🐛 Bug Fixes

- *(instance)* Let an emptied tags block actually clear the instance's tags (#281)

## [0.23.0] - 2026-08-07

### 🚀 Features

- *(image)* Add the frostmoln_image resource (#277)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.8.6 (#275)
- *(egress)* Stop offering the withdrawn NAT egress mode (ADR-0114) (#279)

## [0.22.1] - 2026-08-07

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.10 (#273)

## [0.22.0] - 2026-08-06

### 🚀 Features

- *(client)* Carry the operation's errorCode (#271)

## [0.21.0] - 2026-08-06

### 🚀 Features

- *(egress-gateway)* Public_ip_id, and refuse to silently lose a pinned address (#269)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.9 (#266)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.9 (#266)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.8.5 (#265)

## [0.20.0] - 2026-08-05

### 🚀 Features

- Frostmoln_egress_gateway resource (#247)
- *(bucket)* Expose bucket CORS and lifecycle configuration (#259)
- *(egress-gateway)* Nat mode, acknowledged removal and a VPC lookup (#263)
- *(egress-gateway)* Nat mode, acknowledged removal and a VPC lookup (#263)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.8 (#249)
- *(deps)* Update module github.com/hashicorp/terraform-plugin-log to v0.11.0 (#250)
- *(provider)* Retire the dead nl.* flavor names from tests and acceptance config (#253)
- *(ci)* Restrict workflow_dispatch to refs/heads/main (#257)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.8.3 (#255)
- *(deps)* Update dependency frostmoln/workflows to v0.8.4 (#261)

## [0.19.5] - 2026-08-03

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.7 (#239)
- *(client)* Decode the error envelope's details as an object, not a string (#243)

### 📚 Documentation

- *(backup)* Point the mirrored backup defaults at servicekit (#241)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.8.0 (#237)
- *(deps)* Update dependency frostmoln/workflows to v0.8.2 (#245)

## [0.19.4] - 2026-08-01

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.6 (#235)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.7.4 (#233)

## [0.19.3] - 2026-07-31

### 🐛 Bug Fixes

- *(db)* Pin server backup policy on postgres+mysql instances (#231)

## [0.19.2] - 2026-07-29

### 🐛 Bug Fixes

- *(instance)* Report the instance's real VPC id in the data source (#229)

## [0.19.1] - 2026-07-26

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.5 (#227)

## [0.19.0] - 2026-07-26

### 🚀 Features

- *(redis)* Add backup_enabled/schedule/retention_days attributes (#219)

### 🐛 Bug Fixes

- *(provider)* Route webserver config changes to PUT /webservers/{id}/config (#217)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.4 (#223)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.6.3 (#221)
- *(deps)* Update dependency frostmoln/workflows to v0.7.0 (#224)

## [0.18.0] - 2026-07-21

### 🚀 Features

- *(iam)* Reject region-pinned policy targets at plan time (#215)

### 🐛 Bug Fixes

- *(webserver)* Php_enabled and php_version force a replacement (#211)
- *(provider)* Order RequiresReplace after UseStateForUnknown on 26 attributes (#213)

### 📚 Documentation

- *(examples)* Add Example Usage for the 11 resources and data sources missing one (#209)

## [0.17.2] - 2026-07-21

### 🐛 Bug Fixes

- *(s3_credential)* Decode the credential id from accessKeyId (#207)

## [0.17.1] - 2026-07-20

### 📚 Documentation

- Remove internal ADR refs from customer-facing schema descriptions (#205)

## [0.17.0] - 2026-07-15

### 🚀 Features

- *(iam)* Single-attachment lookup for policy_attachment reads (#203)

## [0.16.0] - 2026-07-10

### 🚀 Features

- *(client)* Retry transient 409 on managed-DB primary resize (#192)
- *(iam)* Terraform IAM policy resources + policy-document data source (#196)

### 🐛 Bug Fixes

- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.1 (#190)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.2 (#199)
- *(deps)* Update module go.frostmoln.internal/oidc to v0.3.3 (#201)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.6.1 (#194)
- *(deps)* Update dependency frostmoln/workflows to v0.6.2 (#198)

## [0.15.1] - 2026-07-06

### 🚜 Refactor

- Remove dead floating_ip state-upgraders (no TF users, breaking) (#188)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.6.0 (#185)
- Reuse shared go-build.yml workflow (test + coverage only) (#184)

## [0.15.0] - 2026-07-05

### 🚀 Features

- *(nginx)* Add php_enabled + php_version to nginx_instance (#179)
- *(cache)* In-place flavor_id resize for redis/valkey (#181)
- Rename frostmoln_floating_ip -> frostmoln_public_ip (+ MoveState, LB/k8s/db attrs) (#183)

## [0.14.0] - 2026-07-05

### 🚀 Features

- *(workload-identity)* Add frostmoln_workload_identity_binding resource (#174)

### 🐛 Bug Fixes

- *(api_key)* Normalize expires_at and fix create-response round-trip (#171)
- *(read-replica)* Retry replica delete on transient 409 during primary resize (#177)

### 📚 Documentation

- *(api_key)* Note 2y max expiry in expires_at description (#173)

## [0.13.1] - 2026-07-04

### ⚙️ Miscellaneous Tasks

- Drop internal IdP product name from provider comments + changelog (#169)

## [0.13.0] - 2026-07-04

### 🚀 Features

- *(webserver)* Webserver_deployment resource + public/public_ip (ADR-0097) (#167)

## [0.12.0] - 2026-07-04

### 🚀 Features

- *(kubernetes_cluster)* Scheme attribute — public|internal endpoint exposure (create-only) (#165)

## [0.11.0] - 2026-07-03

### 🚀 Features

- *(instance)* Optional instance_access bool for in-guest agent enrollment (#153)
- *(managed-db)* Resize storage_gb via online /resize; guard shrink and flavor changes (#155)
- *(dns)* Add zone tags to frostmoln_dns_zone (#159)
- *(webserver)* Route storage_gb changes to /resize + guard flavor_id (#163)

### 🐛 Bug Fixes

- *(instance)* Adopt backend-picked availability zone (Optional+Computed) (#157)
- *(subnet)* Wait for delete operation to prevent stale-id on replace (#161)

### 🧪 Testing

- *(kubernetes)* TF_ACC acceptance tests for cluster + node pool (Ph5c phase 5) (#151)

## [0.10.0] - 2026-07-02

### 🚀 Features

- *(cache)* Terraform storage resize for redis/valkey; flavor RequiresReplace (#143)
- *(kubernetes)* Managed-K8s cluster resource + catalog data sources (Ph5c phases 1+2) (#145)
- *(kubernetes)* Cluster addons attribute + frostmoln_kubernetes_addons data source (#147)
- *(kubernetes)* Frostmoln_kubernetes_node_pool resource (Ph5c phase 3) (#149)

## [0.9.0] - 2026-07-01

### 🚀 Features

- *(compute)* Add frostmoln_instance_port_security_groups resource (#139)
- *(read-replica)* Add flavor_id to postgres/mysql read replica resources (#141)

## [0.8.1] - 2026-07-01

### 🐛 Bug Fixes

- *(provider)* Detect instance security-group drift via authoritative GET (#137)

## [0.8.0] - 2026-06-30

### 🚀 Features

- *(provider)* Frostmoln_volume_tiers data source (#135)

## [0.7.0] - 2026-06-30

### 🚀 Features

- Tolerate async 202 operation on managed-service create (#131)

### 🐛 Bug Fixes

- *(provider)* Retry transient OIDC bearer refresh failures once (#132)

## [0.6.0] - 2026-06-30

### 🐛 Bug Fixes

- *(provider)* [**breaking**] Normalize flavor to flavor_id on db/web managed-service resources (#127)

### ⚙️ Miscellaneous Tasks

- Keep provider on minor bumps for breaking changes pre-1.0 (#129)

## [0.5.0] - 2026-06-30

### 🚀 Features

- *(instance)* In-place security_groups update (replace semantics) (#125)

### 📚 Documentation

- Managed-service version/config + engine-specific resource convention (#123)

## [0.4.5] - 2026-06-30

### 🐛 Bug Fixes

- *(provider)* Operate ssh_key by name so import/destroy work (#121)

## [0.4.4] - 2026-06-30

### 🐛 Bug Fixes

- *(provider)* Preserve null description on volume/snapshot read-back (#119)

## [0.4.3] - 2026-06-30

### 🐛 Bug Fixes

- *(provider)* Filter reserved metadata from tags read-back (volume, snapshot, instance datasource) (#117)

## [0.4.2] - 2026-06-30

### 🐛 Bug Fixes

- *(instance)* Filter reserved frostmoln_* metadata out of tags read-back (#115)

## [0.4.1] - 2026-06-30

### 🐛 Bug Fixes

- *(instance)* Preserve security_groups from state in fromAPI (#113)

### 📚 Documentation

- *(provider)* Regenerate docs for v0.4.0 schema + add make docs and CI drift gate (#111)

## [0.4.0] - 2026-06-30

### 🐛 Bug Fixes

- *(provider)* [**breaking**] Align resource/datasource types with backend API contracts (#109)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency frostmoln/workflows to v0.5.0 (#107)

## [0.3.0] - 2026-06-29

### 🚀 Features

- *(database)* Backup_retention_days [35,90] validator + docs (ADR-0085) (#89)
- Drop generic cache resource, normalize version/config attrs (#91)
- Authenticate from an fm CLI session (api_key + OIDC bearer w/ refresh) (#93)
- Shared oidc module + X-FM-Provider-Version gate (#95)
- *(provider)* Provider-level tenant_id to select the operating tenant (#97)
- Adopt oidc v0.3.0 — re-login on dead refresh token + identifying User-Agent (#99)

### 🐛 Bug Fixes

- *(network)* Align VPC/subnet wire tags to contract, drop vestigial region (#101)
- *(network)* Remove unbacked subnet is_public attribute (#103)
- Harden provider OIDC refresh against Zitadel reuse-detection (#105)

## [0.2.0] - 2026-06-28

### 🚀 Features

- 202-tolerant frostmoln_messaging_instance create (#87)

### ⚙️ Miscellaneous Tasks

- Drop dead gitea:3000 insteadOf + actions/setup-go (#83)
- *(deps)* Update pre-commit hook alessandrojcm/commitlint-pre-commit-hook to v9.26.0 (#85)

## [0.1.0] - 2026-06-27

### 🚀 Features

- Initial terraform provider for frostmoln cloud platform
- Filter generated code from coverage reports
- Add flavor versioning attributes and deprecation diagnostics
- Add Terraform resources for managed PostgreSQL
- Add MySQL instance, backup, and read replica resources (#16)
- Add apache, nginx, and webserver domain resources (#25)
- Add cache and valkey Terraform resources (#26)
- Add frostmoln_secret resource and data source (#36)
- Add Scale Groups with launch templates and reconciler (#38)
- *(lb)* L2-1e Terraform load-balancer resources (#48)
- Add frostmoln_regions data source (ADR-0022) (#51)
- *(s3_credential)* Expose per-credential scoping (allowed_buckets/actions/ip_whitelist) (#52)
- *(load_balancer)* Add scheme + floating_ip_id/floating_ip_address attributes (#56)
- *(lb_pool)* Accept source_ip_port algorithm (#57)
- *(terraform)* Nest frostmoln_snapshot under its volume (ADR-0065) (#70)
- Frostmoln_messaging_instance resource + data source (#76)
- Frostmoln_dns_zone + frostmoln_dns_record resources + data source (#77)
- *(instance)* Optional console_password attribute (#78)

### 🐛 Bug Fixes

- Use tenant-scoped paths for SSH key resources
- Add error handling to acceptance test setup workflow
- Apply go fmt formatting
- Use correct API base URL for acceptance tests
- Handle 202 Accepted responses for volume operations
- Remove no-commit-to-branch hook that fails in CI (#17)
- *(deps)* Update hashicorp (#23)
- Align struct field indentation in Redis tests (#24)
- Correct SSH key list JSON tag to match API response (#29)
- Add git.sm.internal to GOINSECURE in CI workflows (#35)
- Rename ec2 health check type to instance (#40)
- Use explicit scopes for API key in acceptance tests (#41)
- *(deps)* Update module github.com/hashicorp/terraform-plugin-docs to v0.25.0 (#43)
- *(deps)* Update module github.com/hashicorp/terraform-plugin-testing to v1.16.0 (#44)
- *(terraform)* Use availabilityZone on the API wire (send + read) (#69)
- *(terraform)* Frostmoln_volume create/resize/delete handle the async Operation envelope (#71)
- *(terraform)* Instance + scale_group create handle the async Operation envelope (#72)
- *(terraform)* Network resource creates handle the async Operation envelope (#73)
- *(terraform)* Load-balancer child creates handle the async Operation envelope (#74)
- *(terraform)* Floating_ip allocate+associate handle the async Operation envelope (#75)

### 🚜 Refactor

- Rename resource prefix fm_ to frostmoln_ and generate docs
- Use go-test-coverage tool output for all coverage reporting
- Rename nlctl CLI references to fm (#28)
- Rebrand NordicLight to Frostmoln / Svenska Moln AB (#30)
- Migrate to vanity Go module path and frostmoln registry (#31)

### 📚 Documentation

- *(region)* Rename eu-north-1->sweden (resource docs/examples/tests) (#47)
- *(flavors)* Versioned flavor IDs in resource examples (ADR-0016) (#49)
- Regenerate provider documentation (tfplugindocs) — add missing resources (#68)

### 🎨 Styling

- Fix go fmt formatting in test files

### 🧪 Testing

- Add acceptance tests and nightly CI workflow
- Achieve 83% coverage with comprehensive unit tests
- *(regions)* Use deployed sweden/falkenberg in fixtures, not fake regions (ADR-0022 Ph3) (#50)
- *(apikey)* Use fmk_ API key prefix in fixtures (was nlak_) (#53)
- Raise terraform-provider coverage to 85% (#60)

### ⚙️ Miscellaneous Tasks

- *(deps)* Update dependency python to 3.14 (#2)
- *(deps)* Update actions/setup-python action to v6
- Gitignore .claude/settings.local.json
- Group hashicorp dependencies in renovate config (#21)
- Update Go to 1.26.1 (#27)
- Stop extending renovate-config preset (#32)
- Remove git.nl.cloud and NordicLight references (#33)
- Rename nordiclight to frostmoln in docs and specs (#34)
- Skip redundant test/lint on push to main (#37)
- Remove proxmox lab traces (#42)
- *(deps)* Update pre-commit hook alessandrojcm/commitlint-pre-commit-hook to v9.25.0 (#45)
- Disable setup-go cache to fix tar race in shared /go-cache (#46)
- Replace NordicLight WIP-name leftovers with Frostmoln (#54)
- Remove unused Makefile (#55)
- *(pre-commit)* Adopt shared workflows/pre-commit.yml@v0.3.1 caller (#58)
- *(deps)* Update dependency frostmoln/workflows to v0.3.2 (#59)
- *(deps)* Update actions/checkout action to v7 (#61)
- *(deps)* Update dependency frostmoln/workflows to v0.3.3 (#62)
- *(deps)* Update dependency frostmoln/workflows to v0.4.0 (#63)
- Pin go-test-coverage to v2.18.8 (kill @latest flaky CI) (#64)
- *(deps)* Update dependency frostmoln/workflows to v0.4.1 (#65)
- *(deps)* Update dependency frostmoln/workflows to v0.4.2 (#66)
- *(deps)* Update dependency frostmoln/workflows to v0.4.3 (#67)
- Publish provider to public Terraform Registry via GoReleaser (#79)
- Add cliff.toml (initial_tag v0.1.0) so first tag is v-prefixed (#81)

<!-- generated by git-cliff -->
