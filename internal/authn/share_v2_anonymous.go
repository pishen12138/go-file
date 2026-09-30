package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	shareV2EntriesDefaultLimit = 50
	shareV2EntriesMaxLimit     = 100
	shareV2CursorTTL           = 15 * time.Minute
)

type shareV2AnonymousRoot struct {
	Share    shareV2Projection
	Policy   shareDownloadPolicyProjection
	Counter  shareCounterProjection
	Folder   *folderProjection
	Resource *resourceV2Projection
}

type shareV2EntriesCursor struct {
	ShareID  int64  `json:"s"`
	FolderID int64  `json:"f"`
	Kind     string `json:"k"`
	Name     string `json:"n"`
	EntryID  int64  `json:"i"`
	Expires  int64  `json:"e"`
}

type shareV2Entry struct {
	kind     string
	id       int64
	name     string
	folder   *folderProjection
	resource *resourceV2Projection
}

func (m *Manager) resolveShareV2RootTx(ctx context.Context, tx *sql.Tx, token string, lock bool) (shareV2AnonymousRoot, error) {
	secret, err := parseShareV2Token(token)
	if err != nil {
		return shareV2AnonymousRoot{}, ErrNotFound
	}
	if err := m.requireShareV2SchemaTx(ctx, tx); err != nil {
		return shareV2AnonymousRoot{}, err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return shareV2AnonymousRoot{}, err
	}
	mac := m.shareV2TokenHMAC(secret)
	var shareID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM m6_shares WHERE token_hmac = ?`, mac).Scan(&shareID); err == sql.ErrNoRows {
		return shareV2AnonymousRoot{}, ErrNotFound
	} else if err != nil {
		return shareV2AnonymousRoot{}, ErrAuditIntegrity
	}
	share, policy, counter, err := m.readShareV2StateTx(ctx, tx, shareID, lock)
	if err != nil {
		return shareV2AnonymousRoot{}, err
	}
	now := m.now().UnixMicro()
	if share.RevokedAt.Valid || now <= 0 || now >= share.ExpiresAt {
		return shareV2AnonymousRoot{}, ErrNotFound
	}
	owner, err := readUserAuthorityProjection(ctx, tx, share.OwnerUserID)
	if err != nil {
		return shareV2AnonymousRoot{}, err
	}
	if owner.Status != UserStatusActive {
		return shareV2AnonymousRoot{}, ErrNotFound
	}
	root := shareV2AnonymousRoot{Share: share, Policy: policy, Counter: counter}
	switch share.TargetType {
	case ShareV2TargetResource:
		resource, err := m.readResourceV2ProjectionTx(ctx, tx, share.ResourceID.Int64, share.OwnerUserID, false)
		if err != nil || resource.State != ResourceStatusActive || resource.RecycledAt.Valid {
			if err == ErrNotFound {
				return shareV2AnonymousRoot{}, ErrNotFound
			}
			if err != nil {
				return shareV2AnonymousRoot{}, err
			}
			return shareV2AnonymousRoot{}, ErrNotFound
		}
		root.Resource = &resource
	case ShareV2TargetFolder:
		folder, err := m.readFolderProjectionTx(ctx, tx, share.FolderID.Int64, share.OwnerUserID, false)
		if err == ErrNotFound {
			return shareV2AnonymousRoot{}, ErrNotFound
		}
		if err != nil {
			return shareV2AnonymousRoot{}, err
		}
		root.Folder = &folder
	default:
		return shareV2AnonymousRoot{}, ErrAuditIntegrity
	}
	return root, nil
}

func (m *Manager) GetShareV2Metadata(ctx context.Context, token string) (ShareV2Metadata, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2Metadata{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ShareV2Metadata{}, ErrInternal
	}
	defer rollback(tx)
	root, err := m.resolveShareV2RootTx(ctx, tx, token, false)
	if err != nil {
		return ShareV2Metadata{}, err
	}
	return m.shareV2Metadata(ctx, tx, root, token)
}

func (m *Manager) ResolveShareV2Page(ctx context.Context, token string) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	for attempt := 0; attempt < shareV2TokenAttempts; attempt++ {
		tx, err := m.db.BeginTx(ctx, nil)
		if err != nil {
			return ErrInternal
		}
		if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
			rollback(tx)
			return err
		}
		root, err := m.resolveShareV2RootTx(ctx, tx, token, true)
		if err != nil {
			rollback(tx)
			return err
		}
		eventID, err := m.unusedShareV2AccessEventTx(ctx, tx)
		if err != nil {
			rollback(tx)
			return err
		}
		now := m.now().UnixMicro()
		if now <= 0 || now >= root.Share.ExpiresAt {
			rollback(tx)
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m6_share_access_events (event_id, share_id, transfer_attempt_id, kind, occurred_at) VALUES (?, ?, NULL, 'page_view', ?)`, eventID, root.Share.ID, now); err != nil {
			rollback(tx)
			collision, checkErr := m.shareV2AccessEventExists(ctx, eventID, 0)
			if checkErr != nil {
				return checkErr
			}
			if collision {
				continue
			}
			return ErrInternal
		}
		result, err := tx.ExecContext(ctx, `UPDATE m6_share_counters SET page_view_count = page_view_count + 1, updated_at = ? WHERE share_id = ? AND page_view_count < ?`, now, root.Share.ID, int64(math.MaxInt64))
		if err != nil {
			rollback(tx)
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			rollback(tx)
			return ErrAuditIntegrity
		}
		if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
			rollback(tx)
			return err
		}
		if err := tx.Commit(); err == nil {
			return nil
		}
		committed, checkErr := m.shareV2AccessEventExists(ctx, eventID, root.Share.ID)
		if checkErr != nil {
			return checkErr
		}
		if committed {
			return nil
		}
		return ErrInternal
	}
	return ErrRandom
}

