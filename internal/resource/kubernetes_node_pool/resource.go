package kubernetes_node_pool

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/nodemeta"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/scopedecl"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

// Node-pool statuses (kubernetes service vocabulary). Deletes are SOFT: a
// completed delete sets status "deleted" and RETAINS the row, so GET on a
// deleted pool returns 200 with status "deleted" forever — never 404. Every
// poll/read path below treats status "deleted" as gone (404 is kept only as
// a fallback).
const (
	statusActive  = "active" // node-pool ready state (pools are never "running")
	statusError   = "error"
	statusDeleted = "deleted"
)

// createConflictAttempts bounds the create retry on a 409 invalid_state
// (cluster transiently not "running", e.g. scaling/updating). Other 409s
// (code "conflict": duplicate pool name) fail fast — they won't heal.
const createConflictAttempts = 5

// The backend limits pool names to 18 chars because the name becomes part of
// the node hostname (k8s-<clusterUUID>-<name>-<index>, 63-char cap) and to a
// lowercase DNS label (hostname + Kubernetes node-name charset). Mirror both
// at plan time so a bad name fails before the apply.
const maxNodePoolNameLen = 18

var nodePoolNameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

var (
	_ resource.Resource                = &kubernetesNodePoolResource{}
	_ resource.ResourceWithImportState = &kubernetesNodePoolResource{}
	_ resource.ResourceWithModifyPlan  = &kubernetesNodePoolResource{}
)

// NewResource returns a new kubernetes_node_pool resource factory.
func NewResource() resource.Resource {
	return &kubernetesNodePoolResource{}
}

type kubernetesNodePoolResource struct {
	client       *client.Client
	pollInterval time.Duration
	pollTimeout  time.Duration

	// scaleRetryInterval and scaleRetryTimeout default the retry of the ONE
	// transient scale refusal (scaleRetry* below). They are fields on the same
	// injection seam the other waits use so a test can shrink them: with the
	// real 30s ceiling a test that exercises the never-clears path would sit
	// out the full budget.
	scaleRetryInterval time.Duration
	scaleRetryTimeout  time.Duration
}

func (r *kubernetesNodePoolResource) getPollInterval() time.Duration {
	if r.pollInterval > 0 {
		return r.pollInterval
	}
	return 10 * time.Second
}

// scaleRetryIntervalDefault and scaleRetryTimeoutDefault bound the scale
// retry. Short, like vpc_route's route-write retry: the 409 means a PRIOR
// scale saga for this pool is still live (kubernetes v5.8.2,
// internal/service/impl/nodepool.go:512-515 — verified locally, 2026-09-16).
// A node-pool scale saga can run for minutes, so a bounded retry cannot wait
// it out; the point is to clear the races that DO clear (a saga closing right
// behind the apply) and name the runner when it doesn't — the tailored
// diagnostic on exhaust, not an open-ended hang.
const (
	scaleRetryIntervalDefault = 2 * time.Second
	scaleRetryTimeoutDefault  = 30 * time.Second
)

func (r *kubernetesNodePoolResource) getScaleRetryInterval() time.Duration {
	if r.scaleRetryInterval > 0 {
		return r.scaleRetryInterval
	}
	return scaleRetryIntervalDefault
}

func (r *kubernetesNodePoolResource) getScaleRetryTimeout() time.Duration {
	if r.scaleRetryTimeout > 0 {
		return r.scaleRetryTimeout
	}
	return scaleRetryTimeoutDefault
}

// scaleConflictMarker is the message substring of the one TRANSIENT 409 the
// scale endpoint emits. It is matched as a substring, never a bare code match:
// the wire code ("conflict") is shared with PERMANENT scale refusals ("any
// other non-scalable state is 409" — the comment on Update below), and a blind
// code retry would spin those to the ceiling. Default-deny, mirroring
// client.IsTransientResizeConflict's technique on the database resize path.
//
// The message is owned by the kubernetes service (nodepool.go:514). If it is
// reworded there, this marker must follow — a transient reword degrades safely
// (the SCALE surfaces the 409 as before the fix, in the tailored diagnostic)
// but silently.
const scaleConflictMarker = "a scale operation for this node pool is already in progress"

