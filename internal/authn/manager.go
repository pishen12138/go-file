package authn

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"go-file/internal/httpsecurity"
	"go-file/internal/migrate"
	"go-file/internal/password"
)

const (
	hmacKeyLength      = 32
	lookupLength       = 16
	secretLength       = 32
	maxUsernameLength  = 191
	maxNameLength      = 255
	maxRequestIDLength = 191
	maxBootstrapSecret = 4096
)

type Options struct {
	DB              *sql.DB
	Dialect         migrate.Dialect
	Clock           func() time.Time
	Random          io.Reader
	PasswordHasher  *password.Hasher
	Keys            KeySet
	BootstrapSecret []byte
	SessionIdle     time.Duration
	SessionAbsolute time.Duration
}

// Manager is safe for concurrent use. Access to the injected random reader
// and the one-time bootstrap state is serialized.
type Manager struct {
	db              *sql.DB
	dialect         migrate.Dialect
	clock           func() time.Time
	random          io.Reader
	password        *password.Hasher
	keys            KeySet
	dummyHash       string
	sessionIdle     time.Duration
	sessionAbsolute time.Duration

	randomMu          sync.Mutex
	bootstrapMu       sync.Mutex
	loginSlots        chan struct{}
	mutationMu        *sync.Mutex
	usageMu           *sync.Mutex
	bootstrapMAC      []byte
	bootstrapConsumed bool
}

type databaseCoordinator struct {
	mutation sync.Mutex
	usage    sync.Mutex
}

var databaseCoordinators sync.Map
var sqliteProcessCoordinatorKey = new(int)

func NewManager(options Options) (*Manager, error) {
	if options.DB == nil || options.Clock == nil || options.Random == nil || options.PasswordHasher == nil {
		return nil, fmt.Errorf("%w: database, dialect, clock, random reader, and password hasher are required", ErrInvalidOptions)
	}
	if options.Dialect != migrate.SQLite && options.Dialect != migrate.MySQL {
		return nil, fmt.Errorf("%w: unsupported dialect", ErrInvalidOptions)
	}
	if err := validateKeys(options.Keys); err != nil {
		return nil, err
	}
	if len(options.BootstrapSecret) > 0 && (len(options.BootstrapSecret) < hmacKeyLength || len(options.BootstrapSecret) > maxBootstrapSecret) {
		return nil, fmt.Errorf("%w: bootstrap secret must be between 32 and %d bytes", ErrInvalidOptions, maxBootstrapSecret)
	}
	sessionIdle, sessionAbsolute, err := validatedSessionLifetimes(options.SessionIdle, options.SessionAbsolute)
	if err != nil {
		return nil, err
	}

	var coordinatorKey interface{} = options.DB
	if options.Dialect == migrate.SQLite {
		// SQLite is a single-writer database. Coordinate separate database/sql
		// pools in this process as well as separate Managers on one pool.
		coordinatorKey = sqliteProcessCoordinatorKey
	}
	coordinatorValue, _ := databaseCoordinators.LoadOrStore(coordinatorKey, &databaseCoordinator{})
	coordinator := coordinatorValue.(*databaseCoordinator)
	m := &Manager{
		db: options.DB, dialect: options.Dialect, clock: options.Clock,
		random: options.Random, password: options.PasswordHasher,
		keys: cloneKeys(options.Keys), mutationMu: &coordinator.mutation,
		usageMu:         &coordinator.usage,
		loginSlots:      make(chan struct{}, MaxPendingPasswordVerifications),
		sessionIdle:     sessionIdle,
		sessionAbsolute: sessionAbsolute,
	}
	if len(options.BootstrapSecret) > 0 {
		m.bootstrapMAC = keyedHMAC(m.keys.Audit, "bootstrap-config", options.BootstrapSecret)
	}

	dummyPassword := []byte("authn-enumeration-dummy-password-v1")
	dummyHash, err := m.password.Hash(context.Background(), dummyPassword)
	for i := range dummyPassword {
		dummyPassword[i] = 0
	}
	if err != nil {
		return nil, fmt.Errorf("%w: could not initialize password verifier", ErrInvalidOptions)
	}
	m.dummyHash = dummyHash
	if err := m.persistSessionLifetimePolicy(context.Background()); err != nil {
		return nil, err
	}
	return m, nil
}

// New is a concise alias for NewManager.
func New(options Options) (*Manager, error) { return NewManager(options) }

func validatedSessionLifetimes(idle, absolute time.Duration) (time.Duration, time.Duration, error) {
	if idle == 0 {
		idle = SessionIdleLifetime
	}
	if absolute == 0 {
		absolute = SessionAbsoluteLifetime
	}
	if idle < time.Second || idle > SessionIdleLifetime || absolute < time.Second || absolute > SessionAbsoluteLifetime || idle > absolute {
		return 0, 0, fmt.Errorf("%w: invalid session lifetimes", ErrInvalidOptions)
	}
	return idle, absolute, nil
}

