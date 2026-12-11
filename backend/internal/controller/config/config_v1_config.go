package config

import (
	"context"
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "backend/api/config/v1"
	"backend/internal/auth"
	"backend/internal/middleware"
	"backend/internal/security"
	"backend/internal/store"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 {
	return &ControllerV1{}
}

var validProviders = map[string]bool{
	"gemini": true, "openai": true, "doubao": true, "comfyui": true,
}

func toConfigRes(cfg *store.UserConfig, last4 string, keySet bool) *v1.ConfigRes {
	return &v1.ConfigRes{
		Model:     cfg.Model,
		UseCustom: cfg.UseCustom,
		Provider:  cfg.Provider,
		BaseURL:   cfg.BaseURL,
		ModelName: cfg.ModelName,
		Theme:     cfg.Theme,
		Lang:      cfg.Lang,
		Compress:  cfg.Compress,
		APIKey:    v1.ConfigAPIKey{Set: keySet, Last4: last4},
	}
}

func loadConfigRes(svc *auth.Service) (*v1.ConfigRes, error) {
	cfg, err := svc.Store().GetUserConfig()
	if err != nil {
		return nil, err
	}
	last4, set, err := svc.PersonalKeyLast4()
	if err != nil {
		return nil, err
	}
	return toConfigRes(cfg, last4, set), nil
}

// GetConfig 读服务端配置（Key 只返回脱敏值）。
func (c *ControllerV1) GetConfig(ctx context.Context, req *v1.GetConfigReq) (res *v1.ConfigRes, err error) {
	svc := auth.GetService()
	if svc == nil {
		return nil, nil
	}
	res, err = loadConfigRes(svc)
	if err != nil {
		r := ghttp.RequestFromCtx(ctx)
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	return res, nil
}

// validatePersonalURL 校验个人模型 Base URL：必须是 http/https、无账号、无查询串、无片段。
// 回环/内网地址不在这里拦（使用时 NewGeneratorFromClientConfig 会再校验一次）。
func validatePersonalURL(raw string) bool {
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return true
}

// PutConfig 整份替换服务端配置；apiKey 非空时才更新 Key。
func (c *ControllerV1) PutConfig(ctx context.Context, req *v1.PutConfigReq) (res *v1.ConfigRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	svc := auth.GetService()
	if svc == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if req.Provider != "" && !validProviders[strings.ToLower(strings.TrimSpace(req.Provider))] {
		middleware.WriteAPIError(r, security.NewAPIError(400, 40002, "INVALID_PROVIDER", "不支持的协议类型"))
		return nil, nil
	}
	if req.UseCustom && !validProviders[strings.ToLower(strings.TrimSpace(req.Provider))] {
		middleware.WriteAPIError(r, security.NewAPIError(400, 40002, "INVALID_PROVIDER", "不支持的协议类型"))
		return nil, nil
	}
	if req.BaseURL != "" && !validatePersonalURL(req.BaseURL) {
		middleware.WriteAPIError(r, security.NewAPIError(400, 40003, "INVALID_BASE_URL", "Base URL 必须是有效的 HTTP/HTTPS 地址"))
		return nil, nil
	}
	if len(req.ModelName) > 200 || strings.ContainsAny(req.ModelName, "\r\n\t ?#%\\") {
		middleware.WriteAPIError(r, security.NewAPIError(400, 40004, "INVALID_MODEL", "模型名格式不正确"))
		return nil, nil
	}

	cfg, err := svc.Store().GetUserConfig()
	if err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if req.Model != "" {
		cfg.Model = req.Model
	}
	cfg.UseCustom = req.UseCustom
	if req.Provider != "" {
		cfg.Provider = strings.ToLower(strings.TrimSpace(req.Provider))
	}
	if req.BaseURL != "" {
		cfg.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	}
	if req.ModelName != "" {
		cfg.ModelName = strings.TrimSpace(req.ModelName)
	}
	if req.Theme == "light" || req.Theme == "dark" {
		cfg.Theme = req.Theme
	}
	if req.Lang == "zh" || req.Lang == "en" {
		cfg.Lang = req.Lang
	}
	cfg.Compress = req.Compress

	if strings.TrimSpace(req.APIKey) != "" {
		if len(req.APIKey) > 4096 {
			middleware.WriteAPIError(r, security.NewAPIError(400, 40005, "INVALID_API_KEY", "API Key 过长"))
			return nil, nil
		}
		if err := svc.SetPersonalKey(strings.TrimSpace(req.APIKey)); err != nil {
			middleware.WriteAPIError(r, security.ErrProviderError)
			return nil, nil
		}
	}
	if err := svc.Store().PutUserConfig(cfg); err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	res, err = loadConfigRes(svc)
	if err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	return res, nil
}

// DeleteAPIKey 清除已存的个人模型 Key。
func (c *ControllerV1) DeleteAPIKey(ctx context.Context, req *v1.DeleteAPIKeyReq) (res *v1.DeleteAPIKeyRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	svc := auth.GetService()
	if svc == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if err := svc.SetPersonalKey(""); err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	return &v1.DeleteAPIKeyRes{Cleared: true}, nil
}

func strField(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func boolField(m map[string]any, key string) bool {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

// ImportConfig 一次性导入浏览器 localStorage 里的旧设置
//（paipiange.tryon.settings.v1 的内容）。backendUrl/backendToken 会被忽略；
// 主题/语言/压缩偏好不在旧设置里，不覆盖服务端现有值。
func (c *ControllerV1) ImportConfig(ctx context.Context, req *v1.ImportConfigReq) (res *v1.ImportConfigRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	svc := auth.GetService()
	if svc == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	m := req.Settings
	if m == nil {
		middleware.WriteAPIError(r, security.NewAPIError(400, 40006, "INVALID_SETTINGS", "导入的设置为空"))
		return nil, nil
	}
	cfg, err := svc.Store().GetUserConfig()
	if err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if p := strField(m, "provider"); validProviders[strings.ToLower(strings.TrimSpace(p))] {
		cfg.Provider = strings.ToLower(strings.TrimSpace(p))
	}
	if b := strField(m, "baseUrl"); b != "" && validatePersonalURL(b) {
		cfg.BaseURL = strings.TrimRight(strings.TrimSpace(b), "/")
	}
	if mn := strField(m, "model"); mn != "" && len(mn) <= 200 {
		cfg.ModelName = strings.TrimSpace(mn)
	}
	cfg.UseCustom = boolField(m, "useCustom")
	if key := strField(m, "apiKey"); strings.TrimSpace(key) != "" && len(key) <= 4096 {
		if err := svc.SetPersonalKey(strings.TrimSpace(key)); err != nil {
			middleware.WriteAPIError(r, security.ErrProviderError)
			return nil, nil
		}
	}
	if err := svc.Store().PutUserConfig(cfg); err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	return &v1.ImportConfigRes{Imported: true}, nil
}
