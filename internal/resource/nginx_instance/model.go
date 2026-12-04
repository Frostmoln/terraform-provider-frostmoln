// Package nginx_instance implements the frostmoln_nginx_instance Terraform resource.
package nginx_instance

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/planmod"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tlsattr"
)

// NginxInstanceModel is the Terraform state model for a managed Nginx webserver instance.
type NginxInstanceModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	Version    types.String `tfsdk:"version"`
	FlavorID   types.String `tfsdk:"flavor_id"`
	StorageGB  types.Int64  `tfsdk:"storage_gb"`
	SizeBytes  types.Int64  `tfsdk:"size_bytes"`
	VPCID      types.String `tfsdk:"vpc_id"`
	SubnetID   types.String `tfsdk:"subnet_id"`
	TLSEnabled types.Bool   `tfsdk:"tls_enabled"`
	// RequireTLS (MANAGED-OFFER-TLS-AND-INTERNAL-DNS-PLAN §8, D1, Phase 4e) decides port 80
	// only: true = 80 redirects to https. Set at create (server default false), fixed (see
	// tlsattr). Hostname is the internal name the certificate is issued for, read-only.
	RequireTLS      types.Bool   `tfsdk:"require_tls"`
	Hostname        types.String `tfsdk:"hostname"`
	PHPEnabled      types.Bool   `tfsdk:"php_enabled"`
	PHPVersion      types.String `tfsdk:"php_version"`
	Config          types.Map    `tfsdk:"config"`
	Public          types.Bool   `tfsdk:"public"`
	PublicIP        types.String `tfsdk:"public_ip"`
	Status          types.String `tfsdk:"status"`
	PrivateIP       types.String `tfsdk:"private_ip"`
	Port            types.Int64  `tfsdk:"port"`
	CreatedAt       types.String `tfsdk:"created_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
	TenantID        types.String `tfsdk:"tenant_id"`
	SecurityGroupID types.String `tfsdk:"security_group_id"`
	// Tags / TagsAll are the instance's customer resource tags (internal/tftags).
	Tags    types.Map `tfsdk:"tags"`
	TagsAll types.Map `tfsdk:"tags_all"`
	// Timeouts is the customer-tunable `timeouts` block. fromAPI never touches
	// it: the pointer the practitioner configured rides through every model
	// copy unchanged, which keeps the block stable in state across refreshes.
	Timeouts *timeouts.Model `tfsdk:"timeouts"`
	// MaintenanceWindow is when the platform may update the Nginx instance, ImageVersion the
	// platform image it runs (internal/maintwindow).
	MaintenanceWindow maintwindow.Value `tfsdk:"maintenance_window"`
	ImageVersion      types.String      `tfsdk:"image_version"`
}

// tls_enabled is OBSERVED and read-only (Ambix 01a10bc7, Phase 4e): it reports whether
// the instance serves HTTPS on 443 with a Frostmoln-issued certificate for `hostname`.
// Once TLS for managed webservers is available EVERY new instance does, whatever the
// create says, so the value flips false -> true when the create completes: it carries no
// pinning plan modifier. The webserver API refuses tlsEnabled: true with 400
// tls_not_available; the provider refuses `true` at plan time (unenacted.BoolTrue) and
// again in Create/Update (a value that resolved only at apply), and never sends the field.
// A configured `false` cannot be kept either where the platform serves a certificate:
// ModifyPlan refuses it on a create and against a prior `true` (tlsEnabledConfigRefusal).
const tlsEnabledRefusalTitle = "tls_enabled cannot be set on a managed webserver"

const tlsEnabledRefusalDetail = tlsEnabledRefusalTitle +
	": tls_enabled is read-only. It reports whether the instance serves HTTPS on 443 with a " +
	"certificate for `hostname`, which the platform decides (every new instance does once TLS for " +
	"managed webservers is available); the platform refuses a request for it (tls_not_available).\n\n" +
	"Remove tls_enabled from the configuration. To serve the site over HTTPS only (port 80 " +
	"redirecting to https), set require_tls = true."

// apiWebserverInstance is the API representation of a managed webserver instance.
// Field names match the webserver service (webserver/internal/domain/instance.go):
// the flavor is `flavorId`, vpcId/subnetId are returned, and `typeConfig` is a
// JSON object (not a string). The workerProcesses/gzipEnabled/tryFiles/proxyPass
// fields are NOT part of the contract (they only ever live inside typeConfig).
type apiWebserverInstance struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	TypeVersion string `json:"typeVersion"`
	FlavorID    string `json:"flavorId"`
	StorageGB   int    `json:"storageGb"`
	SizeBytes   int64  `json:"sizeBytes"`
	VPCID       string `json:"vpcId"`
	SubnetID    string `json:"subnetId"`
	TLSEnabled  bool   `json:"tlsEnabled"`
	// RequireTLS and Hostname (Phase 4e): requireTls is always sent by a TLS-aware webserver
	// service, absent reads false (no requirement); hostname only when assigned.
	RequireTLS bool              `json:"requireTls"`
	Hostname   string            `json:"hostname,omitempty"`
	PHPEnabled bool              `json:"phpEnabled"`
	PHPVersion string            `json:"phpVersion,omitempty"`
	TypeConfig map[string]string `json:"typeConfig,omitempty"`
	// Public is OBSERVED (ADR-0097): true when a Public IP is currently
	// associated to the instance's service port. PublicIP is that FIP. Both are
	// set by the create saga (create with public=true) or the expose/unexpose
	// action, never written directly on the instance PUT.
	Public    bool   `json:"public"`
	PublicIP  string `json:"publicIp,omitempty"`
	Status    string `json:"status"`
	PrivateIP string `json:"privateIp,omitempty"`
	Port      int    `json:"port,omitempty"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	TenantID  string `json:"tenantId,omitempty"`
	// SecurityGroupID is the platform-managed security group the create saga
	// builds for this instance (provisioning CreateWebserverSecurityGroup) and
	// attaches to its port. Surfaced read-only: the customer may inspect it, but
	// network refuses every customer-plane write against a platform-managed group.
	SecurityGroupID string `json:"securityGroupId,omitempty"`
	// Tags are the instance's customer resource tags ({} when untagged).
	Tags map[string]string `json:"tags"`
	// MaintenanceWindow is the stored window (all five keys); ImageVersion the platform
	// image the server runs, empty while unknown.
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
	ImageVersion      string              `json:"imageVersion,omitempty"`
}

