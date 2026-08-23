package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"task168-icechron/internal/model"
)

// OpinionStore 封装协商意见的持久化读写。
type OpinionStore struct{ st *Store }

// NewOpinionStore 构造协商意见仓储。
func NewOpinionStore(st *Store) *OpinionStore { return &OpinionStore{st: st} }

const opinionCols = `id, boundary_id, core_id, researcher, position,
	adopt_from, adopt_to, confidence, rationale, resolved, resolved_by, created_at, updated_at`

// scanOpinion 从一行扫描出 Opinion。
func scanOpinion(row interface{ Scan(...any) error }) (*model.Opinion, error) {
	var o model.Opinion
	var conf int
	var resolved int
	var created, updated string
	if err := row.Scan(&o.ID, &o.BoundaryID, &o.CoreID, &o.Researcher, &o.Position,
		&o.AdoptFrom, &o.AdoptTo, &conf, &o.Rationale, &resolved, &o.ResolvedBy,
		&created, &updated); err != nil {
		return nil, err
	}
	o.Confidence = model.Confidence(conf)
	o.Resolved = resolved != 0
	createdAt, err := scanTime(created)
	if err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	updatedAt, err := scanTime(updated)
	if err != nil {
		return nil, fmt.Errorf("parse updated_at: %w", err)
	}
	o.CreatedAt, o.UpdatedAt = createdAt, updatedAt
	return &o, nil
}

// Create 插入一条协商意见。
func (os *OpinionStore) Create(ctx context.Context, o *model.Opinion) error {
	_, err := os.st.db.ExecContext(ctx,
		`INSERT INTO opinions(`+opinionCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		o.ID, o.BoundaryID, o.CoreID, o.Researcher, o.Position,
		o.AdoptFrom, o.AdoptTo, int(o.Confidence), o.Rationale, boolToInt(o.Resolved),
		o.ResolvedBy, o.CreatedAt.Format(timeLayout), o.UpdatedAt.Format(timeLayout))
	if err != nil {
		return fmt.Errorf("insert opinion: %w", err)
	}
	return nil
}

// Get 按 ID 查询协商意见。
func (os *OpinionStore) Get(ctx context.Context, id string) (*model.Opinion, error) {
	row := os.st.db.QueryRowContext(ctx, `SELECT `+opinionCols+` FROM opinions WHERE id = ?`, id)
	o, err := scanOpinion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	return o, err
}

// ListByBoundary 列出某候选界限的全部意见。
func (os *OpinionStore) ListByBoundary(ctx context.Context, boundaryID string) ([]*model.Opinion, error) {
	rows, err := os.st.db.QueryContext(ctx,
		`SELECT `+opinionCols+` FROM opinions WHERE boundary_id = ? ORDER BY created_at ASC`, boundaryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Opinion
	for rows.Next() {
		o, err := scanOpinion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListByCore 列出某冰芯全部意见。
func (os *OpinionStore) ListByCore(ctx context.Context, coreID string) ([]*model.Opinion, error) {
	rows, err := os.st.db.QueryContext(ctx,
		`SELECT `+opinionCols+` FROM opinions WHERE core_id = ? ORDER BY created_at ASC`, coreID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Opinion
	for rows.Next() {
		o, err := scanOpinion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// MarkResolved 标记意见为已复核解决。
func (os *OpinionStore) MarkResolved(ctx context.Context, id, by string, at string) error {
	res, err := os.st.db.ExecContext(ctx,
		`UPDATE opinions SET resolved = 1, resolved_by = ?, updated_at = ? WHERE id = ?`,
		by, at, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// UnresolvedCount 统计某候选界限未解决的意见数。
func (os *OpinionStore) UnresolvedCount(ctx context.Context, boundaryID string) (int, error) {
	var n int
	err := os.st.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM opinions WHERE boundary_id = ? AND resolved = 0`, boundaryID).Scan(&n)
	return n, err
}

// boolToInt 转换 bool 为 0/1。
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