// isRetryableScaleConflict reports whether a scale 409 is the one the
// kubernetes server documents as retryable: a prior scale saga for this pool
// is still running and must not be silently re-targeted — the server's own
// comment says the row keeps the amended count and "a retry after the prior
// run closes converges". That retry — while the prior run closes, then state
// polling to active on the customer's update timeout — is what
// PostWithConflictRetry + the exhaust diagnostic implement. It deliberately
// does NOT extend to anything else: a duplicate-name 409 (code "conflict") on
// the create path stays hard-fast via isRetryableCreateConflict, untouched.
func isRetryableScaleConflict(err error) bool {
	var apiErr *client.APIError
	// errors.As, not a bare type assertion — a wrapped *APIError would fail the
	// assertion and silently turn a retryable 409 permanent (the trap
	// client.IsNotFound's doc records). The WAF predicates added alongside this
	// one use the same shape.
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict || apiErr.Code != "conflict" {
		return false
	}
	return strings.Contains(apiErr.Message, scaleConflictMarker)
}

// getPollTimeout is the CREATE default wait budget (30m), and the test-injection
// seam (pollTimeout) for every verb. The update's post-scale poll and the
// delete's status poll default to drainWaitTimeout instead (defaultBudgets):
// never use this for a wait on a drain.
func (r *kubernetesNodePoolResource) getPollTimeout() time.Duration {
	if r.pollTimeout > 0 {
		return r.pollTimeout
	}
	return 30 * time.Minute
}

// resolveBudgets turns the configured timeouts block into effective budgets,
// falling back per verb to defaultBudgets (create 30m, update and delete 2h).
// Routing the defaults through the accessor keeps the test-injection seam
// intact: a test that shrinks pollTimeout shrinks every wait that does not
// carry an explicit timeouts override, exactly as before.
func (r *kubernetesNodePoolResource) resolveBudgets(m *timeouts.Model) timeouts.Budgets {
	defaults := r.defaultBudgets()
	budgets, err := m.Resolve(defaults)
	if err != nil {
		// Unreachable via HCL (the block validator rejects bad durations at
		// plan time); degrade to the defaults rather than fail a wait.
		return defaults
	}
	return budgets
}

// drainWaitTimeout is the update and delete default once removals drain: a scale-down and a pool
// delete drain their nodes together, honouring PodDisruptionBudgets for up to 30 minutes per node
// before the delete passes and the volume detach, so a drained removal can take about an hour.
const drainWaitTimeout = 2 * time.Hour

// defaultBudgets: create keeps 30m; update (a scale-down) and delete wait drainWaitTimeout. A test
// that injects pollTimeout gets it uniformly, as before.
func (r *kubernetesNodePoolResource) defaultBudgets() timeouts.Budgets {
	if r.pollTimeout > 0 {
		return timeouts.Uniform(r.pollTimeout)
	}
	return timeouts.Budgets{Create: r.getPollTimeout(), Update: drainWaitTimeout, Delete: drainWaitTimeout}
}

func (r *kubernetesNodePoolResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_kubernetes_node_pool"
}

