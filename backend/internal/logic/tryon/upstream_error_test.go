package tryon

import (
	"strings"
	"testing"
)

func TestNewUpstreamErrorTruncatesAndScrubs(t *testing.T) {
	longBody := strings.Repeat("x", 300) + " sk-abcdefghij1234567890 AIzaSyD1234567890abcdefghij"
	err := NewUpstreamError("gemini", 503, longBody)
	if len(err.Detail) > 203 { // 200 字符 + "..."
		t.Fatalf("Detail 应截断到 200 字符，实际 %d", len(err.Detail))
	}
	if strings.Contains(err.Detail, "sk-abcdefghij1234567890") || strings.Contains(err.Detail, "AIzaSyD1234567890abcdefghij") {
		t.Fatalf("Detail 应脱敏: %q", err.Detail)
	}
	// Error() 只返回稳定文本，不含上游原文。
	if strings.Contains(err.Error(), "xxx") || strings.Contains(err.Error(), "sk-") {
		t.Fatalf("Error() 不应含上游原文: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "503") || !strings.Contains(err.Error(), "gemini") {
		t.Fatalf("Error() 应含 provider 与状态码: %q", err.Error())
	}
	if err.StatusCode != 503 || err.Provider != "gemini" {
		t.Fatalf("字段错误: %+v", err)
	}
}

func TestUpstreamErrorShortDetailKept(t *testing.T) {
	err := NewUpstreamError("doubao", 429, "rate limited")
	if err.Detail != "rate limited" {
		t.Fatalf("短文本应原样保留: %q", err.Detail)
	}
}
