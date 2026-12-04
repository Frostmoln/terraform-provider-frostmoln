package apache_instance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/orphan"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/planmod"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/schemadoc"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/scopedecl"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/stateupgrade"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tlsattr"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/unenacted"
)

var (
	_ resource.Resource                 = &apacheInstanceResource{}
	_ resource.ResourceWithImportState  = &apacheInstanceResource{}
	_ resource.ResourceWithUpgradeState = &apacheInstanceResource{}
	_ resource.ResourceWithModifyPlan   = &apacheInstanceResource{}
)

// NewResource returns a new apache_instance resource factory.
func NewResource() resource.Resource {
	return &apacheInstanceResource{}
}

type apacheInstanceResource struct {
	client       *client.Client
	pollInterval time.Duration
	pollTimeout  time.Duration
}

func (r *apacheInstanceResource) getPollInterval() time.Duration {
	if r.pollInterval > 0 {
		return r.pollInterval
	}
	return 5 * time.Second
}

// getPollTimeout is the DEFAULT wait budget — the timeouts block's fallback
// per verb. Raised from 15m to 30m (audit D8): the saga's readiness step
// alone — apt + package install + init + the in-VM console probe on a slow
// mirror (managedServiceReadyTimeout, provisioning
// internal/activity/managed_readiness.go:20, consumed at
// webserver_activities.go) is budgeted 20 minutes, inside a 30-minute
// CategoryLongRunning envelope, and it is the LAST leg of the create saga,
// behind the VM/volume/network steps. The config-apply wait in this file
// already followed the same rule (configApplyTimeout pinned to the platform's
// 2h applyConfigPollDeadline); the create saga's ceiling now follows it too.
//
// 30m sits exactly ON the platform's envelope, not under it: a saga that
// legitimately outruns the envelope is the platform's own failure to give a
// verdict on, and the platform's row is richer than the provider's generic
// timeout — a practitioner expecting those cases raises the budget via the
// timeouts block and keeps reading the platform's answer.
func (r *apacheInstanceResource) getPollTimeout() time.Duration {
	if r.pollTimeout > 0 {
		return r.pollTimeout
	}
	return 30 * time.Minute
}

// configApplyTimeout bounds the wait for a config apply. It MATCHES provisioning's
// applyConfigPollDeadline (2h, itself pinned to the agent job's queue-side TTL): a shorter
// ceiling would give up on an apply the platform still considers live, and because the
// instance read-back returns the stored revision without its status, the next plan would
// then converge on a configuration the server never loaded.
const configApplyTimeout = 2 * time.Hour

func (r *apacheInstanceResource) getConfigApplyTimeout() time.Duration {
	if r.pollTimeout > 0 {
		return r.pollTimeout
	}
	return configApplyTimeout
}

// resolveBudgets turns the configured timeouts block into effective budgets,
// falling back per verb to the same value this resource has always hardcoded
// (getPollTimeout's 30m — 15m before 2026-09-16). Routing the defaults through
// the accessor keeps the test-injection seam intact: a test that shrinks
// pollTimeout shrinks every wait that does not carry an explicit timeouts
// override, exactly as before.
// The type-config apply's 2h ceiling stays on its own accessor: it is pinned
// to provisioning's applyConfigPollDeadline, not to a per-verb wait budget.
func (r *apacheInstanceResource) resolveBudgets(m *timeouts.Model) timeouts.Budgets {
	budgets, err := m.Resolve(timeouts.Uniform(r.getPollTimeout()))
	if err != nil {
		// Unreachable via HCL (the block validator rejects bad durations at
		// plan time); degrade to the defaults rather than fail a wait.
		return timeouts.Uniform(r.getPollTimeout())
	}
	return budgets
}

// pollRunning waits until the instance returns to "running" state. The budget
// is the timeouts block's update (or create, during Create) override.
func (r *apacheInstanceResource) pollRunning(ctx context.Context, id string, budget time.Duration) (string, error) {
	return client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      budget,
		TargetStates: []string{"running"},
		ErrorStates:  []string{"error", "failed"},
		ResourceName: "apache_instance",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, r.client.TenantPath("/webservers/"+id), nil)
			if pollErr != nil {
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiWebserverInstance](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			return current.Status, nil
		},
	})
}

// resizeStorage grows the instance's storage online via POST /resize, then
// waits for the write's verdict. Grow-only: a shrink is refused in Update.
func (r *apacheInstanceResource) resizeStorage(ctx context.Context, id string, storageGB int, budget time.Duration) error {
	resp, err := r.client.Post(ctx, r.client.TenantPath("/webservers/"+id+"/resize"), apiResizeWebserverInstanceRequest{StorageGB: storageGB})
	if err != nil {
		return err
	}
	return r.awaitResize(ctx, id, resp, budget)
}

// awaitResize watches a resize write to its verdict, absorbing the resize gap
// (Ambix 01a03e62): a 202 answer carries an Operation — the saga is still
// running — and USED to be discarded (`if _, err := Post`) while a bare
// status-poll decided; that poll could satisfy itself on the still-current
// `running` before the saga moved the instance to `resizing` and never saw a
// resize that FAILED. The database and cache/webserver/messaging services
// synchronously CAS `running`→`resizing` before answering 202 (verified
// 2026-09-07), so the first poll now sees `resizing` — but the operation, not
// the status, is what carries the resize's verdict, so the 202 is polled to
// completion. The 200 {"status":"resizing"} answer is the legacy synchronous
// ack — the only case for the status-poll fallback.
func (r *apacheInstanceResource) awaitResize(ctx context.Context, id string, apiResp *client.Response, budget time.Duration) error {
	if !apiResp.IsAccepted() {
		_, fallbackErr := r.pollRunning(ctx, id, budget)
		return fallbackErr
	}
	op, opErr := client.ParseResponse[client.OperationResponse](apiResp)
	if opErr != nil || op.OperationID == "" {
		// The saga was accepted and its operation cannot be watched from here.
		// That is classified — NOT a success and NOT a failure: the resize may
		// still complete, and retrying blind can hit 409 RESIZE-backed states.
		unknown := opErr
		if unknown == nil {
			unknown = fmt.Errorf("the resize was accepted but returned no operation id")
		}
		return fmt.Errorf("resize was accepted but its outcome could not be tracked; the resize may "+
			"still be running — check the instance status (portal, `fm webserver apache instance list`) before retrying: %w", unknown)
	}
	if _, waitErr := r.client.WaitForOperation(ctx, op.OperationID, r.getPollInterval(), budget); waitErr != nil {
		return waitErr
	}
	_, runningErr := r.pollRunning(ctx, id, budget)
	return runningErr
}

