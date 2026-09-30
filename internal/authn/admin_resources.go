package authn

import (
	"context"
	"database/sql"
)

// AdminResource exposes content metadata and current governance state, never Blob descriptors.
type AdminResource struct {
	Resource    ResourceV2
	Publication ResourcePublication
}

type AdminResourcePage struct {
	Resources    []AdminResource
	HasMore      bool
	NextBeforeID int64
}

// ListAdminResources is independent of the owner-bound workbench cursor.
func (m *Manager) ListAdminResources(ctx context.Context, actor Actor, request PageRequest) (AdminResourcePage, error) {
	if err := validateContext(ctx); err != nil {
		return AdminResourcePage{}, err
	}
	if request.BeforeID < 0 || request.Limit < 0 || request.Limit > 100 {
		return AdminResourcePage{}, ErrInvalidInput
	}
	if request.Limit == 0 {
		request.Limit = 20
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return AdminResourcePage{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validatePublicationActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true, admin: true}); err != nil {
		return AdminResourcePage{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return AdminResourcePage{}, err
	}
	query := `SELECT id, owner_user_id FROM m4_resources`
	args := []interface{}{}
	if request.BeforeID > 0 {
		query += ` WHERE id < ?`
		args = append(args, request.BeforeID)
	}
	args = append(args, request.Limit+1)
	rows, err := tx.QueryContext(ctx, query+` ORDER BY id DESC LIMIT ?`, args...)
	if err != nil {
		return AdminResourcePage{}, ErrInternal
	}
	type position struct{ id, owner int64 }
	positions := []position{}
	for rows.Next() {
		var item position
		if err := rows.Scan(&item.id, &item.owner); err != nil || item.id <= 0 || item.owner <= 0 {
			rows.Close()
			return AdminResourcePage{}, ErrAuditIntegrity
		}
		positions = append(positions, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return AdminResourcePage{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return AdminResourcePage{}, ErrInternal
	}
	page := AdminResourcePage{Resources: []AdminResource{}, HasMore: len(positions) > request.Limit}
	if page.HasMore {
		positions = positions[:request.Limit]
		page.NextBeforeID = positions[len(positions)-1].id
	}
	for _, item := range positions {
		resource, err := m.readAdminResourceTx(ctx, tx, item.id, item.owner)
		if err != nil {
			return AdminResourcePage{}, err
		}
		page.Resources = append(page.Resources, resource)
	}
	return page, nil
}

// GetAdminResource reads one all-owner governance target without authorizing content access.
func (m *Manager) GetAdminResource(ctx context.Context, actor Actor, resourceID int64) (AdminResource, error) {
	if err := validateContext(ctx); err != nil {
		return AdminResource{}, err
	}
	if resourceID <= 0 {
		return AdminResource{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return AdminResource{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validatePublicationActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true, admin: true}); err != nil {
		return AdminResource{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return AdminResource{}, err
	}
	var ownerID int64
	err = tx.QueryRowContext(ctx, `SELECT owner_user_id FROM m4_resources WHERE id = ?`, resourceID).Scan(&ownerID)
	if err == sql.ErrNoRows {
		return AdminResource{}, ErrNotFound
	}
	if err != nil {
		return AdminResource{}, ErrInternal
	}
	if ownerID <= 0 {
		return AdminResource{}, ErrAuditIntegrity
	}
	return m.readAdminResourceTx(ctx, tx, resourceID, ownerID)
}

func (m *Manager) readAdminResourceTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64) (AdminResource, error) {
	resource, err := m.readResourceV2ProjectionTx(ctx, tx, resourceID, ownerID, false)
	if err != nil {
		return AdminResource{}, err
	}
	publication, err := m.readResourcePublicationStateTx(ctx, tx, resourceID)
	if err != nil {
		return AdminResource{}, err
	}
	return AdminResource{Resource: resource.metadata(), Publication: publication}, nil
}