func (m *Manager) ListShareV2Entries(ctx context.Context, token string, query ShareV2EntriesQuery) (ShareV2EntriesPage, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2EntriesPage{}, err
	}
	limit := query.Limit
	if limit == 0 {
		limit = shareV2EntriesDefaultLimit
	}
	if limit < 1 || limit > shareV2EntriesMaxLimit || len(query.Cursor) > 4096 {
		return ShareV2EntriesPage{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ShareV2EntriesPage{}, ErrInternal
	}
	defer rollback(tx)
	root, err := m.resolveShareV2RootTx(ctx, tx, token, false)
	if err != nil {
		return ShareV2EntriesPage{}, err
	}
	if root.Folder == nil {
		return ShareV2EntriesPage{}, ErrNotFound
	}
	folderID := root.Folder.ID
	if query.HasFolderID {
		if query.FolderID <= 0 {
			return ShareV2EntriesPage{}, ErrInvalidInput
		}
		folderID = query.FolderID
	}
	folder, err := m.readFolderProjectionTx(ctx, tx, folderID, root.Share.OwnerUserID, false)
	if err != nil {
		return ShareV2EntriesPage{}, ErrNotFound
	}
	inside, err := m.folderDescendsFromTxWithLock(ctx, tx, folder.ID, root.Folder.ID, root.Share.OwnerUserID, false)
	if err != nil {
		return ShareV2EntriesPage{}, err
	}
	if !inside {
		return ShareV2EntriesPage{}, ErrNotFound
	}
	cursor, err := m.decodeShareV2EntriesCursor(query.Cursor, root.Share.ID, folder.ID)
	if err != nil {
		return ShareV2EntriesPage{}, err
	}
	entries, err := m.readShareV2EntriesTx(ctx, tx, folder, root.Share.OwnerUserID)
	if err != nil {
		return ShareV2EntriesPage{}, err
	}
	filtered := entries[:0]
	for _, entry := range entries {
		if cursor.Kind == "" || shareV2EntryAfter(entry, cursor) {
			filtered = append(filtered, entry)
		}
	}
	hasMore := len(filtered) > limit
	if hasMore {
		filtered = filtered[:limit]
	}
	page := ShareV2EntriesPage{CurrentFolder: shareV2FolderEntry(folder), Folders: make([]ShareV2ChildFolderEntry, 0), Files: make([]ShareV2FileEntry, 0), HasMore: hasMore}
	if folder.ID != root.Folder.ID {
		parentID := folder.ParentID
		if parentID == root.Folder.ID {
			page.ParentFolder = shareV2FolderEntryPtr(*root.Folder)
		} else {
			parent, err := m.readFolderProjectionTx(ctx, tx, parentID, root.Share.OwnerUserID, false)
			if err != nil {
				return ShareV2EntriesPage{}, ErrAuditIntegrity
			}
			page.ParentFolder = shareV2FolderEntryPtr(parent)
		}
	}
	for _, entry := range filtered {
		if entry.kind == "folder" {
			page.Folders = append(page.Folders, ShareV2ChildFolderEntry{FolderID: entry.id, Name: entry.name})
		} else {
			file := ShareV2FileEntry{ResourceID: entry.id, Name: entry.name, SizeBytes: entry.resource.SizeBytes, Type: entry.resource.Kind, DownloadURL: shareV2FileURL(token, entry.id)}
			hasThumbnail, err := resourceThumbnailExistsTx(ctx, tx, entry.id)
			if err != nil {
				return ShareV2EntriesPage{}, err
			}
			if hasThumbnail {
				url := "/s/" + token + "/files/" + strconv.FormatInt(entry.id, 10) + "/thumbnail"
				file.ThumbnailURL = &url
			}
			page.Files = append(page.Files, file)
		}
	}
	if hasMore {
		last := filtered[len(filtered)-1]
		nextCursor, err := m.encodeShareV2EntriesCursor(shareV2EntriesCursor{ShareID: root.Share.ID, FolderID: folder.ID, Kind: last.kind, Name: last.name, EntryID: last.id, Expires: m.now().Add(shareV2CursorTTL).UnixMicro()})
		if err != nil {
			return ShareV2EntriesPage{}, err
		}
		page.NextCursor = &nextCursor
	}
	return page, nil
}

