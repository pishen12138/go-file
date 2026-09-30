//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"reflect"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/startup"
)

type mysqlPublicationProofFixture struct {
	manager    *authn.Manager
	clock      *mysqlContentProofClock
	adminActor authn.Actor
	userActor  authn.Actor
	userID     int64
	service    *intake.Service
	root       string
	first      intake.Result
	second     intake.Result
}

func verifyMySQLPublicationAuthority(ctx context.Context, db *sql.DB) error {
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	fixture, err := createMySQLPublicationProofFixture(ctx, db)
	if err != nil {
		return err
	}
	defer fixture.close()

	firstLedger, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 9)
	if err != nil {
		return err
	}
	if len(firstLedger) != 9 || firstLedger[8].name != "m5_publication_authority" || firstLedger[8].checksum != "2258b3b71247c3ae3559b9c21ab0bd9b4b2808348f1d9d2eced392e619ef94e2" {
		return errors.New("the MySQL v9 Publication migration ledger differs")
	}
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 9); err != nil {
		return safeMySQLProofError("the MySQL v9 Publication schema failed live verification", err)
	}

	fixture.clock.advance()
	tag, err := fixture.manager.CreateTag(ctx, fixture.userActor, authn.CreateTagRequest{
		Name: "mysql84-public", Audit: mysqlPublicationAudit("mysql84-public-tag-create"),
	})
	if err != nil || tag.ID <= 0 {
		return errors.New("creating the MySQL Publication Tag failed")
	}
	resource, err := fixture.manager.GetResourceV2(ctx, fixture.userActor, fixture.first.ResourceID)
	if err != nil {
		return errors.New("reading the MySQL Publication Resource failed")
	}
	fixture.clock.advance()
	resource, err = fixture.manager.ReplaceResourceV2(ctx, fixture.userActor, authn.ReplaceResourceV2Request{
		ResourceID: resource.ID, FolderID: resource.FolderID, Name: "mysql84-publication.bin", Title: "MySQL 8.4 Publication",
		Description: "Oracle MySQL Publication authority proof", TagIDs: []int64{tag.ID}, Audit: mysqlPublicationAudit("mysql84-public-resource-replace"),
	})
	if err != nil || resource.Name != "mysql84-publication.bin" || len(resource.Tags) != 1 || resource.Tags[0].ID != tag.ID {
		return errors.New("replacing the MySQL Publication Resource metadata failed")
	}

	fixture.clock.advance()
	state, err := fixture.manager.PublishResource(ctx, fixture.userActor, authn.PublishResourceRequest{ResourceID: fixture.first.ResourceID, Audit: mysqlPublicationAudit("mysql84-public-owner-publish")})
	if err != nil || state.Publication == nil || state.Publication.State != authn.PublicationStateActive || len(state.Publication.PublicID) != 43 {
		return errors.New("owner publishing through MySQL v9 failed")
	}
	firstPublication := *state.Publication
	checkAdminRead := func(expected string, blocked bool) error {
		page, err := fixture.manager.ListAdminResources(ctx, fixture.adminActor, authn.PageRequest{Limit: 1})
		if err != nil || len(page.Resources) != 1 || !page.HasMore || page.NextBeforeID != fixture.second.ResourceID {
			return errors.New("MySQL admin resource first page differs")
		}
		page, err = fixture.manager.ListAdminResources(ctx, fixture.adminActor, authn.PageRequest{BeforeID: page.NextBeforeID, Limit: 1})
		if err != nil || len(page.Resources) != 1 || page.HasMore || page.Resources[0].Resource.ID != fixture.first.ResourceID || page.Resources[0].Resource.OwnerUserID != fixture.userID {
			return errors.New("MySQL admin resource owner/page binding differs")
		}
		value := page.Resources[0].Publication
		detail, err := fixture.manager.GetAdminResource(ctx, fixture.adminActor, fixture.first.ResourceID)
		if err != nil || detail.Resource.ID != fixture.first.ResourceID || detail.Resource.OwnerUserID != fixture.userID || detail.Publication.ResourceID != fixture.first.ResourceID {
			return errors.New("MySQL admin resource detail binding differs")
		}
		if (value.ActiveBlock != nil) != blocked || expected == "" && value.Publication != nil || expected != "" && (value.Publication == nil || value.Publication.State != expected) {
			return errors.New("MySQL admin list governance state differs")
		}
		value = detail.Publication
		if (value.ActiveBlock != nil) != blocked || expected == "" && value.Publication != nil || expected != "" && (value.Publication == nil || value.Publication.State != expected) {
			return errors.New("MySQL admin governance state differs")
		}
		if _, err := fixture.manager.ListAdminResources(ctx, fixture.userActor, authn.PageRequest{}); !errors.Is(err, authn.ErrPermissionDenied) {
			return errors.New("MySQL admin list accepted ordinary user")
		}
		if _, err := fixture.manager.GetAdminResource(ctx, fixture.userActor, fixture.first.ResourceID); !errors.Is(err, authn.ErrPermissionDenied) {
			return errors.New("MySQL admin detail accepted ordinary user")
		}
		if _, err := fixture.manager.GetAdminResource(ctx, fixture.adminActor, 9223372036854775807); !errors.Is(err, authn.ErrNotFound) {
			return errors.New("MySQL admin detail missing target differs")
		}
		return nil
	}
	if err := checkAdminRead(authn.PublicationStateActive, false); err != nil {
		return err
	}
	page, err := fixture.manager.ListPublications(ctx, authn.PublicPublicationQuery{Query: "MySQL 8.4 Publication", Tag: tag.Name})
	if err != nil || len(page.Publications) != 1 || page.Publications[0].PublicID != firstPublication.PublicID || page.Publications[0].Name != resource.Name || len(page.Publications[0].Tags) != 1 {
		return errors.New("the MySQL public Publication list projection differs")
	}
	descriptor, err := fixture.manager.ResolvePublicDownload(ctx, firstPublication.PublicID)
	if err != nil || descriptor.StorageKey != fixture.first.StorageKey || descriptor.ArtifactID == "" || descriptor.ArtifactIdentity != fixture.first.ArtifactIdentity || descriptor.SizeBytes != fixture.first.Size || descriptor.SHA256 != fixture.first.SHA256 {
		return errors.New("the MySQL public download descriptor differs")
	}
	detail, err := fixture.manager.GetPublicPublication(ctx, firstPublication.PublicID)
	if err != nil || detail.ViewCount != 1 || detail.DownloadCount != 0 {
		return errors.New("recording a MySQL Publication view failed")
	}
	committed, err := fixture.manager.CommitPublicDownload(ctx, firstPublication.PublicID, descriptor)
	if err != nil || committed != descriptor {
		return errors.New("recording a MySQL Publication download failed")
	}

	fixture.clock.advance()
	state, err = fixture.manager.UnpublishPublication(ctx, fixture.userActor, authn.UnpublishPublicationRequest{PublicationID: firstPublication.ID, Audit: mysqlPublicationAudit("mysql84-public-owner-unpublish")})
	if err != nil || state.Publication == nil || state.Publication.State != authn.PublicationStateUnpublished || state.Publication.PublicID != firstPublication.PublicID {
		return errors.New("owner unpublishing through MySQL v9 failed")
	}
	if _, err := fixture.manager.ResolvePublicDownload(ctx, firstPublication.PublicID); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("an unpublished MySQL Publication remained public")
	}
	if err := checkAdminRead(authn.PublicationStateUnpublished, false); err != nil {
		return err
	}
	fixture.clock.advance()
	state, err = fixture.manager.RepublishPublication(ctx, fixture.userActor, authn.RepublishPublicationRequest{PublicationID: firstPublication.ID, Audit: mysqlPublicationAudit("mysql84-public-owner-republish")})
	if err != nil || state.Publication == nil || state.Publication.State != authn.PublicationStateActive || state.Publication.PublicID != firstPublication.PublicID || state.Publication.ViewCount != 1 || state.Publication.DownloadCount != 1 {
		return errors.New("owner republishing through MySQL v9 lost generation state")
	}
	fixture.clock.advance()
	state, err = fixture.manager.RotatePublication(ctx, fixture.userActor, authn.RotatePublicationRequest{PublicationID: firstPublication.ID, Audit: mysqlPublicationAudit("mysql84-public-owner-rotate")})
	if err != nil || state.Publication == nil || state.Publication.PublicID == firstPublication.PublicID || state.Publication.ViewCount != 1 || state.Publication.DownloadCount != 1 {
		return errors.New("owner rotating a MySQL Publication failed")
	}
	rotatedID := state.Publication.PublicID
	if _, err := fixture.manager.ResolvePublicDownload(ctx, firstPublication.PublicID); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("a superseded MySQL public ID remained public")
	}

	fixture.clock.advance()
	state, err = fixture.manager.AdminHidePublication(ctx, fixture.adminActor, authn.AdminHidePublicationRequest{PublicationID: firstPublication.ID, Audit: mysqlPublicationAudit("mysql84-public-admin-hide")})
	if err != nil || state.Publication == nil || state.Publication.State != authn.PublicationStateHidden {
		return errors.New("administrator hiding a MySQL Publication failed")
	}
	if _, err := fixture.manager.GetPublicPublication(ctx, rotatedID); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("a hidden MySQL Publication remained public")
	}
	if err := checkAdminRead(authn.PublicationStateHidden, false); err != nil {
		return err
	}
	fixture.clock.advance()
	state, err = fixture.manager.AdminUnhidePublication(ctx, fixture.adminActor, authn.AdminUnhidePublicationRequest{PublicationID: firstPublication.ID, Audit: mysqlPublicationAudit("mysql84-public-admin-unhide")})
	if err != nil || state.Publication == nil || state.Publication.State != authn.PublicationStateActive {
		return errors.New("administrator unhiding a MySQL Publication failed")
	}
	fixture.clock.advance()
	state, err = fixture.manager.AdminRevokePublication(ctx, fixture.adminActor, authn.AdminRevokePublicationRequest{
		PublicationID: firstPublication.ID, Reason: "mysql84 governance block", Audit: mysqlPublicationAudit("mysql84-public-admin-revoke"),
	})
	if err != nil || state.Publication != nil || state.ActiveBlock == nil || state.ActiveBlock.Reason != "mysql84 governance block" {
		return errors.New("administrator revoking and blocking a MySQL Publication failed")
	}
	if _, err := fixture.manager.ResolvePublicDownload(ctx, rotatedID); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("a revoked MySQL Publication remained public")
	}
	if err := checkAdminRead("", true); err != nil {
		return err
	}
	fixture.clock.advance()
	state, err = fixture.manager.AdminClearPublicationBlock(ctx, fixture.adminActor, authn.AdminClearPublicationBlockRequest{
		ResourceID: fixture.first.ResourceID, Publish: true, Audit: mysqlPublicationAudit("mysql84-public-admin-clear-publish"),
	})
	if err != nil || state.Publication == nil || state.Publication.ID == firstPublication.ID || state.Publication.Publisher == "" || state.ActiveBlock != nil {
		return errors.New("administrator clear-and-publish through MySQL v9 failed")
	}
	secondGeneration := *state.Publication
	if err := checkAdminRead(authn.PublicationStateActive, false); err != nil {
		return err
	}

	fixture.clock.advance()
	recycledState, err := fixture.manager.PublishResource(ctx, fixture.userActor, authn.PublishResourceRequest{ResourceID: fixture.second.ResourceID, Audit: mysqlPublicationAudit("mysql84-public-recycle-publish")})
	if err != nil || recycledState.Publication == nil {
		return errors.New("publishing the MySQL recycle fixture failed")
	}
	recycledPublication := *recycledState.Publication
	fixture.clock.advance()
	if err := fixture.manager.DeleteResource(ctx, fixture.userActor, fixture.second.ResourceID, mysqlPublicationAudit("mysql84-public-resource-recycle")); err != nil {
		return errors.New("recycling the MySQL Publication Resource failed")
	}
	if _, err := fixture.manager.ResolvePublicDownload(ctx, recycledPublication.PublicID); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("a recycled-resource MySQL Publication remained public")
	}
	if detail, err := fixture.manager.GetAdminResource(ctx, fixture.adminActor, fixture.second.ResourceID); err != nil || detail.Resource.State != "recycled" || detail.Publication.Publication != nil {
		return errors.New("MySQL admin recycled resource detail differs")
	}

	fixture.clock.advance()
	if _, err := fixture.manager.SetUserStatusP1(ctx, fixture.adminActor, authn.SetUserStatusRequest{UserID: fixture.userID, Status: authn.UserStatusDisabled, Audit: mysqlPublicationAudit("mysql84-public-account-disable")}); err != nil {
		return errors.New("disabling the MySQL Publication owner failed")
	}
	if _, err := fixture.manager.ResolvePublicDownload(ctx, secondGeneration.PublicID); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("an account-disabled MySQL Publication remained public")
	}
	if detail, err := fixture.manager.GetAdminResource(ctx, fixture.adminActor, fixture.first.ResourceID); err != nil || detail.Resource.OwnerUserID != fixture.userID || detail.Publication.Publication != nil {
		return errors.New("MySQL admin disabled owner detail differs")
	}
	if err := verifyMySQLPublicationRows(ctx, db, firstPublication.ID, secondGeneration.ID, recycledPublication.ID); err != nil {
		return err
	}
	if _, err := fixture.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the MySQL Publication audit chain failed authenticated replay")
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) {
		return errors.New("the MySQL v9 Publication startup did not stop at the v10 Share transition boundary")
	}
	secondLedger, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 9)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(firstLedger, secondLedger) {
		return errors.New("the MySQL v9 Publication reentry changed the migration ledger")
	}
	return nil
}

