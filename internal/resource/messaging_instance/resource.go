package messaging_instance

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/orphan"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/planmod"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/scopedecl"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/stateupgrade"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

var (
	_ resource.Resource                = &messagingInstanceResource{}
	_ resource.ResourceWithImportState = &messagingInstanceResource{}
	_ resource.ResourceWithModifyPlan  = &messagingInstanceResource{}
)

// NewResource returns a new messaging_instance resource factory.
func NewResource() resource.Resource {
	return &messagingInstanceResource{}
}

type messagingInstanceResource struct {
	client       *client.Client
	pollInterval time.Duration
	pollTimeout  time.Duration
}

func (r *messagingInstanceResource) getPollInterval() time.Duration {
	if r.pollInterval > 0 {
		return r.pollInterval
	}
	return 5 * time.Second
}

// getPollTimeout is the DEFAULT wait budget — the timeouts block's fallback
// per verb. Raised from 15m to 30m (audit D8): the saga's readiness step
// alone — apt + engine install + init + the in-VM console probe on a slow
// mirror (managedServiceReadyTimeout, provisioning
// internal/activity/managed_readiness.go:20, consumed at
// messaging_activities.go:564) is budgeted 20 minutes, inside a 30-minute
// CategoryLongRunning envelope, and it is the LAST leg of the create saga,
// behind the VM/volume/network steps. 15m gave up on a create the platform
// was still legitimately working — and this family keeps one HCL surface and
// one budget story with the database twins, both now at 30m.
//
// 30m sits exactly ON the platform's envelope, not under it: a saga that
// legitimately outruns the envelope is the platform's own failure to give a
// verdict on, and the platform's row is richer than the provider's generic
// timeout — a practitioner expecting those cases raises the budget via the
// timeouts block and keeps reading the platform's answer.
func (r *messagingInstanceResource) getPollTimeout() time.Duration {
	if r.pollTimeout > 0 {
		return r.pollTimeout
	}
	return 30 * time.Minute
}

// resolveBudgets turns the configured timeouts block into effective budgets,
// falling back per verb to the same value this resource has always hardcoded
// (getPollTimeout's 30m — 15m before 2026-09-16). Routing the defaults through
// the accessor keeps the test-injection seam intact: a test that shrinks
// pollTimeout shrinks every wait that does not carry an explicit timeouts
// override, exactly as before.
func (r *messagingInstanceResource) resolveBudgets(m *timeouts.Model) timeouts.Budgets {
	budgets, err := m.Resolve(timeouts.Uniform(r.getPollTimeout()))
	if err != nil {
		// Unreachable via HCL (the block validator rejects bad durations at
		// plan time); degrade to the defaults rather than fail a wait.
		return timeouts.Uniform(r.getPollTimeout())
	}
	return budgets
}

func (r *messagingInstanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_messaging_instance"
}

