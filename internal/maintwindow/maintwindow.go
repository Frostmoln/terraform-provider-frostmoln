// Package maintwindow holds the `maintenance_window` block and the `image_version`
// attribute of the managed-offer resources and data sources
// (MANAGED-OFFER-IMAGE-UPDATE-PLAN §1, D7): frostmoln_postgres_instance,
// frostmoln_mysql_instance, their read replicas, frostmoln_redis_instance,
// frostmoln_valkey_instance, frostmoln_messaging_instance, frostmoln_nginx_instance,
// frostmoln_apache_instance, frostmoln_application_gateway and (window only, l7)
// frostmoln_load_balancer. Managed Kubernetes keeps its own window
// (internal/resource/kubernetes_cluster).
//
// The wire shape is one object on every offer:
//
//	{"mode": "nightly", "weekday": null, "startTime": "02:00", "durationHours": 1, "timeZone": "Europe/Stockholm"}
//
// A read always carries the five keys (unused ones null). A write REPLACES the whole
// window; the server fills a nightly duration of 1 and a missing time zone of
// Europe/Stockholm, and a resource whose window was never set has nightly 02:00-03:00
// Europe/Stockholm (D4).
package maintwindow

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
)

// The window modes (D2).
const (
	ModeImmediate = "immediate"
	ModeNightly   = "nightly"
	ModeWeekly    = "weekly"
)

// Attribute is the HCL name of the block.
const Attribute = "maintenance_window"

// operationSuffix ends the per-resource window operation servicekit iamcatalog
// registers for every offer (database:databases:update-maintenance-window, ...). The
// services demand the resource's update permission for a window change today; a 403 that
// names this operation is still reported in window terms.
const operationSuffix = ":update-maintenance-window"

// holders says who can hold the operation, in a refusal that names it.
const holders = "The Owner and Admin roles hold it, as does a group document or custom role that names it; " +
	"an API key needs an access policy that names it."

// AttrTypes is the block's object type.
var AttrTypes = map[string]attr.Type{
	"mode":           types.StringType,
	"weekday":        types.StringType,
	"start_time":     types.StringType,
	"duration_hours": types.Int64Type,
	"time_zone":      types.StringType,
}

// Window is the wire shape. No omitempty: a write may carry null for a key its mode does
// not use, and the API accepts it.
type Window struct {
	Mode          string  `json:"mode"`
	Weekday       *string `json:"weekday"`
	StartTime     *string `json:"startTime"`
	DurationHours *int64  `json:"durationHours"`
	TimeZone      *string `json:"timeZone"`
}

// Update is the window-only write body: every offer treats it as a change of the window
// alone, touching nothing on the running resource.
type Update struct {
	MaintenanceWindow *Window `json:"maintenanceWindow"`
}

// Null is the block's null object.
func Null() types.Object { return types.ObjectNull(AttrTypes) }

// NullValue is the block's null value.
func NullValue() Value { return Of(Null()) }

// FromAPI is the state value of a read window; null when the API sent none (an l4 load
// balancer, or a server from before the field).
func FromAPI(w *Window) Value {
	if w == nil {
		return NullValue()
	}
	str := func(p *string) types.String {
		if p == nil {
			return types.StringNull()
		}
		return types.StringValue(*p)
	}
	hours := types.Int64Null()
	if w.DurationHours != nil {
		hours = types.Int64Value(*w.DurationHours)
	}
	return Of(types.ObjectValueMust(AttrTypes, map[string]attr.Value{
		"mode":           types.StringValue(w.Mode),
		"weekday":        str(w.Weekday),
		"start_time":     str(w.StartTime),
		"duration_hours": hours,
		"time_zone":      str(w.TimeZone),
	}))
}

