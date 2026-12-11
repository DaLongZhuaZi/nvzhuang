package logs

import (
	"context"
	"testing"

	v1 "backend/api/logs/v1"
	"backend/internal/middleware"
)

func newRecentReq(limit int) *v1.LogsRecentReq {
	return &v1.LogsRecentReq{Limit: limit}
}

func TestRecentClampsLimitAndReturnsNewestFirst(t *testing.T) {
	middleware.InitRequestLogBuffer(500)
	defer middleware.InitRequestLogBuffer(middleware.DefaultRequestLogMaxLines)
	for i := 1; i <= 5; i++ {
		middleware.AppendLogEntry(middleware.LogEntry{RequestID: "req-" + string(rune('0'+i)), Status: 200})
	}
	c := NewV1()

	// limit=0 应回落到默认 100（不报错，返回全部 5 行）。
	res, err := c.Recent(context.Background(), newRecentReq(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 5 || res.Total != 5 {
		t.Fatalf("应返回 5 行 total=5，实际 %d 行 total=%d", len(res.Entries), res.Total)
	}
	if res.Entries[0].RequestID != "req-5" {
		t.Fatalf("应倒序（最新在前），首条 %q", res.Entries[0].RequestID)
	}

	// limit 超上限 500 应回落到 100。
	res, err = c.Recent(context.Background(), newRecentReq(9999))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 5 {
		t.Fatalf("limit 越界应回落默认并返回 5 行，实际 %d", len(res.Entries))
	}

	// limit=2 只返回最新 2 行。
	res, err = c.Recent(context.Background(), newRecentReq(2))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 || res.Entries[0].RequestID != "req-5" || res.Entries[1].RequestID != "req-4" {
		t.Fatalf("limit=2 应返回最新 2 行: %+v", res.Entries)
	}
}
