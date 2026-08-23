package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"task168-icechron/internal/model"
)

// CoreStore 封装冰芯的持久化读写。
type CoreStore struct{ st *Store }

// NewCoreStore 构造冰芯仓储。
func NewCoreStore(st *Store) *CoreStore { return &CoreStore{st: st} }

const coreCols = `id, name, site, latitude, longitude, min_depth, max_depth,
	status, description, created_at, updated_at`

// scanCore 从一行扫描出 IceCore。
func scanCore(row interface{ Scan(...any) error }) (*model.IceCore, error) {
	var c model.IceCore
	var created, updated string
	if err := row.Scan(&c.ID, &c.Name, &c.Site, &c.Latitude, &c.Longitude,
		&c.MinDepth, &c.MaxDepth, &c.Status, &c.Description, &created, &updated); err != nil {
		return nil, err
	}
	createdAt, err := scanTime(created)
	if err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	updatedAt, err := scanTime(updated)
	if err != nil {
		return nil, fmt.Errorf("parse updated_at: %w", err)
	}
	c.CreatedAt, c.UpdatedAt = createdAt, updatedAt
	return &c, nil
}

// Create 插入一根新冰芯。
func (cs *CoreStore) Create(ctx context.Context, c *model.IceCore) error {
	_, err := cs.st.db.ExecContext(ctx,
		`INSERT INTO cores(`+coreCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		c.ID, c.Name, c.Site, c.Latitude, c.Longitude, c.MinDepth, c.MaxDepth,
		c.Status, c.Description, c.CreatedAt.Format(timeLayout), c.UpdatedAt.Format(timeLayout))
	if err != nil {
		return fmt.Errorf("insert core: %w", err)
	}
	return nil
}

// Get 按 ID 查询冰芯；不存在返回 ErrNotFound。
func (cs *CoreStore) Get(ctx context.Context, id string) (*model.IceCore, error) {
	row := cs.st.db.QueryRowContext(ctx, `SELECT `+coreCols+` FROM cores WHERE id = ?`, id)
	c, err := scanCore(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	return c, err
}

// List 列出全部冰芯，按创建时间倒序。
func (cs *CoreStore) List(ctx context.Context) ([]*model.IceCore, error) {
	rows, err := cs.st.db.QueryContext(ctx, `SELECT `+coreCols+` FROM cores ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.IceCore
	for rows.Next() {
		c, err := scanCore(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpdateStatus 更新冰芯状态，并同步 updated_at。
func (cs *CoreStore) UpdateStatus(ctx context.Context, id string, status model.Status, at string) error {
	res, err := cs.st.db.ExecContext(ctx,
		`UPDATE cores SET status = ?, updated_at = ? WHERE id = ?`, status, at, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// Update 全量更新冰芯字段（除 ID 与时间戳外）。
func (cs *CoreStore) Update(ctx context.Context, c *model.IceCore) error {
	res, err := cs.st.db.ExecContext(ctx,
		`UPDATE cores SET name=?, site=?, latitude=?, longitude=?, min_depth=?, max_depth=?,
			status=?, description=?, updated_at=? WHERE id=?`,
		c.Name, c.Site, c.Latitude, c.Longitude, c.MinDepth, c.MaxDepth,
		c.Status, c.Description, c.UpdatedAt.Format(timeLayout), c.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// Count 统计冰芯数量。
func (cs *CoreStore) Count(ctx context.Context) (int, error) {
	var n int
	if err := cs.st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cores`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// ListByIDs 批量查询冰芯。
func (cs *CoreStore) ListByIDs(ctx context.Context, ids []string) ([]*model.IceCore, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := cs.st.db.QueryContext(ctx, `SELECT `+coreCols+` FROM cores WHERE id IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.IceCore
	for rows.Next() {
		c, err := scanCore(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