func (r *kubernetesNodePoolResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an additional node pool on a managed Kubernetes cluster. " +
			"The cluster's INITIAL node pool is owned by the frostmoln_kubernetes_cluster " +
			"resource (its initial_node_pool block) and cannot be managed here. " +
			"A cluster must keep at least one node pool — deleting the last one is refused by the API." +
			"\n\n" + scopedecl.Summary("frostmoln_kubernetes_node_pool"),
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the node pool.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"cluster_id": schema.StringAttribute{
				Description: "The ID of the Kubernetes cluster this pool belongs to.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the node pool: a lowercase DNS label (a-z, 0-9, non-leading/trailing " +
					"hyphens) of at most 18 characters — it becomes part of each node's hostname. Defaults to a " +
					"generated \"pool-<8 hex>\" name. Pools cannot be renamed — changing it REPLACES the pool. " +
					"Pool names are unique per cluster, so an explicitly named pool cannot use " +
					"`lifecycle { create_before_destroy = true }` — the replacement create conflicts with the " +
					"still-live pool.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtMost(maxNodePoolNameLen),
					stringvalidator.RegexMatches(nodePoolNameRe,
						"must be a lowercase DNS label (a-z, 0-9, non-leading/trailing hyphens)"),
				},
			},
			"flavor_id": schema.StringAttribute{
				Description: "The node flavor ID (see the frostmoln_kubernetes_flavors data source). " +
					"Pools cannot change flavor — changing it REPLACES the pool.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"node_count": schema.Int64Attribute{
				Description: "The number of worker nodes in the pool (1-100). Scaled in-place. " +
					"Omitting it manages the pool at 1 node — an out-of-band scale will be reverted on the next apply. " +
					"Lowering it removes the newest nodes. The removed nodes are cordoned, then drained together: " +
					"PodDisruptionBudgets are honoured for up to 30 minutes, then the remaining pods are deleted, so without a " +
					"PodDisruptionBudget every replica on them can go down at once. DaemonSet pods are not evicted, pods without " +
					"a controller are not recreated, and `emptyDir` data is lost. Deleting the pool drains all of its nodes the " +
					"same way, so their pods are rescheduled onto the cluster's other pools if they fit. Set PodDisruptionBudgets " +
					"and keep capacity in the remaining pools to limit the disruption. A scale-down the platform refuses removes " +
					"nothing and fails the apply, leaving the pool in `error`; apply again. A refused delete leaves the pool " +
					"`deleting` and the destroy waits until its delete timeout; run it again. Because of the drain, the update " +
					"and delete waits default to 2h; a large removal can take longer, so raise `timeouts` for it.",
				Optional: true,
				Computed: true,
				Default:  int64default.StaticInt64(1),
				Validators: []validator.Int64{
					int64validator.Between(1, 100),
				},
			},
			"status": schema.StringAttribute{
				Description: "The current status of the node pool.",
				Computed:    true,
			},
			"status_reason": schema.StringAttribute{
				Description: "Why the node pool failed, as a failure class (e.g. `QuotaExceeded`). Set only when `status` is `error`.",
				Computed:    true,
			},
			"status_message": schema.StringAttribute{
				Description: "A human-readable description of why the node pool failed. Set only when `status` is `error`.",
				Computed:    true,
			},
			"failed_step": schema.StringAttribute{
				Description: "The provisioning phase the node pool failed in: one of `validation`, `control_plane`, `api_endpoint`, `addons`, `node_pool` or `provisioning`. Set only when `status` is `error`, and may be absent even then.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The timestamp when the node pool was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				Description: "The timestamp when the node pool was last updated.",
				Computed:    true,
			},
			"kubernetes_version": schema.StringAttribute{
				Description: "The oldest Kubernetes patch version the pool's nodes run (e.g. `1.35.3`). " +
					"Read-only: the platform rolls patches, and mid-update this can differ from the " +
					"cluster's `control_plane_version`. Null while the platform does not know it.",
				Computed: true,
			},
			"tags": schema.MapAttribute{
				Description: "Resource tags on the node pool: your own key/value metadata for search and " +
					"filtering, stored by the platform only. They are NOT Kubernetes node labels and never " +
					"reach a node. At most 32 keys including the tenant's default tags, which the platform " +
					"merges in at create; a key is 1-64 bytes matching " +
					"`^[a-zA-Z0-9]([a-zA-Z0-9._:/-]*[a-zA-Z0-9])?$`, a value at most 256 bytes; keys " +
					"beginning `frostmoln_` or `frostmoln-` (any case) are reserved. Changing them updates " +
					"the pool in place and touches no node. A pool added here does not inherit the " +
					"cluster's tags. (The cluster's INITIAL pool, which this resource cannot manage, got a " +
					"one-time copy of the cluster's tags at create; manage its tags with " +
					"`initial_node_pool.tags` on frostmoln_kubernetes_cluster.)" +
					tftags.TagsNote,
				Optional:    true,
				ElementType: types.StringType,
				Validators:  []validator.Map{tftags.OfferTagsValidator()},
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"tags_all": tftags.TagsAllAttribute(),
			"labels":   nodemeta.LabelsAttribute("pool"),
			"taints":   nodemeta.TaintsAttribute("pool", false),
		},
		Blocks: map[string]schema.Block{
			// Customer-tunable wait budgets: create defaults to 30m, update and
			// delete to 2h (drainWaitTimeout: removals drain their nodes first). Every status
			// poll is bounded by the matching budget — create the
			// poll-to-active, update the post-scale poll, delete the
			// delete-status poll — while the create's transient-409 retry
			// loop keeps its own five-attempt bound (provider-internal). A
			// timeouts change is an in-place no-op on real infrastructure —
			// verified by the Gate 2 smoke test
			// (project-docs/product/TF-CONVERGENCE-WALL-PLAN.md).
			"timeouts": timeouts.Schema(),
		},
	}
}

