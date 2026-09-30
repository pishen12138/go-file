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
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go-file/internal/migrate"
)

const (
	PublicationStateActive      = "active"
	PublicationStateUnpublished = "unpublished"
	PublicationStateHidden      = "hidden"
	PublicationStateRevoked     = "revoked"

	PublicPublicationSortLatest    = "latest"
	PublicPublicationSortViews     = "views"
	PublicPublicationSortDownloads = "downloads"

	defaultPublicPublicationPage = 20
	maxPublicPublicationPage     = 100
	publicationCursorTTL         = 15 * time.Minute
	publicationIDAttempts        = 8
)

// PublicPublication is the complete anonymous Publication representation. It
// deliberately contains no internal User, Resource, Blob, or Publication IDs.
type PublicPublication struct {
	PublicID      string    `json:"public_id"`
	Name          string    `json:"name"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	Tags          []string  `json:"tags"`
	Type          string    `json:"type"`
	Publisher     string    `json:"publisher"`
	SizeBytes     int64     `json:"size_bytes"`
	ViewCount     int64     `json:"view_count"`
	DownloadCount int64     `json:"download_count"`
	PublishedAt   time.Time `json:"published_at"`
	DetailPath    string    `json:"detail_path"`
	RawPath       string    `json:"raw_path"`
}

// PublicPublicationQuery is normalized and bound into an opaque cursor. Empty
// filter values mean that the corresponding filter is absent.
type PublicPublicationQuery struct {
	Query       string
	Type        string
	Tag         string
	Publisher   string
	Sort        string
	SortPresent bool
	Cursor      string
	Limit       int
}

type PublicPublicationPage struct {
	Publications []PublicPublication `json:"publications"`
	HasMore      bool                `json:"has_more"`
	NextCursor   string              `json:"-"`
}

func (page PublicPublicationPage) MarshalJSON() ([]byte, error) {
	var nextCursor *string
	if page.NextCursor != "" {
		nextCursor = &page.NextCursor
	}
	return json.Marshal(struct {
		Publications []PublicPublication `json:"publications"`
		HasMore      bool                `json:"has_more"`
		NextCursor   *string             `json:"next_cursor"`
	}{Publications: page.Publications, HasMore: page.HasMore, NextCursor: nextCursor})
}

// PublicDownloadDescriptor contains the authoritative Blob descriptor needed
// by trusted HTTP code. Storage fields must never be serialized publicly.
type PublicDownloadDescriptor struct {
	TrafficAttemptID string                  `json:"-"`
	PublicID         string                  `json:"-"`
	ResourceID       int64                   `json:"-"`
	OwnerUserID      int64                   `json:"-"`
	BlobID           int64                   `json:"-"`
	Name             string                  `json:"-"`
	SizeBytes        int64                   `json:"-"`
	SHA256           string                  `json:"-"`
	StorageKey       string                  `json:"-"`
	ArtifactID       string                  `json:"-"`
	ArtifactIdentity string                  `json:"-"`
	InlineMIME       string                  `json:"-"`
	Bandwidth        DownloadBandwidthPolicy `json:"-"`
}

type PublicationManagement struct {
	ID            int64     `json:"id"`
	PublicID      string    `json:"public_id"`
	State         string    `json:"state"`
	Publisher     string    `json:"publisher"`
	ViewCount     int64     `json:"view_count"`
	DownloadCount int64     `json:"download_count"`
	PublishedAt   time.Time `json:"published_at"`
}

type ActivePublicationBlock struct {
	Reason    string    `json:"reason"`
	BlockedAt time.Time `json:"blocked_at"`
}

type ResourcePublication struct {
	ResourceID  int64                   `json:"resource_id"`
	Publication *PublicationManagement  `json:"publication"`
	ActiveBlock *ActivePublicationBlock `json:"active_block"`
}

type PublishResourceRequest struct {
	ResourceID int64
	Audit      AuditMetadata
}

type UnpublishPublicationRequest struct {
	PublicationID int64
	Audit         AuditMetadata
}

type RepublishPublicationRequest struct {
	PublicationID int64
	Audit         AuditMetadata
}

type RotatePublicationRequest struct {
	PublicationID int64
	Audit         AuditMetadata
}

type AdminPublishResourceRequest struct {
	ResourceID int64
	Audit      AuditMetadata
}

type AdminHidePublicationRequest struct {
	PublicationID int64
	Audit         AuditMetadata
}

type AdminUnhidePublicationRequest struct {
	PublicationID int64
	Audit         AuditMetadata
}

type AdminRevokePublicationRequest struct {
	PublicationID int64
	Reason        string
	Audit         AuditMetadata
}

type AdminRotatePublicationRequest struct {
	PublicationID int64
	Audit         AuditMetadata
}

type AdminClearPublicationBlockRequest struct {
	ResourceID int64
	Publish    bool
	Audit      AuditMetadata
}

type publicPublicationCursor struct {
	Query           string `json:"q"`
	Type            string `json:"t"`
	Tag             string `json:"g"`
	Publisher       string `json:"p"`
	Sort            string `json:"s"`
	SortPresent     bool   `json:"sp"`
	BeforeCount     int64  `json:"c"`
	BeforePublished int64  `json:"a"`
	BeforeID        int64  `json:"i"`
	ExpiresAt       int64  `json:"e"`
}

type publicPublicationRow struct {
	publicationID int64
	publication   PublicPublication
	descriptor    PublicDownloadDescriptor
}

// ListPublications returns only currently visible active Publications.
func (m *Manager) ListPublications(ctx context.Context, query PublicPublicationQuery) (PublicPublicationPage, error) {
	if err := validateContext(ctx); err != nil {
		return PublicPublicationPage{}, err
	}
	normalized, err := normalizePublicPublicationQuery(query)
	if err != nil {
		return PublicPublicationPage{}, err
	}
	var cursor publicPublicationCursor
	if normalized.Cursor != "" {
		cursor, err = m.decodePublicPublicationCursor(normalized.Cursor, normalized)
		if err != nil {
			return PublicPublicationPage{}, err
		}
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return PublicPublicationPage{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return PublicPublicationPage{}, err
	}
	if err := m.verifyAuditPresence(ctx, tx); err != nil {
		return PublicPublicationPage{}, err
	}
	imagePredicate, err := publicImagePredicateTx(ctx, tx)
	if err != nil {
		return PublicPublicationPage{}, err
	}
	where := []string{
		"ids.superseded_at IS NULL", "ids.public_id = p.public_id",
		"p.state = 'active'", "r.owner_user_id = p.owner_user_id", "b.id = r.blob_id", "b.owner_user_id = r.owner_user_id",
	}
	arguments := make([]interface{}, 0, 24)
	if normalized.Query != "" {
		where = append(where, `(INSTR(r.name, ?) > 0 OR INSTR(r.title, ?) > 0 OR INSTR(r.description, ?) > 0 OR INSTR(publisher.username, ?) > 0 OR EXISTS (SELECT 1 FROM m4_resource_tags qrt JOIN m4_tags qt ON qt.id = qrt.tag_id AND qt.owner_user_id = qrt.owner_user_id WHERE qrt.resource_id = r.id AND qrt.owner_user_id = r.owner_user_id AND INSTR(qt.name, ?) > 0))`)
		arguments = append(arguments, normalized.Query, normalized.Query, normalized.Query, normalized.Query, normalized.Query)
	}
	if normalized.Type == "image" {
		where = append(where, imagePredicate)
	} else if normalized.Type != "" {
		where = append(where, "r.kind = ?")
		arguments = append(arguments, normalized.Type)
		if normalized.Type == "file" {
			where = append(where, "NOT ("+imagePredicate+")")
		}
	}
	if normalized.Tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM m4_resource_tags trt JOIN m4_tags tt ON tt.id = trt.tag_id AND tt.owner_user_id = trt.owner_user_id WHERE trt.resource_id = r.id AND trt.owner_user_id = r.owner_user_id AND tt.name = ?)`)
		arguments = append(arguments, normalized.Tag)
	}
	if normalized.Publisher != "" {
		where = append(where, "publisher.username = ?")
		arguments = append(arguments, normalized.Publisher)
	}
	if cursor.BeforeID > 0 {
		switch normalized.Sort {
		case PublicPublicationSortLatest:
			where = append(where, "(p.published_at < ? OR (p.published_at = ? AND p.id < ?))")
			arguments = append(arguments, cursor.BeforePublished, cursor.BeforePublished, cursor.BeforeID)
		case PublicPublicationSortViews:
			where = append(where, "(c.view_count < ? OR (c.view_count = ? AND (p.published_at < ? OR (p.published_at = ? AND p.id < ?))))")
			arguments = append(arguments, cursor.BeforeCount, cursor.BeforeCount, cursor.BeforePublished, cursor.BeforePublished, cursor.BeforeID)
		case PublicPublicationSortDownloads:
			where = append(where, "(c.download_count < ? OR (c.download_count = ? AND (p.published_at < ? OR (p.published_at = ? AND p.id < ?))))")
			arguments = append(arguments, cursor.BeforeCount, cursor.BeforeCount, cursor.BeforePublished, cursor.BeforePublished, cursor.BeforeID)
		}
	}
	order := "p.published_at DESC, p.id DESC"
	if normalized.Sort == PublicPublicationSortViews {
		order = "c.view_count DESC, p.published_at DESC, p.id DESC"
	} else if normalized.Sort == PublicPublicationSortDownloads {
		order = "c.download_count DESC, p.published_at DESC, p.id DESC"
	}
	arguments = append(arguments, normalized.Limit+1)
	rows, err := tx.QueryContext(ctx, `SELECT p.id, p.public_id, r.name, r.title, r.description, CASE WHEN `+imagePredicate+` THEN 'image' ELSE r.kind END, publisher.username, b.size_bytes, c.view_count, c.download_count, p.published_at
		FROM m5_publications p
		JOIN m5_publication_public_ids ids ON ids.publication_id = p.id
		JOIN m4_resources r ON r.id = p.resource_id
		JOIN m4_blobs b ON b.id = r.blob_id
		JOIN m1_users owner ON owner.id = p.owner_user_id
		JOIN m1_users publisher ON publisher.id = p.publisher_user_id
		JOIN m5_publication_counters c ON c.publication_id = p.id
		WHERE `+strings.Join(where, " AND ")+` ORDER BY `+order+` LIMIT ?`, arguments...)
	if err != nil {
		return PublicPublicationPage{}, ErrInternal
	}
	positions := make([]publicPublicationRow, 0, normalized.Limit+1)
	for rows.Next() {
		item, err := scanPublicPublication(rows)
		if err != nil {
			_ = rows.Close()
			return PublicPublicationPage{}, err
		}
		positions = append(positions, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return PublicPublicationPage{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return PublicPublicationPage{}, ErrInternal
	}
	hasMore := len(positions) > normalized.Limit
	if hasMore {
		positions = positions[:normalized.Limit]
	}
	page := PublicPublicationPage{Publications: make([]PublicPublication, 0, len(positions)), HasMore: hasMore}
	for index := range positions {
		if err := m.verifyCurrentPublicationAuditTx(ctx, tx, positions[index].publicationID); err != nil {
			return PublicPublicationPage{}, err
		}
		if err := m.verifyCurrentPublicResourceTx(ctx, tx, positions[index].publicationID); err != nil {
			return PublicPublicationPage{}, err
		}
		tags, err := readPublicPublicationTagsTx(ctx, tx, positions[index].publicationID)
		if err != nil {
			return PublicPublicationPage{}, err
		}
		positions[index].publication.Tags = tags
		page.Publications = append(page.Publications, positions[index].publication)
	}
	if hasMore {
		last := positions[len(positions)-1]
		count := int64(0)
		if normalized.Sort == PublicPublicationSortViews {
			count = last.publication.ViewCount
		} else if normalized.Sort == PublicPublicationSortDownloads {
			count = last.publication.DownloadCount
		}
		page.NextCursor, err = m.encodePublicPublicationCursor(publicPublicationCursor{
			Query: normalized.Query, Type: normalized.Type, Tag: normalized.Tag, Publisher: normalized.Publisher, Sort: normalized.Sort, SortPresent: normalized.SortPresent,
			BeforeCount: count, BeforePublished: last.publication.PublishedAt.UnixMicro(), BeforeID: last.publicationID,
			ExpiresAt: m.now().Add(publicationCursorTTL).UnixMicro(),
		})
		if err != nil {
			return PublicPublicationPage{}, err
		}
	}
	return page, nil
}

// GetPublicPublication records one view event and increments the matching
// generation counter in the same transaction.
func (m *Manager) GetPublicPublication(ctx context.Context, publicID string) (PublicPublication, error) {
	if err := validateContext(ctx); err != nil {
		return PublicPublication{}, err
	}
	if !validPublicID(publicID) {
		return PublicPublication{}, ErrNotFound
	}
	row, err := m.commitPublicationAccess(ctx, publicID, "view", nil)
	if err != nil {
		return PublicPublication{}, err
	}
	row.publication.ViewCount++
	return row.publication, nil
}

// ResolvePublicDownload performs anonymous visibility resolution without
// recording a download. HEAD and GET prewrite checks use this operation.
func (m *Manager) ResolvePublicDownload(ctx context.Context, publicID string) (PublicDownloadDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if !validPublicID(publicID) {
		return PublicDownloadDescriptor{}, ErrNotFound
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return PublicDownloadDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyAuditPresence(ctx, tx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	row, err := m.readVisiblePublicPublicationTx(ctx, tx, publicID, false)
	if err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyCurrentPublicationAuditTx(ctx, tx, row.publicationID); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyCurrentPublicResourceTx(ctx, tx, row.publicationID); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	return row.descriptor, nil
}

// CommitPublicDownload revalidates visibility and the authoritative Blob at
// write intent, then atomically records one download event and counter update.
func (m *Manager) CommitPublicDownload(ctx context.Context, publicID string, expected PublicDownloadDescriptor) (PublicDownloadDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if !validPublicID(publicID) {
		return PublicDownloadDescriptor{}, ErrNotFound
	}
	if !validPublicDownloadDescriptor(expected) || expected.PublicID != publicID {
		return PublicDownloadDescriptor{}, ErrInvalidInput
	}
	if expected.TrafficAttemptID != "" {
		return m.commitAdmittedPublicDownload(ctx, publicID, expected)
	}
	if active, err := trafficSchemaActiveTx(ctx, m.db); err != nil {
		return PublicDownloadDescriptor{}, err
	} else if active {
		return PublicDownloadDescriptor{}, ErrInvalidInput
	}
	row, err := m.commitPublicationAccess(ctx, publicID, "download", &expected)
	if err != nil {
		return PublicDownloadDescriptor{}, err
	}
	return row.descriptor, nil
}

func (m *Manager) GetResourcePublication(ctx context.Context, owner Actor, resourceID int64) (ResourcePublication, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePublication{}, err
	}
	if resourceID <= 0 {
		return ResourcePublication{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	validated, err := m.validatePublicationActorTx(ctx, tx, owner, actorRequirements{sessionOnly: true})
	if err != nil {
		return ResourcePublication{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if err := ownedResourceExistsTx(ctx, tx, resourceID, validated.UserID, false, m.dialect); err != nil {
		return ResourcePublication{}, err
	}
	return m.readResourcePublicationStateTx(ctx, tx, resourceID)
}

func (m *Manager) PublishResource(ctx context.Context, owner Actor, request PublishResourceRequest) (ResourcePublication, error) {
	return m.createPublication(ctx, owner, request.ResourceID, request.Audit, false)
}

func (m *Manager) AdminPublishResource(ctx context.Context, admin Actor, request AdminPublishResourceRequest) (ResourcePublication, error) {
	return m.createPublication(ctx, admin, request.ResourceID, request.Audit, true)
}

func (m *Manager) createPublication(ctx context.Context, actor Actor, resourceID int64, audit AuditMetadata, admin bool) (ResourcePublication, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePublication{}, err
	}
	if resourceID <= 0 {
		return ResourcePublication{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, audit)
	if err != nil {
		return ResourcePublication{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	requirements := actorRequirements{admin: admin, sessionOnly: true}
	validated, err := m.validatePublicationActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return ResourcePublication{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	ownerID := validated.UserID
	if admin {
		ownerID, err = activeResourceOwnerTx(ctx, tx, resourceID, true, m.dialect)
	} else {
		err = ownedActiveResourceTx(ctx, tx, resourceID, ownerID, true, m.dialect)
	}
	if err != nil {
		return ResourcePublication{}, err
	}
	if !admin {
		if err := m.requirePublicationCapabilityTx(ctx, tx, validated.UserID); err != nil {
			return ResourcePublication{}, err
		}
	}
	authority := "owner_publish_capability"
	if admin {
		authority = "administrator"
	}
	state, err := m.createPublicationTx(ctx, tx, resourceID, ownerID, validated, metadata, authority)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := commit(tx); err != nil {
		return ResourcePublication{}, err
	}
	return state, nil
}

func (m *Manager) createPublicationTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64, validated validatedActor, metadata AuditMetadata, authority string) (ResourcePublication, error) {
	headExists, err := publicationHeadExistsTx(ctx, tx, resourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	blocked, err := activePublicationBlockExistsTx(ctx, tx, resourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if headExists || blocked {
		return ResourcePublication{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() <= 0 {
		return ResourcePublication{}, ErrAuditIntegrity
	}
	publicID, err := m.unusedPublicationIDTx(ctx, tx, "public")
	if err != nil {
		return ResourcePublication{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m5_publications (resource_id, owner_user_id, publisher_user_id, public_id, state, published_at, unpublished_at, hidden_at, revoked_at, updated_at) VALUES (?, ?, ?, ?, 'active', ?, NULL, NULL, NULL, ?)`,
		resourceID, ownerID, validated.UserID, publicID, now.UnixMicro(), now.UnixMicro())
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	publicationID, err := result.LastInsertId()
	if err != nil || publicationID <= 0 {
		return ResourcePublication{}, ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_public_ids (public_id, publication_id, issued_at, superseded_at) VALUES (?, ?, ?, NULL)`, publicID, publicationID, now.UnixMicro()); err != nil {
		return ResourcePublication{}, ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_heads (resource_id, publication_id, updated_at) VALUES (?, ?, ?)`, resourceID, publicationID, now.UnixMicro()); err != nil {
		return ResourcePublication{}, ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_counters (publication_id, view_count, download_count, updated_at) VALUES (?, 0, 0, ?)`, publicationID, now.UnixMicro()); err != nil {
		return ResourcePublication{}, ErrInternal
	}
	projection, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := m.appendPublicationAuditTx(ctx, tx, now, validated, metadata, "publication.create", "publication_created", publicationProjection{}, projection, authority); err != nil {
		return ResourcePublication{}, err
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	state, err := m.readResourcePublicationStateTx(ctx, tx, resourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	return state, nil
}

// GetUploadedImagePublication returns the Publication committed with an image
// upload after revalidating the Session or token's publish authority.
func (m *Manager) GetUploadedImagePublication(ctx context.Context, actor Actor, resourceID int64) (ResourcePublication, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePublication{}, err
	}
	if resourceID <= 0 || actor.kind != actorTokenV2 && actor.kind != actorSession {
		return ResourcePublication{}, ErrUnauthenticated
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	defer rollback(tx)
	requirements := actorRequirements{capability: CapabilityUploadWeb}
	if actor.kind == actorTokenV2 {
		requirements = actorRequirements{capability: CapabilityUploadAPI, v2Scopes: []TokenScope{TokenScopeUploadImage, TokenScopePublishPublic}}
	}
	validated, err := m.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return ResourcePublication{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if err := m.requirePublicationCapabilityTx(ctx, tx, validated.UserID); err != nil {
		return ResourcePublication{}, err
	}
	if err := ownedActiveResourceTx(ctx, tx, resourceID, validated.UserID, true, m.dialect); err != nil {
		return ResourcePublication{}, err
	}
	state, err := m.readResourcePublicationStateTx(ctx, tx, resourceID)
	if err != nil || state.Publication == nil || state.Publication.State != PublicationStateActive || state.ActiveBlock != nil {
		return ResourcePublication{}, ErrAuditIntegrity
	}
	if err := m.verifyCurrentPublicationAuditTx(ctx, tx, state.Publication.ID); err != nil {
		return ResourcePublication{}, err
	}
	return state, nil
}

func (m *Manager) UnpublishPublication(ctx context.Context, owner Actor, request UnpublishPublicationRequest) (ResourcePublication, error) {
	return m.ownerPublicationStateMutation(ctx, owner, request.PublicationID, request.Audit, "publication.unpublish", "publication_unpublished", PublicationStateActive, PublicationStateUnpublished, false)
}

func (m *Manager) RepublishPublication(ctx context.Context, owner Actor, request RepublishPublicationRequest) (ResourcePublication, error) {
	return m.ownerPublicationStateMutation(ctx, owner, request.PublicationID, request.Audit, "publication.republish", "publication_republished", PublicationStateUnpublished, PublicationStateActive, true)
}

func (m *Manager) ownerPublicationStateMutation(ctx context.Context, actor Actor, publicationID int64, audit AuditMetadata, action, reason, beforeState, afterState string, capability bool) (ResourcePublication, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePublication{}, err
	}
	if publicationID <= 0 {
		return ResourcePublication{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, audit)
	if err != nil {
		return ResourcePublication{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	requirements := actorRequirements{sessionOnly: true}
	validated, err := m.validatePublicationActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return ResourcePublication{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := m.readOwnedPublicationProjectionTx(ctx, tx, publicationID, validated.UserID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if capability {
		if err := m.requirePublicationCapabilityTx(ctx, tx, validated.UserID); err != nil {
			return ResourcePublication{}, err
		}
	}
	if before.State != beforeState {
		return ResourcePublication{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() < before.UpdatedAt {
		return ResourcePublication{}, ErrAuditIntegrity
	}
	unpublished := interface{}(nil)
	if afterState == PublicationStateUnpublished {
		unpublished = now.UnixMicro()
	}
	result, err := tx.ExecContext(ctx, `UPDATE m5_publications SET state = ?, unpublished_at = ?, hidden_at = NULL, revoked_at = NULL, updated_at = ? WHERE id = ? AND owner_user_id = ? AND state = ?`, afterState, unpublished, now.UnixMicro(), publicationID, validated.UserID, beforeState)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ResourcePublication{}, ErrConflict
	}
	if err := updatePublicationHeadTimeTx(ctx, tx, before.ResourceID, publicationID, now.UnixMicro()); err != nil {
		return ResourcePublication{}, err
	}
	after, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil {
		return ResourcePublication{}, err
	}
	authority := "owner_management"
	if capability {
		authority = "owner_publish_capability"
	}
	if err := m.appendPublicationAuditTx(ctx, tx, now, validated, metadata, action, reason, before, after, authority); err != nil {
		return ResourcePublication{}, err
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	state, err := m.readResourcePublicationStateTx(ctx, tx, before.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := commit(tx); err != nil {
		return ResourcePublication{}, err
	}
	return state, nil
}

func (m *Manager) RotatePublication(ctx context.Context, owner Actor, request RotatePublicationRequest) (ResourcePublication, error) {
	return m.rotatePublication(ctx, owner, request.PublicationID, request.Audit, false)
}

func (m *Manager) AdminRotatePublication(ctx context.Context, admin Actor, request AdminRotatePublicationRequest) (ResourcePublication, error) {
	return m.rotatePublication(ctx, admin, request.PublicationID, request.Audit, true)
}

func (m *Manager) rotatePublication(ctx context.Context, actor Actor, publicationID int64, audit AuditMetadata, admin bool) (ResourcePublication, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePublication{}, err
	}
	if publicationID <= 0 {
		return ResourcePublication{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, audit)
	if err != nil {
		return ResourcePublication{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	requirements := actorRequirements{admin: admin, sessionOnly: true}
	validated, err := m.validatePublicationActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return ResourcePublication{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	var before publicationProjection
	if admin {
		before, err = m.readPublicationProjectionTx(ctx, tx, publicationID)
	} else {
		before, err = m.readOwnedPublicationProjectionTx(ctx, tx, publicationID, validated.UserID)
	}
	if err != nil {
		return ResourcePublication{}, err
	}
	if !admin {
		if err := m.requirePublicationCapabilityTx(ctx, tx, validated.UserID); err != nil {
			return ResourcePublication{}, err
		}
	}
	if before.State != PublicationStateActive && before.State != PublicationStateUnpublished {
		return ResourcePublication{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() < before.UpdatedAt {
		return ResourcePublication{}, ErrAuditIntegrity
	}
	newPublicID, err := m.unusedPublicationIDTx(ctx, tx, "public")
	if err != nil {
		return ResourcePublication{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE m5_publication_public_ids SET superseded_at = ? WHERE public_id = ? AND publication_id = ? AND superseded_at IS NULL`, now.UnixMicro(), before.PublicID, publicationID)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ResourcePublication{}, ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_public_ids (public_id, publication_id, issued_at, superseded_at) VALUES (?, ?, ?, NULL)`, newPublicID, publicationID, now.UnixMicro()); err != nil {
		return ResourcePublication{}, ErrInternal
	}
	result, err = tx.ExecContext(ctx, `UPDATE m5_publications SET public_id = ?, updated_at = ? WHERE id = ? AND public_id = ? AND state IN ('active', 'unpublished')`, newPublicID, now.UnixMicro(), publicationID, before.PublicID)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ResourcePublication{}, ErrConflict
	}
	if err := updatePublicationHeadTimeTx(ctx, tx, before.ResourceID, publicationID, now.UnixMicro()); err != nil {
		return ResourcePublication{}, err
	}
	after, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil {
		return ResourcePublication{}, err
	}
	authority := "owner_publish_capability"
	if admin {
		authority = "administrator"
	}
	if err := m.appendPublicationAuditTx(ctx, tx, now, validated, metadata, "publication.rotate", "publication_public_id_rotated", before, after, authority); err != nil {
		return ResourcePublication{}, err
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	state, err := m.readResourcePublicationStateTx(ctx, tx, before.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := commit(tx); err != nil {
		return ResourcePublication{}, err
	}
	return state, nil
}

func (m *Manager) AdminHidePublication(ctx context.Context, admin Actor, request AdminHidePublicationRequest) (ResourcePublication, error) {
	return m.adminPublicationStateMutation(ctx, admin, request.PublicationID, request.Audit, "publication.hide", "publication_hidden", PublicationStateActive, PublicationStateHidden)
}

func (m *Manager) AdminUnhidePublication(ctx context.Context, admin Actor, request AdminUnhidePublicationRequest) (ResourcePublication, error) {
	return m.adminPublicationStateMutation(ctx, admin, request.PublicationID, request.Audit, "publication.unhide", "publication_unhidden", PublicationStateHidden, PublicationStateActive)
}

func (m *Manager) adminPublicationStateMutation(ctx context.Context, actor Actor, publicationID int64, audit AuditMetadata, action, reason, beforeState, afterState string) (ResourcePublication, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePublication{}, err
	}
	if publicationID <= 0 {
		return ResourcePublication{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, audit)
	if err != nil {
		return ResourcePublication{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	validated, err := m.validatePublicationActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return ResourcePublication{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if before.State != beforeState {
		return ResourcePublication{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() < before.UpdatedAt {
		return ResourcePublication{}, ErrAuditIntegrity
	}
	hidden := interface{}(nil)
	if afterState == PublicationStateHidden {
		hidden = now.UnixMicro()
	}
	result, err := tx.ExecContext(ctx, `UPDATE m5_publications SET state = ?, unpublished_at = NULL, hidden_at = ?, revoked_at = NULL, updated_at = ? WHERE id = ? AND state = ?`, afterState, hidden, now.UnixMicro(), publicationID, beforeState)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ResourcePublication{}, ErrConflict
	}
	if err := updatePublicationHeadTimeTx(ctx, tx, before.ResourceID, publicationID, now.UnixMicro()); err != nil {
		return ResourcePublication{}, err
	}
	after, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := m.appendPublicationAuditTx(ctx, tx, now, validated, metadata, action, reason, before, after, "administrator"); err != nil {
		return ResourcePublication{}, err
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	state, err := m.readResourcePublicationStateTx(ctx, tx, before.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := commit(tx); err != nil {
		return ResourcePublication{}, err
	}
	return state, nil
}

func (m *Manager) AdminRevokePublication(ctx context.Context, admin Actor, request AdminRevokePublicationRequest) (ResourcePublication, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePublication{}, err
	}
	if request.PublicationID <= 0 || validatePublicationReason(request.Reason) != nil {
		return ResourcePublication{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return ResourcePublication{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	validated, err := m.validatePublicationActorTx(ctx, tx, admin, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return ResourcePublication{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := m.readPublicationProjectionTx(ctx, tx, request.PublicationID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if before.State == PublicationStateRevoked {
		return ResourcePublication{}, ErrConflict
	}
	beforeBlock, err := m.readPublicationBlockProjectionTx(ctx, tx, before.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if beforeBlock.Present && beforeBlock.Active() {
		return ResourcePublication{}, ErrConflict
	}
	now := m.now()
	if now.UnixMicro() < before.UpdatedAt || beforeBlock.Present && now.UnixMicro() < beforeBlock.UpdatedAt {
		return ResourcePublication{}, ErrAuditIntegrity
	}
	if err := m.revokePublicationProjectionTx(ctx, tx, now, before); err != nil {
		return ResourcePublication{}, err
	}
	after, err := m.readPublicationProjectionTx(ctx, tx, request.PublicationID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := m.appendPublicationAuditTx(ctx, tx, now, validated, metadata, "publication.revoke", "publication_revoked", before, after, "administrator"); err != nil {
		return ResourcePublication{}, err
	}
	if err := setPublicationBlockTx(ctx, tx, before.ResourceID, validated.UserID, request.Reason, now.UnixMicro(), beforeBlock); err != nil {
		return ResourcePublication{}, err
	}
	afterBlock, err := m.readPublicationBlockProjectionTx(ctx, tx, before.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := m.appendPublicationBlockAuditTx(ctx, tx, now, validated, metadata, "publication.block_set", "publication_blocked", beforeBlock, afterBlock); err != nil {
		return ResourcePublication{}, err
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	state, err := m.readResourcePublicationStateTx(ctx, tx, before.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := commit(tx); err != nil {
		return ResourcePublication{}, err
	}
	return state, nil
}

func (m *Manager) AdminClearPublicationBlock(ctx context.Context, admin Actor, request AdminClearPublicationBlockRequest) (ResourcePublication, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePublication{}, err
	}
	if request.ResourceID <= 0 {
		return ResourcePublication{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return ResourcePublication{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	defer rollback(tx)
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	validated, err := m.validatePublicationActorTx(ctx, tx, admin, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return ResourcePublication{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if err := resourceExistsTx(ctx, tx, request.ResourceID, true, m.dialect); err != nil {
		return ResourcePublication{}, err
	}
	block, err := m.readPublicationBlockProjectionTx(ctx, tx, request.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	headExists, err := publicationHeadExistsTx(ctx, tx, request.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if !block.Present || !block.Active() || headExists {
		return ResourcePublication{}, ErrConflict
	}
	ownerID := int64(0)
	if request.Publish {
		ownerID, err = activeResourceOwnerTx(ctx, tx, request.ResourceID, true, m.dialect)
		if err != nil {
			return ResourcePublication{}, err
		}
	}
	now := m.now()
	if now.UnixMicro() < block.UpdatedAt {
		return ResourcePublication{}, ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m5_publication_blocks SET cleared_by_user_id = ?, cleared_at = ?, updated_at = ? WHERE resource_id = ? AND cleared_by_user_id IS NULL AND cleared_at IS NULL`, validated.UserID, now.UnixMicro(), now.UnixMicro(), request.ResourceID)
	if err != nil {
		return ResourcePublication{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ResourcePublication{}, ErrConflict
	}
	cleared, err := m.readPublicationBlockProjectionTx(ctx, tx, request.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	clearReason := "publication_block_cleared"
	if request.Publish {
		clearReason = "publication_block_cleared_for_publish"
	}
	if err := m.appendPublicationBlockAuditTx(ctx, tx, now, validated, metadata, "publication.block_clear", clearReason, block, cleared); err != nil {
		return ResourcePublication{}, err
	}
	if request.Publish {
		publicID, err := m.unusedPublicationIDTx(ctx, tx, "public")
		if err != nil {
			return ResourcePublication{}, err
		}
		insert, err := tx.ExecContext(ctx, `INSERT INTO m5_publications (resource_id, owner_user_id, publisher_user_id, public_id, state, published_at, unpublished_at, hidden_at, revoked_at, updated_at) VALUES (?, ?, ?, ?, 'active', ?, NULL, NULL, NULL, ?)`, request.ResourceID, ownerID, validated.UserID, publicID, now.UnixMicro(), now.UnixMicro())
		if err != nil {
			return ResourcePublication{}, ErrInternal
		}
		publicationID, err := insert.LastInsertId()
		if err != nil || publicationID <= 0 {
			return ResourcePublication{}, ErrInternal
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_public_ids (public_id, publication_id, issued_at, superseded_at) VALUES (?, ?, ?, NULL)`, publicID, publicationID, now.UnixMicro()); err != nil {
			return ResourcePublication{}, ErrInternal
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_heads (resource_id, publication_id, updated_at) VALUES (?, ?, ?)`, request.ResourceID, publicationID, now.UnixMicro()); err != nil {
			return ResourcePublication{}, ErrInternal
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_counters (publication_id, view_count, download_count, updated_at) VALUES (?, 0, 0, ?)`, publicationID, now.UnixMicro()); err != nil {
			return ResourcePublication{}, ErrInternal
		}
		projection, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
		if err != nil {
			return ResourcePublication{}, err
		}
		if err := m.appendPublicationAuditTx(ctx, tx, now, validated, metadata, "publication.create", "publication_created", publicationProjection{}, projection, "administrator"); err != nil {
			return ResourcePublication{}, err
		}
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return ResourcePublication{}, err
	}
	state, err := m.readResourcePublicationStateTx(ctx, tx, request.ResourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if err := commit(tx); err != nil {
		return ResourcePublication{}, err
	}
	return state, nil
}

func normalizePublicPublicationQuery(query PublicPublicationQuery) (PublicPublicationQuery, error) {
	if query.Limit == 0 {
		query.Limit = defaultPublicPublicationPage
	}
	if query.Sort == "" {
		query.Sort = PublicPublicationSortLatest
	}
	if query.Limit < 1 || query.Limit > maxPublicPublicationPage ||
		query.Sort != PublicPublicationSortLatest && query.Sort != PublicPublicationSortViews && query.Sort != PublicPublicationSortDownloads ||
		query.Type != "" && query.Type != "file" && query.Type != "text" && query.Type != "image" ||
		query.Query != "" && validateContentInputText(query.Query, 1, 255, true) != nil ||
		query.Tag != "" && validateTagName(query.Tag) != nil ||
		query.Publisher != "" && validateUsername(query.Publisher) != nil ||
		len(query.Cursor) > 4096 || !utf8.ValidString(query.Cursor) {
		return PublicPublicationQuery{}, ErrInvalidInput
	}
	return query, nil
}

func (m *Manager) requirePublicationCapabilityTx(ctx context.Context, tx *sql.Tx, userID int64) error {
	policy, err := m.effectivePolicyTx(ctx, tx, userID)
	if err != nil {
		return err
	}
	if policy.Group.Status != GroupStatusActive || !policy.Capabilities.CanLogin || !policy.Capabilities.CanPublishPublic {
		return ErrPermissionDenied
	}
	return nil
}

func (m *Manager) validatePublicationActorTx(ctx context.Context, tx *sql.Tx, actor Actor, requirements actorRequirements) (validatedActor, error) {
	if actor.kind != actorSession {
		return validatedActor{}, ErrUnauthenticated
	}
	return m.validateActorTx(ctx, tx, actor, requirements)
}

func validatePublicationReason(value string) error {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) < 1 || utf8.RuneCountInString(value) > 1024 || strings.TrimSpace(value) != value {
		return ErrInvalidInput
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ErrInvalidInput
		}
	}
	return nil
}

func validPublicID(value string) bool {
	if len(value) != 43 {
		return false
	}
	for index := range value {
		c := value[index]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func (m *Manager) encodePublicPublicationCursor(cursor publicPublicationCursor) (string, error) {
	payload, err := json.Marshal(cursor)
	if err != nil {
		return "", ErrInternal
	}
	mac := keyedHMAC(m.keys.Audit, "public-publication-cursor-v1", payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

func (m *Manager) decodePublicPublicationCursor(value string, query PublicPublicationQuery) (publicPublicationCursor, error) {
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return publicPublicationCursor{}, ErrInvalidInput
	}
	payload, err := base64.RawURLEncoding.Strict().DecodeString(parts[0])
	if err != nil || base64.RawURLEncoding.EncodeToString(payload) != parts[0] {
		return publicPublicationCursor{}, ErrInvalidInput
	}
	mac, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil || len(mac) != sha256.Size || base64.RawURLEncoding.EncodeToString(mac) != parts[1] || subtle.ConstantTimeCompare(mac, keyedHMAC(m.keys.Audit, "public-publication-cursor-v1", payload)) != 1 {
		return publicPublicationCursor{}, ErrInvalidInput
	}
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	var cursor publicPublicationCursor
	if err := decoder.Decode(&cursor); err != nil {
		return publicPublicationCursor{}, ErrInvalidInput
	}
	now := m.now().UnixMicro()
	if err := decoder.Decode(&struct{}{}); err != io.EOF || cursor.BeforeID <= 0 || cursor.BeforePublished <= 0 || cursor.BeforeCount < 0 ||
		cursor.ExpiresAt <= now || cursor.ExpiresAt-now > publicationCursorTTL.Microseconds() || now <= 0 ||
		cursor.Query != query.Query || cursor.Type != query.Type || cursor.Tag != query.Tag || cursor.Publisher != query.Publisher || cursor.Sort != query.Sort || cursor.SortPresent != query.SortPresent ||
		cursor.Sort == PublicPublicationSortLatest && cursor.BeforeCount != 0 {
		return publicPublicationCursor{}, ErrInvalidInput
	}
	return cursor, nil
}

func scanPublicPublication(scanner rowScanner) (publicPublicationRow, error) {
	var row publicPublicationRow
	var published int64
	if err := scanner.Scan(&row.publicationID, &row.publication.PublicID, &row.publication.Name, &row.publication.Title, &row.publication.Description,
		&row.publication.Type, &row.publication.Publisher, &row.publication.SizeBytes, &row.publication.ViewCount, &row.publication.DownloadCount, &published); err != nil {
		return publicPublicationRow{}, ErrInternal
	}
	if row.publicationID <= 0 || !validPublicID(row.publication.PublicID) || validateResourceName(row.publication.Name) != nil ||
		validateContentText(row.publication.Title, 0, 255) != nil || validateContentText(row.publication.Description, 0, 4096) != nil ||
		row.publication.Type != "file" && row.publication.Type != "text" && row.publication.Type != "image" || validateUsername(row.publication.Publisher) != nil ||
		row.publication.SizeBytes < 0 || row.publication.ViewCount < 0 || row.publication.DownloadCount < 0 || published <= 0 {
		return publicPublicationRow{}, ErrAuditIntegrity
	}
	row.publication.PublishedAt = fromMicros(published)
	if _, err := row.publication.PublishedAt.MarshalJSON(); err != nil {
		return publicPublicationRow{}, ErrAuditIntegrity
	}
	row.publication.DetailPath = "/r/" + row.publication.PublicID
	filename := url.PathEscape(row.publication.Name)
	if filename == "." || filename == ".." {
		filename = "download-" + filename
	}
	row.publication.RawPath = "/u/" + row.publication.PublicID + "/" + filename
	row.publication.Tags = []string{}
	return row, nil
}

func (m *Manager) readVisiblePublicPublicationTx(ctx context.Context, tx *sql.Tx, publicID string, lock bool) (publicPublicationRow, error) {
	query := `SELECT p.id, p.public_id, r.name, r.title, r.description, r.kind, publisher.username, b.size_bytes, c.view_count, c.download_count, p.published_at,
		r.id, r.owner_user_id, r.blob_id, b.storage_key, b.artifact_id, b.artifact_identity, b.sha256, b.detected_mime
		FROM m5_publication_public_ids ids
		JOIN m5_publications p ON p.id = ids.publication_id AND p.public_id = ids.public_id
		JOIN m4_resources r ON r.id = p.resource_id AND r.owner_user_id = p.owner_user_id
		JOIN m4_blobs b ON b.id = r.blob_id AND b.owner_user_id = r.owner_user_id
		JOIN m1_users owner ON owner.id = p.owner_user_id
		JOIN m1_users publisher ON publisher.id = p.publisher_user_id
		JOIN m5_publication_counters c ON c.publication_id = p.id
		WHERE ids.public_id = ? AND ids.superseded_at IS NULL AND p.state = 'active'`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	var row publicPublicationRow
	var published int64
	var checksum []byte
	var detectedMIME sql.NullString
	err := tx.QueryRowContext(ctx, query, publicID).Scan(&row.publicationID, &row.publication.PublicID, &row.publication.Name, &row.publication.Title, &row.publication.Description,
		&row.publication.Type, &row.publication.Publisher, &row.publication.SizeBytes, &row.publication.ViewCount, &row.publication.DownloadCount, &published,
		&row.descriptor.ResourceID, &row.descriptor.OwnerUserID, &row.descriptor.BlobID, &row.descriptor.StorageKey, &row.descriptor.ArtifactID, &row.descriptor.ArtifactIdentity, &checksum, &detectedMIME)
	if err == sql.ErrNoRows {
		return publicPublicationRow{}, ErrNotFound
	}
	if err != nil {
		return publicPublicationRow{}, ErrInternal
	}
	base, err := scanPublicPublication(publicPublicationScanner{values: []interface{}{
		row.publicationID, row.publication.PublicID, row.publication.Name, row.publication.Title, row.publication.Description, row.publication.Type,
		row.publication.Publisher, row.publication.SizeBytes, row.publication.ViewCount, row.publication.DownloadCount, published,
	}})
	if err != nil {
		return publicPublicationRow{}, err
	}
	tags, err := readPublicPublicationTagsTx(ctx, tx, row.publicationID)
	if err != nil {
		return publicPublicationRow{}, err
	}
	base.publication.Tags = tags
	base.descriptor = PublicDownloadDescriptor{PublicID: publicID, ResourceID: row.descriptor.ResourceID, OwnerUserID: row.descriptor.OwnerUserID, BlobID: row.descriptor.BlobID, Name: base.publication.Name, SizeBytes: base.publication.SizeBytes, SHA256: hex.EncodeToString(checksum), StorageKey: row.descriptor.StorageKey, ArtifactID: row.descriptor.ArtifactID, ArtifactIdentity: row.descriptor.ArtifactIdentity}
	if base.descriptor.ResourceID <= 0 || base.descriptor.OwnerUserID <= 0 || base.descriptor.BlobID <= 0 || len(checksum) != sha256.Size || validateStorageDescriptor(base.descriptor.StorageKey, base.descriptor.ArtifactID, sql.NullString{String: base.descriptor.ArtifactIdentity, Valid: true}) != nil {
		return publicPublicationRow{}, ErrAuditIntegrity
	}
	base.descriptor.InlineMIME, err = m.publicInlineMIMETx(ctx, tx, base.descriptor.ResourceID, base.descriptor.OwnerUserID, detectedMIME)
	if err != nil {
		return publicPublicationRow{}, err
	}
	if base.descriptor.InlineMIME != "" {
		base.publication.Type = "image"
	}
	return base, nil
}

// Same historical PNG proof for public classification and raw inline admission.
const publicLegacyPNGProof = `EXISTS (SELECT 1 FROM resource_derivatives d
	JOIN m4_blobs derivative ON derivative.id = d.blob_id
	JOIN m1_upload_intakes intake ON intake.id = derivative.source_intake_id
	WHERE d.resource_id = r.id AND d.kind = 'thumbnail' AND d.generator_version = 1
	AND d.width BETWEEN 1 AND 256 AND d.height BETWEEN 1 AND 256
	AND derivative.owner_user_id = r.owner_user_id AND derivative.id = intake.id AND intake.user_id = r.owner_user_id
	AND intake.status = 'staged' AND intake.artifact_expected = '1'
	AND derivative.storage_key = intake.storage_key AND derivative.artifact_id = intake.artifact_id
	AND derivative.artifact_identity = intake.artifact_identity AND derivative.size_bytes = intake.received_size
	AND derivative.sha256 = intake.content_sha256 AND derivative.declared_mime = 'image/png'
	AND derivative.detected_mime = 'image/png' AND derivative.state = 'accounted')`

func publicImagePredicateTx(ctx context.Context, tx *sql.Tx) (string, error) {
	predicate := `COALESCE(b.detected_mime IN ('image/jpeg', 'image/png', 'image/gif', 'image/webp'), FALSE)`
	active, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return "", err
	}
	if active {
		predicate += ` OR (b.detected_mime IS NULL AND b.declared_mime = 'image/png' AND ` + publicLegacyPNGProof + `)`
	}
	return "(" + predicate + ")", nil
}

func (m *Manager) publicInlineMIMETx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64, detected sql.NullString) (string, error) {
	if detected.Valid {
		switch detected.String {
		case "image/jpeg", "image/png", "image/gif", "image/webp":
			return detected.String, nil
		default:
			return "", nil
		}
	}
	active, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil || !active {
		return "", err
	}
	var declared string
	if err := tx.QueryRowContext(ctx, `SELECT declared_mime FROM m4_blobs WHERE id = ? AND owner_user_id = ?`, resourceID, ownerID).Scan(&declared); err != nil {
		return "", ErrAuditIntegrity
	}
	if declared != "image/png" {
		return "", nil
	}
	var proven bool
	err = tx.QueryRowContext(ctx, `SELECT `+publicLegacyPNGProof+` FROM m4_resources r WHERE r.id = ? AND r.owner_user_id = ?`, resourceID, ownerID).Scan(&proven)
	if err != nil {
		return "", ErrInternal
	}
	if proven {
		return "image/png", nil
	}
	return "", nil
}

// publicPublicationScanner lets the shared validator consume already-scanned
// values without duplicating the public row validation rules.
type publicPublicationScanner struct {
	values []interface{}
}

func (scanner publicPublicationScanner) Scan(destinations ...interface{}) error {
	if len(destinations) != len(scanner.values) {
		return ErrInternal
	}
	for index, destination := range destinations {
		switch target := destination.(type) {
		case *int64:
			value, ok := scanner.values[index].(int64)
			if !ok {
				return ErrInternal
			}
			*target = value
		case *string:
			value, ok := scanner.values[index].(string)
			if !ok {
				return ErrInternal
			}
			*target = value
		default:
			return ErrInternal
		}
	}
	return nil
}

func readPublicPublicationTagsTx(ctx context.Context, tx *sql.Tx, publicationID int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT t.name FROM m5_publications p JOIN m4_resource_tags rt ON rt.resource_id = p.resource_id AND rt.owner_user_id = p.owner_user_id JOIN m4_tags t ON t.id = rt.tag_id AND t.owner_user_id = rt.owner_user_id WHERE p.id = ? ORDER BY t.name, t.id`, publicationID)
	if err != nil {
		return nil, ErrInternal
	}
	tags := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil || validateTagName(name) != nil {
			_ = rows.Close()
			return nil, ErrAuditIntegrity
		}
		tags = append(tags, name)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return nil, ErrInternal
	}
	return tags, nil
}

func (m *Manager) commitPublicationAccess(ctx context.Context, publicID, kind string, expected *PublicDownloadDescriptor) (publicPublicationRow, error) {
	if kind != "view" && kind != "download" {
		return publicPublicationRow{}, ErrInternal
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	if err := requirePublicationSchemaTx(ctx, m.db); err != nil {
		return publicPublicationRow{}, err
	}
	for attempt := 0; attempt < publicationIDAttempts; attempt++ {
		eventID, err := m.newPublicationOpaqueID()
		if err != nil {
			return publicPublicationRow{}, err
		}
		tx, err := m.db.BeginTx(ctx, nil)
		if err != nil {
			return publicPublicationRow{}, ErrInternal
		}
		if err := requirePublicationSchemaTx(ctx, tx); err != nil {
			rollback(tx)
			return publicPublicationRow{}, err
		}
		if err := m.verifyAuditPresence(ctx, tx); err != nil {
			rollback(tx)
			return publicPublicationRow{}, err
		}
		row, err := m.readVisiblePublicPublicationTx(ctx, tx, publicID, true)
		if err != nil {
			rollback(tx)
			return publicPublicationRow{}, err
		}
		if err := m.verifyCurrentPublicationAuditTx(ctx, tx, row.publicationID); err != nil {
			rollback(tx)
			return publicPublicationRow{}, err
		}
		if err := m.verifyCurrentPublicResourceTx(ctx, tx, row.publicationID); err != nil {
			rollback(tx)
			return publicPublicationRow{}, err
		}
		if expected != nil && (!sameStoredPublicBlob(*expected, row.descriptor) || expected.PublicID != row.descriptor.PublicID) {
			rollback(tx)
			return publicPublicationRow{}, ErrAuditIntegrity
		}
		if err := m.recordPublicationAccessTx(ctx, tx, eventID, row.publicationID, kind); err != nil {
			rollback(tx)
			collision, checkErr := m.publicationAccessEventExists(ctx, eventID, 0, "")
			if checkErr != nil {
				return publicPublicationRow{}, checkErr
			}
			if collision {
				continue
			}
			return publicPublicationRow{}, err
		}
		if err := tx.Commit(); err == nil {
			return row, nil
		}
		committed, checkErr := m.publicationAccessEventExists(ctx, eventID, row.publicationID, kind)
		if checkErr != nil {
			return publicPublicationRow{}, checkErr
		}
		if !committed {
			return publicPublicationRow{}, ErrInternal
		}
		return row, nil
	}
	return publicPublicationRow{}, ErrRandom
}

func (m *Manager) recordPublicationAccessTx(ctx context.Context, tx *sql.Tx, eventID string, publicationID int64, kind string) error {
	if kind != "view" && kind != "download" {
		return ErrInternal
	}
	if !validPublicID(eventID) {
		return ErrInternal
	}
	now := m.now().UnixMicro()
	if now <= 0 {
		return ErrAuditIntegrity
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_access_events (event_id, publication_id, kind, occurred_at) VALUES (?, ?, ?, ?)`, eventID, publicationID, kind, now); err != nil {
		return ErrInternal
	}
	column := "view_count"
	if kind == "download" {
		column = "download_count"
	}
	result, err := tx.ExecContext(ctx, `UPDATE m5_publication_counters SET `+column+` = `+column+` + 1, updated_at = ? WHERE publication_id = ? AND `+column+` < ?`, now, publicationID, int64(math.MaxInt64))
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyCurrentPublicResourceTx(ctx context.Context, tx *sql.Tx, publicationID int64) error {
	var resourceID, ownerID, publisherID int64
	if err := tx.QueryRowContext(ctx, `SELECT resource_id, owner_user_id, publisher_user_id FROM m5_publications WHERE id = ?`, publicationID).Scan(&resourceID, &ownerID, &publisherID); err != nil || resourceID <= 0 || ownerID <= 0 || publisherID <= 0 {
		return ErrAuditIntegrity
	}
	current, err := m.readResourceV2ProjectionTx(ctx, tx, resourceID, ownerID, false)
	if err != nil {
		return err
	}
	if current.State != "active" {
		return ErrAuditIntegrity
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash
		FROM m1_audit_events WHERE target_type = 'resource_v2' AND target_id = ? AND action IN ('resource_v2.initialize', 'resource_v2.replace') ORDER BY event_id DESC LIMIT 1`, strconv.FormatInt(resourceID, 10))
	_, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	after, afterOK := readResourceV2MutationAuditState(record.Event.After)
	if err != nil || !afterOK || occurred != current.UpdatedAt || record.Event.Result != "success" || record.ActorUserID == nil || *record.ActorUserID != ownerID ||
		after.binding != m.resourceV2Binding(current) || after.metadataBinding != m.resourceV2MetadataBinding(current) || after.state != current.State ||
		after.createdAt != current.CreatedAt || after.ownerID != ownerID || after.updatedAt != current.UpdatedAt || after.recycledAt != nil {
		return ErrAuditIntegrity
	}
	for _, item := range current.Tags {
		if err := m.verifyCurrentPublicTagTx(ctx, tx, item.Tag); err != nil {
			return err
		}
	}
	legacy, err := m.readResourceProjectionTx(ctx, tx, resourceID)
	if err != nil {
		return err
	}
	if legacy.OwnerID != ownerID || legacy.Status != ResourceStatusActive || legacy.ExpectedSize != current.SizeBytes || subtle.ConstantTimeCompare(legacy.SHA256, current.SHA256) != 1 {
		return ErrAuditIntegrity
	}
	if err := m.verifyPublicContentBlobTx(ctx, tx, legacy); err != nil {
		return err
	}
	if err := m.verifyCurrentPublicBlobAuditTx(ctx, tx, legacy); err != nil {
		return err
	}
	if err := m.verifyCurrentPublicUserTx(ctx, tx, ownerID, true); err != nil {
		return err
	}
	if publisherID != ownerID {
		return m.verifyCurrentPublicUserTx(ctx, tx, publisherID, false)
	}
	return nil
}

func (m *Manager) verifyPublicContentBlobTx(ctx context.Context, tx *sql.Tx, projection resourceProjection) error {
	var ownerID, sourceID, size, createdAt int64
	var storageKey, artifactID, identity, declaredMIME, state string
	var checksum []byte
	var detectedMIME sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, declared_mime, detected_mime, state, created_at FROM m4_blobs WHERE id = ?`, projection.ResourceID).
		Scan(&ownerID, &sourceID, &storageKey, &artifactID, &identity, &size, &checksum, &declaredMIME, &detectedMIME, &state, &createdAt)
	if err != nil || ownerID != projection.OwnerID || sourceID != projection.ResourceID || storageKey != projection.StorageKey || artifactID != projection.ArtifactID ||
		identity != projection.ArtifactIdentity.String || size != projection.ExpectedSize || len(checksum) != sha256.Size || subtle.ConstantTimeCompare(checksum, projection.SHA256) != 1 ||
		declaredMIME != projection.ContentType || state != "accounted" || createdAt != projection.CreatedAt {
		return ErrAuditIntegrity
	}
	metadata, _, err := m.readIntakeReservationMetadataAudit(ctx, tx, projection.StorageKey, projection.OwnerID, projection.ExpectedSize)
	if err != nil || metadata.Image == nil && detectedMIME.Valid || metadata.Image != nil && (!detectedMIME.Valid || detectedMIME.String != metadata.Image.DetectedMIME || detectedMIME.String != declaredMIME) {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyCurrentPublicTagTx(ctx context.Context, tx *sql.Tx, tag tagProjection) error {
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash
		FROM m1_audit_events WHERE target_type = 'tag' AND target_id = ? AND action IN ('tag.create', 'tag.replace', 'tag.delete') ORDER BY event_id DESC LIMIT 1`, strconv.FormatInt(tag.ID, 10))
	_, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	after, ok := readTagMutationAuditState(record.Event.After)
	if err != nil || !ok || record.Event.Action == "tag.delete" || occurred != tag.UpdatedAt || record.ActorUserID == nil || *record.ActorUserID != tag.OwnerID ||
		after.binding != m.tagBinding(tag) || after.createdAt != tag.CreatedAt || after.ownerID != tag.OwnerID || after.updatedAt != tag.UpdatedAt {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyCurrentPublicBlobAuditTx(ctx context.Context, tx *sql.Tx, projection resourceProjection) error {
	var restorePresent int64
	if err := tx.QueryRowContext(ctx, `SELECT CASE WHEN EXISTS (SELECT 1 FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind') THEN 1 ELSE 0 END`, projection.StorageKey).Scan(&restorePresent); err != nil || restorePresent != 0 && restorePresent != 1 {
		return ErrAuditIntegrity
	}
	if restorePresent == 0 {
		row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash
			FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action IN ('resource.create', 'resource.authority_transition') ORDER BY event_id DESC LIMIT 1`, strconv.FormatInt(projection.ResourceID, 10))
		_, _, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
		binding, bindingOK := auditStringField(record.Event.After, "binding")
		if err != nil || !bindingOK || binding != hex.EncodeToString(m.resourceProjectionBinding(projection)) {
			return ErrAuditIntegrity
		}
		return nil
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash
		FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind' ORDER BY event_id DESC LIMIT 1`, projection.StorageKey)
	_, _, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	artifactID, artifactOK := auditStringField(record.Event.After, "artifact_id")
	identity, identityOK := auditStringField(record.Event.After, "artifact_identity")
	ownerID, ownerOK := auditIntegerField(record.Event.After, "owner_id")
	resourceID, resourceOK := auditIntegerField(record.Event.After, "resource_id")
	size, sizeOK := auditIntegerField(record.Event.After, "size")
	checksum, checksumOK := auditStringField(record.Event.After, "sha256")
	if err != nil || !artifactOK || artifactID != projection.ArtifactID || !identityOK || identity != projection.ArtifactIdentity.String || !ownerOK || ownerID != projection.OwnerID ||
		!resourceOK || resourceID != projection.ResourceID || !sizeOK || size != projection.ExpectedSize || !checksumOK || checksum != hex.EncodeToString(projection.SHA256) {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyCurrentPublicUserTx(ctx context.Context, tx *sql.Tx, userID int64, requireActive bool) error {
	projection, err := readUserAuthorityProjection(ctx, tx, userID)
	if err != nil {
		return err
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'user' AND target_id = ? ORDER BY event_id DESC LIMIT 1`, strconv.FormatInt(userID, 10))
	_, _, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	if err != nil {
		return ErrAuditIntegrity
	}
	after := record.Event.After
	if record.Event.Action == "install.bootstrap" {
		after = make(map[string]interface{}, len(record.Event.After)-1)
		for name, value := range record.Event.After {
			if name != "key_set_binding" {
				after[name] = value
			}
		}
	}
	state, ok := readUserAuditState(userID, after)
	if !ok || projection.Username != state.Username || requireActive && projection.Status != UserStatusActive || projection.ResetRequired != state.ResetRequired || projection.Role != state.Role ||
		projection.AuthVersion != state.AuthVersion || projection.CreatedAt != state.CreatedAt || projection.UpdatedAt != state.UpdatedAt ||
		subtle.ConstantTimeCompare([]byte(m.userAuthorityBinding(projection)), []byte(state.Binding)) != 1 ||
		subtle.ConstantTimeCompare([]byte(m.userPasswordBinding(userID, projection.PasswordHash)), []byte(state.Password)) != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) newPublicationOpaqueID() (string, error) {
	raw, err := m.randomBytes(32)
	if err != nil {
		return "", err
	}
	value := base64.RawURLEncoding.EncodeToString(raw)
	if !validPublicID(value) {
		return "", ErrRandom
	}
	return value, nil
}

func (m *Manager) publicationAccessEventExists(ctx context.Context, eventID string, publicationID int64, kind string) (bool, error) {
	var storedPublicationID int64
	var storedKind string
	err := m.db.QueryRowContext(ctx, `SELECT publication_id, kind FROM m5_publication_access_events WHERE event_id = ?`, eventID).Scan(&storedPublicationID, &storedKind)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil || storedPublicationID <= 0 || storedKind != "view" && storedKind != "download" {
		return false, ErrInternal
	}
	if publicationID > 0 && (storedPublicationID != publicationID || storedKind != kind) {
		return false, ErrAuditIntegrity
	}
	return true, nil
}

func (m *Manager) unusedPublicationIDTx(ctx context.Context, tx *sql.Tx, kind string) (string, error) {
	table, column := "m5_publication_public_ids", "public_id"
	if kind == "event" {
		table, column = "m5_publication_access_events", "event_id"
	} else if kind != "public" {
		return "", ErrInternal
	}
	for attempt := 0; attempt < publicationIDAttempts; attempt++ {
		raw, err := m.randomBytes(32)
		if err != nil {
			return "", err
		}
		value := base64.RawURLEncoding.EncodeToString(raw)
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE `+column+` = ?`, value).Scan(&count); err != nil {
			return "", ErrInternal
		}
		if count == 0 {
			return value, nil
		}
		if count != 1 {
			return "", ErrAuditIntegrity
		}
	}
	return "", ErrRandom
}

func ownedResourceExistsTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64, lock bool, dialect migrate.Dialect) error {
	query := `SELECT id FROM m4_resources WHERE id = ? AND owner_user_id = ?`
	if lock && dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	var id int64
	if err := tx.QueryRowContext(ctx, query, resourceID, ownerID).Scan(&id); err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil {
		return ErrInternal
	}
	return nil
}

func ownedActiveResourceTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64, lock bool, dialect migrate.Dialect) error {
	query := `SELECT state FROM m4_resources WHERE id = ? AND owner_user_id = ?`
	if lock && dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	var state string
	if err := tx.QueryRowContext(ctx, query, resourceID, ownerID).Scan(&state); err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil {
		return ErrInternal
	}
	if state != "active" {
		return ErrConflict
	}
	return nil
}

func activeResourceOwnerTx(ctx context.Context, tx *sql.Tx, resourceID int64, lock bool, dialect migrate.Dialect) (int64, error) {
	query := `SELECT r.owner_user_id, r.state, u.status FROM m4_resources r JOIN m1_users u ON u.id = r.owner_user_id WHERE r.id = ?`
	if lock && dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	var ownerID int64
	var resourceState, ownerStatus string
	if err := tx.QueryRowContext(ctx, query, resourceID).Scan(&ownerID, &resourceState, &ownerStatus); err == sql.ErrNoRows {
		return 0, ErrNotFound
	} else if err != nil {
		return 0, ErrInternal
	}
	if ownerID <= 0 {
		return 0, ErrAuditIntegrity
	}
	if resourceState != "active" || ownerStatus != UserStatusActive {
		return 0, ErrConflict
	}
	return ownerID, nil
}

func publicationHeadExistsTx(ctx context.Context, tx *sql.Tx, resourceID int64) (bool, error) {
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publication_heads WHERE resource_id = ?`, resourceID).Scan(&count); err != nil || count < 0 || count > 1 {
		return false, ErrAuditIntegrity
	}
	return count == 1, nil
}

func activePublicationBlockExistsTx(ctx context.Context, tx *sql.Tx, resourceID int64) (bool, error) {
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publication_blocks WHERE resource_id = ? AND cleared_by_user_id IS NULL AND cleared_at IS NULL`, resourceID).Scan(&count); err != nil || count < 0 || count > 1 {
		return false, ErrAuditIntegrity
	}
	return count == 1, nil
}

func resourceExistsTx(ctx context.Context, tx *sql.Tx, resourceID int64, lock bool, dialect migrate.Dialect) error {
	query := `SELECT id FROM m4_resources WHERE id = ?`
	if lock && dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	var id int64
	if err := tx.QueryRowContext(ctx, query, resourceID).Scan(&id); err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil || id != resourceID {
		return ErrInternal
	}
	return nil
}

func updatePublicationHeadTimeTx(ctx context.Context, tx *sql.Tx, resourceID, publicationID, now int64) error {
	result, err := tx.ExecContext(ctx, `UPDATE m5_publication_heads SET updated_at = ? WHERE resource_id = ? AND publication_id = ?`, now, resourceID, publicationID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func setPublicationBlockTx(ctx context.Context, tx *sql.Tx, resourceID, actorID int64, reason string, now int64, before publicationBlockProjection) error {
	if before.Present {
		result, err := tx.ExecContext(ctx, `UPDATE m5_publication_blocks SET blocked_by_user_id = ?, reason = ?, blocked_at = ?, cleared_by_user_id = NULL, cleared_at = NULL, updated_at = ? WHERE resource_id = ? AND cleared_by_user_id IS NOT NULL AND cleared_at IS NOT NULL`, actorID, reason, now, now, resourceID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrConflict
		}
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m5_publication_blocks (resource_id, blocked_by_user_id, reason, blocked_at, cleared_by_user_id, cleared_at, updated_at) VALUES (?, ?, ?, ?, NULL, NULL, ?)`, resourceID, actorID, reason, now, now); err != nil {
		return ErrInternal
	}
	return nil
}

func (m *Manager) revokePublicationProjectionTx(ctx context.Context, tx *sql.Tx, now time.Time, before publicationProjection) error {
	result, err := tx.ExecContext(ctx, `UPDATE m5_publications SET state = 'revoked', unpublished_at = NULL, hidden_at = NULL, revoked_at = ?, updated_at = ? WHERE id = ? AND resource_id = ? AND owner_user_id = ? AND state IN ('active', 'unpublished', 'hidden')`, now.UnixMicro(), now.UnixMicro(), before.ID, before.ResourceID, before.OwnerUserID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	result, err = tx.ExecContext(ctx, `DELETE FROM m5_publication_heads WHERE resource_id = ? AND publication_id = ?`, before.ResourceID, before.ID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) readResourcePublicationStateTx(ctx context.Context, tx *sql.Tx, resourceID int64) (ResourcePublication, error) {
	state := ResourcePublication{ResourceID: resourceID}
	var publicationID sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT publication_id FROM m5_publication_heads WHERE resource_id = ?`, resourceID).Scan(&publicationID); err != nil && err != sql.ErrNoRows {
		return ResourcePublication{}, ErrInternal
	}
	if publicationID.Valid {
		projection, err := m.readPublicationProjectionTx(ctx, tx, publicationID.Int64)
		if err != nil {
			return ResourcePublication{}, err
		}
		var publisher string
		var views, downloads int64
		if err := tx.QueryRowContext(ctx, `SELECT u.username, c.view_count, c.download_count FROM m1_users u JOIN m5_publications p ON p.publisher_user_id = u.id JOIN m5_publication_counters c ON c.publication_id = p.id WHERE p.id = ?`, projection.ID).Scan(&publisher, &views, &downloads); err != nil || validateUsername(publisher) != nil || views < 0 || downloads < 0 {
			return ResourcePublication{}, ErrAuditIntegrity
		}
		state.Publication = &PublicationManagement{ID: projection.ID, PublicID: projection.PublicID, State: projection.State, Publisher: publisher, ViewCount: views, DownloadCount: downloads, PublishedAt: fromMicros(projection.PublishedAt)}
	}
	block, err := m.readPublicationBlockProjectionTx(ctx, tx, resourceID)
	if err != nil {
		return ResourcePublication{}, err
	}
	if block.Present && block.Active() {
		state.ActiveBlock = &ActivePublicationBlock{Reason: block.Reason, BlockedAt: fromMicros(block.BlockedAt)}
	}
	return state, nil
}

func requirePublicationSchemaTx(ctx context.Context, query rowQueryer) error {
	state, err := publicationSchemaStateTx(ctx, query)
	if err != nil {
		return err
	}
	if state != publicationSchemaClean {
		return ErrServiceUnavailable
	}
	return nil
}

func validPublicDownloadDescriptor(value PublicDownloadDescriptor) bool {
	if !validPublicID(value.PublicID) || value.TrafficAttemptID != "" && !validOpaqueID(value.TrafficAttemptID) || value.ResourceID <= 0 || value.OwnerUserID <= 0 || value.BlobID <= 0 || validateResourceName(value.Name) != nil || value.SizeBytes < 0 || !validPublicInlineMIME(value.InlineMIME) {
		return false
	}
	checksum, err := hex.DecodeString(value.SHA256)
	return err == nil && len(checksum) == sha256.Size && strings.ToLower(value.SHA256) == value.SHA256 &&
		validateStorageDescriptor(value.StorageKey, value.ArtifactID, sql.NullString{String: value.ArtifactIdentity, Valid: true}) == nil
}

func sameStoredPublicBlob(left, right PublicDownloadDescriptor) bool {
	return left.ResourceID == right.ResourceID && left.OwnerUserID == right.OwnerUserID && left.BlobID == right.BlobID &&
		left.StorageKey == right.StorageKey && left.ArtifactID == right.ArtifactID && left.ArtifactIdentity == right.ArtifactIdentity &&
		left.SizeBytes == right.SizeBytes && left.SHA256 == right.SHA256 && left.InlineMIME == right.InlineMIME
}

func validPublicInlineMIME(value string) bool {
	return value == "" || value == "image/jpeg" || value == "image/png" || value == "image/gif" || value == "image/webp"
}

func publicationPublicIDBinding(m *Manager, publicID string) string {
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "publication-public-id-v1", []byte(publicID)))
}