func createMySQLPublicationProofFixture(ctx context.Context, db *sql.DB) (*mysqlPublicationProofFixture, error) {
	if err := createMySQLCatalogPrefix(ctx, db, 9); err != nil {
		return nil, errors.New("applying the exact MySQL v9 Publication catalog failed")
	}
	keys, shareKey := mysqlPublicationProofKeys()
	clock := &mysqlContentProofClock{now: time.Unix(1791000000, 123456000).UTC()}
	hasher, err := password.New(password.Options{Rand: mysqlLegacyTokenProofRandom(0x61)})
	if err != nil {
		return nil, errors.New("creating the MySQL Publication password hasher failed")
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.MySQL, Clock: clock.Now, Random: mysqlLegacyTokenProofRandom(0x72), PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return nil, errors.New("creating the MySQL v9 Publication manager failed")
	}
	fixture := &mysqlPublicationProofFixture{manager: manager, clock: clock}
	fail := func(message string) (*mysqlPublicationProofFixture, error) {
		fixture.close()
		return nil, errors.New(message)
	}
	adminPassword := []byte("mysql84 publication administrator password")
	admin, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{Username: "mysql84-public-admin", Password: adminPassword, Audit: authn.AuditMetadata{RequestID: "mysql84-public-bootstrap", Source: authn.SourceCLI}})
	if err != nil || admin.ID <= 0 {
		return fail("bootstrapping the MySQL Publication fixture failed")
	}
	adminSession, err := loginMySQLLegacyTokenProofUser(ctx, manager, admin.Username, adminPassword, "mysql84-public-admin-login")
	if err != nil {
		return fail("authenticating the MySQL Publication administrator failed")
	}
	fixture.adminActor = adminSession.Session.Actor
	userPassword := []byte("mysql84 publication ordinary user password")
	user, err := manager.CreateUser(ctx, fixture.adminActor, authn.CreateUserRequest{Username: "mysql84-public-user", Password: userPassword, Audit: mysqlPublicationAudit("mysql84-public-user-create")})
	if err != nil || user.ID <= 0 {
		return fail("creating the MySQL Publication owner failed")
	}
	fixture.userID = user.ID
	userSession, err := loginMySQLLegacyTokenProofUser(ctx, manager, user.Username, userPassword, "mysql84-public-user-login")
	if err != nil {
		return fail("authenticating the MySQL Publication owner failed")
	}
	fixture.userActor = userSession.Session.Actor
	root, err := os.MkdirTemp("", "gfp-mysql84-publication-")
	if err != nil {
		return fail("creating the MySQL Publication intake root failed")
	}
	fixture.root = root
	service, err := intake.New(root, manager.IntakeStore(), mysqlContentProofCapacity(), manager.IntakeAudit(), rand.Reader, intake.Options{})
	if err != nil {
		return fail("creating the MySQL Publication intake service failed")
	}
	fixture.service = service
	fixture.first, err = uploadMySQLContentProofResource(ctx, manager, service, fixture.userActor, "mysql84-public-first.bin", "mysql84 publication first")
	if err != nil {
		return fail("uploading the first MySQL Publication Resource failed")
	}
	clock.advance()
	fixture.second, err = uploadMySQLContentProofResource(ctx, manager, service, fixture.userActor, "mysql84-public-second.bin", "mysql84 publication second")
	if err != nil {
		return fail("uploading the second MySQL Publication Resource failed")
	}
	return fixture, nil
}

