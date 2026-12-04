package load_balancer_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/acctest"
)

// maintenance_window on a load balancer, run by real Terraform against a scripted
// load-balancer API. The platform's create path carries no window, so a configured one
// is set by a PUT right after the create; an l4 load balancer has none. TF_ACC-gated
// but needs no Frostmoln:
//
//	TF_ACC=1 go test ./internal/resource/load_balancer/ -run TestAccLoadBalancerMaintenanceWindow

const lbBase = "/v1/tenants/t-1/load-balancers"

type lbWindowAPI struct {
	mu     sync.Mutex
	lb     map[string]any
	writes []string // "METHOD body" of every POST and PUT
	refuse bool     // refuse every window write with a 403
}

func (a *lbWindowAPI) takeWrites() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := a.writes
	a.writes = nil
	return w
}

func (a *lbWindowAPI) handler() http.Handler {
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
			a.writes = append(a.writes, r.Method+" "+string(raw))
		}
		switch p := r.URL.Path; {
		case p == "/v1/me":
			write(http.StatusOK, map[string]any{"id": "u-1", "tenantId": "t-1"})
		case r.Method == http.MethodPost && p == lbBase:
			if _, sent := body["maintenanceWindow"]; sent {
				write(http.StatusBadRequest, map[string]string{"code": "VALIDATION_ERROR", "message": "the create path takes no window"})
				return
			}
			var typ string
			_ = json.Unmarshal(body["type"], &typ)
			a.lb["type"] = typ
			if typ == "l7" {
				a.lb["maintenanceWindow"] = map[string]any{"mode": "nightly", "weekday": nil, "startTime": "02:00", "durationHours": 1, "timeZone": "Europe/Stockholm"}
			} else {
				delete(a.lb, "maintenanceWindow")
			}
			a.lb["status"] = "active"
			write(http.StatusCreated, a.lb)
		case r.Method == http.MethodPut && p == lbBase+"/lb-1":
			if v, sent := body["maintenanceWindow"]; sent {
				if a.refuse {
					write(http.StatusForbidden, map[string]any{"code": "insufficient_permission", "message": "not permitted",
						"required_permission": "network:load-balancers:update-maintenance-window"})
					return
				}
				if a.lb["type"] == "l4" {
					write(http.StatusBadRequest, map[string]string{"code": "LB_L4_MAINTENANCE_WINDOW_UNSUPPORTED", "message": "l4"})
					return
				}
				var next map[string]any
				_ = json.Unmarshal(v, &next)
				if next["timeZone"] == nil {
					next["timeZone"] = "Europe/Stockholm"
				}
				a.lb["maintenanceWindow"] = next
			}
			write(http.StatusOK, a.lb)
		case r.Method == http.MethodGet && p == lbBase+"/lb-1":
			if a.lb["status"] == "deleted" {
				write(http.StatusNotFound, map[string]string{"code": "NOT_FOUND", "message": "gone"})
				return
			}
			write(http.StatusOK, a.lb)
		case r.Method == http.MethodDelete && p == lbBase+"/lb-1":
			a.lb["status"] = "deleted"
			w.WriteHeader(http.StatusNoContent)
		default:
			write(http.StatusNotFound, map[string]string{"code": "NOT_FOUND", "message": r.Method + " " + p})
		}
	})
}

func newLBWindowAPI(t *testing.T) *lbWindowAPI {
	t.Helper()
	api := &lbWindowAPI{lb: map[string]any{
		"id": "lb-1", "name": "lb", "vpcId": "vpc-1", "subnetId": "sn-1", "scheme": "internal",
		"vipAddress": "10.0.0.9", "vipPortId": "port-1", "provisioningStatus": "ACTIVE",
		"operatingStatus": "ONLINE", "createdAt": "2026-12-01T00:00:00Z", "tags": map[string]string{},
	}}
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	t.Setenv("FROSTMOLN_API_ENDPOINT", srv.URL)
	t.Setenv("FROSTMOLN_API_KEY", "acc-test-key") // pragma: allowlist secret
	return api
}

func lbWindowConfig(typ, window string) string {
	return fmt.Sprintf(`
resource "frostmoln_load_balancer" "lb" {
  name      = "lb"
  vpc_id    = "vpc-1"
  subnet_id = "sn-1"
  type      = %q
  %s
}
`, typ, window)
}

const lbWeekly = `maintenance_window = {
    mode           = "weekly"
    weekday        = "tue"
    start_time     = "23:00"
    duration_hours = 3
  }`

func TestAccLoadBalancerMaintenanceWindowL7(t *testing.T) {
	api := newLBWindowAPI(t)
	const addr = "frostmoln_load_balancer.lb"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: lbWindowConfig("l7", lbWeekly),
				Check: resource.ComposeAggregateTestCheckFunc(
					func(*terraform.State) error {
						writes := api.takeWrites()
						if len(writes) != 2 || writes[1][:4] != "PUT " {
							return fmt.Errorf("writes %v: want the create, then the window PUT", writes)
						}
						var put map[string]json.RawMessage
						if err := json.Unmarshal([]byte(writes[1][4:]), &put); err != nil || len(put) != 1 || put["maintenanceWindow"] == nil {
							return fmt.Errorf("the PUT %s is not window-only", writes[1])
						}
						return nil
					},
					resource.TestCheckResourceAttr(addr, "maintenance_window.weekday", "tue"),
					resource.TestCheckResourceAttr(addr, "maintenance_window.time_zone", "Europe/Stockholm"),
				),
			},
			{Config: lbWindowConfig("l7", lbWeekly), PlanOnly: true},
			// Removing the block keeps the window.
			{Config: lbWindowConfig("l7", ""), PlanOnly: true},
		},
	})
}

func TestAccLoadBalancerMaintenanceWindowL4(t *testing.T) {
	_ = newLBWindowAPI(t)
	const addr = "frostmoln_load_balancer.lb"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: lbWindowConfig("l4", lbWeekly), ExpectError: regexp.MustCompile(`An l4 Load Balancer Has No Maintenance Window`)},
			{
				Config: lbWindowConfig("l4", ""),
				Check:  resource.TestCheckNoResourceAttr(addr, "maintenance_window.mode"),
			},
			{Config: lbWindowConfig("l4", ""), PlanOnly: true},
		},
	})
}

// A refused window write after the create must not taint the load balancer: the next
// apply would destroy it (new addresses) to retry a window. The create succeeds with a
// warning, and the plan after the refresh shows the window change again.
func TestAccLoadBalancerMaintenanceWindowRefusedAfterCreate(t *testing.T) {
	api := newLBWindowAPI(t)
	api.refuse = true
	const addr = "frostmoln_load_balancer.lb"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:             lbWindowConfig("l7", lbWeekly),
				ExpectNonEmptyPlan: true,
				Check: func(s *terraform.State) error {
					rs := s.RootModule().Resources[addr]
					if rs == nil || rs.Primary == nil || rs.Primary.ID != "lb-1" {
						return fmt.Errorf("the load balancer is not in state")
					}
					if rs.Primary.Tainted {
						return fmt.Errorf("the load balancer is tainted")
					}
					return nil
				},
			},
			// The post-test destroy runs on the last configuration; drop the block so it
			// plans cleanly with the window still refused.
			{Config: lbWindowConfig("l7", ""), PlanOnly: true},
		},
	})
}
