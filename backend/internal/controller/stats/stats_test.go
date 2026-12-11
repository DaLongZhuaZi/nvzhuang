package stats

import (
	"testing"
	"time"

	"backend/internal/security"
	"backend/internal/store"
)

// TestBuildStats（阶段 3 A18）：当日聚合、成功平均耗时、剩余额度、
// 额度来源与分模型分布。
func TestBuildStats(t *testing.T) {
	st, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	today := dayStart.Add(3 * time.Hour).UnixMilli()
	for _, rec := range []*store.Generation{
		{ID: "st-1", CreatedAt: today, Principal: "site-user", Model: "gemini", Status: "success", DurationMs: 2000},
		{ID: "st-2", CreatedAt: today, Principal: "site-user", Model: "gemini", Status: "failed", ErrorCode: "50001", DurationMs: 300},
		{ID: "st-3", CreatedAt: today, Principal: "site-user", Model: "doubao", Status: "success", DurationMs: 4000},
	} {
		if err := st.InsertGeneration(rec); err != nil {
			t.Fatal(err)
		}
	}
	svc := &security.Service{
		Config:             security.DefaultSecurityConfig(),
		Store:              st,
		DailyQuotaTracker:  security.NewDailyQuotaTracker(100).WithStore(st),
		CloudBudgetTracker: security.NewCloudBudgetTracker(100, 20).WithStore(st),
	}
	// 先扣 2 次云端预算，剩余额度应为 18/98。
	if !svc.CloudBudgetTracker.CheckAndDeduct("site-user") || !svc.CloudBudgetTracker.CheckAndDeduct("site-user") {
		t.Fatal("deduct should pass")
	}
	res, err := BuildStats(svc, "site-user", now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Date != dayStart.Format("2006-01-02") {
		t.Fatalf("date = %q", res.Date)
	}
	if res.Total != 3 || res.Success != 2 || res.Failed != 1 {
		t.Fatalf("totals = %+v", res)
	}
	if res.AvgDurationMs != 3000 {
		t.Fatalf("avg = %d, want 3000", res.AvgDurationMs)
	}
	if res.RemainingDaily != 18 || res.RemainingGlobal != 98 {
		t.Fatalf("remaining = (%d, %d), want (18, 98)", res.RemainingDaily, res.RemainingGlobal)
	}
	if res.QuotaSource != "sqlite" {
		t.Fatalf("quota_source = %q, want sqlite", res.QuotaSource)
	}
	if res.DailyQuotaLimit != 100 || res.CloudDailyLimit != 20 || res.CloudGlobalLimit != 100 {
		t.Fatalf("limits = %+v", res)
	}
	if len(res.Models) != 2 {
		t.Fatalf("models = %+v", res.Models)
	}
}