// apiCreateWebserverInstanceRequest is the API request to create a managed
// webserver instance. The webserver service requires flavorId, vpcId and
// subnetId; typeConfig is a JSON object.
type apiCreateWebserverInstanceRequest struct {
	Name        string            `json:"name"`
	Type        string            `json:"type"`
	TypeVersion string            `json:"typeVersion"`
	FlavorID    string            `json:"flavorId"`
	StorageGB   int               `json:"storageGb"`
	VPCID       string            `json:"vpcId"`
	SubnetID    string            `json:"subnetId"`
	PHPEnabled  *bool             `json:"phpEnabled,omitempty"`
	PHPVersion  string            `json:"phpVersion,omitempty"`
	TypeConfig  map[string]string `json:"typeConfig,omitempty"`
	// Public opts the instance into public exposure at create time (ADR-0097):
	// the create saga associates a Public IP and surfaces publicIp. Post-create,
	// exposure toggles via the POST /expose and /unexpose actions, never here.
	Public *bool `json:"public,omitempty"`
	// RequireTLS (Phase 4e) is sent only when configured. Omitted, the service applies its
	// default, false (the site is served on port 80 beside HTTPS on 443); an explicit true
	// while TLS for managed webservers is not available is refused (require_tls_unavailable).
	RequireTLS *bool `json:"requireTls,omitempty"`
	// Tags is default_tags ∪ tags (tftags.ForCreate), omitted when empty; the API
	// merges the tenant's default tags in.
	Tags map[string]string `json:"tags,omitempty"`
	// MaintenanceWindow is sent only when the configuration sets the block; omitted,
	// the platform applies the default window (maintwindow.ForCreate).
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
}

// apiUpdateWebserverInstanceRequest is the API request to update a managed
// webserver instance via PUT. It carries only in-place-updatable fields:
// storage_gb goes through POST /resize (grow-only) and flavor_id changes are
// refused in Update, so neither is sent here (the backend PUT handler
// deserializes only name/tlsEnabled/phpEnabled/phpVersion and drops the rest
// silently).
type apiUpdateWebserverInstanceRequest struct {
	// No PHP fields: php_enabled / php_version force a replacement (the API rejects a
	// PHP change on this PUT with 400), so they can never reach an update.
	//
	// No typeConfig either: this PUT rejects it with 400 ("use PUT /:id/config to
	// change configuration") because a write here would never be validated,
	// rendered or actuated on the VM. Config goes through apiUpdateTypeConfigRequest.
	//
	// No tlsEnabled: it is read-only (see tlsEnabledRefusalTitle), never written.
	Name *string `json:"name,omitempty"`
}