// ToAPI is the request form of a planned value: nil for a null or unknown block, and a
// null key for a null or unknown child (the server then applies its default).
func ToAPI(o types.Object) *Window {
	if o.IsNull() || o.IsUnknown() {
		return nil
	}
	a := o.Attributes()
	str := func(k string) *string {
		v, _ := a[k].(types.String)
		if v.IsNull() || v.IsUnknown() {
			return nil
		}
		s := v.ValueString()
		return &s
	}
	w := &Window{Weekday: str("weekday"), StartTime: str("start_time"), TimeZone: str("time_zone")}
	if m := str("mode"); m != nil {
		w.Mode = *m
	}
	if h, _ := a["duration_hours"].(types.Int64); !h.IsNull() && !h.IsUnknown() {
		v := h.ValueInt64()
		w.DurationHours = &v
	}
	return w
}

// ForCreate is a create request's field: nil (omitted, the server default) unless the
// configuration sets the block, so a credential without the operation can still create.
func ForCreate(plan Value) *Window { return ToAPI(plan.Object()) }

// ToSend is an update's window, nil unless the plan moves it. 🔴 The API demands the
// operation on the field's PRESENCE, and the plan carries the stored window whether or
// not the configuration names it; sending an unchanged window would refuse every apply
// by a credential without it.
func ToSend(plan, state Value) *Window {
	p := plan.Object()
	if p.IsNull() || p.IsUnknown() || p.Equal(state.Object()) {
		return nil
	}
	return ToAPI(p)
}

// Settle is the state value after a create or update: a known planned child stays as
// planned (Terraform refuses a result that differs from a known plan; a change made
// outside Terraform in between is the next refresh's drift), an unknown one takes what
// the server stored.
func Settle(plannedV, readV Value) Value {
	planned, read := plannedV.Object(), readV.Object()
	if planned.IsUnknown() || planned.IsNull() {
		return readV
	}
	p := planned.Attributes()
	var r map[string]attr.Value
	if !read.IsNull() && !read.IsUnknown() {
		r = read.Attributes()
	}
	out := make(map[string]attr.Value, len(AttrTypes))
	for k := range AttrTypes {
		v := p[k]
		if v.IsUnknown() {
			if rv, ok := r[k]; ok {
				v = rv
			} else if k == "duration_hours" {
				v = types.Int64Null()
			} else {
				v = types.StringNull()
			}
		}
		out[k] = v
	}
	return Of(types.ObjectValueMust(AttrTypes, out))
}

// AddRefusal reports a refusal of the window operation in the practitioner's terms and
// whether err was one. Another 403 keeps its own message.
func AddRefusal(diags *diag.Diagnostics, err error, noun, remedy string) bool {
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 403 ||
		(!strings.HasSuffix(apiErr.RequiredPermission, operationSuffix) && !strings.Contains(apiErr.Message, operationSuffix)) {
		return false
	}
	// The server's text reaches the terminal only when it is a plain operation name.
	op := apiErr.RequiredPermission
	if !strings.HasSuffix(op, operationSuffix) || strings.ContainsFunc(op, func(r rune) bool {
		return r <= ' ' || r > '~'
	}) {
		op = "update-maintenance-window"
	}
	diags.AddAttributeError(path.Root(Attribute), "Not Allowed To Set The Maintenance Window",
		"Setting maintenance_window on a "+noun+" needs the "+op+" operation, which this credential does not hold. "+
			holders+" "+remedy+"\n\n"+err.Error())
	return true
}

// UpdateRefused is the remedy of a refused update.
const UpdateRefused = "The write that carried the window was refused, so the window did not change (nor did " +
	"anything that write carried with it). Remove maintenance_window from the configuration or set it to the " +
	"stored value, which a refresh shows."

var startTimeRE = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Description is the block's description on a resource; extra is appended.
func Description(noun, extra string) string {
	d := "When the platform may update this " + noun + ", such as replacing its server with one on a newer " +
		"platform image (`image_version`). Every " + noun + " has exactly one window. `mode` is `immediate` " +
		"(updates start as soon as they are due), `nightly` (every night from `start_time` for 1 hour) or " +
		"`weekly` (on `weekday` from `start_time` for `duration_hours`, 1-12). Times are wall-clock times in " +
		"`time_zone` (an IANA name, default `Europe/Stockholm`), and a window lasts its duration in elapsed " +
		"time across a daylight-saving change. Leave the block unset to keep the stored window (the default, " +
		"`nightly` 02:00-03:00 `Europe/Stockholm`, on a new " + noun + "); removing it from the configuration " +
		"keeps the stored window, with no change planned. A set block names `mode` and what the mode needs: " +
		"`start_time` on `nightly`; `weekday`, `start_time` and `duration_hours` on `weekly`. `time_zone` left " +
		"out keeps the stored zone (`Europe/Stockholm` on a resource that has none), and a nightly " +
		"`duration_hours` left out is 1; an attribute the mode does not use is null. Changing the window needs " +
		"the permission to update the " + noun + ". The provider sends the window only when the planned value " +
		"differs from the stored one."
	if extra != "" {
		d += " " + extra
	}
	return d
}