// applyTypeConfig routes a type-config change to PUT /webservers/{id}/config — the
// only route that validates, renders and actuates it (the instance PUT rejects
// typeConfig with 400). An empty cfg resets the instance to its boot defaults.
//
// The apply is asynchronous: the ack reports configStatus "applying" and the server's own
// runtime validator can still reject the rendered config, so wait for a terminal state
// instead of declaring success on the 202.
func (r *apacheInstanceResource) applyTypeConfig(ctx context.Context, id string, cfg map[string]string) error {
	configPath := r.client.TenantPath("/webservers/" + url.PathEscape(id) + "/config")
	resp, err := r.client.Put(ctx, configPath, apiUpdateTypeConfigRequest{TypeConfig: cfg})
	if err != nil {
		return err
	}
	ack, err := client.ParseResponse[apiTypeConfigResponse](resp)
	if err != nil {
		return err
	}
	// Resolve only on a state that is genuinely terminal. Anything else — "applying", or
	// an ack that carries no status at all (the field is omitempty) — falls through to the
	// poll rather than being reported as a failed apply.
	switch ack.ConfigStatus {
	case "applied", "failed":
		return configApplyResult(ack)
	}

	var last apiTypeConfigResponse
	// terminalErr carries a better message for the two states synthesised below, which are
	// not platform statuses: they exist so the poller stops on the spot rather than
	// spinning to the (2 h) timeout.
	var terminalErr error
	if _, err := client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      r.getConfigApplyTimeout(),
		TargetStates: []string{"applied"},
		ErrorStates:  []string{"failed", "superseded", "gone"},
		ResourceName: "apache_instance config apply",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, configPath, nil)
			if pollErr != nil {
				if client.IsNotFound(pollErr) {
					// The instance was deleted out of band. WaitForState retries every
					// PollFunc error as transient, so without this the apply would block
					// for the whole timeout and then blame the timeout.
					terminalErr = fmt.Errorf("instance %s no longer exists; the config apply cannot complete", id)
					return "gone", nil
				}
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiTypeConfigResponse](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			switch {
			case current.ConfigVersion < ack.ConfigVersion:
				// A read of a revision older than the one we just started: keep polling
				// rather than resolve on a previous apply's terminal state.
				return "", nil
			case current.ConfigVersion > ack.ConfigVersion:
				// Another client (portal, fm CLI, a second workspace) applied a DIFFERENT
				// config while ours was in flight. Its terminal state says nothing about
				// ours, so fail closed instead of reporting someone else's outcome.
				terminalErr = fmt.Errorf(
					"config revision %d was superseded by revision %d applied by another client; "+
						"re-run to converge on the configuration in this Terraform configuration",
					ack.ConfigVersion, current.ConfigVersion,
				)
				return "superseded", nil
			}
			last = *current
			return current.ConfigStatus, nil
		},
	}); err != nil {
		if terminalErr != nil {
			return terminalErr
		}
		if last.ConfigStatus == "failed" {
			return configApplyResult(&last)
		}
		return err
	}
	return nil
}

// configApplyResult turns a terminal config apply state into an error (or nil when
// it applied). The failure message names the server's own rejection reason AND the fact
// that the platform keeps the rejected configuration stored: a later plan reads it back
// from the instance and shows no diff until it is corrected.
func configApplyResult(resp *apiTypeConfigResponse) error {
	if resp.ConfigStatus == "applied" {
		return nil
	}
	reason := resp.ConfigError
	switch {
	case reason == "":
		reason = "no reason reported by the platform"
	case len(reason) > maxConfigErrorBytes:
		// The platform caps the SERVER's own validator detail, but its infrastructure
		// failure paths pass a raw error through. Bound what lands in a practitioner's
		// (often archived) CI log. Type output is not guaranteed ASCII, so cut back to
		// a rune boundary rather than splitting a multibyte rune into U+FFFD.
		cut := maxConfigErrorBytes
		for cut > 0 && !utf8.RuneStart(reason[cut]) {
			cut--
		}
		reason = reason[:cut] + "… (truncated)"
	}
	return fmt.Errorf(
		"config apply finished in state %q: %s. The platform stores the rejected configuration, "+
			"so a later plan reads it back and shows no diff until the config is corrected",
		resp.ConfigStatus, reason,
	)
}

// refreshStateAfterPartialUpdate persists what an Update actually accomplished before it
// returns an error, so mutations that already succeeded (a storage resize, a name PUT)
// are not lost from state. Best-effort: a failure to read back leaves the prior state,
// which is exactly where the caller would have been anyway, so it adds no diagnostic of
// its own and lets the caller's real error stand.
func (r *apacheInstanceResource) refreshStateAfterPartialUpdate(ctx context.Context, id string, plan *ApacheInstanceModel, resp *resource.UpdateResponse) {
	apiResp, err := r.client.Get(ctx, r.client.TenantPath("/webservers/"+url.PathEscape(id)), nil)
	if err != nil {
		return
	}
	inst, err := client.ParseResponse[apiWebserverInstance](apiResp)
	if err != nil {
		return
	}
	var partial diag.Diagnostics
	plan.fromAPI(ctx, inst, &partial)
	if partial.HasError() {
		return
	}
	resp.State.Set(ctx, plan)
}

