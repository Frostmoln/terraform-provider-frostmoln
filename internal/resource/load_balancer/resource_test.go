package load_balancer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

// TestTimeoutsDefaultsMatchTodaysConstants pins the defaults contract of the
// customer-tunable timeouts block: an absent block resolves to exactly the
// values this resource defaults to — 30m per verb since audit D5 (the
// platform's own lbActiveTimeout; 15m before), and the
// pollTimeout test-injection seam still shrinks every budget that does not
// carry an explicit override.
func TestTimeoutsDefaultsMatchTodaysConstants(t *testing.T) {
	r := &loadBalancerResource{}
	want := timeouts.Uniform(30 * time.Minute)
	if got := r.resolveBudgets(nil); got != want {
		t.Fatalf("an absent timeouts block must keep the 30m default (lbActiveTimeout); got %+v, want %+v", got, want)
	}

	r.pollTimeout = 250 * time.Millisecond
	wantInj := timeouts.Uniform(250 * time.Millisecond)
	if got := r.resolveBudgets(nil); got != wantInj {
		t.Fatalf("a shrunken pollTimeout must shrink the default budget; got %+v, want %+v", got, wantInj)
	}
}

func TestLoadBalancerModelFromAPI(t *testing.T) {
	lb := &apiLoadBalancer{
		ID:                 "lb-123",
		Name:               "test-lb",
		Description:        "A test LB",
		VPCID:              "vpc-1",
		SubnetID:           "subnet-1",
		VIPAddress:         "10.0.0.5",
		VIPPortID:          "port-1",
		Type:               "l7",
		Status:             "active",
		ProvisioningStatus: "ACTIVE",
		OperatingStatus:    "ONLINE",
		Tags:               map[string]string{"env": "test"},
		CreatedAt:          "2025-01-01T00:00:00Z",
		UpdatedAt:          "2025-01-02T00:00:00Z",
	}

	var model LoadBalancerModel
	var diags diag.Diagnostics
	model.fromAPI(context.Background(), lb, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	if model.ID.ValueString() != "lb-123" {
		t.Errorf("expected ID lb-123, got %s", model.ID.ValueString())
	}
	if model.Name.ValueString() != "test-lb" {
		t.Errorf("expected Name test-lb, got %s", model.Name.ValueString())
	}
	if model.VPCID.ValueString() != "vpc-1" {
		t.Errorf("expected VPCID vpc-1, got %s", model.VPCID.ValueString())
	}
	if model.Type.ValueString() != "l7" {
		t.Errorf("expected Type l7, got %s", model.Type.ValueString())
	}
	if model.VIPAddress.ValueString() != "10.0.0.5" {
		t.Errorf("expected VIPAddress 10.0.0.5, got %s", model.VIPAddress.ValueString())
	}
	if model.VIPPortID.ValueString() != "port-1" {
		t.Errorf("expected VIPPortID port-1, got %s", model.VIPPortID.ValueString())
	}
	if model.OperatingStatus.ValueString() != "ONLINE" {
		t.Errorf("expected OperatingStatus ONLINE, got %s", model.OperatingStatus.ValueString())
	}
	if model.UpdatedAt.ValueString() != "2025-01-02T00:00:00Z" {
		t.Errorf("expected UpdatedAt set, got %s", model.UpdatedAt.ValueString())
	}
}

func TestLoadBalancerModelToCreateRequest(t *testing.T) {
	ctx := context.Background()
	tags, _ := types.MapValueFrom(ctx, types.StringType, map[string]string{"env": "prod"})
	model := LoadBalancerModel{
		Name:        types.StringValue("my-lb"),
		VPCID:       types.StringValue("vpc-9"),
		SubnetID:    types.StringValue("subnet-9"),
		Description: types.StringValue("My LB"),
		Type:        types.StringValue("l4"),
		VIPAddress:  types.StringNull(),
		Tags:        tags,
		TagsAll:     types.MapNull(types.StringType),
	}

	// Assembled as Create assembles it: the builder, then the merged tags.
	var diags diag.Diagnostics
	req := model.toCreateRequest()
	req.Tags = tftags.ForCreate(ctx, tftags.Defaults{}, model.Tags, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if req.Name != "my-lb" || req.VPCID != "vpc-9" || req.SubnetID != "subnet-9" {
		t.Errorf("unexpected create request: %+v", req)
	}
	if req.Type != "l4" {
		t.Errorf("expected type l4, got %s", req.Type)
	}
	if req.Tags["env"] != "prod" {
		t.Errorf("expected tag env=prod, got %v", req.Tags)
	}
}

func getSchema(t *testing.T) resource.SchemaResponse {
	t.Helper()
	r := NewResource()
	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	return schemaResp
}

func newTestResource(c *client.Client) *loadBalancerResource {
	return &loadBalancerResource{
		client:       c,
		pollInterval: 5 * time.Millisecond,
		pollTimeout:  2 * time.Second,
	}
}

func planValue(t *testing.T, schemaResp resource.SchemaResponse, ctx context.Context) tftypes.Value {
	t.Helper()
	tfType := schemaResp.Schema.Type().TerraformType(ctx)
	return tftypes.NewValue(tfType, map[string]tftypes.Value{
		"id":                  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"name":                tftypes.NewValue(tftypes.String, "test-lb"),
		"vpc_id":              tftypes.NewValue(tftypes.String, "vpc-1"),
		"subnet_id":           tftypes.NewValue(tftypes.String, "subnet-1"),
		"description":         tftypes.NewValue(tftypes.String, nil),
		"vip_address":         tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"scheme":              tftypes.NewValue(tftypes.String, "internal"),
		"public_ip_id":        tftypes.NewValue(tftypes.String, nil),
		"public_ip_address":   tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"type":                tftypes.NewValue(tftypes.String, "l7"),
		"tags":                tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
		"tags_all":            tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
		"vip_port_id":         tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"status":              tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"provisioning_status": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"operating_status":    tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"created_at":          tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"updated_at":          tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"timeouts":            tftypes.NewValue(tfType.(tftypes.Object).AttributeTypes["timeouts"], nil),
		"maintenance_window":  tftypes.NewValue(tfType.(tftypes.Object).AttributeTypes["maintenance_window"], tftypes.UnknownValue),
	})
}

// schemeConfigValue builds a raw config value with the given scheme and
// public_ip_id (pass nil for an unset/null attribute) and every other
// attribute null, for exercising ValidateConfig.
func schemeConfigValue(t *testing.T, schemaResp resource.SchemaResponse, ctx context.Context, scheme, publicIPID interface{}) tftypes.Value {
	t.Helper()
	tfType := schemaResp.Schema.Type().TerraformType(ctx)
	return tftypes.NewValue(tfType, map[string]tftypes.Value{
		"id":                  tftypes.NewValue(tftypes.String, nil),
		"name":                tftypes.NewValue(tftypes.String, "test-lb"),
		"vpc_id":              tftypes.NewValue(tftypes.String, "vpc-1"),
		"subnet_id":           tftypes.NewValue(tftypes.String, "subnet-1"),
		"description":         tftypes.NewValue(tftypes.String, nil),
		"vip_address":         tftypes.NewValue(tftypes.String, nil),
		"scheme":              tftypes.NewValue(tftypes.String, scheme),
		"public_ip_id":        tftypes.NewValue(tftypes.String, publicIPID),
		"public_ip_address":   tftypes.NewValue(tftypes.String, nil),
		"type":                tftypes.NewValue(tftypes.String, nil),
		"tags":                tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
		"tags_all":            tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
		"vip_port_id":         tftypes.NewValue(tftypes.String, nil),
		"status":              tftypes.NewValue(tftypes.String, nil),
		"provisioning_status": tftypes.NewValue(tftypes.String, nil),
		"operating_status":    tftypes.NewValue(tftypes.String, nil),
		"created_at":          tftypes.NewValue(tftypes.String, nil),
		"updated_at":          tftypes.NewValue(tftypes.String, nil),
		"timeouts":            tftypes.NewValue(tfType.(tftypes.Object).AttributeTypes["timeouts"], nil),
		"maintenance_window":  tftypes.NewValue(tfType.(tftypes.Object).AttributeTypes["maintenance_window"], nil),
	})
}

func TestLoadBalancerValidateConfig(t *testing.T) {
	ctx := context.Background()
	schemaResp := getSchema(t)
	r := newTestResource(nil)

	tests := []struct {
		name       string
		scheme     interface{}
		fip        interface{}
		wantErrors bool
	}{
		{"public with fip ok", "public", "fip-1", false},
		{"public without fip errors", "public", nil, true},
		{"internal with fip errors", "internal", "fip-1", true},
		{"internal without fip ok", "internal", nil, false},
		{"null scheme with fip errors (defaults internal)", nil, "fip-1", true},
		{"null scheme without fip ok", nil, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: schemeConfigValue(t, schemaResp, ctx, tt.scheme, tt.fip)}
			resp := &resource.ValidateConfigResponse{}
			r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: cfg}, resp)
			if tt.wantErrors && !resp.Diagnostics.HasError() {
				t.Errorf("expected a validation error, got none")
			}
			if !tt.wantErrors && resp.Diagnostics.HasError() {
				t.Errorf("expected no validation error, got: %v", resp.Diagnostics.Errors())
			}
		})
	}
}

