package store

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// 会话有效期：30 天滑动——每次鉴权通过刷新 last_seen_at，
// 闲置满 30 天过期。
const SessionTTL = 30 * 24 * time.Hour

// Session 是一行服务端会话。id 是 32 字节随机 hex，只存在 cookie
//（HttpOnly）与这张表里，不进日志、不进任何响应体。
type Session struct {
	ID         string
	CreatedAt  int64
	ExpiresAt  int64
	LastSeenAt int64
	UserAgent  string
}

func newSessionID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CreateSession 建一个新会话，返回完整行。
func (s *Store) CreateSession(userAgent string) (*Session, error) {
	id, err := newSessionID()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	sess := &Session{
		ID:         id,
		CreatedAt:  now.UnixMilli(),
		ExpiresAt:  now.Add(SessionTTL).UnixMilli(),
		LastSeenAt: now.UnixMilli(),
		UserAgent:  userAgent,
	}
	_, err = s.db.Exec(
		"INSERT INTO sessions(id, created_at, expires_at, last_seen_at, user_agent) VALUES(?, ?, ?, ?, ?)",
		sess.ID, sess.CreatedAt, sess.ExpiresAt, sess.LastSeenAt, sess.UserAgent,
	)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

// ValidateSession 校验会话 id：存在且未过期返回该行，并滑动刷新
// last_seen_at / expires_at；不存在或已过期返回 nil, nil（同时删掉过期行）。
func (s *Store) ValidateSession(id string) (*Session, error) {
	if id == "" {
		return nil, nil
	}
	var sess Session
	err := s.db.QueryRow(
		"SELECT id, created_at, expires_at, last_seen_at, user_agent FROM sessions WHERE id = ?",
		id,
	).Scan(&sess.ID, &sess.CreatedAt, &sess.ExpiresAt, &sess.LastSeenAt, &sess.UserAgent)
	if err != nil {
		// sql.ErrNoRows 也走这里：查无此会话。
		return nil, nil
	}
	now := time.Now()
	if now.UnixMilli() > sess.ExpiresAt {
		_, _ = s.db.Exec("DELETE FROM sessions WHERE id = ?", id)
		return nil, nil
	}
	sess.LastSeenAt = now.UnixMilli()
	sess.ExpiresAt = now.Add(SessionTTL).UnixMilli()
	_, err = s.db.Exec(
		"UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?",
		sess.LastSeenAt, sess.ExpiresAt, id,
	)
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

// DeleteSession 删一个会话（登出）。
func (s *Store) DeleteSession(id string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE id = ?", id)
	return err
}

// DeleteAllSessions 删全部会话（退出所有设备 / 改密码后失效全部会话）。
func (s *Store) DeleteAllSessions() error {
	_, err := s.db.Exec("DELETE FROM sessions")
	return err
}

// DeleteExpiredSessions 清理过期会话行（启动时与登录时顺带调用）。
func (s *Store) DeleteExpiredSessions() error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE expires_at < ?", time.Now().UnixMilli())
	return err
}
