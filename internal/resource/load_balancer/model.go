// Package load_balancer implements the frostmoln_load_balancer Terraform resource.
package load_balancer

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/reservedmeta"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

// LoadBalancerModel is the Terraform state model for a load balancer.
type LoadBalancerModel struct {
	ID                 types.String `tfsdk:"id"`
	Name               types.String `tfsdk:"name"`
	VPCID              types.String `tfsdk:"vpc_id"`
	SubnetID           types.String `tfsdk:"subnet_id"`
	Description        types.String `tfsdk:"description"`
	VIPAddress         types.String `tfsdk:"vip_address"`
	Scheme             types.String `tfsdk:"scheme"`
	PublicIPID         types.String `tfsdk:"public_ip_id"`
	PublicIPAddress    types.String `tfsdk:"public_ip_address"`
	Type               types.String `tfsdk:"type"`
	Tags               types.Map    `tfsdk:"tags"`
	TagsAll            types.Map    `tfsdk:"tags_all"`
	VIPPortID          types.String `tfsdk:"vip_port_id"`
	Status             types.String `tfsdk:"status"`
	ProvisioningStatus types.String `tfsdk:"provisioning_status"`
	OperatingStatus    types.String `tfsdk:"operating_status"`
	CreatedAt          types.String `tfsdk:"created_at"`
	UpdatedAt          types.String `tfsdk:"updated_at"`

	// Timeouts carries the customer-tunable wait budgets; a nil pointer is an
	// absent block, which resolves to the resource's hardcoded defaults.
	Timeouts *timeouts.Model `tfsdk:"timeouts"`
	// MaintenanceWindow is when the platform may update an l7 load balancer
	// (internal/maintwindow); null on l4, which has none.
	MaintenanceWindow maintwindow.Value `tfsdk:"maintenance_window"`
}

// apiLoadBalancer is the API representation of a load balancer.
type apiLoadBalancer struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Description        string            `json:"description,omitempty"`
	VPCID              string            `json:"vpcId"`
	SubnetID           string            `json:"subnetId"`
	VIPAddress         string            `json:"vipAddress,omitempty"`
	VIPPortID          string            `json:"vipPortId,omitempty"`
	Scheme             string            `json:"scheme,omitempty"`
	PublicIPID         string            `json:"publicIpId,omitempty"`
	PublicIPAddress    string            `json:"publicIpAddress,omitempty"`
	Type               string            `json:"type,omitempty"`
	Status             string            `json:"status"`
	ProvisioningStatus string            `json:"provisioningStatus"`
	OperatingStatus    string            `json:"operatingStatus"`
	Tags               map[string]string `json:"tags,omitempty"`
	CreatedAt          string            `json:"createdAt"`
	UpdatedAt          string            `json:"updatedAt,omitempty"`
	// MaintenanceWindow is the stored window of an l7 load balancer; absent on l4.
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
}

// apiLoadBalancerList is the family listing the create-timeout adoption sweep
// reads (GET /load-balancers → {"loadBalancers":[…]}); it wraps the item shape
// the package already has.
type apiLoadBalancerList struct {
	Items []apiLoadBalancer `json:"loadBalancers"`
}

// apiCreateLoadBalancerRequest is the API request to create a load balancer.
type apiCreateLoadBalancerRequest struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	VPCID       string            `json:"vpcId"`
	SubnetID    string            `json:"subnetId"`
	VIPAddress  string            `json:"vipAddress,omitempty"`
	Scheme      string            `json:"scheme,omitempty"`
	PublicIPID  string            `json:"publicIpId,omitempty"`
	Type        string            `json:"type,omitempty"`
	Tags        map[string]string `json:"tags,omitempty"`
}

// apiUpdateLoadBalancerRequest is the API request to update a load balancer.
// Only name, description, and tags are mutable.
//
// Tags is a *map so the key can be absent: network acts on tags whenever the
// field is non-nil, replacing the customer's tags while keeping platform-owned
// ones (resourcemeta.MergePlatformOwnedTags). So {} is how they are cleared — a plain
// map with omitempty dropped exactly that — while an update that does not
// change tags must not send the key at all, or every rename would be a tag
// write. Set only when the tag set the platform should hold differs from the
// one it holds.
type apiUpdateLoadBalancerRequest struct {
	Name        *string            `json:"name,omitempty"`
	Description *string            `json:"description,omitempty"`
	Tags        *map[string]string `json:"tags,omitempty"`
	// MaintenanceWindow is sent only when the plan moves it (maintwindow.ToSend).
	MaintenanceWindow *maintwindow.Window `json:"maintenanceWindow,omitempty"`
}