// ResourceAttribute is the block's resource schema: Optional+Computed, so an omitted
// block takes the stored (or, on create, the default) window with no perpetual diff.
//
// 🔴 The children are Optional+Computed, NOT Required: Terraform core reads a
// non-computed child with a stored value as a configuration that used to set it, so an
// unset block would propose null on every resource on the default window.
func ResourceAttribute(noun, extra string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description:   Description(noun, extra),
		CustomType:    Type(),
		Optional:      true,
		Computed:      true,
		PlanModifiers: []planmodifier.Object{planModifier{}},
		Validators:    []validator.Object{shapeValidator{}},
		Attributes: map[string]schema.Attribute{
			"mode": schema.StringAttribute{
				Description: "Required in the block. `immediate`, `nightly` or `weekly`.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.String{stringvalidator.OneOf(ModeImmediate, ModeNightly, ModeWeekly)},
			},
			"weekday": schema.StringAttribute{
				Description: "`weekly` only, and required there: the local day the window opens, one of `mon`, `tue`, `wed`, `thu`, `fri`, `sat`, `sun`. Null on the other modes.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.String{stringvalidator.OneOf("mon", "tue", "wed", "thu", "fri", "sat", "sun")},
			},
			"start_time": schema.StringAttribute{
				Description: "`nightly` and `weekly`, and required there: the local start, `HH:MM`, 24-hour. Null on `immediate`.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.String{stringvalidator.RegexMatches(startTimeRE, "must be HH:MM, 24-hour")},
			},
			"duration_hours": schema.Int64Attribute{
				Description: "Whole hours: exactly 1 on `nightly` (the default there), 1-12 on `weekly` (required there). Null on `immediate`.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.Int64{int64validator.Between(1, 12)},
			},
			"time_zone": schema.StringAttribute{
				Description: "`nightly` and `weekly`: an IANA time zone such as `Europe/Stockholm` (the default). Null on `immediate`.",
				Optional:    true,
				Computed:    true,
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 64)},
			},
		},
	}
}

// DataSourceAttribute is the block's read-only data-source schema.
func DataSourceAttribute(noun string) dsschema.SingleNestedAttribute {
	return dsschema.SingleNestedAttribute{
		Description: "When the platform may update this " + noun + ": `mode` (`immediate`, `nightly`, `weekly`), " +
			"`weekday` (weekly only), `start_time` (`HH:MM`), `duration_hours` and `time_zone`; the keys the mode " +
			"does not use are null.",
		CustomType: Type(),
		Computed:   true,
		Attributes: map[string]dsschema.Attribute{
			"mode":           dsschema.StringAttribute{Computed: true, Description: "`immediate`, `nightly` or `weekly`."},
			"weekday":        dsschema.StringAttribute{Computed: true, Description: "The day a weekly window opens; null otherwise."},
			"start_time":     dsschema.StringAttribute{Computed: true, Description: "The local start, `HH:MM`; null on `immediate`."},
			"duration_hours": dsschema.Int64Attribute{Computed: true, Description: "The window's length in hours; null on `immediate`."},
			"time_zone":      dsschema.StringAttribute{Computed: true, Description: "The IANA time zone; null on `immediate`."},
		},
	}
}

// ImageVersionDescription is the description of `image_version`.
const ImageVersionDescription = "The version of the platform image the server runs. The platform moves it onto " +
	"a newer image inside `maintenance_window`, so it changes outside Terraform; null while unknown."

