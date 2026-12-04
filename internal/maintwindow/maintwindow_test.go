package maintwindow

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
)

func strp(s string) *string { return &s }
func intp(i int64) *int64   { return &i }

func obj(mode string, weekday, start attr.Value, hours attr.Value, tz attr.Value) types.Object {
	return types.ObjectValueMust(AttrTypes, map[string]attr.Value{
		"mode": types.StringValue(mode), "weekday": weekday, "start_time": start,
		"duration_hours": hours, "time_zone": tz,
	})
}

var (
	sNull = types.StringNull()
	iNull = types.Int64Null()
	sUnk  = types.StringUnknown()
	iUnk  = types.Int64Unknown()
	s     = types.StringValue
	i     = types.Int64Value
)

func storedNightly() types.Object {
	return obj("nightly", sNull, s("02:00"), i(1), s("Europe/Stockholm"))
}

func storedWeekly() types.Object {
	return obj("weekly", s("sun"), s("03:00"), i(4), s("Europe/Oslo"))
}

func TestFromAPIToAPIRoundTrip(t *testing.T) {
	w := &Window{Mode: "weekly", Weekday: strp("sun"), StartTime: strp("03:00"), DurationHours: intp(4), TimeZone: strp("Europe/Oslo")}
	v := FromAPI(w)
	if !v.Object().Equal(storedWeekly()) {
		t.Fatalf("FromAPI = %v", v)
	}
	back := ToAPI(v.Object())
	b1, _ := json.Marshal(w)
	b2, _ := json.Marshal(back)
	if string(b1) != string(b2) {
		t.Fatalf("round trip: %s != %s", b2, b1)
	}
	if !FromAPI(nil).IsNull() {
		t.Fatal("FromAPI(nil) must be null")
	}
}

