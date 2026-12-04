// Package valkey_instance implements the frostmoln_valkey_instance Terraform data source.
package valkey_instance

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
)

var _ datasource.DataSource = &valkeyInstanceDataSource{}

// NewDataSource returns a new frostmoln_valkey_instance data source factory.
func NewDataSource() datasource.DataSource {
	return &valkeyInstanceDataSource{}
}

type valkeyInstanceDataSource struct {
	client *client.Client
}

// valkeyInstanceModel is the Terraform state model for a Valkey instance data source.
type valkeyInstanceModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Version         types.String `tfsdk:"version"`
	FlavorID        types.String `tfsdk:"flavor_id"`
	VPCID           types.String `tfsdk:"vpc_id"`
	SubnetID        types.String `tfsdk:"subnet_id"`
	PersistenceMode types.String `tfsdk:"persistence_mode"`
	EvictionPolicy  types.String `tfsdk:"eviction_policy"`
	Status          types.String `tfsdk:"status"`
	PrivateIP       types.String `tfsdk:"private_ip"`
	Port            types.Int64  `tfsdk:"port"`
	AdminUsername   types.String `tfsdk:"admin_username"`
	CreatedAt       types.String `tfsdk:"created_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
	Tags            types.Map    `tfsdk:"tags"`
	// TLS (MANAGED-OFFER-TLS-AND-INTERNAL-DNS-PLAN §8, Phase 4d).
	RequireTLS types.Bool   `tfsdk:"require_tls"`
	TLSEnabled types.Bool   `tfsdk:"tls_enabled"`
	Hostname   types.String `tfsdk:"hostname"`
	TLSPort    types.Int64  `tfsdk:"tls_port"`
	// MaintenanceWindow is when the platform may update the Valkey instance (internal/maintwindow).
	MaintenanceWindow maintwindow.Value `tfsdk:"maintenance_window"`
	ImageVersion      types.String      `tfsdk:"image_version"`
}

// apiValkeyInstance is the API representation of a managed Valkey instance.
type apiValkeyInstance struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Type            string `json:"type"`
	TypeVersion     string `json:"typeVersion"`
	FlavorID        string `json:"flavorId"`
	VPCID           string `json:"vpcId"`
	SubnetID        string `json:"subnetId"`
	PersistenceMode string `json:"persistenceMode"`
	EvictionPolicy  string `json:"evictionPolicy"`
	Status          string `json:"status"`
	PrivateIP       string `json:"privateIp,omitempty"`
	Port            int    `json:"port,omitempty"`
	AdminUsername   string `json:"adminUsername,omitempty"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt,omitempty"`
	// TLS (Phase 4d): absent (an older service, an instance built before TLS) reads false;
	// port is absent when requireTls, tlsPort and hostname only while TLS is served.
	RequireTLS bool   `json:"requireTls"`
	TLSEnabled bool   `json:"tlsEnabled"`
	Hostname   string `json:"hostname,omitempty"`
	TLSPort    int    `json:"tlsPort,omitempty"`
	// Tags are the resource's customer resource tags ({} when untagged).
	Tags              map[string]string   `json:"tags"`
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
	ImageVersion      string              `json:"imageVersion,omitempty"`
}

func (d *valkeyInstanceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_valkey_instance"
}