func (r *messagingInstanceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// v1: the attribute `engine` was renamed to `type`. See UpgradeState — without the
		// migration this rename DESTROYS brokers, because `type` carries a Default and
		// RequiresReplace.
		Version:     1,
		Description: "Manages a managed messaging (LavinMQ) instance in the Frostmoln platform." + "\n\n" + scopedecl.Summary("frostmoln_messaging_instance"),
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the messaging instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the messaging instance. It is also the instance's DNS name (`hostname` is " +
					"derived from it), so it must contain at least one ASCII letter or digit (otherwise the create is refused with " +
					"400) and must be unique within the VPC, including names still held by instances renamed since: " +
					"a taken name fails the create with `INSTANCE_DNS_NAME_TAKEN`.\n\n" +
					"    **`create_before_destroy` with an unchanged `name` fails**: the replacement is created " +
					"while the old instance still holds the name in the VPC.",
				Required: true,
			},
			"type": schema.StringAttribute{
				Description: "The messaging type. Only \"lavinmq\" is currently supported. Defaults to \"lavinmq\".",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("lavinmq"),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"version": schema.StringAttribute{
				Description: "The version (e.g. \"2.3\"). Defaults to the recommended version when omitted.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"flavor_id": schema.StringAttribute{
				Description: "The flavor/size for the messaging instance (e.g. \"mq.gp1.small\", \"mq.gp1.medium\").",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					planmod.StringWarnOnChange("Changing flavor_id (flavor resize) is not yet supported for managed messaging instances. Keep the original flavor_id, or destroy and recreate the instance to change it."),
				},
			},
			"vpc_id": schema.StringAttribute{
				Description: "The VPC ID where the messaging instance will be deployed.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"subnet_id": schema.StringAttribute{
				Description: "The subnet ID where the messaging instance will be deployed.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"persistence_mode": schema.StringAttribute{
				Description: "The persistence mode for the messaging instance (\"none\" or \"persistent\"). Defaults to \"persistent\".",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("persistent"),
			},
			"size_bytes": schema.Int64Attribute{
				Description: "The true allocated storage of the broker's data volume in bytes (1 GB = 10^9 bytes): a 100 GB request allocates 100,931,731,456 bytes (100.93 GB). Null for a broker without a data volume, or when the platform does not report it.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					planmod.Int64SizeBytes("persistence_mode", "flavor_id"),
				},
			},
			"status": schema.StringAttribute{
				Description: "The current status of the messaging instance.",
				Computed:    true,
			},
			"private_ip": schema.StringAttribute{
				Description: "The private IP address of the messaging instance.",
				Computed:    true,
			},
			"port": schema.Int64Attribute{
				Description: "The plaintext AMQP port. Null when `require_tls` is true (the broker refuses plaintext; " +
					"connect with AMQPS on `amqps_port`).",
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"amqps_port": schema.Int64Attribute{
				Description: "The AMQPS (TLS) port number the messaging instance is listening on.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"management_port": schema.Int64Attribute{
				Description: "The plaintext HTTP management/API port. Null when `require_tls` is true (the broker serves " +
					"HTTPS management only).",
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			// hostname is fixed once assigned (a rename does not move it), so it keeps its
			// state across an update. tls_enabled is plain Computed: a state written while the
			// instance was still being created could hold false before the certificate
			// landed, and a pinned stale value would fail the next apply as an inconsistent
			// result. public_name is plain Computed too: the platform freezes the name itself,
			// but it exists only while the instance has a public IP.
			"tls_enabled": schema.BoolAttribute{
				Description: "Whether the instance serves TLS: AMQPS on `amqps_port` and HTTPS management, with a certificate for " +
					"`hostname` from the Frostmoln customer CA (see the `frostmoln_ca_bundle` data source). Plaintext AMQP " +
					"and HTTP management are served beside it only when `require_tls` is false. False on an instance without " +
					"a certificate.",
				Computed: true,
			},
			"require_tls": schema.BoolAttribute{
				Description: "Whether the broker refuses plaintext: true serves AMQPS and HTTPS management only (`port` and " +
					"`management_port` are null, the plaintext ports closed); false serves plaintext AMQP and HTTP management " +
					"as well (beside TLS when `tls_enabled`). Defaults to true when omitted. Fixed at create: changing it " +
					"replaces the instance. Instances created before the setting existed report false. True with " +
					"`tls_enabled` false means the instance has no usable endpoint (the instance is in status `error`); " +
					"recreate it.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Bool{
					// UseNonNullStateForUnknown, NOT UseStateForUnknown: the latter copies a
					// NULL prior value too (framework v1.19), so a legacy state (written before
					// the attribute existed) planned with -refresh=false would plan null and
					// the apply, which reads the real value, would fail as an inconsistent
					// result. A null prior must leave the plan unknown.
					boolplanmodifier.UseNonNullStateForUnknown(),
					boolplanmodifier.RequiresReplaceIf(requireTLSChanged,
						"Changing require_tls replaces the instance: the requirement is fixed at create.",
						"Changing `require_tls` replaces the instance: the requirement is fixed at create."),
				},
			},
			"hostname": schema.StringAttribute{
				Description: "The instance's internal DNS name (`<label>.mq.<vpc-label>.<tenant-label>.<org-label>.fm.internal`, the label being the name at create lowercased, every run of characters other than `a-z0-9` turned into one `-`, `-` trimmed at both ends and cut to 63 characters), resolvable " +
					"inside its VPC; its TLS certificate is issued for this name. Fixed once assigned: a rename does not " +
					"move it. Null on an instance without a certificate (it gets none retroactively; " +
					"recreate it to get one).",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"public_name": schema.StringAttribute{
				Description: "The instance's public DNS name under `mq.svc.frostmoln.cloud`. Null unless it has a public IP.",
				Computed:    true,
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
		},
		Blocks: map[string]schema.Block{
			// Customer-tunable wait budgets: default 30m per verb (15m before
			// 2026-09-16 — audit D8: the platform's readiness step alone is
			// budgeted 20m, inside a 30m CategoryLongRunning saga envelope).
			// A timeouts change
			// is an in-place no-op on real infrastructure — verified by the
			// Gate 2 smoke test (project-docs/product/TF-CONVERGENCE-WALL-PLAN.md).
			"timeouts": timeouts.Schema(),
		},
	}
	resp.Schema.Attributes["tags"] = tftags.OfferTagsAttribute("Resource tags on the instance: your own key/value metadata for search and filtering (`?tag=key=value` in the API, `--tag` in the fm CLI), stored by the platform only and never applied to the broker. Changing them updates the instance in place and does not restart or reconfigure it.")
	resp.Schema.Attributes["tags_all"] = tftags.TagsAllAttribute()
	resp.Schema.Attributes[maintwindow.Attribute] = maintwindow.ResourceAttribute("messaging instance", "")
	resp.Schema.Attributes["image_version"] = maintwindow.ImageVersionResourceAttribute()
}