// The request carries every key, null where the mode does not use it: the API accepts
// null, and an omitted key would be the same thing said less clearly.
func TestToAPISendsNullForUnusedAndUnknownKeys(t *testing.T) {
	got, _ := json.Marshal(ToAPI(obj("nightly", sNull, s("01:00"), iUnk, sUnk)))
	want := `{"mode":"nightly","weekday":null,"startTime":"01:00","durationHours":null,"timeZone":null}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// The zero Value (a model built as a struct literal) is a typed null.
func TestZeroValueIsTypedNull(t *testing.T) {
	var v Value
	if !v.IsNull() {
		t.Fatal("zero value is not null")
	}
	tv, err := v.ToTerraformValue(context.Background())
	if err != nil || !tv.IsNull() || !tv.Type().Equal(TerraformType()) {
		t.Fatalf("zero value encodes as %v (%v)", tv, err)
	}
	if !v.Equal(NullValue()) {
		t.Fatal("zero value must equal the typed null")
	}
}

func TestToSendOnlyWhenThePlanMovesTheWindow(t *testing.T) {
	stored := Of(storedNightly())
	if ToSend(stored, stored) != nil {
		t.Fatal("an unchanged window was sent")
	}
	if ToSend(Of(types.ObjectUnknown(AttrTypes)), stored) != nil {
		t.Fatal("an unknown window was sent")
	}
	if ToSend(NullValue(), stored) != nil {
		t.Fatal("a null window was sent (maintenanceWindow: null is a 400)")
	}
	if w := ToSend(Of(storedWeekly()), stored); w == nil || w.Mode != "weekly" {
		t.Fatalf("a changed window was not sent: %+v", w)
	}
}

func TestSettleKeepsKnownPlannedChildren(t *testing.T) {
	planned := Of(obj("nightly", sNull, s("01:00"), iUnk, sUnk))
	read := Of(obj("nightly", sNull, s("01:00"), i(1), s("Europe/Stockholm")))
	got := Settle(planned, read).Object()
	if !got.Equal(read.Object()) {
		t.Fatalf("Settle = %v", got)
	}
	// A known planned value stays even when the read differs (the next refresh shows it).
	planned = Of(obj("nightly", sNull, s("01:00"), i(1), s("Europe/Oslo")))
	if got := Settle(planned, read); !got.Equal(planned) {
		t.Fatalf("Settle overrode a known planned value: %v", got)
	}
	if got := Settle(Of(types.ObjectUnknown(AttrTypes)), read); !got.Equal(read) {
		t.Fatalf("Settle of an unknown plan = %v", got)
	}
}

func TestMatches(t *testing.T) {
	read := Of(storedNightly())
	if !Matches(Of(obj("nightly", sNull, s("02:00"), iUnk, sUnk)), read) {
		t.Fatal("unknown children must not count as a mismatch")
	}
	if Matches(Of(obj("nightly", sNull, s("04:00"), iUnk, sUnk)), read) {
		t.Fatal("a different start must be a mismatch")
	}
	if !Matches(Of(types.ObjectUnknown(AttrTypes)), read) || !Matches(NullValue(), read) {
		t.Fatal("an unset plan always matches")
	}
}

func runPlan(t *testing.T, cfg, state types.Object) types.Object {
	t.Helper()
	req := planmodifier.ObjectRequest{Path: path.Root(Attribute), ConfigValue: cfg, StateValue: state, PlanValue: types.ObjectUnknown(AttrTypes)}
	resp := &planmodifier.ObjectResponse{PlanValue: req.PlanValue}
	planModifier{}.PlanModifyObject(context.Background(), req, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("plan modifier: %v", resp.Diagnostics)
	}
	return resp.PlanValue
}

func TestPlanModifier(t *testing.T) {
	null := types.ObjectNull(AttrTypes)
	cases := []struct {
		name       string
		cfg, state types.Object
		want       types.Object
	}{
		{"unset keeps the stored window", null, storedWeekly(), storedWeekly()},
		{"unset on create stays unknown", null, null, types.ObjectUnknown(AttrTypes)},
		{"configured as stored plans no change", storedNightly(), storedNightly(), storedNightly()},
		{"nightly omitting zone and duration keeps the stored ones",
			obj("nightly", sNull, s("01:00"), iNull, sNull), storedNightly(),
			obj("nightly", sNull, s("01:00"), i(1), s("Europe/Stockholm"))},
		{"weekly to nightly: zone kept, duration from the server",
			obj("nightly", sNull, s("01:00"), iNull, sNull), storedWeekly(),
			obj("nightly", sNull, s("01:00"), iUnk, s("Europe/Oslo"))},
		{"to immediate nulls the rest",
			obj("immediate", sNull, sNull, iNull, sNull), storedWeekly(),
			obj("immediate", sNull, sNull, iNull, sNull)},
		{"on create the zone is the server's",
			obj("weekly", s("mon"), s("22:00"), i(6), sNull), null,
			obj("weekly", s("mon"), s("22:00"), i(6), sUnk)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := runPlan(t, c.cfg, c.state); !got.Equal(c.want) {
				t.Fatalf("plan = %v, want %v", got, c.want)
			}
		})
	}
}

func TestShapeValidator(t *testing.T) {
	cases := []struct {
		name string
		cfg  types.Object
		want string
	}{
		{"nightly ok", obj("nightly", sNull, s("02:00"), iNull, sNull), ""},
		{"weekly ok", storedWeekly(), ""},
		{"immediate ok", obj("immediate", sNull, sNull, iNull, sNull), ""},
		{"mode missing", types.ObjectValueMust(AttrTypes, map[string]attr.Value{"mode": sNull, "weekday": sNull, "start_time": s("02:00"), "duration_hours": iNull, "time_zone": sNull}), "Missing Maintenance Window Mode"},
		{"immediate with start", obj("immediate", sNull, s("02:00"), iNull, sNull), "Not Used By An Immediate Window"},
		{"nightly without start", obj("nightly", sNull, sNull, iNull, sNull), "Missing Start Time"},
		{"nightly with weekday", obj("nightly", s("mon"), s("02:00"), iNull, sNull), "Not Used By A Nightly Window"},
		{"nightly longer than 1h", obj("nightly", sNull, s("02:00"), i(2), sNull), "A Nightly Window Lasts 1 Hour"},
		{"weekly without duration", obj("weekly", s("mon"), s("02:00"), iNull, sNull), "Missing duration_hours"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := &validator.ObjectResponse{}
			shapeValidator{}.ValidateObject(context.Background(), validator.ObjectRequest{Path: path.Root(Attribute), ConfigValue: c.cfg}, resp)
			got := ""
			if resp.Diagnostics.HasError() {
				got = resp.Diagnostics.Errors()[0].Summary()
			}
			if got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestApplySendsAWindowOnlyWrite(t *testing.T) {
	var method, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		b := new(strings.Builder)
		_, _ = io.Copy(b, r.Body)
		body = b.String()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := client.NewClient(srv.URL, "k") // pragma: allowlist secret
	var diags diag.Diagnostics
	if Apply(context.Background(), c, "/v1/x", true, Of(storedWeekly()), Of(storedNightly()), "thing", &diags) || diags.HasError() {
		t.Fatalf("Apply failed: %v", diags)
	}
	if method != http.MethodPatch {
		t.Fatalf("method %s", method)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &got); err != nil || len(got) != 1 || got["maintenanceWindow"] == nil {
		t.Fatalf("body %s is not window-only", body)
	}
	method = ""
	if Apply(context.Background(), c, "/v1/x", false, Of(storedNightly()), Of(storedNightly()), "thing", &diags); method != "" {
		t.Fatal("an unchanged window was written")
	}
}

func TestAddRefusalNamesTheOperation(t *testing.T) {
	err := &client.APIError{StatusCode: 403, Code: "insufficient_permission", Message: "denied",
		RequiredPermission: "cache:caches:update-maintenance-window"}
	var diags diag.Diagnostics
	if !AddRefusal(&diags, err, "Redis instance", UpdateRefused) {
		t.Fatal("refusal not recognised")
	}
	if d := diags.Errors()[0].Detail(); !strings.Contains(d, "cache:caches:update-maintenance-window") {
		t.Fatalf("detail does not name the operation: %s", d)
	}
	other := &client.APIError{StatusCode: 403, Code: "insufficient_permission", RequiredPermission: "cache:caches:update"}
	if AddRefusal(&diags, other, "Redis instance", UpdateRefused) {
		t.Fatal("another 403 was taken for the window's")
	}
}