func (d *valkeyInstanceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up a managed Valkey instance by ID.",
		Attributes: map[string]schema.Attribute{
			maintwindow.Attribute: maintwindow.DataSourceAttribute("Valkey instance"),
			"image_version":       maintwindow.ImageVersionDataSourceAttribute(),
			"id": schema.StringAttribute{
				Description: "The unique identifier of the Valkey instance.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The name of the Valkey instance.",
				Computed:    true,
			},
			"version": schema.StringAttribute{
				Description: "The Valkey version.",
				Computed:    true,
			},
			"flavor_id": schema.StringAttribute{
				Description: "The flavor/size of the Valkey instance.",
				Computed:    true,
			},
			"vpc_id": schema.StringAttribute{
				Description: "The VPC ID where the Valkey instance is deployed.",
				Computed:    true,
			},
			"subnet_id": schema.StringAttribute{
				Description: "The subnet ID where the Valkey instance is deployed.",
				Computed:    true,
			},
			"persistence_mode": schema.StringAttribute{
				Description: "The persistence mode of the Valkey instance.",
				Computed:    true,
			},
			"eviction_policy": schema.StringAttribute{
				Description: "The eviction policy of the Valkey instance.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "The current status of the Valkey instance.",
				Computed:    true,
			},
			"private_ip": schema.StringAttribute{
				Description: "The private IP address of the Valkey instance.",
				Computed:    true,
			},
			"port": schema.Int64Attribute{
				Description: "The plaintext port (6379). Null when `require_tls` is true (the plaintext port is closed; " +
					"connect with TLS on `tls_port`).",
				Computed: true,
			},
			"require_tls": schema.BoolAttribute{
				Description: "Whether the instance serves TLS only (on `tls_port`, the plaintext port closed). Fixed at " +
					"create; false on instances created before the setting existed. True with `tls_enabled` false means " +
					"the instance has no usable endpoint.",
				Computed: true,
			},
			"tls_enabled": schema.BoolAttribute{
				Description: "Whether the instance serves TLS on `tls_port` with a certificate for `hostname` from the " +
					"Frostmoln customer CA (see the `frostmoln_ca_bundle` data source). False on an instance built before TLS.",
				Computed: true,
			},
			"hostname": schema.StringAttribute{
				Description: "The instance's internal DNS name (`<label>.cache.<vpc-label>.<tenant-label>.<org-label>.fm.internal`), " +
					"resolvable inside its VPC; its TLS certificate is issued for this name. Null on an instance built before TLS.",
				Computed: true,
			},
			"tls_port": schema.Int64Attribute{
				Description: "The TLS port (6380) while the instance serves TLS; null otherwise.",
				Computed:    true,
			},
			"admin_username": schema.StringAttribute{
				Description: "The admin username for the Valkey instance.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The timestamp when the instance was created.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "The timestamp when the instance was last updated.",
				Computed:    true,
			},
		},
	}
	resp.Schema.Attributes["tags"] = schema.MapAttribute{
		Description: "Every resource tag on the Valkey instance — the same set as the resource's `tags_all`: your " +
			"own key/value metadata, never applied to the service itself. An empty map when it has none.",
		Computed:    true,
		ElementType: types.StringType,
	}
}

func (d *valkeyInstanceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T", req.ProviderData),
		)
		return
	}
	d.client = c
}

func (d *valkeyInstanceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state valkeyInstanceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.Get(ctx, d.client.TenantPath("/caches/"+state.ID.ValueString()), nil)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Valkey instance", err.Error())
		return
	}

	var inst apiValkeyInstance
	if err := json.Unmarshal(apiResp.Body, &inst); err != nil {
		resp.Diagnostics.AddError("Failed to parse Valkey instance response", err.Error())
		return
	}

	state.ID = types.StringValue(inst.ID)
	state.Name = types.StringValue(inst.Name)
	state.Version = types.StringValue(inst.TypeVersion)
	state.FlavorID = types.StringValue(inst.FlavorID)
	state.VPCID = types.StringValue(inst.VPCID)
	state.SubnetID = types.StringValue(inst.SubnetID)
	state.PersistenceMode = types.StringValue(inst.PersistenceMode)
	state.EvictionPolicy = types.StringValue(inst.EvictionPolicy)
	state.Status = types.StringValue(inst.Status)
	state.CreatedAt = types.StringValue(inst.CreatedAt)

	if inst.PrivateIP != "" {
		state.PrivateIP = types.StringValue(inst.PrivateIP)
	} else {
		state.PrivateIP = types.StringNull()
	}

	if inst.Port > 0 {
		state.Port = types.Int64Value(int64(inst.Port))
	} else {
		state.Port = types.Int64Null()
	}

	if inst.AdminUsername != "" {
		state.AdminUsername = types.StringValue(inst.AdminUsername)
	} else {
		state.AdminUsername = types.StringNull()
	}

	// The platform's reserved namespace is filtered as on the resource read-back,
	// so `tags` means the same thing on every surface.
	state.Tags = tftags.OfferTagsValue(inst.Tags)
	state.MaintenanceWindow = maintwindow.FromAPI(inst.MaintenanceWindow)
	state.ImageVersion = maintwindow.ImageVersionValue(inst.ImageVersion)
	if inst.UpdatedAt != "" {
		state.UpdatedAt = types.StringValue(inst.UpdatedAt)
	} else {
		state.UpdatedAt = types.StringNull()
	}

	state.RequireTLS = types.BoolValue(inst.RequireTLS)
	state.TLSEnabled = types.BoolValue(inst.TLSEnabled)
	if inst.Hostname != "" {
		state.Hostname = types.StringValue(inst.Hostname)
	} else {
		state.Hostname = types.StringNull()
	}
	if inst.TLSPort > 0 {
		state.TLSPort = types.Int64Value(int64(inst.TLSPort))
	} else {
		state.TLSPort = types.Int64Null()
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
