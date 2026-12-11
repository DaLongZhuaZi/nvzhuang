package tryon

import (
	"testing"

	"backend/internal/store"
)

// TestCostAckRoundTrip（阶段 3 A17）：当日首次费用确认按 principal 记 meta，
// 当天有效、换 principal 无效；无 store 时不拦（测试 fallback）。
func TestCostAckRoundTrip(t *testing.T) {
	st, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if hasCostAckToday(st, "site-user") {
		t.Fatal("no ack recorded yet")
	}
	if err := recordCostAckToday(st, "site-user"); err != nil {
		t.Fatal(err)
	}
	if !hasCostAckToday(st, "site-user") {
		t.Fatal("ack should be recorded for today")
	}
	if hasCostAckToday(st, "other-user") {
		t.Fatal("ack must be per-principal")
	}
	if !hasCostAckToday(nil, "site-user") {
		t.Fatal("nil store must not block")
	}
	if err := recordCostAckToday(nil, "site-user"); err != nil {
		t.Fatal(err)
	}
	v, err := st.MetaGet("cost_ack_date:site-user")
	if err != nil {
		t.Fatal(err)
	}
	if v != todayUTC() {
		t.Fatalf("meta value = %q, want %q", v, todayUTC())
	}
}
