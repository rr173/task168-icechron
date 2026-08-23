package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"task168-icechron/internal/model"
)

// MarkerStore 封装标记的持久化读写。
type MarkerStore struct{ st *Store }

// NewMarkerStore 构造标记仓储。
func NewMarkerStore(st *Store) *MarkerStore { return &MarkerStore{st: st} }

const markerCols = `id, core_id, source, type, depth, interval_min, interval_max,
	content_hash, note, status, created_at, updated_at`

// scanMarker 从一行扫描出 Marker。
func scanMarker(row interface{ Scan(...any) error }) (*model.Marker, error) {
	var m model.Marker
	var minV, maxV float64
	var created, updated string
	if err := row.Scan(&m.ID, &m.CoreID, &m.Source, &m.Type, &m.Depth,
		&minV, &maxV, &m.ContentHash, &m.Note, &m.Status, &created, &updated); err != nil {
		return nil, err
	}
	m.Interval = model.Interval{Min: minV, Max: maxV}
	createdAt, err := scanTime(created)
	if err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	updatedAt, err := scanTime(updated)
	if err != nil {
		return nil, fmt.Errorf("parse updated_at: %w", err)
	}
	m.CreatedAt, m.UpdatedAt = createdAt, updatedAt
	return &m, nil
}

// Create 插入一个标记；若幂等键（source+type+content_hash）冲突返回 ErrDuplicate。
func (ms *MarkerStore) Create(ctx context.Context, m *model.Marker) error {
	_, err := ms.st.db.ExecContext(ctx,
		`INSERT INTO markers(`+markerCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.ID, m.CoreID, m.Source, m.Type, m.Depth, m.Interval.Min, m.Interval.Max,
		m.ContentHash, m.Note, m.Status, m.CreatedAt.Format(timeLayout), m.UpdatedAt.Format(timeLayout))
	if err != nil {
		if isUniqueViolation(err) {
			return model.ErrDuplicate
		}
		return fmt.Errorf("insert marker: %w", err)
	}
	return nil
}

// Get 按 ID 查询标记。
func (ms *MarkerStore) Get(ctx context.Context, id string) (*model.Marker, error) {
	row := ms.st.db.QueryRowContext(ctx, `SELECT `+markerCols+` FROM markers WHERE id = ?`, id)
	m, err := scanMarker(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	return m, err
}

// GetByKey 按幂等键查询标记，不存在返回 ErrNotFound。
//
// 幂等键由 source + type + content_hash 三元组构成；三者必须同时匹配，
// 否则不同实验室或不同证据类型共享同一内容哈希的记录会被误判为同一标记。
func (ms *MarkerStore) GetByKey(ctx context.Context, source, typ, hash string) (*model.Marker, error) {
	row := ms.st.db.QueryRowContext(ctx,
		`SELECT `+markerCols+` FROM markers WHERE source=? AND type=? AND content_hash=?`, source, typ, hash)
	m, err := scanMarker(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	return m, err
}

// ListByCore 列出某冰芯的标记，按深度升序。
func (ms *MarkerStore) ListByCore(ctx context.Context, coreID string) ([]*model.Marker, error) {
	rows, err := ms.st.db.QueryContext(ctx,
		`SELECT `+markerCols+` FROM markers WHERE core_id = ? ORDER BY depth ASC, created_at ASC`, coreID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Marker
	for rows.Next() {
		m, err := scanMarker(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateStatus 更新标记状态。
func (ms *MarkerStore) UpdateStatus(ctx context.Context, id string, status model.Status, at string) error {
	res, err := ms.st.db.ExecContext(ctx,
		`UPDATE markers SET status = ?, updated_at = ? WHERE id = ?`, status, at, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// Update 全量更新标记。
func (ms *MarkerStore) Update(ctx context.Context, m *model.Marker) error {
	res, err := ms.st.db.ExecContext(ctx,
		`UPDATE markers SET depth=?, interval_min=?, interval_max=?, note=?, status=?, updated_at=? WHERE id=?`,
		m.Depth, m.Interval.Min, m.Interval.Max, m.Note, m.Status, m.UpdatedAt.Format(timeLayout), m.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// CountByCore 统计某冰芯标记数量。
func (ms *MarkerStore) CountByCore(ctx context.Context, coreID string) (int, error) {
	var n int
	err := ms.st.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM markers WHERE core_id = ?`, coreID).Scan(&n)
	return n, err
}

// CountAll 统计全部标记数量。
func (ms *MarkerStore) CountAll(ctx context.Context) (int, error) {
	var n int
	if err := ms.st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM markers`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// ListConflicting 列出某冰芯处于冲突状态的标记。
func (ms *MarkerStore) ListConflicting(ctx context.Context, coreID string) ([]*model.Marker, error) {
	rows, err := ms.st.db.QueryContext(ctx,
		`SELECT `+markerCols+` FROM markers WHERE core_id = ? AND status = ? ORDER BY depth ASC`,
		coreID, model.MarkerStatusConflicting)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Marker
	for rows.Next() {
		m, err := scanMarker(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListUnexcludedByCore 列出某冰芯全部未排除标记，按深度升序。
// 供聚合模块消费；排除标记不参与候选界限聚合。
func (ms *MarkerStore) ListUnexcludedByCore(ctx context.Context, coreID string) ([]*model.Marker, error) {
	rows, err := ms.st.db.QueryContext(ctx,
		`SELECT `+markerCols+` FROM markers WHERE core_id = ? AND status != ? ORDER BY depth ASC, created_at ASC`,
		coreID, model.MarkerStatusExcluded)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Marker
	for rows.Next() {
		m, err := scanMarker(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarkerEpoch 计算某冰芯全部标记的版本指纹（按 ID+状态+深度拼接后哈希）。
func (ms *MarkerStore) MarkerEpoch(ctx context.Context, coreID string) (string, error) {
	rows, err := ms.st.db.QueryContext(ctx,
		`SELECT id, status, depth FROM markers WHERE core_id = ? ORDER BY depth ASC, id ASC`, coreID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	h := newHasher()
	for rows.Next() {
		var id, status string
		var depth float64
		if err := rows.Scan(&id, &status, &depth); err != nil {
			return "", err
		}
		h.Write([]byte(id + "|" + status + "|" + fmt.Sprintf("%.6f", depth) + ";"))
	}
	return h.Hex(), nil
}
