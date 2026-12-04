package provider

import (
	"context"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// mustReplaceOnRealChange lists, per resource type, every Optional+Computed
// attribute that is create-only, i.e. whose value change has to force a
// replacement. It guards the direction the unknown-value invariant cannot: that
// an attribute's RequiresReplace() was not simply deleted. Paths are dotted for
// attributes inside a nested attribute.
//
// The table is checked in both directions — an entry that no longer replaces
// fails, and an attribute that replaces without an entry fails — so it cannot
// drift out of date silently.
//
// Only Optional+Computed attributes appear here: a Required or Optional-only
// attribute is never marked unknown from a null config, so it cannot hit the
// ordering trap and is out of the walk's scope.
var mustReplaceOnRealChange = map[string][]string{
	"frostmoln_api_key": {"expires_at"},
	// Application Gateway. Most of this surface is create-only because the API
	// has no update for a listener, route or backend -- the server registers
	// POST, GET and DELETE on those and nothing else -- so they are
	// replace-on-change by construction, not by choice.
	//
	// The BACKEND POOL is the exception and is deliberately absent below.
	// `PATCH .../backend-pools/{poolId}` shipped and takes every setting the
	// pool carries, so none of them replaces any more; `name` is the only
	// create-only attribute left and it is Required, not Optional+Computed, so
	// it is out of this walk's scope either way.
	// `version` is NOT here: it is Computed-only now (platform-managed, chosen
	// by the server at create), so it is not an Optional+Computed attribute and
	// there is no practitioner-set value that could force a replacement.
	"frostmoln_application_gateway": {"public_ip_mode"},
	"frostmoln_appgw_listener":      {"tls_min_version", "tls_cipher_profile", "geo_block_mode", "redirect_to_https"},
	// scope decides what a WAF policy is COMPILED FROM -- a gateway policy
	// carries the managed ruleset, an overlay does not. The server's update
	// body has no scope field at all, so scope is immutable after creation and
	// a change to it is expressible only as a new policy.
	"frostmoln_appgw_waf_policy": {"scope"},
	"frostmoln_appgw_route":      {"priority", "path_match_type", "path", "action"},
	"frostmoln_appgw_backend":    {"source_kind", "address", "weight"},
	// adopt_existing decides whether this resource may take over an ingress
	// rule that already exists. Changing it changes what a destroy will do to
	// other backends, so it is create-only rather than flippable in place.
	"frostmoln_appgw_backend_authorization": {"adopt_existing"},
	"frostmoln_apache_instance":             {"php_enabled", "php_version", "require_tls"},
	// A registry credential has no update route at all: capability is fixed
	// when the credential is minted, so changing it replaces the credential
	// and issues a new secret.
	"frostmoln_container_registry_credential": {"capability"},
	"frostmoln_bucket":                        {"region", "storage_class"},
	"frostmoln_image":                         {"container_format"},
	"frostmoln_instance":                      {"zone"},
	// `addons` is NOT here, and its absence is the point: BOTH directions are now
	// applied in place. Adding one always was; removing one became possible when the
	// platform gained a bounded prune, and the RequiresReplace that used to fire on a
	// removal was deleted rather than kept — it would have destroyed a cluster and every
	// workload on it to perform a background operation.
	"frostmoln_kubernetes_cluster":    {"control_plane_tier", "region", "initial_node_pool.name"},
	"frostmoln_kubernetes_node_pool":  {"name"},
	"frostmoln_load_balancer":         {"scheme", "type"},
	"frostmoln_messaging_instance":    {"require_tls", "type", "version"},
	"frostmoln_mysql_backup":          {"type"},
	"frostmoln_mysql_instance":        {"ha_enabled", "require_tls"},
	"frostmoln_mysql_read_replica":    {"flavor_id"},
	"frostmoln_nginx_instance":        {"php_enabled", "php_version", "require_tls"},
	"frostmoln_postgres_backup":       {"type"},
	"frostmoln_postgres_instance":     {"ha_enabled", "require_tls"},
	"frostmoln_postgres_read_replica": {"flavor_id"},
	"frostmoln_redis_instance":        {"require_tls"},
	"frostmoln_subnet":                {"zone", "gateway_ip", "dns_servers"},
	"frostmoln_valkey_instance":       {"require_tls"},
	"frostmoln_volume":                {"volume_type", "zone", "encrypted"},
	"frostmoln_volume_attachment":     {"device_path"},
	"frostmoln_webserver_domain":      {"tls_enabled", "is_default"},
	// A colour rule lives in one organization and there is no move between
	// organizations. key, value and color are NOT here: the API's PUT replaces
	// all three, retargeting included, so they update in place.
	"frostmoln_tag_color": {"organization_id"},
}

// TestOptionalComputedAttributesReplaceOnlyOnRealChange asserts, for every
// Optional+Computed attribute of every resource, that an update plan which
// leaves the attribute unknown (the practitioner omitted it from config, so the
// framework marks it unknown — fwserver.MarkComputedNilsAsUnknown) does NOT
// force a replacement, while a real value change still does.
//
// This is a behavioural check on purpose. Attribute plan modifiers run in slice
// order and chain their PlanValue, with RequiresReplace sticky once set, so
// RequiresReplace() placed BEFORE UseStateForUnknown() compares the unknown
// against the state value, they differ, and every unrelated change plans a
// destroy/recreate. Asserting the modifiers are merely present cannot see that,
// and matching on a modifier's %T is unsound: RequiresReplace,
// RequiresReplaceIfConfigured and a no-op RequiresReplaceIf all render as
// requiresReplaceIfModifier.
func TestOptionalComputedAttributesReplaceOnlyOnRealChange(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p, ok := New("test")().(*FrostmolnProvider)
	if !ok {
		t.Fatal("expected New to return a *FrostmolnProvider")
	}

	seen := map[string]map[string]bool{}
	for _, newResource := range p.Resources(ctx) {
		r := newResource()

		var mdResp resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "frostmoln"}, &mdResp)
		var schemaResp resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

		typeName := mdResp.TypeName
		seen[typeName] = map[string]bool{}

		t.Run(typeName, func(t *testing.T) {
			// Blocks carry their own attributes and ARE walked below — the
			// provider's blocks today are only the shared `timeouts` control
			// block (all-Optional, no plan modifiers), but the walk cannot
			// afford name-based exemptions: every block's attributes go through
			// the same Optional+Computed check, and any block shape the walk
			// cannot descend into still fails loudly.
			listed := map[string]bool{}
			for _, attrPath := range mustReplaceOnRealChange[typeName] {
				listed[attrPath] = true
			}

			walkOptionalComputedBlocks(t, "", schemaResp.Schema.Blocks, func(attrPath string, a schema.Attribute) {
				replacesOnChange, replacesOnUnknown := replayModifiers(t, attrPath, a)
				seen[typeName][attrPath] = replacesOnChange
				if replacesOnUnknown && !hasDefault(a) {
					t.Errorf("%s: an unknown plan value against an unchanged state must NOT require replacement — "+
						"RequiresReplace() has to be ordered after UseStateForUnknown()", attrPath)
				}
				if replacesOnChange && !listed[attrPath] {
					t.Errorf("%s: forces a replacement on a real value change but is not listed in "+
						"mustReplaceOnRealChange — add it there so the RequiresReplace cannot be dropped unnoticed", attrPath)
				}
			})

			walkOptionalComputed(t, "", schemaResp.Schema.Attributes, func(attrPath string, a schema.Attribute) {
				replacesOnChange, replacesOnUnknown := replayModifiers(t, attrPath, a)
				seen[typeName][attrPath] = replacesOnChange

				// MarkComputedNilsAsUnknown returns the value untouched for an
				// attribute that declares a schema default (its
				// fwschema.AttributeWith<Type>DefaultValue case), so a defaulted
				// attribute is never handed an unknown plan value from a null
				// config and the ordering trap cannot reach it. It can still be
				// unknown from an unknown *config* expression, but no modifier
				// ordering helps there — UseStateForUnknown bails on an unknown
				// config value by design.
				if replacesOnUnknown && !hasDefault(a) {
					t.Errorf("%s: an unknown plan value against an unchanged state must NOT require replacement — "+
						"RequiresReplace() has to be ordered after UseStateForUnknown()", attrPath)
				}
				if replacesOnChange && !listed[attrPath] {
					t.Errorf("%s: forces a replacement on a real value change but is not listed in "+
						"mustReplaceOnRealChange — add it there so the RequiresReplace cannot be dropped unnoticed", attrPath)
				}
			})

			for _, attrPath := range mustReplaceOnRealChange[typeName] {
				replaces, walked := seen[typeName][attrPath]
				if !walked {
					t.Errorf("%s: listed in mustReplaceOnRealChange but is not an Optional+Computed attribute of this resource", attrPath)
					continue
				}
				if !replaces {
					t.Errorf("%s: a real value change must still require replacement", attrPath)
				}
			}
		})
	}

	// A resource type in the table that no longer exists would otherwise let its
	// expectations silently stop being checked.
	for typeName := range mustReplaceOnRealChange {
		if _, found := seen[typeName]; !found {
			t.Errorf("mustReplaceOnRealChange lists unknown resource type %q", typeName)
		}
	}
}

