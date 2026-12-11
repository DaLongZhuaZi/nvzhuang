package tryon

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeGenerator 按预设的错误序列返回结果，供重试逻辑测试。
type fakeGenerator struct {
	name  string
	errs  []error
	calls int
}

func (f *fakeGenerator) Name() string { return f.name }

func (f *fakeGenerator) Generate(ctx context.Context, personB64, garmentB64, prompt, size string) (string, error) {
	f.calls++
	if f.calls-1 < len(f.errs) && f.errs[f.calls-1] != nil {
		return "", f.errs[f.calls-1]
	}
	return "result-b64", nil
}

func TestNewModelHTTPClientTimeout(t *testing.T) {
	if c := newModelHTTPClient(false, 0); c.Timeout != defaultCloudModelTimeout {
		t.Fatalf("timeout 0: got %v want %v", c.Timeout, defaultCloudModelTimeout)
	}
	if c := newModelHTTPClient(false, -time.Second); c.Timeout != defaultCloudModelTimeout {
		t.Fatalf("timeout -1s: got %v want %v", c.Timeout, defaultCloudModelTimeout)
	}
	if c := newModelHTTPClient(false, 45*time.Second); c.Timeout != 45*time.Second {
		t.Fatalf("timeout 45s: got %v want 45s", c.Timeout)
	}
	if c := newModelHTTPClient(false, 900*time.Second); c.Timeout != 900*time.Second {
		t.Fatalf("timeout 900s (comfyui): got %v want 900s", c.Timeout)
	}
}

func TestIsRetryableGenerateError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"502 上游错误可重试", NewUpstreamError("gemini", 502, "bad gateway"), true},
		{"503 上游错误可重试", NewUpstreamError("gemini", 503, "unavailable"), true},
		{"504 上游错误可重试", NewUpstreamError("gemini", 504, "timeout"), true},
		{"400 上游错误不重试", NewUpstreamError("gemini", 400, "bad request"), false},
		{"500 上游错误不重试", NewUpstreamError("gemini", 500, "internal"), false},
		{"传输超时可重试", newModelTransportError(context.DeadlineExceeded), true},
		{"取消不重试", newModelTransportError(context.Canceled), false},
		{"普通错误不重试", errors.New("boom"), false},
		{"nil 不重试", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRetryableGenerateError(tc.err); got != tc.want {
				t.Fatalf("isRetryableGenerateError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestGenerateWithRetryRetriesOnceOn502(t *testing.T) {
	gen := &fakeGenerator{name: "gemini", errs: []error{NewUpstreamError("gemini", 502, "bad gateway")}}
	got, err := generateWithRetry(context.Background(), gen, "p", "g", "prompt", "1024x1536")
	if err != nil || got != "result-b64" {
		t.Fatalf("got %q err %v, want result-b64 nil", got, err)
	}
	if gen.calls != 2 {
		t.Fatalf("calls = %d, want 2（只重试 1 次）", gen.calls)
	}
}

func TestGenerateWithRetryNoRetryOnNonRetryable(t *testing.T) {
	gen := &fakeGenerator{name: "gemini", errs: []error{NewUpstreamError("gemini", 400, "bad request")}}
	if _, err := generateWithRetry(context.Background(), gen, "p", "g", "prompt", "1024x1536"); err == nil {
		t.Fatal("expected error")
	}
	if gen.calls != 1 {
		t.Fatalf("calls = %d, want 1（不可重试错误不重试）", gen.calls)
	}
}

func TestGenerateWithRetryNoRetryWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	gen := &fakeGenerator{name: "gemini", errs: []error{NewUpstreamError("gemini", 502, "bad gateway")}}
	if _, err := generateWithRetry(ctx, gen, "p", "g", "prompt", "1024x1536"); err == nil {
		t.Fatal("expected error")
	}
	if gen.calls != 1 {
		t.Fatalf("calls = %d, want 1（已取消不重试）", gen.calls)
	}
}

func TestGenerateWithRetrySkipsComfyUI(t *testing.T) {
	gen := &fakeGenerator{name: "comfyui", errs: []error{NewUpstreamError("comfyui", 502, "bad gateway")}}
	if _, err := generateWithRetry(context.Background(), gen, "p", "g", "prompt", "1024x1536"); err == nil {
		t.Fatal("expected error")
	}
	if gen.calls != 1 {
		t.Fatalf("calls = %d, want 1（ComfyUI 不整体重试）", gen.calls)
	}
}