// UpgradeState migrates prior state across the HCL-surface rename `engine` -> `type`.
//
// 🔴 WITHOUT THIS THE RENAME DESTROYS BROKERS, and not on some exotic path. `type` carries a
// Default, so it is present in EVERY state file written by an older provider. On upgrade the
// framework drops the unknown `engine` key and leaves `type` NULL. With refresh on, Read
// repopulates it and the plan is clean — but `terraform plan -refresh=false`, which is ordinary
// in CI, never calls Read: the Default plans "lavinmq" against a null prior value, RequiresReplace
// fires, and Terraform proposes to destroy and recreate the instance. A persistent LavinMQ broker
// loses its queues for a rename.
//
// This is the same shape, and the same fix, as load_balancer's provider_type -> type migration and
// mysql_instance's flavor -> flavor_id. It does NOT reintroduce a deprecated alias: this is the
// only code that reads the pre-rename DATA, and the request path, the response path and the schema
// are all canonical-only.
func (r *messagingInstanceResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	schemaResp := resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	return map[int64]resource.StateUpgrader{
		0: stateupgrade.RenameStringAttr(ctx, schemaResp.Schema, "engine", "type"),
	}
}

func (r *messagingInstanceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *messagingInstanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan MessagingInstanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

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
	subject := fmt.Sprintf("the messaging instance %q", plan.Name.ValueString())

	apiResp, err := r.client.Post(ctx, r.client.TenantPath("/messaging"), apiReq)
	if err == nil {
		tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)
	}
	if err != nil {
		if isDNSNameTaken(err) {
			addDNSNameTakenError(&resp.Diagnostics, plan.Name.ValueString(), err)
			return
		}
		resp.Diagnostics.AddError("Failed to create messaging instance", err.Error())
		return
	}

	// Messaging create routes through provisioning, which returns 202 + an Operation
	// envelope (operationId only, NOT the instance). Poll the operation to
	// completion (the workflow waits for the instance to reach running before
	// completing), then read by its resolved resourceId. A 201 with the instance
	// body is still accepted for a synchronous backend. Mirrors the compute
	// instance + volume + load_balancer resources.
	var instanceID string
	// adopted records that instanceID came from the discovery sweep, not the
	// operation: the follow-up read then owes the sweep's contract extra
	// diligence (identity verify, and never un-tracking the found object).
	adopted := false
	if apiResp.IsAccepted() {
		op, opErr := client.ParseResponse[client.Operation](apiResp)
		if opErr != nil {
			resp.Diagnostics.AddError("Failed to parse operation response", opErr.Error())
			return
		}
		done, waitErr := r.client.WaitForOperation(ctx, op.OperationID, r.getPollInterval(), budgets.Create)
		if waitErr != nil {
			if ctx.Err() != nil {
				// The practitioner cancelled this apply — do not spend the
				// classification or the sweep on a dead context, and do not
				// mislabel a cancellation as an unresolvable fate.
				resp.Diagnostics.AddError("Messaging instance creation failed", waitErr.Error())
				return
			}
			if r.client.ClassifyOperationFailure(ctx, op.OperationID) == client.OperationRefused {
				orphan.AddCreateRefused(&resp.Diagnostics, "Messaging Instance", subject, waitErr)
				return
			}
			// UNKNOWN: the saga may still land. The sweep decides honestly.
			instanceID = r.adoptCreatedInstance(ctx, plan, floor, waitErr, resp)
			adopted = instanceID != ""
			if !adopted {
				return
			}
		} else {
			instanceID = done.ResourceID
			if instanceID == "" {
				// The operation COMPLETED without its resourceId (degraded
				// provisioning). The instance exists; the sweep resolves it
				// by name.
				instanceID = r.adoptCreatedInstance(ctx, plan, floor,
					fmt.Errorf("the create operation completed but returned no resource ID"), resp)
				adopted = instanceID != ""
				if !adopted {
					return
				}
			}
		}
	} else {
		inst, parseErr := client.ParseResponse[apiMessagingInstance](apiResp)
		if parseErr != nil {
			resp.Diagnostics.AddError("Failed to parse messaging instance response", parseErr.Error())
			return
		}
		instanceID = inst.ID
		// Legacy 201 (a synchronous backend, or a pre-202-rollout messaging build):
		// the instance comes back as "creating". The shared tail below persists the
		// row FIRST and then polls to running, exactly like the 202 arm.
	}
	if instanceID == "" {
		resp.Diagnostics.AddError(
			"Messaging Instance Operation Returned No Resource ID",
			"The messaging instance create operation completed but returned no resource ID. The instance may exist in the backend without being tracked in Terraform state - check `fm messaging instance list` and import it if necessary.",
		)
		return
	}

	// Read the row and, for an adopted instance, confirm it is this apply's.
	readResp, err := r.client.Get(ctx, r.client.TenantPath("/messaging/"+instanceID), nil)
	if err != nil {
		if adopted {
			// The sweep FOUND the instance — a failed follow-up read must
			// not un-track it. Write the minimal tracked row (the id is
			// what destroy and refresh need) and say why.
			plan.ID = types.StringValue(instanceID)
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			resp.Diagnostics.AddError("Adopted Messaging Instance Could Not Be Read",
				fmt.Sprintf("The discovery sweep adopted instance %s, but the follow-up read failed: %s. "+
					"The instance is tracked in state; refresh once the platform responds.", instanceID, err.Error()))
			return
		}
		// The instance exists (its create was accepted and completed): keep it
		// tracked by id rather than orphan it.
		plan.ID = types.StringValue(instanceID)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		resp.Diagnostics.AddError("Failed to read messaging instance after creation",
			fmt.Sprintf("Instance %s is tracked in state; refresh once the platform responds: %s", instanceID, err.Error()))
		return
	}
	finalInst, err := client.ParseResponse[apiMessagingInstance](readResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse messaging instance response", err.Error())
		return
	}
	if adopted && (finalInst.Name != plan.Name.ValueString() || (finalInst.Type != "" && finalInst.Type != plan.Type.ValueString())) {
		// The sweep is name+floor matched, but the honest read is the last
		// word: anything read outside this apply's name/type is not this
		// apply's instance (adopting the wrong object outranks adopting
		// none — and this row would be destroyable).
		resp.Diagnostics.AddError("Adopted Object Does Not Match This Apply",
			fmt.Sprintf("The discovery sweep matched instance %s for name %q, but the platform's read "+
				"returned name %q type %q. Nothing was recorded in state; identify the instance with "+
				"`fm messaging instance list` and `terraform import` it if it is yours.",
				instanceID, plan.Name.ValueString(), finalInst.Name, finalInst.Type))
		return
	}

	// Persist the platform's real row BEFORE polling: a poll that never reaches
	// running must leave the instance tracked with real values (no unknowns),
	// never orphaned.
	plan.fromAPI(ctx, finalInst, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() || finalInst.Status == "running" {
		return
	}

	// A COMPLETED operation does not yet mean the row reads running: on the
	// platform's command path (H-4 phase 3) messaging applies provisioning's result
	// event a moment after the workflow closes, so the row can still say `creating`
	// with no private_ip. Poll to running (every arm, adopted included, like the
	// sibling offers), then record the finished row.
	if _, waitErr := r.pollRunning(ctx, instanceID, budgets.Create); waitErr != nil {
		resp.Diagnostics.AddError("Messaging instance failed to reach running state",
			fmt.Sprintf("Instance %s did not reach running: %s. It is tracked in state with its last "+
				"known status; Terraform will replace it on the next apply. If a refresh shows it running, "+
				"`terraform untaint` keeps it instead.", instanceID, waitErr.Error()))
		return
	}
	doneResp, err := r.client.Get(ctx, r.client.TenantPath("/messaging/"+instanceID), nil)
	if err != nil {
		resp.Diagnostics.AddWarning("Messaging instance is running but could not be re-read",
			fmt.Sprintf("Instance %s reached running, but the final read failed: %s. Refresh to record "+
				"its final attributes.", instanceID, err.Error()))
		return
	}
	doneInst, err := client.ParseResponse[apiMessagingInstance](doneResp)
	if err != nil {
		resp.Diagnostics.AddWarning("Messaging instance is running but could not be re-read", err.Error())
		return
	}
	plan.fromAPI(ctx, doneInst, &resp.Diagnostics)
	maintwindow.SettleFromPlan(ctx, req.Plan, &plan.MaintenanceWindow, &plan.ImageVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// adoptCreatedInstance is the create-timeout arm of the orphan contract
// (internal/orphan) for this resource family: the wait gave up while the saga
// may still be running, or completed without its resourceId, and the family
// listing resolves the instance this apply produced — matched on name, created
// after this apply started, and of this apply's type so a same-named sibling
// type can never be adopted by mistake. Found means adopt (the caller's
// final read-and-persist is the honest read); absent means the sweep verified
// the absence, so re-applying is safe; unreadable names the platform's last
// word plus the list path. Never `terraform state rm` — it is the one action
// that re-orphans a live, billing instance. Returns the adopted id, empty when
// the diagnostic already says everything (the caller must return).
func (r *messagingInstanceResource) adoptCreatedInstance(ctx context.Context, plan MessagingInstanceModel, floor time.Time, waitErr error, resp *resource.CreateResponse) string {
	wantType := ""
	if !plan.Type.IsNull() && !plan.Type.IsUnknown() {
		wantType = plan.Type.ValueString()
	}
	return orphan.AdoptCreateOnTimeout(ctx, &resp.Diagnostics, orphan.CreateParams{
		ResourceName: "Messaging Instance",
		FMList:       "`fm messaging instance list`",
		WaitErr:      waitErr,
		Resolve: func(ctx context.Context) (string, error) {
			apiResp, err := r.client.Get(ctx, r.client.TenantPath("/messaging"), nil)
			if err != nil {
				return "", err
			}
			var list apiMessagingInstanceList
			if err := json.Unmarshal(apiResp.Body, &list); err != nil {
				return "", err
			}
			candidates := make([]orphan.Candidate, 0, len(list.Instances))
			for _, it := range list.Instances {
				// Fail closed on the discriminator (the type carries a schema
				// Default, so wantType is always known here): a row with no
				// type or a different type is never adopted — adopting the
				// wrong object outranks adopting none.
				if it.Type != wantType {
					continue
				}
				candidates = append(candidates, orphan.Candidate{ID: it.ID, Name: it.Name, CreatedAt: it.CreatedAt})
			}
			return orphan.PickCreated(candidates, plan.Name.ValueString(), floor)
		},
	})
}

func (r *messagingInstanceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state MessagingInstanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.Get(ctx, r.client.TenantPath("/messaging/"+state.ID.ValueString()), nil)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read messaging instance", err.Error())
		return
	}

	inst, err := client.ParseResponse[apiMessagingInstance](apiResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse messaging instance response", err.Error())
		return
	}

	state.fromAPI(ctx, inst, &resp.Diagnostics)
	tftags.FinishRead(ctx, req.Private, resp.Private, r.client.DefaultTags(), &state.Tags, state.TagsAll, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *messagingInstanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan MessagingInstanceModel
	var state MessagingInstanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	r.checkRequireTLSUnchanged(ctx, id, &plan, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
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
			fmt.Sprintf("Changing flavor_id (flavor resize) is not yet supported for managed messaging instances (currently %q, requested %q). Keep the original flavor_id, or destroy and recreate the instance to change it.",
				state.FlavorID.ValueString(), plan.FlavorID.ValueString()),
		)
		return
	}

	// TAGS: a tags-only PUT of the instance (a row-only write: no command, no
	// restart), sent only when the platform's set would change — computed against the
	// tags the instance holds right now, so a key added outside Terraform is kept.
	tagsPath := r.client.TenantPath("/messaging/" + id)
	defaults := r.client.DefaultTags()
	tags, tagsErr := tftags.OfferTagsToWrite(ctx, defaults, plan.Tags, state.Tags, state.TagsAll, req.Private,
		func(ctx context.Context) (map[string]string, error) {
			cur, err := r.client.Get(ctx, tagsPath, nil)
			if err != nil {
				return nil, err
			}
			current, err := client.ParseResponse[apiMessagingInstance](cur)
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
			resp.Diagnostics.AddError("Failed to update messaging instance tags", err.Error())
			return
		}
	}
	// The platform now holds the desired set, whether or not this update had to
	// write it; that also ends an import's pending state.
	tftags.RecordDefaults(ctx, resp.Private, defaults, &resp.Diagnostics)

	// The window, in a write of its own: sent only when the plan moves it.
	if maintwindow.Apply(ctx, r.client, tagsPath, false, plan.MaintenanceWindow, state.MaintenanceWindow, "messaging instance", &resp.Diagnostics) {
		return
	}

	// In-place field updates (name, persistence mode) via PUT. flavor_id changes
	// are refused above, so nothing here can change size. Skip the call
	// when nothing PUT-able changed.
	if updateReq := plan.toUpdateRequest(&state); updateReq.hasChanges() {
		if _, err := r.client.Put(ctx, r.client.TenantPath("/messaging/"+id), updateReq); err != nil {
			resp.Diagnostics.AddError("Failed to update messaging instance", err.Error())
			return
		}

		// Poll until instance is back to "running" after the update, on the
		// timeouts block's update budget.
		_, err := client.WaitForState(ctx, client.PollConfig{
			Interval:     r.getPollInterval(),
			Timeout:      r.resolveBudgets(plan.Timeouts).Update,
			TargetStates: []string{"running"},
			ErrorStates:  []string{"error", "failed"},
			ResourceName: "messaging_instance",
			PollFunc: func(pollCtx context.Context) (string, error) {
				pollResp, pollErr := r.client.Get(pollCtx, r.client.TenantPath("/messaging/"+id), nil)
				if pollErr != nil {
					return "", pollErr
				}
				current, parseErr := client.ParseResponse[apiMessagingInstance](pollResp)
				if parseErr != nil {
					return "", parseErr
				}
				return current.Status, nil
			},
		})
		if err != nil {
			resp.Diagnostics.AddError("Messaging instance failed to reach running state after update", err.Error())
			return
		}
	}

	// Refresh state from API.
	apiResp, err := r.client.Get(ctx, r.client.TenantPath("/messaging/"+id), nil)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read messaging instance after update", err.Error())
		return
	}

	inst, err := client.ParseResponse[apiMessagingInstance](apiResp)
	if err != nil {
		resp.Diagnostics.AddError("Failed to parse messaging instance response", err.Error())
		return
	}

	plan.fromAPI(ctx, inst, &resp.Diagnostics)
	maintwindow.SettleFromPlan(ctx, req.Plan, &plan.MaintenanceWindow, &plan.ImageVersion, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *messagingInstanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state MessagingInstanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()

	_, err := r.client.Delete(ctx, r.client.TenantPath("/messaging/"+id))
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to delete messaging instance", err.Error())
		return
	}

	// Wait for the instance to be fully deleted (404 on GET), on the
	// timeouts block's delete budget.
	_, err = client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      r.resolveBudgets(state.Timeouts).Delete,
		TargetStates: []string{"deleted"},
		ErrorStates:  []string{"error"},
		ResourceName: "messaging_instance",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, r.client.TenantPath("/messaging/"+id), nil)
			if pollErr != nil {
				if client.IsNotFound(pollErr) {
					return "deleted", nil
				}
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiMessagingInstance](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			return current.Status, nil
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Messaging instance failed to delete", err.Error())
	}
}

