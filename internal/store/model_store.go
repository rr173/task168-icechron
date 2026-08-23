package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"task168-icechron/internal/model"
)

// ModelStore 封装年代模型的持久化读写。
type ModelStore struct{ st *Store }

// NewModelStore 构造模型仓储。
func NewModelStore(st *Store) *ModelStore { return &ModelStore{st: st} }

const modelCols = `id, core_id, name, version, status, boundary_ids,
	marker_epoch, published_by, created_at, updated_at`

// scanModel 从一行扫描出 ChronModel。
func scanModel(row interface{ Scan(...any) error }) (*model.ChronModel, error) {
	var m model.ChronModel
	var bIDs string
	var created, updated string
	if err := row.Scan(&m.ID, &m.CoreID, &m.Name, &m.Version, &m.Status,
		&bIDs, &m.MarkerEpoch, &m.PublishedBy, &created, &updated); err != nil {
		return nil, err
	}
	m.BoundaryIDs = model.UnmarshalStringSlice(bIDs)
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

// Create 插入一个年代模型。
func (ms *ModelStore) Create(ctx context.Context, m *model.ChronModel) error {
	_, err := ms.st.db.ExecContext(ctx,
		`INSERT INTO chron_models(`+modelCols+`) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		m.ID, m.CoreID, m.Name, m.Version, m.Status,
		model.MarshalStringSlice(m.BoundaryIDs), m.MarkerEpoch, m.PublishedBy,
		m.CreatedAt.Format(timeLayout), m.UpdatedAt.Format(timeLayout))
	if err != nil {
		return fmt.Errorf("insert chron model: %w", err)
	}
	return nil
}

// Get 按 ID 查询年代模型。
func (ms *ModelStore) Get(ctx context.Context, id string) (*model.ChronModel, error) {
	row := ms.st.db.QueryRowContext(ctx, `SELECT `+modelCols+` FROM chron_models WHERE id = ?`, id)
	m, err := scanModel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	return m, err
}

// ListByCore 列出某冰芯的年代模型，按版本号降序。
func (ms *ModelStore) ListByCore(ctx context.Context, coreID string) ([]*model.ChronModel, error) {
	rows, err := ms.st.db.QueryContext(ctx,
		`SELECT `+modelCols+` FROM chron_models WHERE core_id = ? ORDER BY version DESC, created_at DESC`, coreID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.ChronModel
	for rows.Next() {
		m, err := scanModel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// LatestByCore 返回某冰芯最新版本模型。
func (ms *ModelStore) LatestByCore(ctx context.Context, coreID string) (*model.ChronModel, error) {
	row := ms.st.db.QueryRowContext(ctx,
		`SELECT `+modelCols+` FROM chron_models WHERE core_id = ? AND status IN (?, ?) ORDER BY version DESC LIMIT 1`, coreID, model.ModelStatusPublished, model.ModelStatusRevision)
	m, err := scanModel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	return m, err
}

// NextVersion 计算某冰芯下一个模型版本号。
func (ms *ModelStore) NextVersion(ctx context.Context, coreID string) (int, error) {
	var n int
	err := ms.st.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM chron_models WHERE core_id = ?`, coreID).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n + 1, nil
}

// UpdateStatus 更新模型状态。
func (ms *ModelStore) UpdateStatus(ctx context.Context, id string, status model.Status, at string) error {
	res, err := ms.st.db.ExecContext(ctx,
		`UPDATE chron_models SET status = ?, updated_at = ? WHERE id = ?`, status, at, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// Update 全量更新模型。
func (ms *ModelStore) Update(ctx context.Context, m *model.ChronModel) error {
	res, err := ms.st.db.ExecContext(ctx,
		`UPDATE chron_models SET name=?, version=?, status=?, boundary_ids=?, marker_epoch=?,
			published_by=?, updated_at=? WHERE id=?`,
		m.Name, m.Version, m.Status, model.MarshalStringSlice(m.BoundaryIDs),
		m.MarkerEpoch, m.PublishedBy, m.UpdatedAt.Format(timeLayout), m.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// CountByCore 统计某冰芯模型数量。
func (ms *ModelStore) CountByCore(ctx context.Context, coreID string) (int, error) {
	var n int
	err := ms.st.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM chron_models WHERE core_id = ?`, coreID).Scan(&n)
	return n, err
}