func (m *Manager) effectiveSessionDeadlines(created, lastSeen, storedIdle, storedAbsolute time.Time) (time.Time, time.Time) {
	absolute := storedAbsolute
	if policyAbsolute := created.Add(m.sessionAbsolute); policyAbsolute.Before(absolute) {
		absolute = policyAbsolute
	}
	idle := storedIdle
	if policyIdle := lastSeen.Add(m.sessionIdle); policyIdle.Before(idle) {
		idle = policyIdle
	}
	if absolute.Before(idle) {
		idle = absolute
	}
	return idle, absolute
}

func (m *Manager) sessionLastUseWriteInterval() time.Duration {
	interval := LastUseWriteInterval
	if halfIdle := m.sessionIdle / 2; halfIdle < interval {
		interval = halfIdle
	}
	return interval
}

func (m *Manager) persistSessionLifetimePolicy(ctx context.Context) error {
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	idleMicros := m.sessionIdle.Microseconds()
	absoluteMicros := m.sessionAbsolute.Microseconds()
	_, err := m.db.ExecContext(ctx, `UPDATE m1_sessions SET
idle_expires_at = CASE
  WHEN idle_expires_at > last_seen_at + ? THEN last_seen_at + ?
  ELSE idle_expires_at
END,
absolute_expires_at = CASE
  WHEN absolute_expires_at > created_at + ? THEN created_at + ?
  ELSE absolute_expires_at
END
WHERE user_id IS NOT NULL`, idleMicros, idleMicros, absoluteMicros, absoluteMicros)
	if err != nil {
		return fmt.Errorf("%w: could not persist session lifetime policy", ErrInvalidOptions)
	}
	return nil
}

func validateKeys(keys KeySet) error {
	all := []HMACKey{keys.Sessions, keys.Tokens, keys.Audit, keys.CSRF}
	ids := make(map[string]bool, len(all))
	for _, key := range all {
		if !validKeyID(key.ID) || len(key.Material) != hmacKeyLength || allZero(key.Material) {
			return ErrInvalidKey
		}
		if ids[key.ID] {
			return fmt.Errorf("%w: key IDs must be distinct", ErrInvalidKey)
		}
		ids[key.ID] = true
	}
	for i := range all {
		for j := i + 1; j < len(all); j++ {
			if subtle.ConstantTimeCompare(all[i].Material, all[j].Material) == 1 {
				return fmt.Errorf("%w: key material must be dedicated", ErrInvalidKey)
			}
		}
	}
	return nil
}

func cloneKeys(keys KeySet) KeySet {
	clone := func(key HMACKey) HMACKey {
		return HMACKey{ID: key.ID, Material: append([]byte(nil), key.Material...)}
	}
	return KeySet{Sessions: clone(keys.Sessions), Tokens: clone(keys.Tokens), Audit: clone(keys.Audit), CSRF: clone(keys.CSRF)}
}

func validKeyID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func allZero(value []byte) bool {
	var combined byte
	for _, b := range value {
		combined |= b
	}
	return combined == 0
}

func keyedHMAC(key HMACKey, domain string, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, key.Material)
	writeMACPart(mac, []byte("gfp-authn-v1"))
	writeMACPart(mac, []byte(key.ID))
	writeMACPart(mac, []byte(domain))
	for _, part := range parts {
		writeMACPart(mac, part)
	}
	return mac.Sum(nil)
}

func writeMACPart(writer io.Writer, value []byte) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = writer.Write(length[:])
	_, _ = writer.Write(value)
}

func (m *Manager) now() time.Time { return m.clock().UTC() }

func (m *Manager) randomBytes(size int) ([]byte, error) {
	value := make([]byte, size)
	m.randomMu.Lock()
	_, err := io.ReadFull(m.random, value)
	m.randomMu.Unlock()
	if err != nil {
		return nil, ErrRandom
	}
	return value, nil
}

func validateContext(ctx context.Context) error {
	if ctx == nil {
		return ErrNilContext
	}
	return ctx.Err()
}

func validateUsername(username string) error {
	if username == "" || len(username) > maxUsernameLength || !utf8.ValidString(username) || strings.TrimSpace(username) != username {
		return fmt.Errorf("%w: invalid username", ErrInvalidInput)
	}
	for _, r := range username {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: invalid username", ErrInvalidInput)
		}
	}
	return nil
}

func validatePasswordInput(value []byte) error {
	if len(value) == 0 || len(value) > password.MaxPasswordLength || strings.TrimSpace(string(value)) == "" {
		return fmt.Errorf("%w: invalid password", ErrInvalidInput)
	}
	return nil
}

func validateName(value string) error {
	if value == "" || len(value) > maxNameLength || !utf8.ValidString(value) || strings.TrimSpace(value) != value {
		return fmt.Errorf("%w: invalid name", ErrInvalidInput)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: invalid name", ErrInvalidInput)
		}
	}
	return nil
}

