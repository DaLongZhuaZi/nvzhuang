package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Store 是服务端持久化的唯一入口：配置、会话、历史、计数器都落在这里。
// 数据库文件默认在 /app/data/nvzhuang.db（Docker 卷 nvzhuang-data 挂载点），
// 本地开发可用环境变量 NVZHUANG_DATA_DIR 改目录；测试直接传 :memory:。
type Store struct {
	db      *sql.DB
	dataDir string
}

// DataDir 返回数据库所在的数据目录（"" 表示内存库，无文件落盘）。
func (s *Store) DataDir() string {
	return s.dataDir
}

// Open 打开（不存在则创建）SQLite 数据库并执行幂等建表。
// dataDir 不存在时自动创建；db 文件权限 0600。
func Open(dataDir string) (*Store, error) {
	if dataDir == "" {
		dataDir = "/app/data"
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	dbPath := filepath.Join(dataDir, "nvzhuang.db")
	db, err := sql.Open("sqlite", dbPath+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db, dataDir: dataDir}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := os.Chmod(dbPath, 0o600); err != nil {
		// 权限收紧失败不致命（例如文件已存在且属主不同），只记录不返回错误。
		_ = err
	}
	return s, nil
}

// OpenMemory 供测试使用：纯内存库，同样跑一遍建表。
func OpenMemory() (*Store, error) {
	db, err := sql.Open("sqlite", ":memory:?_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) DB() *sql.DB {
	return s.db
}

// migrate 只做加法：新表、新列都用 IF NOT EXISTS，旧代码读新库、
// 新代码读旧库都不会报错；回滚＝重部署上一版镜像即可。
func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS meta (
			k TEXT PRIMARY KEY,
			v TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS user_config (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			data TEXT NOT NULL DEFAULT '{}',
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			created_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			last_seen_at INTEGER NOT NULL,
			user_agent TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at)`,
		`CREATE TABLE IF NOT EXISTS generations (
			id TEXT PRIMARY KEY,
			request_id TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			principal TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			provider TEXT NOT NULL DEFAULT '',
			garment_id TEXT NOT NULL DEFAULT '',
			garment_source TEXT NOT NULL DEFAULT '',
			person_source TEXT NOT NULL DEFAULT '',
			size TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			error_code TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			result_path TEXT NOT NULL DEFAULT '',
			thumb_path TEXT NOT NULL DEFAULT '',
			prompt TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_generations_created ON generations(created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS quotas (
			k TEXT PRIMARY KEY,
			n INTEGER NOT NULL DEFAULT 0
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("建表失败: %w", err)
		}
	}
	return nil
}

// MetaGet 读 meta 表的一个键；不存在返回 ""。
func (s *Store) MetaGet(key string) (string, error) {
	var v string
	err := s.db.QueryRow("SELECT v FROM meta WHERE k = ?", key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

// MetaSet 写 meta 表的一个键（存在则覆盖）。
func (s *Store) MetaSet(key, value string) error {
	_, err := s.db.Exec(
		"INSERT INTO meta(k, v) VALUES(?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v",
		key, value,
	)
	return err
}
