package application_gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/orphan"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/schemadoc"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/scopedecl"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

var (
	_ resource.Resource                   = &gatewayResource{}
	_ resource.ResourceWithImportState    = &gatewayResource{}
	_ resource.ResourceWithConfigure      = &gatewayResource{}
	_ resource.ResourceWithValidateConfig = &gatewayResource{}
	_ resource.ResourceWithModifyPlan     = &gatewayResource{}
)

type gatewayResource struct {
	client *client.Client

	// createTimeout, deleteTimeout and pollInterval used to be PACKAGE
	// VARIABLES so a test could shrink them. They are fields on the seam the
	// rest of the provider uses: same injection mechanism, no shared mutable
	// package state, and the timeouts block sits on top of these defaults (see
	// resolveBudgets).
	createTimeout time.Duration
	deleteTimeout time.Duration
	pollInterval  time.Duration
}

// NewResource returns a new Application Gateway resource factory.
func NewResource() resource.Resource {
	return &gatewayResource{}
}

func (r *gatewayResource) getPollInterval() time.Duration {
	if r.pollInterval > 0 {
		return r.pollInterval
	}
	return 5 * time.Second
}

// getCreateTimeout is the CREATE wait budget's default — the timeouts block's
// create fallback. Raised from 20m to 30m (2026-09-16, expert review on the
// D3-D8 raise): 20m gave the wait exactly the platform's readiness budget
// (managedServiceReadyTimeout, provisioning internal/activity/managed_readiness.go:20,
// consumed by the appgw readiness activity at appgw_activities.go:1130) while
// VM/volume/network legs of the same saga run BEFORE readiness inside the
// shared 30m CategoryLongRunning envelope — the default expired at the very
// moment readiness reached its platform cap. 30m matches the envelope and
// the managed-instance family (postgres_instance first, 2026-09-03; the D8
// family 2026-09-16). State is written before the wait (Leg A), so a timed-out
// create is tracked, never orphaned.
func (r *gatewayResource) getCreateTimeout() time.Duration {
	if r.createTimeout > 0 {
		return r.createTimeout
	}
	return 30 * time.Minute
}

func (r *gatewayResource) getDeleteTimeout() time.Duration {
	if r.deleteTimeout > 0 {
		return r.deleteTimeout
	}
	return 15 * time.Minute
}

// resolveBudgets turns the configured timeouts block into effective budgets,
// falling back per verb to the same value this resource has always hardcoded.
// Routing the defaults through the accessors keeps the test-injection seam
// intact: a test that shrinks createTimeout shrinks every wait that does not
// carry an explicit timeouts override, exactly as before. Update has no wait
// (a name PATCH is synchronous), so its budget is never consulted.
func (r *gatewayResource) resolveBudgets(m *timeouts.Model) timeouts.Budgets {
	defaults := timeouts.Budgets{Create: r.getCreateTimeout(), Update: r.getCreateTimeout(), Delete: r.getDeleteTimeout()}
	budgets, err := m.Resolve(defaults)
	if err != nil {
		// Unreachable via HCL (the block validator rejects bad durations at
		// plan time); degrade to the defaults rather than fail a wait.
		return defaults
	}
	return budgets
}

func (r *gatewayResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application_gateway"
}