func (m *Manager) shareV2Metadata(ctx context.Context, tx *sql.Tx, root shareV2AnonymousRoot, token string) (ShareV2Metadata, error) {
	result := ShareV2Metadata{TargetType: root.Share.TargetType, SharerDisplayName: root.Share.DisplayName, CreatedAt: fromMicros(root.Share.CreatedAt), ExpiresAt: fromMicros(root.Share.ExpiresAt), PageViews: root.Counter.PageViewCount, ConsumedDownloads: root.Policy.ConsumedDownloads, TargetID: root.Share.ResourceID.Int64}
	if root.Share.TargetType == ShareV2TargetFolder {
		result.TargetID = root.Share.FolderID.Int64
		if !root.Folder.Root {
			name := root.Folder.Name
			result.Name = &name
		}
	} else {
		name := root.Resource.Name
		kind := root.Resource.Kind
		size := root.Resource.SizeBytes
		result.Name, result.Type, result.SizeBytes = &name, &kind, &size
		url := "/s/" + token + "/download"
		result.DownloadURL = &url
		hasThumbnail, err := resourceThumbnailExistsTx(ctx, tx, root.Resource.ID)
		if err != nil {
			return ShareV2Metadata{}, err
		}
		if hasThumbnail {
			url := "/s/" + token + "/thumbnail"
			result.ThumbnailURL = &url
		}
	}
	if root.Policy.MaxDownloads.Valid {
		maximum := root.Policy.MaxDownloads.Int64
		remaining := maximum - root.Policy.ConsumedDownloads - root.Policy.ReservedDownloads

		if remaining < 0 {
			remaining = 0
		}
		result.MaxDownloads, result.RemainingDownloads = &maximum, &remaining
	}
	return result, nil
}

