package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"backend/internal/auth"
	"backend/internal/security"
)

type AuthMiddleware struct {
	tokenStore *security.TokenStore
	authSvc    *auth.Service
}

func NewAuthMiddleware(store *security.TokenStore) *AuthMiddleware {
	return &AuthMiddleware{tokenStore: store}
}

// NewAuthMiddlewareWithSession 在原有 Bearer 鉴权之外再支持站点密码会话。
func NewAuthMiddlewareWithSession(store *security.TokenStore, authSvc *auth.Service) *AuthMiddleware {
	return &AuthMiddleware{tokenStore: store, authSvc: authSvc}
}

// authFreePath 不需要鉴权的路径：登录、查登录态，以及全部非 /tryon、
// 非 /api/v1/* 的路径（图库静态文件、健康检查、providers/health 等只读端点）。
func authFreePath(path string) bool {
	switch path {
	case "/api/v1/auth/login", "/api/v1/auth/status":
		return true
	}
	return false
}

// needsAuth 要求鉴权的路径：换装、取消换装与全部 /api/v1/*（除登录/状态外）。
func needsAuth(path string) bool {
	if path == "/tryon" || path == "/tryon/cancel" {
		return true
	}
	return strings.HasPrefix(path, "/api/v1/")
}

func (m *AuthMiddleware) Handler(r *ghttp.Request) {
	if r.Method == http.MethodOptions {
		r.Middleware.Next()
		return
	}
	path := r.URL.Path

	// 先试站点密码会话（HttpOnly cookie）：即使是免鉴权路径
	//（登录/状态），也要把会话态写进上下文，供 /api/v1/auth/status 读取。
	// 会话无效时不报错，继续走后面的 Bearer / 免鉴权分支。
	sessionCookiePresent := false
	if m.authSvc != nil {
		if sid := ghttp.GetCookie(r).Get(auth.SessionCookieName).String(); sid != "" {
			sessionCookiePresent = true
			if sess, _ := m.authSvc.ValidateSession(sid); sess != nil {
				m.setPrincipal(r, auth.SiteUserPrincipal, true)
				r.Middleware.Next()
				return
			}
		}
	}

	if !needsAuth(path) || authFreePath(path) {
		r.Middleware.Next()
		return
	}

	// 再试 Bearer Token（脚本与老前端调用路径，保留）。
	authHeader := r.Header.Get("Authorization")
	var token string
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		token = strings.TrimSpace(authHeader[7:])
	}

	if m.tokenStore.IsAuthRequired() {
		if token == "" {
			// 凭证全无：保持上游的 40101 AUTH_REQUIRED（脚本调用方也按这个口径）；
			// 只有带了过期/失效会话 cookie 时才返回 40104 SESSION_EXPIRED。
			// 40103 SESSION_REQUIRED 留给“必须用会话鉴权”的操作
			//（登出/改密码在控制器里返回），三者各有归属。
			if sessionCookiePresent {
				WriteAPIError(r, security.ErrSessionExpired)
			} else {
				WriteAPIError(r, security.ErrAuthRequired)
			}
			return
		}
		// 阶段 3（A6）：Bearer Token 与会话登录统一为固定 principal site-user
		//（单站点单用户）。Token 哈希派生的旧 principal（如 f82685b81f191089）
		// 只用于校验是否持有有效 Token，不再进入限流/额度/历史；
		// 历史 quotas 行不改（只读归档），新计数从 site-user 开始。
		if _, ok := m.tokenStore.ValidateToken(token); !ok {
			WriteAPIError(r, security.ErrAuthInvalid)
			return
		}
		m.setPrincipal(r, auth.SiteUserPrincipal, false)
	} else {
		// 未开启鉴权模式
		principalID := ""
		if token != "" {
			if pid, ok := m.tokenStore.ValidateToken(token); ok {
				principalID = pid
			}
		}
		if principalID == "" {
			// 回退到客户端 IP 作为限流标识
			principalID = "ip:" + r.GetClientIp()
		}
		m.setPrincipal(r, principalID, false)
	}

	r.Middleware.Next()
}

func (m *AuthMiddleware) setPrincipal(r *ghttp.Request, principalID string, sessionAuth bool) {
	r.SetCtxVar(CtxPrincipalID, principalID)
	r.SetCtxVar(CtxSessionAuth, sessionAuth)
	ctx := context.WithValue(r.Context(), CtxPrincipalID, principalID)
	ctx = context.WithValue(ctx, CtxSessionAuth, sessionAuth)
	r.SetCtx(ctx)
}
