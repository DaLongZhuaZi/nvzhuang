package security

import (
	"context"
	"fmt"
	"os"

	"github.com/gogf/gf/v2/frame/g"

	"backend/internal/store"
)

type Service struct {
	Config             *SecurityConfig
	TokenStore         *TokenStore
	RateLimiter        *RateLimiter
	DailyQuotaTracker  *DailyQuotaTracker
	ConcurrencyManager *ConcurrencyManager
	CloudBudgetTracker *CloudBudgetTracker
	// Store 是服务端持久化（配置/会话/历史/计数器）；为 nil 时计数器回退内存。
	Store *store.Store
	// HistorySettings 是服务端历史保留策略（config.yaml 顶层 history: 一节）。
	HistorySettings store.HistorySettings
}

var defaultService *Service

func InitService(ctx context.Context) (*Service, error) {
	cfg, err := LoadSecurityConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("加载安全配置失败: %w", err)
	}

	tokenStore, err := NewTokenStoreWithConfig(cfg.AuthRequired, cfg.APIKeysEnv, cfg.APIKeys)
	if err != nil {
		return nil, err
	}

	if !cfg.AuthRequired {
		g.Log().Warning(ctx, "【安全警告】security.authRequired 设置为 false，已关闭接口访问鉴权，任何客户端均可调用模型！")
	}

	// 打开 SQLite（数据目录不存在时自动创建；失败则启动失败，不静默跑无持久化模式）。
	st, err := store.Open(os.Getenv("NVZHUANG_DATA_DIR"))
	if err != nil {
		return nil, fmt.Errorf("打开服务端数据库失败: %w", err)
	}

	s := &Service{
		Config:             cfg,
		TokenStore:         tokenStore,
		RateLimiter:        NewRateLimiter(cfg.RateLimit.RequestsPerMinute, cfg.RateLimit.Burst, cfg.RateLimit.LimiterIdleMinutes),
		DailyQuotaTracker:  NewDailyQuotaTracker(cfg.RateLimit.DailyRequestsPerPrincipal).WithStore(st),
		ConcurrencyManager: NewConcurrencyManager(cfg.Concurrency.Global, cfg.Concurrency.PerPrincipal),
		CloudBudgetTracker: NewCloudBudgetTracker(cfg.CostGuard.DailyCloudGlobal, cfg.CostGuard.DailyCloudPerPrincipal).WithStore(st),
		Store:              st,
		HistorySettings:    LoadHistorySettings(ctx).toStore(),
	}
	defaultService = s
	return s, nil
}

func GetService() *Service {
	if defaultService == nil {
		cfg := DefaultSecurityConfig()
		store, _ := NewTokenStore(false, "")
		defaultService = &Service{
			Config:             cfg,
			TokenStore:         store,
			RateLimiter:        NewRateLimiter(cfg.RateLimit.RequestsPerMinute, cfg.RateLimit.Burst, cfg.RateLimit.LimiterIdleMinutes),
			DailyQuotaTracker:  NewDailyQuotaTracker(cfg.RateLimit.DailyRequestsPerPrincipal),
			ConcurrencyManager: NewConcurrencyManager(cfg.Concurrency.Global, cfg.Concurrency.PerPrincipal),
			CloudBudgetTracker: NewCloudBudgetTracker(cfg.CostGuard.DailyCloudGlobal, cfg.CostGuard.DailyCloudPerPrincipal),
		}
	}
	return defaultService
}
