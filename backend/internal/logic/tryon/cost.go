package tryon

import (
	"context"
	"fmt"
	"strings"
)

// IsCloudGeneration classifies a request before it consumes the cloud budget.
// Browser-provided configurations are always cloud-only because private/local endpoints are rejected.
func IsCloudGeneration(ctx context.Context, alias string, clientConfig *ModelConfig) (bool, error) {
	if clientConfig != nil {
		if _, err := NewGeneratorFromClientConfig(clientConfig); err != nil {
			return false, err
		}
		return true, nil
	}
	alias = strings.TrimSpace(alias)
	if alias == "" {
		alias = "gemini"
	}
	cfg := loadModelConfigCandidate(ctx, alias)
	if cfg == nil {
		return false, fmt.Errorf("模型 %s 未配置", alias)
	}
	return !strings.EqualFold(strings.TrimSpace(cfg.Provider), "comfyui"), nil
}

// ProviderForAlias 返回服务端配置里某模型别名的协议名（小写，如 gemini/openai/doubao/comfyui），
// 未配置返回 ""（阶段 3 A4：失败记录补服务端解析出的 provider）。
// 不含 Key/Base URL，只返回协议名，可安全进日志与历史记录。
func ProviderForAlias(ctx context.Context, alias string) string {
	cfg := loadModelConfigCandidate(ctx, strings.TrimSpace(alias))
	if cfg == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(cfg.Provider))
}
