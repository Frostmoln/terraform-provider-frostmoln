// Package postgres_read_replica implements the frostmoln_postgres_read_replica Terraform resource.
package postgres_read_replica

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

// PostgresReadReplicaModel is the Terraform state model for a PostgreSQL read replica.
type PostgresReadReplicaModel struct {
	ID                  types.String `tfsdk:"id"`
	InstanceID          types.String `tfsdk:"instance_id"`
	Name                types.String `tfsdk:"name"`
	FlavorID            types.String `tfsdk:"flavor_id"`
	Status              types.String `tfsdk:"status"`
	PrivateIP           types.String `tfsdk:"private_ip"`
	Port                types.Int64  `tfsdk:"port"`
	ReplicationLagBytes types.Int64  `tfsdk:"replication_lag_bytes"`
	// TLS (MANAGED-OFFER-TLS-AND-INTERNAL-DNS-PLAN §8, Phase 4b), all read-only: the
	// replica has its own hostname and certificate, and its primary's requirement.
	RequireTLS types.Bool   `tfsdk:"require_tls"`
	TLSEnabled types.Bool   `tfsdk:"tls_enabled"`
	Hostname   types.String `tfsdk:"hostname"`
	// Tags / TagsAll are the replica's OWN customer resource tags (internal/tftags),
	// never copied from or to the primary.
	Tags    types.Map `tfsdk:"tags"`
	TagsAll types.Map `tfsdk:"tags_all"`

	// Timeouts carries the customer-tunable wait budgets; a nil pointer is an
	// absent block, which resolves to the resource's hardcoded defaults.
	Timeouts *timeouts.Model `tfsdk:"timeouts"`
	// MaintenanceWindow is when the platform may update the PostgreSQL read replica, ImageVersion the
	// platform image it runs (internal/maintwindow).
	MaintenanceWindow maintwindow.Value `tfsdk:"maintenance_window"`
	ImageVersion      types.String      `tfsdk:"image_version"`
}

// apiPostgresReadReplica is the API representation of a PostgreSQL read replica.
type apiPostgresReadReplica struct {
	ID string `json:"id"`
	// The backend returns the primary reference as `primaryId` (domain.ReadReplica);
	// the Terraform attribute is `instance_id`. Reading `instanceId` here left it
	// empty on Read → "inconsistent result after apply" + a spurious RequiresReplace
	// on every subsequent plan.
	InstanceID          string `json:"primaryId"`
	Name                string `json:"name"`
	FlavorID            string `json:"flavorId,omitempty"`
	Status              string `json:"status"`
	PrivateIP           string `json:"privateIp,omitempty"`
	Port                int    `json:"port,omitempty"`
	ReplicationLagBytes int64  `json:"replicationLagBytes,omitempty"`
	// TLS (Phase 4b): absent (an older service, a replica built before TLS) reads false.
	RequireTLS bool   `json:"requireTls"`
	TLSEnabled bool   `json:"tlsEnabled"`
	Hostname   string `json:"hostname,omitempty"`
	// Tags are the replica's customer resource tags ({} when untagged).
	Tags map[string]string `json:"tags"`
	// MaintenanceWindow is the stored window (all five keys); ImageVersion the platform
	// image the server runs, empty while unknown.
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
	ImageVersion      string              `json:"imageVersion,omitempty"`
}

// apiCreatePostgresReadReplicaRequest is the API request to create a read replica.
type apiCreatePostgresReadReplicaRequest struct {
	Name string `json:"name"`
	// FlavorID sizes the replica independently of the primary; empty inherits the
	// primary's flavor (omitempty lets the backend apply that default).
	FlavorID string `json:"flavorId,omitempty"`
	// Tags is default_tags ∪ tags (tftags.ForCreate), omitted when empty; the API
	// merges the tenant's default tags in (the primary's tags are not inherited).
	Tags map[string]string `json:"tags,omitempty"`
	// MaintenanceWindow is sent only when the configuration sets the block; omitted,
	// the platform applies the default window (maintwindow.ForCreate).
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
}

// apiUpdateTagsRequest is PATCH .../replicas/{id}: `tags` is the replica's only
// editable field (any other field is refused), a row-only write that starts no
// work on the replica. A POINTER so an empty map is sent as {} (clear).
type apiUpdateTagsRequest struct {
	Tags *map[string]string `json:"tags,omitempty"`
}

// toCreateRequest converts the Terraform model to an API create request.
func (m *PostgresReadReplicaModel) toCreateRequest(_ context.Context, _ *diag.Diagnostics) apiCreatePostgresReadReplicaRequest {
	return apiCreatePostgresReadReplicaRequest{
		Name:     m.Name.ValueString(),
		FlavorID: m.FlavorID.ValueString(),
	}
}

// fromAPI populates the Terraform model from an API response.
func (m *PostgresReadReplicaModel) fromAPI(ctx context.Context, replica *apiPostgresReadReplica, diags *diag.Diagnostics) {
	m.MaintenanceWindow = maintwindow.FromAPI(replica.MaintenanceWindow)
	m.ImageVersion = maintwindow.ImageVersionValue(replica.ImageVersion)
	// Tags: `tags` keeps the keys the prior value (plan or state) names, `tags_all`
	// every customer key the platform holds.
	m.Tags, m.TagsAll = tftags.ReadBack(ctx, tftags.OfferCustomerTags(replica.Tags), m.Tags, diags)
	m.ID = types.StringValue(replica.ID)
	m.InstanceID = types.StringValue(replica.InstanceID)
	m.Name = types.StringValue(replica.Name)
	m.Status = types.StringValue(replica.Status)

	// flavor_id is Optional+Computed: when the customer omits it, the backend
	// resolves + returns the inherited primary flavor, which Terraform stores as
	// the computed value. Always reflect exactly what the API returned.
	if replica.FlavorID != "" {
		m.FlavorID = types.StringValue(replica.FlavorID)
	} else {
		m.FlavorID = types.StringNull()
	}

	if replica.PrivateIP != "" {
		m.PrivateIP = types.StringValue(replica.PrivateIP)
	} else {
		m.PrivateIP = types.StringNull()
	}

	if replica.Port > 0 {
		m.Port = types.Int64Value(int64(replica.Port))
	} else {
		m.Port = types.Int64Null()
	}

	if replica.ReplicationLagBytes > 0 {
		m.ReplicationLagBytes = types.Int64Value(replica.ReplicationLagBytes)
	} else {
		m.ReplicationLagBytes = types.Int64Null()
	}

	m.RequireTLS = types.BoolValue(replica.RequireTLS)
	m.TLSEnabled = types.BoolValue(replica.TLSEnabled)
	if replica.Hostname != "" {
		m.Hostname = types.StringValue(replica.Hostname)
	} else {
		m.Hostname = types.StringNull()
	}
}
