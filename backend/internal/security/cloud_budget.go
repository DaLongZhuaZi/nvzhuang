package security

import (
	"sync"
	"time"

	"backend/internal/store"
)

// CloudBudgetTracker 按日期记云端生成预算（全局 + 单调用方）。
// 有 store 时计数落 SQLite（重启不归零）；无 store 时用内存 map（老测试路径）。
type CloudBudgetTracker struct {
	mu                sync.Mutex
	globalLimit       int
	perPrincipalLimit int
	globalUsage       map[string]int
	principalUsage    map[string]int
	lastCleanup       time.Time
	store             *store.Store
}

func NewCloudBudgetTracker(globalLimit, perPrincipalLimit int) *CloudBudgetTracker {
	if globalLimit <= 0 {
		globalLimit = 100
	}
	if perPrincipalLimit <= 0 {
		perPrincipalLimit = 20
	}
	return &CloudBudgetTracker{
		globalLimit:       globalLimit,
		perPrincipalLimit: perPrincipalLimit,
		globalUsage:       make(map[string]int),
		principalUsage:    make(map[string]int),
		lastCleanup:       time.Now().UTC(),
	}
}

// WithStore 给 tracker 接上持久化存储。
func (t *CloudBudgetTracker) WithStore(s *store.Store) *CloudBudgetTracker {
	t.store = s
	return t
}

func (t *CloudBudgetTracker) CheckAndDeduct(principalID string) bool {
	if principalID == "" {
		principalID = "anonymous"
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UTC()
	today := now.Format("2006-01-02")

	if t.store != nil {
		if now.Sub(t.lastCleanup) > 12*time.Hour {
			_ = t.store.QuotaCleanup()
			t.lastCleanup = now
		}
		// 全局与单调用方两项都必须通过才扣减：先查后写分两步做，
		// 中间由本 tracker 的互斥锁串行化（单进程单写者，SQLite 事务内再次校验）。
		globalKey := "cloud:global:" + today
		principalKey := "cloud:principal:" + principalID + ":" + today
		globalUsed, err := t.store.QuotaGet(globalKey)
		if err != nil {
			return t.checkAndDeductMemoryLocked(today, principalID)
		}
		principalUsed, err := t.store.QuotaGet(principalKey)
		if err != nil {
			return t.checkAndDeductMemoryLocked(today, principalID)
		}
		if globalUsed >= t.globalLimit || principalUsed >= t.perPrincipalLimit {
			return false
		}
		if ok, err := t.store.QuotaCheckAndDeduct(globalKey, t.globalLimit); err != nil || !ok {
			return false
		}
		if ok, err := t.store.QuotaCheckAndDeduct(principalKey, t.perPrincipalLimit); err != nil || !ok {
			// 极小概率：全局扣了、单方超了——把全局那 1 次算作已消耗（不回滚，
			// 避免跨表事务；预算口径上多算 1 次是安全方向）。
			return false
		}
		return true
	}
	return t.checkAndDeductMemoryLocked(today, principalID)
}

// Refund 把指定 principal 今天的云端预算回补 1 次（全局与单调用方各减 1，
// 不低于 0），用于取消的生成。调用方须保证每笔扣减最多回补一次。
func (t *CloudBudgetTracker) Refund(principalID string) {
	if principalID == "" {
		principalID = "anonymous"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	today := time.Now().UTC().Format("2006-01-02")
	if t.store != nil {
		globalKey := "cloud:global:" + today
		principalKey := "cloud:principal:" + principalID + ":" + today
		// 其中一项回补失败时另一项仍继续；失败的那项落到内存计数兜底。
		if err := t.store.QuotaRefund(globalKey); err != nil && t.globalUsage[today] > 0 {
			t.globalUsage[today]--
		}
		if err := t.store.QuotaRefund(principalKey); err != nil {
			principalMemKey := principalID + ":" + today
			if t.principalUsage[principalMemKey] > 0 {
				t.principalUsage[principalMemKey]--
			}
		}
		return
	}
	principalKey := principalID + ":" + today
	if t.globalUsage[today] > 0 {
		t.globalUsage[today]--
	}
	if t.principalUsage[principalKey] > 0 {
		t.principalUsage[principalKey]--
	}
}

// Remaining 返回指定 principal 今天还剩几次云端生成（单方剩余，全局剩余，
// 均不低于 0，阶段 3 A5/A17/A18）。有 store 时读 SQLite 计数（与
// CheckAndDeduct 同一来源，重启不归零）；无 store 时读内存计数。
func (t *CloudBudgetTracker) Remaining(principalID string) (perPrincipal, global int) {
	if principalID == "" {
		principalID = "anonymous"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	today := time.Now().UTC().Format("2006-01-02")
	globalKey := "cloud:global:" + today
	principalKey := "cloud:principal:" + principalID + ":" + today
	if t.store != nil {
		globalUsed, err1 := t.store.QuotaGet(globalKey)
		principalUsed, err2 := t.store.QuotaGet(principalKey)
		if err1 == nil && err2 == nil {
			perPrincipal = t.perPrincipalLimit - principalUsed
			if perPrincipal < 0 {
				perPrincipal = 0
			}
			global = t.globalLimit - globalUsed
			if global < 0 {
				global = 0
			}
			return perPrincipal, global
		}
	}
	perPrincipal = t.perPrincipalLimit - t.principalUsage[principalID+":"+today]
	if perPrincipal < 0 {
		perPrincipal = 0
	}
	global = t.globalLimit - t.globalUsage[today]
	if global < 0 {
		global = 0
	}
	return perPrincipal, global
}

func (t *CloudBudgetTracker) checkAndDeductMemoryLocked(today, principalID string) bool {
	now := time.Now().UTC()
	if now.Sub(t.lastCleanup) > 12*time.Hour {
		t.cleanupLocked(today)
		t.lastCleanup = now
	}
	principalKey := principalID + ":" + today
	if t.globalUsage[today] >= t.globalLimit || t.principalUsage[principalKey] >= t.perPrincipalLimit {
		return false
	}
	t.globalUsage[today]++
	t.principalUsage[principalKey]++
	return true
}

func (t *CloudBudgetTracker) cleanupLocked(today string) {
	for day := range t.globalUsage {
		if day != today {
			delete(t.globalUsage, day)
		}
	}
	for key := range t.principalUsage {
		if len(key) < len(today) || key[len(key)-len(today):] != today {
			delete(t.principalUsage, key)
		}
	}
}
