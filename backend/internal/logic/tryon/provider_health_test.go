package tryon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidateProviderHealthConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  *ModelConfig
		// allowPrivateHTTP：服务端预设为 true（内网 HTTP 端点可用），个人配置为 false。
		allowPrivateHTTP bool
		ok               bool
	}{
		{"cloud https", &ModelConfig{Provider: "gemini", APIKey: "test-key", BaseURL: "https://example.invalid/v1", Model: "image-model"}, false, true},
		{"cloud http rejected", &ModelConfig{Provider: "openai", APIKey: "test-key", BaseURL: "http://example.invalid/v1", Model: "image-model"}, false, false},
		{"cloud key required", &ModelConfig{Provider: "doubao", BaseURL: "https://example.invalid/v1", Model: "image-model"}, false, false},
		{"local loopback", &ModelConfig{Provider: "comfyui", BaseURL: "http://127.0.0.1:8188", Model: "workflow"}, false, true},
		{"remote comfy rejected", &ModelConfig{Provider: "comfyui", BaseURL: "https://example.invalid", Model: "workflow"}, false, false},
		{"credential in url rejected", &ModelConfig{Provider: "openai", APIKey: "test-key", BaseURL: "https://user@example.invalid/v1", Model: "image-model"}, false, false},
		// 服务端预设：内网 HTTP 端点（如 tailnet 上的 flow2api）生成时可用，健康检查应放行。
		{"server http cgnat allowed", &ModelConfig{Provider: "gemini", APIKey: "test-key", BaseURL: "http://100.114.169.85:38000/v1beta", Model: "image-model"}, true, true},
		{"server http rfc1918 allowed", &ModelConfig{Provider: "gemini", APIKey: "test-key", BaseURL: "http://192.168.1.10:8080/v1beta", Model: "image-model"}, true, true},
		{"server http public still rejected", &ModelConfig{Provider: "gemini", APIKey: "test-key", BaseURL: "http://example.invalid/v1", Model: "image-model"}, true, false},
		// 个人配置：与生成规则一致，内网 HTTP 仍拒绝（生成时 NewGeneratorFromClientConfig 会拦）。
		{"personal http private rejected", &ModelConfig{Provider: "gemini", APIKey: "test-key", BaseURL: "http://100.114.169.85:38000/v1beta", Model: "image-model"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateProviderHealthConfig(tc.cfg, tc.allowPrivateHTTP)
			if (err == nil) != tc.ok {
				t.Fatalf("ok=%v, got error %v", tc.ok, err)
			}
		})
	}
}

func TestProviderAliasForProvider(t *testing.T) {
	for provider, want := range map[string]string{
		"gemini": "gemini", "google": "gemini", "openai": "gpt-image",
		"doubao": "doubao", "comfyui": "comfyui", "unknown": "",
	} {
		if got := providerAliasForProvider(provider); got != want {
			t.Fatalf("provider %q: got %q want %q", provider, got, want)
		}
	}
}

func TestCheckImageProviderUsesPersonalConfig(t *testing.T) {
	// doubao 在沙箱 config.yaml 里有默认模型名、无 Key：无个人配置时
	// 校验报“API Key 未配置”（configured=false）；本用例假设测试环境
	// 未设 ARK_API_KEY（与本包其他测试一致）。
	plain := checkImageProvider(context.Background(), "doubao", nil)
	if plain.Configured {
		t.Fatalf("without personal config: configured=%v message=%q", plain.Configured, plain.Message)
	}
	// 有个人配置时用个人 cfg 检查：校验通过（configured=true），
	// 探针打到 example.invalid 失败 → 不可达（不生成、不泄露 Key）。
	withPersonal := checkImageProvider(context.Background(), "doubao", &ModelConfig{
		Provider: "doubao", APIKey: "test-key",
		BaseURL: "https://example.invalid/v1", Model: "seedream-model",
	})
	if !withPersonal.Configured || withPersonal.Reachable {
		t.Fatalf("with personal config: configured=%v reachable=%v message=%q",
			withPersonal.Configured, withPersonal.Reachable, withPersonal.Message)
	}
	// 个人配置只覆盖对应别名，不影响其他别名。
	other := checkImageProvider(context.Background(), "gemini", &ModelConfig{
		Provider: "doubao", APIKey: "test-key",
		BaseURL: "https://example.invalid/v1", Model: "seedream-model",
	})
	if other.Provider == "doubao" {
		t.Fatalf("personal doubao config leaked into gemini check: %+v", other)
	}
}

func TestProbeCloudImageProviderUsesAuthWithoutGeneration(t *testing.T) {
	for _, provider := range []string{"gemini", "openai"} {
		t.Run(provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/models/image-model" {
					t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if provider == "gemini" && r.Header.Get("x-goog-api-key") != "test-key" {
					t.Fatal("missing Gemini auth header")
				}
				if provider == "openai" && r.Header.Get("Authorization") != "Bearer test-key" {
					t.Fatal("missing bearer auth header")
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			status, err := probeCloudImageProvider(context.Background(), &ModelConfig{
				Provider: provider,
				APIKey:   "test-key",
				BaseURL:  server.URL + "/v1",
				Model:    "image-model",
			}, server.Client())
			if err != nil || status != http.StatusOK {
				t.Fatalf("status=%d err=%v", status, err)
			}
		})
	}
}

func TestClassifyProviderHealthStatusDoesNotExposeResponseBodies(t *testing.T) {
	for _, tc := range []struct {
		status    int
		reachable bool
	}{
		{http.StatusOK, true},
		{http.StatusUnauthorized, false},
		{http.StatusNotFound, true},
		{http.StatusTooManyRequests, true},
		{http.StatusBadGateway, false},
	} {
		reachable, message := classifyProviderHealthStatus(tc.status)
		if reachable != tc.reachable || message == "" {
			t.Fatalf("status=%d reachable=%v message=%q", tc.status, reachable, message)
		}
	}
}
