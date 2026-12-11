package v1

import "github.com/gogf/gf/v2/frame/g"

// StatsModelItem 是单个模型的当日成功/失败/取消分布（阶段 3 A18）。
type StatsModelItem struct {
	Model     string `json:"model" dc:"模型别名（失败记录补模型信息后才有，未补全前为空字符串归入一类）"`
	Success   int    `json:"success" dc:"当日成功数"`
	Failed    int    `json:"failed" dc:"当日失败数"`
	Cancelled int    `json:"cancelled" dc:"当日取消数"`
}

// StatsReq 用量统计（阶段 3 A18）：当日聚合。
type StatsReq struct {
	g.Meta `path:"/api/v1/stats" method:"get" tags:"统计" summary:"当日用量统计"`
}

// StatsRes 当日用量统计。
type StatsRes struct {
	// 统计日期（UTC，yyyy-mm-dd，与额度计数同一天界）
	Date string `json:"date" dc:"统计日期（UTC）"`
	// 生成次数与分项（读 generations 表按日聚合）
	Total     int `json:"total" dc:"当日生成总次数"`
	Success   int `json:"success" dc:"当日成功数"`
	Failed    int `json:"failed" dc:"当日失败数"`
	Cancelled int `json:"cancelled" dc:"当日取消数"`
	// 平均耗时（毫秒，仅成功记录的均值；无成功记录时为 0）
	AvgDurationMs int64 `json:"avg_duration_ms" dc:"成功记录平均耗时（毫秒）"`
	// 剩余额度（读 quotas 表；A5 落库后准确）
	RemainingDaily  int `json:"remaining_daily" dc:"当日该 principal 剩余云端生成次数"`
	RemainingGlobal int `json:"remaining_global" dc:"当日全局剩余云端生成次数"`
	// 每日总调用额度（100/日/principal，含本地模型调用）的剩余与上限
	DailyQuotaRemaining int `json:"daily_quota_remaining" dc:"当日该 principal 剩余总调用次数"`
	DailyQuotaLimit     int `json:"daily_quota_limit" dc:"每日总调用上限"`
	// 云端预算上限（与 remaining_* 对应）
	CloudDailyLimit  int `json:"cloud_daily_limit" dc:"每 principal 每日云端生成上限"`
	CloudGlobalLimit int `json:"cloud_global_limit" dc:"全局每日云端生成上限"`
	// 额度来源：sqlite（落库，重启不归零）或 memory（未接 store 的测试路径）
	QuotaSource string `json:"quota_source" dc:"额度计数来源：sqlite 或 memory"`
	// 各模型成功/失败分布（A4 补模型信息后才有，否则 model 为空归入一类）
	Models []StatsModelItem `json:"models" dc:"各模型成功/失败分布"`
}
