package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// migration 是一条数据库迁移。
type migration struct {
	version int
	sql     string
}

// migrations 按版本号升序排列；新增迁移只允许追加，禁止修改已发布版本。
var migrations = []migration{
	{
		version: 1,
		sql: `
CREATE TABLE IF NOT EXISTS cores (
	id          TEXT PRIMARY KEY,
	name        TEXT NOT NULL,
	site        TEXT NOT NULL DEFAULT '',
	latitude    REAL NOT NULL DEFAULT 0,
	longitude   REAL NOT NULL DEFAULT 0,
	min_depth   REAL NOT NULL,
	max_depth   REAL NOT NULL,
	status      TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL,
	updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS markers (
	id           TEXT PRIMARY KEY,
	core_id      TEXT NOT NULL REFERENCES cores(id),
	source       TEXT NOT NULL,
	type         TEXT NOT NULL,
	depth        REAL NOT NULL,
	interval_min REAL NOT NULL,
	interval_max REAL NOT NULL,
	content_hash TEXT NOT NULL,
	note         TEXT NOT NULL DEFAULT '',
	status       TEXT NOT NULL,
	created_at   TEXT NOT NULL,
	updated_at   TEXT NOT NULL,
	UNIQUE(source, type, content_hash)
);
CREATE INDEX IF NOT EXISTS idx_markers_core ON markers(core_id, depth);

CREATE TABLE IF NOT EXISTS boundaries (
	id                 TEXT PRIMARY KEY,
	core_id            TEXT NOT NULL REFERENCES cores(id),
	name               TEXT NOT NULL,
	interval_min       REAL NOT NULL,
	interval_max       REAL NOT NULL,
	supporting_markers TEXT NOT NULL DEFAULT '[]',
	confidence         INTEGER NOT NULL DEFAULT 1,
	status             TEXT NOT NULL,
	created_at         TEXT NOT NULL,
	updated_at         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_boundaries_core ON boundaries(core_id, interval_min);

CREATE TABLE IF NOT EXISTS opinions (
	id          TEXT PRIMARY KEY,
	boundary_id TEXT NOT NULL REFERENCES boundaries(id),
	core_id     TEXT NOT NULL REFERENCES cores(id),
	researcher  TEXT NOT NULL,
	position    TEXT NOT NULL,
	adopt_from  REAL NOT NULL,
	adopt_to    REAL NOT NULL,
	confidence  INTEGER NOT NULL DEFAULT 1,
	rationale   TEXT NOT NULL DEFAULT '',
	resolved    INTEGER NOT NULL DEFAULT 0,
	resolved_by TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL,
	updated_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_opinions_boundary ON opinions(boundary_id);

CREATE TABLE IF NOT EXISTS chron_models (
	id          TEXT PRIMARY KEY,
	core_id     TEXT NOT NULL REFERENCES cores(id),
	name        TEXT NOT NULL,
	version     INTEGER NOT NULL DEFAULT 1,
	status      TEXT NOT NULL,
	boundary_ids TEXT NOT NULL DEFAULT '[]',
	marker_epoch TEXT NOT NULL DEFAULT '',
	published_by TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL,
	updated_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_models_core ON chron_models(core_id, version);
`,
	},
	{
		version: 2,
		sql: `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    INTEGER PRIMARY KEY,
	applied_at TEXT NOT NULL
);
`,
	},
}

// migrate 按序执行未应用的迁移，并记录 schema_migrations。
func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}
	applied := map[int]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	rows.Close()

	for _, m := range migrations {
		if applied[m.version] {
			continue
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)`,
			m.version, Now().Format(timeLayout)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// timeLayout 是数据库时间序列化格式。
const timeLayout = "2006-01-02T15:04:05.999999999Z07:00"

// scanTime 解析数据库时间字段。
func scanTime(s string) (time.Time, error) { return time.Parse(timeLayout, s) }

// ErrNoRows 转发 sql.ErrNoRows，便于仓储统一判断。
func IsNoRows(err error) bool { return err == sql.ErrNoRows }