// setExposure toggles the instance's public exposure via the action endpoints
// (POST /expose | /unexpose), then waits for the returned async operation to
// finish. The actions are accepted-as-won only after convergence: the backend
// answers "already in desired state" with a 409 that covers BOTH the converged
// end state and a saga still running toward it (see IsAlreadyInDesiredState),
// so the helper polls the read-back to the requested state and errors the
// apply if the saga outlives the budget — never a silent green. The instance
// status stays "running" throughout (ADR-0097), so completion is tracked via
// the operation and the read-back, not an instance state transition.
func (r *apacheInstanceResource) setExposure(ctx context.Context, id string, desired bool, budget time.Duration) error {
	action := "unexpose"
	if desired {
		action = "expose"
	}
	resp, err := r.client.Post(ctx, r.client.TenantPath("/webservers/"+id+"/"+action), nil)
	if err != nil {
		if client.IsAlreadyInDesiredState(err) {
			// Already exposed / already not exposed / an expose operation
			// already in progress — the SAME 409 code covers both the converged
			// end state and a saga still running toward it, and nothing in the
			// error says which. So NEVER settle on it directly: returning nil
			// here (the old behaviour) let an update record state off a single
			// immediate read-back while an expose saga was still in flight —
			// recording public=false and an empty public_ip as a green apply,
			// convergence silently deferred. Instead WAIT FOR CONVERGENCE: poll
			// the read-back until it reports the requested state. An instance
			// that is already converged settles on the first poll (no wait); an
			// in-flight saga converges with it; a saga that fails or outlives
			// the update budget errors the apply. A 409 invalid_state ("cannot
			// expose an instance in <state> state") is NOT swallowed by this
			// helper and surfaces as a real error.
			if perr := r.pollPublicExposed(ctx, id, desired, budget); perr != nil {
				return fmt.Errorf("the expose operation for this instance was reported as already "+
					"in progress and did not finish within the update budget. Wait for the in-flight "+
					"operation to complete (an interrupted apply may have left it running), then "+
					"re-run this apply: %w", perr)
			}
			return nil
		}
		return err
	}
	op, err := client.ParseResponse[client.OperationResponse](resp)
	if err != nil {
		return err
	}
	if op.OperationID == "" {
		// Synchronous acknowledgement with no operation to poll.
		return nil
	}
	_, err = r.client.WaitForOperation(ctx, op.OperationID, r.getPollInterval(), budget)
	return err
}

// pollPublicExposed waits until the instance read-back reports public==desired.
// The create-with-public=true saga stamps exposure in a second write AFTER
// status=running (webserver syncer), so a create must wait for that write to
// land before its final read, otherwise the read could see public=false while
// the plan had public=true. On the update path the same wait also settles the
// swallowed "already in desired state" 409: convergence, not acceptance, is
// the success condition. It keeps polling while the instance is still
// "running" (not yet (un)exposed) and errors out if the instance drops into an
// error state or the budget expires with the saga unfinished — never settling
// an in-flight saga as green.
func (r *apacheInstanceResource) pollPublicExposed(ctx context.Context, id string, desired bool, budget time.Duration) error {
	target := "unexposed"
	if desired {
		target = "exposed"
	}
	_, err := client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      budget,
		TargetStates: []string{target},
		ErrorStates:  []string{"error", "failed"},
		ResourceName: "apache_instance exposure",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, r.client.TenantPath("/webservers/"+id), nil)
			if pollErr != nil {
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiWebserverInstance](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			if current.Public == desired {
				return target, nil
			}
			// Not yet in the requested state: surface a genuine error status,
			// else keep polling.
			return current.Status, nil
		},
	})
	return err
}

// ModifyPlan marks public_ip as unknown when the desired public value is
// changing on an existing instance. Exposure is action-based (expose/unexpose),
// so the Public IP is (re)assigned or released during Update; without this the
// public_ip attribute's UseStateForUnknown would pin the plan to the stale value
// and Terraform would reject the post-apply value as an inconsistent result.
func (r *apacheInstanceResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// tags_all: a default_tags change, or a managed key's drift, plans an in-place
	// update (it handles the destroy plan itself).
	tftags.PlanTagsAll(ctx, r.client.DefaultTags(), req, resp)
	tftags.WarnOfferTagBudget(ctx, r.client.DefaultTags(), req, resp)
	if resp.Diagnostics.HasError() {
		return
	}
	if req.State.Raw.IsNull() {
		tlsEnabledCreateRefusal(ctx, req, resp)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	// Only the in-place update case matters (create marks computed attrs unknown
	// already; destroy has no plan).
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}
	var plan, state ApacheInstanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.Public.Equal(state.Public) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("public_ip"), types.StringUnknown())...)
	}
	tlsEnabledUpdateWarning(ctx, req, resp)
}

// configuredTLSEnabled is the configuration's tls_enabled when it is a known `false`
// (`true` is the validator's, unenacted.BoolTrue): a value the platform may contradict.
func configuredTLSEnabled(ctx context.Context, cfg tfsdk.Config, diags *diag.Diagnostics) (types.Bool, bool) {
	var v types.Bool
	diags.Append(cfg.GetAttribute(ctx, path.Root("tls_enabled"), &v)...)
	return v, !diags.HasError() && !v.IsNull() && !v.IsUnknown() && !v.ValueBool()
}

// tlsEnabledCreateRefusal refuses a configured tls_enabled on a create: once TLS for
// managed webservers is available every new instance serves HTTPS, whatever the create
// says, so a configured `false` would fail the apply as an inconsistent result after the
// instance exists. Create-only (the caller guards it with req.State.Raw.IsNull()), so it
// never blocks a destroy.
func tlsEnabledCreateRefusal(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	if _, set := configuredTLSEnabled(ctx, req.Config, &resp.Diagnostics); !set {
		return
	}
	resp.Diagnostics.AddAttributeError(path.Root("tls_enabled"), tlsEnabledRefusalTitle, tlsEnabledCreateRefusalDetail)
}

