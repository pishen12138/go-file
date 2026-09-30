//go:build mysql84integration

package liveproof

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go-file/internal/authn"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/startup"
)

func verifyMySQLShareV2RuntimeAuthority(ctx context.Context, db *sql.DB, fixture *mysqlShareAuthorityProofFixture) error {
	manager := fixture.content.manager
	clock := fixture.content.clock
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil || lease.InstanceID() == "" || lease.FencingToken() <= 0 || !lease.Healthy() {
		return errors.New("registering the transitioned MySQL v10 runtime failed")
	}
	leaseOpen := true
	defer func() {
		if leaseOpen {
			_ = lease.Close()
		}
	}()

	maximum := int64(1)
	finite, err := manager.CreateShareV2(ctx, fixture.content.adminActor, authn.CreateShareV2Request{
		TargetType: authn.ShareV2TargetResource, TargetID: fixture.content.active.ResourceID,
		ExpiresAt: clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: mysqlShareV2Audit("mysql84-share-v2-finite-create"),
	})
	if err != nil || finite.Metadata.ID <= 0 || finite.Metadata.TargetType != authn.ShareV2TargetResource || finite.Metadata.TargetID != fixture.content.active.ResourceID ||
		finite.Metadata.Status != authn.ShareV2StatusActive || finite.Metadata.MaxDownloads == nil || *finite.Metadata.MaxDownloads != maximum ||
		finite.Metadata.RemainingDownloads == nil || *finite.Metadata.RemainingDownloads != maximum || !strings.HasPrefix(finite.Token, "gfs_v2_") {
		return errors.New("creating the finite transitioned MySQL Share v2 Resource capability failed")
	}
	page, err := manager.ListSharesV2(ctx, fixture.content.adminActor, authn.PageRequest{Limit: 20})
	if err != nil || len(page.Shares) != 1 || page.Shares[0].ID != finite.Metadata.ID || page.HasMore || page.NextBeforeID != nil {
		return errors.New("listing the transitioned MySQL Share v2 Resource capability failed")
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("verifying the transitioned MySQL Share v2 audit chain failed")
	}
	metadata, err := manager.GetShareV2Metadata(ctx, finite.Token)
	if err != nil || metadata.TargetType != authn.ShareV2TargetResource || metadata.TargetID != fixture.content.active.ResourceID ||
		metadata.Name == nil || *metadata.Name != fixture.content.active.OriginalFilename || metadata.SizeBytes == nil || *metadata.SizeBytes != fixture.content.active.Size ||
		metadata.MaxDownloads == nil || *metadata.MaxDownloads != maximum || metadata.RemainingDownloads == nil || *metadata.RemainingDownloads != maximum || metadata.PageViews != 0 {
		return errors.New("resolving transitioned MySQL Share v2 metadata failed")
	}
	if err := manager.ResolveShareV2Page(ctx, finite.Token); err != nil {
		return errors.New("resolving the transitioned MySQL Share v2 page failed")
	}
	probe, err := manager.ResolveShareV2Download(ctx, finite.Token, 0)
	if err != nil || probe.AttemptID != "" || probe.ShareID != finite.Metadata.ID || probe.ResourceID != fixture.content.active.ResourceID ||
		probe.StorageKey != fixture.content.active.StorageKey || probe.ArtifactIdentity != fixture.content.active.ArtifactIdentity ||
		probe.SizeBytes != fixture.content.active.Size || probe.SHA256 != fixture.content.active.SHA256 {
		return errors.New("probing the transitioned MySQL Share v2 download descriptor failed")
	}

	released, err := manager.AdmitShareV2Download(ctx, finite.Token, 0)
	if err != nil || released.AttemptID == "" {
		return errors.New("admitting the transitioned MySQL Share v2 prewrite release failed")
	}
	if err := verifyMySQLShareV2Ledger(ctx, db, finite.Metadata.ID, 1, 0, 0, released.AttemptID, "admitted", 1); err != nil {
		return err
	}
	if err := manager.ReleaseShareV2Download(ctx, released.AttemptID); err != nil {
		return errors.New("releasing the transitioned MySQL Share v2 prewrite attempt failed")
	}
	if err := verifyMySQLShareV2Ledger(ctx, db, finite.Metadata.ID, 0, 0, 0, released.AttemptID, "released_prewrite", 2); err != nil {
		return err
	}

	completed, err := manager.AdmitShareV2Download(ctx, finite.Token, 0)
	if err != nil || completed.AttemptID == "" {
		return errors.New("admitting the finite transitioned MySQL Share v2 download failed")
	}
	completed, err = manager.CommitShareV2Download(ctx, completed)
	if err != nil {
		return errors.New("committing the finite transitioned MySQL Share v2 write intent failed")
	}
	if err := verifyMySQLShareV2Ledger(ctx, db, finite.Metadata.ID, 0, 1, 1, completed.AttemptID, "write_intent", 2); err != nil {
		return err
	}
	if err := manager.SettleShareV2Download(ctx, completed.AttemptID, authn.ShareV2TransferCompleted); err != nil {
		return errors.New("settling the finite transitioned MySQL Share v2 download failed")
	}
	if err := verifyMySQLShareV2Ledger(ctx, db, finite.Metadata.ID, 0, 1, 1, completed.AttemptID, "completed", 3); err != nil {
		return err
	}
	if _, err := manager.AdmitShareV2Download(ctx, finite.Token, 0); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("an exhausted transitioned MySQL Share v2 admitted a new download")
	}
	metadata, err = manager.GetShareV2Metadata(ctx, finite.Token)
	if err != nil || metadata.PageViews != 1 || metadata.ConsumedDownloads != 1 || metadata.RemainingDownloads == nil || *metadata.RemainingDownloads != 0 {
		return errors.New("exhausted transitioned MySQL Share v2 metadata was hidden or miscounted")
	}

	grandfather, err := manager.CreateShareV2(ctx, fixture.content.adminActor, authn.CreateShareV2Request{
		TargetType: authn.ShareV2TargetResource, TargetID: fixture.content.active.ResourceID,
		ExpiresAt: clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: mysqlShareV2Audit("mysql84-share-v2-grandfather-create"),
	})
	if err != nil {
		return errors.New("creating the transitioned MySQL owner-revoke Share v2 failed")
	}
	grandfathered, err := manager.AdmitShareV2Download(ctx, grandfather.Token, 0)
	if err != nil {
		return errors.New("admitting the transitioned MySQL owner-revoke Share v2 failed")
	}
	if _, err := manager.RevokeShareV2(ctx, fixture.content.adminActor, authn.RevokeShareV2Request{ShareID: grandfather.Metadata.ID, Audit: mysqlShareV2Audit("mysql84-share-v2-owner-revoke")}); err != nil {
		return errors.New("revoking the transitioned MySQL Share v2 as owner failed")
	}
	grandfathered, err = manager.CommitShareV2Download(ctx, grandfathered)
	if err != nil {
		return errors.New("owner-revoked transitioned MySQL Share v2 did not grandfather its admitted transfer")
	}
	if err := manager.SettleShareV2Download(ctx, grandfathered.AttemptID, authn.ShareV2TransferCompleted); err != nil {
		return errors.New("settling the owner-grandfathered transitioned MySQL Share v2 failed")
	}
	if err := verifyMySQLShareV2Ledger(ctx, db, grandfather.Metadata.ID, 0, 1, 1, grandfathered.AttemptID, "completed", 3); err != nil {
		return err
	}
	if _, err := manager.GetShareV2Metadata(ctx, grandfather.Token); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("owner-revoked transitioned MySQL Share v2 remained anonymously visible")
	}

	takeoverMaximum := int64(2)
	takeover, err := manager.CreateShareV2(ctx, fixture.content.adminActor, authn.CreateShareV2Request{
		TargetType: authn.ShareV2TargetResource, TargetID: fixture.content.active.ResourceID,
		ExpiresAt: clock.Now().Add(time.Hour), MaxDownloads: &takeoverMaximum, Audit: mysqlShareV2Audit("mysql84-share-v2-takeover-create"),
	})
	if err != nil {
		return errors.New("creating the transitioned MySQL runtime-takeover Share v2 failed")
	}
	takeoverAdmitted, err := manager.AdmitShareV2Download(ctx, takeover.Token, 0)
	if err != nil {
		return errors.New("creating the predecessor admitted MySQL transfer failed")
	}
	takeoverWrite, err := manager.AdmitShareV2Download(ctx, takeover.Token, 0)
	if err != nil {
		return errors.New("creating the predecessor write-intent MySQL transfer failed")
	}
	if _, err := manager.CommitShareV2Download(ctx, takeoverWrite); err != nil {
		return errors.New("committing the predecessor MySQL write intent failed")
	}
	if err := lease.Close(); !errors.Is(err, authn.ErrConflict) {
		return errors.New("the predecessor MySQL runtime released despite open transfers")
	}
	leaseOpen = false
	clock.advance()

	hasher, err := password.New(password.Options{Rand: mysqlLegacyTokenProofRandom(0xd3)})
	if err != nil {
		return errors.New("creating the successor MySQL runtime password hasher failed")
	}
	successorManager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.MySQL, Clock: clock.Now, Random: mysqlLegacyTokenProofRandom(0xe4), PasswordHasher: hasher,
		Keys: fixture.content.keys, ShareHMACKey: fixture.content.shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return errors.New("constructing the successor MySQL runtime manager failed")
	}
	defer successorManager.Close()
	successor, err := successorManager.RegisterRuntime(ctx)
	if err != nil || successor.FencingToken() <= lease.FencingToken() || !successor.Healthy() {
		return errors.New("registering the successor MySQL runtime takeover failed")
	}
	successorSession, err := loginMySQLLegacyTokenProofUser(ctx, successorManager, "mysql84-content-admin", []byte("mysql84 content administrator password"), "mysql84-share-v2-successor-login")
	if err != nil {
		return errors.New("authenticating the successor MySQL runtime administrator failed")
	}
	successorActor := successorSession.Session.Actor
	successorOpen := true
	defer func() {
		if successorOpen {
			_ = successor.Close()
		}
	}()
	var predecessorState, admittedState, writeState string
	var predecessorMarker sql.NullInt64
	var admittedVersion, writeVersion, currentSuccessors, openPredecessor int64
	if err := db.QueryRowContext(ctx, `SELECT state, current_marker FROM m6_runtime_instances WHERE fencing_token = ?`, lease.FencingToken()).Scan(&predecessorState, &predecessorMarker); err != nil {
		return errors.New("reading the predecessor MySQL runtime after takeover failed")
	}
	if err := db.QueryRowContext(ctx, `SELECT state, state_version FROM m6_transfer_attempts WHERE id = ?`, takeoverAdmitted.AttemptID).Scan(&admittedState, &admittedVersion); err != nil {
		return errors.New("reading the reconciled predecessor admitted transfer failed")
	}
	if err := db.QueryRowContext(ctx, `SELECT state, state_version FROM m6_transfer_attempts WHERE id = ?`, takeoverWrite.AttemptID).Scan(&writeState, &writeVersion); err != nil {
		return errors.New("reading the reconciled predecessor write intent failed")
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_runtime_instances WHERE instance_id = ? AND fencing_token = ? AND current_marker = 1 AND state = 'active'`, successor.InstanceID(), successor.FencingToken()).Scan(&currentSuccessors); err != nil {
		return errors.New("reading the successor MySQL runtime fence failed")
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_transfer_attempts WHERE runtime_fencing_token = ? AND state IN ('admitted', 'write_intent')`, lease.FencingToken()).Scan(&openPredecessor); err != nil {
		return errors.New("counting open predecessor MySQL transfers failed")
	}
	if predecessorState != "expired" || predecessorMarker.Valid || currentSuccessors != 1 || openPredecessor != 0 ||
		admittedState != "released_prewrite" || admittedVersion != 2 || writeState != "unknown" || writeVersion != 3 {
		return errors.New("the successor MySQL runtime did not fence and reconcile its predecessor exactly")
	}
	if err := verifyMySQLShareV2Ledger(ctx, db, takeover.Metadata.ID, 0, 1, 1, takeoverAdmitted.AttemptID, "released_prewrite", 2); err != nil {
		return err
	}
	if err := verifyMySQLShareV2Ledger(ctx, db, takeover.Metadata.ID, 0, 1, 1, takeoverWrite.AttemptID, "unknown", 3); err != nil {
		return err
	}
	var policyVersion int64
	if err := db.QueryRowContext(ctx, `SELECT version FROM m6_share_download_policies WHERE share_id = ?`, takeover.Metadata.ID).Scan(&policyVersion); err != nil || policyVersion != 5 {
		return errors.New("the reconciled predecessor MySQL Share v2 policy did not balance exactly")
	}

	recycled, err := successorManager.CreateShareV2(ctx, successorActor, authn.CreateShareV2Request{
		TargetType: authn.ShareV2TargetResource, TargetID: fixture.content.active.ResourceID,
		ExpiresAt: clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: mysqlShareV2Audit("mysql84-share-v2-recycle-create"),
	})
	if err != nil {
		return errors.New("creating the transitioned MySQL Resource-recycle Share v2 failed")
	}
	nonGrandfathered, err := successorManager.AdmitShareV2Download(ctx, recycled.Token, 0)
	if err != nil {
		return errors.New("admitting the transitioned MySQL Resource-recycle Share v2 failed")
	}
	clock.advance()
	if err := successorManager.DeleteResource(ctx, successorActor, fixture.content.active.ResourceID, mysqlShareV2Audit("mysql84-share-v2-resource-recycle")); err != nil {
		return errors.New("recycling the transitioned MySQL Share v2 Resource failed")
	}
	if _, err := successorManager.CommitShareV2Download(ctx, nonGrandfathered); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("a Resource-recycled transitioned MySQL Share v2 grandfathered an admitted transfer")
	}
	if err := verifyMySQLShareV2Ledger(ctx, db, recycled.Metadata.ID, 0, 0, 0, nonGrandfathered.AttemptID, "released_prewrite", 2); err != nil {
		return err
	}
	var recycleCause string
	if err := db.QueryRowContext(ctx, `SELECT revocation_cause FROM m6_shares WHERE id = ?`, recycled.Metadata.ID).Scan(&recycleCause); err != nil || recycleCause != "resource_recycle" {
		return errors.New("the transitioned MySQL Share v2 Resource recycle cause differs")
	}
	if _, err := successorManager.GetShareV2Metadata(ctx, recycled.Token); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("the Resource-recycled transitioned MySQL Share v2 remained visible")
	}

	if _, err := successorManager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the online transitioned MySQL Share v2 audit replay failed")
	}
	if err := successor.Close(); err != nil {
		return errors.New("releasing the successor MySQL runtime failed")
	}
	successorOpen = false
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		return errors.New("the online clean-v10 MySQL Share startup reentry failed")
	}
	return nil
}

