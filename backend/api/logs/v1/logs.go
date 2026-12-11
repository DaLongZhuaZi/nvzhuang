package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"backend/internal/middleware"
)

// LogsRecentReq 最近请求日志（内存环形缓冲，倒序：最新的一条在最前）。
type LogsRecentReq struct {
	g.Meta `path:"/api/v1/logs/recent" method:"get" tags:"日志" summary:"最近请求日志"`
	Limit  int `json:"limit" d:"100" dc:"返回条数（1-500，默认 100）"`
}

// LogsRecentRes 最近请求日志。
type LogsRecentRes struct {
	Entries []*middleware.LogEntry `json:"entries"`
	Total   int                    `json:"total"`
}