func resourceThumbnailExistsTx(ctx context.Context, query rowQueryer, resourceID int64) (bool, error) {
	active, err := derivativeSchemaActiveTx(ctx, query)
	if err != nil || !active {
		return false, err
	}
	var count int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_derivatives d JOIN m4_blobs b ON b.id = d.blob_id WHERE d.resource_id = ? AND d.kind = 'thumbnail' AND d.generator_version = 1 AND b.state = 'accounted'`, resourceID).Scan(&count); err != nil {
		return false, ErrInternal
	}
	if count < 0 || count > 1 {
		return false, ErrAuditIntegrity
	}
	return count == 1, nil
}

func shareV2FileURL(token string, resourceID int64) string {
	return "/s/" + token + "/files/" + strconv.FormatInt(resourceID, 10) + "/download"
}

func shareV2FolderEntry(folder folderProjection) ShareV2FolderEntry {
	result := ShareV2FolderEntry{FolderID: folder.ID}
	if !folder.Root {
		name := folder.Name
		result.Name = &name
	}
	return result
}

func shareV2FolderEntryPtr(folder folderProjection) *ShareV2FolderEntry {
	result := shareV2FolderEntry(folder)
	return &result
}

func (m *Manager) readShareV2EntriesTx(ctx context.Context, tx *sql.Tx, folder folderProjection, ownerID int64) ([]shareV2Entry, error) {
	entries := make([]shareV2Entry, 0)
	rows, err := tx.QueryContext(ctx, `SELECT id, owner_user_id, parent_folder_id, name, status, created_at, updated_at FROM m4_folders WHERE owner_user_id = ? AND parent_folder_id = ? AND status = 'active' ORDER BY name, id`, ownerID, folder.ID)
	if err != nil {
		return nil, ErrInternal
	}
	for rows.Next() {
		child, err := scanChildFolder(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		entries = append(entries, shareV2Entry{kind: "folder", id: child.ID, name: child.Name, folder: &child})
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return nil, ErrInternal
	}
	rows, err = tx.QueryContext(ctx, `SELECT id FROM m4_resources WHERE owner_user_id = ? AND folder_id = ? AND state = 'active' ORDER BY name, id`, ownerID, folder.ID)
	if err != nil {
		return nil, ErrInternal
	}
	resourceIDs := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, ErrInternal
		}
		resourceIDs = append(resourceIDs, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return nil, ErrInternal
	}
	for _, id := range resourceIDs {
		resource, err := m.readResourceV2ProjectionTx(ctx, tx, id, ownerID, false)
		if err != nil || resource.State != ResourceStatusActive || resource.RecycledAt.Valid {
			if err == nil {
				err = ErrAuditIntegrity
			}
			return nil, err
		}
		entries = append(entries, shareV2Entry{kind: "file", id: resource.ID, name: resource.Name, resource: &resource})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].kind != entries[j].kind {
			return entries[i].kind == "folder"
		}
		if entries[i].name != entries[j].name {
			return entries[i].name < entries[j].name
		}
		return entries[i].id < entries[j].id
	})
	return entries, nil
}

func shareV2EntryAfter(entry shareV2Entry, cursor shareV2EntriesCursor) bool {
	if entry.kind != cursor.Kind {
		return entry.kind == "file" && cursor.Kind == "folder"
	}
	return entry.name > cursor.Name || entry.name == cursor.Name && entry.id > cursor.EntryID
}

func (m *Manager) encodeShareV2EntriesCursor(cursor shareV2EntriesCursor) (string, error) {
	payload, err := json.Marshal(cursor)
	if err != nil {
		return "", ErrInternal
	}
	mac := keyedHMAC(m.keys.Audit, "share-v2-entries-cursor-v1", payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

func (m *Manager) decodeShareV2EntriesCursor(value string, shareID, folderID int64) (shareV2EntriesCursor, error) {
	if value == "" {
		return shareV2EntriesCursor{}, nil
	}
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return shareV2EntriesCursor{}, ErrInvalidInput
	}
	payload, err := base64.RawURLEncoding.Strict().DecodeString(parts[0])
	if err != nil || base64.RawURLEncoding.EncodeToString(payload) != parts[0] {
		return shareV2EntriesCursor{}, ErrInvalidInput
	}
	mac, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil || len(mac) != sha256.Size || subtle.ConstantTimeCompare(mac, keyedHMAC(m.keys.Audit, "share-v2-entries-cursor-v1", payload)) != 1 {
		return shareV2EntriesCursor{}, ErrInvalidInput
	}
	var cursor shareV2EntriesCursor
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cursor); err != nil || cursor.ShareID != shareID || cursor.FolderID != folderID || cursor.Expires <= m.now().UnixMicro() || cursor.EntryID <= 0 || cursor.Kind != "folder" && cursor.Kind != "file" || cursor.Name == "" {
		return shareV2EntriesCursor{}, ErrInvalidInput
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return shareV2EntriesCursor{}, ErrInvalidInput
	}
	return cursor, nil
}

func (m *Manager) unusedShareV2AccessEventTx(ctx context.Context, tx *sql.Tx) (string, error) {
	for attempt := 0; attempt < shareV2TokenAttempts; attempt++ {
		raw, err := m.randomBytes(shareV2TokenSize)
		if err != nil {
			return "", err
		}
		id := base64.RawURLEncoding.EncodeToString(raw)
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_share_access_events WHERE event_id = ?`, id).Scan(&count); err != nil {
			return "", ErrInternal
		}
		if count == 0 {
			return id, nil
		}
	}
	return "", ErrRandom
}

func (m *Manager) shareV2AccessEventExists(ctx context.Context, eventID string, shareID int64) (bool, error) {
	var storedShareID int64
	var kind string
	var attempt sql.NullString
	err := m.db.QueryRowContext(ctx, `SELECT share_id, transfer_attempt_id, kind FROM m6_share_access_events WHERE event_id = ?`, eventID).Scan(&storedShareID, &attempt, &kind)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil || storedShareID <= 0 || attempt.Valid || kind != "page_view" {
		return false, ErrInternal
	}
	if shareID > 0 && storedShareID != shareID {
		return false, ErrAuditIntegrity
	}
	return true, nil
}