func (fixture *mysqlPublicationProofFixture) close() {
	if fixture == nil {
		return
	}
	if fixture.service != nil {
		_ = fixture.service.Close()
		fixture.service = nil
	}
	if fixture.manager != nil {
		_ = fixture.manager.Close()
		fixture.manager = nil
	}
	if fixture.root != "" {
		removeMySQLContentProofRoot(fixture.root)
		fixture.root = ""
	}
}

func mysqlPublicationProofKeys() (authn.KeySet, []byte) {
	return authn.KeySet{
		Sessions: authn.HMACKey{ID: "mysql84-public-session", Material: bytes.Repeat([]byte{0x63}, sha256.Size)},
		Tokens:   authn.HMACKey{ID: "mysql84-public-token", Material: bytes.Repeat([]byte{0x74}, sha256.Size)},
		Audit:    authn.HMACKey{ID: "mysql84-public-audit", Material: bytes.Repeat([]byte{0x85}, sha256.Size)},
		CSRF:     authn.HMACKey{ID: "mysql84-public-csrf", Material: bytes.Repeat([]byte{0x96}, sha256.Size)},
	}, bytes.Repeat([]byte{0xa7}, sha256.Size)
}

func mysqlPublicationAudit(requestID string) authn.AuditMetadata {
	return authn.AuditMetadata{RequestID: requestID, Source: authn.SourceWeb}
}

