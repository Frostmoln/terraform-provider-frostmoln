package redis_instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/tftags/tftagstest"
)

// --- Model unit tests ---

func TestRedisInstanceModelToCreateRequest(t *testing.T) {
	ctx := context.Background()
	diags := diag.Diagnostics{}

	model := RedisInstanceModel{
		Name:            types.StringValue("my-redis"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		StorageGB:       types.Int64Value(10),
		VPCID:           types.StringValue("vpc-123"),
		SubnetID:        types.StringValue("subnet-456"),
		PersistenceMode: types.StringNull(),
		EvictionPolicy:  types.StringNull(),
	}

	req := model.toCreateRequest(ctx, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags.Errors())
	}

	if req.Type != "redis" {
		t.Errorf("expected type redis, got %s", req.Type)
	}
	if req.StorageGB != 10 {
		t.Errorf("expected storageGb 10, got %d", req.StorageGB)
	}
	if req.Name != "my-redis" {
		t.Errorf("expected name my-redis, got %s", req.Name)
	}
	if req.TypeVersion != "7.2" {
		t.Errorf("expected typeVersion 7.2, got %s", req.TypeVersion)
	}
	if req.FlavorID != "cache.small" {
		t.Errorf("expected flavorId cache.small, got %s", req.FlavorID)
	}
	if req.VPCID != "vpc-123" {
		t.Errorf("expected vpcId vpc-123, got %s", req.VPCID)
	}
	if req.SubnetID != "subnet-456" {
		t.Errorf("expected subnetId subnet-456, got %s", req.SubnetID)
	}
	if req.PersistenceMode != "" {
		t.Errorf("expected empty persistenceMode for null value, got %s", req.PersistenceMode)
	}
	if req.EvictionPolicy != "" {
		t.Errorf("expected empty evictionPolicy for null value, got %s", req.EvictionPolicy)
	}
}

func TestRedisInstanceModelToCreateRequestWithOptionals(t *testing.T) {
	ctx := context.Background()
	diags := diag.Diagnostics{}

	model := RedisInstanceModel{
		Name:                types.StringValue("my-redis"),
		Version:             types.StringValue("7.4"),
		FlavorID:            types.StringValue("cache.medium"),
		VPCID:               types.StringValue("vpc-123"),
		SubnetID:            types.StringValue("subnet-456"),
		PersistenceMode:     types.StringValue("aof"),
		EvictionPolicy:      types.StringValue("allkeys-lru"),
		BackupEnabled:       types.BoolValue(true),
		BackupSchedule:      types.StringValue("0 2 * * *"),
		BackupRetentionDays: types.Int64Value(35),
	}

	req := model.toCreateRequest(ctx, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags.Errors())
	}

	if req.Type != "redis" {
		t.Errorf("expected type redis, got %s", req.Type)
	}
	if req.PersistenceMode != "aof" {
		t.Errorf("expected persistenceMode aof, got %s", req.PersistenceMode)
	}
	if req.EvictionPolicy != "allkeys-lru" {
		t.Errorf("expected evictionPolicy allkeys-lru, got %s", req.EvictionPolicy)
	}
	if req.BackupEnabled == nil || !*req.BackupEnabled {
		t.Error("expected backupEnabled true")
	}
	if req.BackupSchedule != "0 2 * * *" {
		t.Errorf("expected backupSchedule '0 2 * * *', got %s", req.BackupSchedule)
	}
	if req.BackupRetentionDays == nil || *req.BackupRetentionDays != 35 {
		t.Error("expected backupRetentionDays 35")
	}
}

// A null backup config leaves the create request's pointer fields nil, so the
// backend applies its own defaults (retention 35, backups off).
func TestRedisInstanceModelToCreateRequestNullBackups(t *testing.T) {
	ctx := context.Background()
	diags := diag.Diagnostics{}

	model := RedisInstanceModel{
		Name:                types.StringValue("my-redis"),
		Version:             types.StringValue("7.4"),
		FlavorID:            types.StringValue("cache.medium"),
		VPCID:               types.StringValue("vpc-123"),
		SubnetID:            types.StringValue("subnet-456"),
		BackupEnabled:       types.BoolNull(),
		BackupSchedule:      types.StringNull(),
		BackupRetentionDays: types.Int64Null(),
	}

	req := model.toCreateRequest(ctx, &diags)
	if req.BackupEnabled != nil {
		t.Error("expected nil backupEnabled for null value")
	}
	if req.BackupSchedule != "" {
		t.Errorf("expected empty backupSchedule for null value, got %s", req.BackupSchedule)
	}
	if req.BackupRetentionDays != nil {
		t.Error("expected nil backupRetentionDays for null value")
	}
}

func TestRedisInstanceModelToUpdateRequest(t *testing.T) {
	plan := RedisInstanceModel{
		Name:                types.StringValue("new-name"),
		FlavorID:            types.StringValue("cache.large"),
		PersistenceMode:     types.StringValue("aof"),
		EvictionPolicy:      types.StringValue("allkeys-lru"),
		BackupEnabled:       types.BoolValue(true),
		BackupSchedule:      types.StringValue("0 3 * * *"),
		BackupRetentionDays: types.Int64Value(60),
	}
	state := RedisInstanceModel{
		Name:                types.StringValue("old-name"),
		FlavorID:            types.StringValue("cache.small"),
		PersistenceMode:     types.StringValue("rdb"),
		EvictionPolicy:      types.StringValue("noeviction"),
		BackupEnabled:       types.BoolValue(false),
		BackupSchedule:      types.StringNull(),
		BackupRetentionDays: types.Int64Value(35),
	}

	req := plan.toUpdateRequest(&state)
	if req.Name == nil || *req.Name != "new-name" {
		t.Error("expected name update to new-name")
	}
	// flavor_id changes go via POST /caches/{id}/resize (a Nova resize), NOT the PUT — so it is
	// NOT in the update request even when it differs.
	if req.PersistenceMode == nil || *req.PersistenceMode != "aof" {
		t.Error("expected persistenceMode update to aof")
	}
	if req.EvictionPolicy == nil || *req.EvictionPolicy != "allkeys-lru" {
		t.Error("expected evictionPolicy update to allkeys-lru")
	}
	if req.BackupEnabled == nil || !*req.BackupEnabled {
		t.Error("expected backupEnabled update to true")
	}
	if req.BackupSchedule == nil || *req.BackupSchedule != "0 3 * * *" {
		t.Error("expected backupSchedule update to '0 3 * * *'")
	}
	if req.BackupRetentionDays == nil || *req.BackupRetentionDays != 60 {
		t.Error("expected backupRetentionDays update to 60")
	}
}