// ImageVersionResourceAttribute is the read-only `image_version` of a resource.
func ImageVersionResourceAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		Description:   ImageVersionDescription,
		Computed:      true,
		PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
	}
}

// ImageVersionDataSourceAttribute is the read-only `image_version` of a data source.
func ImageVersionDataSourceAttribute() dsschema.StringAttribute {
	return dsschema.StringAttribute{Description: ImageVersionDescription, Computed: true}
}

// ImageVersionValue is the state value of a read image version.
func ImageVersionValue(v string) types.String {
	if v == "" {
		return types.StringNull()
	}
	return types.StringValue(v)
}

// planModifier plans the window. Unset block: the stored window (none yet: unknown, the
// server's default after create). Set block: each configured attribute; an attribute the
// mode does not use is null; time_zone left out keeps the stored zone, and a nightly
// duration left out keeps a stored nightly duration; anything else left out is unknown,
// so the server's default fills it (the validator has already required the rest).
type planModifier struct{}

func (planModifier) Description(context.Context) string {
	return "Keeps the stored window when unset; plans an unset attribute from the stored window or the mode."
}

func (m planModifier) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (planModifier) PlanModifyObject(_ context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	state := req.StateValue
	hasState := !state.IsNull() && !state.IsUnknown()
	if req.ConfigValue.IsNull() {
		if hasState {
			resp.PlanValue = state
		}
		return
	}
	if req.ConfigValue.IsUnknown() {
		return
	}
	cfg := req.ConfigValue.Attributes()
	var st map[string]attr.Value
	stMode := ""
	if hasState {
		st = state.Attributes()
		if v, ok := st["mode"].(types.String); ok {
			stMode = v.ValueString()
		}
	}
	modeV, _ := cfg["mode"].(types.String)
	if modeV.IsUnknown() || modeV.IsNull() {
		// Unknown until apply (or refused by the validator): every attribute follows it.
		return
	}
	mode := modeV.ValueString()
	stored := func(k string) attr.Value {
		if v, ok := st[k]; ok && !v.IsNull() && !v.IsUnknown() {
			return v
		}
		return nil
	}
	unknown := func(k string) attr.Value {
		if k == "duration_hours" {
			return types.Int64Unknown()
		}
		return types.StringUnknown()
	}
	null := func(k string) attr.Value {
		if k == "duration_hours" {
			return types.Int64Null()
		}
		return types.StringNull()
	}
	out := map[string]attr.Value{"mode": modeV}
	for _, k := range []string{"weekday", "start_time", "duration_hours", "time_zone"} {
		if v := cfg[k]; !v.IsNull() {
			out[k] = v
			continue
		}
		used := mode != ModeImmediate && (k != "weekday" || mode == ModeWeekly)
		switch {
		case !used:
			out[k] = null(k)
		case k == "time_zone" && stored(k) != nil:
			out[k] = stored(k)
		case k == "duration_hours" && mode == ModeNightly && stMode == ModeNightly && stored(k) != nil:
			out[k] = stored(k)
		default:
			out[k] = unknown(k)
		}
	}
	resp.PlanValue = types.ObjectValueMust(AttrTypes, out)
}

// shapeValidator checks which attributes a configured block's mode allows.
type shapeValidator struct{}

func (shapeValidator) Description(context.Context) string {
	return "mode is required; weekday is weekly only; immediate takes no other attribute."
}

