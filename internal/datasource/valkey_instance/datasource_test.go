package valkey_instance

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/client"
	"go.frostmoln.internal/terraform-provider-frostmoln/internal/maintwindow"
)

func TestNewDataSource(t *testing.T) {
	ds := NewDataSource()
	if ds == nil {
		t.Fatal("expected non-nil data source")
	}
}

func TestMetadata(t *testing.T) {
	ds := NewDataSource()
	req := datasource.MetadataRequest{ProviderTypeName: "frostmoln"}
	var resp datasource.MetadataResponse
	ds.Metadata(context.Background(), req, &resp)
	if resp.TypeName != "frostmoln_valkey_instance" {
		t.Errorf("expected type name frostmoln_valkey_instance, got %s", resp.TypeName)
	}
}

func TestSchema(t *testing.T) {
	ds := NewDataSource()
	var resp datasource.SchemaResponse
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	expectedAttrs := []string{
		"id", "name", "version", "flavor_id", "vpc_id", "subnet_id",
		"persistence_mode", "eviction_policy", "status", "private_ip", "port",
		"admin_username", "created_at", "updated_at",
	}
	for _, attr := range expectedAttrs {
		if _, ok := resp.Schema.Attributes[attr]; !ok {
			t.Errorf("expected attribute %q in schema", attr)
		}
	}
	idAttr := resp.Schema.Attributes["id"].(schema.StringAttribute)
	if !idAttr.Required {
		t.Error("expected id to be required")
	}
}

func TestConfigureNilProviderData(t *testing.T) {
	ds := &valkeyInstanceDataSource{}
	var resp datasource.ConfigureResponse
	ds.Configure(context.Background(), datasource.ConfigureRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Errorf("expected no errors, got %v", resp.Diagnostics.Errors())
	}
}

func TestConfigureWrongType(t *testing.T) {
	ds := &valkeyInstanceDataSource{}
	var resp datasource.ConfigureResponse
	ds.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: "not-a-client"}, &resp)
	if !resp.Diagnostics.HasError() {
		t.Error("expected error for wrong type")
	}
}

// --- helpers ---

func newTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/me", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(client.UserProfile{ID: "user-1", TenantID: "tenant-1"})
	})
	mux.HandleFunc("/", handler)
	return httptest.NewServer(mux)
}

func configureDS(t *testing.T, ds datasource.DataSource, c *client.Client) {
	t.Helper()
	dc, ok := ds.(datasource.DataSourceWithConfigure)
	if !ok {
		t.Fatal("datasource does not implement DataSourceWithConfigure")
	}
	var resp datasource.ConfigureResponse
	dc.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: c}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("configure failed: %v", resp.Diagnostics.Errors())
	}
}

func getDSSchema(t *testing.T) datasource.SchemaResponse {
	t.Helper()
	ds := NewDataSource()
	var resp datasource.SchemaResponse
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	return resp
}

func configVal(t *testing.T, id string) tftypes.Value {
	t.Helper()
	schemaResp := getDSSchema(t)
	tfType := schemaResp.Schema.Type().TerraformType(context.Background())
	return tftypes.NewValue(tfType, map[string]tftypes.Value{
		"id":                 tftypes.NewValue(tftypes.String, id),
		"name":               tftypes.NewValue(tftypes.String, nil),
		"version":            tftypes.NewValue(tftypes.String, nil),
		"flavor_id":          tftypes.NewValue(tftypes.String, nil),
		"vpc_id":             tftypes.NewValue(tftypes.String, nil),
		"subnet_id":          tftypes.NewValue(tftypes.String, nil),
		"persistence_mode":   tftypes.NewValue(tftypes.String, nil),
		"eviction_policy":    tftypes.NewValue(tftypes.String, nil),
		"status":             tftypes.NewValue(tftypes.String, nil),
		"private_ip":         tftypes.NewValue(tftypes.String, nil),
		"port":               tftypes.NewValue(tftypes.Number, nil),
		"admin_username":     tftypes.NewValue(tftypes.String, nil),
		"created_at":         tftypes.NewValue(tftypes.String, nil),
		"maintenance_window": tftypes.NewValue(maintwindow.TerraformType(), nil),
		"image_version":      tftypes.NewValue(tftypes.String, nil),
		"updated_at":         tftypes.NewValue(tftypes.String, nil),
		"tags":               tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
		"require_tls":        tftypes.NewValue(tftypes.Bool, nil),
		"tls_enabled":        tftypes.NewValue(tftypes.Bool, nil),
		"hostname":           tftypes.NewValue(tftypes.String, nil),
		"tls_port":           tftypes.NewValue(tftypes.Number, nil),
	})
}

func TestReadByID(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/tenant-1/caches/valkey-1" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(apiValkeyInstance{
				ID:              "valkey-1",
				Name:            "my-valkey",
				Type:            "valkey",
				TypeVersion:     "8.0",
				FlavorID:        "cache.small",
				VPCID:           "vpc-1",
				SubnetID:        "sn-1",
				PersistenceMode: "rdb",
				EvictionPolicy:  "noeviction",
				Status:          "running",
				PrivateIP:       "10.0.1.8",
				Port:            6379,
				AdminUsername:   "default",
				CreatedAt:       "2025-01-01T00:00:00Z",
				UpdatedAt:       "2025-01-02T00:00:00Z",
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("Configure failed: %v", err)
	}

	ds := NewDataSource()
	configureDS(t, ds, c)
	schemaResp := getDSSchema(t)

	ctx := context.Background()
	readReq := datasource.ReadRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: configVal(t, "valkey-1")},
	}
	var readResp datasource.ReadResponse
	readResp.State = tfsdk.State{Schema: schemaResp.Schema}

	ds.Read(ctx, readReq, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read failed: %v", readResp.Diagnostics.Errors())
	}

	var state valkeyInstanceModel
	readResp.State.Get(ctx, &state)

	if state.ID.ValueString() != "valkey-1" {
		t.Errorf("expected ID valkey-1, got %s", state.ID.ValueString())
	}
	if state.Name.ValueString() != "my-valkey" {
		t.Errorf("expected Name my-valkey, got %s", state.Name.ValueString())
	}
	if state.Version.ValueString() != "8.0" {
		t.Errorf("expected Version 8.0, got %s", state.Version.ValueString())
	}
	if state.FlavorID.ValueString() != "cache.small" {
		t.Errorf("expected FlavorID cache.small, got %s", state.FlavorID.ValueString())
	}
	if state.Port.ValueInt64() != 6379 {
		t.Errorf("expected Port 6379, got %d", state.Port.ValueInt64())
	}
	if state.AdminUsername.ValueString() != "default" {
		t.Errorf("expected AdminUsername default, got %s", state.AdminUsername.ValueString())
	}
}