func TestRedisInstanceModelToUpdateRequestNoChanges(t *testing.T) {
	same := RedisInstanceModel{
		Name:                types.StringValue("same"),
		FlavorID:            types.StringValue("cache.small"),
		PersistenceMode:     types.StringValue("rdb"),
		EvictionPolicy:      types.StringValue("noeviction"),
		BackupEnabled:       types.BoolValue(true),
		BackupSchedule:      types.StringValue("0 2 * * *"),
		BackupRetentionDays: types.Int64Value(35),
	}

	req := same.toUpdateRequest(&same)
	if req.Name != nil || req.PersistenceMode != nil || req.EvictionPolicy != nil {
		t.Error("expected no changes in update request")
	}
	if req.BackupEnabled != nil || req.BackupSchedule != nil || req.BackupRetentionDays != nil {
		t.Error("expected no backup changes in update request")
	}
}

// An unknown (unresolved Computed) backup plan value must never be serialized into the PUT —
// ValueString/ValueBool/ValueInt64 return the zero value for unknown, so without the IsUnknown
// guard a storage-only resize would fire a spurious no-op backup PUT.
func TestRedisInstanceModelToUpdateRequestUnknownBackupsSkipped(t *testing.T) {
	plan := RedisInstanceModel{
		Name:                types.StringValue("same"),
		PersistenceMode:     types.StringValue("rdb"),
		EvictionPolicy:      types.StringValue("noeviction"),
		BackupEnabled:       types.BoolUnknown(),
		BackupSchedule:      types.StringUnknown(),
		BackupRetentionDays: types.Int64Unknown(),
	}
	state := RedisInstanceModel{
		Name:                types.StringValue("same"),
		PersistenceMode:     types.StringValue("rdb"),
		EvictionPolicy:      types.StringValue("noeviction"),
		BackupEnabled:       types.BoolValue(true),
		BackupSchedule:      types.StringValue("0 2 * * *"),
		BackupRetentionDays: types.Int64Value(35),
	}

	req := plan.toUpdateRequest(&state)
	if req.BackupEnabled != nil || req.BackupSchedule != nil || req.BackupRetentionDays != nil {
		t.Error("unknown backup plan values must not be serialized into the update request")
	}
}

func TestRedisInstanceModelFromAPI(t *testing.T) {
	ctx := context.Background()
	diags := diag.Diagnostics{}

	api := &apiRedisInstance{
		ID:                  "redis-123",
		Name:                "my-redis",
		TypeVersion:         "7.2",
		FlavorID:            "cache.small",
		StorageGB:           25,
		VPCID:               "vpc-123",
		SubnetID:            "subnet-456",
		PersistenceMode:     "rdb",
		EvictionPolicy:      "noeviction",
		BackupEnabled:       true,
		BackupSchedule:      "0 2 * * *",
		BackupRetentionDays: 35,
		Status:              "running",
		PrivateIP:           "10.0.1.5",
		Port:                6379,
		AdminUsername:       "default",
		CreatedAt:           "2025-01-01T00:00:00Z",
		UpdatedAt:           "2025-01-02T00:00:00Z",
	}

	var model RedisInstanceModel
	model.fromAPI(ctx, api, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags.Errors())
	}

	if model.ID.ValueString() != "redis-123" {
		t.Errorf("expected ID redis-123, got %s", model.ID.ValueString())
	}
	if model.Version.ValueString() != "7.2" {
		t.Errorf("expected version 7.2, got %s", model.Version.ValueString())
	}
	if model.StorageGB.ValueInt64() != 25 {
		t.Errorf("expected storage_gb 25, got %d", model.StorageGB.ValueInt64())
	}
	if model.Port.ValueInt64() != 6379 {
		t.Errorf("expected port 6379, got %d", model.Port.ValueInt64())
	}
	if model.AdminUsername.ValueString() != "default" {
		t.Errorf("expected admin_username default, got %s", model.AdminUsername.ValueString())
	}
	if model.Status.ValueString() != "running" {
		t.Errorf("expected status running, got %s", model.Status.ValueString())
	}
	if model.PersistenceMode.ValueString() != "rdb" {
		t.Errorf("expected persistence_mode rdb, got %s", model.PersistenceMode.ValueString())
	}
	if model.EvictionPolicy.ValueString() != "noeviction" {
		t.Errorf("expected eviction_policy noeviction, got %s", model.EvictionPolicy.ValueString())
	}
	if !model.BackupEnabled.ValueBool() {
		t.Error("expected backup_enabled true")
	}
	if model.BackupSchedule.ValueString() != "0 2 * * *" {
		t.Errorf("expected backup_schedule '0 2 * * *', got %s", model.BackupSchedule.ValueString())
	}
	if model.BackupRetentionDays.ValueInt64() != 35 {
		t.Errorf("expected backup_retention_days 35, got %d", model.BackupRetentionDays.ValueInt64())
	}
}

func TestRedisInstanceModelFromAPINulls(t *testing.T) {
	ctx := context.Background()
	diags := diag.Diagnostics{}

	api := &apiRedisInstance{
		ID:              "redis-123",
		Name:            "my-redis",
		TypeVersion:     "7.2",
		FlavorID:        "cache.small",
		VPCID:           "vpc-123",
		SubnetID:        "subnet-456",
		PersistenceMode: "rdb",
		EvictionPolicy:  "noeviction",
		Status:          "provisioning",
		CreatedAt:       "2025-01-01T00:00:00Z",
	}

	var model RedisInstanceModel
	model.fromAPI(ctx, api, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags.Errors())
	}

	if !model.PrivateIP.IsNull() {
		t.Error("expected null private_ip")
	}
	if !model.Port.IsNull() {
		t.Error("expected null port")
	}
	if !model.AdminUsername.IsNull() {
		t.Error("expected null admin_username")
	}
	if !model.UpdatedAt.IsNull() {
		t.Error("expected null updated_at")
	}
	// backup_enabled is always present (bool zero value false); schedule/retention are null
	// when the API omits them.
	if model.BackupEnabled.ValueBool() {
		t.Error("expected backup_enabled false")
	}
	if !model.BackupSchedule.IsNull() {
		t.Error("expected null backup_schedule")
	}
	if !model.BackupRetentionDays.IsNull() {
		t.Error("expected null backup_retention_days")
	}
}

