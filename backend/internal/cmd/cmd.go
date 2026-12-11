package cmd

import (
	"context"
	"os"

	_ "github.com/gogf/gf/contrib/drivers/mysql/v2"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"

	"backend/internal/auth"
	"backend/internal/configenv"
	authController "backend/internal/controller/auth"
	"backend/internal/controller/config"
	"backend/internal/controller/hello"
	"backend/internal/controller/history"
	logsController "backend/internal/controller/logs"
	"backend/internal/controller/mobile"
	statsController "backend/internal/controller/stats"
	"backend/internal/controller/tryon"
	voiceController "backend/internal/controller/voice"
	"backend/internal/imagevalidate"
	"backend/internal/logic/todos"
	"backend/internal/middleware"
	"backend/internal/observability"
	"backend/internal/security"
)

// InitConfigFallback 检查并保障配置文件就绪：
// 若当前没有可用的 config.yaml，自动尝试回退加载 config.example.yaml。
func InitConfigFallback(ctx context.Context) {
	if !g.Cfg().Available(ctx) {
		candidates := []string{
			"manifest/config/config.example.yaml",
			"config/config.example.yaml",
			"config.example.yaml",
		}
		for _, path := range candidates {
			if gfile.Exists(path) {
				if adapter, ok := g.Cfg().GetAdapter().(*gcfg.AdapterFile); ok {
					adapter.SetFileName(path)
					g.Log().Infof(ctx, "未找到 config.yaml，已自动加载模板配置: %s", path)
				}
				break
			}
		}
	}
}

// EnsureServerPort 确保 Server 具备显式监听端口，避免未配置时随机分配高位端口 (:0)
func EnsureServerPort(ctx context.Context, s *ghttp.Server) {
	addr, err := g.Cfg().Get(ctx, "server.address")
	if err != nil || addr.IsEmpty() {
		s.SetPort(8000)
		g.Log().Info(ctx, "未指定 server.address 配置，已显式绑定默认端口 :8000")
	}
}

var (
	Main = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "start http server",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			dotEnvPath, err := configenv.LoadDotEnv()
			if err != nil {
				return err
			}
			InitConfigFallback(ctx)
			overrides, err := configenv.ApplyOverrides(ctx)
			if err != nil {
				return err
			}
			if dotEnvPath != "" {
				g.Log().Infof(ctx, "已加载后端环境配置: %s", dotEnvPath)
			}
			if overrides > 0 {
				g.Log().Infof(ctx, "已应用 %d 项 NVZHUANG_ 环境变量配置覆盖", overrides)
			}
			todos.EnsureTable(ctx)

			secService, err := security.InitService(ctx)
			if err != nil {
				return err
			}
			// 会话服务：站点密码 hash 首次启动时从环境变量写入数据库；
			// 之后改密码走接口，不再依赖环境变量。
			authSvc := auth.NewService(secService.Store)
			auth.SetDefaultService(authSvc)
			if err := authSvc.EnsureSitePassword(os.Getenv(secService.Config.SitePasswordBcryptEnv)); err != nil {
				return err
			}
			_ = secService.Store.DeleteExpiredSessions()
			observabilityService := observability.NewService(observability.LoadConfig(ctx))

			imgLimits := imagevalidate.LoadImageLimits(ctx)
			corsMw := middleware.NewCORSMiddleware(secService.Config)
			bodyLimitMw := middleware.NewBodyLimitMiddleware(imgLimits.MaxRequestBodyBytes)
			authMw := middleware.NewAuthMiddlewareWithSession(secService.TokenStore, authSvc)
			rateLimitMw := middleware.NewRateLimitMiddleware(secService.RateLimiter)
			// 阶段 3（A6）：principal 派生规则确认——会话登录与 Bearer Token
			// 统一为固定 principal site-user（单站点单用户）；历史 quotas 行
			// 不改（只读归档），新计数从 site-user 开始；未开启鉴权时回退 ip:<client-ip>。
			g.Log().Infof(ctx, "principal 派生规则：会话登录与 Bearer Token 统一为 %s（单站点单用户）；未开启鉴权时回退 ip:<client-ip>", auth.SiteUserPrincipal)

			// 请求日志环形缓冲：按 logging.maxLines（默认 500）初始化，
			// 须在挂载 RequestLogger 之前调用。
			middleware.InitRequestLogBuffer(g.Cfg().MustGet(ctx, "logging.maxLines", middleware.DefaultRequestLogMaxLines).Int())

			s := g.Server()
			EnsureServerPort(ctx, s)

			// 全局挂载 RequestID 与 CORS 中间件，确保未命中路由的 OPTIONS 预检与 404 响应也能返回 CORS 头
			s.Use(
				middleware.RequestID,
				middleware.RequestLogger,
				corsMw.Handler,
				observabilityService.Middleware,
			)

			s.Group("/", func(group *ghttp.RouterGroup) {
				group.Middleware(
					ghttp.MiddlewareHandlerResponse,
					bodyLimitMw.Handler,
					authMw.Handler,
					rateLimitMw.Handler,
				)
				group.Bind(
					hello.NewV1(),
					tryon.NewV1(),
					authController.NewV1(),
					config.NewV1(),
					history.NewV1(),
					statsController.NewV1(),
					logsController.NewV1(),
				)
				mobile.New().RegisterRoutes(group)
				voiceController.New().RegisterRoutes(group)
				observabilityService.RegisterRoutes(group)
			})
			s.Run()
			observabilityService.SetReady(false)
			return nil
		},
	}
)