// toCreateRequest converts the Terraform model to an API create request.
func (m *LoadBalancerModel) toCreateRequest() apiCreateLoadBalancerRequest {
	req := apiCreateLoadBalancerRequest{
		Name:     m.Name.ValueString(),
		VPCID:    m.VPCID.ValueString(),
		SubnetID: m.SubnetID.ValueString(),
	}

	if !m.Description.IsNull() && !m.Description.IsUnknown() {
		req.Description = m.Description.ValueString()
	}
	if !m.VIPAddress.IsNull() && !m.VIPAddress.IsUnknown() {
		req.VIPAddress = m.VIPAddress.ValueString()
	}
	if !m.Scheme.IsNull() && !m.Scheme.IsUnknown() {
		req.Scheme = m.Scheme.ValueString()
	}
	if !m.PublicIPID.IsNull() && !m.PublicIPID.IsUnknown() {
		req.PublicIPID = m.PublicIPID.ValueString()
	}
	if !m.Type.IsNull() && !m.Type.IsUnknown() {
		req.Type = m.Type.ValueString()
	}
	// Tags are set by Create, which merges the provider's default_tags into
	// them (tftags.ForCreate).

	return req
}

// toUpdateRequest converts the Terraform model to an API update request. Tags
// are set by Update, and only when the platform's tag set would change
// (tftags.ForUpdate).
func (m *LoadBalancerModel) toUpdateRequest() apiUpdateLoadBalancerRequest {
	req := apiUpdateLoadBalancerRequest{}

	if !m.Name.IsNull() && !m.Name.IsUnknown() {
		name := m.Name.ValueString()
		req.Name = &name
	}
	if !m.Description.IsNull() && !m.Description.IsUnknown() {
		desc := m.Description.ValueString()
		req.Description = &desc
	} else if m.Description.IsNull() {
		empty := ""
		req.Description = &empty
	}
	return req
}

// fromAPI populates the Terraform model from an API response.
func (m *LoadBalancerModel) fromAPI(ctx context.Context, lb *apiLoadBalancer, diags *diag.Diagnostics) {
	m.MaintenanceWindow = maintwindow.FromAPI(lb.MaintenanceWindow)
	m.ID = types.StringValue(lb.ID)
	m.Name = types.StringValue(lb.Name)
	m.VPCID = types.StringValue(lb.VPCID)
	m.SubnetID = types.StringValue(lb.SubnetID)
	m.Status = types.StringValue(lb.Status)
	m.ProvisioningStatus = types.StringValue(lb.ProvisioningStatus)
	m.OperatingStatus = types.StringValue(lb.OperatingStatus)
	m.CreatedAt = types.StringValue(lb.CreatedAt)

	if lb.Description != "" {
		m.Description = types.StringValue(lb.Description)
	} else if m.Description.IsNull() {
		m.Description = types.StringNull()
	} else {
		m.Description = types.StringValue("")
	}

	if lb.VIPAddress != "" {
		m.VIPAddress = types.StringValue(lb.VIPAddress)
	} else {
		m.VIPAddress = types.StringNull()
	}

	if lb.VIPPortID != "" {
		m.VIPPortID = types.StringValue(lb.VIPPortID)
	} else {
		m.VIPPortID = types.StringNull()
	}

	// scheme is computed (default internal) and always populated on read.
	if lb.Scheme != "" {
		m.Scheme = types.StringValue(lb.Scheme)
	} else {
		m.Scheme = types.StringValue("internal")
	}

	// public_ip_id is the bring-your-own FIP (config); reflect the attached
	// FIP from the read. public_ip_address is computed.
	if lb.PublicIPID != "" {
		m.PublicIPID = types.StringValue(lb.PublicIPID)
	} else {
		m.PublicIPID = types.StringNull()
	}
	if lb.PublicIPAddress != "" {
		m.PublicIPAddress = types.StringValue(lb.PublicIPAddress)
	} else {
		m.PublicIPAddress = types.StringNull()
	}

	if raw := lb.Type; raw != "" {
		m.Type = types.StringValue(raw)
	} else if m.Type.IsNull() {
		// Fall back to the server-side default rather than leaving a null.
		// This attribute forces replacement, and on `terraform import` the
		// model starts empty -- so a null here would compare unequal to the
		// schema default on the very next plan and propose a DESTROY of a
		// freshly imported load balancer. The API always sends the field
		// today; this is the branch that keeps that from being load-bearing.
		m.Type = types.StringValue("l7")
	}

	if lb.UpdatedAt != "" {
		m.UpdatedAt = types.StringValue(lb.UpdatedAt)
	} else {
		m.UpdatedAt = types.StringNull()
	}

	// Platform-owned frostmoln_* tags (e.g. the ADR-0115 cluster-owned pair) are
	// refused on every customer write and carried across every update, so no
	// config can converge on them; filter them before the empty/non-empty
	// decision, as vpc/subnet/public_ip do.
	m.Tags, m.TagsAll = tftags.ReadBack(ctx, lb.customerTags(), m.Tags, diags)
}

// customerTags is the tag set the platform holds on the object, as Terraform
// sees it: platform-reserved keys filtered out. The read-back and the fresh
// read an update makes before it writes (tftags.Prior.WithCurrent) both use
// it, so the two cannot disagree about what counts as a tag.
func (a *apiLoadBalancer) customerTags() map[string]string {
	return reservedmeta.FilterNetwork(a.Tags)
}
