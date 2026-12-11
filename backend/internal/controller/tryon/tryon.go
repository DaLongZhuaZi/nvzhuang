package tryon

import (
	"context"

	"backend/api/tryon/v1"
)

type ITryonV1 interface {
	Tryon(ctx context.Context, req *v1.TryonReq) (res *v1.TryonRes, err error)
	CancelTryon(ctx context.Context, req *v1.TryonCancelReq) (res *v1.TryonCancelRes, err error)
	// CostAck 确认当日首次云端生成费用（阶段 3 A17）。
	CostAck(ctx context.Context, req *v1.CostAckReq) (res *v1.CostAckRes, err error)
	ComfyUIHealth(ctx context.Context, req *v1.ComfyUIHealthReq) (res *v1.ComfyUIHealthRes, err error)
	ProviderHealth(ctx context.Context, req *v1.ProviderHealthReq) (res *v1.ProviderHealthRes, err error)
}