// --- Resource unit tests ---

func TestNewResource(t *testing.T) {
	r := NewResource()
	if r == nil {
		t.Fatal("expected non-nil resource")
	}
}

func TestMetadata(t *testing.T) {
	r := NewResource()
	req := resource.MetadataRequest{ProviderTypeName: "frostmoln"}
	var resp resource.MetadataResponse
	r.Metadata(context.Background(), req, &resp)
	if resp.TypeName != "frostmoln_redis_instance" {
		t.Errorf("expected type name frostmoln_redis_instance, got %s", resp.TypeName)
	}
}

func TestSchema(t *testing.T) {
	r := NewResource()
	req := resource.SchemaRequest{}
	var resp resource.SchemaResponse
	r.Schema(context.Background(), req, &resp)

	requiredAttrs := []string{"name", "version", "flavor_id", "vpc_id", "subnet_id"}
	for _, attr := range requiredAttrs {
		if _, ok := resp.Schema.Attributes[attr]; !ok {
			t.Errorf("expected attribute %s in schema", attr)
		}
	}

	computedAttrs := []string{"id", "status", "private_ip", "port", "admin_username", "created_at", "updated_at"}
	for _, attr := range computedAttrs {
		if _, ok := resp.Schema.Attributes[attr]; !ok {
			t.Errorf("expected computed attribute %s in schema", attr)
		}
	}

	// Verify defaults
	optionalAttrs := []string{"storage_gb", "persistence_mode", "eviction_policy", "backup_enabled", "backup_schedule", "backup_retention_days"}
	for _, attr := range optionalAttrs {
		if _, ok := resp.Schema.Attributes[attr]; !ok {
			t.Errorf("expected optional attribute %s in schema", attr)
		}
	}
}

func TestConfigureNilProviderData(t *testing.T) {
	r := &redisInstanceResource{}
	req := resource.ConfigureRequest{}
	var resp resource.ConfigureResponse
	r.Configure(context.Background(), req, &resp)
	if resp.Diagnostics.HasError() {
		t.Errorf("expected no errors for nil provider data, got %v", resp.Diagnostics.Errors())
	}
}

func TestConfigureWrongType(t *testing.T) {
	r := &redisInstanceResource{}
	req := resource.ConfigureRequest{
		ProviderData: "not-a-client",
	}
	var resp resource.ConfigureResponse
	r.Configure(context.Background(), req, &resp)
	if !resp.Diagnostics.HasError() {
		t.Error("expected error for wrong provider data type")
	}
}

// buildRedisInstanceState creates a tfsdk.State pre-populated with a redis instance.
func buildRedisInstanceState(t *testing.T, model RedisInstanceModel) tfsdk.State {
	t.Helper()
	r := NewResource()
	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	state := tfsdk.State{Schema: schemaResp.Schema}
	tftagstest.NullUnsetTags(&model)
	diags := state.Set(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("failed to set state: %v", diags.Errors())
	}
	return state
}

// buildRedisInstancePlan creates a tfsdk.Plan pre-populated with a redis instance.
func buildRedisInstancePlan(t *testing.T, model RedisInstanceModel) tfsdk.Plan {
	t.Helper()
	r := NewResource()
	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	tftagstest.NullUnsetTags(&model)
	diags := plan.Set(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("failed to set plan: %v", diags.Errors())
	}
	return plan
}

func emptyRedisInstanceState(t *testing.T) tfsdk.State {
	t.Helper()
	r := NewResource()
	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	stateVal := tftypes.NewValue(schemaResp.Schema.Type().TerraformType(context.Background()), nil)
	return tfsdk.State{Schema: schemaResp.Schema, Raw: stateVal}
}

func TestCreate(t *testing.T) {
	var callCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-1/caches":
			var body apiCreateRedisInstanceRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("failed to decode request: %v", err)
			}
			if body.Type != "redis" {
				t.Errorf("expected type redis, got %s", body.Type)
			}
			if body.TypeVersion != "7.2" {
				t.Errorf("expected typeVersion 7.2, got %s", body.TypeVersion)
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(apiRedisInstance{
				ID:              "redis-new",
				Name:            body.Name,
				TypeVersion:     body.TypeVersion,
				FlavorID:        body.FlavorID,
				VPCID:           body.VPCID,
				SubnetID:        body.SubnetID,
				PersistenceMode: "rdb",
				EvictionPolicy:  "noeviction",
				Status:          "provisioning",
				CreatedAt:       "2025-01-01T00:00:00Z",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/caches/redis-new":
			count := callCount.Add(1)
			status := "provisioning"
			if count >= 2 {
				status = "running"
			}
			_ = json.NewEncoder(w).Encode(apiRedisInstance{
				ID:              "redis-new",
				Name:            "test-redis",
				TypeVersion:     "7.2",
				FlavorID:        "cache.small",
				VPCID:           "vpc-1",
				SubnetID:        "sn-1",
				PersistenceMode: "rdb",
				EvictionPolicy:  "noeviction",
				Status:          status,
				PrivateIP:       "10.0.1.5",
				Port:            6379,
				AdminUsername:   "default",
				CreatedAt:       "2025-01-01T00:00:00Z",
			})
		case strings.HasSuffix(r.URL.Path, "/events"):
			// The client waits on the tenant SSE stream instead of a timer
			// (internal/client/events.go). A 404 stands in for a gateway that does
			// not serve it -- an explicitly supported degradation back to timer
			// polling -- so this mock stays hermetic and exercises that path.
			w.WriteHeader(http.StatusNotFound)

		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")

	r := &redisInstanceResource{
		client:       c,
		pollInterval: 10 * time.Millisecond,
		pollTimeout:  5 * time.Second,
	}

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		Name:            types.StringValue("test-redis"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
	})

	createResp := resource.CreateResponse{State: emptyRedisInstanceState(t)}
	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &createResp)

	if createResp.Diagnostics.HasError() {
		t.Fatalf("create failed: %v", createResp.Diagnostics.Errors())
	}

	var result RedisInstanceModel
	createResp.State.Get(context.Background(), &result)
	if result.ID.ValueString() != "redis-new" {
		t.Errorf("expected ID redis-new, got %s", result.ID.ValueString())
	}
	if result.Status.ValueString() != "running" {
		t.Errorf("expected status running, got %s", result.Status.ValueString())
	}
	if result.Port.ValueInt64() != 6379 {
		t.Errorf("expected port 6379, got %d", result.Port.ValueInt64())
	}
}

func TestRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/caches/redis-123" {
			_ = json.NewEncoder(w).Encode(apiRedisInstance{
				ID:              "redis-123",
				Name:            "my-redis",
				TypeVersion:     "7.2",
				FlavorID:        "cache.small",
				StorageGB:       25,
				VPCID:           "vpc-1",
				SubnetID:        "sn-1",
				PersistenceMode: "rdb",
				EvictionPolicy:  "noeviction",
				Status:          "running",
				Port:            6379,
				CreatedAt:       "2025-01-01T00:00:00Z",
			})
			return
		}
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")

	r := &redisInstanceResource{client: c}

	state := buildRedisInstanceState(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("my-redis"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		StorageGB:       types.Int64Value(25),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	readResp := resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, &readResp)

	if readResp.Diagnostics.HasError() {
		t.Fatalf("read failed: %v", readResp.Diagnostics.Errors())
	}

	var result RedisInstanceModel
	readResp.State.Get(context.Background(), &result)
	if result.Status.ValueString() != "running" {
		t.Errorf("expected status running, got %s", result.Status.ValueString())
	}
	if result.StorageGB.ValueInt64() != 25 {
		t.Errorf("expected storage_gb 25, got %d", result.StorageGB.ValueInt64())
	}
}

func TestReadNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code": "NOT_FOUND", "message": "not found",
		})
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")

	r := &redisInstanceResource{client: c}

	state := buildRedisInstanceState(t, RedisInstanceModel{
		ID:              types.StringValue("redis-gone"),
		Name:            types.StringValue("gone"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	readResp := resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, &readResp)

	if readResp.Diagnostics.HasError() {
		t.Fatalf("expected no error for not-found, got %v", readResp.Diagnostics.Errors())
	}

	// State should be removed (empty raw value).
	var result RedisInstanceModel
	diags := readResp.State.Get(context.Background(), &result)
	if !diags.HasError() {
		if result.ID.ValueString() != "" {
			t.Error("expected state to be removed after 404")
		}
	}
}

func TestDelete(t *testing.T) {
	deleted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/tenants/t-1/caches/redis-123":
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/caches/redis-123":
			if deleted {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"code": "NOT_FOUND", "message": "not found",
				})
			} else {
				_ = json.NewEncoder(w).Encode(apiRedisInstance{
					ID: "redis-123", Status: "deleting",
				})
			}
		case strings.HasSuffix(r.URL.Path, "/events"):
			// The client waits on the tenant SSE stream instead of a timer
			// (internal/client/events.go). A 404 stands in for a gateway that does
			// not serve it -- an explicitly supported degradation back to timer
			// polling -- so this mock stays hermetic and exercises that path.
			w.WriteHeader(http.StatusNotFound)

		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")

	r := &redisInstanceResource{
		client:       c,
		pollInterval: 10 * time.Millisecond,
		pollTimeout:  5 * time.Second,
	}

	state := buildRedisInstanceState(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("my-redis"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	deleteResp := resource.DeleteResponse{State: state}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, &deleteResp)

	if deleteResp.Diagnostics.HasError() {
		t.Fatalf("delete failed: %v", deleteResp.Diagnostics.Errors())
	}
}

