package tryon

import (
	"context"
	"testing"
)

func TestIsCloudGenerationValidatesClientConfig(t *testing.T) {
	cloud, err := IsCloudGeneration(context.Background(), "", &ModelConfig{
		Provider: "gemini",
		APIKey:   "test-key",
		BaseURL:  "https://example.invalid/v1",
		Model:    "image-model",
	})
	if err != nil || !cloud {
		t.Fatalf("cloud=%v err=%v", cloud, err)
	}
	if _, err := IsCloudGeneration(context.Background(), "", &ModelConfig{
		Provider: "gemini",
		APIKey:   "test-key",
		BaseURL:  "http://127.0.0.1:8188",
		Model:    "image-model",
	}); err == nil {
		t.Fatal("client-provided loopback endpoint must be rejected before budget deduction")
	}
}

func TestIsCloudGenerationRecognizesConfiguredComfyUI(t *testing.T) {
	cloud, err := IsCloudGeneration(context.Background(), "comfyui", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cloud {
		t.Fatal("configured ComfyUI generation must not consume cloud budget")
	}
}

// TestProviderForAlias（阶段 3 A4）：服务端配置里的模型别名映到协议名；
// 未配置返回 ""。本用例依赖 manifest/config/config.yaml（由模板复制，
// 与 TestIsCloudGenerationRecognizesConfiguredComfyUI 相同前置条件）。
func TestProviderForAlias(t *testing.T) {
	cases := map[string]string{
		"gemini":      "gemini",
		"doubao":      "doubao",
		"gpt-image":   "openai",
		"comfyui":     "comfyui",
		"not-a-model": "",
	}
	for alias, want := range cases {
		if got := ProviderForAlias(context.Background(), alias); got != want {
			t.Fatalf("alias %q: got %q want %q", alias, got, want)
		}
	}
}
