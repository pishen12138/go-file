package authn

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/migrate"

	"github.com/mattn/go-sqlite3"
)

const countingSQLiteDriverName = "authn-counting-sqlite3"

var auditStatementCounter = &countingDriver{Driver: &sqlite3.SQLiteDriver{}}

func init() {
	sql.Register(countingSQLiteDriverName, auditStatementCounter)
}

type countingDriver struct {
	driver.Driver
	mu         sync.Mutex
	statements []string
	rowsRead   int
}

func (d *countingDriver) Open(name string) (driver.Conn, error) {
	connection, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	return &countingConn{Conn: connection, owner: d}, nil
}

func (d *countingDriver) record(query string) {
	d.mu.Lock()
	d.statements = append(d.statements, strings.Join(strings.Fields(query), " "))
	d.mu.Unlock()
}

func (d *countingDriver) reset() {
	d.mu.Lock()
	d.statements = nil
	d.rowsRead = 0
	d.mu.Unlock()
}

func (d *countingDriver) snapshot() ([]string, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.statements...), d.rowsRead
}

func (d *countingDriver) recordRow() {
	d.mu.Lock()
	d.rowsRead++
	d.mu.Unlock()
}

type countingConn struct {
	driver.Conn
	owner *countingDriver
}

func (c *countingConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	beginner, ok := c.Conn.(driver.ConnBeginTx)
	if !ok {
		return nil, driver.ErrSkip
	}
	return beginner.BeginTx(ctx, options)
}

func (c *countingConn) ExecContext(ctx context.Context, query string, arguments []driver.NamedValue) (driver.Result, error) {
	executor, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	c.owner.record(query)
	return executor.ExecContext(ctx, query, arguments)
}

func (c *countingConn) QueryContext(ctx context.Context, query string, arguments []driver.NamedValue) (driver.Rows, error) {
	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	c.owner.record(query)
	rows, err := queryer.QueryContext(ctx, query, arguments)
	if err != nil {
		return nil, err
	}
	return &countingRows{Rows: rows, owner: c.owner}, nil
}

type countingRows struct {
	driver.Rows
	owner *countingDriver
}

func (r *countingRows) Next(destination []driver.Value) error {
	err := r.Rows.Next(destination)
	if err == nil {
		r.owner.recordRow()
	}
	return err
}

func TestAuditAppendQueryShapeIsConstant(t *testing.T) {
	fixtures := []struct {
		name   string
		record auditRecord
	}{
		{name: "authentication denial", record: deniedAuditFixture("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")},
		{name: "upload rejection", record: rejectedUploadAuditFixture(1)},
		{name: "state mutation", record: tokenCreationAuditFixture(1)},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			var baseline []string
			var baselineRows int
			for _, historySize := range []int{1, 1000} {
				t.Run(strconv.Itoa(historySize), func(t *testing.T) {
					environment := newTestEnvironment(t, 2)
					bootstrapAdmin(t, environment)
					seedAuditHistory(t, environment, historySize)
					manager, db := countingManager(t, environment)

					auditStatementCounter.reset()
					tx, err := db.BeginTx(context.Background(), nil)
					if err != nil {
						t.Fatal(err)
					}
					err = manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), fixture.record)
					if err != nil {
						_ = tx.Rollback()
						t.Fatalf("appendAuditTx() error = %v", err)
					}
					if err := tx.Commit(); err != nil {
						t.Fatal(err)
					}

					statements, rowsRead := auditStatementCounter.snapshot()
					assertConstantAuditStatements(t, statements)
					if len(statements) != 4 {
						t.Fatalf("append statement count = %d, want 4: %#v", len(statements), statements)
					}
					if historySize == 1 {
						baseline = statements
						baselineRows = rowsRead
					} else if !reflect.DeepEqual(statements, baseline) {
						t.Fatalf("append statements differ by history size\n1 event: %#v\n1000 events: %#v", baseline, statements)
					}
					if rowsRead != 2 || rowsRead != baselineRows {
						t.Fatalf("append rows read = %d, baseline = %d; want 2", rowsRead, baselineRows)
					}
				})
			}
		})
	}
}