func TestUpdate(t *testing.T) {
	var updatedBody apiUpdateRedisInstanceRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/tenants/t-1/caches/redis-123":
			_ = json.NewDecoder(r.Body).Decode(&updatedBody)
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/caches/redis-123":
			_ = json.NewEncoder(w).Encode(apiRedisInstance{
				ID:              "redis-123",
				Name:            "updated-redis",
				TypeVersion:     "7.2",
				FlavorID:        "cache.large",
				VPCID:           "vpc-1",
				SubnetID:        "sn-1",
				PersistenceMode: "aof",
				EvictionPolicy:  "allkeys-lru",
				Status:          "running",
				Port:            6379,
				CreatedAt:       "2025-01-01T00:00:00Z",
			})
		case strings.HasSuffix(r.URL.Path, "/events"):
			// The client waits on the tenant SSE stream instead of a timer
			// (internal/client/events.go). A 404 stands in for a gateway that does
			// not serve it -- an explicitly supported degradation back to timer
			// polling -- so this mock stays hermetic and exercises that path.
			w.WriteHeader(http.StatusNotFound)

		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")

	r := &redisInstanceResource{
		client:       c,
		pollInterval: 10 * time.Millisecond,
		pollTimeout:  5 * time.Second,
	}

	state := buildRedisInstanceState(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("old-redis"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		ID:      types.StringValue("redis-123"),
		Name:    types.StringValue("updated-redis"),
		Version: types.StringValue("7.2"),
		// Same create-rendered settings and flavor as state — this test isolates the PUT's
		// in-place update that the platform enacts (name). The create-rendered
		// persistence/eviction settings are REFUSED on change (class A2; see
		// TestUpdateRefuses...) and a flavor change goes to /resize (TestUpdateFlavorResize),
		// so neither may appear in a working PUT.
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	updateResp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &updateResp)

	if updateResp.Diagnostics.HasError() {
		t.Fatalf("update failed: %v", updateResp.Diagnostics.Errors())
	}

	if updatedBody.Name == nil || *updatedBody.Name != "updated-redis" {
		t.Error("expected name in update request")
	}
	// flavor changes go via POST /resize (a Nova resize), never the PUT, so it is absent from the body.
	if updatedBody.PersistenceMode != nil || updatedBody.EvictionPolicy != nil {
		t.Error("create-rendered settings must never appear in an update request (class A2 refusal)")
	}
}

// Class A2 (2026-09 convergence audit): a persistence_mode / eviction_policy
// change must never reach the API on an update — the PUT would validate,
// store and echo it while the running Redis keeps its previous behaviour
// (only the create render enacts the values). The refusal is the plan
// warning's apply-time arm; no request of any kind may fire.
func TestUpdateRefusesEvictionPolicyChange(t *testing.T) {
	requested := atomic.Bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested.Store(true)
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")

	r := &redisInstanceResource{
		client:       c,
		pollInterval: 10 * time.Millisecond,
		pollTimeout:  5 * time.Second,
	}

	state := buildRedisInstanceState(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("r"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("r"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("allkeys-lru"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	updateResp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &updateResp)

	if !updateResp.Diagnostics.HasError() {
		t.Fatal("expected the eviction_policy change to be refused")
	}
	err := updateResp.Diagnostics.Errors()[0]
	if got, want := err.Summary(), "eviction_policy cannot be changed on a running Redis instance"; got != want {
		t.Errorf("expected summary %q, got %q", want, got)
	}
	for _, want := range []string{"noeviction", "allkeys-lru", "replace the instance", "create render", "this instance has"} {
		if !strings.Contains(err.Detail(), want) {
			t.Errorf("expected the diagnostic to name %q, got %q", want, err.Detail())
		}
	}
	if requested.Load() {
		t.Error("the refusal must fire before any API request")
	}
}

func TestUpdateRefusesPersistenceModeChange(t *testing.T) {
	requested := atomic.Bool{}
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		requested.Store(true)
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")

	r := &redisInstanceResource{
		client:       c,
		pollInterval: 10 * time.Millisecond,
		pollTimeout:  5 * time.Second,
	}

	state := buildRedisInstanceState(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("r"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("r"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("none"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	updateResp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &updateResp)

	if !updateResp.Diagnostics.HasError() {
		t.Fatal("expected the persistence_mode change to be refused")
	}
	if got, want := updateResp.Diagnostics.Errors()[0].Summary(), "persistence_mode cannot be changed on a running Redis instance"; got != want {
		t.Errorf("expected summary %q, got %q", want, got)
	}
	if requested.Load() {
		t.Error("the refusal must fire before any API request")
	}
}

// The refusal sits ahead of the resize arms: a plan that both resizes and
// changes a create-rendered setting must refuse WHOLE — half-landing (the
// resize through, the stored-but-never-rendered config change through with
// it) would be the worst of both lies.
func TestUpdateRefusesResizePlusConfigChange(t *testing.T) {
	requested := atomic.Bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested.Store(true)
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")

	r := &redisInstanceResource{
		client:       c,
		pollInterval: 10 * time.Millisecond,
		pollTimeout:  5 * time.Second,
	}

	state := buildRedisInstanceState(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("r"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		StorageGB:       types.Int64Value(20),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("r"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		StorageGB:       types.Int64Value(40),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("aof"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	updateResp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &updateResp)

	if !updateResp.Diagnostics.HasError() {
		t.Fatal("expected the resize-plus-config-change plan to be refused")
	}
	if got, want := updateResp.Diagnostics.Errors()[0].Summary(), "persistence_mode cannot be changed on a running Redis instance"; got != want {
		t.Errorf("expected summary %q, got %q", want, got)
	}
	if requested.Load() {
		t.Error("the refusal must fire before any API request, including the resize")
	}
}

// TestModifyPlanWarnsCreateRenderedChange drives the plan-time half of the
// class A2 refusal: a WARNING (never an error — an error while planning
// aborts `terraform destroy`), naming the constraint, on the update plan only.
func TestModifyPlanWarnsCreateRenderedChange(t *testing.T) {
	state := buildRedisInstanceState(t, RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("r"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("noeviction"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		ID:       types.StringValue("redis-123"),
		Name:     types.StringValue("r"),
		Version:  types.StringValue("7.2"),
		FlavorID: types.StringValue("cache.small"),
		VPCID:    types.StringValue("vpc-1"),
		SubnetID: types.StringValue("sn-1"),
		// persistence_mode unchanged; one changed attribute is one warning.
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("allkeys-lru"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	})

	r := &redisInstanceResource{}
	resp := resource.ModifyPlanResponse{}
	r.ModifyPlan(context.Background(), resource.ModifyPlanRequest{State: state, Plan: plan}, &resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("the plan-time half must stay a WARNING, got errors: %v", resp.Diagnostics.Errors())
	}
	warnings := resp.Diagnostics.Warnings()
	if len(warnings) != 1 {
		t.Fatalf("expected exactly one warning, got %d: %v", len(warnings), warnings)
	}
	if got, want := warnings[0].Summary(), "eviction_policy cannot be changed on a running Redis instance"; got != want {
		t.Errorf("expected warning summary %q, got %q", want, got)
	}
	if !strings.Contains(warnings[0].Detail(), "This apply will fail; a destroy is unaffected.") {
		t.Errorf("expected the warning to say the apply fails, got %q", warnings[0].Detail())
	}
}

// Create (no prior state: the values ARE rendered) and destroy (no plan: a
// refusal there would block `terraform destroy`) must carry no diagnostics.
func TestModifyPlanCreateAndDestroyStayClean(t *testing.T) {
	ctx := context.Background()
	r := &redisInstanceResource{}

	var schemaResp resource.SchemaResponse
	NewResource().Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	schemaType := schemaResp.Schema.Type().TerraformType(ctx)

	emptyPlan := tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaType, nil)}
	emptyState := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaType, nil)}

	createModel := RedisInstanceModel{
		ID:              types.StringValue("redis-123"),
		Name:            types.StringValue("new"),
		Version:         types.StringValue("7.2"),
		FlavorID:        types.StringValue("cache.small"),
		VPCID:           types.StringValue("vpc-1"),
		SubnetID:        types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"),
		EvictionPolicy:  types.StringValue("allkeys-lru"),
		Status:          types.StringValue("running"),
		CreatedAt:       types.StringValue("2025-01-01T00:00:00Z"),
	}
	resp := resource.ModifyPlanResponse{}
	r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: emptyState, Plan: buildRedisInstancePlan(t, createModel)}, &resp)
	if len(resp.Diagnostics.Warnings()) != 0 || resp.Diagnostics.HasError() {
		t.Errorf("expected a clean plan on create, got %v", resp.Diagnostics)
	}

	populated := buildRedisInstanceState(t, createModel)
	resp = resource.ModifyPlanResponse{}
	r.ModifyPlan(ctx, resource.ModifyPlanRequest{State: populated, Plan: emptyPlan}, &resp)
	if len(resp.Diagnostics.Warnings()) != 0 || resp.Diagnostics.HasError() {
		t.Errorf("expected a clean plan on destroy, got %v", resp.Diagnostics)
	}
}

// A storage_gb increase routes through POST /caches/{id}/resize (grow-only), NOT the PUT (which
// the backend ignores for storage), and skips the PUT when nothing else changed.
func TestUpdateStorageResize(t *testing.T) {
	var resizeBody apiResizeRedisInstanceRequest
	putCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-1/caches/redis-123/resize":
			_ = json.NewDecoder(r.Body).Decode(&resizeBody)
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `{"status":"resizing"}`)
		case r.Method == http.MethodPut && r.URL.Path == "/v1/tenants/t-1/caches/redis-123":
			putCalled = true
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/caches/redis-123":
			_ = json.NewEncoder(w).Encode(apiRedisInstance{
				ID: "redis-123", Name: "r", TypeVersion: "7.2", FlavorID: "cache.small",
				VPCID: "vpc-1", SubnetID: "sn-1", PersistenceMode: "rdb", EvictionPolicy: "noeviction",
				Status: "running", StorageGB: 20, Port: 6379, CreatedAt: "2025-01-01T00:00:00Z",
			})
		case strings.HasSuffix(r.URL.Path, "/events"):
			// The client waits on the tenant SSE stream instead of a timer
			// (internal/client/events.go). A 404 stands in for a gateway that does
			// not serve it -- an explicitly supported degradation back to timer
			// polling -- so this mock stays hermetic and exercises that path.
			w.WriteHeader(http.StatusNotFound)

		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 10 * time.Millisecond, pollTimeout: 5 * time.Second}

	base := RedisInstanceModel{
		ID: types.StringValue("redis-123"), Name: types.StringValue("r"), Version: types.StringValue("7.2"),
		FlavorID: types.StringValue("cache.small"), VPCID: types.StringValue("vpc-1"), SubnetID: types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"), EvictionPolicy: types.StringValue("noeviction"),
		Status: types.StringValue("running"), CreatedAt: types.StringValue("2025-01-01T00:00:00Z"),
	}
	stateM, planM := base, base
	stateM.StorageGB = types.Int64Value(10)
	planM.StorageGB = types.Int64Value(20)
	state := buildRedisInstanceState(t, stateM)
	plan := buildRedisInstancePlan(t, planM)

	updateResp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("storage resize update failed: %v", updateResp.Diagnostics.Errors())
	}
	if resizeBody.StorageGB != 20 {
		t.Errorf("expected resize to 20 GB, got %d", resizeBody.StorageGB)
	}
	if putCalled {
		t.Error("PUT must be skipped when only storage changed")
	}
}

// A flavor_id change routes through POST /caches/{id}/resize (a Nova resize, in-place), NOT the PUT,
// and skips the PUT when nothing else changed. Flavor shrink is allowed (any change → resize).
func TestUpdateFlavorResize(t *testing.T) {
	var resizeBody apiResizeRedisInstanceRequest
	putCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-1/caches/redis-123/resize":
			_ = json.NewDecoder(r.Body).Decode(&resizeBody)
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `{"status":"resizing"}`)
		case r.Method == http.MethodPut && r.URL.Path == "/v1/tenants/t-1/caches/redis-123":
			putCalled = true
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/caches/redis-123":
			_ = json.NewEncoder(w).Encode(apiRedisInstance{
				ID: "redis-123", Name: "r", TypeVersion: "7.2", FlavorID: "cache.large",
				VPCID: "vpc-1", SubnetID: "sn-1", PersistenceMode: "rdb", EvictionPolicy: "noeviction",
				Status: "running", StorageGB: 10, Port: 6379, CreatedAt: "2025-01-01T00:00:00Z",
			})
		case strings.HasSuffix(r.URL.Path, "/events"):
			// The client waits on the tenant SSE stream instead of a timer
			// (internal/client/events.go). A 404 stands in for a gateway that does
			// not serve it -- an explicitly supported degradation back to timer
			// polling -- so this mock stays hermetic and exercises that path.
			w.WriteHeader(http.StatusNotFound)

		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client()))
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 10 * time.Millisecond, pollTimeout: 5 * time.Second}

	base := RedisInstanceModel{
		ID: types.StringValue("redis-123"), Name: types.StringValue("r"), Version: types.StringValue("7.2"),
		VPCID: types.StringValue("vpc-1"), SubnetID: types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"), EvictionPolicy: types.StringValue("noeviction"),
		Status: types.StringValue("running"), StorageGB: types.Int64Value(10), CreatedAt: types.StringValue("2025-01-01T00:00:00Z"),
	}
	stateM, planM := base, base
	stateM.FlavorID = types.StringValue("cache.small")
	planM.FlavorID = types.StringValue("cache.large")
	state := buildRedisInstanceState(t, stateM)
	plan := buildRedisInstancePlan(t, planM)

	updateResp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("flavor resize update failed: %v", updateResp.Diagnostics.Errors())
	}
	if resizeBody.FlavorID != "cache.large" {
		t.Errorf("expected resize to flavor cache.large, got %q", resizeBody.FlavorID)
	}
	if resizeBody.StorageGB != 0 {
		t.Errorf("a flavor resize must not send storageGb, got %d", resizeBody.StorageGB)
	}
	if putCalled {
		t.Error("PUT must be skipped when only flavor changed")
	}
}