func (r *kubernetesNodePoolResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// poolsPath and poolPath percent-escape the interpolated IDs so a malformed or
// hostile value from state/import cannot smuggle a "/" into the request path
// (same rationale as client.TenantPath). Escaping does NOT neutralize the
// dot-segments "." and ".." (unreserved characters, and the client joins paths
// with path.Join, which cleans them) — those are rejected at the import
// boundary in ImportState, the only place a fresh ID enters state.
func (r *kubernetesNodePoolResource) poolsPath(clusterID string) string {
	return r.client.TenantPath("/kubernetes-clusters/" + url.PathEscape(clusterID) + "/node-pools")
}

func (r *kubernetesNodePoolResource) poolPath(clusterID, poolID string) string {
	return r.poolsPath(clusterID) + "/" + url.PathEscape(poolID)
}

// getPool fetches a node pool by ID.
func (r *kubernetesNodePoolResource) getPool(ctx context.Context, clusterID, poolID string) (*apiNodePool, error) {
	resp, err := r.client.Get(ctx, r.poolPath(clusterID, poolID), nil)
	if err != nil {
		return nil, err
	}
	return client.ParseResponse[apiNodePool](resp)
}

// pollPool waits for the node pool to reach the target status. A soft-deleted
// pool keeps answering 200 with status "deleted", which the poller sees as a
// regular state; 404 maps to "deleted" as a fallback. The wait budget is the
// timeouts block's budget for the operation polling (create, update, delete).
func (r *kubernetesNodePoolResource) pollPool(ctx context.Context, clusterID, poolID string, targets, errorStates []string, budget time.Duration) error {
	var last *apiNodePool
	_, err := client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      budget,
		TargetStates: targets,
		ErrorStates:  errorStates,
		ResourceName: "kubernetes_node_pool",
		PollFunc: func(pollCtx context.Context) (string, error) {
			current, pollErr := r.getPool(pollCtx, clusterID, poolID)
			if pollErr != nil {
				if client.IsNotFound(pollErr) {
					return statusDeleted, nil
				}
				return "", pollErr
			}
			last = current
			return current.Status, nil
		},
	})
	if err != nil && last != nil && last.Status == statusError {
		if detail := client.ErrorStateDetail("Kubernetes node pool", last.StatusReason, last.StatusMessage, last.FailedStep); detail != nil {
			return detail
		}
	}
	return err
}

// isRetryableCreateConflict reports whether a create error is the transient
// 409 the backend answers while the cluster is not exactly "running" (e.g.
// scaling/updating — code "invalid_state"). Only that known-transient code is
// retried; a duplicate-name conflict (code "conflict") — and any future 409
// code — is treated as permanent and fails fast.
func isRetryableCreateConflict(err error) bool {
	apiErr, ok := err.(*client.APIError)
	return ok && apiErr.StatusCode == 409 && apiErr.Code == "invalid_state"
}

