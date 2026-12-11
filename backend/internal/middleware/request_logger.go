package middleware

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// LogEntry 是一行结构化请求日志：stdout（docker logs）与内存环形缓冲共用同一份数据。
// 字段白名单制——只记这些字段，绝不记图片 base64、API Key、Bearer Token、
// client_config、提示词文本与带查询串的完整 URL。
type LogEntry struct {
	TS             string `json:"ts"`
	RequestID      string `json:"request_id"`
	Method         string `json:"method"`
	Route          string `json:"route"`
	Status         int    `json:"status"`
	ErrorCode      string `json:"error_code,omitempty"`
	Principal      string `json:"principal,omitempty"`
	DurationMs     int64  `json:"duration_ms"`
	Model          string `json:"model,omitempty"`
	ReqBytes       int64  `json:"req_bytes"`
	RespBytes      int    `json:"resp_bytes"`
	TokenPresent   bool   `json:"token_present"`
	Origin         string `json:"origin,omitempty"` // 仅 401/403 时记（便于诊断 CORS 白名单问题）
	UpstreamStatus int    `json:"upstream_status,omitempty"` // 仅 /tryon 模型调用失败时
	UpstreamDetail string `json:"upstream_detail,omitempty"` // 已截断 200 字符 + 脱敏的上游错误短文本
}

// DefaultRequestLogMaxLines 是环形缓冲的默认容量（与 config.example.yaml 的 logging.maxLines 一致）。
const DefaultRequestLogMaxLines = 500

// logRingBuffer 是固定容量的内存环形缓冲：满了就丢最旧的行。
type logRingBuffer struct {
	mu      sync.Mutex
	entries []LogEntry
	cap     int
}

func newLogRingBuffer(capacity int) *logRingBuffer {
	if capacity <= 0 {
		capacity = DefaultRequestLogMaxLines
	}
	return &logRingBuffer{cap: capacity}
}

func (b *logRingBuffer) Append(e LogEntry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entries = append(b.entries, e)
	if len(b.entries) > b.cap {
		// 丢掉最旧的溢出部分（只保留最近 cap 行）。
		b.entries = append([]LogEntry(nil), b.entries[len(b.entries)-b.cap:]...)
	}
}

// Recent 返回最新的 n 行（按时间倒序：最新的一条在最前）。
func (b *logRingBuffer) Recent(n int) []LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n <= 0 || n > len(b.entries) {
		n = len(b.entries)
	}
	out := make([]LogEntry, 0, n)
	for i := len(b.entries) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, b.entries[i])
	}
	return out
}

func (b *logRingBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.entries)
}

var requestLogBuffer = newLogRingBuffer(DefaultRequestLogMaxLines)

// InitRequestLogBuffer 在启动时按配置重建环形缓冲（须在挂载 RequestLogger 之前调用）。
func InitRequestLogBuffer(maxLines int) {
	requestLogBuffer = newLogRingBuffer(maxLines)
}

// RecentLogEntries 返回缓冲里最新的 n 行（倒序）。
func RecentLogEntries(n int) []LogEntry {
	return requestLogBuffer.Recent(n)
}

// RequestLogBufferLen 返回缓冲当前行数。
func RequestLogBufferLen() int {
	return requestLogBuffer.Len()
}

// AppendLogEntry 直接往缓冲里写一行（供测试与特殊调用方使用；生产路径走中间件）。
func AppendLogEntry(e LogEntry) {
	requestLogBuffer.Append(e)
}

// RequestLogger 是请求日志中间件：挂在 RequestID 之后、CORS 之前，
// 用 defer 记录——下游 handler 即使调 r.ExitAll()（如 WriteAPIError），
// defer 里的记录逻辑仍会在 panic 展开时执行，状态码与错误码不会丢。
func RequestLogger(r *ghttp.Request) {
	start := time.Now()
	var reqBytes int64
	if r.Request != nil && r.Request.ContentLength > 0 {
		reqBytes = r.Request.ContentLength
	}
	defer func() {
		recordRequestLog(r, start, reqBytes)
	}()
	r.Middleware.Next()
}

func recordRequestLog(r *ghttp.Request, start time.Time, reqBytes int64) {
	route := routeLabel(r.URL.Path)
	if route == "/static" {
		// 图库静态资源（页面/图片/JS）不进日志：浏览图库几分钟
		// 就会把 500 行环形缓冲挤满，真正要查的 /tryon 记录全被顶掉。
		return
	}
	status := r.Response.Status
	if status == 0 {
		status = http.StatusOK
	}
	entry := LogEntry{
		TS:           time.Now().UTC().Format(time.RFC3339),
		RequestID:    GetRequestID(r),
		Method:       r.Method,
		Route:        route,
		Status:       status,
		DurationMs:   time.Since(start).Milliseconds(),
		ReqBytes:     reqBytes,
		RespBytes:    r.Response.BufferLength(),
		TokenPresent: r.Header.Get("Authorization") != "",
	}
	if v := r.GetCtxVar(CtxErrorCode); !v.IsEmpty() {
		entry.ErrorCode = v.String()
	}
	if v := r.GetCtxVar(CtxPrincipalID); !v.IsEmpty() {
		entry.Principal = v.String()
	}
	if v := r.GetCtxVar(CtxLogModel); !v.IsEmpty() {
		entry.Model = v.String()
	}
	if v := r.GetCtxVar(CtxUpstreamStatus); !v.IsEmpty() {
		entry.UpstreamStatus = v.Int()
	}
	if v := r.GetCtxVar(CtxUpstreamDetail); !v.IsEmpty() {
		entry.UpstreamDetail = v.String()
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		entry.Origin = r.Header.Get("Origin")
	}
	requestLogBuffer.Append(entry)
	if line, err := json.Marshal(entry); err == nil {
		g.Log().Info(r.Context(), string(line))
	}
}

// routeLabel 把原始 path 归一成固定路由名：绝不把 ID、文件名拼进路由，
// 否则日志里会出现无限多种路由值。静态资源统一归为 /static（由调用方跳过）。
func routeLabel(path string) string {
	switch path {
	case "/healthz", "/readyz", "/metrics", "/tryon", "/tryon/providers/health",
		"/comfyui/health", "/hello",
		"/api/v1/logs/recent", "/api/v1/config", "/api/v1/history":
		return path
	case "/api/v1/auth/login", "/api/v1/auth/status", "/api/v1/auth/logout",
		"/api/v1/auth/logout-all", "/api/v1/auth/change-password":
		return "/api/v1/auth"
	}
	switch {
	case strings.HasPrefix(path, "/api/v1/history/"):
		return "/api/v1/history/:id"
	case strings.HasPrefix(path, "/api/v1/tryon/jobs"):
		return "/api/v1/tryon/jobs"
	case strings.HasPrefix(path, "/api/v1/garments"):
		return "/api/v1/garments"
	case strings.HasPrefix(path, "/api/v1/voice/"):
		return "/api/v1/voice"
	case path == "/", strings.HasPrefix(path, "/assets/"),
		strings.HasSuffix(path, ".js"), strings.HasSuffix(path, ".css"),
		strings.HasSuffix(path, ".html"), strings.HasSuffix(path, ".png"),
		strings.HasSuffix(path, ".jpg"), strings.HasSuffix(path, ".jpeg"),
		strings.HasSuffix(path, ".webp"), strings.HasSuffix(path, ".svg"),
		strings.HasSuffix(path, ".ico"):
		return "/static"
	default:
		return "/other"
	}
}