func (r *gatewayResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Frostmoln Application Gateway: one Public IP fronting many services " +
			"in your VPC, routed by host and URL path, with TLS termination and a Web Application Firewall.\n\n" +
			"Listeners, routes, backend pools, backends and published WAF versions are all " +
			"**authored** against this gateway and do not take effect until they are applied to the " +
			"appliance. `config_generation` is what has been authored; `config_revision` is what the " +
			"appliance has acknowledged. When they differ there is a change the gateway is not serving." +
			"\n\n" +
			schemadoc.GatewayOrderingNote("frostmoln_application_gateway") +
			"\n\n" + scopedecl.Summary("frostmoln_application_gateway"),
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the Application Gateway.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the Application Gateway.",
				Required:    true,
			},
			"flavor_id": schema.StringAttribute{
				Description: "The flavor (size) of the Application Gateway, e.g. `agw.co1.medium`. " +
					"Changing this forces a new resource. Available sizes and their structural limits " +
					"are in the `frostmoln_appgw_flavors` data source.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"version": schema.StringAttribute{
				Description: "The appliance version this gateway runs. Read-only: the " +
					"version is platform-managed and chosen by the server at create. You " +
					"author routes, backends and WAF rules, never the data-plane " +
					"configuration, so there is no version contract to pin here. WAF " +
					"ruleset versions, which you do control, are on the WAF policy.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					// Keep the known value across an in-place update. Without it
					// every `name` change renders `version = "x" -> (known after
					// apply)` for a value that is not changing. RequiresReplace is
					// deliberately NOT here: the practitioner cannot set this
					// attribute any more, so no configured value can force one.
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"vpc_id": schema.StringAttribute{
				Description: "The VPC the gateway lives in. Changing this forces a new resource.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"subnet_id": schema.StringAttribute{
				Description: "The subnet the gateway's appliance attaches to. Changing this forces a new resource.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"public_ip_mode": schema.StringAttribute{
				Description: "Where the gateway's public address comes from.\n\n" +
					"* `allocated` (default) — the platform draws an address from the pool and " +
					"**releases it when the gateway is destroyed**.\n" +
					"* `selected` — use an address you already hold, named by `public_ip_id`. It is " +
					"used as-is and is **never released** when the gateway is destroyed.\n\n" +
					"Changing this forces a new resource.",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("allocated"),
				Validators: []validator.String{
					stringvalidator.OneOf("allocated", "selected"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"public_ip_id": schema.StringAttribute{
				Description: "The ID of a Public IP you already own, used when `public_ip_mode` is " +
					"`selected`. Changing this forces a new resource.\n\n" +
					"This is **not** populated for a pool-allocated gateway: the allocated address is " +
					"visible as `public_ip` and has no id here, so that this attribute round-trips " +
					"exactly what you configured.\n\n" +
					"See the gateway ordering note on this resource: an Application Gateway attaches " +
					"a public address in **both** `public_ip_mode` values, so that note applies " +
					"whether or not you set this attribute.",
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"status": schema.StringAttribute{
				Description: "The gateway's lifecycle state.",
				Computed:    true,
			},
			"public_ip": schema.StringAttribute{
				Description: "The gateway's public address.",
				Computed:    true,
			},
			"private_ip": schema.StringAttribute{
				Description: "The appliance's address inside your VPC.",
				Computed:    true,
			},
			"vpc_cidr": schema.StringAttribute{
				Description: "The gateway's VPC range. Backend addresses are validated against it.",
				Computed:    true,
			},
			"config_generation": schema.Int64Attribute{
				Description: "The configuration generation that has been AUTHORED.",
				Computed:    true,
			},
			"config_revision": schema.Int64Attribute{
				Description: "The configuration generation the appliance has ACKNOWLEDGED. Null until " +
					"something has been applied. When it differs from `config_generation` there is a " +
					"change the gateway is not yet serving.",
				Computed: true,
			},
			"config_status": schema.StringAttribute{
				Description: "What happened to the last configuration apply: `pending`, `applying`, " +
					"`applied`, `failed` or `unknown`. Distinct from `status`, which is the appliance's " +
					"lifecycle — a gateway can be `running` while its last configuration change was refused.",
				Computed: true,
			},
			"config_detail": schema.StringAttribute{
				Description: "The appliance's own words when it refused a configuration.",
				Computed:    true,
			},
			"waf_policy_id": schema.StringAttribute{
				Description: "The WAF policy attached to this gateway, if any.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The creation timestamp.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				Description: "The last update timestamp.",
				Computed:    true,
			},
		},
		Blocks: map[string]schema.Block{
			// Customer-tunable wait budgets: defaults hardcode create 30m
			// (was 20m — the platform's readiness budget alone — before the
			// 2026-09-16 raise to the shared 30m saga envelope) and delete
			// 15m. A
			// timeouts change is an in-place no-op on real infrastructure —
			// verified by the Gate 2 smoke test (project-docs/product/
			// TF-CONVERGENCE-WALL-PLAN.md). The 2h config-apply ceiling is NOT
			// here: that poll is appgw_config_apply's own deliberate verdict
			// machine, matched to provisioning's apply budget.
			"timeouts": timeouts.Schema(),
		},
	}
	resp.Schema.Attributes["tags"] = tftags.OfferTagsAttribute("Resource tags on the gateway: your own key/value " +
		"metadata for search and filtering (`?tag=key=value` in the API, `--tag` in the fm CLI), stored by the " +
		"platform only and never pushed to the appliance. Changing them updates the gateway in place: no config " +
		"apply, no `config_generation` change. The gateway's listeners, routes, pools and other children carry " +
		"their own tags.")
	resp.Schema.Attributes["tags_all"] = tftags.TagsAllAttribute()
	resp.Schema.Attributes[maintwindow.Attribute] = maintwindow.ResourceAttribute("Application Gateway", "A gateway whose configuration was never applied is not updated until it has been applied once.")
	resp.Schema.Attributes["image_version"] = maintwindow.ImageVersionResourceAttribute()
}

// ModifyPlan plans tags_all: a default_tags change, or a managed key's drift,
// plans an in-place update of the gateway's tags.
func (r *gatewayResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	tftags.PlanTagsAll(ctx, r.client.DefaultTags(), req, resp)
	tftags.WarnOfferTagBudget(ctx, r.client.DefaultTags(), req, resp)
}

// ValidateConfig refuses the two public-IP combinations that are wrong before
// they reach the server.
//
// Worth catching at plan time rather than apply time specifically because
// getting this pair wrong is how a practitioner either loses an address they
// own or is billed for one they did not ask for.
func (r *gatewayResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg GatewayModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// An unknown value cannot be judged yet -- it is resolved at apply.
	if cfg.PublicIPMode.IsUnknown() || cfg.PublicIPID.IsUnknown() {
		return
	}
	mode := cfg.PublicIPMode.ValueString()
	if cfg.PublicIPMode.IsNull() {
		mode = "allocated"
	}
	hasID := !cfg.PublicIPID.IsNull() && cfg.PublicIPID.ValueString() != ""

	switch {
	case mode == "allocated" && hasID:
		resp.Diagnostics.AddAttributeError(path.Root("public_ip_id"),
			"public_ip_id Requires public_ip_mode = \"selected\"",
			"With public_ip_mode = \"allocated\" the platform draws the address itself and "+
				"releases it when the gateway is destroyed, so naming one has no effect. "+
				"Set public_ip_mode = \"selected\" to use an address you already own.")
	case mode == "selected" && !hasID:
		resp.Diagnostics.AddAttributeError(path.Root("public_ip_id"),
			"public_ip_id Is Required With public_ip_mode = \"selected\"",
			"public_ip_mode = \"selected\" means \"use an address I already hold\", so "+
				"public_ip_id must name it.")
	}
}

func (r *gatewayResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Provider Data",
			fmt.Sprintf("Expected *client.Client, got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *gatewayResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan GatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mode := plan.PublicIPMode.ValueString()
	if mode == "" {
		mode = "allocated"
	}
	createReq := apiCreateGatewayRequest{
		Name:         plan.Name.ValueString(),
		FlavorID:     plan.FlavorID.ValueString(),
		VPCID:        plan.VPCID.ValueString(),
		SubnetID:     plan.SubnetID.ValueString(),
		PublicIPMode: mode,
	}
	if !plan.PublicIPID.IsNull() && !plan.PublicIPID.IsUnknown() {
		createReq.PublicIPID = plan.PublicIPID.ValueString()
	}
	createReq.MaintenanceWindow = maintwindow.ForCreate(plan.MaintenanceWindow)
	defaults := r.client.DefaultTags()
	createReq.Tags = tftags.ForCreate(ctx, defaults, plan.Tags, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.Post(ctx, r.client.TenantPath("/application-gateways"), createReq)
	if err != nil {
		resp.Diagnostics.AddError("Failed to Create Application Gateway", err.Error())
		return
	}
	tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)

	created, err := client.ParseResponse[apiCreateGatewayResponse](apiResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to Parse Application Gateway Response", err.Error())
		return
	}
	if created.Gateway == nil || created.Gateway.ID == "" {
		resp.Diagnostics.AddError("Application Gateway Create Returned No Gateway",
			"The server accepted the create but returned no gateway to track.")
		return
	}
	operationID := created.OperationID

	// 🔴 WRITE STATE BEFORE WAITING. The gateway row EXISTS from this point on,
	// and the wait can fail or the run be interrupted. Without this the
	// practitioner is left with a real gateway -- billed, holding a Public IP --
	// that Terraform has never heard of and will never destroy.
	budgets := r.resolveBudgets(plan.Timeouts)
	plan.fromAPI(created.Gateway)
	plan.tagsFromAPI(ctx, created.Gateway, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if operationID != "" {
		if _, waitErr := r.client.WaitForOperation(ctx, operationID, r.getPollInterval(), budgets.Create); waitErr != nil {
			resp.Diagnostics.AddError("Application Gateway Provisioning Failed",
				fmt.Sprintf("The gateway %s was created but provisioning did not complete: %s\n\n"+
					"It is recorded in state; inspect it with `terraform state show` and destroy or "+
					"retry as appropriate.", created.Gateway.ID, waitErr.Error()))
			return
		}
	}

	// Re-read: the address, the private IP and the VPC range only exist once
	// the saga has run, so the accepted body cannot carry them.
	gw, err := r.read(ctx, created.Gateway.ID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to Read Application Gateway After Creation", err.Error())
		return
	}
	plan.fromAPI(gw)
	plan.tagsFromAPI(ctx, gw, &resp.Diagnostics)
	maintwindow.SettleFromPlan(ctx, req.Plan, &plan.MaintenanceWindow, &plan.ImageVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gatewayResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state GatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	gw, err := r.read(ctx, state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to Read Application Gateway", err.Error())
		return
	}
	// A soft-deleted gateway reads back with status "deleted". Treating that as
	// present would leave a tombstone in state that never converges.
	if gw.Status == "deleted" {
		resp.State.RemoveResource(ctx)
		return
	}
	state.fromAPI(gw)
	state.tagsFromAPI(ctx, gw, &resp.Diagnostics)
	tftags.FinishRead(ctx, req.Private, resp.Private, r.client.DefaultTags(), &state.Tags, state.TagsAll, &resp.Diagnostics)

	// 🔴 SAY SO WHEN THE GATEWAY IS NOT SERVING WHAT WAS AUTHORED.
	//
	// config_generation is what has been written; config_revision is what the
	// appliance acknowledged. When they differ there is a change the gateway is
	// not serving, and the most common cause is a configuration with no
	// frostmoln_appgw_config_apply resource in it — Terraform records listeners
	// and routes, reports success, and nothing reaches the appliance.
	//
	// A warning rather than an error: the gap is legitimate mid-change, and an
	// error would break a plan for a state the practitioner may be about to fix
	// in the same apply. But it must not be SILENT, because silence here reads
	// as convergence.
	// Not while an apply is in flight, and not for a gateway with nothing
	// authored yet: a freshly created gateway sits at generation 0 with a NULL
	// revision, and warning there tells the practitioner to add a resource that
	// would dispatch an empty bootstrap config. Both would train the reader to
	// skip the warning, which costs exactly the signal it exists for.
	unconverged := gw.ConfigRevision == nil || *gw.ConfigRevision != gw.ConfigGeneration
	if unconverged && gw.ConfigGeneration > 0 && gw.ConfigStatus != "applying" {
		ack := "nothing"
		if gw.ConfigRevision != nil {
			ack = fmt.Sprintf("revision %d", *gw.ConfigRevision)
		}
		resp.Diagnostics.AddWarning(
			"Application Gateway Is Not Serving Its Authored Configuration",
			fmt.Sprintf("Gateway %s has authored generation %d but the appliance has acknowledged "+
				"%s (status %q).\n\nAuthoring a listener, route, backend, certificate or WAF "+
				"publication records it; it does not dispatch it. Declare a "+
				"frostmoln_appgw_config_apply resource for this gateway so `terraform apply` "+
				"makes the change take effect.",
				gw.ID, gw.ConfigGeneration, ack, gw.ConfigStatus),
		)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *gatewayResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state GatewayModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Name and tags are the only in-place changes; every other attribute carries
	// RequiresReplace, so reaching here with anything else changed is not
	// possible. ONE PATCH carries only what changed (the PATCH is partial). Tags are
	// sent when the platform's set would change — computed against the tags the
	// gateway holds right now, so a key added outside Terraform is kept.
	id := state.ID.ValueString()
	var patch apiUpdateGatewayRequest
	if !plan.Name.Equal(state.Name) {
		name := plan.Name.ValueString()
		patch.Name = &name
	}
	defaults := r.client.DefaultTags()
	tags, err := tftags.OfferTagsToWrite(ctx, defaults, plan.Tags, state.Tags, state.TagsAll, req.Private,
		func(ctx context.Context) (map[string]string, error) {
			cur, err := r.read(ctx, id)
			if err != nil {
				return nil, err
			}
			return tftags.OfferCustomerTags(cur.Tags), nil
		}, &resp.Diagnostics)
	if err != nil {
		resp.Diagnostics.AddError("Failed to Read Current Tags", tftags.CurrentTagsReadFailed+err.Error())
		return
	}
	if resp.Diagnostics.HasError() {
		return
	}
	patch.Tags = tags
	// The window, in a write of its own: sent only when the plan moves it. A window
	// change needs no configuration apply.
	if maintwindow.Apply(ctx, r.client, r.client.TenantPath(fmt.Sprintf("/application-gateways/%s", id)), true,
		plan.MaintenanceWindow, state.MaintenanceWindow, "Application Gateway", &resp.Diagnostics) {
		return
	}
	var gw *apiGateway
	if patch.Name != nil || patch.Tags != nil {
		apiResp, err := r.client.Patch(ctx,
			r.client.TenantPath(fmt.Sprintf("/application-gateways/%s", id)), patch)
		if err != nil {
			resp.Diagnostics.AddError("Failed to Update Application Gateway", err.Error())
			return
		}
		if gw, err = client.ParseResponse[apiGateway](apiResp); err != nil {
			resp.Diagnostics.AddError("Failed to Parse Application Gateway Response", err.Error())
			return
		}
	} else if gw, err = r.read(ctx, id); err != nil {
		resp.Diagnostics.AddError("Failed to Read Application Gateway After Update", err.Error())
		return
	}
	// The platform now holds the desired set, whether or not this update had to
	// write it; that also ends an import's pending state.
	tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)
	plan.fromAPI(gw)
	plan.tagsFromAPI(ctx, gw, &resp.Diagnostics)
	maintwindow.SettleFromPlan(ctx, req.Plan, &plan.MaintenanceWindow, &plan.ImageVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *gatewayResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state GatewayModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	subject := state.ID.ValueString()
	budgets := r.resolveBudgets(state.Timeouts)

	deadline := time.Now().Add(budgets.Delete)
	apiResp, err := r.deleteWhileUpdating(ctx,
		r.client.TenantPath(fmt.Sprintf("/application-gateways/%s", subject)), deadline)
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to Delete Application Gateway", err.Error())
		return
	}

	// A 202 carries an operation to wait on. Anything else means the delete was
	// synchronous and there is nothing to poll.
	if !apiResp.IsAccepted() {
		return
	}
	op, err := client.ParseResponse[client.Operation](apiResp)
	if err != nil || op.OperationID == "" {
		// The delete saga IS running; this client simply cannot watch it. That
		// is classified — NOT a success, NOT a verified absence — and the row
		// STAYS: dropping it here is exactly what this resource's create-side
		// write-state-before-waiting exists to prevent, arriving from the other
		// end. If the saga then fails, the appliance, its volume, both security
		// groups and (in allocated mode) the Public IP stay in the tenant's
		// project, billing, with nothing in state that will ever destroy them.
		unwatched := err
		if unwatched == nil {
			unwatched = fmt.Errorf("the delete was accepted but returned no operation id")
		}
		orphan.AddDeleteOutcome(&resp.Diagnostics, client.OperationUnknown, "Application Gateway", subject, unwatched)
		return
	}
	if _, waitErr := r.client.WaitForOperation(ctx, op.OperationID, r.getPollInterval(), max(time.Until(deadline), r.getPollInterval())); waitErr != nil {
		orphan.AddDeleteOutcome(&resp.Diagnostics,
			r.client.ClassifyOperationFailure(ctx, op.OperationID),
			"Application Gateway", subject, waitErr)
	}
}

// ImportState validates the id rather than passing it through.
//
// 🔴 THIS IS THE ID THAT BECOMES THE FINAL SEGMENT OF A DELETE. The client
// assembles URLs with path.Join, which cleans dot segments, so a passthrough id
// of "../../../v1/tenants/<t>/vpcs/<v>" would address a different resource
// entirely — with the caller's own credential — and `terraform destroy` would
// then issue the DELETE against it. Terraform 1.5+ `import` blocks take the id
// as a config expression, so it can come from a tfvars file or a shared module.
//
// Every other resource in this family already parses its composite id through
// ParseImportID; a single-segment id is not a reason to skip the check.
func (r *gatewayResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := client.ParseImportID(req.ID, "gateway_id")
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[0])...)
	tftags.MarkImported(ctx, resp.Private, &resp.Diagnostics)
}

func (r *gatewayResource) read(ctx context.Context, id string) (*apiGateway, error) {
	apiResp, err := r.client.Get(ctx, r.client.TenantPath(fmt.Sprintf("/application-gateways/%s", id)), nil)
	if err != nil {
		return nil, err
	}
	return client.ParseResponse[apiGateway](apiResp)
}

// gatewayUpdatingCode is the 409 a delete gets while the platform replaces the
// gateway's appliance in an image update (status `updating`). Nothing was started; the
// delete is accepted once the update ends.
const gatewayUpdatingCode = "GATEWAY_UPDATING"

// deleteWhileUpdating sends the DELETE and, while the gateway answers 409
// GATEWAY_UPDATING, retries it every poll interval until deadline (the delete timeout).
// Every other answer, including the other 409s (another change landed; re-read and
// retry is the practitioner's call), returns on the first attempt.
func (r *gatewayResource) deleteWhileUpdating(ctx context.Context, path string, deadline time.Time) (*client.Response, error) {
	for {
		apiResp, err := r.client.Delete(ctx, path)
		var apiErr *client.APIError
		if err == nil || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict || apiErr.Code != gatewayUpdatingCode {
			return apiResp, err
		}
		if !time.Now().Add(r.getPollInterval()).Before(deadline) {
			return apiResp, fmt.Errorf("the gateway was still being updated to a newer platform image when the delete timeout ran out; "+
				"apply again once its status is no longer `updating`: %w", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(r.getPollInterval()):
		}
	}
}