// tlsEnabledUpdateWarning warns, at plan, about a configured tls_enabled other than the
// instance's known value (it serves a certificate; the configuration says false). Update
// refuses it before any request (tlsEnabledMismatch); an error here would also block a
// destroy.
func tlsEnabledUpdateWarning(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	cfg, set := configuredTLSEnabled(ctx, req.Config, &resp.Diagnostics)
	if !set {
		return
	}
	var prior types.Bool
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("tls_enabled"), &prior)...)
	if msg := tlsEnabledMismatch(cfg, prior); msg != "" {
		resp.Diagnostics.AddAttributeWarning(path.Root("tls_enabled"), tlsEnabledRefusalTitle, msg+" The apply will refuse it.")
	}
}

// tlsEnabledMismatch is the refusal of a configured tls_enabled against the instance's
// known prior value, or "" when there is none to refuse.
func tlsEnabledMismatch(cfg, prior types.Bool) string {
	if cfg.IsNull() || cfg.IsUnknown() || prior.IsNull() || prior.IsUnknown() || prior.Equal(cfg) {
		return ""
	}
	return fmt.Sprintf("tls_enabled is read-only and the instance reports %t: it serves HTTPS on 443 with a "+
		"certificate for its hostname. Remove tls_enabled from the configuration.", prior.ValueBool())
}

const tlsEnabledCreateRefusalDetail = "tls_enabled is read-only, and on a new instance the platform decides it: once " +
	"TLS for managed webservers is available every new instance serves HTTPS on 443, so a configured false could " +
	"not be kept.\n\nRemove tls_enabled from the configuration (it reads back the observed value). To serve the " +
	"site over HTTPS only, set require_tls = true."

func (r *apacheInstanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_apache_instance"
}

func (r *apacheInstanceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// v1: the HCL attribute flavor was renamed to flavor_id to match the
		// flagship frostmoln_instance and the cache/messaging offers (the wire
		// tag was always flavorId). See UpgradeState for the v0->v1 migration.
		Version: 1,
		Description: "Manages a managed Apache webserver instance in the Frostmoln platform." +
			"\n\n" +
			schemadoc.GatewayOrderingNote("frostmoln_apache_instance") +
			"\n\n" + scopedecl.Summary("frostmoln_apache_instance"),
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the Apache instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the Apache instance.",
				Required:    true,
			},
			"version": schema.StringAttribute{
				Description: "The Apache version (e.g. \"2.4\").",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"flavor_id": schema.StringAttribute{
				Description: "The flavor ID/size for the webserver instance (e.g. \"web.co1.small\", \"web.co1.medium\").",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					planmod.StringWarnOnChange("Changing flavor_id (flavor resize) is not yet supported for managed webserver instances. Keep the original flavor_id, or destroy and recreate the instance to change it."),
				},
			},
			"storage_gb": schema.Int64Attribute{
				Description: "The storage size requested, in GB (10^9 bytes). The platform allocates storage in whole units of 2^30 bytes, the smallest that holds the request, so `size_bytes` can be slightly larger than requested. An instance created before storage was requested in GB keeps the value it was created with, so its state does not drift. Can be increased in place (online resize); decreasing it is not supported.",
				Required:    true,
				PlanModifiers: []planmodifier.Int64{
					planmod.Int64GrowOnly("GB"),
					planmod.Int64GrowExceedsAllocation(),
				},
			},
			"size_bytes": schema.Int64Attribute{
				Description: "The true allocated storage in bytes (1 GB = 10^9 bytes): a 100 GB request allocates 100,931,731,456 bytes (100.93 GB). Null when the platform does not report it.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					planmod.Int64SizeBytes("storage_gb", "flavor_id"),
				},
			},
			"vpc_id": schema.StringAttribute{
				Description: "The VPC ID where the webserver instance will be deployed.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"subnet_id": schema.StringAttribute{
				Description: "The subnet ID where the webserver instance will be deployed.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			// tls_enabled carries NO pinning plan modifier (UseStateForUnknown before Phase 4e):
			// the platform sets it once the instance serves a certificate, so a prior value
			// pinned into an update plan would fail the apply as an inconsistent result.
			// Optional (not Computed-only) so an existing `tls_enabled = false` configuration
			// on an instance that serves no certificate keeps planning; see ModifyPlan.
			"tls_enabled": schema.BoolAttribute{
				Description: "Whether the instance serves HTTPS on 443 with a certificate for `hostname` from the Frostmoln " +
					"customer CA (trust the bundle from the `frostmoln_ca_bundle` data source). Read-only: once TLS for " +
					"managed webservers is available every new instance serves it; an instance built before TLS reports " +
					"false and gets no certificate later. Do not set it: `true` is refused at plan time, and so is " +
					"`false` on a new instance or against an instance that serves TLS. Public HTTPS (a public name) is " +
					"the `frostmoln_application_gateway`'s, or your own certificate's.",
				Optional: true,
				Computed: true,
				Validators: []validator.Bool{
					unenacted.BoolTrue(tlsEnabledRefusalTitle, tlsEnabledRefusalDetail),
				},
			},
			"require_tls": schema.BoolAttribute{
				Description: "Whether the site is served over HTTPS only: true makes port 80 only redirect to https; false " +
					"(the default when omitted) serves the site on port 80 beside HTTPS on 443. It never decides whether " +
					"HTTPS is served (see `tls_enabled`), and `port` stays 80 either way. An explicit `true` while TLS for " +
					"managed webservers is not available in the deployment is refused (`require_tls_unavailable`). Fixed " +
					"at create: changing it replaces the instance. Instances created before the setting existed report " +
					"false. True with `tls_enabled` false means the instance serves no usable site (it is in status " +
					"`error`); recreate it.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: tlsattr.RequireTLSPlanModifiers(),
			},
			"hostname": schema.StringAttribute{
				Description: "The instance's internal DNS name (`<label>.web.<vpc-label>.<tenant-label>.<org-label>.fm.internal`, " +
					"the label derived from the name at create), resolvable inside its VPC only; its TLS certificate is " +
					"issued for this name alone. Fixed once assigned: a rename does not move it. Null on an instance " +
					"built without TLS.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"php_enabled": schema.BoolAttribute{
				Description: "Whether PHP-FPM support is enabled for the webserver. Fixed for the life of " +
					"the instance — php-fpm is installed at boot, not by a live config apply, so changing " +
					"this replaces the instance.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					// UseStateForUnknown FIRST: the framework marks an unconfigured Computed
					// attribute unknown on update, and RequiresReplace compares plan vs state —
					// reversed, every unrelated update would plan a destroy/recreate.
					boolplanmodifier.UseStateForUnknown(),
					boolplanmodifier.RequiresReplace(),
				},
			},
			"php_version": schema.StringAttribute{
				Description: "The PHP version to run (e.g. \"8.1\", \"8.2\", \"8.3\"). Only applicable when " +
					"php_enabled is true; the platform selects a supported default when omitted. Fixed for " +
					"the life of the instance — changing it replaces the instance.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"config": schema.MapAttribute{
				Description: "Type-specific configuration applied to the webserver, as key/value pairs " +
					"(sent as the typeConfig object). Keys must be from the platform's curated allowlist " +
					"(e.g. gzip, securityHeaders, clientMaxBodySize, spaFallback); unknown keys are rejected. " +
					"Changing this reconfigures the running instance: Terraform waits for the platform to " +
					"validate the new configuration and load it into the server (up to the platform's two-hour " +
					"apply deadline, reached only when the instance's agent is unreachable), and the apply fails if the " +
					"server rejects it. Setting it to an empty map resets the instance to its boot defaults; " +
					"removing the attribute leaves the current configuration in place.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"public": schema.BoolAttribute{
				Description: "Whether the instance is publicly exposed: when true a Public IP is " +
					"associated to the instance's service port so the deployed site is reachable on the public " +
					"internet, and public_ip is populated. Set at create to expose immediately; toggling it " +
					"afterwards runs the platform's expose (true) or unexpose (false) action.\n\n" +
					"Setting it true makes this instance depend on the VPC having a gateway, which " +
					"Terraform cannot see — see the ordering note on this resource above.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"public_ip": schema.StringAttribute{
				Description: "The public IP address associated with the instance while it is exposed (empty when not public).",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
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
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"created_at": schema.StringAttribute{
				Description: "The timestamp when the instance was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				Description: "The timestamp when the instance was last updated.",
				Computed:    true,
			},
			"tenant_id": schema.StringAttribute{
				Description: "The tenant ID that owns this instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"security_group_id": schema.StringAttribute{
				Description: "The platform-managed security group attached to this instance. The platform creates and owns it: the group is not intended for customer modification, and changes to it are normally rejected. Do not import it as a frostmoln_security_group -- reads succeed, but applies including destroy are refused. It allows inbound tcp/80 and tcp/443 from any source (0.0.0.0/0), and outbound is unrestricted. Empty until the instance has finished provisioning.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			// Customer-tunable wait budgets: default 30m per verb (15m before
			// 2026-09-16 — audit D8: the platform's readiness step alone is
			// budgeted 20m, inside a 30m CategoryLongRunning saga envelope).
			// A timeouts change
			// is an in-place no-op on real infrastructure — verified by the
			// Gate 2 smoke test (project-docs/product/TF-CONVERGENCE-WALL-PLAN.md).
			// The type-config apply's two-hour ceiling is NOT tunable here:
			// it is pinned to the platform's own apply deadline.
			"timeouts": timeouts.Schema(),
		},
	}
	resp.Schema.Attributes["tags"] = tftags.OfferTagsAttribute("Resource tags on the instance: your own key/value metadata for search and filtering (`?tag=key=value` in the API, `--tag` in the fm CLI), stored by the platform only and never applied to the web server. Changing them updates the instance in place and does not restart or reconfigure it.")
	resp.Schema.Attributes["tags_all"] = tftags.TagsAllAttribute()
	resp.Schema.Attributes[maintwindow.Attribute] = maintwindow.ResourceAttribute("Apache instance", "")
	resp.Schema.Attributes["image_version"] = maintwindow.ImageVersionResourceAttribute()
}

