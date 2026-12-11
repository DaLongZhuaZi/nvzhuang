package security

import (
	"testing"

	"backend/internal/store"
)

// TestDailyQuotaPersistsAcrossRestart（阶段 3 A5）：计数落 SQLite，
// 换一个 tracker 实例（模拟重启）后当日计数仍在，不会超扣。
func TestDailyQuotaPersistsAcrossRestart(t *testing.T) {
	s, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pid := "site-user"
	first := NewDailyQuotaTracker(3).WithStore(s)
	if !first.CheckAndDeduct(pid) || !first.CheckAndDeduct(pid) {
		t.Fatal("first two deducts should pass")
	}
	if got := first.Remaining(pid); got != 1 {
		t.Fatalf("remaining after 2 deducts = %d, want 1", got)
	}
	// 模拟重启：新 tracker 实例接同一个 store。
	second := NewDailyQuotaTracker(3).WithStore(s)
	if got := second.Remaining(pid); got != 1 {
		t.Fatalf("remaining after restart = %d, want 1", got)
	}
	if !second.CheckAndDeduct(pid) {
		t.Fatal("third deduct after restart should pass")
	}
	if second.CheckAndDeduct(pid) {
		t.Fatal("fourth deduct should fail because limit is 3")
	}
	if got := second.Remaining(pid); got != 0 {
		t.Fatalf("remaining at limit = %d, want 0", got)
	}
}

// TestCloudBudgetPersistsAcrossRestart（阶段 3 A5）：云端预算两路计数
// （全局 + 单方）同样落 SQLite，重启后仍在。
func TestCloudBudgetPersistsAcrossRestart(t *testing.T) {
	s, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pid := "site-user"
	first := NewCloudBudgetTracker(10, 2).WithStore(s)
	if !first.CheckAndDeduct(pid) || !first.CheckAndDeduct(pid) {
		t.Fatal("first two deducts should pass")
	}
	d, g := first.Remaining(pid)
	if d != 0 || g != 8 {
		t.Fatalf("remaining = (%d, %d), want (0, 8)", d, g)
	}
	second := NewCloudBudgetTracker(10, 2).WithStore(s)
	if second.CheckAndDeduct(pid) {
		t.Fatal("third deduct after restart should fail because per-principal limit is 2")
	}
	d, g = second.Remaining(pid)
	if d != 0 || g != 8 {
		t.Fatalf("remaining after restart = (%d, %d), want (0, 8)", d, g)
	}
}

// TestRemainingMemoryFallback：无 store 时 Remaining 读内存计数。
func TestRemainingMemoryFallback(t *testing.T) {
	q := NewDailyQuotaTracker(2)
	if got := q.Remaining("u"); got != 2 {
		t.Fatalf("remaining = %d, want 2", got)
	}
	q.CheckAndDeduct("u")
	if got := q.Remaining("u"); got != 1 {
		t.Fatalf("remaining = %d, want 1", got)
	}
	c := NewCloudBudgetTracker(5, 2)
	d, g := c.Remaining("u")
	if d != 2 || g != 5 {
		t.Fatalf("remaining = (%d, %d), want (2, 5)", d, g)
	}
}
