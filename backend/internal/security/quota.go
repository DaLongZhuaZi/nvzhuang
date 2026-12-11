package security

import (
	"sync"
	"time"

	"backend/internal/store"
)

// DailyQuotaTracker 按 principal:日期记每日调用数。
// 有 store 时计数落 SQLite（重启不归零）；无 store 时用内存 map（老测试路径）。
type DailyQuotaTracker struct {
	mu          sync.Mutex
	dailyLimit  int
	usage       map[string]int
	lastCleanup time.Time
	store       *store.Store
}

func NewDailyQuotaTracker(dailyLimit int) *DailyQuotaTracker {
	if dailyLimit <= 0 {
		dailyLimit = 100
	}
	return &DailyQuotaTracker{
		dailyLimit:  dailyLimit,
		usage:       make(map[string]int),
		lastCleanup: time.Now().UTC(),
	}
}

// WithStore 给 tracker 接上持久化存储。
func (q *DailyQuotaTracker) WithStore(s *store.Store) *DailyQuotaTracker {
	q.store = s
	return q
}

func (q *DailyQuotaTracker) CheckAndDeduct(principalID string) bool {
	if principalID == "" {
		principalID = "anonymous"
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UTC()
	todayStr := now.Format("2006-01-02")
	key := principalID + ":" + todayStr

	if q.store != nil {
		if now.Sub(q.lastCleanup) > 12*time.Hour {
			_ = q.store.QuotaCleanup()
			q.lastCleanup = now
		}
		ok, err := q.store.QuotaCheckAndDeduct(key, q.dailyLimit)
		if err != nil {
			// 存储故障时不静默放行也不直接崩：记一次内存兜底，避免把额度算错。
			return q.checkAndDeductMemoryLocked(key)
		}
		return ok
	}
	return q.checkAndDeductMemoryLocked(key)
}

// Refund 把指定 principal 今天的每日额度回补 1 次（不低于 0），用于取消的
// 生成。调用方须保证每笔扣减最多回补一次；无 store 时只动内存计数。
func (q *DailyQuotaTracker) Refund(principalID string) {
	if principalID == "" {
		principalID = "anonymous"
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	todayStr := time.Now().UTC().Format("2006-01-02")
	key := principalID + ":" + todayStr
	if q.store != nil {
		// 存储故障时不静默丢回补：落到内存计数，避免额度永久少算。
		if err := q.store.QuotaRefund(key); err != nil {
			if q.usage[key] > 0 {
				q.usage[key]--
			}
		}
		return
	}
	if q.usage[key] > 0 {
		q.usage[key]--
	}
}

// Remaining 返回指定 principal 今天还剩几次每日额度（不低于 0，阶段 3 A5/A17/A18）。
// 有 store 时读 SQLite 计数（与 CheckAndDeduct 同一来源，重启不归零）；
// 无 store 时读内存计数。
func (q *DailyQuotaTracker) Remaining(principalID string) int {
	if principalID == "" {
		principalID = "anonymous"
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	todayStr := time.Now().UTC().Format("2006-01-02")
	key := principalID + ":" + todayStr
	if q.store != nil {
		if used, err := q.store.QuotaGet(key); err == nil {
			if q.dailyLimit-used < 0 {
				return 0
			}
			return q.dailyLimit - used
		}
	}
	if q.dailyLimit-q.usage[key] < 0 {
		return 0
	}
	return q.dailyLimit - q.usage[key]
}

func (q *DailyQuotaTracker) checkAndDeductMemoryLocked(key string) bool {
	now := time.Now().UTC()
	// 每 12 小时清理一次历史过期的日期数据
	if now.Sub(q.lastCleanup) > 12*time.Hour {
		q.cleanupLocked(now)
		q.lastCleanup = now
	}

	current := q.usage[key]
	if current >= q.dailyLimit {
		return false
	}

	q.usage[key] = current + 1
	return true
}

func (q *DailyQuotaTracker) cleanupLocked(now time.Time) {
	todayStr := now.Format("2006-01-02")
	yesterdayStr := now.AddDate(0, 0, -1).Format("2006-01-02")
	for k := range q.usage {
		// 只保留今天和昨天的条目
		if len(k) > 10 {
			datePart := k[len(k)-10:]
			if datePart != todayStr && datePart != yesterdayStr {
				delete(q.usage, k)
			}
		}
	}
}