// TestLoadBalancerCreateAsyncOperationPoll exercises the 202 -> operation-poll
// -> GET load-balancer create path.
func TestLoadBalancerCreateAsyncOperationPoll(t *testing.T) {
	opCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "u-1", "tenantId": "t-123"})

		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-123/load-balancers":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{
				OperationID:  "op-1",
				Status:       "pending",
				ResourceType: "load_balancer",
			})

		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/operations/op-1":
			opCalls++
			status := "running"
			if opCalls >= 2 {
				status = "completed"
			}
			_ = json.NewEncoder(w).Encode(client.Operation{
				OperationID:  "op-1",
				Status:       status,
				ResourceType: "load_balancer",
				ResourceID:   "lb-async-1",
			})

		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/load-balancers/lb-async-1":
			_ = json.NewEncoder(w).Encode(apiLoadBalancer{
				ID:                 "lb-async-1",
				Name:               "test-lb",
				VPCID:              "vpc-1",
				SubnetID:           "subnet-1",
				Type:               "l7",
				Status:             "active",
				ProvisioningStatus: "ACTIVE",
				OperatingStatus:    "ONLINE",
				VIPAddress:         "10.0.0.7",
				CreatedAt:          "2025-01-01T00:00:00Z",
			})

		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "NOT_FOUND", "message": "nf"})
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("configure failed: %v", err)
	}

	r := newTestResource(c)
	schemaResp := getSchema(t)
	ctx := context.Background()

	createReq := resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: schemaResp.Schema, Raw: planValue(t, schemaResp, ctx)},
	}
	var createResp resource.CreateResponse
	createResp.State = tfsdk.State{Schema: schemaResp.Schema}

	r.Create(ctx, createReq, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create failed: %v", createResp.Diagnostics.Errors())
	}

	var model LoadBalancerModel
	createResp.State.Get(ctx, &model)
	if model.ID.ValueString() != "lb-async-1" {
		t.Errorf("expected ID lb-async-1, got %s", model.ID.ValueString())
	}
	if model.Status.ValueString() != "active" {
		t.Errorf("expected status active, got %s", model.Status.ValueString())
	}
	if model.VIPAddress.ValueString() != "10.0.0.7" {
		t.Errorf("expected vip 10.0.0.7, got %s", model.VIPAddress.ValueString())
	}
}

