package security

import (
	"testing"

	"backend/internal/store"
)

func TestDailyQuotaRefund(t *testing.T) {
	quota := NewDailyQuotaTracker(2)
	pid := "user-1"
	if !quota.CheckAndDeduct(pid) || !quota.CheckAndDeduct(pid) {
		t.Fatal("first two deducts should pass")
	}
	if quota.CheckAndDeduct(pid) {
		t.Fatal("third deduct should fail because limit is 2")
	}
	quota.Refund(pid)
	if !quota.CheckAndDeduct(pid) {
		t.Fatal("deduct after one refund should pass")
	}
	if quota.CheckAndDeduct(pid) {
		t.Fatal("limit should be hit again after re-deduct")
	}
	// 回补两次、只扣过一次时计数不低于 0：之后仍能扣满 2 次。
	quota2 := NewDailyQuotaTracker(2)
	quota2.CheckAndDeduct(pid)
	quota2.Refund(pid)
	quota2.Refund(pid)
	if !quota2.CheckAndDeduct(pid) || !quota2.CheckAndDeduct(pid) {
		t.Fatal("refund must not drive the counter below zero")
	}
}

func TestCloudBudgetRefund(t *testing.T) {
	tracker := NewCloudBudgetTracker(3, 2)
	pid := "user-1"
	if !tracker.CheckAndDeduct(pid) || !tracker.CheckAndDeduct(pid) {
		t.Fatal("first two deducts should pass")
	}
	if tracker.CheckAndDeduct(pid) {
		t.Fatal("third deduct should fail because per-principal limit is 2")
	}
	tracker.Refund(pid)
	if !tracker.CheckAndDeduct(pid) {
		t.Fatal("deduct after one refund should pass")
	}
}

func TestDailyQuotaRefundWithStore(t *testing.T) {
	s, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	quota := NewDailyQuotaTracker(2).WithStore(s)
	pid := "user-1"
	if !quota.CheckAndDeduct(pid) || !quota.CheckAndDeduct(pid) {
		t.Fatal("first two deducts should pass")
	}
	if quota.CheckAndDeduct(pid) {
		t.Fatal("third deduct should fail because limit is 2")
	}
	quota.Refund(pid)
	if !quota.CheckAndDeduct(pid) {
		t.Fatal("deduct after one store-backed refund should pass")
	}
}

func TestCloudBudgetRefundWithStore(t *testing.T) {
	s, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tracker := NewCloudBudgetTracker(3, 2).WithStore(s)
	pid := "user-1"
	if !tracker.CheckAndDeduct(pid) || !tracker.CheckAndDeduct(pid) {
		t.Fatal("first two deducts should pass")
	}
	if tracker.CheckAndDeduct(pid) {
		t.Fatal("third deduct should fail because per-principal limit is 2")
	}
	tracker.Refund(pid)
	if !tracker.CheckAndDeduct(pid) {
		t.Fatal("deduct after one store-backed refund should pass")
	}
}
