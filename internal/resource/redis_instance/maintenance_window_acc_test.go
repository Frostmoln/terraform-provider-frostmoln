package redis_instance_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/acctest"
)

// maintenance_window and image_version run by real Terraform against a scripted cache
// API, so what is asserted is the plan Terraform really makes and the bodies it really
// sends. The window code is shared by every managed offer (internal/maintwindow); this
// resource stands in for them. TF_ACC-gated but needs no Frostmoln:
//
//	TF_ACC=1 go test ./internal/resource/redis_instance/ -run TestAccMaintenanceWindowPlans

const cacheBase = "/v1/tenants/t-1/caches"

var defaultWindow = map[string]any{
	"mode": "nightly", "weekday": nil, "startTime": "02:00", "durationHours": 1, "timeZone": "Europe/Stockholm",
}

type cacheAPI struct {
	mu     sync.Mutex
	inst   map[string]any
	refuse bool
	bodies []string // every POST and PUT to the instance
}

func (a *cacheAPI) set(key string, v any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.inst[key] = v
}

func (a *cacheAPI) takeBodies() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	b := a.bodies
	a.bodies = nil
	return b
}

// fillWindow is the server's half of a window write: a whole replace, with the
// defaults the API documents (nightly lasts 1 hour, the zone is Europe/Stockholm).
func fillWindow(raw json.RawMessage) map[string]any {
	var w map[string]any
	_ = json.Unmarshal(raw, &w)
	for _, k := range []string{"weekday", "startTime", "durationHours", "timeZone"} {
		if _, ok := w[k]; !ok {
			w[k] = nil
		}
	}
	if w["mode"] != "immediate" && w["timeZone"] == nil {
		w["timeZone"] = "Europe/Stockholm"
	}
	if w["mode"] == "nightly" && w["durationHours"] == nil {
		w["durationHours"] = 1
	}
	return w
}

func (a *cacheAPI) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		write := func(code int, v any) {
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(v)
		}
		var body map[string]json.RawMessage
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := json.Marshal(body)
			a.bodies = append(a.bodies, string(raw))
			if v, sent := body["maintenanceWindow"]; sent {
				if string(v) == "null" {
					write(http.StatusBadRequest, map[string]string{"code": "VALIDATION_ERROR", "message": "maintenanceWindow: null"})
					return
				}
				if a.refuse {
					write(http.StatusForbidden, map[string]any{
						"code": "insufficient_permission", "message": "not permitted",
						"required_permission": "cache:caches:update-maintenance-window",
					})
					return
				}
			}
		}
		apply := func() {
			if v, ok := body["maintenanceWindow"]; ok {
				a.inst["maintenanceWindow"] = fillWindow(v)
			}
			if v, ok := body["name"]; ok {
				var next string
				_ = json.Unmarshal(v, &next)
				a.inst["name"] = next
			}
		}
		switch p := r.URL.Path; {
		case p == "/v1/me":
			write(http.StatusOK, map[string]any{"id": "u-1", "tenantId": "t-1"})
		case r.Method == http.MethodPost && p == cacheBase:
			a.inst["maintenanceWindow"] = defaultWindow
			apply()
			write(http.StatusCreated, a.inst)
		case r.Method == http.MethodPut && p == cacheBase+"/c-1":
			apply()
			write(http.StatusOK, a.inst)
		case r.Method == http.MethodGet && p == cacheBase+"/c-1":
			if a.inst["status"] == "deleted" {
				write(http.StatusNotFound, map[string]string{"code": "NOT_FOUND", "message": "gone"})
				return
			}
			write(http.StatusOK, a.inst)
		case r.Method == http.MethodDelete && p == cacheBase+"/c-1":
			a.inst["status"] = "deleted"
			w.WriteHeader(http.StatusNoContent)
		default:
			write(http.StatusNotFound, map[string]string{"code": "NOT_FOUND", "message": r.Method + " " + p})
		}
	})
}

func cacheConfig(name, window string) string {
	return fmt.Sprintf(`
resource "frostmoln_redis_instance" "c" {
  name             = %q
  version          = "7.2"
  flavor_id        = "cache.mo1.small"
  vpc_id           = "vpc-1"
  subnet_id        = "sn-1"
  persistence_mode = "rdb"
  eviction_policy  = "allkeys-lru"
  %s
}
`, name, window)
}