func TestMalformedBearersDoNotTouchDurableAuthority(t *testing.T) {
	var baseline []string
	var baselineRows int
	for _, historySize := range []int{1, 1000} {
		t.Run(strconv.Itoa(historySize), func(t *testing.T) {
			environment := newTestEnvironment(t, 2)
			bootstrapAdmin(t, environment)
			seedAuditHistory(t, environment, historySize)
			manager, db := countingManager(t, environment)

			auditStatementCounter.reset()
			before := tableRowCount(t, db, "m1_audit_events")
			auditStatementCounter.reset()
			if _, err := manager.AuthenticateSession(context.Background(), "malformed", requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("AuthenticateSession() error = %v, want ErrUnauthenticated", err)
			}
			if _, err := manager.AuthenticateToken(context.Background(), "malformed", requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("AuthenticateToken() error = %v, want ErrUnauthenticated", err)
			}
			statements, rowsRead := auditStatementCounter.snapshot()
			if len(statements) != 0 {
				t.Fatalf("malformed bearer statements = %#v, want none", statements)
			}
			if historySize == 1 {
				baseline = statements
				baselineRows = rowsRead
			} else if !reflect.DeepEqual(statements, baseline) {
				t.Fatalf("denied-auth statements differ by history size\n1 event: %#v\n1000 events: %#v", baseline, statements)
			}
			if rowsRead != 0 || rowsRead != baselineRows {
				t.Fatalf("malformed bearer rows read = %d, baseline = %d; want 0", rowsRead, baselineRows)
			}
			if after := tableRowCount(t, db, "m1_audit_events"); after != before {
				t.Fatalf("audit event count changed from %d to %d", before, after)
			}
		})
	}
}

func TestUnknownCanonicalBearersUseConstantReadOnlyQueryShape(t *testing.T) {
	var baseline []string
	var baselineRows int
	for _, historySize := range []int{1, 1000} {
		t.Run(strconv.Itoa(historySize), func(t *testing.T) {
			environment := newTestEnvironment(t, 2)
			bootstrapAdmin(t, environment)
			seedAuditHistory(t, environment, historySize)
			manager, db := countingManager(t, environment)

			before := tableRowCount(t, db, "m1_audit_events")
			auditStatementCounter.reset()
			unknownSession := sessionPrefix + strings.Repeat("A", 22) + "_" + strings.Repeat("A", 43)
			unknownToken := tokenPrefix + strings.Repeat("A", 22) + "_" + strings.Repeat("A", 43)
			if _, err := manager.AuthenticateSession(context.Background(), unknownSession, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("AuthenticateSession() error = %v, want ErrUnauthenticated", err)
			}
			if _, err := manager.AuthenticateToken(context.Background(), unknownToken, requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("AuthenticateToken() error = %v, want ErrUnauthenticated", err)
			}
			statements, rowsRead := auditStatementCounter.snapshot()
			if len(statements) != 2 {
				t.Fatalf("unknown-bearer statement count = %d, want 2: %#v", len(statements), statements)
			}
			if historySize == 1 {
				baseline = statements
				baselineRows = rowsRead
			} else if !reflect.DeepEqual(statements, baseline) {
				t.Fatalf("unknown-bearer statements differ by history size\n1 event: %#v\n1000 events: %#v", baseline, statements)
			}
			if rowsRead != 2 || rowsRead != baselineRows {
				t.Fatalf("unknown-bearer rows read = %d, baseline = %d; want 2", rowsRead, baselineRows)
			}
			for _, statement := range statements {
				if strings.Contains(strings.ToUpper(statement), "M1_AUDIT_") {
					t.Fatalf("unknown bearer touched durable audit authority: %q", statement)
				}
			}
			if after := tableRowCount(t, db, "m1_audit_events"); after != before {
				t.Fatalf("audit event count changed from %d to %d", before, after)
			}
		})
	}
}

func TestContentAuthorityRootReplayScalesLinearly(t *testing.T) {
	var baselineRows int
	for _, userCount := range []int{10, 100} {
		t.Run(strconv.Itoa(userCount), func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 4, 8)
			bootstrapAdmin(t, environment)
			for index := 0; index < userCount-1; index++ {
				addUser(t, environment, fmt.Sprintf("replay-user-%03d", index), RoleUser)
			}
			manager, db := countingManager(t, environment)
			auditStatementCounter.reset()
			if _, err := manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain() error = %v", err)
			}
			statements, rowsRead := auditStatementCounter.snapshot()
			rootReplayQueries := 0
			for _, statement := range statements {
				if strings.Contains(strings.ToUpper(statement), "FOLDER.ROOT.CREATE") && strings.Contains(strings.ToUpper(statement), "ORDER BY EVENT_ID") {
					rootReplayQueries++
				}
			}
			if rootReplayQueries != 1 {
				t.Fatalf("root replay query count = %d, statements = %#v", rootReplayQueries, statements)
			}
			if userCount == 10 {
				baselineRows = rowsRead
			} else if rowsRead > baselineRows*15 {
				t.Fatalf("root replay rows read grew superlinearly: 10 users=%d, 100 users=%d", baselineRows, rowsRead)
			}
			_ = db
		})
	}
}

