package auth

import (
	"context"

	"backend/api/auth/v1"
)

type IAuthV1 interface {
	Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error)
	Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error)
	LogoutAll(ctx context.Context, req *v1.LogoutAllReq) (res *v1.LogoutAllRes, err error)
	ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (res *v1.ChangePasswordRes, err error)
	AuthStatus(ctx context.Context, req *v1.AuthStatusReq) (res *v1.AuthStatusRes, err error)
}
