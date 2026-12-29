package commands

import (
	"clustta/internal/agent/planning"
	"clustta/internal/agent/scope"
	"context"
	"errors"
	"testing"
	"time"
)

func TestExecutePreparedScopedRejectsScopeMismatchAndMissing(t *testing.T) {
	plan := planning.Plan{
		ID:        "scoped-plan-1",
		Command:   "batch_change_status",
		AccountID: "acc-1",
		Studio:    "studio-a",
		ProjectID: "proj-1",
		CreatedAt: time.Now(),
		Scope:     scope.Result{Request: scope.Request{Source: "selection"}},
		Changes:   []planning.Change{{Valid: true}},
	}
	planStore.Put(plan)
	defer planStore.Take(plan.ID)

	_, err := ExecutePreparedScoped(context.Background(), "acc-1", "studio-a", "proj-1", "", "batch_change_status", "missing", nil)
	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("missing plan error = %v, want ErrPlanNotFound", err)
	}

	_, err = ExecutePreparedScoped(context.Background(), "acc-2", "studio-a", "proj-1", "", "batch_change_status", plan.ID, nil)
	if !errors.Is(err, ErrPlanScopeMismatch) {
		t.Fatalf("wrong account error = %v, want ErrPlanScopeMismatch", err)
	}

	_, err = ExecutePreparedScoped(context.Background(), "acc-1", "studio-b", "proj-1", "", "batch_change_status", plan.ID, nil)
	if !errors.Is(err, ErrPlanScopeMismatch) {
		t.Fatalf("wrong studio error = %v, want ErrPlanScopeMismatch", err)
	}

	_, err = ExecutePreparedScoped(context.Background(), "acc-1", "studio-a", "proj-2", "", "batch_change_status", plan.ID, nil)
	if !errors.Is(err, ErrPlanScopeMismatch) {
		t.Fatalf("wrong project error = %v, want ErrPlanScopeMismatch", err)
	}
}

func TestPlanStoreExpiresStalePlans(t *testing.T) {
	store := planning.NewStore()
	store.Put(planning.Plan{
		ID:        "expired-plan",
		Command:   "batch_rename",
		CreatedAt: time.Now().Add(-20 * time.Minute),
	})
	if _, ok := store.Get("expired-plan"); ok {
		t.Fatal("expected expired plan to be pruned")
	}
}