// hasChanges reports whether the update request carries any field to PUT.
func (r apiUpdateWebserverInstanceRequest) hasChanges() bool {
	return r.Name != nil
}

// apiResizeWebserverInstanceRequest is the body for POST /webservers/{id}/resize.
// Storage grows online and cannot be shrunk (backend rejects a decrease).
type apiResizeWebserverInstanceRequest struct {
	StorageGB int `json:"storageGb"`
}

// apiUpdateTypeConfigRequest is the body for PUT /webservers/{id}/config — the only
// route that applies the config. NO omitempty: an empty map is meaningful (it resets
// the instance to its boot defaults), and omitting the field would make a reset a silent
// no-op server-side.
type apiUpdateTypeConfigRequest struct {
	TypeConfig map[string]string `json:"typeConfig"`
}

// apiTypeConfigResponse is the PUT /config ack and the GET /config body. The apply is
// asynchronous: the ack reports configStatus "applying" and the runtime validator can
// still fail it, so the terminal state is reached by polling GET /config. configError
// carries the server's rejection message on a failure. The stored typeConfig itself is
// not modelled here — state is refreshed from the instance read-back.
type apiTypeConfigResponse struct {
	ConfigVersion int64  `json:"configVersion"`
	ConfigStatus  string `json:"configStatus,omitempty"`
	ConfigError   string `json:"configError,omitempty"`
}

// maxConfigErrorBytes bounds how much of the platform's configError is echoed into a
// Terraform diagnostic.
const maxConfigErrorBytes = 512

// toCreateRequest converts the Terraform model to an API create request.
func (m *NginxInstanceModel) toCreateRequest(ctx context.Context, diags *diag.Diagnostics) apiCreateWebserverInstanceRequest {
	req := apiCreateWebserverInstanceRequest{
		Name:        m.Name.ValueString(),
		Type:        "nginx",
		TypeVersion: m.Version.ValueString(),
		FlavorID:    m.FlavorID.ValueString(),
		StorageGB:   int(m.StorageGB.ValueInt64()),
		VPCID:       m.VPCID.ValueString(),
		SubnetID:    m.SubnetID.ValueString(),
	}

	if !m.PHPEnabled.IsNull() && !m.PHPEnabled.IsUnknown() {
		v := m.PHPEnabled.ValueBool()
		req.PHPEnabled = &v
	}
	if !m.PHPVersion.IsNull() && !m.PHPVersion.IsUnknown() {
		req.PHPVersion = m.PHPVersion.ValueString()
	}
	if !m.Config.IsNull() && !m.Config.IsUnknown() {
		cfg := make(map[string]string)
		diags.Append(m.Config.ElementsAs(ctx, &cfg, false)...)
		req.TypeConfig = cfg
	}
	if !m.Public.IsNull() && !m.Public.IsUnknown() {
		v := m.Public.ValueBool()
		req.Public = &v
	}
	// Sent ONLY when configured, so the platform default applies to an omission.
	req.RequireTLS = tlsattr.RequireTLSForCreate(m.RequireTLS)

	return req
}

// toUpdateRequest converts the Terraform model to an API update request, comparing with current state.
func (m *NginxInstanceModel) toUpdateRequest(state *NginxInstanceModel) apiUpdateWebserverInstanceRequest {
	req := apiUpdateWebserverInstanceRequest{}

	if !m.Name.Equal(state.Name) {
		v := m.Name.ValueString()
		req.Name = &v
	}

	return req
}

// typeConfigChange reports the config to apply, and whether it changed at all.
// An explicitly configured EMPTY map is a real change (it resets the instance to its boot
// defaults). A null or unknown plan value is NOT: `config` is Optional+Computed, so an
// attribute left out of the configuration keeps its prior value, and an unknown must never
// be read as "reset to defaults".
func (m *NginxInstanceModel) typeConfigChange(ctx context.Context, state *NginxInstanceModel, diags *diag.Diagnostics) (map[string]string, bool) {
	if m.Config.IsNull() || m.Config.IsUnknown() || m.Config.Equal(state.Config) {
		return nil, false
	}
	cfg := make(map[string]string, len(m.Config.Elements()))
	diags.Append(m.Config.ElementsAs(ctx, &cfg, false)...)
	return cfg, true
}

