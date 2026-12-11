package config

import (
	"context"

	"backend/api/config/v1"
)

type IConfigV1 interface {
	GetConfig(ctx context.Context, req *v1.GetConfigReq) (res *v1.ConfigRes, err error)
	PutConfig(ctx context.Context, req *v1.PutConfigReq) (res *v1.ConfigRes, err error)
	DeleteAPIKey(ctx context.Context, req *v1.DeleteAPIKeyReq) (res *v1.DeleteAPIKeyRes, err error)
	ImportConfig(ctx context.Context, req *v1.ImportConfigReq) (res *v1.ImportConfigRes, err error)
}
