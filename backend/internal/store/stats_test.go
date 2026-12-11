package store

import (
	"testing"
	"time"
)

func insertGenerationForStats(t *testing.T, s *Store, id string, createdAt int64, model, status string, durationMs int64) {
	t.Helper()
	rec := &Generation{
		ID: id, RequestID: "req-" + id, CreatedAt: createdAt,
		Principal: "site-user", Model: model, Status: status, DurationMs: durationMs,
	}
	if err := s.InsertGeneration(rec); err != nil {
		t.Fatalf("InsertGeneration: %v", err)
	}
}

// TestGenerationStats（阶段 3 A18）：按 UTC 自然日聚合，昨天的不计入；
// 成功平均耗时只算成功行；分模型分布正确。
func TestGenerationStats(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	today := dayStart.Add(2 * time.Hour).UnixMilli()
	yesterday := dayStart.Add(-2 * time.Hour).UnixMilli()
	insertGenerationForStats(t, s, "s1", today, "gemini", "success", 1000)
	insertGenerationForStats(t, s, "s2", today, "gemini", "success", 3000)
	insertGenerationForStats(t, s, "s3", today, "doubao", "failed", 500)
	insertGenerationForStats(t, s, "s4", today, "doubao", "cancelled", 200)
	insertGenerationForStats(t, s, "s5", yesterday, "gemini", "success", 9000)

	st, err := s.GenerationStats(dayStart.UnixMilli(), dayStart.Add(24*time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if st.Total != 4 || st.Success != 2 || st.Failed != 1 || st.Cancelled != 1 {
		t.Fatalf("totals = %+v, want total=4 success=2 failed=1 cancelled=1", st)
	}
	if st.AvgDurationMs != 2000 {
		t.Fatalf("avg = %d, want 2000", st.AvgDurationMs)
	}
	if len(st.ByModel) != 2 {
		t.Fatalf("byModel = %+v, want 2 models", st.ByModel)
	}
	byModel := map[string]ModelStat{}
	for _, m := range st.ByModel {
		byModel[m.Model] = m
	}
	if byModel["gemini"].Success != 2 || byModel["doubao"].Failed != 1 || byModel["doubao"].Cancelled != 1 {
		t.Fatalf("byModel = %+v", byModel)
	}
	// 空区间：全 0。
	empty, err := s.GenerationStats(dayStart.Add(48*time.Hour).UnixMilli(), dayStart.Add(72*time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if empty.Total != 0 || empty.AvgDurationMs != 0 || len(empty.ByModel) != 0 {
		t.Fatalf("empty range = %+v", empty)
	}
}