// fromAPI populates the Terraform model from an API response.
func (m *NginxInstanceModel) fromAPI(ctx context.Context, inst *apiWebserverInstance, diags *diag.Diagnostics) {
	m.MaintenanceWindow = maintwindow.FromAPI(inst.MaintenanceWindow)
	m.ImageVersion = maintwindow.ImageVersionValue(inst.ImageVersion)
	// Tags: `tags` keeps the keys the prior value (plan or state) names, `tags_all`
	// every customer key the platform holds.
	m.Tags, m.TagsAll = tftags.ReadBack(ctx, tftags.OfferCustomerTags(inst.Tags), m.Tags, diags)
	m.ID = types.StringValue(inst.ID)
	m.Name = types.StringValue(inst.Name)
	m.Version = types.StringValue(inst.TypeVersion)
	m.FlavorID = types.StringValue(inst.FlavorID)
	m.StorageGB = types.Int64Value(int64(inst.StorageGB))
	m.SizeBytes = planmod.SizeBytesValue(inst.SizeBytes)
	m.VPCID = types.StringValue(inst.VPCID)
	m.SubnetID = types.StringValue(inst.SubnetID)
	m.TLSEnabled = types.BoolValue(inst.TLSEnabled)
	m.RequireTLS = types.BoolValue(inst.RequireTLS)
	m.Hostname = tlsattr.StringFromWire(inst.Hostname)
	m.PHPEnabled = types.BoolValue(inst.PHPEnabled)
	m.Public = types.BoolValue(inst.Public)
	m.Status = types.StringValue(inst.Status)
	m.CreatedAt = types.StringValue(inst.CreatedAt)

	if inst.PublicIP != "" {
		m.PublicIP = types.StringValue(inst.PublicIP)
	} else {
		m.PublicIP = types.StringNull()
	}

	if inst.PHPVersion != "" {
		m.PHPVersion = types.StringValue(inst.PHPVersion)
	} else {
		m.PHPVersion = types.StringNull()
	}

	switch {
	case len(inst.TypeConfig) > 0:
		cfgMap, d := types.MapValueFrom(ctx, types.StringType, inst.TypeConfig)
		diags.Append(d...)
		m.Config = cfgMap
	case !m.Config.IsNull() && !m.Config.IsUnknown() && len(m.Config.Elements()) == 0:
		// The instance read-back OMITS typeConfig when the stored config is empty, so an
		// explicit `config = {}` (reset to boot defaults) would otherwise flip to null on
		// every refresh and diff forever. Keep the configured empty map.
	default:
		m.Config = types.MapNull(types.StringType)
	}

	if inst.PrivateIP != "" {
		m.PrivateIP = types.StringValue(inst.PrivateIP)
	} else {
		m.PrivateIP = types.StringNull()
	}

	if inst.Port > 0 {
		m.Port = types.Int64Value(int64(inst.Port))
	} else {
		m.Port = types.Int64Null()
	}

	if inst.UpdatedAt != "" {
		m.UpdatedAt = types.StringValue(inst.UpdatedAt)
	} else {
		m.UpdatedAt = types.StringNull()
	}

	if inst.TenantID != "" {
		m.TenantID = types.StringValue(inst.TenantID)
	} else {
		m.TenantID = types.StringNull()
	}

	if inst.SecurityGroupID != "" {
		m.SecurityGroupID = types.StringValue(inst.SecurityGroupID)
	} else {
		m.SecurityGroupID = types.StringNull()
	}
}

// apiInstanceRef is the slice of the family listing's item shape that the
// create-timeout orphan sweep (internal/orphan) matches on: identity, the
// type discriminator that keeps a same-named sibling type out of the sweep,
// and the created-at stamp the apply floor is compared against.
type apiInstanceRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	CreatedAt string `json:"createdAt"`
}

// apiWebserverInstanceList is the GET /webservers listing response (both
// webserver types; the sweep filters server-side items by type client-side).
type apiWebserverInstanceList struct {
	Instances []apiInstanceRef `json:"instances"`
}

// apiUpdateTagsRequest is the tags-only PUT of the instance: carrying `tags` alone it is
// a row-only write — no command, no restart, no configuration change. A POINTER
// so an empty map is sent as {} (clear).
type apiUpdateTagsRequest struct {
	Tags *map[string]string `json:"tags,omitempty"`
}