// walkOptionalComputed calls fn for every Optional+Computed attribute reachable
// from attrs, recursing into nested attributes with a dotted path.
func walkOptionalComputed(t *testing.T, prefix string, attrs map[string]schema.Attribute, fn func(string, schema.Attribute)) {
	t.Helper()

	names := make([]string, 0, len(attrs))
	for name := range attrs {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		a := attrs[name]
		attrPath := name
		if prefix != "" {
			attrPath = prefix + "." + name
		}

		switch nested := a.(type) {
		case schema.SingleNestedAttribute:
			walkOptionalComputed(t, attrPath, nested.Attributes, fn)
		case schema.ListNestedAttribute:
			walkOptionalComputed(t, attrPath, nested.NestedObject.Attributes, fn)
		case schema.SetNestedAttribute:
			walkOptionalComputed(t, attrPath, nested.NestedObject.Attributes, fn)
		case schema.MapNestedAttribute:
			walkOptionalComputed(t, attrPath, nested.NestedObject.Attributes, fn)
		}
		if a.IsOptional() && a.IsComputed() {
			fn(attrPath, a)
		}
	}
}

// walkOptionalComputedBlocks descends into every block's attributes — the block
// twin of walkOptionalComputed. A SingleNestedBlock's scalars are walked with
// the same Optional+Compiled criterion (so a future Optional+Computed inside a
// block cannot escape the ordering check); a multi-object block shape the walk
// cannot descend into fails loudly, as before, because it would carry a
// collection the surface contract also needs to see. Timeouts' scalar children
// are Optional-only today, so this walk observes them without ever calling fn.
func walkOptionalComputedBlocks(t *testing.T, prefix string, blocks map[string]schema.Block, fn func(string, schema.Attribute)) {
	t.Helper()

	names := make([]string, 0, len(blocks))
	for name := range blocks {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		b := blocks[name]
		attrPath := name
		if prefix != "" {
			attrPath = prefix + "." + name
		}

		switch nested := b.(type) {
		case schema.SingleNestedBlock:
			walkOptionalComputed(t, attrPath, nested.Attributes, fn)
			walkOptionalComputedBlocks(t, attrPath, nested.Blocks, fn)
		default:
			t.Fatalf("%s: unsupported block type %T — extend walkOptionalComputedBlocks", attrPath, b)
		}
	}
}

