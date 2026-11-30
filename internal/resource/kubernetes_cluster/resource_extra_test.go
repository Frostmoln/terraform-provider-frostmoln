package kubernetes_cluster

import (
	"context"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"go.frostmoln.internal/terraform-provider-frostmoln/internal/timeouts"
)

func TestGetPollDefaults(t *testing.T) {
	r := &kubernetesClusterResource{}
	if r.getPollInterval() != 10*time.Second {
		t.Errorf("expected default poll interval 10s, got %v", r.getPollInterval())
	}
	if r.getPollTimeout() != 30*time.Minute {
		t.Errorf("expected default poll timeout 30m, got %v", r.getPollTimeout())
	}
}

// TestResolveBudgetsDefaultsPinTodaysConstants pins the timeouts block's
// fallback: with no block configured, create and delete budget 30m and update
// 2h (an initial_node_pool scale-down drains, K8S-NODE-POOL-SCALE-DOWN-DRAIN-PLAN),
// and a test's pollTimeout injection still shrinks every default (the
// resolveBudgets seam keeps the harness working).
func TestResolveBudgetsDefaultsPinTodaysConstants(t *testing.T) {
	bare := (&kubernetesClusterResource{}).resolveBudgets(nil)
	if want := (timeouts.Budgets{Create: 30 * time.Minute, Update: 2 * time.Hour, Delete: 30 * time.Minute}); bare != want {
		t.Errorf("resolveBudgets(nil) = %+v, want %+v", bare, want)
	}

	r := &kubernetesClusterResource{pollTimeout: time.Second}
	if got := r.resolveBudgets(nil); got != timeouts.Uniform(time.Second) {
		t.Errorf("an injected pollTimeout must stay the default budget, got %+v", got)
	}
}

// TestTimeoutsBlockInSchema checks the schema carries the customer-tunable
// timeouts block with its three optional verbs.
func TestTimeoutsBlockInSchema(t *testing.T) {
	var schemaResp resource.SchemaResponse
	NewResource().Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	b, ok := schemaResp.Schema.Blocks["timeouts"]
	if !ok {
		t.Fatal("expected the timeouts block in the schema")
	}
	nested, ok := b.(schema.SingleNestedBlock)
	if !ok {
		t.Fatalf("timeouts must be a single nested block, got %T", b)
	}
	for _, verb := range []string{"create", "update", "delete"} {
		attr, ok := nested.Attributes[verb]
		if !ok {
			t.Errorf("expected the %s attribute in the timeouts block", verb)
			continue
		}
		if !attr.IsOptional() {
			t.Errorf("timeouts.%s must be optional", verb)
		}
	}
}
