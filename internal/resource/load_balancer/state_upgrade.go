package load_balancer

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
)

// loadBalancerModelV0 is the schema-version-0 state model. It differs from the
// current model in exactly one attribute: the type was called `provider_type`
// and held the implementation driver name ("amphora"/"ovn").
type loadBalancerModelV0 struct {
	ID                 types.String `tfsdk:"id"`
	Name               types.String `tfsdk:"name"`
	VPCID              types.String `tfsdk:"vpc_id"`
	SubnetID           types.String `tfsdk:"subnet_id"`
	Description        types.String `tfsdk:"description"`
	VIPAddress         types.String `tfsdk:"vip_address"`
	Scheme             types.String `tfsdk:"scheme"`
	PublicIPID         types.String `tfsdk:"public_ip_id"`
	PublicIPAddress    types.String `tfsdk:"public_ip_address"`
	Provider           types.String `tfsdk:"provider_type"`
	FlavorID           types.String `tfsdk:"flavor_id"`
	Tags               types.Map    `tfsdk:"tags"`
	VIPPortID          types.String `tfsdk:"vip_port_id"`
	Status             types.String `tfsdk:"status"`
	ProvisioningStatus types.String `tfsdk:"provisioning_status"`
	OperatingStatus    types.String `tfsdk:"operating_status"`
	CreatedAt          types.String `tfsdk:"created_at"`
	UpdatedAt          types.String `tfsdk:"updated_at"`
}

// priorSchemaV1 is the version-1 schema: the current one plus the retired
// flavor_id. Only its Type() is ever read (see priorSchemaV0), so the attribute
// is declared in its plainest form.
//
// flavor_id is declared even though the framework decodes stored state with
// IgnoreUndefinedAttributes and would silently skip the key without it. Naming
// it makes the drop a decision of this file rather than a side effect of a
// decode option, and lets the upgrader see -- and the tests assert on -- the
// value it is discarding.
func (r *loadBalancerResource) priorSchemaV1(ctx context.Context) *schema.Schema {
	var current resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &current)

	attrs := make(map[string]schema.Attribute, len(current.Schema.Attributes)+1)
	for name, attr := range current.Schema.Attributes {
		attrs[name] = attr
	}
	attrs["flavor_id"] = schema.StringAttribute{Optional: true}

	prior := current.Schema
	prior.Attributes = attrs
	prior.Version = 1
	return &prior
}

// priorSchemaV0 derives the version-0 schema from the version-1 one by
// renaming the single attribute that changed between them.
//
// What the framework actually uses this for is narrow: only PriorSchema.Type()
// is read, to decode the stored JSON. Defaults, validators and plan modifiers
// are never consulted at upgrade time, so reusing the current attribute
// definitions is inert.
//
// Deriving rather than restating all eighteen attributes keeps the two from
// drifting on the axis that matters HERE -- an attribute present on disk in v0
// state but missing from this schema would be dropped from the upgraded state.
//
// The derivation is not free of risk, and the risk is the opposite of what it
// looks like: because it tracks the CURRENT types, changing another attribute's
// type later (say tags from map(string)) would make this schema claim the new
// type while real v0 JSON on disk still holds the old one, and the decode would
// fail for everyone still on v0. The test below cannot catch that -- it builds
// its input from this same schema, so it is tautological on types. A literal v0
// JSON fixture is what would catch it; noted here rather than left implicit.
func (r *loadBalancerResource) priorSchemaV0(ctx context.Context) *schema.Schema {
	v1 := r.priorSchemaV1(ctx)

	attrs := make(map[string]schema.Attribute, len(v1.Attributes))
	for name, attr := range v1.Attributes {
		attrs[name] = attr
	}
	attrs["provider_type"] = attrs["type"]
	delete(attrs, "type")
	// tags_all did not exist at v0 either; the upgrader derives it.
	delete(attrs, "tags_all")
	// Nor did maintenance_window; the upgrader writes it null and the next read fills it.
	delete(attrs, maintwindow.Attribute)

	prior := *v1
	prior.Attributes = attrs
	// v0 state PREDATES the customer-tunable timeouts block: none was ever
	// written to disk, so the prior schema must not declare one — carrying it
	// would make the framework hand the upgrader a value whose object type has
	// a `timeouts` field the v0 model struct (and every real v0 state row)
	// lacks, failing the decode with a struct/object mismatch.
	prior.Blocks = nil
	prior.Version = 0
	return &prior
}