func verifyMySQLPublicationRows(ctx context.Context, db *sql.DB, firstID, secondID, recycledID int64) error {
	var publications, publicIDs, heads, blocks, activeBlocks, counters, events, views, downloads int64
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM m5_publications), (SELECT COUNT(*) FROM m5_publication_public_ids),
		(SELECT COUNT(*) FROM m5_publication_heads), (SELECT COUNT(*) FROM m5_publication_blocks),
		(SELECT COUNT(*) FROM m5_publication_blocks WHERE cleared_by_user_id IS NULL AND cleared_at IS NULL),
		(SELECT COUNT(*) FROM m5_publication_counters), (SELECT COUNT(*) FROM m5_publication_access_events),
		(SELECT COUNT(*) FROM m5_publication_access_events WHERE kind = 'view'),
		(SELECT COUNT(*) FROM m5_publication_access_events WHERE kind = 'download')`).Scan(
		&publications, &publicIDs, &heads, &blocks, &activeBlocks, &counters, &events, &views, &downloads); err != nil {
		return errors.New("reading the MySQL Publication cardinalities failed")
	}
	if publications != 3 || publicIDs != 4 || heads != 0 || blocks != 1 || activeBlocks != 0 || counters != 3 || events != 2 || views != 1 || downloads != 1 {
		return errors.New("the MySQL Publication cardinalities differ")
	}
	var firstState, secondState, recycledState string
	var firstViews, firstDownloads, laterViews, laterDownloads int64
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT state FROM m5_publications WHERE id = ?), (SELECT state FROM m5_publications WHERE id = ?),
		(SELECT state FROM m5_publications WHERE id = ?),
		(SELECT view_count FROM m5_publication_counters WHERE publication_id = ?),
		(SELECT download_count FROM m5_publication_counters WHERE publication_id = ?),
		(SELECT COALESCE(SUM(view_count), 0) FROM m5_publication_counters WHERE publication_id IN (?, ?)),
		(SELECT COALESCE(SUM(download_count), 0) FROM m5_publication_counters WHERE publication_id IN (?, ?))`,
		firstID, secondID, recycledID, firstID, firstID, secondID, recycledID, secondID, recycledID).Scan(
		&firstState, &secondState, &recycledState, &firstViews, &firstDownloads, &laterViews, &laterDownloads); err != nil {
		return errors.New("reading the MySQL Publication terminal states failed")
	}
	if firstState != authn.PublicationStateRevoked || secondState != authn.PublicationStateRevoked || recycledState != authn.PublicationStateRevoked || firstViews != 1 || firstDownloads != 1 || laterViews != 0 || laterDownloads != 0 {
		return errors.New("the MySQL Publication terminal states or counters differ")
	}
	expectedActions := map[string]int64{
		"publication.create": 3, "publication.unpublish": 1, "publication.republish": 1, "publication.rotate": 1,
		"publication.hide": 1, "publication.unhide": 1, "publication.revoke": 1, "publication.system_revoke": 2,
		"publication.block_set": 1, "publication.block_clear": 1,
	}
	for action, expected := range expectedActions {
		var count int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = ?`, action).Scan(&count); err != nil || count != expected {
			return errors.New("a MySQL Publication audit action count differs: " + action)
		}
	}
	return nil
}