func (r *apacheInstanceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T", req.ProviderData),
		)
		return
	}
	r.client = c
}

func (r *apacheInstanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ApacheInstanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Belt for the plan-time tls_enabled refusal: a value that resolved only at
	// apply was unknown when the plan was validated. Refused before any request.
	if plan.TLSEnabled.ValueBool() {
		resp.Diagnostics.AddAttributeError(path.Root("tls_enabled"), tlsEnabledRefusalTitle, tlsEnabledRefusalDetail)
		return
	}

	// Capture whether the plan requested public exposure at create BEFORE fromAPI
	// (called below) overwrites plan.Public with the read-back value.
	requestedPublic := !plan.Public.IsNull() && !plan.Public.IsUnknown() && plan.Public.ValueBool()

	apiReq := plan.toCreateRequest(ctx, &resp.Diagnostics)
	apiReq.MaintenanceWindow = maintwindow.ForCreate(plan.MaintenanceWindow)
	if resp.Diagnostics.HasError() {
		return
	}
	defaults := r.client.DefaultTags()
	apiReq.Tags = tftags.ForCreate(ctx, defaults, plan.Tags, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// The customer's timeouts block, falling back to this resource's
	// defaults (see resolveBudgets above for what each default is now).
	budgets := r.resolveBudgets(plan.Timeouts)

	// The created-at floor and subject for the discovery sweep (below): the
	// instance this apply produces must have been created by THIS apply, and
	// the refused arm names what the platform said no to.
	applyStarted := time.Now().UTC()
	floor := applyStarted.Add(-time.Minute)
	subject := fmt.Sprintf("the Apache instance %q", plan.Name.ValueString())

	apiResp, err := r.client.Post(ctx, r.client.TenantPath("/webservers"), apiReq)
	if err == nil {
		tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Apache instance", err.Error())
		return
	}

	// The backend may answer either synchronously (201 with the instance body)
	// or asynchronously (202 with an Operation). Tolerate both: resolve the
	// instance ID from whichever shape we got, then run the existing
	// poll-to-running + state refresh below against that ID.
	var instID string
	// adopted records that instID came from the discovery sweep, not the
	// operation: the follow-up read then owes the sweep's contract extra
	// diligence (identity verify, and never un-tracking the found object).
	adopted := false
	if apiResp.IsAccepted() {
		op, err := client.ParseResponse[client.Operation](apiResp)
		if err != nil {
			resp.Diagnostics.AddError("Failed to parse Apache instance operation response", err.Error())
			return
		}
		done, err := r.client.WaitForOperation(ctx, op.OperationID, r.getPollInterval(), budgets.Create)
		if err != nil {
			if ctx.Err() != nil {
				// The practitioner cancelled this apply — do not spend the
				// classification or the sweep on a dead context, and do not
				// mislabel a cancellation as an unresolvable fate.
				resp.Diagnostics.AddError("Apache instance creation failed", err.Error())
				return
			}
			if r.client.ClassifyOperationFailure(ctx, op.OperationID) == client.OperationRefused {
				orphan.AddCreateRefused(&resp.Diagnostics, "Apache Instance", subject, err)
				return
			}
			// UNKNOWN: the saga may still land. The sweep decides honestly.
			instID = r.adoptCreatedInstance(ctx, plan, floor, err, resp)
			adopted = instID != ""
			if !adopted {
				return
			}
		} else {
			instID = done.ResourceID
			if instID == "" {
				// The operation COMPLETED without its resourceId (degraded
				// provisioning). The instance exists; the sweep resolves it
				// by name.
				instID = r.adoptCreatedInstance(ctx, plan, floor,
					fmt.Errorf("the create operation completed but returned no resource ID"), resp)
				adopted = instID != ""
				if !adopted {
					return
				}
			}
		}

		// Persist state immediately so the ID is tracked, even if the
		// poll-to-running or final read below fails. The 202 path has no
		// create body, so fill the computed attributes from a GET of the
		// freshly-created instance.
		readResp, err := r.client.Get(ctx, r.client.TenantPath("/webservers/"+instID), nil)
		if err != nil {
			if adopted {
				// The sweep FOUND the instance — a failed follow-up read must
				// not un-track it. Write the minimal tracked row (the id is
				// what destroy and refresh need) and say why.
				plan.ID = types.StringValue(instID)
				resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
				resp.Diagnostics.AddError("Adopted Apache Instance Could Not Be Read",
					fmt.Sprintf("The discovery sweep adopted instance %s, but the follow-up read failed: %s. "+
						"The instance is tracked in state; refresh once the platform responds.", instID, err.Error()))
				return
			}
			resp.Diagnostics.AddError("Failed to read Apache instance after creation", err.Error())
			return
		}
		inst, err := client.ParseResponse[apiWebserverInstance](readResp)
		if err != nil {
			resp.Diagnostics.AddError("Failed to parse Apache instance response", err.Error())
			return
		}
		if adopted && (inst.Name != plan.Name.ValueString() || (inst.Type != "" && inst.Type != "apache")) {
			// The sweep is name+floor matched, but the honest read is the last
			// word: anything read outside this apply's name/type is not this
			// apply's instance (adopting the wrong object outranks adopting
			// none — and this row would be destroyable).
			resp.Diagnostics.AddError("Adopted Object Does Not Match This Apply",
				fmt.Sprintf("The discovery sweep matched instance %s for name %q, but the platform's read "+
					"returned name %q type %q. Nothing was recorded in state; identify the instance with "+
					"`fm webserver instance list` and `terraform import` it if it is yours.",
					instID, plan.Name.ValueString(), inst.Name, inst.Type))
			return
		}
		plan.fromAPI(ctx, inst, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		inst, err := client.ParseResponse[apiWebserverInstance](apiResp)
		if err != nil {
			resp.Diagnostics.AddError("Failed to parse Apache instance response", err.Error())
			return
		}
		instID = inst.ID

		plan.fromAPI(ctx, inst, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}

		// Save state immediately so the ID is tracked, even if polling fails.
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Poll until instance reaches "running" status.
	_, err = client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      budgets.Create,
		TargetStates: []string{"running"},
		ErrorStates:  []string{"error", "failed"},
		ResourceName: "apache_instance",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, r.client.TenantPath("/webservers/"+instID), nil)
			if pollErr != nil {
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiWebserverInstance](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			return current.Status, nil
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Apache instance failed to reach running state", err.Error())
		return
	}

	// When the plan requested public=true, exposure is stamped by the create
	// saga in a SEPARATE write AFTER status=running (webserver syncer), so the
	// final read below can land before public is set and read public=false while
	// the plan says true — an inconsistent-result failure. Wait for the read-back
	// public to become true first. Gated on requestedPublic so the common
	// public-unset / public=false path is not delayed.
	if requestedPublic {
		if err := r.pollPublicExposed(ctx, instID, true, budgets.Create); err != nil {
			resp.Diagnostics.AddError("Apache instance failed to become publicly exposed", err.Error())
			return
		}
	}

	// Refresh state after polling completes to get final status, IPs, etc.
	readResp, err := r.client.Get(ctx, r.client.TenantPath("/webservers/"+instID), nil)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Apache instance after creation", err.Error())
		return
	}
	finalInst, err := client.ParseResponse[apiWebserverInstance](readResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse Apache instance response", err.Error())
		return
	}

	plan.fromAPI(ctx, finalInst, &resp.Diagnostics)
	maintwindow.SettleFromPlan(ctx, req.Plan, &plan.MaintenanceWindow, &plan.ImageVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// adoptCreatedInstance is the create-timeout arm of the orphan contract
// (internal/orphan) for this resource family: the wait gave up while the saga
// may still be running, or completed without its resourceId, and the family
// listing resolves the instance this apply produced — matched on name, created
// after this apply started, and of this apply's type (the /webservers family
// lists apache AND nginx, so the type discriminator is load-bearing here).
// Found means adopt (the caller's read-and-persist path is the honest read);
// absent means the sweep verified the absence, so re-applying is safe;
// unreadable names the platform's last word plus the list path. Never
// `terraform state rm` — it is the one action that re-orphans a live, billing
// instance. Returns the adopted id, empty when the diagnostic already says
// everything (the caller must return).
func (r *apacheInstanceResource) adoptCreatedInstance(ctx context.Context, plan ApacheInstanceModel, floor time.Time, waitErr error, resp *resource.CreateResponse) string {
	return orphan.AdoptCreateOnTimeout(ctx, &resp.Diagnostics, orphan.CreateParams{
		ResourceName: "Apache Instance",
		FMList:       "`fm webserver instance list`",
		WaitErr:      waitErr,
		Resolve: func(ctx context.Context) (string, error) {
			apiResp, err := r.client.Get(ctx, r.client.TenantPath("/webservers"), nil)
			if err != nil {
				return "", err
			}
			var list apiWebserverInstanceList
			if err := json.Unmarshal(apiResp.Body, &list); err != nil {
				return "", err
			}
			candidates := make([]orphan.Candidate, 0, len(list.Instances))
			for _, it := range list.Instances {
				// Fail closed on the discriminator: a row with no type (or a
				// sibling-family row) is never adopted — the /webservers
				// family lists apache AND nginx, and adopting the wrong
				// object outranks adopting none.
				if it.Type != "apache" {
					continue
				}
				candidates = append(candidates, orphan.Candidate{ID: it.ID, Name: it.Name, CreatedAt: it.CreatedAt})
			}
			return orphan.PickCreated(candidates, plan.Name.ValueString(), floor)
		},
	})
}

func (r *apacheInstanceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ApacheInstanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.Get(ctx, r.client.TenantPath("/webservers/"+state.ID.ValueString()), nil)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read Apache instance", err.Error())
		return
	}

	inst, err := client.ParseResponse[apiWebserverInstance](apiResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse Apache instance response", err.Error())
		return
	}

	state.fromAPI(ctx, inst, &resp.Diagnostics)
	tftags.FinishRead(ctx, req.Private, resp.Private, r.client.DefaultTags(), &state.Tags, state.TagsAll, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *apacheInstanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ApacheInstanceModel
	var state ApacheInstanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	// require_tls against a state that predates it: checked before anything is written.
	tlsattr.CheckRequireTLSUnchanged(ctx, plan.RequireTLS, state.RequireTLS, "Apache instance",
		func(ctx context.Context) (bool, error) {
			apiResp, err := r.client.Get(ctx, r.client.TenantPath("/webservers/"+id), nil)
			if err != nil {
				return false, err
			}
			inst, err := client.ParseResponse[apiWebserverInstance](apiResp)
			if err != nil {
				return false, err
			}
			return inst.RequireTLS, nil
		}, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// tls_enabled is read-only: the same belt as Create, before any mutation. It reads the
	// CONFIGURATION, not the plan: a state `true` can reach the plan of a config that never
	// set the attribute (a -refresh=false plan of an older provider's state, pinned by the
	// UseStateForUnknown it carried before Phase 4e), and that must not be refused.
	var configTLS types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("tls_enabled"), &configTLS)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if configTLS.ValueBool() {
		resp.Diagnostics.AddAttributeError(path.Root("tls_enabled"), tlsEnabledRefusalTitle, tlsEnabledRefusalDetail)
		return
	}
	// A configured false against an instance that serves a certificate (warned about at
	// plan): the read-back would contradict the plan, so it is refused before any request.
	if msg := tlsEnabledMismatch(configTLS, state.TLSEnabled); msg != "" {
		resp.Diagnostics.AddAttributeError(path.Root("tls_enabled"), tlsEnabledRefusalTitle, msg+" Nothing was changed.")
		return
	}

	// flavor_id cannot change in place — the platform has no flavor-resize path and the
	// PUT below would silently drop it. The plan-time modifier only WARNS (an error there
	// would also block `terraform destroy`; see planmod.StringWarnOnChange), so the change
	// is refused HERE. Unknown values are skipped: they carry no comparable value.
	// An empty prior value carries nothing to compare against either — it means the
	// API returned no flavorId on the last read, and trapping every future update
	// behind a refusal naming `""` would be worse than letting the change through.
	if !plan.FlavorID.IsUnknown() && !state.FlavorID.IsUnknown() && state.FlavorID.ValueString() != "" &&
		!plan.FlavorID.Equal(state.FlavorID) {
		resp.Diagnostics.AddError(
			"flavor_id cannot be changed",
			fmt.Sprintf("Changing flavor_id (flavor resize) is not yet supported for managed webserver instances (currently %q, requested %q). Keep the original flavor_id, or destroy and recreate the instance to change it.",
				state.FlavorID.ValueString(), plan.FlavorID.ValueString()),
		)
		return
	}

	// Storage grow goes through POST /resize (online, grow-only). A shrink is only
	// WARNED about at plan time (storage_gb GrowOnly modifier — an error there would
	// also block `terraform destroy`), so this is where it is actually refused: fail
	// with a clear message rather than a silent no-op.
	budgets := r.resolveBudgets(plan.Timeouts)
	switch {
	case plan.StorageGB.ValueInt64() < state.StorageGB.ValueInt64():
		resp.Diagnostics.AddError(
			"Storage cannot be shrunk",
			fmt.Sprintf("storage_gb can only be increased (currently %d GB, requested %d GB); storage is grown online and cannot be shrunk.",
				state.StorageGB.ValueInt64(), plan.StorageGB.ValueInt64()),
		)
		return
	case plan.StorageGB.ValueInt64() > state.StorageGB.ValueInt64():
		if err := r.resizeStorage(ctx, id, int(plan.StorageGB.ValueInt64()), budgets.Update); err != nil {
			resp.Diagnostics.AddError("Failed to resize Apache instance storage", err.Error())
			return
		}
	}

	// TAGS: a tags-only PUT of the instance (a row-only write: no command, no
	// restart), sent only when the platform's set would change — computed against the
	// tags the instance holds right now, so a key added outside Terraform is kept.
	tagsPath := r.client.TenantPath("/webservers/" + id)
	defaults := r.client.DefaultTags()
	tags, tagsErr := tftags.OfferTagsToWrite(ctx, defaults, plan.Tags, state.Tags, state.TagsAll, req.Private,
		func(ctx context.Context) (map[string]string, error) {
			cur, err := r.client.Get(ctx, tagsPath, nil)
			if err != nil {
				return nil, err
			}
			current, err := client.ParseResponse[apiWebserverInstance](cur)
			if err != nil {
				return nil, err
			}
			return tftags.OfferCustomerTags(current.Tags), nil
		}, &resp.Diagnostics)
	if tagsErr != nil {
		resp.Diagnostics.AddError("Failed to Read Current Tags", tftags.CurrentTagsReadFailed+tagsErr.Error())
		return
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if tags != nil {
		if _, err := r.client.Put(ctx, tagsPath, apiUpdateTagsRequest{Tags: tags}); err != nil {
			resp.Diagnostics.AddError("Failed to update Apache instance tags", err.Error())
			return
		}
	}
	// The platform now holds the desired set, whether or not this update had to
	// write it; that also ends an import's pending state.
	tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)

	// The window, in a write of its own: sent only when the plan moves it.
	if maintwindow.Apply(ctx, r.client, tagsPath, false, plan.MaintenanceWindow, state.MaintenanceWindow, "Apache instance", &resp.Diagnostics) {
		return
	}

	// In-place field updates (name) via PUT. Skip the call entirely when nothing
	// PUT-able changed (e.g. a storage-only resize). Type config is NOT part of this
	// PUT — see the config apply below.
	updateReq := plan.toUpdateRequest(&state)
	if updateReq.hasChanges() {
		if _, err := r.client.Put(ctx, r.client.TenantPath("/webservers/"+id), updateReq); err != nil {
			resp.Diagnostics.AddError("Failed to update Apache instance", err.Error())
			return
		}

		// Poll until instance is back to "running" after the update.
		if _, err := r.pollRunning(ctx, id, budgets.Update); err != nil {
			resp.Diagnostics.AddError("Apache instance failed to reach running state after update", err.Error())
			return
		}
	}

	// Type config is applied through its own route (PUT /:id/config), which validates,
	// renders and actuates it. It runs after any resize/PUT above, both of which poll back
	// to "running" — the apply is refused with 409 in any other state. A config-only change
	// takes neither branch, so it is applied against whatever state the instance is in and
	// a stopped instance surfaces the platform's own 409.
	cfg, cfgChanged := plan.typeConfigChange(ctx, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfgChanged {
		if err := r.applyTypeConfig(ctx, id, cfg); err != nil {
			// A resize and/or the instance PUT above may already have succeeded. Record
			// what actually landed before failing, so a later `-refresh=false` apply does
			// not re-propose a resize the backend has already performed (and now rejects
			// as a shrink). Terraform persists a returned state even alongside errors.
			r.refreshStateAfterPartialUpdate(ctx, id, &plan, resp)
			resp.Diagnostics.AddError("Failed to apply Apache instance config", err.Error())
			return
		}
	}

	// Public exposure is action-based, not a PUT field: when the desired `public`
	// value changes, expose (true) or unexpose (false) and wait for the operation.
	if !plan.Public.Equal(state.Public) {
		if err := r.setExposure(ctx, id, plan.Public.ValueBool(), budgets.Update); err != nil {
			resp.Diagnostics.AddError("Failed to change Apache instance public exposure", err.Error())
			return
		}
	}

	// Refresh state from API.
	apiResp, err := r.client.Get(ctx, r.client.TenantPath("/webservers/"+id), nil)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Apache instance after update", err.Error())
		return
	}

	inst, err := client.ParseResponse[apiWebserverInstance](apiResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse Apache instance response", err.Error())
		return
	}

	plan.fromAPI(ctx, inst, &resp.Diagnostics)
	maintwindow.SettleFromPlan(ctx, req.Plan, &plan.MaintenanceWindow, &plan.ImageVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *apacheInstanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ApacheInstanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	_, err := r.client.Delete(ctx, r.client.TenantPath("/webservers/"+id))
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to delete Apache instance", err.Error())
		return
	}

	// Wait for the instance to be fully deleted (404 on GET), on the
	// timeouts block's delete budget.
	budgets := r.resolveBudgets(state.Timeouts)
	_, err = client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      budgets.Delete,
		TargetStates: []string{"deleted"},
		ErrorStates:  []string{"error"},
		ResourceName: "apache_instance",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, r.client.TenantPath("/webservers/"+id), nil)
			if pollErr != nil {
				if client.IsNotFound(pollErr) {
					return "deleted", nil
				}
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiWebserverInstance](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			return current.Status, nil
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Apache instance failed to delete", err.Error())
	}
}

func (r *apacheInstanceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	tftags.MarkImported(ctx, resp.Private, &resp.Diagnostics)
}

// UpgradeState migrates v0 state (HCL attribute `flavor`) to v1 (`flavor_id`).
// The rename is HCL-surface only -- the wire tag was always flavorId -- so the
// migration is purely local: it copies the prior `flavor` value into `flavor_id`
// and carries every other attribute through unchanged. `flavor_id` is not
// RequiresReplace (flavor changes are refused in Update), so without
// this the first post-upgrade plan would show a spurious diff rather than a
// destroy; copying the same value keeps the upgrade a clean no-op.
func (r *apacheInstanceResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	schemaResp := resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	return map[int64]resource.StateUpgrader{
		0: stateupgrade.RenameStringAttr(ctx, schemaResp.Schema, "flavor", "flavor_id"),
	}
}