func TestAccMaintenanceWindowPlans(t *testing.T) {
	api := &cacheAPI{inst: map[string]any{
		"id": "c-1", "name": "c", "typeVersion": "7.2", "flavorId": "cache.mo1.small", "storageGb": 10,
		"vpcId": "vpc-1", "subnetId": "sn-1", "persistenceMode": "rdb", "evictionPolicy": "allkeys-lru",
		"status": "running", "privateIp": "10.0.0.5", "port": 6379, "createdAt": "2026-12-01T00:00:00Z",
		"requireTls": false, "tlsEnabled": false, "tags": map[string]string{},
		"backupEnabled": true, "backupSchedule": "0 2 * * *", "backupRetentionDays": 7, "imageVersion": "2026.11.1",
	}}
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	t.Setenv("FROSTMOLN_API_ENDPOINT", srv.URL)
	t.Setenv("FROSTMOLN_API_KEY", "acc-test-key") // pragma: allowlist secret

	const addr = "frostmoln_redis_instance.c"
	noop := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionNoop)}}
	update := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)}}
	// Each step's writes: how many, and how many of them carried ONLY the window.
	wrote := func(wantBodies, wantWindowOnly int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			bodies := api.takeBodies()
			if len(bodies) != wantBodies {
				return fmt.Errorf("writes = %d, want %d: %v", len(bodies), wantBodies, bodies)
			}
			only := 0
			for _, b := range bodies {
				var m map[string]json.RawMessage
				_ = json.Unmarshal([]byte(b), &m)
				if _, ok := m["maintenanceWindow"]; ok {
					if len(m) != 1 {
						return fmt.Errorf("the window rode a write with other fields: %s", b)
					}
					only++
				}
			}
			if only != wantWindowOnly {
				return fmt.Errorf("window-only writes = %d, want %d: %v", only, wantWindowOnly, bodies)
			}
			return nil
		}
	}

	weekly := `maintenance_window = {
    mode           = "weekly"
    weekday        = "sun"
    start_time     = "03:00"
    duration_hours = 4
    time_zone      = "Europe/Oslo"
  }`
	nightlyAt := func(start string) string {
		return fmt.Sprintf(`maintenance_window = {
    mode       = "nightly"
    start_time = %q
  }`, start)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create without the block: the create carries no window, the default lands in
			// state, and image_version is read.
			{
				Config: cacheConfig("c", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					func(*terraform.State) error {
						bodies := api.takeBodies()
						if len(bodies) != 1 || strings.Contains(bodies[0], "maintenanceWindow") {
							return fmt.Errorf("create bodies %v: want one, without maintenanceWindow", bodies)
						}
						return nil
					},
					resource.TestCheckResourceAttr(addr, "maintenance_window.mode", "nightly"),
					resource.TestCheckResourceAttr(addr, "maintenance_window.start_time", "02:00"),
					resource.TestCheckResourceAttr(addr, "maintenance_window.duration_hours", "1"),
					resource.TestCheckResourceAttr(addr, "maintenance_window.time_zone", "Europe/Stockholm"),
					resource.TestCheckNoResourceAttr(addr, "maintenance_window.weekday"),
					resource.TestCheckResourceAttr(addr, "image_version", "2026.11.1"),
				),
			},
			// No perpetual diff.
			{Config: cacheConfig("c", ""), PlanOnly: true},
			// An unrelated update with the block unset does not send it, and the plan shows
			// the stored window, not "known after apply".
			{
				Config: cacheConfig("c2", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(addr, tfjsonpath.New("maintenance_window").AtMapKey("start_time"), knownvalue.StringExact("02:00")),
					plancheck.ExpectKnownValue(addr, tfjsonpath.New("image_version"), knownvalue.StringExact("2026.11.1")),
				}},
				Check: wrote(1, 0),
			},
			// Restating the stored window plans nothing.
			{Config: cacheConfig("c2", nightlyAt("02:00")), ConfigPlanChecks: noop, Check: wrote(0, 0)},
			// A real change sends the window, alone.
			{
				Config: cacheConfig("c2", weekly), ConfigPlanChecks: update,
				Check: resource.ComposeAggregateTestCheckFunc(
					wrote(1, 1),
					resource.TestCheckResourceAttr(addr, "maintenance_window.weekday", "sun"),
					resource.TestCheckResourceAttr(addr, "maintenance_window.duration_hours", "4"),
				),
			},
			{Config: cacheConfig("c2", weekly), PlanOnly: true},
			// Back to nightly without naming the zone: the stored zone is kept, the duration
			// is the server's 1 hour, and the weekday is dropped. No diff afterwards.
			{
				Config: cacheConfig("c2", nightlyAt("01:00")), ConfigPlanChecks: update,
				Check: resource.ComposeAggregateTestCheckFunc(
					wrote(1, 1),
					resource.TestCheckResourceAttr(addr, "maintenance_window.time_zone", "Europe/Oslo"),
					resource.TestCheckResourceAttr(addr, "maintenance_window.duration_hours", "1"),
					resource.TestCheckNoResourceAttr(addr, "maintenance_window.weekday"),
				),
			},
			{Config: cacheConfig("c2", nightlyAt("01:00")), PlanOnly: true},
			// Immediate.
			{
				Config: cacheConfig("c2", `maintenance_window = { mode = "immediate" }`), ConfigPlanChecks: update,
				Check: resource.ComposeAggregateTestCheckFunc(
					wrote(1, 1),
					resource.TestCheckNoResourceAttr(addr, "maintenance_window.start_time"),
				),
			},
			{Config: cacheConfig("c2", `maintenance_window = { mode = "immediate" }`), PlanOnly: true},
			// Removing the block keeps the stored window, with no change.
			{Config: cacheConfig("c2", ""), ConfigPlanChecks: noop, Check: wrote(0, 0)},
			// Changed out of band with the block unset: no diff, state follows. The image
			// moving under the platform's update is not a diff either.
			{
				PreConfig: func() {
					api.set("maintenanceWindow", map[string]any{"mode": "weekly", "weekday": "sat", "startTime": "06:00", "durationHours": 7, "timeZone": "Europe/Oslo"})
					api.set("imageVersion", "2026.12.1")
				},
				Config: cacheConfig("c2", ""), ConfigPlanChecks: noop,
				Check: resource.ComposeAggregateTestCheckFunc(
					wrote(0, 0),
					resource.TestCheckResourceAttr(addr, "maintenance_window.weekday", "sat"),
					resource.TestCheckResourceAttr(addr, "image_version", "2026.12.1"),
				),
			},
			// Changed out of band with the block set: a change is planned and sent.
			{Config: cacheConfig("c2", weekly), ConfigPlanChecks: update, Check: wrote(1, 1)},
			// Import reads both.
			{ResourceName: addr, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"tags", "tags_all"}},
			// A caller without the window operation: a rename still works (the window is
			// not sent), a window change gets a readable refusal.
			{
				PreConfig: func() {
					api.mu.Lock()
					defer api.mu.Unlock()
					api.refuse = true
					api.bodies = nil
				},
				Config: cacheConfig("c3", weekly), ConfigPlanChecks: update, Check: wrote(1, 0),
			},
			{Config: cacheConfig("c3", nightlyAt("04:00")), ExpectError: regexp.MustCompile(`Not Allowed To Set The Maintenance Window`)},
			// Invalid blocks stop at the plan.
			{Config: cacheConfig("c3", `maintenance_window = { start_time = "02:00" }`), ExpectError: regexp.MustCompile(`Missing Maintenance Window Mode`)},
			{Config: cacheConfig("c3", `maintenance_window = { mode = "weekly", start_time = "02:00" }`), ExpectError: regexp.MustCompile(`Missing weekday`)},
			{Config: cacheConfig("c3", `maintenance_window = { mode = "nightly", start_time = "2am" }`), ExpectError: regexp.MustCompile(`HH:MM`)},
			{Config: cacheConfig("c3", `maintenance_window = { mode = "immediate", start_time = "02:00" }`), ExpectError: regexp.MustCompile(`Not Used By An Immediate Window`)},
			// The post-test destroy runs on the last configuration, so it must be valid.
			{Config: cacheConfig("c3", weekly), PlanOnly: true},
		},
	})
}

