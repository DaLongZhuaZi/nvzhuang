package stats

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "backend/api/stats/v1"
	"backend/internal/middleware"
	"backend/internal/security"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 {
	return &ControllerV1{}
}

// Stats 返回当日用量统计（阶段 3 A18，需登录）：
// 生成次数/成功/失败/平均耗时（读 generations 表按 UTC 自然日聚合），
// 剩余额度（读 quotas 表；A5 落库后准确），各模型成功/失败分布。
func (c *ControllerV1) Stats(ctx context.Context, req *v1.StatsReq) (res *v1.StatsRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	svc := security.GetService()
	if svc == nil || svc.Store == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	principalID := r.GetCtxVar(middleware.CtxPrincipalID).String()
	if principalID == "" {
		principalID = "anonymous"
	}
	out, err := BuildStats(svc, principalID, time.Now().UTC())
	if err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	return out, nil
}

// BuildStats 聚合指定 UTC 日的用量统计（纯函数，便于测试）：
// day 参数的日期部分决定统计哪一天（UTC）。
func BuildStats(svc *security.Service, principalID string, day time.Time) (*v1.StatsRes, error) {
	if principalID == "" {
		principalID = "anonymous"
	}
	day = day.UTC()
	dateStr := day.Format("2006-01-02")
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	agg, err := svc.Store.GenerationStats(start.UnixMilli(), end.UnixMilli())
	if err != nil {
		return nil, err
	}
	res := &v1.StatsRes{
		Date:          dateStr,
		Total:         agg.Total,
		Success:       agg.Success,
		Failed:        agg.Failed,
		Cancelled:     agg.Cancelled,
		AvgDurationMs: agg.AvgDurationMs,
		Models:        make([]v1.StatsModelItem, 0, len(agg.ByModel)),
	}
	for _, m := range agg.ByModel {
		res.Models = append(res.Models, v1.StatsModelItem{
			Model:     m.Model,
			Success:   m.Success,
			Failed:    m.Failed,
			Cancelled: m.Cancelled,
		})
	}
	// 剩余额度：A5 落库后读 quotas 表（store 已接）；未接 store 时读内存计数。
	// quota_source 注明来源（落库前返回内存计数并注明，见 stage3 A18）。
	if svc.Store != nil {
		res.QuotaSource = "sqlite"
	} else {
		res.QuotaSource = "memory"
	}
	if svc.CloudBudgetTracker != nil {
		daily, global := svc.CloudBudgetTracker.Remaining(principalID)
		res.RemainingDaily = daily
		res.RemainingGlobal = global
	}
	if svc.DailyQuotaTracker != nil {
		res.DailyQuotaRemaining = svc.DailyQuotaTracker.Remaining(principalID)
	}
	if svc.Config != nil {
		res.DailyQuotaLimit = svc.Config.RateLimit.DailyRequestsPerPrincipal
		res.CloudDailyLimit = svc.Config.CostGuard.DailyCloudPerPrincipal
		res.CloudGlobalLimit = svc.Config.CostGuard.DailyCloudGlobal
	}
	return res, nil
}