// A storage_gb decrease is rejected before any API call (Cinder volumes cannot shrink).
func TestUpdateStorageShrinkRejected(t *testing.T) {
	c := client.NewClient("http://127.0.0.1:1", "test-key") // no request expected
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 10 * time.Millisecond, pollTimeout: 5 * time.Second}

	base := RedisInstanceModel{
		ID: types.StringValue("redis-123"), Name: types.StringValue("r"), Version: types.StringValue("7.2"),
		FlavorID: types.StringValue("cache.small"), VPCID: types.StringValue("vpc-1"), SubnetID: types.StringValue("sn-1"),
		PersistenceMode: types.StringValue("rdb"), EvictionPolicy: types.StringValue("noeviction"),
		Status: types.StringValue("running"), CreatedAt: types.StringValue("2025-01-01T00:00:00Z"),
	}
	stateM, planM := base, base
	stateM.StorageGB = types.Int64Value(20)
	planM.StorageGB = types.Int64Value(10)
	state := buildRedisInstanceState(t, stateM)
	plan := buildRedisInstancePlan(t, planM)

	updateResp := resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &updateResp)
	if !updateResp.Diagnostics.HasError() {
		t.Fatal("expected a storage-shrink rejection error")
	}
}

// --- resize verdict tests (the 01a03e62 gap): the 202 operation IS the
// resize's verdict; the 200 {"status":"resizing"} ack is only the fallback. ---