func verifyMySQLShareV2Ledger(ctx context.Context, db *sql.DB, shareID, reserved, consumed, downloads int64, attemptID, state string, stateVersion int64) error {
	var gotReserved, gotConsumed, gotDownloads, events, gotStateVersion int64
	var gotState string
	if err := db.QueryRowContext(ctx, `SELECT p.reserved_downloads, p.consumed_downloads, c.download_count,
		(SELECT COUNT(*) FROM m6_share_access_events WHERE share_id = p.share_id AND kind = 'download')
		FROM m6_share_download_policies p JOIN m6_share_counters c ON c.share_id = p.share_id WHERE p.share_id = ?`, shareID).
		Scan(&gotReserved, &gotConsumed, &gotDownloads, &events); err != nil {
		return errors.New("reading the transitioned MySQL Share v2 transfer ledger failed")
	}
	if err := db.QueryRowContext(ctx, `SELECT state, state_version FROM m6_transfer_attempts WHERE id = ? AND share_id = ?`, attemptID, shareID).Scan(&gotState, &gotStateVersion); err != nil {
		return errors.New("reading the transitioned MySQL Share v2 transfer attempt failed")
	}
	if gotReserved != reserved || gotConsumed != consumed || gotDownloads != downloads || events != downloads || gotState != state || gotStateVersion != stateVersion {
		return errors.New("the transitioned MySQL Share v2 transfer ledger did not balance exactly")
	}
	return nil
}

func mysqlShareV2Audit(requestID string) authn.AuditMetadata {
	return authn.AuditMetadata{RequestID: requestID, Source: authn.SourceWeb}
}