func (r *messagingInstanceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	tftags.MarkImported(ctx, resp.Private, &resp.Diagnostics)
}

// pollRunning waits until the instance reads `running` (an `error`/`failed`
// status ends the wait as a failure). Mirrors nginx_instance's pollRunning.
func (r *messagingInstanceResource) pollRunning(ctx context.Context, id string, budget time.Duration) (string, error) {
	return client.WaitForState(ctx, client.PollConfig{
		Interval:     r.getPollInterval(),
		Timeout:      budget,
		TargetStates: []string{"running"},
		ErrorStates:  []string{"error", "failed"},
		ResourceName: "messaging_instance",
		PollFunc: func(pollCtx context.Context) (string, error) {
			pollResp, pollErr := r.client.Get(pollCtx, r.client.TenantPath("/messaging/"+id), nil)
			if pollErr != nil {
				return "", pollErr
			}
			current, parseErr := client.ParseResponse[apiMessagingInstance](pollResp)
			if parseErr != nil {
				return "", parseErr
			}
			return current.Status, nil
		},
	})
}

// requireTLSChanged is require_tls's RequiresReplaceIf: a replacement only for a REAL
// change, a known planned value against a known, non-null prior value that differs.
//
// A NULL prior value is never a change. It is the state an older provider wrote (the
// attribute did not exist), and under `terraform plan -refresh=false` no Read fills it
// in, so a plain RequiresReplace() would destroy the broker on the first plan after
// the upgrade (unknown or configured vs null). Update instead checks the configured
// value against the instance before it writes anything (checkRequireTLSUnchanged).
// It reads PlanValue, not ConfigValue: after UseNonNullStateForUnknown an omitted
// attribute plans the (non-null) prior value, so only a configured different value
// differs; against a null prior it stays unknown and is never a change.
func requireTLSChanged(_ context.Context, req planmodifier.BoolRequest, resp *boolplanmodifier.RequiresReplaceIfFuncResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsUnknown() || req.PlanValue.IsNull() {
		return
	}
	resp.RequiresReplace = req.PlanValue.ValueBool() != req.StateValue.ValueBool()
}

