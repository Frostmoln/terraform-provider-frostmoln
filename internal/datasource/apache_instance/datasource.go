// Package apache_instance implements the frostmoln_apache_instance Terraform data source.
package apache_instance

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/planmod"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
)

var _ datasource.DataSource = &apacheInstanceDataSource{}

// NewDataSource returns a new frostmoln_apache_instance data source factory.
func NewDataSource() datasource.DataSource {
	return &apacheInstanceDataSource{}
}

type apacheInstanceDataSource struct {
	client *client.Client
}

// apacheInstanceModel is the Terraform state model for an Apache instance data source.
type apacheInstanceModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	Version    types.String `tfsdk:"version"`
	FlavorID   types.String `tfsdk:"flavor_id"`
	StorageGB  types.Int64  `tfsdk:"storage_gb"`
	SizeBytes  types.Int64  `tfsdk:"size_bytes"`
	VPCID      types.String `tfsdk:"vpc_id"`
	SubnetID   types.String `tfsdk:"subnet_id"`
	TLSEnabled types.Bool   `tfsdk:"tls_enabled"`
	// TLS (MANAGED-OFFER-TLS-AND-INTERNAL-DNS-PLAN §8, Phase 4e).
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
	Tags            types.Map    `tfsdk:"tags"`
	TenantID        types.String `tfsdk:"tenant_id"`
	SecurityGroupID types.String `tfsdk:"security_group_id"`
	// MaintenanceWindow is when the platform may update the Apache instance (internal/maintwindow).
	MaintenanceWindow maintwindow.Value `tfsdk:"maintenance_window"`
	ImageVersion      types.String      `tfsdk:"image_version"`
}

// apiWebserverInstance is the API representation of a managed webserver instance.
// The flavor is `flavorId`, vpcId/subnetId are returned, and `typeConfig` is a
// JSON object (webserver/internal/domain/instance.go).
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
	// Phase 4e: absent (an older service, an instance built before TLS) reads false / "".
	RequireTLS bool              `json:"requireTls"`
	Hostname   string            `json:"hostname,omitempty"`
	PHPEnabled bool              `json:"phpEnabled"`
	PHPVersion string            `json:"phpVersion,omitempty"`
	TypeConfig map[string]string `json:"typeConfig,omitempty"`
	Public     bool              `json:"public"`
	PublicIP   string            `json:"publicIp,omitempty"`
	Status     string            `json:"status"`
	PrivateIP  string            `json:"privateIp,omitempty"`
	Port       int               `json:"port,omitempty"`
	CreatedAt  string            `json:"createdAt"`
	UpdatedAt  string            `json:"updatedAt,omitempty"`
	// Tags are the resource's customer resource tags ({} when untagged).
	Tags     map[string]string `json:"tags"`
	TenantID string            `json:"tenantId,omitempty"`
	// Platform-managed SG built by the create saga and attached to the instance
	// port; read-only to the customer (network refuses customer-plane writes).
	SecurityGroupID   string              `json:"securityGroupId,omitempty"`
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
	ImageVersion      string              `json:"imageVersion,omitempty"`
}

func (d *apacheInstanceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_apache_instance"
}