func TestContentAuthorityResourceActorReplayQueriesRemainConstant(t *testing.T) {
	baselineQueries := -1
	for _, resourceCount := range []int{2, 20} {
		t.Run(strconv.Itoa(resourceCount), func(t *testing.T) {
			environment := newP1TestEnvironment(t, 4)
			admin := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
			for index := 0; index < resourceCount; index++ {
				resource := insertStagedResource(t, environment, admin.ID, byte(index+81))
				environment.clock.Set(environment.clock.Now().Add(time.Microsecond))
				if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
					t.Fatal(err)
				}
			}
			applyContentAuthorityTransitionForTest(t, environment)
			manager, db := countingManager(t, environment)
			auditStatementCounter.reset()
			if _, err := manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain() error = %v", err)
			}
			statements, _ := auditStatementCounter.snapshot()
			userReplays := 0
			for _, statement := range statements {
				upper := strings.ToUpper(statement)
				if strings.Contains(upper, "TARGET_TYPE = 'USER' AND ACTION IN") && strings.Contains(upper, "ORDER BY EVENT_ID") {
					userReplays++
				}
			}
			if baselineQueries == -1 {
				baselineQueries = userReplays
			} else if userReplays != baselineQueries {
				t.Fatalf("user authority replay queries grew with resources: baseline=%d current=%d statements=%#v", baselineQueries, userReplays, statements)
			}
			_ = db
		})
	}
}

func TestWrongCanonicalBearerSecretsMatchUnknownReadOnlyShape(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "wrong-secret-shape", []Scope{ScopeUpload}, nil)
	manager, db := countingManager(t, environment)
	before := tableRowCount(t, db, "m1_audit_events")

	tests := []struct {
		name    string
		unknown string
		wrong   string
		auth    func(string) error
	}{
		{
			name: "session", unknown: sessionPrefix + strings.Repeat("A", 22) + "_" + strings.Repeat("A", 43),
			wrong: replaceCredentialSecret(session.Cookie.Value),
			auth: func(raw string) error {
				_, err := manager.AuthenticateSession(context.Background(), raw, requestAudit(SourceWeb))
				return err
			},
		},
		{
			name: "token", unknown: tokenPrefix + strings.Repeat("A", 22) + "_" + strings.Repeat("A", 43),
			wrong: replaceCredentialSecret(token.Token),
			auth: func(raw string) error {
				_, err := manager.AuthenticateToken(context.Background(), raw, requestAudit(SourceAPI), ScopeUpload)
				return err
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			auditStatementCounter.reset()
			if err := test.auth(test.unknown); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("unknown credential error = %v, want ErrUnauthenticated", err)
			}
			unknownStatements, unknownRows := auditStatementCounter.snapshot()

			auditStatementCounter.reset()
			if err := test.auth(test.wrong); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("wrong secret error = %v, want ErrUnauthenticated", err)
			}
			wrongStatements, wrongRows := auditStatementCounter.snapshot()
			if !reflect.DeepEqual(wrongStatements, unknownStatements) || wrongRows != unknownRows || wrongRows != 1 {
				t.Fatalf("wrong/unknown query shape differs: wrong=%#v/%d unknown=%#v/%d", wrongStatements, wrongRows, unknownStatements, unknownRows)
			}
			for _, statement := range wrongStatements {
				if strings.Contains(strings.ToUpper(statement), "M1_AUDIT_") {
					t.Fatalf("wrong bearer secret touched durable audit authority: %q", statement)
				}
			}
		})
	}
	if after := tableRowCount(t, db, "m1_audit_events"); after != before {
		t.Fatalf("audit event count changed from %d to %d", before, after)
	}
}

func replaceCredentialSecret(raw string) string {
	return raw[:len(raw)-43] + strings.Repeat("A", 43)
}

func assertConstantAuditStatements(t *testing.T, statements []string) {
	t.Helper()
	var tailReads int
	for _, statement := range statements {
		upper := strings.ToUpper(statement)
		if strings.Contains(upper, "SELECT") && strings.Contains(upper, "FROM M1_AUDIT_EVENTS") {
			if !strings.Contains(upper, "WHERE EVENT_ID = ?") {
				t.Fatalf("hot path issued non-tail audit read: %q", statement)
			}
			tailReads++
		}
	}
	if tailReads == 0 {
		t.Fatalf("hot path did not authenticate a primary-key audit tail: %#v", statements)
	}
}

func seedAuditHistory(t *testing.T, environment testEnvironment, size int) {
	t.Helper()
	var current int
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&current); err != nil {
		t.Fatal(err)
	}
	if current > size {
		t.Fatalf("initial audit history = %d, requested size %d", current, size)
	}
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	for current < size {
		if err := environment.manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), recoveryAuditFixture("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")); err != nil {
			t.Fatalf("seed append %d error = %v", current+1, err)
		}
		current++
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func recoveryAuditFixture(storageKey string) auditRecord {
	return auditRecord{AuthMethod: AuthMethodSystem, Metadata: requestAudit(SourceSystem), Event: auditEvent{TargetType: "upload", TargetID: storageKey, Action: "upload.recovery_rolled_back", Result: "success", Reason: "interrupted_upload_rolled_back"}}
}