// checkRequireTLSUnchanged is the apply-time half of requireTLSChanged: with no prior
// value (state from an older provider, planned without refresh) a configured
// require_tls is checked against the instance before Update writes anything. The
// platform fixes the requirement at create (REQUIRE_TLS_IMMUTABLE), so a mismatch is
// refused here, naming the value the instance holds, instead of failing later as an
// inconsistent result.
func (r *messagingInstanceResource) checkRequireTLSUnchanged(ctx context.Context, id string, plan, state *MessagingInstanceModel, diags *diag.Diagnostics) {
	if !state.RequireTLS.IsNull() || plan.RequireTLS.IsNull() || plan.RequireTLS.IsUnknown() {
		return
	}
	apiResp, err := r.client.Get(ctx, r.client.TenantPath("/messaging/"+id), nil)
	if err != nil {
		diags.AddError("Failed to read messaging instance", err.Error())
		return
	}
	inst, err := client.ParseResponse[apiMessagingInstance](apiResp)
	if err != nil {
		diags.AddError("Failed to parse messaging instance response", err.Error())
		return
	}
	if inst.RequireTLS != plan.RequireTLS.ValueBool() {
		diags.AddAttributeError(path.Root("require_tls"), "require_tls cannot be changed",
			fmt.Sprintf("The instance's require_tls is %t and is fixed at create (REQUIRE_TLS_IMMUTABLE). Set "+
				"require_tls = %t, or run a refreshed plan, which replaces the instance to change it. Nothing was changed.",
				inst.RequireTLS, inst.RequireTLS))
	}
}

// ModifyPlan plans tags_all: a default_tags change, or a managed key's drift,
// plans an in-place update of the instance's tags.
func (r *messagingInstanceResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	tftags.PlanTagsAll(ctx, r.client.DefaultTags(), req, resp)
	tftags.WarnOfferTagBudget(ctx, r.client.DefaultTags(), req, resp)
}