// TestLoadBalancerCreateOperationFailed verifies a failed operation surfaces an error.
func TestLoadBalancerCreateOperationFailed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "u-1", "tenantId": "t-123"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-123/load-balancers":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-f", Status: "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/operations/op-f":
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-f", Status: "failed", Error: "quota exceeded"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("configure failed: %v", err)
	}

	r := newTestResource(c)
	schemaResp := getSchema(t)
	ctx := context.Background()

	createReq := resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: schemaResp.Schema, Raw: planValue(t, schemaResp, ctx)},
	}
	var createResp resource.CreateResponse
	createResp.State = tfsdk.State{Schema: schemaResp.Schema}

	r.Create(ctx, createReq, &createResp)
	if !createResp.Diagnostics.HasError() {
		t.Fatal("expected error when operation fails")
	}
}

// TestLoadBalancerCreateOperationNoResourceID verifies the M4 fix: a completed
// operation that returns an empty resource ID surfaces an explicit diagnostic
// instead of fetching with an empty id and orphaning the load balancer.
func TestLoadBalancerCreateOperationNoResourceID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "u-1", "tenantId": "t-123"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-123/load-balancers":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-n", Status: "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/operations/op-n":
			// Completed but no ResourceID.
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-n", Status: "completed"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("configure failed: %v", err)
	}

	r := newTestResource(c)
	schemaResp := getSchema(t)
	ctx := context.Background()

	createReq := resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: schemaResp.Schema, Raw: planValue(t, schemaResp, ctx)},
	}
	var createResp resource.CreateResponse
	createResp.State = tfsdk.State{Schema: schemaResp.Schema}

	r.Create(ctx, createReq, &createResp)
	if !createResp.Diagnostics.HasError() {
		t.Fatal("expected error when completed operation returns no resource ID")
	}
}

