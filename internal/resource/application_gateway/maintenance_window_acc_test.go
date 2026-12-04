package application_gateway_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/acctest"
)

// maintenance_window, image_version and the delete of a gateway that is being updated
// to a newer platform image, run by real Terraform against a scripted
// Application Gateway API. TF_ACC-gated but needs no Frostmoln:
//
//	TF_ACC=1 go test ./internal/resource/application_gateway/ -run TestAccApplicationGatewayMaintenanceWindow

const gwBase = "/v1/tenants/t-1/application-gateways"

type gwWindowAPI struct {
	mu            sync.Mutex
	gw            map[string]any
	writes        []string // "METHOD body" of every POST and PATCH
	updatingFor   int      // DELETEs answered 409 GATEWAY_UPDATING before one is accepted
	deleteAttempt int
}

func (a *gwWindowAPI) takeWrites() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := a.writes
	a.writes = nil
	return w
}

func (a *gwWindowAPI) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		write := func(code int, v any) {
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(v)
		}
		var body map[string]json.RawMessage
		if r.Method == http.MethodPost || r.Method == http.MethodPatch {
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := json.Marshal(body)
			a.writes = append(a.writes, r.Method+" "+string(raw))
		}
		switch p := r.URL.Path; {
		case p == "/v1/me":
			write(http.StatusOK, map[string]any{"id": "u-1", "tenantId": "t-1"})
		case r.Method == http.MethodPost && p == gwBase:
			write(http.StatusAccepted, map[string]any{"gateway": a.gw})
		case r.Method == http.MethodPatch && p == gwBase+"/gw-1":
			if v, ok := body["maintenanceWindow"]; ok {
				var next map[string]any
				_ = json.Unmarshal(v, &next)
				a.gw["maintenanceWindow"] = next
			}
			write(http.StatusOK, a.gw)
		case r.Method == http.MethodGet && p == gwBase+"/gw-1":
			if a.gw["status"] == "deleted" {
				write(http.StatusNotFound, map[string]string{"code": "NOT_FOUND", "message": "gone"})
				return
			}
			write(http.StatusOK, a.gw)
		case r.Method == http.MethodDelete && p == gwBase+"/gw-1":
			a.deleteAttempt++
			if a.deleteAttempt <= a.updatingFor {
				write(http.StatusConflict, map[string]string{"code": "GATEWAY_UPDATING", "message": "the gateway is being updated"})
				return
			}
			a.gw["status"] = "deleted"
			w.WriteHeader(http.StatusNoContent)
		default:
			write(http.StatusNotFound, map[string]string{"code": "NOT_FOUND", "message": r.Method + " " + p})
		}
	})
}

func gwWindowConfig(window string) string {
	return fmt.Sprintf(`
resource "frostmoln_application_gateway" "gw" {
  name      = "gw"
  flavor_id = "appgw.small"
  vpc_id    = "vpc-1"
  subnet_id = "sn-1"
  %s
}
`, window)
}

func TestAccApplicationGatewayMaintenanceWindow(t *testing.T) {
	api := &gwWindowAPI{
		updatingFor: 1,
		gw: map[string]any{
			"id": "gw-1", "name": "gw", "tenantId": "t-1", "status": "running", "flavorId": "appgw.small",
			"version": "1", "vpcId": "vpc-1", "subnetId": "sn-1", "privateIp": "10.0.0.7", "vpcCidr": "10.0.0.0/16",
			"publicIpMode": "allocated", "publicIp": "192.0.2.10", "configGeneration": 0, "configStatus": "pending",
			"createdAt": "2026-12-01T00:00:00Z", "tags": map[string]string{}, "imageVersion": "2026.11.1",
			"maintenanceWindow": map[string]any{"mode": "nightly", "weekday": nil, "startTime": "02:00", "durationHours": 1, "timeZone": "Europe/Stockholm"},
		},
	}
	srv := httptest.NewServer(api.handler())
	t.Cleanup(srv.Close)
	t.Setenv("FROSTMOLN_API_ENDPOINT", srv.URL)
	t.Setenv("FROSTMOLN_API_KEY", "acc-test-key") // pragma: allowlist secret

	const addr = "frostmoln_application_gateway.gw"
	immediate := `maintenance_window = { mode = "immediate" }`
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.TestAccProtoV6ProviderFactories,
		// The destroy met one 409 GATEWAY_UPDATING and retried instead of failing.
		CheckDestroy: func(*terraform.State) error {
			api.mu.Lock()
			defer api.mu.Unlock()
			if api.deleteAttempt != 2 {
				return fmt.Errorf("DELETE attempts = %d, want 2 (one 409 GATEWAY_UPDATING, then accepted)", api.deleteAttempt)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: gwWindowConfig(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "maintenance_window.mode", "nightly"),
					resource.TestCheckResourceAttr(addr, "image_version", "2026.11.1"),
				),
			},
			{Config: gwWindowConfig(""), PlanOnly: true},
			{
				Config: gwWindowConfig(immediate),
				Check: resource.ComposeAggregateTestCheckFunc(
					func(*terraform.State) error {
						writes := api.takeWrites()
						want := `PATCH {"maintenanceWindow":{"mode":"immediate","weekday":null,"startTime":null,"durationHours":null,"timeZone":null}}`
						if len(writes) != 2 || writes[1] != want {
							return fmt.Errorf("writes %v: want the create, then %s", writes, want)
						}
						return nil
					},
					resource.TestCheckResourceAttr(addr, "maintenance_window.mode", "immediate"),
				),
			},
			{Config: gwWindowConfig(immediate), PlanOnly: true},
		},
	})
}