// UpgradeState migrates state written by older provider versions. Each entry
// upgrades straight to the CURRENT schema, as the framework requires:
//
//   - 0: `provider_type` held the implementation driver name (below).
//   - 1: flavor_id existed. It is retired: customers choose only `type`, the
//     platform offers no load balancer flavors, and no load balancer was ever
//     created with one -- a configuration that set it failed at create -- so
//     every real state holds flavor_id = null and dropping it loses nothing.
//     A configuration still naming it fails with "Unsupported argument", which
//     is the intended signal: there is no value it could carry.
//
// These are the resource's OWN versions. idform.Wrap adds one on the wire and
// chains these upgraders under it, so the row the previous release wrote (own
// v1, wire 2) reaches idform's id-rewrite step instead, which decodes against
// the current schema ignoring undefined attributes and so drops flavor_id too.
// upgrade_rpc_test.go drives all three wire versions through the real RPCs.
//
// Version 0, in detail:
//
// WHY THIS IS REQUIRED, not a nicety. `provider_type` forces replacement, and
// it carried a schema default, so it is present in EVERY existing state
// whether or not the practitioner ever set it. Without this upgrader the first
// plan after the provider bump sees the attribute vanish and `type` appear with
// its own default, and proposes to destroy and recreate every load balancer the
// customer has -- which means a new VIP and an outage, for a rename.
//
// The value is canonicalised at the same time: "amphora" becomes "l7" and "ovn"
// becomes "l4", so state matches what a current configuration says and what the
// API now returns.
func (r *loadBalancerResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: r.priorSchemaV0(ctx),
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				var old loadBalancerModelV0
				resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
				if resp.Diagnostics.HasError() {
					return
				}

				// An absent prior value resolves to l7, not null. The v0 schema
				// defaulted to "amphora", so an existing load balancer is an l7
				// one even when the practitioner never wrote the attribute.
				// Carrying a null through instead would leave state disagreeing
				// with the new default and plan a replacement -- the exact
				// outcome this upgrader exists to prevent.
				// The old spelling is mapped HERE and nowhere else. This is
				// the only code that reads pre-rename DATA, so it is the only
				// place the retired values can legitimately appear -- the
				// request path, the response path and the validator are all
				// canonical-only. Keeping the mapping local is what stops it
				// leaking back into live code paths as a general-purpose
				// "accept either" helper.
				newType := "l7"
				if !old.Provider.IsNull() && !old.Provider.IsUnknown() {
					switch old.Provider.ValueString() {
					case "ovn", "l4":
						newType = "l4"
					}
				}

				// tags_all is new since v0. v0's `tags` was read back verbatim
				// (every non-reserved key the platform held), which is exactly
				// what tags_all holds now, so it seeds it; an untagged v0 load
				// balancer holds none. A refresh replaces it with the platform's
				// set either way, and seeding it keeps a `plan -refresh=false`
				// right after the upgrade from predicting a tag change that
				// is not there.
				tagsAll := old.Tags
				if tagsAll.IsNull() || tagsAll.IsUnknown() {
					tagsAll = types.MapValueMust(types.StringType, map[string]attr.Value{})
				}

				resp.Diagnostics.Append(resp.State.Set(ctx, LoadBalancerModel{
					ID:              old.ID,
					Name:            old.Name,
					VPCID:           old.VPCID,
					SubnetID:        old.SubnetID,
					Description:     old.Description,
					VIPAddress:      old.VIPAddress,
					Scheme:          old.Scheme,
					PublicIPID:      old.PublicIPID,
					PublicIPAddress: old.PublicIPAddress,
					Type:            types.StringValue(newType),
					// flavor_id is dropped here too: v0 state skips the v1
					// upgrader, so this is the only place its v0 copy goes.
					Tags:               old.Tags,
					TagsAll:            tagsAll,
					VIPPortID:          old.VIPPortID,
					Status:             old.Status,
					ProvisioningStatus: old.ProvisioningStatus,
					OperatingStatus:    old.OperatingStatus,
					CreatedAt:          old.CreatedAt,
					UpdatedAt:          old.UpdatedAt,
					MaintenanceWindow:  maintwindow.NullValue(),
				})...)
			},
		},
		1: {
			PriorSchema:   r.priorSchemaV1(ctx),
			StateUpgrader: dropRetiredFlavorID,
		},
	}
}

// dropRetiredFlavorID upgrades version-1 state by carrying every attribute and
// block of the current schema through from the prior state and leaving
// flavor_id behind. It is built against the CURRENT object type, so it can
// neither keep the retired key nor lose a live one: anything current that the
// stored state predates (tags_all, timeouts on the oldest v1 rows) arrives
// null, exactly as the passthrough decode would have produced it.
func dropRetiredFlavorID(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
	var prior map[string]tftypes.Value
	if err := req.State.Raw.As(&prior); err != nil {
		resp.Diagnostics.AddError("Failed to read prior load balancer state for upgrade", err.Error())
		return
	}

	objType, ok := resp.State.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		resp.Diagnostics.AddError("Unexpected schema type", "the load balancer schema is not an object")
		return
	}

	out := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		if v, present := prior[name]; present {
			out[name] = v
		} else {
			out[name] = tftypes.NewValue(attrType, nil)
		}
	}
	resp.State.Raw = tftypes.NewValue(objType, out)
}
