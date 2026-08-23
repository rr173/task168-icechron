package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"task168-icechron/internal/model"
)

// BoundaryStore 封装候选界限的持久化读写。
type BoundaryStore struct{ st *Store }

// NewBoundaryStore 构造候选界限仓储。
func NewBoundaryStore(st *Store) *BoundaryStore { return &BoundaryStore{st: st} }

const boundaryCols = `id, core_id, name, interval_min, interval_max,
	supporting_markers, confidence, status, created_at, updated_at`

// scanBoundary 从一行扫描出 Boundary。
func scanBoundary(row interface{ Scan(...any) error }) (*model.Boundary, error) {
	var b model.Boundary
	var minV, maxV float64
	var markers string
	var conf int
	var created, updated string
	if err := row.Scan(&b.ID, &b.CoreID, &b.Name, &minV, &maxV, &markers,
		&conf, &b.Status, &created, &updated); err != nil {
		return nil, err
	}
	b.Interval = model.Interval{Min: minV, Max: maxV}
	b.SupportingMarkers = model.UnmarshalStringSlice(markers)
	b.Confidence = model.Confidence(conf)
	createdAt, err := scanTime(created)
	if err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	updatedAt, err := scanTime(updated)
	if err != nil {
		return nil, fmt.Errorf("parse updated_at: %w", err)
	}
	b.CreatedAt, b.UpdatedAt = createdAt, updatedAt
	return &b, nil
}

// Create 插入一条候选界限。
func (bs *BoundaryStore) Create(ctx context.Context, b *model.Boundary) error {
	_, err := bs.st.db.ExecContext(ctx,
		`INSERT INTO boundaries(`+boundaryCols+`) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		b.ID, b.CoreID, b.Name, b.Interval.Min, b.Interval.Max,
		model.MarshalStringSlice(b.SupportingMarkers), int(b.Confidence),
		b.Status, b.CreatedAt.Format(timeLayout), b.UpdatedAt.Format(timeLayout))
	if err != nil {
		return fmt.Errorf("insert boundary: %w", err)
	}
	return nil
}

// Get 按 ID 查询候选界限。
func (bs *BoundaryStore) Get(ctx context.Context, id string) (*model.Boundary, error) {
	row := bs.st.db.QueryRowContext(ctx, `SELECT `+boundaryCols+` FROM boundaries WHERE id = ?`, id)
	b, err := scanBoundary(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	return b, err
}

// ListByCore 列出某冰芯的候选界限，按区间起点升序。
func (bs *BoundaryStore) ListByCore(ctx context.Context, coreID string) ([]*model.Boundary, error) {
	rows, err := bs.st.db.QueryContext(ctx,
		`SELECT `+boundaryCols+` FROM boundaries WHERE core_id = ? ORDER BY interval_min ASC, created_at ASC`, coreID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Boundary
	for rows.Next() {
		b, err := scanBoundary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// UpdateStatus 更新候选界限状态。
func (bs *BoundaryStore) UpdateStatus(ctx context.Context, id string, status model.Status, at string) error {
	res, err := bs.st.db.ExecContext(ctx,
		`UPDATE boundaries SET status = ?, updated_at = ? WHERE id = ?`, status, at, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// Update 全量更新候选界限。
func (bs *BoundaryStore) Update(ctx context.Context, b *model.Boundary) error {
	res, err := bs.st.db.ExecContext(ctx,
		`UPDATE boundaries SET name=?, interval_min=?, interval_max=?, supporting_markers=?,
			confidence=?, status=?, updated_at=? WHERE id=?`,
		b.Name, b.Interval.Min, b.Interval.Max, model.MarshalStringSlice(b.SupportingMarkers),
		int(b.Confidence), b.Status, b.UpdatedAt.Format(timeLayout), b.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// CountByCore 统计某冰芯候选界限数量。
func (bs *BoundaryStore) CountByCore(ctx context.Context, coreID string) (int, error) {
	var n int
	err := bs.st.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM boundaries WHERE core_id = ?`, coreID).Scan(&n)
	return n, err
}

// ListAccepted 列出已接受且未被替代的界限（用于模型构建），按区间升序。
func (bs *BoundaryStore) ListAccepted(ctx context.Context, coreID string) ([]*model.Boundary, error) {
	rows, err := bs.st.db.QueryContext(ctx,
		`SELECT `+boundaryCols+` FROM boundaries
		 WHERE core_id = ? AND status IN (?, ?)
		 ORDER BY interval_min ASC, created_at ASC`,
		coreID, model.BoundaryStatusAccepted, model.BoundaryStatusNegotiating)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Boundary
	for rows.Next() {
		b, err := scanBoundary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
