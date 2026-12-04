package postgres_read_replica

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/scopedecl"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

var (
	_ resource.Resource                = &postgresReadReplicaResource{}
	_ resource.ResourceWithImportState = &postgresReadReplicaResource{}
	_ resource.ResourceWithModifyPlan  = &postgresReadReplicaResource{}
)

// NewResource returns a new postgres_read_replica resource factory.
func NewResource() resource.Resource {
	return &postgresReadReplicaResource{}
}

type postgresReadReplicaResource struct {
	client       *client.Client
	pollInterval time.Duration
	pollTimeout  time.Duration
	// createTimeout overrides the CREATE budget for tests without touching
	// the delete budget; production reaches the seed default in
	// getCreateTimeout.
	createTimeout time.Duration
}

// replicaSeedCreateBudget mirrors provisioning's replicaSeedReadyTimeout
// (3h30m, internal/activity/managed_readiness.go:26) — the platform's own
// readiness cap for seeding a read replica.
const replicaSeedCreateBudget = 3*time.Hour + 30*time.Minute

func (r *postgresReadReplicaResource) getPollInterval() time.Duration {
	if r.pollInterval > 0 {
		return r.pollInterval
	}
	return 5 * time.Second
}

// getCreateTimeout is the CREATE wait budget's default — the timeouts block's
// create fallback. Raised from 15m to 3h30m (audit D1, 2026-09-16): a replica
// seed is the platform's longest provision — the platform's own readiness cap
// is replicaSeedReadyTimeout = 3h30m (provisioning
// internal/activity/managed_readiness.go:26; a full pg_basebackup / MySQL
// CLONE of the entire primary, "potentially hours on a large dataset", inside
// a 4h CategoryManagedSeed StartToClose). 15m was 1/14 of that budget: Leg A
// removed the ORPHAN a timed-out create left behind (state-before-wait), but
// the apply still abandoned a live, billable, tracked replica. A practitioner
// with a legitimately slower seed raises it per resource via the `timeouts`
// block.
func (r *postgresReadReplicaResource) getCreateTimeout() time.Duration {
	if r.createTimeout > 0 {
		return r.createTimeout
	}
	if r.pollTimeout > 0 {
		// Legacy test seam: pollTimeout has always shrunk EVERY wait on this
		// resource and the create-path tests inject it — keep that contract.
		return r.pollTimeout
	}
	return replicaSeedCreateBudget
}

func (r *postgresReadReplicaResource) getPollTimeout() time.Duration {
	if r.pollTimeout > 0 {
		return r.pollTimeout
	}
	return 15 * time.Minute
}

// resolveBudgets turns the configured timeouts block into effective budgets.
// The CREATE default follows the seed clock (getCreateTimeout, 3h30m since
// 2026-09-16); update and delete keep the 15m window they have always run on
// — Update refuses (replicas are immutable) and the 409 conflict-retry window
// on delete plus its 404 wait stay provider-internal (getPoll*). Routing the
// defaults through the accessors keeps the test-injection seams intact: a
// test that shrinks pollTimeout still shrinks every wait (create included —
// see getCreateTimeout's fallback); createTimeout narrows that to create only.
func (r *postgresReadReplicaResource) resolveBudgets(m *timeouts.Model) timeouts.Budgets {
	defaults := timeouts.Budgets{
		Create: r.getCreateTimeout(),
		Update: r.getPollTimeout(),
		Delete: r.getPollTimeout(),
	}
	budgets, err := m.Resolve(defaults)
	if err != nil {
		// Unreachable via HCL (the block validator rejects bad durations at
		// plan time); degrade to the defaults rather than fail a wait.
		return defaults
	}
	return budgets
}

func (r *postgresReadReplicaResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_postgres_read_replica"
}

