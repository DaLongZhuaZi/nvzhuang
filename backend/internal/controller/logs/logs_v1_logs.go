package logs

import (
	"context"

	v1 "backend/api/logs/v1"
	"backend/internal/middleware"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 {
	return &ControllerV1{}
}

// Recent 返回内存环形缓冲里最近的请求日志（倒序）。
// 鉴权由全局 /api/v1/* 中间件保证（有效会话或 Bearer Token 二选一），
// 这里不再重复判断；返回的行本身就是已脱敏的日志行（不含图片、Key、Token）。
func (c *ControllerV1) Recent(ctx context.Context, req *v1.LogsRecentReq) (res *v1.LogsRecentRes, err error) {
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	entries := middleware.RecentLogEntries(limit)
	out := make([]*middleware.LogEntry, 0, len(entries))
	for i := range entries {
		e := entries[i]
		out = append(out, &e)
	}
	return &v1.LogsRecentRes{
		Entries: out,
		Total:   middleware.RequestLogBufferLen(),
	}, nil
}
