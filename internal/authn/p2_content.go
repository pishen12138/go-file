package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

const (
	maxResourceV2PageSize = 100
	defaultResourceV2Page = 20
	maxResourceTags       = 100
	resourceV2CursorTTL   = 15 * time.Minute
)

type folderProjection struct {
	ID, OwnerID, ParentID, CreatedAt, UpdatedAt int64
	Name, Status                                string
	Root                                        bool
}

type tagProjection struct {
	ID, OwnerID, CreatedAt, UpdatedAt int64
	Name                              string
}

type resourceTagProjection struct {
	Tag       tagProjection
	CreatedAt int64
}

type resourceV2Projection struct {
	ID, OwnerID, FolderID, BlobID, CreatedAt, UpdatedAt int64
	Name, Title, Description, Kind, State               string
	RecycledAt                                          sql.NullInt64
	SizeBytes                                           int64
	SHA256                                              []byte
	Tags                                                []resourceTagProjection
}

type resourceV2Cursor struct {
	OwnerID         int64  `json:"o"`
	BeforeUpdatedAt int64  `json:"u"`
	BeforeID        int64  `json:"b"`
	ExpiresAt       int64  `json:"e"`
	FolderID        int64  `json:"f"`
	TagID           int64  `json:"t"`
	Kind            string `json:"k"`
	State           string `json:"s"`
	Query           string `json:"q"`
	CreatedFrom     string `json:"cf,omitempty"`
	CreatedTo       string `json:"ct,omitempty"`
	Publication     string `json:"p,omitempty"`
}