func (m *Manager) normalizeAuditMetadata(ctx context.Context, metadata AuditMetadata) (AuditMetadata, error) {
	if metadata.RequestID == "" {
		if requestID, ok := httpsecurity.RequestIDFromContext(ctx); ok {
			metadata.RequestID = requestID
		}
	}
	if !validBoundedASCII(metadata.RequestID, maxRequestIDLength) {
		return AuditMetadata{}, fmt.Errorf("%w: invalid request ID", ErrInvalidInput)
	}
	switch metadata.Source {
	case SourceWeb, SourceAPI, SourceCLI, SourceSystem:
	default:
		return AuditMetadata{}, fmt.Errorf("%w: invalid source", ErrInvalidInput)
	}
	return metadata, nil
}

func validBoundedASCII(value string, maximum int) bool {
	if value == "" || len(value) > maximum || strings.TrimSpace(value) != value {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < 0x21 || value[i] > 0x7e {
			return false
		}
	}
	return true
}

func (m *Manager) EnsureInstallState(ctx context.Context) (InstallState, error) {
	if err := validateContext(ctx); err != nil {
		return InstallState{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now().UnixMicro()
	statement := `INSERT OR IGNORE INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, NULL, 0, ?, ?)`
	if m.dialect == migrate.MySQL {
		statement = `INSERT IGNORE INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, NULL, 0, ?, ?)`
	}
	if _, err := m.db.ExecContext(ctx, statement, now, now); err != nil {
		return InstallState{}, ErrInternal
	}
	state, err := m.installState(ctx, m.db)
	if err != nil {
		return InstallState{}, err
	}
	if state.InstalledAt != nil {
		if _, err := m.VerifyAuditChain(ctx); err != nil {
			return InstallState{}, err
		}
	}
	return state, nil
}

func (m *Manager) installState(ctx context.Context, query rowQueryer) (InstallState, error) {
	var installed sql.NullInt64
	var epoch, created, updated int64
	err := query.QueryRowContext(ctx, `SELECT installed_at, global_epoch, created_at, updated_at FROM m1_install_state WHERE id = 1`).Scan(&installed, &epoch, &created, &updated)
	if err == sql.ErrNoRows {
		return InstallState{}, ErrNotInstalled
	}
	if err != nil {
		return InstallState{}, ErrInternal
	}
	state := InstallState{GlobalEpoch: epoch, CreatedAt: fromMicros(created), UpdatedAt: fromMicros(updated)}
	if installed.Valid {
		value := fromMicros(installed.Int64)
		state.InstalledAt = &value
	}
	return state, nil
}

func (m *Manager) GlobalEpoch(ctx context.Context) (int64, error) {
	if err := validateContext(ctx); err != nil {
		return 0, err
	}
	state, err := m.installState(ctx, m.db)
	if err != nil {
		return 0, err
	}
	if state.InstalledAt != nil {
		if err := m.verifyAuditPresence(ctx, m.db); err != nil {
			return 0, err
		}
	}
	return state.GlobalEpoch, nil
}

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}

func fromMicros(value int64) time.Time { return time.UnixMicro(value).UTC() }

func encodeInt64(value int64) []byte {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	return encoded[:]
}

func (m *Manager) newActor(kind actorKind, credentialID, userID int64, lookup, credentialMAC []byte, metadata AuditMetadata) Actor {
	actor := Actor{manager: m, kind: kind, credentialID: credentialID, userID: userID, lookup: append([]byte(nil), lookup...), credentialMAC: append([]byte(nil), credentialMAC...), source: metadata.Source, requestID: metadata.RequestID}
	key := m.keys.Sessions
	domain := "session-actor"
	if kind == actorToken {
		key = m.keys.Tokens
		domain = "token-actor"
	}
	actor.proof = keyedHMAC(key, domain, encodeInt64(credentialID), encodeInt64(userID), lookup, credentialMAC, []byte(metadata.Source), []byte(metadata.RequestID))
	return actor
}

func (m *Manager) actorProofValid(actor Actor) bool {
	if actor.manager != m || actor.credentialID <= 0 || actor.userID <= 0 || len(actor.lookup) != lookupLength || len(actor.credentialMAC) != 32 || len(actor.proof) != 32 {
		return false
	}
	switch actor.source {
	case SourceWeb, SourceAPI, SourceCLI, SourceSystem:
	default:
		return false
	}
	if !validBoundedASCII(actor.requestID, maxRequestIDLength) {
		return false
	}
	expected := m.newActor(actor.kind, actor.credentialID, actor.userID, actor.lookup, actor.credentialMAC, AuditMetadata{Source: actor.source, RequestID: actor.requestID})
	return subtle.ConstantTimeCompare(expected.proof, actor.proof) == 1
}

// BindActor reissues an authenticated proof with request-local provenance for
// a downstream generic principal interface such as intake.Principal.
func (m *Manager) BindActor(ctx context.Context, actor Actor, metadata AuditMetadata) (Actor, error) {
	if err := validateContext(ctx); err != nil {
		return Actor{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return Actor{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Actor{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{}); err != nil {
		return Actor{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	return m.newActor(actor.kind, actor.credentialID, actor.userID, actor.lookup, actor.credentialMAC, metadata), nil
}

func rollback(tx *sql.Tx) { _ = tx.Rollback() }

func commit(tx *sql.Tx) error {
	if err := tx.Commit(); err != nil {
		return ErrInternal
	}
	return nil
}