func deniedAuditFixture(pseudonym string) auditRecord {
	return auditRecord{AuthMethod: AuthMethodAPIToken, Metadata: requestAudit(SourceAPI), Event: auditEvent{TargetType: "api_token", TargetID: pseudonym, Action: "auth.denied", Result: "denied", Reason: "credential_rejected"}}
}

func rejectedUploadAuditFixture(ownerID int64) auditRecord {
	return auditRecord{ActorUserID: &ownerID, AuthMethod: AuthMethodAPIToken, Metadata: requestAudit(SourceAPI), Event: auditEvent{TargetType: "upload", TargetID: strconv.FormatInt(ownerID, 10), Action: "upload.rejected", Result: "denied", Reason: "invalid_request", After: map[string]interface{}{"owner_id": ownerID}}}
}

func tokenCreationAuditFixture(ownerID int64) auditRecord {
	return auditRecord{ActorUserID: &ownerID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{TargetType: "api_token", TargetID: "1", Action: "token.create", Result: "success", Reason: "api_token_created", After: map[string]interface{}{"auth_version": int64(1), "binding": strings.Repeat("a", 64), "created_at": int64(1), "expires_at": int64(2), "scopes": string(ScopeUpload), "user_id": ownerID}}}
}

func TestPublicReadHistory(t *testing.T) {
	ctx := t.Context()
	f := newShareV2TrafficTestFixture(t)
	m, _ := countingManager(t, f.environment)
	m.random = f.environment.manager.random // Counting fixture's fixed bytes collide across traffic attempts.
	defer m.Close()
	lease, err := m.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	actor := f.ownerSession.Session.Actor
	writer := f.environment.manager
	root, err := writer.GetRootFolder(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	baseline := make(map[string]int)
	for round := 0; round <= 4; round++ {
		if round > 0 {
			if _, err := writer.ReplaceResourceV2(ctx, actor, ReplaceResourceV2Request{ResourceID: f.resource.ID, FolderID: root.ID, Name: "history.txt", Title: strconv.Itoa(round), Audit: requestAudit(SourceWeb)}); err != nil {
				t.Fatal(err)
			}
			if err := writer.DeleteResource(ctx, actor, f.resource.ID, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
			if err := writer.RestoreResource(ctx, actor, f.resource.ID, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
		}
		if round != 0 && round != 1 && round != 4 {
			continue
		}
		state, err := writer.PublishResource(ctx, actor, PublishResourceRequest{ResourceID: f.resource.ID, Audit: requestAudit(SourceWeb)})
		if err != nil || state.Publication == nil {
			t.Fatalf("publish: %v", err)
		}
		id := state.Publication.PublicID
		auditStatementCounter.reset()
		start := time.Now()
		measure := func(op string) {
			elapsed := time.Since(start)
			queries, rows := auditStatementCounter.snapshot()
			t.Logf("cycles=%d %s statements=%d rows=%d elapsed=%v", round, op, len(queries), rows, elapsed)
			if round == 1 {
				baseline[op] = len(queries)
			} else if round > 1 && len(queries) > baseline[op] {
				t.Errorf("%s queries grew with recycle history: %d -> %d", op, baseline[op], len(queries))
			}
			auditStatementCounter.reset()
			start = time.Now()
		}
		if page, err := m.ListPublications(ctx, PublicPublicationQuery{Limit: 1}); err != nil || len(page.Publications) != 1 || page.Publications[0].PublicID != id {
			t.Fatalf("list: %v", err)
		}
		measure("list")
		if _, err := m.GetPublicPublication(ctx, id); err != nil {
			t.Fatal(err)
		}
		measure("detail")
		d, err := m.ResolvePublicDownload(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		d, err = m.AdmitPublicDownload(ctx, id, d)
		if err != nil {
			t.Fatal(err)
		}
		measure("resolve+admit")
		if err := m.ReleaseTrafficDownload(ctx, d.TrafficAttemptID); err != nil {
			t.Fatal(err)
		}
	}
}

func countingManager(t *testing.T, environment testEnvironment) (*Manager, *sql.DB) {
	t.Helper()
	db, err := sql.Open(countingSQLiteDriverName, environment.dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	manager, err := New(Options{DB: db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: randReader{}, PasswordHasher: environment.manager.password, Keys: environment.keys, ShareHMACKey: environment.shareKey, BootstrapSecret: environment.secret})
	if err != nil {
		t.Fatal(err)
	}
	return manager, db
}