// hasDefault reports whether the attribute declares a schema-level default.
func hasDefault(a schema.Attribute) bool {
	switch a := a.(type) {
	case schema.StringAttribute:
		return a.Default != nil
	case schema.BoolAttribute:
		return a.Default != nil
	case schema.Int64Attribute:
		return a.Default != nil
	case schema.ListAttribute:
		return a.Default != nil
	case schema.SetAttribute:
		return a.Default != nil
	case schema.MapAttribute:
		return a.Default != nil
	case schema.SingleNestedAttribute:
		return a.Default != nil
	default:
		return false
	}
}

// replayModifiers runs the attribute's plan modifiers twice the way the
// framework chains them (fwserver/attribute_plan_modification.go): each modifier
// sees the previous one's PlanValue, and RequiresReplace, once set, is never
// unset. It reports whether a real value change requires a replacement, and
// whether an unknown plan value against an unchanged state does.
//
// The config value is null throughout — that is exactly the unconfigured case
// this guards, and it is what makes the framework mark the plan value unknown.
//
// The state and plan are synthetic (see updateState/updatePlan): the two
// modifiers only ask whether their Raw is null. The equivalent replay against a
// realistically built tfsdk.State/tfsdk.Plan lives in
// internal/resource/{nginx,apache}_instance/resource_test.go — keep those as the
// cross-check that this shortcut still agrees with the real construction.
func replayModifiers(t *testing.T, attrPath string, a schema.Attribute) (onChange, onUnknown bool) {
	t.Helper()

	switch a := a.(type) {
	case schema.StringAttribute:
		state, changed := types.StringValue("planmodifier-a"), types.StringValue("planmodifier-b")
		run := func(planValue types.String) bool {
			req := planmodifier.StringRequest{
				Path: path.Root(attrPath), State: updateState, Plan: updatePlan,
				StateValue: state, PlanValue: planValue, ConfigValue: types.StringNull(),
			}
			replace := false
			for _, m := range a.PlanModifiers {
				resp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
				m.PlanModifyString(context.Background(), req, resp)
				if resp.Diagnostics.HasError() {
					t.Fatalf("%s: plan modifier errored under the synthetic replay — it likely reads sibling attributes this walk does not populate; extend the replay before trusting the ordering verdict", attrPath)
				}
				req.PlanValue = resp.PlanValue
				replace = replace || resp.RequiresReplace
			}
			return replace
		}
		return run(changed), run(types.StringUnknown())

	case schema.BoolAttribute:
		state, changed := types.BoolValue(false), types.BoolValue(true)
		run := func(planValue types.Bool) bool {
			req := planmodifier.BoolRequest{
				Path: path.Root(attrPath), State: updateState, Plan: updatePlan,
				StateValue: state, PlanValue: planValue, ConfigValue: types.BoolNull(),
			}
			replace := false
			for _, m := range a.PlanModifiers {
				resp := &planmodifier.BoolResponse{PlanValue: req.PlanValue}
				m.PlanModifyBool(context.Background(), req, resp)
				if resp.Diagnostics.HasError() {
					t.Fatalf("%s: plan modifier errored under the synthetic replay — it likely reads sibling attributes this walk does not populate; extend the replay before trusting the ordering verdict", attrPath)
				}
				req.PlanValue = resp.PlanValue
				replace = replace || resp.RequiresReplace
			}
			return replace
		}
		return run(changed), run(types.BoolUnknown())

	case schema.Int64Attribute:
		state, changed := types.Int64Value(1), types.Int64Value(2)
		run := func(planValue types.Int64) bool {
			req := planmodifier.Int64Request{
				Path: path.Root(attrPath), State: updateState, Plan: updatePlan,
				StateValue: state, PlanValue: planValue, ConfigValue: types.Int64Null(),
			}
			replace := false
			for _, m := range a.PlanModifiers {
				resp := &planmodifier.Int64Response{PlanValue: req.PlanValue}
				m.PlanModifyInt64(context.Background(), req, resp)
				if resp.Diagnostics.HasError() {
					t.Fatalf("%s: plan modifier errored under the synthetic replay — it likely reads sibling attributes this walk does not populate; extend the replay before trusting the ordering verdict", attrPath)
				}
				req.PlanValue = resp.PlanValue
				replace = replace || resp.RequiresReplace
			}
			return replace
		}
		return run(changed), run(types.Int64Unknown())

	case schema.ListAttribute:
		state := types.ListValueMust(a.ElementType, []attr.Value{elementValue(t, attrPath, a.ElementType, "a")})
		changed := types.ListValueMust(a.ElementType, []attr.Value{elementValue(t, attrPath, a.ElementType, "b")})
		run := func(planValue types.List) bool {
			req := planmodifier.ListRequest{
				Path: path.Root(attrPath), State: updateState, Plan: updatePlan,
				StateValue: state, PlanValue: planValue, ConfigValue: types.ListNull(a.ElementType),
			}
			replace := false
			for _, m := range a.PlanModifiers {
				resp := &planmodifier.ListResponse{PlanValue: req.PlanValue}
				m.PlanModifyList(context.Background(), req, resp)
				if resp.Diagnostics.HasError() {
					t.Fatalf("%s: plan modifier errored under the synthetic replay — it likely reads sibling attributes this walk does not populate; extend the replay before trusting the ordering verdict", attrPath)
				}
				req.PlanValue = resp.PlanValue
				replace = replace || resp.RequiresReplace
			}
			return replace
		}
		return run(changed), run(types.ListUnknown(a.ElementType))

	case schema.SetAttribute:
		state := types.SetValueMust(a.ElementType, []attr.Value{elementValue(t, attrPath, a.ElementType, "a")})
		changed := types.SetValueMust(a.ElementType, []attr.Value{elementValue(t, attrPath, a.ElementType, "b")})
		run := func(planValue types.Set) bool {
			req := planmodifier.SetRequest{
				Path: path.Root(attrPath), State: updateState, Plan: updatePlan,
				StateValue: state, PlanValue: planValue, ConfigValue: types.SetNull(a.ElementType),
			}
			replace := false
			for _, m := range a.PlanModifiers {
				resp := &planmodifier.SetResponse{PlanValue: req.PlanValue}
				m.PlanModifySet(context.Background(), req, resp)
				if resp.Diagnostics.HasError() {
					t.Fatalf("%s: plan modifier errored under the synthetic replay — it likely reads sibling attributes this walk does not populate; extend the replay before trusting the ordering verdict", attrPath)
				}
				req.PlanValue = resp.PlanValue
				replace = replace || resp.RequiresReplace
			}
			return replace
		}
		return run(changed), run(types.SetUnknown(a.ElementType))

	case schema.MapAttribute:
		state := types.MapValueMust(a.ElementType, map[string]attr.Value{"k": elementValue(t, attrPath, a.ElementType, "a")})
		changed := types.MapValueMust(a.ElementType, map[string]attr.Value{"k": elementValue(t, attrPath, a.ElementType, "b")})
		run := func(planValue types.Map) bool {
			req := planmodifier.MapRequest{
				Path: path.Root(attrPath), State: updateState, Plan: updatePlan,
				StateValue: state, PlanValue: planValue, ConfigValue: types.MapNull(a.ElementType),
			}
			replace := false
			for _, m := range a.PlanModifiers {
				resp := &planmodifier.MapResponse{PlanValue: req.PlanValue}
				m.PlanModifyMap(context.Background(), req, resp)
				if resp.Diagnostics.HasError() {
					t.Fatalf("%s: plan modifier errored under the synthetic replay — it likely reads sibling attributes this walk does not populate; extend the replay before trusting the ordering verdict", attrPath)
				}
				req.PlanValue = resp.PlanValue
				replace = replace || resp.RequiresReplace
			}
			return replace
		}
		return run(changed), run(types.MapUnknown(a.ElementType))

	case schema.SingleNestedAttribute:
		// Its children are walked separately; a modifier on the object itself is
		// replayed here.
		//
		// NOTE for whoever hits this next: this walk only reaches an attribute
		// that is Optional+COMPUTED, and it replays with a NULL ConfigValue
		// (the "practitioner omitted it" case). A conditional RequiresReplaceIf
		// whose predicate reads the CONFIG therefore cannot be exercised from
		// here at all — `restore_from` is checked by TestScopeDeclarations
		// instead, which replays with the config SET. Extending this arm means
		// giving it a non-null-config pass too, or it will report "checked"
		// while checking nothing.
		if len(a.PlanModifiers) == 0 {
			return false, false
		}
		objType, ok := objectTypeOf(a.GetType())
		if !ok {
			t.Fatalf("%s: object-level modifiers on a custom object type %T are not replayed — extend replayModifiers", attrPath, a.GetType())
		}
		state, changed := scopeObjectValue(t, attrPath, objType, "a"), scopeObjectValue(t, attrPath, objType, "b")
		run := func(planValue types.Object) bool {
			req := planmodifier.ObjectRequest{
				Path: path.Root(attrPath), State: updateState, Plan: updatePlan,
				StateValue: state, PlanValue: planValue, ConfigValue: types.ObjectNull(objType.AttrTypes),
			}
			replace := false
			for _, m := range a.PlanModifiers {
				resp := &planmodifier.ObjectResponse{PlanValue: req.PlanValue}
				m.PlanModifyObject(context.Background(), req, resp)
				if resp.Diagnostics.HasError() {
					t.Fatalf("%s: plan modifier errored under the synthetic replay: %v", attrPath, resp.Diagnostics)
				}
				req.PlanValue = resp.PlanValue
				replace = replace || resp.RequiresReplace
			}
			return replace
		}
		return run(changed), run(types.ObjectUnknown(objType.AttrTypes))

	default:
		t.Fatalf("%s: unsupported attribute type %T — extend replayModifiers", attrPath, a)
		return false, false
	}
}

func elementValue(t *testing.T, attrPath string, elemType attr.Type, seed string) attr.Value {
	t.Helper()
	if elemType != types.StringType {
		t.Fatalf("%s: unsupported collection element type %s — extend elementValue", attrPath, elemType)
	}
	return types.StringValue("planmodifier-" + seed)
}

// Both RequiresReplace and UseStateForUnknown no-op when the raw state (create)
// or the raw plan (destroy) is null, so the replay only needs them non-null to
// count as an update. Neither modifier reads their contents.
var (
	nonNullRaw  = tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}, map[string]tftypes.Value{})
	updateState = tfsdk.State{Raw: nonNullRaw}
	updatePlan  = tfsdk.Plan{Raw: nonNullRaw}
)
