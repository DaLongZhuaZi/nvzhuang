package security

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"backend/internal/store"
)

type SecurityConfig struct {
	AuthRequired        bool              `json:"authRequired"`
	APIKeys             []string          `json:"apiKeys"`
	APIKeysEnv          string            `json:"apiKeysEnv"`
	TrustedOrigins      []string          `json:"trustedOrigins"`
	AllowPrivateNetwork bool              `json:"allowPrivateNetwork"`
	RateLimit           RateLimitConfig   `json:"rateLimit"`
	Concurrency         ConcurrencyConfig `json:"concurrency"`
	CostGuard           CostGuardConfig   `json:"costGuard"`
	// SitePasswordBcryptEnv 是站点密码 bcrypt hash 的环境变量名；
	// 首次启动时写入数据库，之后改密码走接口。
	SitePasswordBcryptEnv string `json:"sitePasswordBcryptEnv"`
}

type RateLimitConfig struct {
	RequestsPerMinute         int `json:"requestsPerMinute"`
	Burst                     int `json:"burst"`
	LimiterIdleMinutes        int `json:"limiterIdleMinutes"`
	DailyRequestsPerPrincipal int `json:"dailyRequestsPerPrincipal"`
}

type ConcurrencyConfig struct {
	Global       int `json:"global"`
	PerPrincipal int `json:"perPrincipal"`
}

type CostGuardConfig struct {
	RequireAcknowledgement bool `json:"requireAcknowledgement"`
	DailyCloudGlobal       int  `json:"dailyCloudGlobal"`
	DailyCloudPerPrincipal int  `json:"dailyCloudPerPrincipal"`
}

// HistoryConfig 是服务端历史保留策略（config.yaml 顶层 history: 一节）。
// 三项上限先到为准；每次成功写入后执行一次清理。
type HistoryConfig struct {
	MaxItems      int   `json:"maxItems"`
	RetentionDays int   `json:"retentionDays"`
	MaxDiskBytes  int64 `json:"maxDiskBytes"`
}

// DefaultHistoryConfig 是设计稿里的默认值：200 条 / 90 天 / 2GB。
func DefaultHistoryConfig() HistoryConfig {
	return HistoryConfig{MaxItems: 200, RetentionDays: 90, MaxDiskBytes: 2147483648}
}

// LoadHistorySettings 从 config.yaml 顶层 history: 一节读保留策略，
// 缺失或非法值时用默认值补齐（不报错，沿用本包其他配置节的兜底风格）。
func LoadHistorySettings(ctx context.Context) HistoryConfig {
	cfg := DefaultHistoryConfig()
	val, err := g.Cfg().Get(ctx, "history")
	if err != nil || val.IsEmpty() {
		return cfg
	}
	_ = val.Scan(&cfg)
	if cfg.MaxItems <= 0 {
		cfg.MaxItems = 200
	}
	if cfg.RetentionDays <= 0 {
		cfg.RetentionDays = 90
	}
	if cfg.MaxDiskBytes <= 0 {
		cfg.MaxDiskBytes = 2147483648
	}
	return cfg
}

// toStore 把配置节转成 store 层用的保留策略结构。
func (c HistoryConfig) toStore() store.HistorySettings {
	return store.HistorySettings{
		MaxItems:      c.MaxItems,
		RetentionDays: c.RetentionDays,
		MaxDiskBytes:  c.MaxDiskBytes,
	}
}

func DefaultSecurityConfig() *SecurityConfig {
	return &SecurityConfig{
		AuthRequired: true,
		APIKeysEnv:   "TRYON_API_KEYS",
		SitePasswordBcryptEnv: "NVZHUANG_SITE_PASSWORD_BCRYPT",
		TrustedOrigins: []string{
			"https://paipiange.github.io",
			"http://localhost:3000",
			"http://127.0.0.1:3000",
			"http://localhost:8080",
			"http://127.0.0.1:8080",
			"http://localhost:5173",
			"http://127.0.0.1:5173",
		},
		AllowPrivateNetwork: false,
		RateLimit: RateLimitConfig{
			RequestsPerMinute:         10,
			Burst:                     3,
			LimiterIdleMinutes:        30,
			DailyRequestsPerPrincipal: 100,
		},
		Concurrency: ConcurrencyConfig{
			Global:       2,
			PerPrincipal: 1,
		},
		CostGuard: CostGuardConfig{
			RequireAcknowledgement: true,
			DailyCloudGlobal:       100,
			DailyCloudPerPrincipal: 20,
		},
	}
}

func LoadSecurityConfig(ctx context.Context) (*SecurityConfig, error) {
	cfg := DefaultSecurityConfig()
	val, err := g.Cfg().Get(ctx, "security")
	if err != nil || val.IsEmpty() {
		return cfg, nil
	}

	if err := val.Scan(cfg); err != nil {
		return nil, err
	}

	if cfg.APIKeysEnv == "" {
		cfg.APIKeysEnv = "TRYON_API_KEYS"
	}
	if cfg.SitePasswordBcryptEnv == "" {
		cfg.SitePasswordBcryptEnv = "NVZHUANG_SITE_PASSWORD_BCRYPT"
	}
	cfg.CostGuard.RequireAcknowledgement = g.Cfg().MustGet(ctx, "security.costGuard.requireAcknowledgement", true).Bool()
	if len(cfg.TrustedOrigins) == 0 {
		cfg.TrustedOrigins = []string{
			"https://paipiange.github.io",
			"http://localhost:3000",
			"http://127.0.0.1:3000",
			"http://localhost:8080",
			"http://127.0.0.1:8080",
			"http://localhost:5173",
			"http://127.0.0.1:5173",
		}
	}
	if cfg.RateLimit.RequestsPerMinute <= 0 {
		cfg.RateLimit.RequestsPerMinute = 10
	}
	if cfg.RateLimit.Burst <= 0 {
		cfg.RateLimit.Burst = 3
	}
	if cfg.RateLimit.LimiterIdleMinutes <= 0 {
		cfg.RateLimit.LimiterIdleMinutes = 30
	}
	if cfg.RateLimit.DailyRequestsPerPrincipal <= 0 {
		cfg.RateLimit.DailyRequestsPerPrincipal = 100
	}
	if cfg.Concurrency.Global <= 0 {
		cfg.Concurrency.Global = 2
	}
	if cfg.Concurrency.PerPrincipal <= 0 {
		cfg.Concurrency.PerPrincipal = 1
	}
	if cfg.CostGuard.DailyCloudGlobal <= 0 {
		cfg.CostGuard.DailyCloudGlobal = 100
	}
	if cfg.CostGuard.DailyCloudPerPrincipal <= 0 {
		cfg.CostGuard.DailyCloudPerPrincipal = 20
	}

	return cfg, nil
}