func (v shapeValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (shapeValidator) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	a := req.ConfigValue.Attributes()
	mode, _ := a["mode"].(types.String)
	if mode.IsNull() {
		resp.Diagnostics.AddAttributeError(req.Path.AtName("mode"), "Missing Maintenance Window Mode",
			"maintenance_window needs `mode`: `immediate`, `nightly` or `weekly`.")
		return
	}
	if mode.IsUnknown() {
		return
	}
	set := func(k string) bool { return !a[k].IsNull() }
	switch mode.ValueString() {
	case ModeImmediate:
		for _, k := range []string{"weekday", "start_time", "duration_hours", "time_zone"} {
			if set(k) {
				resp.Diagnostics.AddAttributeError(req.Path.AtName(k), "Not Used By An Immediate Window",
					"An `immediate` maintenance window takes only `mode`; remove `"+k+"`.")
			}
		}
	case ModeNightly:
		if !set("start_time") {
			resp.Diagnostics.AddAttributeError(req.Path.AtName("start_time"), "Missing Start Time",
				"A `nightly` maintenance window needs `start_time`.")
		}
		if set("weekday") {
			resp.Diagnostics.AddAttributeError(req.Path.AtName("weekday"), "Not Used By A Nightly Window",
				"`weekday` is for a `weekly` maintenance window only.")
		}
		if h, ok := a["duration_hours"].(types.Int64); ok && !h.IsNull() && !h.IsUnknown() && h.ValueInt64() != 1 {
			resp.Diagnostics.AddAttributeError(req.Path.AtName("duration_hours"), "A Nightly Window Lasts 1 Hour",
				"A `nightly` maintenance window is exactly 1 hour; use `weekly` for a longer one.")
		}
	case ModeWeekly:
		for _, k := range []string{"weekday", "start_time", "duration_hours"} {
			if !set(k) {
				resp.Diagnostics.AddAttributeError(req.Path.AtName(k), "Missing "+k,
					"A `weekly` maintenance window needs `weekday`, `start_time` and `duration_hours`.")
			}
		}
	}
}

// Writer is the client surface Apply needs.
type Writer interface {
	Put(ctx context.Context, path string, body interface{}) (*client.Response, error)
	Patch(ctx context.Context, path string, body interface{}) (*client.Response, error)
}

// Apply sends a window-only write (PUT, or PATCH when patch is set) to the resource at
// tenantPath when the plan moves the window, and reports whether it failed. The write is
// synchronous on every offer: it stores the window and re-plans the pending update.
func Apply(ctx context.Context, c Writer, tenantPath string, patch bool, plan, state Value, noun string, diags *diag.Diagnostics) bool {
	w := ToSend(plan, state)
	if w == nil {
		return false
	}
	var err error
	if patch {
		_, err = c.Patch(ctx, tenantPath, Update{MaintenanceWindow: w})
	} else {
		_, err = c.Put(ctx, tenantPath, Update{MaintenanceWindow: w})
	}
	if err == nil {
		return false
	}
	if !AddRefusal(diags, err, noun, UpdateRefused) {
		diags.AddAttributeError(path.Root(Attribute), "Failed To Set The Maintenance Window",
			"The "+noun+"'s maintenance window was not changed: "+err.Error())
	}
	return true
}

// SettleFromPlan is Settle against the planned window in plan, for the state a create
// or update writes; image, when non-nil, keeps a known planned image_version the same
// way (the platform may move it at any time, which the next refresh then shows).
func SettleFromPlan(ctx context.Context, plan tfsdk.Plan, window *Value, image *types.String, diags *diag.Diagnostics) {
	var planned Value
	diags.Append(plan.GetAttribute(ctx, path.Root(Attribute), &planned)...)
	*window = Settle(planned, *window)
	if image == nil {
		return
	}
	var plannedImage types.String
	diags.Append(plan.GetAttribute(ctx, path.Root("image_version"), &plannedImage)...)
	if !plannedImage.IsUnknown() && !plannedImage.IsNull() {
		*image = plannedImage
	}
}

// SettleImage is the image_version a create or update writes: a known planned value
// stays, an unknown one takes what the server reported.
func SettleImage(planned, read types.String) types.String {
	if planned.IsUnknown() || planned.IsNull() {
		return read
	}
	return planned
}

// Matches reports whether read already holds every known child of planned.
func Matches(plannedV, readV Value) bool {
	planned, read := plannedV.Object(), readV.Object()
	if planned.IsNull() || planned.IsUnknown() {
		return true
	}
	if read.IsNull() || read.IsUnknown() {
		return false
	}
	r := read.Attributes()
	for k, v := range planned.Attributes() {
		if v.IsUnknown() {
			continue
		}
		if !v.Equal(r[k]) {
			return false
		}
	}
	return true
}
