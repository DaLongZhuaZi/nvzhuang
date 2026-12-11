package tryon

import (
	"time"

	"backend/internal/store"
)

// costAckMetaPrefix 是当日首次云端生成费用确认的 meta 键前缀（阶段 3 A17）。
// 完整键：cost_ack_date:<principal>，值：UTC 日期（2006-01-02）。
const costAckMetaPrefix = "cost_ack_date:"

func costAckDateKey(principalID string) string {
	return costAckMetaPrefix + principalID
}

// todayUTC 返回今天的 UTC 日期（与 quotas 表的日期口径一致）。
func todayUTC() string {
	return time.Now().UTC().Format("2006-01-02")
}

// hasCostAckToday 查某 principal 今天是否已做过首次云端生成费用确认。
// store 为 nil 时返回 true（不拦）：生产启动时 InitService 打不开库即失败，
// Store 恒不为 nil；只有测试用的 fallback Service 没有 store。
func hasCostAckToday(st *store.Store, principalID string) bool {
	if st == nil {
		return true
	}
	v, err := st.MetaGet(costAckDateKey(principalID))
	return err == nil && v == todayUTC()
}

// recordCostAckToday 记下某 principal 今天的首次云端生成费用确认。
// store 为 nil 时无操作（见 hasCostAckToday）。
func recordCostAckToday(st *store.Store, principalID string) error {
	if st == nil {
		return nil
	}
	return st.MetaSet(costAckDateKey(principalID), todayUTC())
}
