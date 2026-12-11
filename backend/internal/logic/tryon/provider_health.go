package tryon

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var providerHealthAliases = []string{"gemini", "doubao", "gpt-image", "comfyui", "comfyui-qwen", "comfyui-h3"}

type ProviderHealthCheck struct {
	Alias      string
	Provider   string
	Model      string
	Local      bool
	Configured bool
	Reachable  bool
	Message    string
}

func CheckImageProviders(ctx context.Context) []ProviderHealthCheck {
	return checkImageProviders(ctx, nil)
}

// CheckImageProvidersWithPersonal 与 CheckImageProviders 相同，但已登录会话的
// 个人模型配置会覆盖对应别名的检查（Key 只在服务端用，不出响应）。
// 这样“测试连接”的结果才与该用户实际能生成的模型一致。
func CheckImageProvidersWithPersonal(ctx context.Context, personal *ModelConfig) []ProviderHealthCheck {
	return checkImageProviders(ctx, personal)
}

func checkImageProviders(ctx context.Context, personal *ModelConfig) []ProviderHealthCheck {
	results := make([]ProviderHealthCheck, 0, len(providerHealthAliases))
	for _, alias := range providerHealthAliases {
		results = append(results, checkImageProvider(ctx, alias, personal))
	}
	return results
}

// providerAliasForProvider 把个人配置的协议名映到前端下拉框的别名。
func providerAliasForProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "gemini", "google":
		return "gemini"
	case "openai":
		return "gpt-image"
	case "doubao":
		return "doubao"
	case "comfyui":
		return "comfyui"
	default:
		return ""
	}
}

func checkImageProvider(ctx context.Context, alias string, personal *ModelConfig) ProviderHealthCheck {
	result := ProviderHealthCheck{Alias: alias, Message: "模型配置不存在"}
	// 个人配置优先：只覆盖与之对应的别名，其余别名仍查服务端预设。
	isPersonal := false
	var cfg *ModelConfig
	if personal != nil && providerAliasForProvider(personal.Provider) == alias {
		cfg = &ModelConfig{
			Name:     alias,
			Provider: personal.Provider,
			APIKey:   personal.APIKey,
			BaseURL:  personal.BaseURL,
			Model:    personal.Model,
		}
		isPersonal = true
	} else {
		cfg = loadModelConfigCandidate(ctx, alias)
	}
	if cfg == nil {
		return result
	}
	result.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	result.Model = strings.TrimSpace(cfg.Model)
	result.Local = result.Provider == "comfyui"

	// 个人配置走生成时的同一套 URL 规则（云端须 HTTPS、禁内网地址）；
	// 服务端预设是运维者自己的选择，内网 HTTP 端点（如 tailnet 上的 flow2api）
	// 生成时可用，健康检查不应谎报不可用。
	if err := validateProviderHealthConfig(cfg, !isPersonal); err != nil {
		result.Message = err.Error()
		return result
	}
	result.Configured = true

	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if result.Local {
		if err := NewComfyUI(cfg).Health(checkCtx); err != nil {
			result.Message = "本地 ComfyUI 或固定工作流不可用"
			return result
		}
		result.Reachable = true
		result.Message = "本地 ComfyUI 与固定工作流可用"
		return result
	}

	// 探针客户端与生成时的规则一致：服务端预设（运维者自己的端点，
	// 含内网 HTTP）用不受限客户端；个人配置用受限客户端（禁内网地址）。
	// 此前这里恒用受限客户端，内网端点永远探不通，与生成行为不一致。
	// 探针超时固定 10 秒（不再复用生成超时）。
	client := newModelHTTPClient(isPersonal, 10*time.Second)
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	status, err := probeCloudImageProvider(checkCtx, cfg, client)
	if err != nil {
		result.Message = "云端模型服务不可达"
		return result
	}
	result.Reachable, result.Message = classifyProviderHealthStatus(status)
	return result
}

// validateProviderHealthConfig 校验健康检查用的模型配置。
// allowPrivateHTTP 为 true 时（服务端预设），云端模型允许 http(s) 指向
// 回环/内网地址——运维者自己的内网端点（如 tailnet 上的 flow2api）生成时
// 可用，健康检查不应谎报不可用；公网地址仍须 HTTPS。
// 为 false 时（个人配置），与生成时的规则一致：云端须 HTTPS 且禁内网地址。
func validateProviderHealthConfig(cfg *ModelConfig, allowPrivateHTTP bool) error {
	if cfg == nil || strings.TrimSpace(cfg.Model) == "" {
		return fmt.Errorf("模型名称未配置")
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider != "comfyui" && strings.TrimSpace(cfg.APIKey) == "" {
		return fmt.Errorf("API Key 未配置")
	}
	u, err := url.Parse(strings.TrimSpace(cfg.BaseURL))
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("模型服务地址无效")
	}
	if provider == "comfyui" {
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("ComfyUI 地址协议无效")
		}
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return fmt.Errorf("ComfyUI 只允许本机回环地址")
		}
		return nil
	}
	if u.Scheme != "https" {
		if allowPrivateHTTP && isLoopbackOrPrivateHost(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("云端模型必须使用 HTTPS")
	}
	return nil
}

func isLoopbackOrPrivateHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		// IsPrivate 只含 RFC 1918，CGNAT 100.64.0.0/10（RFC 6598，如 Tailscale
		// 100.x 地址）须显式判断，否则 tailnet 端点会被误判为公网。
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || inCGNATRange(ip)
	}
	return false
}

var cgnatRange = func() *net.IPNet {
	_, n, _ := net.ParseCIDR("100.64.0.0/10")
	return n
}()

func inCGNATRange(ip net.IP) bool {
	return cgnatRange != nil && cgnatRange.Contains(ip)
}

func probeCloudImageProvider(ctx context.Context, cfg *ModelConfig, client *http.Client) (int, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	modelPath := url.PathEscape(strings.TrimSpace(cfg.Model))
	requestURL := baseURL + "/models/" + modelPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return 0, err
	}
	if strings.EqualFold(cfg.Provider, "gemini") || strings.EqualFold(cfg.Provider, "google") {
		req.Header.Set("x-goog-api-key", cfg.APIKey)
	} else {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func classifyProviderHealthStatus(status int) (bool, string) {
	switch {
	case status >= 200 && status < 300:
		return true, "凭据、端点与模型查询可用"
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return false, "云端凭据无效或无模型权限"
	case status == http.StatusNotFound || status == http.StatusMethodNotAllowed:
		return true, "服务可达，但供应商不支持无生成模型查询"
	case status == http.StatusTooManyRequests:
		return true, "服务可达，但当前受到供应商限流"
	case status >= 300 && status < 500:
		return true, "服务可达，但模型查询未确认"
	default:
		return false, "云端模型服务暂不可用"
	}
}