func (r *kubernetesNodePoolResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan KubernetesNodePoolModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	clusterID := plan.ClusterID.ValueString()
	createPath := r.poolsPath(clusterID)
	createReq := plan.toCreateRequest(ctx, &resp.Diagnostics)
	defaults := r.client.DefaultTags()
	createReq.Tags = tftags.ForCreate(ctx, defaults, plan.Tags, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// The customer's timeouts block, with defaults identical to the values
	// this resource has always hardcoded. It bounds only the status poll
	// below; the transient-409 retry loop keeps its own attempt bound.
	budgets := r.resolveBudgets(plan.Timeouts)

	// Node-pool create requires the cluster to be exactly "running"; a create
	// racing a transient cluster state (scaling/updating) gets a 409
	// invalid_state — retry briefly instead of failing the apply.
	var apiResp *client.Response
	var err error
	for attempt := 0; attempt < createConflictAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				resp.Diagnostics.AddError("Failed to create Kubernetes node pool", ctx.Err().Error())
				return
			case <-time.After(r.getPollInterval()):
			}
		}
		apiResp, err = r.client.Post(ctx, createPath, createReq)
		if err == nil || !isRetryableCreateConflict(err) {
			break
		}
	}
	if err != nil {
		// A node-meta refusal (e.g. only_tainted_nodes) is permanent: the request must change.
		nodemeta.AddError(&resp.Diagnostics, "Failed to create Kubernetes node pool", err)
		return
	}
	tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)
	created, err := client.ParseResponse[apiNodePool](apiResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse Kubernetes node pool response", err.Error())
		return
	}

	// Save state immediately so the ID is tracked even if polling fails
	// (orphan guard).
	plan.fromAPI(created)
	plan.metaFromAPI(ctx, created, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.pollPool(ctx, clusterID, created.ID, []string{statusActive}, []string{statusError, statusDeleted}, budgets.Create); err != nil {
		resp.Diagnostics.AddError("Kubernetes node pool failed to reach active state", err.Error())
		return
	}

	final, err := r.getPool(ctx, clusterID, created.ID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Kubernetes node pool after creation", err.Error())
		return
	}
	plan.fromAPI(final)
	plan.metaFromAPI(ctx, final, &resp.Diagnostics)
	// node_count is a KNOWN planned value; a concurrent out-of-band scale
	// landing between the active-poll and this final read must not make the
	// applied state diverge from the plan (Terraform core hard-errors
	// "inconsistent result after apply"). Keep the planned count; the
	// out-of-band value surfaces as normal drift on the next refresh.
	plan.NodeCount = types.Int64Value(int64(createReq.NodeCount))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *kubernetesNodePoolResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state KubernetesNodePoolModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	clusterID := state.ClusterID.ValueString()
	poolID := state.ID.ValueString()
	if clusterID == "" || poolID == "" {
		resp.Diagnostics.AddError(
			"Missing node pool identity",
			"The state contains no cluster ID or node pool ID; the state may be corrupt.",
		)
		return
	}

	pool, err := r.getPool(ctx, clusterID, poolID)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read Kubernetes node pool", err.Error())
		return
	}
	// Deletes are soft: a deleted pool still answers 200 with status
	// "deleted" — treat it as gone.
	if pool.Status == statusDeleted {
		resp.State.RemoveResource(ctx)
		return
	}
	// The initial pool is owned by the frostmoln_kubernetes_cluster resource
	// (its initial_node_pool block); managing it here too would double-drive
	// the same pool. Only reachable via import of an initial pool's ID — a
	// pool this resource created is never initial.
	if pool.IsInitial {
		resp.Diagnostics.AddError(
			"Node pool is the cluster's initial pool",
			fmt.Sprintf("Node pool %s is the initial pool of cluster %s, which is managed by the "+
				"frostmoln_kubernetes_cluster resource (initial_node_pool block). It cannot be managed "+
				"as a frostmoln_kubernetes_node_pool.", poolID, clusterID),
		)
		return
	}

	state.fromAPI(pool)
	state.metaFromAPI(ctx, pool, &resp.Diagnostics)
	tftags.FinishRead(ctx, req.Private, resp.Private, r.client.DefaultTags(), &state.Tags, state.TagsAll, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *kubernetesNodePoolResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state KubernetesNodePoolModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	clusterID := state.ClusterID.ValueString()
	poolID := state.ID.ValueString()
	if clusterID == "" || poolID == "" {
		resp.Diagnostics.AddError(
			"Missing node pool identity",
			"The state contains no cluster ID or node pool ID; the state may be corrupt.",
		)
		return
	}

	// node_count and tags are the only in-place-updatable attributes (everything
	// else, labels and taints included, RequiresReplace; no PATCH sends them).
	// The backend gates /scale on both the cluster and the pool being serviceable: a soft-deleted pool is 404, any other
	// non-scalable state is 409 — both surface with tailored or raw
	// diagnostics. The 409 "a scale operation ... is already in progress" is
	// the one the server documents as retryable ("retry when it completes",
	// nodepool.go:514): a prior scale saga is still live, and re-POSTing once
	// it closes converges on the requested count. PostWithConflictRetry with
	// a message-scoped predicate — NOT a bare IsConflict, which would retry
	// the endpoint's PERMANENT non-scalable 409s to the ceiling.
	budgets := r.resolveBudgets(plan.Timeouts)

	// TAGS: PATCH .../node-pools/{id} with `tags` alone, only when the platform's set
	// would change — computed against the tags the pool holds right now (read here,
	// not taken from state, so a key added outside Terraform since the last refresh is
	// kept). A tags-only PATCH touches no node.
	defaults := r.client.DefaultTags()
	prior := tftags.PriorOf(ctx, state.Tags, state.TagsAll, req.Private, &resp.Diagnostics)
	if _, changed := tftags.ForUpdate(ctx, defaults, plan.Tags, prior, &resp.Diagnostics); changed {
		// Judged against state first (the plan was made from it); a write is due, so
		// recompute against what the pool holds right now — an update that is not
		// about tags costs no extra read.
		current, err := r.getPool(ctx, clusterID, poolID)
		if (err != nil && client.IsNotFound(err)) || (err == nil && current.Status == statusDeleted) {
			resp.Diagnostics.AddError(
				"Node pool no longer exists",
				fmt.Sprintf("Node pool %s was deleted outside Terraform, so its tags cannot be updated. "+
					"Remove it from state or re-create it (terraform apply).", poolID),
			)
			return
		}
		if err != nil {
			resp.Diagnostics.AddError("Failed to Read Current Tags", tftags.CurrentTagsReadFailed+err.Error())
			return
		}
		tags, stillChanged := tftags.ForUpdate(ctx, defaults, plan.Tags, prior.WithCurrent(customerTags(current)), &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		if stillChanged {
			if _, err := r.client.Patch(ctx, r.poolPath(clusterID, poolID), apiUpdateNodePoolRequest{Tags: &tags}); err != nil {
				resp.Diagnostics.AddError("Failed to update Kubernetes node pool tags", err.Error())
				return
			}
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	// The platform now holds the desired set, whether or not this update had to
	// write it; that also ends an import's pending state.
	tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)

	if !plan.NodeCount.Equal(state.NodeCount) {
		scaleReq := apiScaleNodePoolRequest{NodeCount: int(plan.NodeCount.ValueInt64())}
		if _, err := r.client.PostWithConflictRetry(ctx, r.poolPath(clusterID, poolID)+"/scale", scaleReq,
			isRetryableScaleConflict, r.getScaleRetryInterval(), r.getScaleRetryTimeout()); err != nil {
			if client.IsNotFound(err) {
				resp.Diagnostics.AddError(
					"Node pool no longer exists",
					fmt.Sprintf("Node pool %s was deleted outside Terraform, so it cannot be scaled. "+
						"Remove it from state or re-create it (terraform apply).", poolID),
				)
				return
			}
			if isRetryableScaleConflict(err) {
				// The retry budget ran out while the prior scale saga is still
				// live. Name it like the 404 sibling does — the retry did its
				// job, the saga simply outlasted it.
				resp.Diagnostics.AddError(
					"A Scale Operation Is Already Running For This Node Pool",
					fmt.Sprintf("Node pool %s was not scaled: a scale operation for this pool is "+
						"already in progress, still driving toward its own target. Terraform retried "+
						"for %s and it had not completed in that window.\n\n"+
						"Wait for the current scale to finish (the pool's status is on its parent "+
						"cluster in the portal and CLI), then run terraform apply again — the retry "+
						"once it closes converges on the requested count.\n\nUnderlying error: %s",
						poolID, r.getScaleRetryTimeout(), err.Error()),
				)
				return
			}
			nodemeta.AddError(&resp.Diagnostics, "Failed to scale Kubernetes node pool", err)
			return
		}
		if err := r.pollPool(ctx, clusterID, poolID, []string{statusActive}, []string{statusError, statusDeleted}, budgets.Update); err != nil {
			resp.Diagnostics.AddError("Kubernetes node pool failed to reach active state after scaling", err.Error())
			return
		}
	}

	final, err := r.getPool(ctx, clusterID, poolID)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Kubernetes node pool after update", err.Error())
		return
	}
	planned := plan.NodeCount
	plan.fromAPI(final)
	plan.metaFromAPI(ctx, final, &resp.Diagnostics)
	// Same planned-value guard as Create: node_count is known in the plan, so
	// the final read must not adopt a concurrently-amended live count.
	plan.NodeCount = planned
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *kubernetesNodePoolResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state KubernetesNodePoolModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	clusterID := state.ClusterID.ValueString()
	poolID := state.ID.ValueString()
	if clusterID == "" || poolID == "" {
		resp.Diagnostics.AddError(
			"Missing node pool identity",
			"The state contains no cluster ID or node pool ID; the state may be corrupt.",
		)
		return
	}

	// Apply the soft-delete contract BEFORE issuing the DELETE: an already-
	// soft-deleted pool still answers the pre-delete GetByID on the backend, so
	// a stale-state DELETE would either 409 "last node pool" (live count is
	// already down) or flip the deleted row back to "deleting" (the resurrection
	// class the /scale gate closes; DELETE has no such gate).
	pool, err := r.getPool(ctx, clusterID, poolID)
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to read Kubernetes node pool before deletion", err.Error())
		return
	}
	if pool.Status == statusDeleted {
		return
	}

	// The backend refuses to delete a cluster's last node pool (409) — surface
	// that as-is: the practitioner must delete the cluster instead. It also refuses
	// deleting the last untainted pool (409 only_tainted_nodes), explained by nodemeta.
	if _, err := r.client.Delete(ctx, r.poolPath(clusterID, poolID)); err != nil {
		if client.IsNotFound(err) {
			return
		}
		nodemeta.AddError(&resp.Diagnostics, "Failed to delete Kubernetes node pool", err)
		return
	}

	// Deletes are soft: poll until the row reports status "deleted" (404 is
	// only a fallback — the row is retained). The wait runs on the timeouts
	// block's delete budget.
	budgets := r.resolveBudgets(state.Timeouts)
	if err := r.pollPool(ctx, clusterID, poolID, []string{statusDeleted}, []string{statusError}, budgets.Delete); err != nil {
		resp.Diagnostics.AddError("Kubernetes node pool failed to delete", err.Error())
	}
}