func TestReadByIDNullableFieldsEmpty(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/tenants/tenant-1/caches/valkey-2" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(apiValkeyInstance{
				ID:              "valkey-2",
				Name:            "minimal",
				Type:            "valkey",
				TypeVersion:     "8.0",
				FlavorID:        "cache.small",
				VPCID:           "vpc-1",
				SubnetID:        "sn-1",
				PersistenceMode: "rdb",
				EvictionPolicy:  "noeviction",
				Status:          "provisioning",
				CreatedAt:       "2025-01-01T00:00:00Z",
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("Configure failed: %v", err)
	}

	ds := NewDataSource()
	configureDS(t, ds, c)
	schemaResp := getDSSchema(t)

	ctx := context.Background()
	readReq := datasource.ReadRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: configVal(t, "valkey-2")},
	}
	var readResp datasource.ReadResponse
	readResp.State = tfsdk.State{Schema: schemaResp.Schema}

	ds.Read(ctx, readReq, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read failed: %v", readResp.Diagnostics.Errors())
	}

	var state valkeyInstanceModel
	readResp.State.Get(ctx, &state)

	if !state.PrivateIP.IsNull() {
		t.Error("expected null private_ip")
	}
	if !state.Port.IsNull() {
		t.Error("expected null port")
	}
	if !state.AdminUsername.IsNull() {
		t.Error("expected null admin_username")
	}
	if !state.UpdatedAt.IsNull() {
		t.Error("expected null updated_at")
	}
}

func TestReadAPIError(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code": "INTERNAL_ERROR", "message": "server error",
		})
	})
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("Configure failed: %v", err)
	}

	ds := NewDataSource()
	configureDS(t, ds, c)
	schemaResp := getDSSchema(t)

	ctx := context.Background()
	readReq := datasource.ReadRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: configVal(t, "valkey-err")},
	}
	var readResp datasource.ReadResponse
	readResp.State = tfsdk.State{Schema: schemaResp.Schema}

	ds.Read(ctx, readReq, &readResp)
	if !readResp.Diagnostics.HasError() {
		t.Error("expected error for API failure")
	}
}

func TestReadBadResponseBody(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("not json"))
	})
	defer server.Close()

	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("Configure failed: %v", err)
	}

	ds := NewDataSource()
	configureDS(t, ds, c)
	schemaResp := getDSSchema(t)

	ctx := context.Background()
	readReq := datasource.ReadRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: configVal(t, "valkey-bad")},
	}
	var readResp datasource.ReadResponse
	readResp.State = tfsdk.State{Schema: schemaResp.Schema}

	ds.Read(ctx, readReq, &readResp)
	if !readResp.Diagnostics.HasError() {
		t.Error("expected error for bad response body")
	}
}

// Phase 4d: a TLS-required instance reads back with no plaintext port, its TLS port and
// hostname; a pre-TLS one with its port and false/false/null/null.
func TestReadTLS(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/tenants/tenant-1/caches/v-tls":
			_ = json.NewEncoder(w).Encode(apiValkeyInstance{ID: "v-tls", Name: "s", Type: "valkey", Status: "running",
				RequireTLS: true, TLSEnabled: true, Hostname: "s.cache.prod.omkcmw.ck4to7f6.fm.internal", TLSPort: 6380})
		default:
			_ = json.NewEncoder(w).Encode(apiValkeyInstance{ID: "v-old", Name: "o", Type: "valkey", Status: "running", Port: 6379})
		}
	})
	defer server.Close()
	c := client.NewClient(server.URL, "test-key") // pragma: allowlist secret
	if err := c.Configure(context.Background()); err != nil {
		t.Fatalf("Configure failed: %v", err)
	}
	for id, want := range map[string][4]string{
		"v-tls": {"<null>", "6380", "true", "s.cache.prod.omkcmw.ck4to7f6.fm.internal"},
		"v-old": {"6379", "<null>", "false", "<null>"},
	} {
		ds := NewDataSource()
		configureDS(t, ds, c)
		schemaResp := getDSSchema(t)
		var readResp datasource.ReadResponse
		readResp.State = tfsdk.State{Schema: schemaResp.Schema}
		ds.Read(context.Background(), datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: configVal(t, id)}}, &readResp)
		if readResp.Diagnostics.HasError() {
			t.Fatalf("%s: %v", id, readResp.Diagnostics)
		}
		var st valkeyInstanceModel
		readResp.State.Get(context.Background(), &st)
		got := [4]string{st.Port.String(), st.TLSPort.String(), st.RequireTLS.String(), strings.Trim(st.Hostname.String(), `"`)}
		if got != want {
			t.Errorf("%s: port/tls_port/require_tls/hostname = %v, want %v", id, got, want)
		}
	}
}
