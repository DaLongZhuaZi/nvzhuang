package auth

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "backend/api/auth/v1"
	"backend/internal/auth"
	"backend/internal/middleware"
	"backend/internal/security"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 {
	return &ControllerV1{}
}

func service() *auth.Service {
	return auth.GetService()
}

// sessionIDFromRequest 从 cookie 里读会话 id。
func sessionIDFromRequest(r *ghttp.Request) string {
	return ghttp.GetCookie(r).Get(auth.SessionCookieName).String()
}

// Login 站点密码登录：验密 → 建会话 → Set-Cookie。
// 失败时固定 sleep 500ms（防在线猜解），且不区分“密码错”与“未设置密码”。
func (c *ControllerV1) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	svc := service()
	if svc == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	ip := r.GetClientIp()
	if svc.IsLoginLocked(ip) {
		middleware.WriteAPIError(r, security.NewAPIError(429, 42901, "RATE_LIMITED", "登录尝试过于频繁，请 10 分钟后再试"))
		return nil, nil
	}
	ok, _ := svc.CheckPassword(req.Password)
	if !ok {
		svc.RecordLoginFailure(ip)
		time.Sleep(500 * time.Millisecond)
		middleware.WriteAPIError(r, security.ErrLoginFailed)
		return nil, nil
	}
	svc.ResetLoginFailures(ip)
	sess, err := svc.CreateSession(r.Header.Get("User-Agent"))
	if err != nil {
		g.Log().Warningf(ctx, "创建会话失败: %v", err)
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	auth.SetSessionCookie(r.Response.Writer, sess.ID)
	return &v1.LoginRes{LoggedIn: true}, nil
}

// Logout 登出当前会话（须已登录；Bearer 调用方没有会话可删，返回 40103）。
func (c *ControllerV1) Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	svc := service()
	if svc == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if !r.GetCtxVar(middleware.CtxSessionAuth).Bool() {
		middleware.WriteAPIError(r, security.ErrSessionRequired)
		return nil, nil
	}
	_ = svc.DeleteSession(sessionIDFromRequest(r))
	auth.ClearSessionCookie(r.Response.Writer)
	return &v1.LogoutRes{LoggedIn: false}, nil
}

// LogoutAll 退出所有设备。
func (c *ControllerV1) LogoutAll(ctx context.Context, req *v1.LogoutAllReq) (res *v1.LogoutAllRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	svc := service()
	if svc == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if !r.GetCtxVar(middleware.CtxSessionAuth).Bool() {
		middleware.WriteAPIError(r, security.ErrSessionRequired)
		return nil, nil
	}
	_ = svc.DeleteAllSessions()
	auth.ClearSessionCookie(r.Response.Writer)
	return &v1.LogoutAllRes{LoggedIn: false}, nil
}

// ChangePassword 改站点密码：验旧密码 → 重加密个人 Key → 新 hash → 失效全部会话。
func (c *ControllerV1) ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (res *v1.ChangePasswordRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	svc := service()
	if svc == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if !r.GetCtxVar(middleware.CtxSessionAuth).Bool() {
		middleware.WriteAPIError(r, security.ErrSessionRequired)
		return nil, nil
	}
	if len(req.NewPassword) < 8 || len(req.NewPassword) > 128 {
		middleware.WriteAPIError(r, security.NewAPIError(400, 40001, "INVALID_PASSWORD", "新密码长度需在 8 到 128 个字符之间"))
		return nil, nil
	}
	if err := svc.ChangePassword(req.CurrentPassword, req.NewPassword); err != nil {
		middleware.WriteAPIError(r, security.ErrLoginFailed)
		return nil, nil
	}
	auth.ClearSessionCookie(r.Response.Writer)
	return &v1.ChangePasswordRes{LoggedIn: false}, nil
}

// AuthStatus 查当前登录态（不要求已登录）。
func (c *ControllerV1) AuthStatus(ctx context.Context, req *v1.AuthStatusReq) (res *v1.AuthStatusRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	return &v1.AuthStatusRes{LoggedIn: r.GetCtxVar(middleware.CtxSessionAuth).Bool()}, nil
}