// TestLoadBalancerDeleteAsyncOperationPoll exercises the 202 -> operation-poll delete path.
func TestLoadBalancerDeleteAsyncOperationPoll(t *testing.T) {
	opCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "u-1", "tenantId": "t-123"})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/tenants/t-123/load-balancers/lb-del-1":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-d", Status: "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/operations/op-d":
			opCalls++
			status := "running"
			if opCalls >= 2 {
				status = "completed"
			}
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-d", Status: status, ResourceID: "lb-del-1"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("configure failed: %v", err)
	}

	r := newTestResource(c)
	schemaResp := getSchema(t)
	ctx := context.Background()
	tfType := schemaResp.Schema.Type().TerraformType(ctx)

	stateVal := tftypes.NewValue(tfType, map[string]tftypes.Value{
		"id":                  tftypes.NewValue(tftypes.String, "lb-del-1"),
		"name":                tftypes.NewValue(tftypes.String, "del-lb"),
		"vpc_id":              tftypes.NewValue(tftypes.String, "vpc-1"),
		"subnet_id":           tftypes.NewValue(tftypes.String, "subnet-1"),
		"description":         tftypes.NewValue(tftypes.String, nil),
		"vip_address":         tftypes.NewValue(tftypes.String, "10.0.0.7"),
		"scheme":              tftypes.NewValue(tftypes.String, "internal"),
		"public_ip_id":        tftypes.NewValue(tftypes.String, nil),
		"public_ip_address":   tftypes.NewValue(tftypes.String, nil),
		"type":                tftypes.NewValue(tftypes.String, "l7"),
		"tags":                tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
		"tags_all":            tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
		"vip_port_id":         tftypes.NewValue(tftypes.String, "port-1"),
		"status":              tftypes.NewValue(tftypes.String, "active"),
		"provisioning_status": tftypes.NewValue(tftypes.String, "ACTIVE"),
		"operating_status":    tftypes.NewValue(tftypes.String, "ONLINE"),
		"created_at":          tftypes.NewValue(tftypes.String, "2025-01-01T00:00:00Z"),
		"updated_at":          tftypes.NewValue(tftypes.String, nil),
		"timeouts":            tftypes.NewValue(tfType.(tftypes.Object).AttributeTypes["timeouts"], nil),
		"maintenance_window":  tftypes.NewValue(tfType.(tftypes.Object).AttributeTypes["maintenance_window"], nil),
	})

	deleteReq := resource.DeleteRequest{State: tfsdk.State{Schema: schemaResp.Schema, Raw: stateVal}}
	var deleteResp resource.DeleteResponse
	deleteResp.State = tfsdk.State{Schema: schemaResp.Schema}

	r.Delete(ctx, deleteReq, &deleteResp)
	if deleteResp.Diagnostics.HasError() {
		t.Fatalf("Delete failed: %v", deleteResp.Diagnostics.Errors())
	}
	if opCalls < 2 {
		t.Errorf("expected operation to be polled until completed, got %d calls", opCalls)
	}
}

func TestLoadBalancerMetadata(t *testing.T) {
	r := NewResource()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "frostmoln"}, resp)
	if resp.TypeName != "frostmoln_load_balancer" {
		t.Errorf("expected frostmoln_load_balancer, got %s", resp.TypeName)
	}
}

