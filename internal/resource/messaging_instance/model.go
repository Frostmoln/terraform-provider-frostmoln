// Package messaging_instance implements the frostmoln_messaging_instance Terraform resource.
package messaging_instance

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/planmod"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

// MessagingInstanceModel is the Terraform state model for a managed messaging instance.
type MessagingInstanceModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Type            types.String `tfsdk:"type"`
	Version         types.String `tfsdk:"version"`
	FlavorID        types.String `tfsdk:"flavor_id"`
	VPCID           types.String `tfsdk:"vpc_id"`
	SubnetID        types.String `tfsdk:"subnet_id"`
	PersistenceMode types.String `tfsdk:"persistence_mode"`
	SizeBytes       types.Int64  `tfsdk:"size_bytes"`
	Status          types.String `tfsdk:"status"`
	PrivateIP       types.String `tfsdk:"private_ip"`
	Port            types.Int64  `tfsdk:"port"`
	AMQPSPort       types.Int64  `tfsdk:"amqps_port"`
	ManagementPort  types.Int64  `tfsdk:"management_port"`
	// TLS (MANAGED-OFFER-TLS-AND-INTERNAL-DNS-PLAN §8, Phase 4a), all read-only.
	TLSEnabled types.Bool `tfsdk:"tls_enabled"`
	// RequireTLS (D1) is the instance's TLS requirement: set at create (server default
	// true), fixed afterwards. Optional+Computed; see requireTLSChanged for the replace rule.
	RequireTLS types.Bool   `tfsdk:"require_tls"`
	Hostname   types.String `tfsdk:"hostname"`
	PublicName types.String `tfsdk:"public_name"`
	CreatedAt  types.String `tfsdk:"created_at"`
	UpdatedAt  types.String `tfsdk:"updated_at"`
	// Tags / TagsAll are the instance's customer resource tags (internal/tftags).
	Tags    types.Map `tfsdk:"tags"`
	TagsAll types.Map `tfsdk:"tags_all"`

	// Timeouts carries the customer-tunable wait budgets; a nil pointer is an
	// absent block, which resolves to the resource's hardcoded defaults.
	Timeouts *timeouts.Model `tfsdk:"timeouts"`
	// MaintenanceWindow is when the platform may update the messaging instance, ImageVersion the
	// platform image it runs (internal/maintwindow).
	MaintenanceWindow maintwindow.Value `tfsdk:"maintenance_window"`
	ImageVersion      types.String      `tfsdk:"image_version"`
}

