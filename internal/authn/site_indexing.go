package authn

import (
	"context"
	"database/sql"
	"errors"
	"math"
)

type SiteIndexingSetting struct {
	Enabled bool  `json:"enabled"`
	Version int64 `json:"version"`
}

type SetSiteIndexingRequest struct {
	Enabled         bool
	ExpectedVersion int64
	Audit           AuditMetadata
}

func readSiteIndexingTx(ctx context.Context, tx *sql.Tx) (SiteIndexingSetting, error) {
	var enabled, version int64
	if err := tx.QueryRowContext(ctx, `SELECT enabled, version FROM site_indexing_setting WHERE id = 1`).Scan(&enabled, &version); err != nil || enabled < 0 || enabled > 1 || version <= 0 {
		return SiteIndexingSetting{}, ErrAuditIntegrity
	}
	return SiteIndexingSetting{Enabled: enabled == 1, Version: version}, nil
}

func (m *Manager) SiteIndexing(ctx context.Context) (SiteIndexingSetting, error) {
	if err := validateContext(ctx); err != nil {
		return SiteIndexingSetting{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return SiteIndexingSetting{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.verifyAuditPresence(ctx, tx); err != nil {
		return SiteIndexingSetting{}, err
	}
	if err := m.verifySiteIndexingTx(ctx, tx); err != nil {
		return SiteIndexingSetting{}, err
	}
	return readSiteIndexingTx(ctx, tx)
}

func (m *Manager) AdminSiteIndexing(ctx context.Context, actor Actor) (SiteIndexingSetting, error) {
	if err := validateContext(ctx); err != nil {
		return SiteIndexingSetting{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SiteIndexingSetting{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true}); err != nil {
		return SiteIndexingSetting{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if err := m.verifySiteIndexingTx(ctx, tx); err != nil {
		return SiteIndexingSetting{}, err
	}
	return readSiteIndexingTx(ctx, tx)
}

func (m *Manager) SetSiteIndexing(ctx context.Context, actor Actor, request SetSiteIndexingRequest) (SiteIndexingSetting, error) {
	if err := validateContext(ctx); err != nil {
		return SiteIndexingSetting{}, err
	}
	if request.ExpectedVersion <= 0 || request.ExpectedVersion == math.MaxInt64 {
		return SiteIndexingSetting{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return SiteIndexingSetting{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SiteIndexingSetting{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return SiteIndexingSetting{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if err := m.verifySiteIndexingTx(ctx, tx); err != nil {
		return SiteIndexingSetting{}, err
	}
	before, err := readSiteIndexingTx(ctx, tx)
	if err != nil {
		return SiteIndexingSetting{}, err
	}
	if before.Version != request.ExpectedVersion {
		return SiteIndexingSetting{}, ErrConflict
	}
	value := 0
	if request.Enabled {
		value = 1
	}
	result, err := tx.ExecContext(ctx, `UPDATE site_indexing_setting SET enabled = ?, version = version + 1 WHERE id = 1 AND version = ?`, value, before.Version)
	if err != nil {
		return SiteIndexingSetting{}, ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return SiteIndexingSetting{}, ErrConflict
	}
	after := SiteIndexingSetting{Enabled: request.Enabled, Version: before.Version + 1}
	if err := m.appendAuditTx(ctx, tx, m.now(), auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "site_indexing", TargetID: "1", Action: "site_indexing.set", Result: "success", Reason: "indexing_setting_changed",
		Before: map[string]interface{}{"enabled": before.Enabled, "version": before.Version}, After: map[string]interface{}{"enabled": after.Enabled, "version": after.Version},
	}}); err != nil {
		return SiteIndexingSetting{}, err
	}
	if err := commit(tx); err != nil {
		return SiteIndexingSetting{}, err
	}
	return after, nil
}

// IndexablePublicIDs uses the same public listing authority, including its
// projection checks, and never considers Share capabilities.
func (m *Manager) IndexablePublicIDs(ctx context.Context) ([]string, error) {
	setting, err := m.SiteIndexing(ctx)
	if err != nil {
		return nil, err
	}
	if !setting.Enabled {
		return nil, ErrNotFound
	}
	ids := []string{}
	cursor := ""
	for {
		page, err := m.ListPublications(ctx, PublicPublicationQuery{Cursor: cursor, Limit: 100})
		if err != nil {
			return nil, err
		}
		for _, publication := range page.Publications {
			ids = append(ids, publication.PublicID)
		}
		// ponytail: cap one XML response at 50000 entries; paginate sitemaps if the site outgrows it.
		if len(ids) > 50000 {
			return nil, ErrInternal
		}
		if !page.HasMore {
			break
		}
		if page.NextCursor == "" {
			return nil, ErrInternal
		}
		cursor = page.NextCursor
	}
	current, err := m.SiteIndexing(ctx)
	if err != nil || !current.Enabled || current.Version != setting.Version {
		return nil, ErrConflict
	}
	return ids, nil
}

func siteIndexingAuditValid(record auditRecord) bool {
	event := record.Event
	_, beforeOK := auditBoolField(event.Before, "enabled")
	_, afterOK := auditBoolField(event.After, "enabled")
	beforeVersion, beforeVersionOK := auditIntegerField(event.Before, "version")
	afterVersion, afterVersionOK := auditIntegerField(event.After, "version")
	return event.Action == "site_indexing.set" && event.TargetType == "site_indexing" && event.TargetID == "1" && event.Result == "success" && event.Reason == "indexing_setting_changed" &&
		record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID > 0 && record.Metadata.Source == SourceWeb &&
		auditExactFields(event.Before, "enabled", "version") && auditExactFields(event.After, "enabled", "version") && beforeOK && afterOK && beforeVersionOK && afterVersionOK && beforeVersion > 0 && afterVersion == beforeVersion+1
}

func (m *Manager) verifySiteIndexingTx(ctx context.Context, tx *sql.Tx) error {
	var migrated int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = 15 AND dirty = 0`).Scan(&migrated); err != nil {
		return ErrAuditIntegrity
	}
	if migrated == 0 {
		return nil
	}
	setting, err := readSiteIndexingTx(ctx, tx)
	if err != nil {
		return err
	}
	var afterJSON string
	err = tx.QueryRowContext(ctx, `SELECT after_json FROM m1_audit_events WHERE action = 'site_indexing.set' AND target_type = 'site_indexing' AND target_id = '1' ORDER BY event_id DESC LIMIT 1`).Scan(&afterJSON)
	if errors.Is(err, sql.ErrNoRows) {
		if !setting.Enabled && setting.Version == 1 {
			return nil
		}
		return ErrAuditIntegrity
	}
	if err != nil {
		return ErrAuditIntegrity
	}
	var after map[string]interface{}
	if decodeCanonicalObject(afterJSON, &after) != nil || !auditExactFields(after, "enabled", "version") {
		return ErrAuditIntegrity
	}
	enabled, ok := auditBoolField(after, "enabled")
	version, versionOK := auditIntegerField(after, "version")
	if !ok || !versionOK || setting.Enabled != enabled || setting.Version != version {
		return ErrAuditIntegrity
	}
	return nil
}