// TestUpdateStorageResizeWaitsForTheOperation: the resize 202 used to be
// discarded and a status-poll decided — a poll that can satisfy itself on the
// still-current `running` before the saga moves the instance to `resizing`,
// and that never sees a resize that FAILS. It is now polled to completion.
func TestUpdateStorageResizeWaitsForTheOperation(t *testing.T) {
	polled := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "user-1", "tenantId": "t-1"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-1/caches/redis-1/resize":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"operationId":"op-resize","status":"resizing"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/operations/op-resize":
			polled++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"operationId": "op-resize", "status": "completed", "resourceType": "cache",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/caches/redis-1":
			_ = json.NewEncoder(w).Encode(apiRedisInstance{ID: "redis-1", Name: "redis", Status: "running", StorageGB: 40})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "NOT_FOUND", "message": "not found"})
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client())) // pragma: allowlist secret
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 5 * time.Millisecond}

	resp, err := r.client.Post(context.Background(), r.client.TenantPath("/caches/redis-1/resize"), apiResizeRedisInstanceRequest{StorageGB: 40})
	if err != nil {
		t.Fatalf("resize POST failed: %v", err)
	}
	if err := r.awaitResize(context.Background(), "redis-1", resp, 200*time.Millisecond); err != nil {
		t.Fatalf("resize whose operation completed must succeed: %v", err)
	}
	if polled == 0 {
		t.Fatal("a 202 resize verdict must be waited on, not discarded")
	}
}

// TestUpdateStorageResizeOperationRefusedSurfaces: the operation reached
// terminal failure — the resize did NOT happen and the error must say so with
// the platform's own words.
func TestUpdateStorageResizeOperationRefusedSurfaces(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "user-1", "tenantId": "t-1"})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tenants/t-1/caches/redis-1/resize":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"operationId":"op-resize","status":"resizing"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/operations/op-resize":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"operationId": "op-resize", "status": "failed", "resourceType": "cache",
				"errorCode": "invalid", "error": "storage can only grow",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/t-1/caches/redis-1":
			_ = json.NewEncoder(w).Encode(apiRedisInstance{ID: "redis-1", Name: "redis", Status: "running", StorageGB: 20})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "NOT_FOUND", "message": "not found"})
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client())) // pragma: allowlist secret
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 5 * time.Millisecond}

	resp, err := r.client.Post(context.Background(), r.client.TenantPath("/caches/redis-1/resize"), apiResizeRedisInstanceRequest{StorageGB: 40})
	if err != nil {
		t.Fatalf("resize POST failed: %v", err)
	}
	err = r.awaitResize(context.Background(), "redis-1", resp, 200*time.Millisecond)
	if err == nil {
		t.Fatal("a refused resize operation must fail the update, not report success")
	}
	var opErr *client.OperationError
	if !errors.As(err, &opErr) {
		t.Fatalf("the wait must surface the typed OperationError, got: %T %v", err, err)
	}
	if opErr.Message != "storage can only grow" {
		t.Errorf("expected the workflow's prose, got: %s", err.Error())
	}
}

// --- create-timeout orphan contract (adopt-as-tracked) ---

// TestCreateWaitTimeoutAdopts: the create 202's operation never completes inside
// the provider's wait, but the instance exists — the sweep adopts exactly the
// instance this apply produced (name + created-after-apply-start + type), and
// the post-adoption read-persist writes a tracked state row.
func TestCreateWaitTimeoutAdopts(t *testing.T) {
	// The handler runs on one goroutine per connection, so the flag is atomic.
	var listed atomic.Bool
	now := time.Now().UTC().Format(time.RFC3339)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case r.Method == http.MethodPost && p == "/v1/tenants/t-1/caches":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-1"})
		case p == "/v1/tenants/t-1/operations/op-1" && !listed.Load():
			// Running forever: the wait gives up, the classification reads the
			// operation again (still not terminal → UNKNOWN arm → the sweep).
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-1", Status: "running"})
		case p == "/v1/tenants/t-1/caches":
			listed.Store(true)
			_ = json.NewEncoder(w).Encode(apiRedisInstanceList{Instances: []apiInstanceRef{
				{ID: "redis-fresh", Name: "test-redis", Type: "redis", CreatedAt: now},
				// A same-named VALKEY sibling must never be adopted.
				{ID: "valkey-fresh", Name: "test-redis", Type: "valkey", CreatedAt: now},
				// An older same-name instance predates this apply.
				{ID: "redis-stale", Name: "test-redis", Type: "redis", CreatedAt: "2020-01-01T00:00:00Z"},
			}})
		case p == "/v1/tenants/t-1/caches/redis-fresh":
			// The adoption's honest read: the platform's row, running.
			_ = json.NewEncoder(w).Encode(apiRedisInstance{
				ID: "redis-fresh", Name: "test-redis", TypeVersion: "7.2",
				FlavorID: "cache.small", VPCID: "vpc-1", SubnetID: "sn-1",
				Status: "running", Port: 6379, CreatedAt: now,
			})
		case strings.HasSuffix(p, "/events"):
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, p)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client())) // pragma: allowlist secret
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 10 * time.Millisecond, pollTimeout: 300 * time.Millisecond}

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		Name:     types.StringValue("test-redis"),
		Version:  types.StringValue("7.2"),
		FlavorID: types.StringValue("cache.small"),
		VPCID:    types.StringValue("vpc-1"),
		SubnetID: types.StringValue("sn-1"),
	})
	createResp := resource.CreateResponse{State: emptyRedisInstanceState(t)}
	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &createResp)

	if createResp.Diagnostics.HasError() {
		t.Fatalf("an adopted create must carry the adoption warning, not an error: %v", createResp.Diagnostics.Errors())
	}
	if len(createResp.Diagnostics.Warnings()) == 0 {
		t.Fatal("the adoption must be visible as a warning")
	}

	var result RedisInstanceModel
	if diags := createResp.State.Get(context.Background(), &result); diags.HasError() {
		t.Fatalf("read back adopted state: %v", diags.Errors())
	}
	if result.ID.ValueString() != "redis-fresh" {
		t.Errorf("adopted id = %q, want redis-fresh (the apply's own instance)", result.ID.ValueString())
	}
	if result.Status.ValueString() != "running" {
		t.Errorf("adopted status = %q, want running (the honest read)", result.Status.ValueString())
	}
}