func (r *kubernetesNodePoolResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import ID format: {cluster_id}/{pool_id}. The subsequent Read refuses an
	// initial pool (owned by the cluster resource).
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Expected import ID format: {cluster_id}/{pool_id}, got: %s", req.ID),
		)
		return
	}
	// Dot-segments survive url.PathEscape (unreserved characters) and would be
	// collapsed by the client's path.Join, restructuring the request URL — an
	// import ID like "../.." would redirect requests at a different API object.
	// Reject them here, the trust boundary where a fresh ID enters state. A "/"
	// inside the pool-ID part is escaped to a dead single segment later, but
	// reject it too for a clear error instead of a confusing 404.
	for _, p := range parts {
		if p == "." || p == ".." || strings.Contains(p, "/") {
			resp.Diagnostics.AddError(
				"Invalid Import ID",
				fmt.Sprintf("%q is not a valid cluster or node pool ID: path segments like %q are not allowed.", req.ID, p),
			)
			return
		}
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("cluster_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	tftags.MarkImported(ctx, resp.Private, &resp.Diagnostics)
}

// ModifyPlan plans tags_all: a default_tags change, or a managed key's drift,
// plans an in-place update of the pool's tags.
func (r *kubernetesNodePoolResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	tftags.PlanTagsAll(ctx, r.client.DefaultTags(), req, resp)
	tftags.WarnOfferTagBudget(ctx, r.client.DefaultTags(), req, resp)
}