// TestLoadBalancerCreateAdoptsAfterTimeout pins the Gate 3 discovery-adopt
// fallback: a 202 whose operation never completes resolves, once the sweep
// finds exactly one name match created after the floor, into an adopted state
// row and the shared adoption warning — never an error.
func TestLoadBalancerCreateAdoptsAfterTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "u-1", "tenantId": "t-123"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-123/load-balancers":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-adopt", Status: "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/operations/op-adopt":
			// The saga never lands while the provider waits.
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-adopt", Status: "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/load-balancers":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"loadBalancers": []apiLoadBalancer{{
					ID:        "lb-adopted-1",
					Name:      "test-lb",
					CreatedAt: time.Now().UTC().Format(time.RFC3339), // after the floor
				}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/load-balancers/lb-adopted-1":
			_ = json.NewEncoder(w).Encode(apiLoadBalancer{
				ID:                 "lb-adopted-1",
				Name:               "test-lb",
				VPCID:              "vpc-1",
				SubnetID:           "subnet-1",
				Type:               "l7",
				Status:             "active",
				ProvisioningStatus: "ACTIVE",
				OperatingStatus:    "ONLINE",
				CreatedAt:          "2025-01-01T00:00:00Z",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "NOT_FOUND", "message": "nf"})
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("configure failed: %v", err)
	}
	r := newTestResource(c)
	r.pollTimeout = 100 * time.Millisecond
	schemaResp := getSchema(t)
	ctx := context.Background()

	createReq := resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: schemaResp.Schema, Raw: planValue(t, schemaResp, ctx)},
	}
	var createResp resource.CreateResponse
	createResp.State = tfsdk.State{Schema: schemaResp.Schema}

	r.Create(ctx, createReq, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create failed: %v", createResp.Diagnostics.Errors())
	}

	warnings := createResp.Diagnostics.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0].Summary(), "Was Adopted After The Apply Timed Out") {
		t.Fatalf("expected exactly one adoption warning, got %d warning(s)", len(warnings))
	}

	var model LoadBalancerModel
	createResp.State.Get(ctx, &model)
	if model.ID.ValueString() != "lb-adopted-1" {
		t.Errorf("expected adopted id lb-adopted-1, got %s", model.ID.ValueString())
	}
}

// TestLoadBalancerCreateRefusedByOperation pins the refused arm: the
// operation's terminal failure is the platform deciding NO — an error naming
// the refusal, no adoption sweep (no listing GET), state stays null.
func TestLoadBalancerCreateRefusedByOperation(t *testing.T) {
	listingGets := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "u-1", "tenantId": "t-123"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-123/load-balancers":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-ref", Status: "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/operations/op-ref":
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-ref", Status: "failed", Error: "quota exceeded"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-123/load-balancers":
			listingGets++
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "NOT_FOUND", "message": "nf"})
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("configure failed: %v", err)
	}
	r := newTestResource(c)
	r.pollTimeout = 100 * time.Millisecond
	schemaResp := getSchema(t)
	ctx := context.Background()

	createReq := resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: schemaResp.Schema, Raw: planValue(t, schemaResp, ctx)},
	}
	var createResp resource.CreateResponse
	createResp.State = tfsdk.State{Schema: schemaResp.Schema}

	r.Create(ctx, createReq, &createResp)
	if !createResp.Diagnostics.HasError() {
		t.Fatal("expected an error when the platform refuses the create")
	}
	if !strings.Contains(createResp.Diagnostics.Errors()[0].Summary(), "Refused") {
		t.Errorf("expected a Refused summary, got %s", createResp.Diagnostics.Errors()[0].Summary())
	}
	if listingGets != 0 {
		t.Errorf("refused arm must not sweep the listing, got %d listing GET(s)", listingGets)
	}
	if !createResp.State.Raw.IsNull() {
		t.Error("expected null state after a refused create")
	}
}

// TestFromAPINullsADetachedPublicIP: public_ip_id reflects absence on the wire
// as null, because an address CAN be detached out-of-band and reporting that is
// real drift detection.
func TestFromAPINullsADetachedPublicIP(t *testing.T) {
	m := &LoadBalancerModel{PublicIPID: types.StringValue("pip-1"), TagsAll: types.MapNull(types.StringType)}
	m.fromAPI(context.Background(), &apiLoadBalancer{ID: "lb-1", Name: "web", Type: "l7"}, &diag.Diagnostics{})
	if !m.PublicIPID.IsNull() {
		t.Error("public_ip_id must reflect detachment; an address CAN go away out-of-band")
	}
}