func (d *apacheInstanceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Look up a managed Apache webserver instance by ID.",
		Attributes: map[string]schema.Attribute{
			maintwindow.Attribute: maintwindow.DataSourceAttribute("Apache instance"),
			"image_version":       maintwindow.ImageVersionDataSourceAttribute(),
			"id": schema.StringAttribute{
				Description: "The unique identifier of the Apache instance.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The name of the Apache instance.",
				Computed:    true,
			},
			"version": schema.StringAttribute{
				Description: "The Apache version.",
				Computed:    true,
			},
			"flavor_id": schema.StringAttribute{
				Description: "The flavor ID/size of the Apache instance.",
				Computed:    true,
			},
			"storage_gb": schema.Int64Attribute{
				Description: "The storage size requested, in GB (10^9 bytes). An instance created before storage was requested in GB reports the value it was created with.",
				Computed:    true,
			},
			"size_bytes": schema.Int64Attribute{
				Description: "The true allocated storage in bytes (1 GB = 10^9 bytes). Storage is allocated in whole units of 2^30 bytes, the smallest that holds the request, so it can be slightly larger than `storage_gb`. Null when the platform does not report it.",
				Computed:    true,
			},
			"vpc_id": schema.StringAttribute{
				Description: "The VPC ID where the instance is deployed.",
				Computed:    true,
			},
			"subnet_id": schema.StringAttribute{
				Description: "The subnet ID where the instance is deployed.",
				Computed:    true,
			},
			"tls_enabled": schema.BoolAttribute{
				Description: "Whether the instance serves HTTPS on 443 with a certificate for `hostname` from the Frostmoln " +
					"customer CA (see the `frostmoln_ca_bundle` data source). False on an instance built before TLS.",
				Computed: true,
			},
			"require_tls": schema.BoolAttribute{
				Description: "Whether port 80 only redirects to https (the site served over HTTPS only). False: the site " +
					"is served on port 80 beside HTTPS. Fixed at create; false on instances created before the setting existed.",
				Computed: true,
			},
			"hostname": schema.StringAttribute{
				Description: "The instance's internal DNS name (`<label>.web.<vpc-label>.<tenant-label>.<org-label>.fm.internal`), " +
					"resolvable inside its VPC only; its TLS certificate is issued for this name. Null on an instance built " +
					"without TLS.",
				Computed: true,
			},
			"php_enabled": schema.BoolAttribute{
				Description: "Whether PHP support is enabled.",
				Computed:    true,
			},
			"php_version": schema.StringAttribute{
				Description: "The PHP version.",
				Computed:    true,
			},
			"config": schema.MapAttribute{
				Description: "Type-specific configuration as key/value pairs (the applied typeConfig object).",
				Computed:    true,
				ElementType: types.StringType,
			},
			"public": schema.BoolAttribute{
				Description: "Whether the instance is publicly exposed (a Public IP is associated so the site is reachable on the public internet).",
				Computed:    true,
			},
			"public_ip": schema.StringAttribute{
				Description: "The public IP address associated with the instance while it is exposed (empty when not public).",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "The current status of the Apache instance.",
				Computed:    true,
			},
			"private_ip": schema.StringAttribute{
				Description: "The private IP address of the Apache instance.",
				Computed:    true,
			},
			"port": schema.Int64Attribute{
				Description: "The port number the Apache instance is listening on.",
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
			"tenant_id": schema.StringAttribute{
				Description: "The tenant ID that owns this instance.",
				Computed:    true,
			},
			"security_group_id": schema.StringAttribute{
				Description: "The platform-managed security group attached to this instance. The platform creates and owns it: the group is not intended for customer modification, and changes to it are normally rejected. Do not import it as a frostmoln_security_group -- reads succeed, but applies including destroy are refused. It allows inbound tcp/80 and tcp/443 from any source (0.0.0.0/0), and outbound is unrestricted. Empty until the instance has finished provisioning.",
				Computed:    true,
			},
		},
	}
	resp.Schema.Attributes["tags"] = schema.MapAttribute{
		Description: "Every resource tag on the Apache instance — the same set as the resource's `tags_all`: your " +
			"own key/value metadata, never applied to the service itself. An empty map when it has none.",
		Computed:    true,
		ElementType: types.StringType,
	}
}

func (d *apacheInstanceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *apacheInstanceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state apacheInstanceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.Get(ctx, d.client.TenantPath("/webservers/"+state.ID.ValueString()), nil)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Apache instance", err.Error())
		return
	}

	var inst apiWebserverInstance
	if err := json.Unmarshal(apiResp.Body, &inst); err != nil {
		resp.Diagnostics.AddError("Failed to parse Apache instance response", err.Error())
		return
	}

	state.ID = types.StringValue(inst.ID)
	state.Name = types.StringValue(inst.Name)
	state.Version = types.StringValue(inst.TypeVersion)
	state.FlavorID = types.StringValue(inst.FlavorID)
	state.StorageGB = types.Int64Value(int64(inst.StorageGB))
	state.SizeBytes = planmod.SizeBytesValue(inst.SizeBytes)
	state.VPCID = types.StringValue(inst.VPCID)
	state.SubnetID = types.StringValue(inst.SubnetID)
	state.TLSEnabled = types.BoolValue(inst.TLSEnabled)
	state.RequireTLS = types.BoolValue(inst.RequireTLS)
	if inst.Hostname != "" {
		state.Hostname = types.StringValue(inst.Hostname)
	} else {
		state.Hostname = types.StringNull()
	}
	state.PHPEnabled = types.BoolValue(inst.PHPEnabled)
	state.Public = types.BoolValue(inst.Public)
	state.Status = types.StringValue(inst.Status)
	state.CreatedAt = types.StringValue(inst.CreatedAt)

	if inst.PublicIP != "" {
		state.PublicIP = types.StringValue(inst.PublicIP)
	} else {
		state.PublicIP = types.StringNull()
	}

	if inst.PHPVersion != "" {
		state.PHPVersion = types.StringValue(inst.PHPVersion)
	} else {
		state.PHPVersion = types.StringNull()
	}

	if len(inst.TypeConfig) > 0 {
		cfgMap, d := types.MapValueFrom(ctx, types.StringType, inst.TypeConfig)
		resp.Diagnostics.Append(d...)
		state.Config = cfgMap
	} else {
		state.Config = types.MapNull(types.StringType)
	}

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

	if inst.TenantID != "" {
		state.TenantID = types.StringValue(inst.TenantID)
	} else {
		state.TenantID = types.StringNull()
	}

	if inst.SecurityGroupID != "" {
		state.SecurityGroupID = types.StringValue(inst.SecurityGroupID)
	} else {
		state.SecurityGroupID = types.StringNull()
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
