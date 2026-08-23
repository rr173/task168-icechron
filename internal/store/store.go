// Package store 提供基于 SQLite 的持久化实现。
//
// 使用纯 Go 驱动 modernc.org/sqlite（CGO 无关），数据库文件默认位于
// 项目根目录 task168-icechron.db。所有写操作通过单个 *sql.DB 串行化，
// 配合 WAL 模式保证并发读写的安全性与重启恢复能力。
//
// 迁移策略：schema_migrations 表记录已应用的迁移版本，启动时按序执行
// 尚未应用的迁移，保证旧库可以平滑升级。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // 纯 Go SQLite 驱动

	"task168-icechron/internal/model"
)

// Store 是 SQLite 持久化门面，聚合各实体仓储。
type Store struct {
	db   *sql.DB
	path string
}

// Open 打开（必要时创建）SQLite 数据库并执行迁移。
// parent 目录不存在时会自动创建。
func Open(path string) (*Store, error) {
	if path == "" {
		path = "task168-icechron.db"
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // modernc sqlite 单写者；串行化避免锁竞争
	s := &Store{db: db, path: path}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close 关闭数据库连接。
func (s *Store) Close() error { return s.db.Close() }

// Path 返回数据库文件路径。
func (s *Store) Path() string { return s.path }

// DB 暴露底层句柄供仓储复用。
func (s *Store) DB() *sql.DB { return s.db }

// WithTx 在事务中执行 fn，失败回滚。
func (s *Store) WithTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Now 返回统一的数据库时间戳。
func Now() time.Time { return time.Now().UTC() }

// scanStringSlice 读取以 JSON 存储的字符串切片。
func scanStringSlice(s string) []string { return model.UnmarshalStringSlice(s) }

// modelUnmarshal 别名，避免包内多次 import model。
func modelUnmarshal(s string) []string { return model.UnmarshalStringSlice(s) }