// A create with the block sends it in the create, and the plan's known values hold.
func TestAccMaintenanceWindowOnCreate(t *testing.T) {
	api := &cacheAPI{inst: map[string]any{
		"id": "c-1", "name": "c", "typeVersion": "7.2", "flavorId": "cache.mo1.small", "storageGb": 10,
		"vpcId": "vpc-1", "subnetId": "sn-1", "persistenceMode": "rdb", "evictionPolicy": "allkeys-lru",
		"status": "running", "privateIp": "10.0.0.5", "port": 6379, "createdAt": "2026-12-01T00:00:00Z",
		"requireTls": false, "tlsEnabled": false, "tags": map[string]string{},
		"backupEnabled": true, "backupSchedule": "0 2 * * *", "backupRetentionDays": 7,
	}}
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	t.Setenv("FROSTMOLN_API_ENDPOINT", srv.URL)
	t.Setenv("FROSTMOLN_API_KEY", "acc-test-key") // pragma: allowlist secret

	const addr = "frostmoln_redis_instance.c"
	cfg := cacheConfig("c", `maintenance_window = {
    mode           = "weekly"
    weekday        = "mon"
    start_time     = "22:00"
    duration_hours = 6
  }`)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					func(*terraform.State) error {
						bodies := api.takeBodies()
						if len(bodies) != 1 || !strings.Contains(bodies[0], `"maintenanceWindow"`) {
							return fmt.Errorf("create bodies %v: want one, with maintenanceWindow", bodies)
						}
						return nil
					},
					resource.TestCheckResourceAttr(addr, "maintenance_window.weekday", "mon"),
					resource.TestCheckResourceAttr(addr, "maintenance_window.time_zone", "Europe/Stockholm"),
					// The API reported no image version: null, not "".
					resource.TestCheckNoResourceAttr(addr, "image_version"),
				),
			},
			{Config: cfg, PlanOnly: true},
		},
	})
}
