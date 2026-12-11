package middleware

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"backend/internal/security"
)

func TestLogRingBufferCapAndOrder(t *testing.T) {
	InitRequestLogBuffer(3)
	defer InitRequestLogBuffer(DefaultRequestLogMaxLines)
	for i := 1; i <= 5; i++ {
		AppendLogEntry(LogEntry{RequestID: "req-" + string(rune('0'+i)), Status: 200})
	}
	if got := RequestLogBufferLen(); got != 3 {
		t.Fatalf("缓冲应只保留 3 行，实际 %d", got)
	}
	recent := RecentLogEntries(10)
	if len(recent) != 3 {
		t.Fatalf("Recent 应返回 3 行，实际 %d", len(recent))
	}
	// 倒序：最新在前；最旧的两行已被顶掉。
	if recent[0].RequestID != "req-5" || recent[1].RequestID != "req-4" || recent[2].RequestID != "req-3" {
		t.Fatalf("倒序错误: %+v", recent)
	}
	if got := RecentLogEntries(1); len(got) != 1 || got[0].RequestID != "req-5" {
		t.Fatalf("Recent(1) 应只返回最新一行: %+v", got)
	}
}

func TestRouteLabel(t *testing.T) {
	cases := map[string]string{
		"/tryon":                      "/tryon",
		"/api/v1/logs/recent":         "/api/v1/logs/recent",
		"/api/v1/config":              "/api/v1/config",
		"/api/v1/history":             "/api/v1/history",
		"/api/v1/history/abc123":      "/api/v1/history/:id",
		"/api/v1/history/abc/image":   "/api/v1/history/:id",
		"/api/v1/auth/login":          "/api/v1/auth",
		"/api/v1/auth/change-password": "/api/v1/auth",
		"/api/v1/voice/chat":          "/api/v1/voice",
		"/":                           "/static",
		"/index.html":                 "/static",
		"/assets/img/SPR-0001.webp":   "/static",
		"/assets/thumbs/a.webp":       "/static",
		"/data.js":                    "/static",
		"/healthz":                    "/healthz",
		"/some-unknown-path":          "/other",
	}
	for path, want := range cases {
		if got := routeLabel(path); got != want {
			t.Errorf("routeLabel(%q) = %q, want %q", path, got, want)
		}
	}
}

// TestRequestLoggerEndToEnd 起一个真实测试服务，验证：
// 401 经 WriteAPIError 后，日志行里有 error_code 与 origin，
// 且 Authorization 头的 Token 明文绝不出现在日志行里；静态请求不进缓冲。
func TestRequestLoggerEndToEnd(t *testing.T) {
	InitRequestLogBuffer(500)
	defer InitRequestLogBuffer(DefaultRequestLogMaxLines)

	s := g.Server("test-request-logger")
	s.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(RequestID, RequestLogger)
		group.ALL("/tryon", func(r *ghttp.Request) {
			WriteAPIError(r, security.ErrAuthInvalid)
		})
		group.ALL("/assets/img/a.webp", func(r *ghttp.Request) {
			r.Response.Write("fake-image")
		})
	})
	s.SetPort(0)
	_ = s.Start()
	defer s.Shutdown()
	addr := "http://127.0.0.1:" + strings.Split(s.GetListenedAddress(), ":")[1]

	client := &http.Client{}

	// 1. 带 Token 的 401 请求（Origin 为非法域，模拟跨域场景）。
	req, _ := http.NewRequest(http.MethodPost, addr+"/tryon", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer SECRET-TOKEN-1234567890abcdef")
	req.Header.Set("Origin", "http://evil.example.com")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("应返回 401，实际 %d", resp.StatusCode)
	}

	// 2. 静态请求不应进缓冲。
	resp2, err := client.Get(addr + "/assets/img/a.webp")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp2.Body)
	resp2.Body.Close()

	entries := RecentLogEntries(10)
	if len(entries) != 1 {
		t.Fatalf("缓冲应只有 1 行（静态请求跳过），实际 %d 行", len(entries))
	}
	e := entries[0]
	if e.Route != "/tryon" || e.Status != 401 {
		t.Fatalf("日志行路由/状态错误: %+v", e)
	}
	if e.ErrorCode != "AUTH_INVALID" {
		t.Fatalf("日志行应记 error_code=AUTH_INVALID，实际 %q", e.ErrorCode)
	}
	if e.Origin != "http://evil.example.com" {
		t.Fatalf("401 应记 origin，实际 %q", e.Origin)
	}
	if !e.TokenPresent {
		t.Fatalf("应记 token_present=true")
	}
	if e.RequestID == "" {
		t.Fatalf("日志行应有 request_id")
	}
	// 整行 JSON 里绝不能出现 Token 明文与 Authorization 头值。
	raw, _ := json.Marshal(e)
	if strings.Contains(string(raw), "SECRET-TOKEN-1234567890abcdef") {
		t.Fatalf("日志行泄露了 Token 明文: %s", raw)
	}
	if strings.Contains(string(raw), "evil.example.com") && e.Status != 401 && e.Status != 403 {
		t.Fatalf("origin 不应出现在非 401/403 行里")
	}
}

// TestLogEntryOmitsSensitiveFields 断言：即使调用方误把敏感值塞进字段，
// JSON 序列化也不会带上图片 base64（该字段根本不存在于结构里）。
func TestLogEntryOmitsSensitiveFields(t *testing.T) {
	e := LogEntry{
		RequestID: "req-x", Method: "POST", Route: "/tryon", Status: 200,
		UpstreamDetail: "sk-abcdefghij1234567890 truncated",
	}
	raw, _ := json.Marshal(e)
	s := string(raw)
	if strings.Contains(s, "base64") || strings.Contains(s, "image") {
		t.Fatalf("日志行不应含图片相关字段: %s", s)
	}
}