func (r *postgresReadReplicaResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a read replica of a managed PostgreSQL instance. Every attribute except `tags` (and `timeouts`) is fixed at creation; changing one replaces the replica." + "\n\n" + scopedecl.Summary("frostmoln_postgres_read_replica"),
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the read replica.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"instance_id": schema.StringAttribute{
				Description: "The ID of the primary PostgreSQL instance to replicate.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the read replica.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"flavor_id": schema.StringAttribute{
				Description: "Flavor ID sizing the replica (e.g. db.gp1.small). Optional; when omitted the replica inherits the primary's flavor, which is returned as the computed value. Immutable — changing it replaces the replica.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"status": schema.StringAttribute{
				Description: "The current status of the read replica.",
				Computed:    true,
			},
			"private_ip": schema.StringAttribute{
				Description: "The private IP address of the read replica.",
				Computed:    true,
			},
			"port": schema.Int64Attribute{
				Description: "The port number the read replica is listening on.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"replication_lag_bytes": schema.Int64Attribute{
				Description: "The replication lag in bytes between primary and replica.",
				Computed:    true,
			},
			// TLS (Phase 4b). UseNonNullStateForUnknown, NOT UseStateForUnknown: a state
			// written before these attributes existed must plan unknown, not null (see
			// frostmoln_postgres_instance's require_tls).
			"require_tls": schema.BoolAttribute{
				Description: "Whether the replica accepts TLS connections only (plaintext refused). It is always its " +
					"primary's `require_tls`, fixed at create; false on replicas created before the setting existed.",
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"tls_enabled": schema.BoolAttribute{
				Description: "Whether the replica presents its own certificate for `hostname` from the Frostmoln customer " +
					"CA, so a client can connect with `sslmode=verify-full` (see the `frostmoln_ca_bundle` data source). " +
					"False on a replica built before TLS.",
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"hostname": schema.StringAttribute{
				Description: "The replica's own internal DNS name (`<label>.db.<vpc-label>.<tenant-label>.<org-label>.fm.internal`, " +
					"the label derived from the replica's name), resolvable inside its VPC; its TLS certificate is issued for " +
					"this name. Fixed once assigned. Null on a replica built before TLS.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			// Customer-tunable wait budgets: create defaults to 3h30m — the
			// platform's replicaSeedReadyTimeout, the seed's own readiness
			// budget (15m before 2026-09-16, audit D1) — while update and
			// delete keep their 15m windows. A timeouts change
			// is an in-place no-op on real infrastructure — verified by the
			// Gate 2 smoke test (project-docs/product/TF-CONVERGENCE-WALL-PLAN.md).
			"timeouts": timeouts.Schema(),
		},
	}
	resp.Schema.Attributes["tags"] = tftags.OfferTagsAttribute("Resource tags on the read replica itself: your own " +
		"key/value metadata for search and filtering, stored by the platform only. A replica's tags are its own: " +
		"they are not copied from the primary instance, and the primary's are not changed. Changing them updates " +
		"the replica in place and starts no work on it.")
	resp.Schema.Attributes["tags_all"] = tftags.TagsAllAttribute()
	resp.Schema.Attributes[maintwindow.Attribute] = maintwindow.ResourceAttribute("PostgreSQL read replica", "")
	resp.Schema.Attributes["image_version"] = maintwindow.ImageVersionResourceAttribute()
}

// ModifyPlan plans tags_all: a default_tags change, or a managed key's drift,
// plans an in-place update of the replica's tags.
func (r *postgresReadReplicaResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	tftags.PlanTagsAll(ctx, r.client.DefaultTags(), req, resp)
	tftags.WarnOfferTagBudget(ctx, r.client.DefaultTags(), req, resp)
}

func (r *postgresReadReplicaResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *postgresReadReplicaResource) replicaPath(instanceID, replicaID string) string {
	if replicaID != "" {
		return r.client.TenantPath(fmt.Sprintf("/databases/%s/replicas/%s", instanceID, replicaID))
	}
	return r.client.TenantPath(fmt.Sprintf("/databases/%s/replicas", instanceID))
}

func (r *postgresReadReplicaResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PostgresReadReplicaModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiReq := plan.toCreateRequest(ctx, &resp.Diagnostics)
	apiReq.MaintenanceWindow = maintwindow.ForCreate(plan.MaintenanceWindow)
	defaults := r.client.DefaultTags()
	apiReq.Tags = tftags.ForCreate(ctx, defaults, plan.Tags, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// The customer's timeouts block, falling back to this resource's
	// defaults (see resolveBudgets above for what each default is now).
	budgets := r.resolveBudgets(plan.Timeouts)

	instanceID := plan.InstanceID.ValueString()

	apiResp, err := r.client.Post(ctx, r.replicaPath(instanceID, ""), apiReq)
	if err == nil {
		tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to create PostgreSQL read replica", err.Error())
		return
	}

	// Tolerate both the async 202 {operationId} path and the legacy synchronous
	// 201 {replica} path (the backend create is converting to async; rule #10).
	var replicaID string
	if apiResp.IsAccepted() {
		op, err := client.ParseResponse[client.Operation](apiResp)
		if err != nil {
			resp.Diagnostics.AddError("Failed to parse operation response", err.Error())
			return
		}
		// 🔴 STATE BEFORE THE WAIT (the postgres_instance/mysql_instance
		// precedent applied to replicas). A replica seed is the platform's
		// longest provision — bounded by replicaSeedReadyTimeout at 3h30m
		// (project-docs/product/MANAGED-DB-HA-PLAN.md) — and until this branch
		// a read through the bounded 15m wait that gave up left a LIVE replica
		// (seeding, billing) with no id in state: unrefreshable, undestroyable,
		// unimportable. The id is available only when the create 202 carries it
		// (the database service's envelope — the only resourceId-at-envelope
		// verb, verified in the Gate 4 sweep). DEGRADES CLEANLY against a
		// database service that sends no resourceId: the branch is skipped and
		// the behaviour is exactly what it was. A failure to pre-record is
		// best-effort and NOT fatal — the wait below is the real work.
		if op.ResourceID != "" {
			if earlyResp, earlyErr := r.client.Get(ctx, r.replicaPath(instanceID, op.ResourceID), nil); earlyErr == nil {
				if earlyReplica, parseErr := client.ParseResponse[apiPostgresReadReplica](earlyResp); parseErr == nil {
					early := plan
					early.fromAPI(ctx, earlyReplica, &resp.Diagnostics)
					if !resp.Diagnostics.HasError() {
						resp.Diagnostics.Append(resp.State.Set(ctx, &early)...)
					}
				}
			}
		}
		done, err := r.client.WaitForOperation(ctx, op.OperationID, r.getPollInterval(), budgets.Create)
		if err != nil {
			resp.Diagnostics.AddError("PostgreSQL read replica creation failed", err.Error())
			return
		}
		if done.ResourceID == "" {
			resp.Diagnostics.AddError("PostgreSQL read replica creation failed", fmt.Sprintf("operation %s completed without a resource id", done.OperationID))
			return
		}
		replicaID = done.ResourceID

		// Persist state immediately so the ID is tracked, even if the
		// poll-to-running or final read below fails. The 202 path has no
		// create body, so fill the computed attributes from a GET of the
		// freshly-created replica.
		readResp, err := r.client.Get(ctx, r.replicaPath(instanceID, replicaID), nil)
		if err != nil {
			resp.Diagnostics.AddError("Failed to read PostgreSQL read replica after creation", err.Error())
			return
		}
		replica, err := client.ParseResponse[apiPostgresReadReplica](readResp)
		if err != nil {
			resp.Diagnostics.AddError("Failed to parse PostgreSQL read replica response", err.Error())
			return
		}
		plan.fromAPI(ctx, replica, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		replica, err := client.ParseResponse[apiPostgresReadReplica](apiResp)
		if err != nil {
			resp.Diagnostics.AddError("Failed to parse PostgreSQL read replica response", err.Error())
			return
		}

		plan.fromAPI(ctx, replica, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}

		// Save state immediately so the ID is tracked.
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
		replicaID = replica.ID
	}

	// Poll until the replica reaches "running" status, on the timeouts block's
	// create budget. (The best-effort state-before-the-wait branch above needs
	// no budget: it is a single read, never a poll.)
	_, err = client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      budgets.Create,
		TargetStates: []string{"running"},
		ErrorStates:  []string{"error", "failed"},
		ResourceName: "postgres_read_replica",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, r.replicaPath(instanceID, replicaID), nil)
			if pollErr != nil {
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiPostgresReadReplica](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			return current.Status, nil
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("PostgreSQL read replica failed to reach running state", err.Error())
		return
	}

	// Refresh state after polling.
	readResp, err := r.client.Get(ctx, r.replicaPath(instanceID, replicaID), nil)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read PostgreSQL read replica after creation", err.Error())
		return
	}
	finalReplica, err := client.ParseResponse[apiPostgresReadReplica](readResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse PostgreSQL read replica response", err.Error())
		return
	}

	plan.fromAPI(ctx, finalReplica, &resp.Diagnostics)
	maintwindow.SettleFromPlan(ctx, req.Plan, &plan.MaintenanceWindow, &plan.ImageVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *postgresReadReplicaResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PostgresReadReplicaModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.Get(ctx, r.replicaPath(state.InstanceID.ValueString(), state.ID.ValueString()), nil)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read PostgreSQL read replica", err.Error())
		return
	}

	replica, err := client.ParseResponse[apiPostgresReadReplica](apiResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse PostgreSQL read replica response", err.Error())
		return
	}

	state.fromAPI(ctx, replica, &resp.Diagnostics)
	tftags.FinishRead(ctx, req.Private, resp.Private, r.client.DefaultTags(), &state.Tags, state.TagsAll, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update changes the replica's tags — its only in-place attribute besides
// `timeouts` — with a tags-only PATCH, sent only when the platform's set would
// change (computed against the tags the replica holds right now, so a key added
// outside Terraform is kept). It starts no work on the replica.
func (r *postgresReadReplicaResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state PostgresReadReplicaModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	memberPath := r.replicaPath(state.InstanceID.ValueString(), state.ID.ValueString())
	get := func(ctx context.Context) (*apiPostgresReadReplica, error) {
		apiResp, err := r.client.Get(ctx, memberPath, nil)
		if err != nil {
			return nil, err
		}
		return client.ParseResponse[apiPostgresReadReplica](apiResp)
	}
	defaults := r.client.DefaultTags()
	tags, err := tftags.OfferTagsToWrite(ctx, defaults, plan.Tags, state.Tags, state.TagsAll, req.Private,
		func(ctx context.Context) (map[string]string, error) {
			cur, err := get(ctx)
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
	if tags != nil {
		if _, err := r.client.Patch(ctx, memberPath, apiUpdateTagsRequest{Tags: tags}); err != nil {
			resp.Diagnostics.AddError("Failed to update PostgreSQL read replica tags", err.Error())
			return
		}
	}
	// The platform now holds the desired set, whether or not this update had to
	// write it; that also ends an import's pending state.
	tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)

	// The window, in a write of its own: sent only when the plan moves it.
	if maintwindow.Apply(ctx, r.client, memberPath, true, plan.MaintenanceWindow, state.MaintenanceWindow, "PostgreSQL read replica", &resp.Diagnostics) {
		return
	}

	replica, err := get(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read PostgreSQL read replica after update", err.Error())
		return
	}
	plan.fromAPI(ctx, replica, &resp.Diagnostics)
	maintwindow.SettleFromPlan(ctx, req.Plan, &plan.MaintenanceWindow, &plan.ImageVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *postgresReadReplicaResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PostgresReadReplicaModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	instanceID := state.InstanceID.ValueString()
	replicaID := state.ID.ValueString()

	// Retry on 409: the backend blocks a replica delete while the primary is
	// mid-resize. A mixed apply (grow primary + drop replica) runs both
	// concurrently, so without this a delete landing during 'resizing' would
	// hard-fail an apply that self-heals once the resize completes.
	_, err := r.client.DeleteWithConflictRetry(ctx, r.replicaPath(instanceID, replicaID), r.getPollInterval(), r.getPollTimeout())
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to delete PostgreSQL read replica", err.Error())
		return
	}

	// Wait for the replica to be fully deleted (404 on GET), on the
	// timeouts block's delete budget. The 409 conflict-retry window above
	// stays provider-internal.
	_, err = client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      r.resolveBudgets(state.Timeouts).Delete,
		TargetStates: []string{"deleted"},
		ErrorStates:  []string{"error"},
		ResourceName: "postgres_read_replica",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, r.replicaPath(instanceID, replicaID), nil)
			if pollErr != nil {
				if client.IsNotFound(pollErr) {
					return "deleted", nil
				}
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiPostgresReadReplica](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			return current.Status, nil
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("PostgreSQL read replica failed to delete", err.Error())
	}
}

func (r *postgresReadReplicaResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	tftags.MarkImported(ctx, resp.Private, &resp.Diagnostics)
}