// GetRootFolder returns the caller's immutable root Folder.
func (m *Manager) GetRootFolder(ctx context.Context, actor Actor) (Folder, error) {
	if err := validateContext(ctx); err != nil {
		return Folder{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return Folder{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	rootID, err := m.contentAuthorityRootTx(ctx, tx, validated.UserID)
	if err != nil {
		return Folder{}, err
	}
	folder, err := m.readFolderProjectionTx(ctx, tx, rootID, validated.UserID, false)
	if err != nil {
		return Folder{}, err
	}
	return folder.metadata(), nil
}

// ListFolders returns the active direct children of parentFolderID.
func (m *Manager) ListFolders(ctx context.Context, actor Actor, parentFolderID int64) (FolderPage, error) {
	if err := validateContext(ctx); err != nil {
		return FolderPage{}, err
	}
	if parentFolderID <= 0 {
		return FolderPage{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return FolderPage{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return FolderPage{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if _, err := m.readFolderProjectionTx(ctx, tx, parentFolderID, validated.UserID, false); err != nil {
		return FolderPage{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, owner_user_id, parent_folder_id, name, status, created_at, updated_at FROM m4_folders WHERE owner_user_id = ? AND parent_folder_id = ? AND status = 'active' ORDER BY name, id`, validated.UserID, parentFolderID)
	if err != nil {
		return FolderPage{}, ErrInternal
	}
	defer rows.Close()
	folders := make([]Folder, 0)
	for rows.Next() {
		projection, err := scanChildFolder(rows)
		if err != nil {
			return FolderPage{}, err
		}
		folders = append(folders, projection.metadata())
	}
	if err := rows.Err(); err != nil {
		return FolderPage{}, ErrInternal
	}
	return FolderPage{Folders: folders}, nil
}

func (m *Manager) GetFolder(ctx context.Context, actor Actor, folderID int64) (Folder, error) {
	if err := validateContext(ctx); err != nil {
		return Folder{}, err
	}
	if folderID <= 0 {
		return Folder{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return Folder{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	folder, err := m.readFolderProjectionTx(ctx, tx, folderID, validated.UserID, false)
	if err != nil {
		return Folder{}, err
	}
	return folder.metadata(), nil
}

func (m *Manager) CreateFolder(ctx context.Context, actor Actor, request CreateFolderRequest) (Folder, error) {
	if err := validateContext(ctx); err != nil {
		return Folder{}, err
	}
	if request.ParentFolderID <= 0 || validateFolderName(request.Name) != nil {
		return Folder{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return Folder{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return Folder{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	parent, err := m.readFolderProjectionTx(ctx, tx, request.ParentFolderID, validated.UserID, true)
	if err != nil {
		return Folder{}, err
	}
	if folderNameExistsTx(ctx, tx, validated.UserID, request.ParentFolderID, request.Name, 0) {
		return Folder{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() <= 0 || now.UnixMicro() < parent.UpdatedAt {
		return Folder{}, ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (?, ?, NULL, ?, ?, 'active', ?, ?, NULL)`, validated.UserID, request.ParentFolderID, request.Name, request.Name, now.UnixMicro(), now.UnixMicro())
	if err != nil {
		if mysqlDuplicateKeyError(err, "m4_folders_owner_parent_active_name_uq") || m.dialect != migrate.MySQL && folderNameExistsTx(ctx, tx, validated.UserID, request.ParentFolderID, request.Name, 0) {
			return Folder{}, ErrConflict
		}
		return Folder{}, ErrInternal
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		return Folder{}, ErrInternal
	}
	projection := folderProjection{ID: id, OwnerID: validated.UserID, ParentID: request.ParentFolderID, Name: request.Name, Status: "active", CreatedAt: now.UnixMicro(), UpdatedAt: now.UnixMicro()}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "folder", TargetID: strconv.FormatInt(id, 10), Action: "folder.create", Result: "success", Reason: "folder_created", After: m.folderAuditState(projection),
	}}); err != nil {
		return Folder{}, err
	}
	if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return Folder{}, err
	}
	if err := commit(tx); err != nil {
		return Folder{}, err
	}
	return projection.metadata(), nil
}

func (m *Manager) ReplaceFolder(ctx context.Context, actor Actor, request ReplaceFolderRequest) (Folder, error) {
	if err := validateContext(ctx); err != nil {
		return Folder{}, err
	}
	if request.FolderID <= 0 || request.ParentFolderID <= 0 || validateFolderName(request.Name) != nil {
		return Folder{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return Folder{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Folder{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return Folder{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := m.readFolderProjectionTx(ctx, tx, request.FolderID, validated.UserID, true)
	if err != nil {
		return Folder{}, err
	}
	if before.Root {
		return Folder{}, ErrConflict
	}
	parent, err := m.readFolderProjectionTx(ctx, tx, request.ParentFolderID, validated.UserID, true)
	if err != nil {
		return Folder{}, err
	}
	if request.ParentFolderID == request.FolderID {
		return Folder{}, ErrConflict
	}
	cycle, err := m.folderDescendsFromTx(ctx, tx, request.ParentFolderID, request.FolderID, validated.UserID)
	if err != nil {
		return Folder{}, err
	}
	if cycle {
		return Folder{}, ErrConflict
	}
	if before.ParentID == request.ParentFolderID && before.Name == request.Name {
		return Folder{}, ErrNoChange
	}
	if folderNameExistsTx(ctx, tx, validated.UserID, request.ParentFolderID, request.Name, request.FolderID) {
		return Folder{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() < before.UpdatedAt || now.UnixMicro() < parent.UpdatedAt {
		return Folder{}, ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m4_folders SET parent_folder_id = ?, name = ?, active_name = ?, updated_at = ? WHERE id = ? AND owner_user_id = ? AND parent_folder_id IS NOT NULL AND status = 'active'`, request.ParentFolderID, request.Name, request.Name, now.UnixMicro(), request.FolderID, validated.UserID)
	if err != nil {
		if mysqlDuplicateKeyError(err, "m4_folders_owner_parent_active_name_uq") || m.dialect != migrate.MySQL && folderNameExistsTx(ctx, tx, validated.UserID, request.ParentFolderID, request.Name, request.FolderID) {
			return Folder{}, ErrConflict
		}
		return Folder{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return Folder{}, ErrNotFound
	}
	after := before
	after.ParentID, after.Name, after.UpdatedAt = request.ParentFolderID, request.Name, now.UnixMicro()
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "folder", TargetID: strconv.FormatInt(request.FolderID, 10), Action: "folder.replace", Result: "success", Reason: "folder_replaced", Before: m.folderAuditState(before), After: m.folderAuditState(after),
	}}); err != nil {
		return Folder{}, err
	}
	if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return Folder{}, err
	}
	if err := commit(tx); err != nil {
		return Folder{}, err
	}
	return after.metadata(), nil
}

func (m *Manager) ListResourcesV2(ctx context.Context, actor Actor, query ResourceV2Query) (ResourceV2Page, error) {
	if err := validateContext(ctx); err != nil {
		return ResourceV2Page{}, err
	}
	normalized, err := normalizeResourceV2Query(query)
	if err != nil {
		return ResourceV2Page{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourceV2Page{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return ResourceV2Page{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	beforeID, beforeUpdatedAt := int64(0), int64(0)
	if normalized.Cursor != "" {
		cursor, err := m.decodeResourceV2Cursor(normalized.Cursor, validated.UserID, normalized)
		if err != nil {
			return ResourceV2Page{}, err
		}
		beforeID = cursor.BeforeID
		beforeUpdatedAt = cursor.BeforeUpdatedAt
	}
	if normalized.FolderID > 0 {
		if _, err := m.readFolderProjectionTx(ctx, tx, normalized.FolderID, validated.UserID, false); err != nil {
			return ResourceV2Page{}, err
		}
	}
	if normalized.TagID > 0 {
		if _, err := m.readTagProjectionTx(ctx, tx, normalized.TagID, validated.UserID, false); err != nil {
			return ResourceV2Page{}, err
		}
	}
	where := []string{"r.owner_user_id = ?"}
	arguments := []interface{}{validated.UserID}
	where = append(where, "r.state = ?")
	arguments = append(arguments, normalized.State)
	if normalized.State == "recycled" {
		active, err := recyclePurgeSchemaActiveTx(ctx, tx)
		if err != nil {
			return ResourceV2Page{}, err
		}
		if active {
			where = append(where, `EXISTS (SELECT 1 FROM recycle_entries e JOIN purge_jobs j ON j.resource_id = e.resource_id AND j.blob_id = r.blob_id WHERE e.resource_id = r.id AND e.owner_user_id = r.owner_user_id AND e.state = 'recycled' AND j.state = 'pending' AND j.claim_id IS NULL AND j.claim_expires_at IS NULL)`)
		}
	}
	if normalized.FolderID > 0 {
		where = append(where, "r.folder_id = ?")
		arguments = append(arguments, normalized.FolderID)
	}
	if normalized.TagID > 0 {
		where = append(where, `EXISTS (SELECT 1 FROM m4_resource_tags filter_tag WHERE filter_tag.resource_id = r.id AND filter_tag.owner_user_id = r.owner_user_id AND filter_tag.tag_id = ?)`)
		arguments = append(arguments, normalized.TagID)
	}
	if normalized.Kind == "image" {
		predicate, err := publicImagePredicateTx(ctx, tx)
		if err != nil {
			return ResourceV2Page{}, err
		}
		where = append(where, "r.kind = 'file' AND "+predicate)
	} else if normalized.Kind != "" {
		where = append(where, "r.kind = ?")
		arguments = append(arguments, normalized.Kind)
	}
	if normalized.Query != "" {
		where = append(where, `(INSTR(r.name, ?) > 0 OR INSTR(r.title, ?) > 0 OR INSTR(r.description, ?) > 0)`)
		arguments = append(arguments, normalized.Query, normalized.Query, normalized.Query)
	}
	if normalized.CreatedFrom != "" {
		from, _ := time.Parse("2006-01-02", normalized.CreatedFrom)
		where = append(where, "r.created_at >= ?")
		arguments = append(arguments, from.UnixMicro())
	}
	if normalized.CreatedTo != "" {
		to, _ := time.Parse("2006-01-02", normalized.CreatedTo)
		where = append(where, "r.created_at < ?")
		arguments = append(arguments, to.AddDate(0, 0, 1).UnixMicro())
	}
	if normalized.Publication != "" {
		predicate := `EXISTS (SELECT 1 FROM m5_publication_heads h JOIN m5_publications p ON p.id = h.publication_id AND p.resource_id = h.resource_id WHERE h.resource_id = r.id AND p.owner_user_id = r.owner_user_id AND p.state = 'active')`
		if normalized.Publication == "private" {
			predicate = "NOT " + predicate
		}
		where = append(where, predicate)
	}
	if beforeID > 0 {
		where = append(where, "(r.updated_at < ? OR (r.updated_at = ? AND r.id < ?))")
		arguments = append(arguments, beforeUpdatedAt, beforeUpdatedAt, beforeID)
	}
	arguments = append(arguments, normalized.Limit+1)
	rows, err := tx.QueryContext(ctx, `SELECT r.id, r.updated_at FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id AND b.owner_user_id = r.owner_user_id WHERE `+strings.Join(where, " AND ")+` ORDER BY r.updated_at DESC, r.id DESC LIMIT ?`, arguments...)
	if err != nil {
		return ResourceV2Page{}, ErrInternal
	}
	type resourcePosition struct{ id, updatedAt int64 }
	positions := make([]resourcePosition, 0, normalized.Limit+1)
	for rows.Next() {
		var position resourcePosition
		if err := rows.Scan(&position.id, &position.updatedAt); err != nil || position.id <= 0 || position.updatedAt <= 0 {
			_ = rows.Close()
			return ResourceV2Page{}, ErrAuditIntegrity
		}
		positions = append(positions, position)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ResourceV2Page{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ResourceV2Page{}, ErrInternal
	}
	hasMore := len(positions) > normalized.Limit
	if hasMore {
		positions = positions[:normalized.Limit]
	}
	page := ResourceV2Page{Resources: make([]ResourceV2, 0, len(positions)), HasMore: hasMore}
	for _, position := range positions {
		projection, err := m.readResourceV2ProjectionTx(ctx, tx, position.id, validated.UserID, false)
		if err != nil {
			return ResourceV2Page{}, err
		}
		if normalized.Kind == "image" {
			if _, err := m.verifiedResourceRecordTx(ctx, tx, projection.ID); err != nil {
				return ResourceV2Page{}, err
			}
			mime, err := m.resourceInlineMIMETx(ctx, tx, projection.ID, projection.OwnerID)
			if err != nil {
				return ResourceV2Page{}, err
			}
			if mime == "" {
				return ResourceV2Page{}, ErrAuditIntegrity
			}
		}
		page.Resources = append(page.Resources, projection.metadata())
	}
	if hasMore {
		last := positions[len(positions)-1]
		page.NextCursor, err = m.encodeResourceV2Cursor(resourceV2Cursor{OwnerID: validated.UserID, BeforeUpdatedAt: last.updatedAt, BeforeID: last.id, ExpiresAt: m.now().Add(resourceV2CursorTTL).UnixMicro(), FolderID: normalized.FolderID, TagID: normalized.TagID, Kind: normalized.Kind, State: normalized.State, Query: normalized.Query, CreatedFrom: normalized.CreatedFrom, CreatedTo: normalized.CreatedTo, Publication: normalized.Publication})
		if err != nil {
			return ResourceV2Page{}, err
		}
	}
	return page, nil
}

func (m *Manager) GetResourceV2(ctx context.Context, actor Actor, resourceID int64) (ResourceV2, error) {
	if err := validateContext(ctx); err != nil {
		return ResourceV2{}, err
	}
	if resourceID <= 0 {
		return ResourceV2{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourceV2{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return ResourceV2{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	projection, err := m.readResourceV2ProjectionTx(ctx, tx, resourceID, validated.UserID, false)
	if err != nil {
		return ResourceV2{}, err
	}
	if projection.State == "recycled" {
		active, err := recyclePurgeSchemaActiveTx(ctx, tx)
		if err != nil {
			return ResourceV2{}, err
		}
		if active {
			var entryState, jobState string
			var claimID sql.NullString
			var claimExpiry sql.NullInt64
			if err := tx.QueryRowContext(ctx, `SELECT e.state, j.state, j.claim_id, j.claim_expires_at FROM recycle_entries e JOIN purge_jobs j ON j.resource_id = e.resource_id AND j.blob_id = ? WHERE e.resource_id = ? AND e.owner_user_id = ?`, projection.BlobID, resourceID, validated.UserID).Scan(&entryState, &jobState, &claimID, &claimExpiry); err != nil {
				return ResourceV2{}, ErrAuditIntegrity
			}
			if entryState == "purge_pending" || entryState == "purged" || entryState == "recycled" && (jobState != "pending" || claimID.Valid || claimExpiry.Valid) {
				return ResourceV2{}, ErrNotFound
			}
			if entryState != "recycled" {
				return ResourceV2{}, ErrAuditIntegrity
			}
		}
	}
	return projection.metadata(), nil
}

// GetUploadedResourceV2 returns an active resource to the Session or TokenV2
// owner that just completed an upload. Ordinary ResourceV2 reads remain
// Session-only.
func (m *Manager) GetUploadedResourceV2(ctx context.Context, actor Actor, resourceID int64) (ResourceV2, error) {
	return m.getUploadedResourceV2(ctx, actor, resourceID, TokenScopeUploadFile)
}

// GetUploadedImageResourceV2 returns an image-route upload to its Session or
// upload:image token owner.
func (m *Manager) GetUploadedImageResourceV2(ctx context.Context, actor Actor, resourceID int64) (ResourceV2, error) {
	return m.getUploadedResourceV2(ctx, actor, resourceID, TokenScopeUploadImage)
}

func (m *Manager) getUploadedResourceV2(ctx context.Context, actor Actor, resourceID int64, scope TokenScope) (ResourceV2, error) {
	if err := validateContext(ctx); err != nil {
		return ResourceV2{}, err
	}
	if resourceID <= 0 {
		return ResourceV2{}, ErrInvalidInput
	}
	if actor.kind != actorSession && actor.kind != actorTokenV2 {
		return ResourceV2{}, ErrUnauthenticated
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourceV2{}, ErrInternal
	}
	defer rollback(tx)
	requirements := actorRequirements{}
	if actor.kind == actorTokenV2 {
		requirements.v2Scopes = []TokenScope{scope}
	}
	validated, err := m.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return ResourceV2{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	projection, err := m.readResourceV2ProjectionTx(ctx, tx, resourceID, validated.UserID, false)
	if err != nil {
		return ResourceV2{}, err
	}
	if projection.State != "active" {
		return ResourceV2{}, ErrNotFound
	}
	if scope == TokenScopeUploadImage {
		var declared string
		var detected sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT declared_mime, detected_mime FROM m4_blobs WHERE id = ? AND owner_user_id = ?`, projection.BlobID, validated.UserID).Scan(&declared, &detected); err != nil || !detected.Valid || detected.String != declared || !validDetectedImageMIME(detected.String) {
			return ResourceV2{}, ErrAuditIntegrity
		}
	}
	return projection.metadata(), nil
}

func (m *Manager) ReplaceResourceV2(ctx context.Context, actor Actor, request ReplaceResourceV2Request) (ResourceV2, error) {
	return m.replaceResourceV2(ctx, actor, request, nil)
}

func (m *Manager) PatchResourceV2(ctx context.Context, actor Actor, request PatchResourceV2Request) (ResourceV2, error) {
	if request.ResourceID <= 0 || request.Action != "move" && request.Action != "add_tags" && request.Action != "remove_tags" ||
		request.Action == "move" && (request.FolderID <= 0 || request.TagIDs != nil) ||
		request.Action != "move" && (request.FolderID != 0 || len(request.TagIDs) == 0) {
		return ResourceV2{}, ErrInvalidInput
	}
	if _, err := normalizeTagIDs(request.TagIDs); err != nil {
		return ResourceV2{}, err
	}
	return m.replaceResourceV2(ctx, actor, ReplaceResourceV2Request{ResourceID: request.ResourceID, Audit: request.Audit}, &request)
}

func (m *Manager) replaceResourceV2(ctx context.Context, actor Actor, request ReplaceResourceV2Request, patch *PatchResourceV2Request) (ResourceV2, error) {
	if err := validateContext(ctx); err != nil {
		return ResourceV2{}, err
	}
	if patch == nil && (request.ResourceID <= 0 || request.FolderID <= 0 || validateResourceName(request.Name) != nil ||
		validateContentInputText(request.Title, 0, 255, false) != nil || validateContentInputText(request.Description, 0, 4096, false) != nil) {
		return ResourceV2{}, ErrInvalidInput
	}
	tagIDs, err := normalizeTagIDs(request.TagIDs)
	if err != nil {
		return ResourceV2{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return ResourceV2{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourceV2{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return ResourceV2{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := m.readResourceV2ProjectionTx(ctx, tx, request.ResourceID, validated.UserID, true)
	if err != nil {
		return ResourceV2{}, err
	}
	if before.State != "active" {
		return ResourceV2{}, ErrConflict
	}
	if patch != nil {
		request.FolderID, request.Name, request.Title, request.Description = before.FolderID, before.Name, before.Title, before.Description
		tagSet := make(map[int64]bool, len(before.Tags))
		for _, tag := range before.Tags {
			tagSet[tag.Tag.ID] = true
		}
		if patch.Action == "move" {
			request.FolderID = patch.FolderID
		} else {
			if _, err := m.readOwnedTagsTx(ctx, tx, patch.TagIDs, validated.UserID, true); err != nil {
				return ResourceV2{}, err
			}
			for _, id := range patch.TagIDs {
				if patch.Action == "add_tags" {
					tagSet[id] = true
				} else {
					delete(tagSet, id)
				}
			}
		}
		tagIDs = make([]int64, 0, len(tagSet))
		for id := range tagSet {
			tagIDs = append(tagIDs, id)
		}
		sort.Slice(tagIDs, func(i, j int) bool { return tagIDs[i] < tagIDs[j] })
		if _, err := normalizeTagIDs(tagIDs); err != nil {
			return ResourceV2{}, err
		}
	}
	folder, err := m.readFolderProjectionTx(ctx, tx, request.FolderID, validated.UserID, true)
	if err != nil {
		return ResourceV2{}, err
	}
	requestedTags, err := m.readOwnedTagsTx(ctx, tx, tagIDs, validated.UserID, true)
	if err != nil {
		return ResourceV2{}, err
	}
	if before.FolderID == request.FolderID && before.Name == request.Name && before.Title == request.Title && before.Description == request.Description && sameResourceTagIDs(before.Tags, tagIDs) {
		if patch != nil {
			return before.metadata(), nil
		}
		return ResourceV2{}, ErrNoChange
	}
	now := m.now()
	if now.UnixMicro() < before.UpdatedAt || now.UnixMicro() < folder.UpdatedAt {
		return ResourceV2{}, ErrAuditIntegrity
	}
	for _, tag := range requestedTags {
		if now.UnixMicro() < tag.UpdatedAt {
			return ResourceV2{}, ErrAuditIntegrity
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE m4_resources SET folder_id = ?, name = ?, title = ?, description = ?, updated_at = ? WHERE id = ? AND owner_user_id = ? AND state = 'active'`, request.FolderID, request.Name, request.Title, request.Description, now.UnixMicro(), request.ResourceID, validated.UserID)
	if err != nil {
		return ResourceV2{}, ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil || changed < 0 || changed > 1 {
		return ResourceV2{}, ErrInternal
	}
	if changed == 0 {
		var state string
		if err := tx.QueryRowContext(ctx, `SELECT state FROM m4_resources WHERE id = ? AND owner_user_id = ?`, request.ResourceID, validated.UserID).Scan(&state); err == sql.ErrNoRows {
			return ResourceV2{}, ErrNotFound
		} else if err != nil {
			return ResourceV2{}, ErrInternal
		} else if state != "active" {
			return ResourceV2{}, ErrConflict
		}
	}
	if err := replaceResourceTagsTx(ctx, tx, before, requestedTags, now.UnixMicro()); err != nil {
		return ResourceV2{}, err
	}
	after, err := m.readResourceV2ProjectionTx(ctx, tx, request.ResourceID, validated.UserID, true)
	if err != nil {
		return ResourceV2{}, err
	}
	if err := m.appendResourceV2ReplaceAuditTx(ctx, tx, now, validated, metadata, before, after); err != nil {
		return ResourceV2{}, err
	}
	if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return ResourceV2{}, err
	}
	if err := commit(tx); err != nil {
		return ResourceV2{}, err
	}
	return after.metadata(), nil
}

func (m *Manager) ListTags(ctx context.Context, actor Actor) (TagPage, error) {
	if err := validateContext(ctx); err != nil {
		return TagPage{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return TagPage{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return TagPage{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, owner_user_id, name, created_at, updated_at FROM m4_tags WHERE owner_user_id = ? ORDER BY name, id`, validated.UserID)
	if err != nil {
		return TagPage{}, ErrInternal
	}
	defer rows.Close()
	tags := make([]Tag, 0)
	for rows.Next() {
		projection, err := scanTagProjection(rows)
		if err != nil {
			return TagPage{}, err
		}
		tags = append(tags, projection.metadata())
	}
	if err := rows.Err(); err != nil {
		return TagPage{}, ErrInternal
	}
	return TagPage{Tags: tags}, nil
}

func (m *Manager) GetTag(ctx context.Context, actor Actor, tagID int64) (Tag, error) {
	if err := validateContext(ctx); err != nil {
		return Tag{}, err
	}
	if tagID <= 0 {
		return Tag{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Tag{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return Tag{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	tag, err := m.readTagProjectionTx(ctx, tx, tagID, validated.UserID, false)
	if err != nil {
		return Tag{}, err
	}
	return tag.metadata(), nil
}

func (m *Manager) CreateTag(ctx context.Context, actor Actor, request CreateTagRequest) (Tag, error) {
	if err := validateContext(ctx); err != nil {
		return Tag{}, err
	}
	if validateTagName(request.Name) != nil {
		return Tag{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return Tag{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Tag{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return Tag{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if tagNameExistsTx(ctx, tx, validated.UserID, request.Name, 0) {
		return Tag{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() <= 0 {
		return Tag{}, ErrInvalidInput
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m4_tags (owner_user_id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`, validated.UserID, request.Name, now.UnixMicro(), now.UnixMicro())
	if err != nil {
		if mysqlDuplicateKeyError(err, "m4_tags_owner_name_uq") || m.dialect != migrate.MySQL && tagNameExistsTx(ctx, tx, validated.UserID, request.Name, 0) {
			return Tag{}, ErrConflict
		}
		return Tag{}, ErrInternal
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		return Tag{}, ErrInternal
	}
	projection := tagProjection{ID: id, OwnerID: validated.UserID, Name: request.Name, CreatedAt: now.UnixMicro(), UpdatedAt: now.UnixMicro()}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "tag", TargetID: strconv.FormatInt(id, 10), Action: "tag.create", Result: "success", Reason: "tag_created", After: m.tagAuditState(projection),
	}}); err != nil {
		return Tag{}, err
	}
	if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return Tag{}, err
	}
	if err := commit(tx); err != nil {
		return Tag{}, err
	}
	return projection.metadata(), nil
}

func (m *Manager) ReplaceTag(ctx context.Context, actor Actor, request ReplaceTagRequest) (Tag, error) {
	if err := validateContext(ctx); err != nil {
		return Tag{}, err
	}
	if request.TagID <= 0 || validateTagName(request.Name) != nil {
		return Tag{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return Tag{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Tag{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return Tag{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := m.readTagProjectionTx(ctx, tx, request.TagID, validated.UserID, true)
	if err != nil {
		return Tag{}, err
	}
	if before.Name == request.Name {
		return Tag{}, ErrNoChange
	}
	if tagNameExistsTx(ctx, tx, validated.UserID, request.Name, request.TagID) {
		return Tag{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() < before.UpdatedAt {
		return Tag{}, ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m4_tags SET name = ?, updated_at = ? WHERE id = ? AND owner_user_id = ?`, request.Name, now.UnixMicro(), request.TagID, validated.UserID)
	if err != nil {
		if mysqlDuplicateKeyError(err, "m4_tags_owner_name_uq") || m.dialect != migrate.MySQL && tagNameExistsTx(ctx, tx, validated.UserID, request.Name, request.TagID) {
			return Tag{}, ErrConflict
		}
		return Tag{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return Tag{}, ErrNotFound
	}
	after := before
	after.Name, after.UpdatedAt = request.Name, now.UnixMicro()
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "tag", TargetID: strconv.FormatInt(request.TagID, 10), Action: "tag.replace", Result: "success", Reason: "tag_replaced", Before: m.tagAuditState(before), After: m.tagAuditState(after),
	}}); err != nil {
		return Tag{}, err
	}
	if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return Tag{}, err
	}
	if err := commit(tx); err != nil {
		return Tag{}, err
	}
	return after.metadata(), nil
}

func (m *Manager) DeleteTag(ctx context.Context, actor Actor, request DeleteTagRequest) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if request.TagID <= 0 {
		return ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	beforeTag, err := m.readTagProjectionTx(ctx, tx, request.TagID, validated.UserID, true)
	if err != nil {
		return err
	}
	associationQuery := `SELECT resource_id FROM m4_resource_tags WHERE tag_id = ? AND owner_user_id = ? ORDER BY resource_id`
	if m.dialect == migrate.MySQL {
		associationQuery += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, associationQuery, request.TagID, validated.UserID)
	if err != nil {
		return ErrInternal
	}
	resourceIDs := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		resourceIDs = append(resourceIDs, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	now := m.now()
	if now.UnixMicro() < beforeTag.UpdatedAt {
		return ErrAuditIntegrity
	}
	for _, resourceID := range resourceIDs {
		before, err := m.readResourceV2ProjectionTx(ctx, tx, resourceID, validated.UserID, true)
		if err != nil {
			return err
		}
		if now.UnixMicro() < before.UpdatedAt {
			return ErrAuditIntegrity
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM m4_resource_tags WHERE resource_id = ? AND tag_id = ? AND owner_user_id = ?`, resourceID, request.TagID, validated.UserID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		if _, err := tx.ExecContext(ctx, `UPDATE m4_resources SET updated_at = ? WHERE id = ? AND owner_user_id = ?`, now.UnixMicro(), resourceID, validated.UserID); err != nil {
			return ErrInternal
		}
		after, err := m.readResourceV2ProjectionTx(ctx, tx, resourceID, validated.UserID, true)
		if err != nil {
			return err
		}
		if err := m.appendResourceV2ReplaceAuditTx(ctx, tx, now, validated, metadata, before, after); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM m4_tags WHERE id = ? AND owner_user_id = ?`, request.TagID, validated.UserID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrNotFound
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "tag", TargetID: strconv.FormatInt(request.TagID, 10), Action: "tag.delete", Result: "success", Reason: "tag_deleted", Before: m.tagAuditState(beforeTag), After: map[string]interface{}{},
	}}); err != nil {
		return err
	}
	if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return err
	}
	return commit(tx)
}

func validateContentText(value string, minimum, maximum int) error {
	if !utf8.ValidString(value) {
		return ErrInvalidInput
	}
	length := utf8.RuneCountInString(value)
	if length < minimum || length > maximum {
		return ErrInvalidInput
	}
	return nil
}

func validateContentInputText(value string, minimum, maximum int, trimmed bool) error {
	if validateContentText(value, minimum, maximum) != nil || trimmed && strings.TrimSpace(value) != value {
		return ErrInvalidInput
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ErrInvalidInput
		}
	}
	return nil
}

func validateFolderName(value string) error {
	if validateContentInputText(value, 1, 255, true) != nil || strings.ContainsAny(value, `/\`) {
		return ErrInvalidInput
	}
	return nil
}

func validateTagName(value string) error {
	return validateContentInputText(value, 1, 255, true)
}

func validateResourceName(value string) error {
	if len(value) < 1 || len(value) > 1024 || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 1024 || strings.TrimSpace(value) != value || strings.ContainsAny(value, `/\`) {
		return ErrInvalidInput
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ErrInvalidInput
		}
	}
	return nil
}

func normalizeResourceV2Query(query ResourceV2Query) (ResourceV2Query, error) {
	if query.Limit == 0 {
		query.Limit = defaultResourceV2Page
	}
	if query.Limit < 1 || query.Limit > maxResourceV2PageSize || query.FolderID < 0 || query.TagID < 0 {
		return ResourceV2Query{}, ErrInvalidInput
	}
	if query.State == "" {
		query.State = "active"
	}
	if query.State != "active" && query.State != "recycled" {
		return ResourceV2Query{}, ErrInvalidInput
	}
	if query.Kind != "" && query.Kind != "file" && query.Kind != "text" && query.Kind != "image" {
		return ResourceV2Query{}, ErrInvalidInput
	}
	if query.Query != "" && validateContentInputText(query.Query, 1, 255, true) != nil {
		return ResourceV2Query{}, ErrInvalidInput
	}
	if query.Publication != "" && query.Publication != "public" && query.Publication != "private" || query.State == "recycled" && query.Publication != "" {
		return ResourceV2Query{}, ErrInvalidInput
	}
	for _, date := range []string{query.CreatedFrom, query.CreatedTo} {
		if date == "" {
			continue
		}
		parsed, err := time.Parse("2006-01-02", date)
		if err != nil || parsed.Format("2006-01-02") != date || parsed.Year() < 1970 || parsed.Year() > 9998 {
			return ResourceV2Query{}, ErrInvalidInput
		}
	}
	if query.CreatedFrom != "" && query.CreatedTo != "" && query.CreatedFrom > query.CreatedTo {
		return ResourceV2Query{}, ErrInvalidInput
	}
	if len(query.Cursor) > 4096 || !utf8.ValidString(query.Cursor) {
		return ResourceV2Query{}, ErrInvalidInput
	}
	return query, nil
}

func normalizeTagIDs(values []int64) ([]int64, error) {
	if len(values) > maxResourceTags {
		return nil, ErrInvalidInput
	}
	result := append([]int64(nil), values...)
	for index, id := range result {
		if id <= 0 || index > 0 && id <= result[index-1] {
			return nil, ErrInvalidInput
		}
	}
	return result, nil
}

func (m *Manager) encodeResourceV2Cursor(cursor resourceV2Cursor) (string, error) {
	payload, err := json.Marshal(cursor)
	if err != nil {
		return "", ErrInternal
	}
	mac := keyedHMAC(m.keys.Audit, "resource-v2-cursor-v1", payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

func (m *Manager) decodeResourceV2Cursor(value string, ownerID int64, query ResourceV2Query) (resourceV2Cursor, error) {
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return resourceV2Cursor{}, ErrInvalidInput
	}
	payload, err := base64.RawURLEncoding.Strict().DecodeString(parts[0])
	if err != nil || base64.RawURLEncoding.EncodeToString(payload) != parts[0] {
		return resourceV2Cursor{}, ErrInvalidInput
	}
	mac, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil || len(mac) != sha256.Size || base64.RawURLEncoding.EncodeToString(mac) != parts[1] || subtle.ConstantTimeCompare(mac, keyedHMAC(m.keys.Audit, "resource-v2-cursor-v1", payload)) != 1 {
		return resourceV2Cursor{}, ErrInvalidInput
	}
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	var cursor resourceV2Cursor
	if err := decoder.Decode(&cursor); err != nil {
		return resourceV2Cursor{}, ErrInvalidInput
	}
	now := m.now().UnixMicro()
	if err := decoder.Decode(&struct{}{}); err != io.EOF || cursor.OwnerID != ownerID || cursor.BeforeUpdatedAt <= 0 || cursor.BeforeID <= 0 ||
		cursor.ExpiresAt <= now || now <= 0 ||
		cursor.FolderID != query.FolderID || cursor.TagID != query.TagID || cursor.Kind != query.Kind || cursor.State != query.State || cursor.Query != query.Query || cursor.CreatedFrom != query.CreatedFrom || cursor.CreatedTo != query.CreatedTo || cursor.Publication != query.Publication {
		return resourceV2Cursor{}, ErrInvalidInput
	}
	return cursor, nil
}

func (m *Manager) readFolderProjectionTx(ctx context.Context, tx *sql.Tx, folderID, ownerID int64, lock bool) (folderProjection, error) {
	query := `SELECT id, owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at FROM m4_folders WHERE id = ? AND owner_user_id = ? AND status = 'active'`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	var projection folderProjection
	var parent, rootOwner, recycled sql.NullInt64
	var name, activeName sql.NullString
	err := tx.QueryRowContext(ctx, query, folderID, ownerID).Scan(&projection.ID, &projection.OwnerID, &parent, &rootOwner, &name, &activeName, &projection.Status, &projection.CreatedAt, &projection.UpdatedAt, &recycled)
	if err == sql.ErrNoRows {
		return folderProjection{}, ErrNotFound
	}
	if err != nil {
		return folderProjection{}, ErrInternal
	}
	if parent.Valid {
		projection.ParentID, projection.Name = parent.Int64, name.String
	} else {
		projection.Root = true
	}
	if !validFolderProjection(projection, rootOwner, name, activeName, recycled) {
		return folderProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func scanChildFolder(scanner rowScanner) (folderProjection, error) {
	var projection folderProjection
	if err := scanner.Scan(&projection.ID, &projection.OwnerID, &projection.ParentID, &projection.Name, &projection.Status, &projection.CreatedAt, &projection.UpdatedAt); err != nil {
		return folderProjection{}, ErrInternal
	}
	if projection.ID <= 0 || projection.OwnerID <= 0 || projection.ParentID <= 0 || projection.Status != "active" || projection.CreatedAt <= 0 || projection.UpdatedAt < projection.CreatedAt || validateContentText(projection.Name, 1, 255) != nil {
		return folderProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func validFolderProjection(folder folderProjection, rootOwner sql.NullInt64, name, activeName sql.NullString, recycled sql.NullInt64) bool {
	if folder.ID <= 0 || folder.OwnerID <= 0 || folder.Status != "active" || folder.CreatedAt <= 0 || folder.UpdatedAt < folder.CreatedAt || recycled.Valid {
		return false
	}
	if folder.Root {
		return folder.ParentID == 0 && rootOwner.Valid && rootOwner.Int64 == folder.OwnerID && !name.Valid && !activeName.Valid && folder.UpdatedAt == folder.CreatedAt
	}
	return folder.ParentID > 0 && !rootOwner.Valid && name.Valid && activeName.Valid && name.String == activeName.String && folder.Name == name.String && validateContentText(folder.Name, 1, 255) == nil
}

func (folder folderProjection) metadata() Folder {
	value := Folder{ID: folder.ID, OwnerUserID: folder.OwnerID, Name: folder.Name, Status: folder.Status, CreatedAt: fromMicros(folder.CreatedAt), UpdatedAt: fromMicros(folder.UpdatedAt)}
	if !folder.Root {
		parent := folder.ParentID
		value.ParentFolderID = &parent
	}
	return value
}

func (m *Manager) readTagProjectionTx(ctx context.Context, tx *sql.Tx, tagID, ownerID int64, lock bool) (tagProjection, error) {
	query := `SELECT id, owner_user_id, name, created_at, updated_at FROM m4_tags WHERE id = ? AND owner_user_id = ?`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	projection, err := scanTagProjection(tx.QueryRowContext(ctx, query, tagID, ownerID))
	if err == sql.ErrNoRows {
		return tagProjection{}, ErrNotFound
	}
	return projection, err
}

func scanTagProjection(scanner rowScanner) (tagProjection, error) {
	var projection tagProjection
	if err := scanner.Scan(&projection.ID, &projection.OwnerID, &projection.Name, &projection.CreatedAt, &projection.UpdatedAt); err != nil {
		return tagProjection{}, err
	}
	if projection.ID <= 0 || projection.OwnerID <= 0 || projection.CreatedAt <= 0 || projection.UpdatedAt < projection.CreatedAt || validateContentText(projection.Name, 1, 255) != nil {
		return tagProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func (tag tagProjection) metadata() Tag {
	return Tag{ID: tag.ID, OwnerUserID: tag.OwnerID, Name: tag.Name, CreatedAt: fromMicros(tag.CreatedAt), UpdatedAt: fromMicros(tag.UpdatedAt)}
}

func (m *Manager) readResourceV2ProjectionTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64, lock bool) (resourceV2Projection, error) {
	query := `SELECT r.id, r.owner_user_id, r.folder_id, r.blob_id, r.name, r.title, r.description, r.kind, r.state, r.created_at, r.updated_at, r.recycled_at, b.size_bytes, b.sha256 FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id AND b.owner_user_id = r.owner_user_id WHERE r.id = ? AND r.owner_user_id = ?`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	var projection resourceV2Projection
	err := tx.QueryRowContext(ctx, query, resourceID, ownerID).Scan(&projection.ID, &projection.OwnerID, &projection.FolderID, &projection.BlobID, &projection.Name, &projection.Title, &projection.Description, &projection.Kind, &projection.State, &projection.CreatedAt, &projection.UpdatedAt, &projection.RecycledAt, &projection.SizeBytes, &projection.SHA256)
	if err == sql.ErrNoRows {
		return resourceV2Projection{}, ErrNotFound
	}
	if err != nil {
		return resourceV2Projection{}, ErrInternal
	}
	if err := validResourceV2Projection(projection); err != nil {
		return resourceV2Projection{}, err
	}
	if _, err := m.readFolderProjectionTx(ctx, tx, projection.FolderID, ownerID, false); err != nil {
		return resourceV2Projection{}, ErrAuditIntegrity
	}
	tagQuery := `SELECT t.id, t.owner_user_id, t.name, t.created_at, t.updated_at, rt.created_at FROM m4_resource_tags rt JOIN m4_tags t ON t.id = rt.tag_id AND t.owner_user_id = rt.owner_user_id WHERE rt.resource_id = ? AND rt.owner_user_id = ? ORDER BY t.id`
	if lock && m.dialect == migrate.MySQL {
		tagQuery += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, tagQuery, resourceID, ownerID)
	if err != nil {
		return resourceV2Projection{}, ErrInternal
	}
	for rows.Next() {
		var item resourceTagProjection
		if err := rows.Scan(&item.Tag.ID, &item.Tag.OwnerID, &item.Tag.Name, &item.Tag.CreatedAt, &item.Tag.UpdatedAt, &item.CreatedAt); err != nil {
			_ = rows.Close()
			return resourceV2Projection{}, ErrInternal
		}
		if item.Tag.ID <= 0 || item.Tag.OwnerID != ownerID || item.Tag.CreatedAt <= 0 || item.Tag.UpdatedAt < item.Tag.CreatedAt || item.CreatedAt <= 0 ||
			item.CreatedAt < projection.CreatedAt || item.CreatedAt < item.Tag.CreatedAt || item.CreatedAt > projection.UpdatedAt || validateContentText(item.Tag.Name, 1, 255) != nil {
			_ = rows.Close()
			return resourceV2Projection{}, ErrAuditIntegrity
		}
		projection.Tags = append(projection.Tags, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return resourceV2Projection{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return resourceV2Projection{}, ErrInternal
	}
	return projection, nil
}

func validResourceV2Projection(projection resourceV2Projection) error {
	if projection.ID <= 0 || projection.OwnerID <= 0 || projection.FolderID <= 0 || projection.BlobID != projection.ID || projection.SizeBytes < 0 || len(projection.SHA256) != sha256.Size ||
		projection.CreatedAt <= 0 || projection.UpdatedAt < projection.CreatedAt || projection.Kind != "file" && projection.Kind != "text" ||
		validateContentText(projection.Name, 1, 1024) != nil || validateContentText(projection.Title, 0, 255) != nil || validateContentText(projection.Description, 0, 4096) != nil {
		return ErrAuditIntegrity
	}
	if projection.State == "active" && !projection.RecycledAt.Valid {
		return nil
	}
	if projection.State == "recycled" && projection.RecycledAt.Valid && projection.RecycledAt.Int64 >= projection.CreatedAt && projection.UpdatedAt >= projection.RecycledAt.Int64 {
		return nil
	}
	return ErrAuditIntegrity
}

func (projection resourceV2Projection) metadata() ResourceV2 {
	value := ResourceV2{ID: projection.ID, OwnerUserID: projection.OwnerID, FolderID: projection.FolderID, BlobID: projection.BlobID, Name: projection.Name, Title: projection.Title, Description: projection.Description, Kind: projection.Kind, State: projection.State, SizeBytes: projection.SizeBytes, SHA256: hex.EncodeToString(projection.SHA256), CreatedAt: fromMicros(projection.CreatedAt), UpdatedAt: fromMicros(projection.UpdatedAt), Tags: make([]Tag, 0, len(projection.Tags))}
	for _, item := range projection.Tags {
		value.Tags = append(value.Tags, item.Tag.metadata())
	}
	if projection.RecycledAt.Valid {
		recycled := fromMicros(projection.RecycledAt.Int64)
		value.RecycledAt = &recycled
	}
	return value
}

func folderNameExistsTx(ctx context.Context, tx *sql.Tx, ownerID, parentID int64, name string, excludingID int64) bool {
	var count int64
	return tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_folders WHERE owner_user_id = ? AND parent_folder_id = ? AND active_name = ? AND id != ?`, ownerID, parentID, name, excludingID).Scan(&count) == nil && count != 0
}

func tagNameExistsTx(ctx context.Context, tx *sql.Tx, ownerID int64, name string, excludingID int64) bool {
	var count int64
	return tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_tags WHERE owner_user_id = ? AND name = ? AND id != ?`, ownerID, name, excludingID).Scan(&count) == nil && count != 0
}

func (m *Manager) folderDescendsFromTx(ctx context.Context, tx *sql.Tx, folderID, ancestorID, ownerID int64) (bool, error) {
	return m.folderDescendsFromTxWithLock(ctx, tx, folderID, ancestorID, ownerID, true)
}

func (m *Manager) folderDescendsFromTxWithLock(ctx context.Context, tx *sql.Tx, folderID, ancestorID, ownerID int64, lock bool) (bool, error) {
	seen := make(map[int64]bool)
	query := `SELECT parent_folder_id FROM m4_folders WHERE id = ? AND owner_user_id = ? AND status = 'active'`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	for folderID > 0 {
		if folderID == ancestorID {
			return true, nil
		}
		if seen[folderID] {
			return false, ErrAuditIntegrity
		}
		seen[folderID] = true
		var parent sql.NullInt64
		if err := tx.QueryRowContext(ctx, query, folderID, ownerID).Scan(&parent); err != nil {
			return false, ErrAuditIntegrity
		}
		if !parent.Valid {
			return false, nil
		}
		folderID = parent.Int64
	}
	return false, ErrAuditIntegrity
}

func (m *Manager) readOwnedTagsTx(ctx context.Context, tx *sql.Tx, tagIDs []int64, ownerID int64, lock bool) ([]tagProjection, error) {
	result := make([]tagProjection, 0, len(tagIDs))
	for _, id := range tagIDs {
		tag, err := m.readTagProjectionTx(ctx, tx, id, ownerID, lock)
		if err != nil {
			return nil, err
		}
		result = append(result, tag)
	}
	return result, nil
}

func sameResourceTagIDs(tags []resourceTagProjection, ids []int64) bool {
	if len(tags) != len(ids) {
		return false
	}
	for index := range tags {
		if tags[index].Tag.ID != ids[index] {
			return false
		}
	}
	return true
}

func replaceResourceTagsTx(ctx context.Context, tx *sql.Tx, before resourceV2Projection, requested []tagProjection, now int64) error {
	existing := make(map[int64]int64, len(before.Tags))
	for _, item := range before.Tags {
		existing[item.Tag.ID] = item.CreatedAt
	}
	wanted := make(map[int64]bool, len(requested))
	for _, tag := range requested {
		wanted[tag.ID] = true
		if _, ok := existing[tag.ID]; ok {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m4_resource_tags (resource_id, tag_id, owner_user_id, created_at) VALUES (?, ?, ?, ?)`, before.ID, tag.ID, before.OwnerID, now); err != nil {
			return ErrInternal
		}
	}
	for tagID := range existing {
		if wanted[tagID] {
			continue
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM m4_resource_tags WHERE resource_id = ? AND tag_id = ? AND owner_user_id = ?`, before.ID, tagID, before.OwnerID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) folderBinding(folder folderProjection) string {
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "folder-projection-v1", encodeInt64(folder.ID), encodeInt64(folder.OwnerID), encodeInt64(folder.ParentID), []byte(folder.Name), []byte(folder.Status), encodeInt64(folder.CreatedAt), encodeInt64(folder.UpdatedAt)))
}

func (m *Manager) folderAuditState(folder folderProjection) map[string]interface{} {
	return map[string]interface{}{"binding": m.folderBinding(folder), "created_at": folder.CreatedAt, "owner_id": folder.OwnerID, "parent_id": folder.ParentID, "updated_at": folder.UpdatedAt}
}

func (m *Manager) tagBinding(tag tagProjection) string {
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "tag-projection-v1", encodeInt64(tag.ID), encodeInt64(tag.OwnerID), []byte(tag.Name), encodeInt64(tag.CreatedAt), encodeInt64(tag.UpdatedAt)))
}

func (m *Manager) tagAuditState(tag tagProjection) map[string]interface{} {
	return map[string]interface{}{"binding": m.tagBinding(tag), "created_at": tag.CreatedAt, "owner_id": tag.OwnerID, "updated_at": tag.UpdatedAt}
}

func (m *Manager) resourceV2Binding(projection resourceV2Projection) string {
	parts := [][]byte{encodeInt64(projection.ID), encodeInt64(projection.OwnerID), encodeInt64(projection.FolderID), encodeInt64(projection.BlobID), []byte(projection.Name), []byte(projection.Title), []byte(projection.Description), []byte(projection.Kind), []byte(projection.State), encodeInt64(projection.CreatedAt), encodeInt64(projection.UpdatedAt), encodeNullableInt64(projection.RecycledAt), encodeInt64(int64(len(projection.Tags)))}
	for _, item := range projection.Tags {
		parts = append(parts, encodeInt64(item.Tag.ID), encodeInt64(item.CreatedAt))
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "resource-v2-projection-v1", parts...))
}

func (m *Manager) resourceV2MetadataBinding(projection resourceV2Projection) string {
	parts := [][]byte{encodeInt64(projection.ID), encodeInt64(projection.OwnerID), encodeInt64(projection.FolderID), encodeInt64(projection.BlobID), []byte(projection.Name), []byte(projection.Title), []byte(projection.Description), []byte(projection.Kind), encodeInt64(int64(len(projection.Tags)))}
	for _, item := range projection.Tags {
		parts = append(parts, encodeInt64(item.Tag.ID), encodeInt64(item.CreatedAt))
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "resource-v2-metadata-v1", parts...))
}

func (m *Manager) resourceV2AuditState(projection resourceV2Projection) map[string]interface{} {
	recycled := interface{}(nil)
	if projection.RecycledAt.Valid {
		recycled = projection.RecycledAt.Int64
	}
	return map[string]interface{}{
		"binding": m.resourceV2Binding(projection), "created_at": projection.CreatedAt, "metadata_binding": m.resourceV2MetadataBinding(projection),
		"owner_id": projection.OwnerID, "recycled_at": recycled, "state": projection.State, "updated_at": projection.UpdatedAt,
	}
}

func (m *Manager) appendResourceV2ReplaceAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, actor validatedActor, metadata AuditMetadata, before, after resourceV2Projection) error {
	return m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &actor.UserID, AuthMethod: actor.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "resource_v2", TargetID: strconv.FormatInt(before.ID, 10), Action: "resource_v2.replace", Result: "success", Reason: "resource_v2_replaced", Before: m.resourceV2AuditState(before), After: m.resourceV2AuditState(after),
	}})
}

func (m *Manager) verifyMutableContentProjectionsTx(ctx context.Context, tx *sql.Tx, roots map[int64]contentAuthorityRoot) error {
	if err := m.verifyP2ContentActorAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyFolderProjectionsTx(ctx, tx, roots); err != nil {
		return err
	}
	if err := m.verifyTagProjectionsTx(ctx, tx); err != nil {
		return err
	}
	return m.verifyResourceV2ProjectionsTx(ctx, tx, roots)
}

func (m *Manager) verifyP2ContentActorAuthorityTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action IN ('folder.create', 'folder.replace', 'resource_v2.initialize', 'resource_v2.replace', 'tag.create', 'tag.replace', 'tag.delete') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	type request struct{ eventID, actorID, ownerID int64 }
	requests := make([]request, 0)
	stateRequests := make(map[int64][]int64)
	for rows.Next() {
		eventID, _, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		methodOK := record.AuthMethod == AuthMethodSession || record.Event.Action == "resource_v2.initialize" && record.AuthMethod == AuthMethodAPIToken
		if err != nil || eventID <= 0 || record.ActorUserID == nil || !methodOK {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		state := record.Event.After
		if record.Event.Action == "tag.delete" {
			state = record.Event.Before
		}
		ownerID, ok := auditIntegerField(state, "owner_id")
		if !ok || ownerID <= 0 || *record.ActorUserID != ownerID {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		requests = append(requests, request{eventID: eventID, actorID: *record.ActorUserID, ownerID: ownerID})
		stateRequests[eventID] = append(stateRequests[eventID], *record.ActorUserID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	states, err := m.userAuthorityStatesAtEventsTx(ctx, tx, stateRequests)
	if err != nil {
		return err
	}
	for _, request := range requests {
		state, ok := states[request.eventID][request.actorID]
		if !ok || !activeAuditUser(state) || state.ID != request.ownerID {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) verifyFolderProjectionsTx(ctx context.Context, tx *sql.Tx, roots map[int64]contentAuthorityRoot) error {
	cutoverID, err := contentAuthorityCutoverEventTx(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at FROM m4_folders WHERE parent_folder_id IS NOT NULL ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	current := make(map[int64]folderProjection)
	for rows.Next() {
		var item folderProjection
		var parent, rootOwner, recycled sql.NullInt64
		var name, activeName sql.NullString
		if err := rows.Scan(&item.ID, &item.OwnerID, &parent, &rootOwner, &name, &activeName, &item.Status, &item.CreatedAt, &item.UpdatedAt, &recycled); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		item.ParentID, item.Name = parent.Int64, name.String
		if !validFolderProjection(item, rootOwner, name, activeName, recycled) || current[item.ID].ID != 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		current[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	for _, item := range current {
		if parent, ok := current[item.ParentID]; ok {
			if parent.OwnerID != item.OwnerID {
				return ErrAuditIntegrity
			}
		} else if root, ok := roots[item.OwnerID]; !ok || root.id != item.ParentID {
			return ErrAuditIntegrity
		}
		cycle, err := folderDescendsFromCurrent(item.ID, item.ID, item.OwnerID, current, roots)
		if err != nil || cycle {
			return ErrAuditIntegrity
		}
	}
	states := make(map[int64]folderMutationAuditState)
	rows, err = tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action IN ('folder.create', 'folder.replace') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		id, idOK := auditPositiveDecimal(record.Event.TargetID)
		after, afterOK := readFolderMutationAuditState(record.Event.After)
		if err != nil || eventID <= cutoverID || !idOK || !afterOK || after.ownerID <= 0 || occurred != after.updatedAt || record.ActorUserID == nil || *record.ActorUserID != after.ownerID || record.AuthMethod != AuthMethodSession {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if record.Event.Action == "folder.create" {
			if _, exists := states[id]; exists || !auditExactFields(record.Event.Before) || after.createdAt != after.updatedAt {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		} else {
			before, beforeOK := readFolderMutationAuditState(record.Event.Before)
			prior, exists := states[id]
			if !beforeOK || !exists || !sameFolderMutationState(before, prior) || before.ownerID != after.ownerID || before.createdAt != after.createdAt || after.updatedAt < before.updatedAt || before.binding == after.binding {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		}
		if !folderReplayParentOwned(after.parentID, after.ownerID, states, roots) || folderReplayCycle(id, after.parentID, states) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		states[id] = after
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil || len(states) != len(current) {
		return ErrAuditIntegrity
	}
	for id, item := range current {
		state, ok := states[id]
		if !ok || state.binding != m.folderBinding(item) {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func folderReplayParentOwned(parentID, ownerID int64, states map[int64]folderMutationAuditState, roots map[int64]contentAuthorityRoot) bool {
	if parent, ok := states[parentID]; ok {
		return parent.ownerID == ownerID
	}
	root, ok := roots[ownerID]
	return ok && root.id == parentID
}

func folderReplayCycle(folderID, parentID int64, states map[int64]folderMutationAuditState) bool {
	seen := map[int64]bool{folderID: true}
	for parentID > 0 {
		if seen[parentID] {
			return true
		}
		seen[parentID] = true
		parent, ok := states[parentID]
		if !ok {
			return false
		}
		parentID = parent.parentID
	}
	return false
}

func folderDescendsFromCurrent(startID, ancestorID, ownerID int64, folders map[int64]folderProjection, roots map[int64]contentAuthorityRoot) (bool, error) {
	seen := make(map[int64]bool)
	current := folders[startID].ParentID
	for current > 0 {
		if current == ancestorID {
			return true, nil
		}
		if seen[current] {
			return false, ErrAuditIntegrity
		}
		seen[current] = true
		if parent, ok := folders[current]; ok {
			if parent.OwnerID != ownerID {
				return false, ErrAuditIntegrity
			}
			current = parent.ParentID
			continue
		}
		root, ok := roots[ownerID]
		if !ok || root.id != current {
			return false, ErrAuditIntegrity
		}
		return false, nil
	}
	return false, ErrAuditIntegrity
}

func (m *Manager) verifyTagProjectionsTx(ctx context.Context, tx *sql.Tx) error {
	cutoverID, err := contentAuthorityCutoverEventTx(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, owner_user_id, name, created_at, updated_at FROM m4_tags ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	current := make(map[int64]tagProjection)
	for rows.Next() {
		item, err := scanTagProjection(rows)
		if err != nil || current[item.ID].ID != 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		current[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	states := make(map[int64]tagMutationAuditState)
	created := make(map[int64]bool)
	rows, err = tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action IN ('tag.create', 'tag.replace', 'tag.delete') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		id, idOK := auditPositiveDecimal(record.Event.TargetID)
		if err != nil || eventID <= cutoverID || !idOK || record.ActorUserID == nil || record.AuthMethod != AuthMethodSession {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if record.Event.Action == "tag.create" {
			after, ok := readTagMutationAuditState(record.Event.After)
			if !ok || *record.ActorUserID != after.ownerID || occurred != after.updatedAt || after.createdAt != after.updatedAt || !auditExactFields(record.Event.Before) || states[id].ownerID != 0 || created[id] {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			created[id] = true
			states[id] = after
			continue
		}
		before, beforeOK := readTagMutationAuditState(record.Event.Before)
		prior, exists := states[id]
		if !beforeOK || !exists || !sameTagMutationState(before, prior) || *record.ActorUserID != before.ownerID {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if record.Event.Action == "tag.delete" {
			if !auditExactFields(record.Event.After) || occurred < before.updatedAt {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			delete(states, id)
			continue
		}
		after, afterOK := readTagMutationAuditState(record.Event.After)
		if !afterOK || occurred != after.updatedAt || after.ownerID != before.ownerID || after.createdAt != before.createdAt || after.updatedAt < before.updatedAt || before.binding == after.binding {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		states[id] = after
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil || len(states) != len(current) {
		return ErrAuditIntegrity
	}
	for id, item := range current {
		state, ok := states[id]
		if !ok || state.binding != m.tagBinding(item) {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) verifyResourceV2ProjectionsTx(ctx context.Context, tx *sql.Tx, roots map[int64]contentAuthorityRoot) error {
	cutoverID, err := contentAuthorityCutoverEventTx(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, owner_user_id FROM m4_resources ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	type ownedID struct{ id, owner int64 }
	ids := make([]ownedID, 0)
	knownIDs := make(map[int64]bool)
	for rows.Next() {
		var item ownedID
		if err := rows.Scan(&item.id, &item.owner); err != nil || item.id <= 0 || item.owner <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		ids = append(ids, item)
		knownIDs[item.id] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	boundAssociations := int64(0)
	for _, item := range ids {
		current, err := m.readResourceV2ProjectionTx(ctx, tx, item.id, item.owner, false)
		if err != nil {
			return err
		}
		legacy, err := m.readResourceProjectionTx(ctx, tx, item.id)
		if err != nil || legacy.OwnerID != item.owner || current.BlobID != legacy.ResourceID || current.CreatedAt != legacy.CreatedAt ||
			legacy.Status == ResourceStatusActive && (current.State != "active" || current.RecycledAt.Valid) ||
			legacy.Status == ResourceStatusDeleted && (current.State != "recycled" || !current.RecycledAt.Valid || !legacy.DeletedAt.Valid || current.RecycledAt.Int64 != legacy.DeletedAt.Int64) {
			return ErrAuditIntegrity
		}
		root, ok := roots[item.owner]
		if !ok {
			return ErrAuditIntegrity
		}
		if err := m.verifyResourceV2AuditReplayTx(ctx, tx, legacy, current, root.id, cutoverID); err != nil {
			return err
		}
		boundAssociations += int64(len(current.Tags))
	}
	var associationCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_resource_tags`).Scan(&associationCount); err != nil || associationCount < 0 {
		return ErrAuditIntegrity
	}
	if boundAssociations != associationCount {
		return ErrAuditIntegrity
	}
	rows, err = tx.QueryContext(ctx, `SELECT target_id FROM m1_audit_events WHERE target_type = 'resource_v2' AND action IN ('resource_v2.initialize', 'resource_v2.replace') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		id, ok := auditPositiveDecimal(target)
		if !ok || !knownIDs[id] {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	return nil
}

func contentAuthorityCutoverEventTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	var cutoverID int64
	if err := tx.QueryRowContext(ctx, `SELECT cutover_event_id FROM m4_content_authority WHERE id = 1`).Scan(&cutoverID); err != nil || cutoverID <= 0 {
		return 0, ErrAuditIntegrity
	}
	return cutoverID, nil
}

func (m *Manager) verifyResourceV2AuditReplayTx(ctx context.Context, tx *sql.Tx, legacy resourceProjection, current resourceV2Projection, rootID, cutoverID int64) error {
	var commitID, commitOccurred int64
	var commitActor sql.NullInt64
	var commitMethod, commitRequestID, commitSource string
	if err := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, request_id, source_channel FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.committed'`, legacy.StorageKey).Scan(&commitID, &commitOccurred, &commitActor, &commitMethod, &commitRequestID, &commitSource); err != nil || commitID <= 0 || !commitActor.Valid {
		return ErrAuditIntegrity
	}
	var lifecycleID, lifecycleOccurred int64
	var lifecycleActor sql.NullInt64
	var lifecycleAction, lifecycleMethod, lifecycleRequestID, lifecycleSource string
	if err := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, action, request_id, source_channel FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action IN ('resource.create', 'resource.adopt')`, strconv.FormatInt(legacy.ResourceID, 10)).Scan(&lifecycleID, &lifecycleOccurred, &lifecycleActor, &lifecycleMethod, &lifecycleAction, &lifecycleRequestID, &lifecycleSource); err != nil || lifecycleID <= 0 || lifecycleOccurred < legacy.CreatedAt {
		return ErrAuditIntegrity
	}
	boundary := cutoverID
	baselineUpdated := lifecycleOccurred
	if lifecycleID > boundary {
		boundary = lifecycleID
	}
	baseline := resourceV2Projection{ID: legacy.ResourceID, OwnerID: legacy.OwnerID, FolderID: rootID, BlobID: legacy.ResourceID, Name: legacy.OriginalFilename, Title: "", Description: "", Kind: "file", State: "active", CreatedAt: legacy.CreatedAt, UpdatedAt: baselineUpdated, SizeBytes: legacy.ExpectedSize, SHA256: append([]byte(nil), legacy.SHA256...)}
	var err error
	state, ok := readResourceV2MutationAuditState(m.resourceV2AuditState(baseline))
	if !ok {
		return ErrAuditIntegrity
	}
	reservedMetadata := intake.Metadata{}
	reservationExtended := false
	if lifecycleAction == "resource.create" {
		reservedMetadata, reservationExtended, err = m.readIntakeReservationMetadataAudit(ctx, tx, legacy.StorageKey, legacy.OwnerID, legacy.ExpectedSize)
		if err != nil {
			return err
		}
	} else if lifecycleAction != "resource.adopt" {
		return ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE (target_type = 'resource' AND target_id = ? AND action IN ('resource.delete', 'resource.restore')) OR (target_type = 'resource_v2' AND target_id = ? AND action IN ('resource_v2.initialize', 'resource_v2.replace')) ORDER BY event_id`, strconv.FormatInt(legacy.ResourceID, 10), strconv.FormatInt(legacy.ResourceID, 10))
	if err != nil {
		return ErrAuditIntegrity
	}
	events := make([]resourceLifecycleAuditEvent, 0)
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil || eventID <= 0 || occurred <= 0 || record.Event.TargetID != strconv.FormatInt(legacy.ResourceID, 10) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		events = append(events, resourceLifecycleAuditEvent{id: eventID, occurred: occurred, record: record})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	authorized, err := m.lifecycleAuthoritiesTx(ctx, tx, events, legacy.OwnerID, boundary)
	if err != nil {
		return err
	}
	initialized := false
	for _, item := range events {
		eventID, occurred, record := item.id, item.occurred, item.record
		before, beforeOK := readResourceV2MutationAuditState(record.Event.Before)
		after, afterOK := readResourceV2MutationAuditState(record.Event.After)
		switch record.Event.Action {
		case "resource.delete", "resource.restore":
			next, ok := m.resourceV2LifecycleOverlay(state, record, occurred, current)
			if !ok {
				return ErrAuditIntegrity
			}
			if eventID > boundary && !authorized[eventID] {
				return ErrAuditIntegrity
			}
			state = next
		case "resource_v2.initialize":
			if eventID <= cutoverID || initialized || !reservationExtended {
				return ErrAuditIntegrity
			}
			expected := intakeInitializedResourceV2(legacy, reservedMetadata, rootID, occurred)
			expectedState, expectedOK := readResourceV2MutationAuditState(m.resourceV2AuditState(expected))
			methodOK := record.AuthMethod == AuthMethodSession || record.AuthMethod == AuthMethodAPIToken
			if !expectedOK || !auditExactFields(record.Event.Before) || !afterOK || !sameResourceV2MutationState(after, expectedState) ||
				commitID+1 != lifecycleID || eventID != lifecycleID+1 || occurred != lifecycleOccurred || occurred != commitOccurred || !lifecycleActor.Valid || record.ActorUserID == nil ||
				*record.ActorUserID != lifecycleActor.Int64 || *record.ActorUserID != commitActor.Int64 || !resourceCreateAuthMethodMatches(AuthMethod(lifecycleMethod), AuthMethod(commitMethod)) ||
				string(record.AuthMethod) != commitMethod || record.Metadata.RequestID != lifecycleRequestID || record.Metadata.RequestID != commitRequestID ||
				string(record.Metadata.Source) != lifecycleSource || string(record.Metadata.Source) != commitSource ||
				record.Event.Reason != "resource_v2_initialized" || !methodOK {
				return ErrAuditIntegrity
			}
			state = after
			initialized = true
		case "resource_v2.replace":
			expected := state
			if expected.binding == "" {
				expected.binding = before.binding
			}
			if eventID <= cutoverID || record.Event.Reason != "resource_v2_replaced" || !beforeOK || !afterOK || !sameResourceV2MutationState(before, expected) ||
				occurred != after.updatedAt || record.AuthMethod != AuthMethodSession || record.ActorUserID == nil || *record.ActorUserID != legacy.OwnerID {
				return ErrAuditIntegrity
			}
			state = after
		default:
			return ErrAuditIntegrity
		}
	}
	if initialized != reservationExtended {
		return ErrAuditIntegrity
	}
	final, ok := readResourceV2MutationAuditState(m.resourceV2AuditState(current))
	if !ok {
		return ErrAuditIntegrity
	}
	if !sameResourceV2MutationState(state, final) {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) resourceV2LifecycleOverlay(state resourceV2MutationAuditState, record auditRecord, occurred int64, current resourceV2Projection) (resourceV2MutationAuditState, bool) {
	if record.Event.TargetType != "resource" || record.Event.Result != "success" || record.ActorUserID == nil || record.AuthMethod != AuthMethodSession || occurred <= 0 || occurred < state.updatedAt {
		return resourceV2MutationAuditState{}, false
	}
	beforeStatus, beforeOK := auditStringField(record.Event.Before, "status")
	afterStatus, afterOK := auditStringField(record.Event.After, "status")
	if !beforeOK || !afterOK || !((auditExactFields(record.Event.Before, "status") && auditExactFields(record.Event.After, "status")) ||
		(auditExactFields(record.Event.Before, "binding", "binding_version", "status") && auditExactFields(record.Event.After, "binding", "binding_version", "status"))) {
		return resourceV2MutationAuditState{}, false
	}
	if beforeBinding, ok := auditStringField(record.Event.Before, "binding"); ok {
		afterBinding, afterOK := auditStringField(record.Event.After, "binding")
		beforeVersion, beforeVersionOK := auditIntegerField(record.Event.Before, "binding_version")
		afterVersion, afterVersionOK := auditIntegerField(record.Event.After, "binding_version")
		if !afterOK || !validLowerHex(beforeBinding, 64) || !validLowerHex(afterBinding, 64) || !beforeVersionOK || !afterVersionOK || beforeVersion != resourceBindingVersion || afterVersion != resourceBindingVersion {
			return resourceV2MutationAuditState{}, false
		}
	}
	next := state
	switch record.Event.Action {
	case "resource.delete":
		if record.Event.Reason != "resource_deleted" || beforeStatus != ResourceStatusActive || afterStatus != ResourceStatusDeleted || state.state != "active" || state.recycledAt != nil {
			return resourceV2MutationAuditState{}, false
		}
		next.state, next.recycledAt, next.updatedAt = "recycled", &occurred, occurred
	case "resource.restore":
		if record.Event.Reason != "resource_restored" || beforeStatus != ResourceStatusDeleted || afterStatus != ResourceStatusActive || state.state != "recycled" || state.recycledAt == nil {
			return resourceV2MutationAuditState{}, false
		}
		next.state, next.recycledAt, next.updatedAt = "active", nil, occurred
	default:
		return resourceV2MutationAuditState{}, false
	}
	// The resource event binds m2, not m4. Reconstruct the m4 binding only
	// when its metadata is still the current metadata; otherwise the next
	// authenticated resource_v2.replace event supplies the historical binding.
	next.binding = ""
	if state.metadataBinding == m.resourceV2MetadataBinding(current) {
		next.binding = m.resourceV2Binding(projectionForMutationState(current, next))
	}
	return next, next.ownerID == state.ownerID && next.createdAt == state.createdAt && next.metadataBinding == state.metadataBinding
}

func projectionForMutationState(projection resourceV2Projection, state resourceV2MutationAuditState) resourceV2Projection {
	projection.State, projection.UpdatedAt = state.state, state.updatedAt
	if state.recycledAt == nil {
		projection.RecycledAt = sql.NullInt64{}
	} else {
		projection.RecycledAt = sql.NullInt64{Int64: *state.recycledAt, Valid: true}
	}
	return projection
}

func intakeInitializedResourceV2(legacy resourceProjection, metadata intake.Metadata, rootID, occurred int64) resourceV2Projection {
	kind := "file"
	if metadata.Text {
		kind = "text"
	}
	folderID := metadata.FolderID
	if folderID == 0 {
		folderID = rootID
	}
	projection := resourceV2Projection{
		ID: legacy.ResourceID, OwnerID: legacy.OwnerID, FolderID: folderID, BlobID: legacy.ResourceID,
		Name: legacy.OriginalFilename, Title: metadata.Title, Description: metadata.Description, Kind: kind, State: "active",
		CreatedAt: legacy.CreatedAt, UpdatedAt: occurred, SizeBytes: legacy.ExpectedSize, SHA256: append([]byte(nil), legacy.SHA256...),
	}
	for _, tagID := range metadata.TagIDs {
		projection.Tags = append(projection.Tags, resourceTagProjection{Tag: tagProjection{ID: tagID}, CreatedAt: occurred})
	}
	return projection
}

func resourceV2DeleteOverlay(before, after resourceV2MutationAuditState, deletedAt int64) bool {
	return deletedAt > 0 && before.state == "active" && before.recycledAt == nil && after.state == "recycled" && after.recycledAt != nil &&
		*after.recycledAt == deletedAt && after.updatedAt == deletedAt && after.metadataBinding == before.metadataBinding &&
		after.ownerID == before.ownerID && after.createdAt == before.createdAt
}

func sameFolderMutationState(left, right folderMutationAuditState) bool {
	return left == right
}

func sameTagMutationState(left, right tagMutationAuditState) bool {
	return left == right
}

func sameResourceV2MutationState(left, right resourceV2MutationAuditState) bool {
	if left.binding != right.binding || left.metadataBinding != right.metadataBinding || left.state != right.state ||
		left.createdAt != right.createdAt || left.ownerID != right.ownerID || left.updatedAt != right.updatedAt || (left.recycledAt == nil) != (right.recycledAt == nil) {
		return false
	}
	return left.recycledAt == nil || *left.recycledAt == *right.recycledAt
}
