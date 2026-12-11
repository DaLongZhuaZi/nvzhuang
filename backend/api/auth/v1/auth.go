package v1

import "github.com/gogf/gf/v2/frame/g"

// LoginReq 站点密码登录。
type LoginReq struct {
	g.Meta   `path:"/api/v1/auth/login" method:"post" tags:"认证" summary:"站点密码登录"`
	Password string `json:"password" v:"required" dc:"站点密码"`
}

// LoginRes 登录成功只返回 ok；会话通过 HttpOnly cookie 下发，不进响应体。
type LoginRes struct {
	LoggedIn bool `json:"logged_in"`
}

// LogoutReq 登出当前会话。
type LogoutReq struct {
	g.Meta `path:"/api/v1/auth/logout" method:"post" tags:"认证" summary:"登出当前会话"`
}

// LogoutRes 登出结果。
type LogoutRes struct {
	LoggedIn bool `json:"logged_in"`
}

// LogoutAllReq 退出所有设备（删全部会话）。
type LogoutAllReq struct {
	g.Meta `path:"/api/v1/auth/logout-all" method:"post" tags:"认证" summary:"退出所有设备"`
}

// LogoutAllRes 退出结果。
type LogoutAllRes struct {
	LoggedIn bool `json:"logged_in"`
}

// ChangePasswordReq 改站点密码；改完使全部旧会话失效，个人 Key 会重加密。
type ChangePasswordReq struct {
	g.Meta          `path:"/api/v1/auth/change-password" method:"post" tags:"认证" summary:"改站点密码"`
	CurrentPassword string `json:"current_password" v:"required" dc:"当前站点密码"`
	NewPassword     string `json:"new_password" v:"required" dc:"新站点密码（8-128 字符）"`
}

// ChangePasswordRes 改密码结果。
type ChangePasswordRes struct {
	LoggedIn bool `json:"logged_in"`
}

// AuthStatusReq 查当前登录态（不要求已登录，供前端决定是否弹密码框）。
type AuthStatusReq struct {
	g.Meta `path:"/api/v1/auth/status" method:"get" tags:"认证" summary:"查当前登录态"`
}

// AuthStatusRes 登录态。
type AuthStatusRes struct {
	LoggedIn bool `json:"logged_in"`
}
