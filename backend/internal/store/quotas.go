package store

import (
	"database/sql"
	"fmt"
	"time"
)

// QuotaCheckAndDeduct 原子地检查并扣减一个计数器：
// key 如 "daily:<principal>:<date>" 或 "cloud:global:<date>"，
// 当前值 < limit 时 +1 并返回 true，否则返回 false。
// 用事务保证并发下不超卖；SQLite 单写者 + WAL 下足够。
func (s *Store) QuotaCheckAndDeduct(key string, limit int) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var n int
	err = tx.QueryRow("SELECT n FROM quotas WHERE k = ?", key).Scan(&n)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	if n >= limit {
		return false, nil
	}
	_, err = tx.Exec(
		"INSERT INTO quotas(k, n) VALUES(?, 1) ON CONFLICT(k) DO UPDATE SET n = n + 1",
		key,
	)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// QuotaRefund 把一个计数器减 1（不低于 0），用于取消的生成回补额度。
// 计数器不存在时无操作。调用方须保证每笔扣减最多回补一次。
func (s *Store) QuotaRefund(key string) error {
	_, err := s.db.Exec("UPDATE quotas SET n = MAX(n - 1, 0) WHERE k = ?", key)
	if err != nil {
		return fmt.Errorf("回补计数器失败: %w", err)
	}
	return nil
}

// QuotaGet 读一个计数器的当前值（不存在返回 0）。
func (s *Store) QuotaGet(key string) (int, error) {
	var n int
	err := s.db.QueryRow("SELECT n FROM quotas WHERE k = ?", key).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return n, err
}

// QuotaCleanup 删掉所有日期后缀不是今天/昨天的计数器行。
// 调用方按原有 12 小时节奏触发即可；误删只会导致某日计数重算，
// 不影响正确性（计数器本身就是每日重置的）。
func (s *Store) QuotaCleanup() error {
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	_, err := s.db.Exec(
		"DELETE FROM quotas WHERE k NOT LIKE ? AND k NOT LIKE ?",
		"%:"+today, "%:"+yesterday,
	)
	if err != nil {
		return fmt.Errorf("清理过期计数器失败: %w", err)
	}
	return nil
}