// apiMessagingInstance is the API representation of a managed messaging instance.
type apiMessagingInstance struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Type            string `json:"type"`
	TypeVersion     string `json:"typeVersion"`
	FlavorID        string `json:"flavorId"`
	VPCID           string `json:"vpcId"`
	SubnetID        string `json:"subnetId"`
	PersistenceMode string `json:"persistenceMode"`
	SizeBytes       int64  `json:"sizeBytes"`
	Status          string `json:"status"`
	PrivateIP       string `json:"privateIp,omitempty"`
	Port            int    `json:"port,omitempty"`
	AMQPSPort       int    `json:"amqpsPort,omitempty"`
	ManagementPort  int    `json:"managementPort,omitempty"`
	// TLSEnabled is always sent by a TLS-aware messaging service; Hostname and
	// PublicName only when assigned.
	TLSEnabled bool `json:"tlsEnabled"`
	// RequireTLS is always sent by a D1-aware messaging service; absent (an older
	// service, or an instance created before the setting existed) reads false, the
	// truth for those instances: they serve plaintext.
	RequireTLS bool   `json:"requireTls"`
	Hostname   string `json:"hostname,omitempty"`
	PublicName string `json:"publicName,omitempty"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
	// Tags are the instance's customer resource tags ({} when untagged).
	Tags map[string]string `json:"tags"`
	// MaintenanceWindow is the stored window (all five keys); ImageVersion the platform
	// image the server runs, empty while unknown.
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
	ImageVersion      string              `json:"imageVersion,omitempty"`
}

// apiCreateMessagingInstanceRequest is the API request to create a managed messaging instance.
type apiCreateMessagingInstanceRequest struct {
	Name            string `json:"name"`
	Type            string `json:"type"`
	TypeVersion     string `json:"typeVersion"`
	FlavorID        string `json:"flavorId"`
	VPCID           string `json:"vpcId"`
	SubnetID        string `json:"subnetId"`
	PersistenceMode string `json:"persistenceMode,omitempty"`
	// Tags is default_tags ∪ tags (tftags.ForCreate), omitted when empty; the API
	// merges the tenant's default tags in.
	Tags map[string]string `json:"tags,omitempty"`
	// RequireTLS is sent only when configured; omitted, the service defaults it to
	// true (D1: TLS required by default on new instances).
	RequireTLS *bool `json:"requireTls,omitempty"`
	// MaintenanceWindow is sent only when the configuration sets the block; omitted,
	// the platform applies the default window (maintwindow.ForCreate).
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
}

// apiUpdateMessagingInstanceRequest is the API request to update a managed
// messaging instance via PUT. flavor_id is not sent: flavor resize is not yet
// supported (the change is refused in Update), and the backend PUT handler
// drops it silently. Messaging storage is flavor-derived, so there is no
// storage_gb attribute to resize.
type apiUpdateMessagingInstanceRequest struct {
	Name            *string `json:"name,omitempty"`
	PersistenceMode *string `json:"persistenceMode,omitempty"`
}

// hasChanges reports whether the update request carries any field to PUT.
func (r apiUpdateMessagingInstanceRequest) hasChanges() bool {
	return r.Name != nil || r.PersistenceMode != nil
}

// toCreateRequest converts the Terraform model to an API create request.
func (m *MessagingInstanceModel) toCreateRequest(_ context.Context, _ *diag.Diagnostics) apiCreateMessagingInstanceRequest {
	req := apiCreateMessagingInstanceRequest{
		Name:        m.Name.ValueString(),
		Type:        m.Type.ValueString(),
		TypeVersion: m.Version.ValueString(),
		FlavorID:    m.FlavorID.ValueString(),
		VPCID:       m.VPCID.ValueString(),
		SubnetID:    m.SubnetID.ValueString(),
	}

	if !m.PersistenceMode.IsNull() && !m.PersistenceMode.IsUnknown() {
		req.PersistenceMode = m.PersistenceMode.ValueString()
	}
	if !m.RequireTLS.IsNull() && !m.RequireTLS.IsUnknown() {
		v := m.RequireTLS.ValueBool()
		req.RequireTLS = &v
	}

	return req
}

// toUpdateRequest converts the Terraform model to an API update request, comparing with current state.
func (m *MessagingInstanceModel) toUpdateRequest(state *MessagingInstanceModel) apiUpdateMessagingInstanceRequest {
	req := apiUpdateMessagingInstanceRequest{}

	if !m.Name.Equal(state.Name) {
		v := m.Name.ValueString()
		req.Name = &v
	}
	if !m.PersistenceMode.Equal(state.PersistenceMode) {
		v := m.PersistenceMode.ValueString()
		req.PersistenceMode = &v
	}

	return req
}

// fromAPI populates the Terraform model from an API response.
func (m *MessagingInstanceModel) fromAPI(ctx context.Context, inst *apiMessagingInstance, diags *diag.Diagnostics) {
	m.MaintenanceWindow = maintwindow.FromAPI(inst.MaintenanceWindow)
	m.ImageVersion = maintwindow.ImageVersionValue(inst.ImageVersion)
	// Tags: `tags` keeps the keys the prior value (plan or state) names, `tags_all`
	// every customer key the platform holds.
	m.Tags, m.TagsAll = tftags.ReadBack(ctx, tftags.OfferCustomerTags(inst.Tags), m.Tags, diags)
	m.ID = types.StringValue(inst.ID)
	m.Name = types.StringValue(inst.Name)
	m.Type = types.StringValue(inst.Type)
	m.Version = types.StringValue(inst.TypeVersion)
	m.FlavorID = types.StringValue(inst.FlavorID)
	m.VPCID = types.StringValue(inst.VPCID)
	m.SubnetID = types.StringValue(inst.SubnetID)
	m.PersistenceMode = types.StringValue(inst.PersistenceMode)
	m.SizeBytes = planmod.SizeBytesValue(inst.SizeBytes)
	m.Status = types.StringValue(inst.Status)
	m.CreatedAt = types.StringValue(inst.CreatedAt)

	if inst.PrivateIP != "" {
		m.PrivateIP = types.StringValue(inst.PrivateIP)
	} else {
		m.PrivateIP = types.StringNull()
	}

	// The plaintext ports are null whenever TLS is required: the broker refuses
	// plaintext there, so a port the service still reports is not an endpoint.
	if inst.Port > 0 && !inst.RequireTLS {
		m.Port = types.Int64Value(int64(inst.Port))
	} else {
		m.Port = types.Int64Null()
	}

	if inst.AMQPSPort > 0 {
		m.AMQPSPort = types.Int64Value(int64(inst.AMQPSPort))
	} else {
		m.AMQPSPort = types.Int64Null()
	}

	if inst.ManagementPort > 0 && !inst.RequireTLS {
		m.ManagementPort = types.Int64Value(int64(inst.ManagementPort))
	} else {
		m.ManagementPort = types.Int64Null()
	}

	if inst.UpdatedAt != "" {
		m.UpdatedAt = types.StringValue(inst.UpdatedAt)
	} else {
		m.UpdatedAt = types.StringNull()
	}

	// What the instance serves, as the service reports it: an absent tlsEnabled (a
	// service predating TLS) reads as false, the truth for every instance it holds.
	m.TLSEnabled = types.BoolValue(inst.TLSEnabled)
	m.RequireTLS = types.BoolValue(inst.RequireTLS)
	m.Hostname = stringOrNull(inst.Hostname)
	m.PublicName = stringOrNull(inst.PublicName)
}

func stringOrNull(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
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

// apiMessagingInstanceList is the GET /messaging listing response.
type apiMessagingInstanceList struct {
	Instances []apiInstanceRef `json:"instances"`
}

// apiUpdateTagsRequest is the tags-only PUT of the instance: carrying `tags` alone it is
// a row-only write — no command, no restart, no configuration change. A POINTER
// so an empty map is sent as {} (clear).
type apiUpdateTagsRequest struct {
	Tags *map[string]string `json:"tags,omitempty"`
}