// TestCreateOperationRefused: a terminal-FAILED operation is the platform's own
// no — nothing was created, the refused arm says so, and re-applying is safe.
func TestCreateOperationRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case r.Method == http.MethodPost && p == "/v1/tenants/t-1/caches":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-2"})
		case p == "/v1/tenants/t-1/operations/op-2":
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-2", Status: "failed", Error: "flavor not available in zone"})
		case strings.HasSuffix(p, "/events"):
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, p)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client())) // pragma: allowlist secret
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 10 * time.Millisecond, pollTimeout: 300 * time.Millisecond}

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		Name:     types.StringValue("test-redis"),
		Version:  types.StringValue("7.2"),
		FlavorID: types.StringValue("cache.small"),
		VPCID:    types.StringValue("vpc-1"),
		SubnetID: types.StringValue("sn-1"),
	})
	createResp := resource.CreateResponse{State: emptyRedisInstanceState(t)}
	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &createResp)

	if !createResp.Diagnostics.HasError() {
		t.Fatal("a refused create must error, naming the platform's reason")
	}
	found := false
	for _, e := range createResp.Diagnostics.Errors() {
		if strings.Contains(e.Summary(), "Refused By The Platform") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected the refused-arm diagnostic, got: %v", createResp.Diagnostics.Errors())
	}
	if !createResp.State.Raw.IsNull() {
		t.Error("a refused create must not record state")
	}
}

// TestCreateWaitTimeoutVerifiedAbsent: the sweep found nothing matching this
// apply — the verified-absence arm: an error, no state, re-apply is safe.
func TestCreateWaitTimeoutVerifiedAbsent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case r.Method == http.MethodPost && p == "/v1/tenants/t-1/caches":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-3"})
		case p == "/v1/tenants/t-1/operations/op-3":
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-3", Status: "running"})
		case p == "/v1/tenants/t-1/caches":
			_ = json.NewEncoder(w).Encode(apiRedisInstanceList{})
		case strings.HasSuffix(p, "/events"):
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, p)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client())) // pragma: allowlist secret
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 10 * time.Millisecond, pollTimeout: 300 * time.Millisecond}

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		Name:     types.StringValue("test-redis"),
		Version:  types.StringValue("7.2"),
		FlavorID: types.StringValue("cache.small"),
		VPCID:    types.StringValue("vpc-1"),
		SubnetID: types.StringValue("sn-1"),
	})
	createResp := resource.CreateResponse{State: emptyRedisInstanceState(t)}
	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &createResp)

	if !createResp.Diagnostics.HasError() {
		t.Fatal("verified absence must error")
	}
	found := false
	for _, e := range createResp.Diagnostics.Errors() {
		if strings.Contains(e.Summary(), "Verified Absent") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected the verified-absent diagnostic, got: %v", createResp.Diagnostics.Errors())
	}
	if !createResp.State.Raw.IsNull() {
		t.Error("verified absence must not record state")
	}
}

// TestCreateWaitTimeoutTypelessRowNotAdopted: the type discriminator fails
// CLOSED — a listing row whose type is empty is never adopted, even when name
// and floor match (adopting the wrong object outranks adopting none).
func TestCreateWaitTimeoutTypelessRowNotAdopted(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	var sawList atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case r.Method == http.MethodPost && p == "/v1/tenants/t-1/caches":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-4"})
		case p == "/v1/tenants/t-1/operations/op-4":
			_ = json.NewEncoder(w).Encode(client.Operation{OperationID: "op-4", Status: "running"})
		case p == "/v1/tenants/t-1/caches":
			sawList.Store(true)
			// Only a type-less same-name row: must NOT be adopted.
			_ = json.NewEncoder(w).Encode(apiRedisInstanceList{Instances: []apiInstanceRef{
				{ID: "redis-ghost", Name: "test-redis", Type: "", CreatedAt: now},
			}})
		case strings.HasSuffix(p, "/events"):
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, p)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := client.NewClient(server.URL, "test-key", client.WithHTTPClient(server.Client())) // pragma: allowlist secret
	c.SetTenantIDForTest("t-1")
	r := &redisInstanceResource{client: c, pollInterval: 10 * time.Millisecond, pollTimeout: 300 * time.Millisecond}

	plan := buildRedisInstancePlan(t, RedisInstanceModel{
		Name:     types.StringValue("test-redis"),
		Version:  types.StringValue("7.2"),
		FlavorID: types.StringValue("cache.small"),
		VPCID:    types.StringValue("vpc-1"),
		SubnetID: types.StringValue("sn-1"),
	})
	createResp := resource.CreateResponse{State: emptyRedisInstanceState(t)}
	r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &createResp)

	if !sawList.Load() {
		t.Fatal("the sweep never listed the family")
	}
	if !createResp.Diagnostics.HasError() {
		t.Fatal("a type-less candidate must not be adopted — the sweep must refuse")
	}
	found := false
	for _, e := range createResp.Diagnostics.Errors() {
		if strings.Contains(e.Summary(), "Verified Absent") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected verified absence, got: %v", createResp.Diagnostics.Errors())
	}
	if !createResp.State.Raw.IsNull() {
		t.Error("a refused adoption must not record state")
	}
}
