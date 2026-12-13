package authn

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
)

const (
	hmacKeyLength      = 32
	lookupLength       = 16
	secretLength       = 32
	maxUsernameLength  = 191
	maxNameLength      = 255
	maxGroupNameLength = 255
	maxRequestIDLength = 191
	maxBootstrapSecret = 4096
	denialSinkInterval = time.Minute
)

type Options struct {
	DB                       *sql.DB
	Dialect                  migrate.Dialect
	Clock                    func() time.Time
	Random                   io.Reader
	PasswordHasher           *password.Hasher
	Keys                     KeySet
	ShareHMACKey             []byte
	BootstrapSecret          []byte
	AuthenticationDenialSink func(AuthenticationDenialRequest)
	SessionIdle              time.Duration
	SessionAbsolute          time.Duration
	OperatorHTTPListener     *OperatorHTTPListenerConfig
	SystemPolicyLimits       SystemPolicyLimits
}

// MaintenanceOptions constructs the narrow audit and intake coordinator used
// by offline operator commands. All authority keys are required so continuity
// can be proved before restore mutates durable state.
type MaintenanceOptions struct {
	DB                 *sql.DB
	Dialect            migrate.Dialect
	Clock              func() time.Time
	Keys               KeySet
	ShareHMACKey       []byte
	Random             io.Reader
	PasswordHasher     *password.Hasher
	SessionIdle        time.Duration
	SessionAbsolute    time.Duration
	SystemPolicyLimits SystemPolicyLimits
}

// Maintenance exposes only operations required by offline, lease-protected
// maintenance. It cannot authenticate users or serve requests.
type Maintenance struct {
	manager        *Manager
	mu             sync.Mutex
	closeOnce      sync.Once
	verified       bool
	restoreStarted bool
	generation     uint64
}

// Manager is safe for concurrent use. Access to the injected random reader
// and the one-time bootstrap state is serialized.
type Manager struct {
	db                          *sql.DB
	dialect                     migrate.Dialect
	clock                       func() time.Time
	random                      io.Reader
	password                    *password.Hasher
	keys                        KeySet
	shareHMACKey                []byte
	operatorHTTPListenerBinding []byte
	dummyHash                   []byte
	denialSink                  func(AuthenticationDenialRequest)
	sessionIdle                 time.Duration
	sessionAbsolute             time.Duration
	systemPolicyLimits          SystemPolicyLimits

	randomMu          sync.Mutex
	bootstrapMu       sync.Mutex
	loginSlots        chan struct{}
	mutationMu        *sync.Mutex
	usageMu           *sync.Mutex
	runtimeMu         sync.Mutex
	runtime           *RuntimeLease
	bootstrapMAC      []byte
	bootstrapConsumed bool
	denialMu          sync.Mutex
	denialLast        map[authenticationDenialKey]time.Time
	closeOnce         sync.Once
}

type authenticationDenialKey struct {
	method AuthMethod
	reason string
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
	if err := validateShareHMACKey(options.ShareHMACKey, options.Keys); err != nil {
		return nil, err
	}
	if len(options.BootstrapSecret) > 0 && (len(options.BootstrapSecret) < hmacKeyLength || len(options.BootstrapSecret) > maxBootstrapSecret) {
		return nil, fmt.Errorf("%w: bootstrap secret must be between 32 and %d bytes", ErrInvalidOptions, maxBootstrapSecret)
	}
	if len(options.BootstrapSecret) > 0 && subtle.ConstantTimeCompare(options.ShareHMACKey, options.BootstrapSecret) == 1 {
		return nil, fmt.Errorf("%w: share HMAC key material must be dedicated", ErrInvalidKey)
	}
	operatorHTTPListenerBinding, err := configuredHTTPListenerBinding(options.Keys.Audit, options.OperatorHTTPListener)
	if err != nil {
		return nil, err
	}
	sessionIdle, sessionAbsolute, err := validatedSessionLifetimes(options.SessionIdle, options.SessionAbsolute)
	if err != nil {
		return nil, err
	}
	systemPolicyLimits, err := validatedSystemPolicyLimits(options.SystemPolicyLimits)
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
		shareHMACKey:                append([]byte(nil), options.ShareHMACKey...),
		operatorHTTPListenerBinding: append([]byte(nil), operatorHTTPListenerBinding...),
		usageMu:                     &coordinator.usage,
		denialSink:                  options.AuthenticationDenialSink,
		denialLast:                  make(map[authenticationDenialKey]time.Time),
		loginSlots:                  make(chan struct{}, MaxPendingPasswordVerifications),
		sessionIdle:                 sessionIdle,
		sessionAbsolute:             sessionAbsolute,
		systemPolicyLimits:          systemPolicyLimits,
	}
	constructed := false
	defer func() {
		if !constructed {
			_ = m.Close()
		}
	}()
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
	m.dummyHash = []byte(dummyHash)
	if state, stateErr := m.installState(context.Background(), m.db); stateErr == nil && state.InstalledAt != nil {
		if err := m.persistSessionLifetimePolicy(context.Background()); err != nil {
			return nil, err
		}
	} else if stateErr != nil && stateErr != ErrNotInstalled {
		return nil, stateErr
	}
	constructed = true
	return m, nil
}

// New is a concise alias for NewManager.
func New(options Options) (*Manager, error) { return NewManager(options) }

// NewMaintenance constructs the narrow offline operator coordinator. Random
// and PasswordHasher are required only by LegacySeal.
func NewMaintenance(options MaintenanceOptions) (*Maintenance, error) {
	if options.DB == nil || options.Clock == nil {
		return nil, fmt.Errorf("%w: database, dialect, clock, and authority keys are required", ErrInvalidOptions)
	}
	if options.Dialect != migrate.SQLite && options.Dialect != migrate.MySQL {
		return nil, fmt.Errorf("%w: unsupported dialect", ErrInvalidOptions)
	}
	if err := validateKeys(options.Keys); err != nil {
		return nil, err
	}
	if err := validateShareHMACKey(options.ShareHMACKey, options.Keys); err != nil {
		return nil, err
	}
	sessionIdle, sessionAbsolute, err := validatedSessionLifetimes(options.SessionIdle, options.SessionAbsolute)
	if err != nil {
		return nil, err
	}
	systemPolicyLimits, err := validatedSystemPolicyLimits(options.SystemPolicyLimits)
	if err != nil {
		return nil, err
	}
	var coordinatorKey interface{} = options.DB
	if options.Dialect == migrate.SQLite {
		coordinatorKey = sqliteProcessCoordinatorKey
	}
	coordinatorValue, _ := databaseCoordinators.LoadOrStore(coordinatorKey, &databaseCoordinator{})
	coordinator := coordinatorValue.(*databaseCoordinator)
	manager := &Manager{
		db: options.DB, dialect: options.Dialect, clock: options.Clock,
		keys: cloneKeys(options.Keys), shareHMACKey: append([]byte(nil), options.ShareHMACKey...),
		random: options.Random, password: options.PasswordHasher,
		mutationMu: &coordinator.mutation, usageMu: &coordinator.usage,
		sessionIdle: sessionIdle, sessionAbsolute: sessionAbsolute,
		systemPolicyLimits: systemPolicyLimits,
	}
	return &Maintenance{manager: manager}, nil
}

// Close idempotently erases authority keys and derived secret state owned by
// the Manager. Callers must stop admitting new work before closing it.
func (m *Manager) Close() error {
	if m == nil {
		return nil
	}
	m.runtimeMu.Lock()
	runtime := m.runtime
	m.runtimeMu.Unlock()
	if runtime != nil {
		_ = runtime.Close()
	}
	m.closeOnce.Do(func() {
		m.bootstrapMu.Lock()
		defer m.bootstrapMu.Unlock()
		m.mutationMu.Lock()
		defer m.mutationMu.Unlock()
		m.usageMu.Lock()
		defer m.usageMu.Unlock()
		m.randomMu.Lock()
		defer m.randomMu.Unlock()

		for _, material := range [][]byte{
			m.keys.Sessions.Material,
			m.keys.Tokens.Material,
			m.keys.Audit.Material,
			m.keys.CSRF.Material,
			m.shareHMACKey,
			m.operatorHTTPListenerBinding,
			m.bootstrapMAC,
			m.dummyHash,
		} {
			eraseSecret(material)
		}
		m.keys.Sessions.Material = nil
		m.keys.Tokens.Material = nil
		m.keys.Audit.Material = nil
		m.keys.CSRF.Material = nil
		m.shareHMACKey = nil
		m.operatorHTTPListenerBinding = nil
		m.bootstrapMAC = nil
		m.dummyHash = nil
		m.bootstrapConsumed = true
	})
	return nil
}

// Close consumes maintenance verification state and erases its cloned keys.
func (maintenance *Maintenance) Close() error {
	if maintenance == nil {
		return nil
	}
	maintenance.closeOnce.Do(func() {
		maintenance.mu.Lock()
		defer maintenance.mu.Unlock()
		maintenance.verified = false
		maintenance.restoreStarted = false
		maintenance.generation++
		if maintenance.manager != nil {
			_ = maintenance.manager.Close()
		}
	})
	return nil
}

func eraseSecret(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

// VerifyAuditChain verifies the complete installed audit history.
func (maintenance *Maintenance) VerifyAuditChain(ctx context.Context) (int64, error) {
	if maintenance == nil || maintenance.manager == nil {
		return 0, ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	headID, err := maintenance.manager.verifyAuditChain(ctx, true)
	maintenance.verified = err == nil
	if err != nil {
		maintenance.restoreStarted = false
		maintenance.generation++
	}
	return headID, err
}

// VerifyRestoreComplete requires a valid audit chain whose head is not an
// unfinished restore prepare event.
func (maintenance *Maintenance) VerifyRestoreComplete(ctx context.Context) error {
	if maintenance == nil || maintenance.manager == nil {
		return ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	_, err := maintenance.manager.verifyAuditChain(ctx, false)
	maintenance.verified = err == nil
	if err != nil {
		maintenance.generation++
	}
	return err
}

// ReconcileLegacyResources rejects unauthenticated legacy Resource metadata
// and conservatively disables pre-binding Share capabilities before normal use.
func (maintenance *Maintenance) ReconcileLegacyResources(ctx context.Context) error {
	if maintenance == nil || maintenance.manager == nil {
		return ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	verified := maintenance.verified
	maintenance.verified = false
	maintenance.restoreStarted = false
	maintenance.generation++
	if !verified {
		return ErrAuditIntegrity
	}
	return maintenance.manager.reconcileResources(ctx)
}

// RestorePending reports whether the authenticated history contains an
// unfinished restore interval. It does not consume verification.
func (maintenance *Maintenance) RestorePending(ctx context.Context) (bool, error) {
	if maintenance == nil || maintenance.manager == nil {
		return false, ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	if !maintenance.verified {
		return false, ErrAuditIntegrity
	}
	return maintenance.manager.restorePending(ctx)
}

// RecoveryStore returns the ordinary startup-recovery boundary used before a
// restore interval is opened. BeginRestore invalidates the returned store.
func (maintenance *Maintenance) RecoveryStore() (intake.Store, error) {
	if maintenance == nil || maintenance.manager == nil {
		return nil, ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	if !maintenance.verified || maintenance.restoreStarted {
		return nil, ErrAuditIntegrity
	}
	return &maintenanceStore{maintenance: maintenance, generation: maintenance.generation}, nil
}

// BeginRestore atomically reconciles restored legacy projections and durably
// marks the offline restore as pending. Normal startup rejects this state until
// FinalizeRestore commits credential invalidation.
func (maintenance *Maintenance) BeginRestore(ctx context.Context) error {
	if maintenance == nil || maintenance.manager == nil {
		return ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	verified := maintenance.verified
	maintenance.verified = false
	maintenance.restoreStarted = false
	maintenance.generation++
	if !verified {
		return ErrAuditIntegrity
	}
	if err := maintenance.manager.beginRestore(ctx); err != nil {
		return err
	}
	if _, err := maintenance.manager.verifyAuditChain(ctx, true); err != nil {
		return err
	}
	maintenance.verified = true
	maintenance.restoreStarted = true
	return nil
}

// RestoreStore returns the offline restored-artifact metadata boundary.
func (maintenance *Maintenance) RestoreStore() (intake.RestoreStore, error) {
	if maintenance == nil || maintenance.manager == nil {
		return nil, ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	verified := maintenance.verified
	started := maintenance.restoreStarted
	if !verified || !started {
		return nil, ErrAuditIntegrity
	}
	return &maintenanceRestoreStore{maintenanceStore: &maintenanceStore{maintenance: maintenance, generation: maintenance.generation, restore: true}}, nil
}

// FinalizeRestore invalidates restored bearer authority after artifact rebind.
// It is offline-only and consumes the verified maintenance capability.
func (maintenance *Maintenance) FinalizeRestore(ctx context.Context, username string, passwordValue []byte) error {
	if maintenance == nil || maintenance.manager == nil {
		return ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	verified := maintenance.verified
	started := maintenance.restoreStarted
	maintenance.verified = false
	maintenance.restoreStarted = false
	maintenance.generation++
	if !verified || !started {
		return ErrAuditIntegrity
	}
	if _, err := maintenance.manager.verifyAuditChain(ctx, true); err != nil {
		return err
	}
	return maintenance.manager.finalizeRestore(ctx, username, passwordValue)
}

func (m *Manager) restorePending(ctx context.Context) (bool, error) {
	if err := validateContext(ctx); err != nil {
		return false, err
	}
	var begins, finalizes int64
	if err := m.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN action = 'operator.restore_begin' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN action = 'operator.restore_finalize' THEN 1 ELSE 0 END), 0)
		FROM m1_audit_events`).Scan(&begins, &finalizes); err != nil {
		return false, ErrInternal
	}
	if begins < finalizes || begins > finalizes+1 {
		return false, ErrAuditIntegrity
	}
	return begins == finalizes+1, nil
}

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

func validatedSystemPolicyLimits(limits SystemPolicyLimits) (SystemPolicyLimits, error) {
	if limits.MaxFileSizeBytes == 0 {
		limits.MaxFileSizeBytes = intake.HardMaxFileSize
	}
	if limits.MaxShareLifetimeSeconds == 0 {
		limits.MaxShareLifetimeSeconds = MaxShareLifetimeSeconds
	}
	if limits.MaxFileSizeBytes < 1 || limits.MaxFileSizeBytes > intake.HardMaxFileSize ||
		limits.MaxShareLifetimeSeconds != MaxShareLifetimeSeconds ||
		limits.StorageQuotaBytes != 0 || limits.MaxFileCount != 0 || limits.MonthlyEgressBytes != 0 ||
		limits.DownloadBandwidthBPS < 0 || limits.MaxShareDownloads != 0 {
		return SystemPolicyLimits{}, fmt.Errorf("%w: invalid system policy limits", ErrInvalidOptions)
	}
	return limits, nil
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
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: could not persist session lifetime policy", ErrInvalidOptions)
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return err
	}
	query := `SELECT id FROM m1_sessions WHERE user_id IS NOT NULL ORDER BY id`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("%w: could not persist session lifetime policy", ErrInvalidOptions)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return fmt.Errorf("%w: could not persist session lifetime policy", ErrInvalidOptions)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("%w: could not persist session lifetime policy", ErrInvalidOptions)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("%w: could not persist session lifetime policy", ErrInvalidOptions)
	}
	now := m.now()
	for _, id := range ids {
		before, _, err := readSessionCredentialProjection(ctx, tx, id)
		if err != nil {
			return err
		}
		after := before
		if policyAbsolute := before.CreatedAt + m.sessionAbsolute.Microseconds(); policyAbsolute < after.AbsoluteExpiresAt {
			after.AbsoluteExpiresAt = policyAbsolute
		}
		if policyIdle := before.LastSeenAt + m.sessionIdle.Microseconds(); policyIdle < after.IdleExpiresAt {
			after.IdleExpiresAt = policyIdle
		}
		if after.AbsoluteExpiresAt < after.IdleExpiresAt {
			after.IdleExpiresAt = after.AbsoluteExpiresAt
		}
		if after.IdleExpiresAt == before.IdleExpiresAt && after.AbsoluteExpiresAt == before.AbsoluteExpiresAt {
			continue
		}
		result, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET idle_expires_at = ?, absolute_expires_at = ? WHERE id = ? AND idle_expires_at = ? AND absolute_expires_at = ? AND last_seen_at = ?`,
			after.IdleExpiresAt, after.AbsoluteExpiresAt, id, before.IdleExpiresAt, before.AbsoluteExpiresAt, before.LastSeenAt)
		if err != nil {
			return fmt.Errorf("%w: could not persist session lifetime policy", ErrInvalidOptions)
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "session-policy-tighten", Source: SourceSystem}, Event: auditEvent{
			TargetType: "session", TargetID: fmt.Sprint(id), Action: "session.policy_tighten", Result: "success", Reason: "session_lifetime_policy_tightened",
			Before: m.sessionMutableAuditState(before), After: m.sessionMutableAuditState(after),
		}}); err != nil {
			return err
		}
	}
	if err := commit(tx); err != nil {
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

func validateShareHMACKey(shareKey []byte, keys KeySet) error {
	if len(shareKey) != hmacKeyLength || allZero(shareKey) {
		return fmt.Errorf("%w: share HMAC key must be 32 non-zero bytes", ErrInvalidKey)
	}
	for _, key := range []HMACKey{keys.Sessions, keys.Tokens, keys.Audit, keys.CSRF} {
		if subtle.ConstantTimeCompare(shareKey, key.Material) == 1 {
			return fmt.Errorf("%w: share HMAC key material must be dedicated", ErrInvalidKey)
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
	if username == "" || !utf8.ValidString(username) || utf8.RuneCountInString(username) > maxUsernameLength || strings.TrimSpace(username) != username {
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
	if len(value) == 0 || len(value) > password.MaxPasswordLength || len(bytes.TrimSpace(value)) == 0 {
		return fmt.Errorf("%w: invalid password", ErrInvalidInput)
	}
	return nil
}

func validateName(value string) error {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxNameLength || strings.TrimSpace(value) != value {
		return fmt.Errorf("%w: invalid name", ErrInvalidInput)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: invalid name", ErrInvalidInput)
		}
	}
	return nil
}

func validateGroupName(value string) error {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxGroupNameLength || strings.TrimSpace(value) != value {
		return fmt.Errorf("%w: invalid group name", ErrInvalidInput)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: invalid group name", ErrInvalidInput)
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

// InstallationStatus reads installation state without creating or updating
// install or audit records. Installed state is returned only after the full
// audit authority has been verified in the same database snapshot.
func (m *Manager) InstallationStatus(ctx context.Context) (InstallationStatus, error) {
	if err := validateContext(ctx); err != nil {
		return InstallationStatus{}, err
	}
	m.bootstrapMu.Lock()
	defer m.bootstrapMu.Unlock()

	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return InstallationStatus{}, ErrInternal
	}
	defer rollback(tx)
	state, stateErr := m.installState(ctx, tx)
	if stateErr != nil && stateErr != ErrNotInstalled {
		return InstallationStatus{}, stateErr
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return InstallationStatus{}, err
	}
	installed := stateErr == nil && state.InstalledAt != nil
	return InstallationStatus{
		Installed:      installed,
		SetupAvailable: !installed && !m.bootstrapConsumed && len(m.bootstrapMAC) == sha256.Size,
	}, nil
}

func (m *Manager) EnsureInstallState(ctx context.Context) (InstallState, error) {
	if err := validateContext(ctx); err != nil {
		return InstallState{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return InstallState{}, ErrInternal
	}
	defer rollback(tx)
	created, err := m.ensureInstallStateTx(ctx, tx, now.UnixMicro())
	if err != nil {
		return InstallState{}, err
	}
	if created {
		if err := m.initializeAuditHead(ctx, tx, now); err != nil {
			return InstallState{}, err
		}
	}
	state, err := m.installState(ctx, tx)
	if err != nil {
		return InstallState{}, err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return InstallState{}, err
	}
	if err := commit(tx); err != nil {
		return InstallState{}, err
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

func (m *Manager) lockOnlineAuthorityTx(ctx context.Context, tx *sql.Tx) error {
	if m.dialect == migrate.SQLite {
		result, err := tx.ExecContext(ctx, `UPDATE m1_install_state SET updated_at = updated_at WHERE id = 1`)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		return nil
	}
	var isolation string
	if err := tx.QueryRowContext(ctx, `SELECT @@SESSION.transaction_isolation`).Scan(&isolation); err != nil {
		return ErrInternal
	}
	isolation = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(isolation), "_", "-"))
	if isolation != "REPEATABLE-READ" && isolation != "SERIALIZABLE" {
		return ErrAuditIntegrity
	}
	// Establish the lock-order fence before any consistent read can create a
	// stale REPEATABLE READ snapshot in a competing process.
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m1_install_state ORDER BY id FOR UPDATE`)
	if err != nil {
		return ErrInternal
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	queries := []string{
		`SELECT id FROM m1_audit_head ORDER BY id FOR UPDATE`,
		`SELECT event_id FROM m1_audit_events ORDER BY event_id FOR UPDATE`,
		`SELECT id FROM m1_http_listener_control ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_users ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_sessions ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_api_tokens ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_upload_intakes ORDER BY id FOR UPDATE`,
		`SELECT id FROM m2_resources ORDER BY id FOR UPDATE`,
		`SELECT id FROM m2_resource_shares ORDER BY id FOR UPDATE`,
		`SELECT resource_id FROM m2_resource_projection_versions ORDER BY resource_id FOR UPDATE`,
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if p1Active {
		queries = append(queries,
			`SELECT id FROM m3_groups ORDER BY id FOR UPDATE`,
			`SELECT user_id FROM m3_user_group_memberships ORDER BY user_id FOR UPDATE`,
			`SELECT user_id FROM m3_user_policy_overrides ORDER BY user_id FOR UPDATE`,
			`SELECT id FROM m3_api_tokens ORDER BY id FOR UPDATE`,
			`SELECT token_id FROM m3_api_token_scopes ORDER BY token_id, scope FOR UPDATE`,
			`SELECT id FROM m3_api_token_authority ORDER BY id FOR UPDATE`,
		)
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return err
	}
	if contentActive {
		queries = append(queries,
			`SELECT id FROM m4_folders ORDER BY id FOR UPDATE`,
			`SELECT id FROM m4_blobs ORDER BY id FOR UPDATE`,
			`SELECT id FROM m4_resources ORDER BY id FOR UPDATE`,
			`SELECT id FROM m4_tags ORDER BY id FOR UPDATE`,
			`SELECT resource_id FROM m4_resource_tags ORDER BY resource_id, tag_id FOR UPDATE`,
			`SELECT id FROM m4_content_authority ORDER BY id FOR UPDATE`,
		)
	}
	publicationState, err := publicationSchemaStateTx(ctx, tx)
	if err != nil {
		return err
	}
	if publicationState == publicationSchemaDirty {
		return ErrAuditIntegrity
	}
	if publicationState == publicationSchemaClean {
		queries = append(queries,
			`SELECT id FROM m5_publications ORDER BY id FOR UPDATE`,
			`SELECT publication_id FROM m5_publication_public_ids ORDER BY public_id FOR UPDATE`,
			`SELECT resource_id FROM m5_publication_heads ORDER BY resource_id FOR UPDATE`,
			`SELECT resource_id FROM m5_publication_blocks ORDER BY resource_id FOR UPDATE`,
			`SELECT publication_id FROM m5_publication_counters ORDER BY publication_id FOR UPDATE`,
			`SELECT publication_id FROM m5_publication_access_events ORDER BY event_id FOR UPDATE`,
		)
	}
	shareState, err := shareSchemaStateTx(ctx, tx)
	if err != nil {
		return err
	}
	if shareState == shareAuthoritySchemaDirty {
		return ErrAuditIntegrity
	}
	if shareState == shareAuthoritySchemaClean {
		queries = append(queries,
			`SELECT id FROM m6_shares ORDER BY id FOR UPDATE`,
			`SELECT share_id FROM m6_share_download_policies ORDER BY share_id FOR UPDATE`,
			`SELECT share_id FROM m6_share_counters ORDER BY share_id FOR UPDATE`,
			`SELECT fencing_token FROM m6_runtime_instances ORDER BY fencing_token FOR UPDATE`,
			`SELECT share_id FROM m6_transfer_attempts ORDER BY id FOR UPDATE`,
			`SELECT share_id FROM m6_share_access_events ORDER BY event_id FOR UPDATE`,
			`SELECT id FROM m6_share_authority ORDER BY id FOR UPDATE`,
		)
	}
	quotaActive, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if quotaActive {
		queries = append(queries,
			`SELECT user_id FROM storage_quota_accounts ORDER BY user_id FOR UPDATE`,
			`SELECT id FROM storage_quota_reservations ORDER BY id FOR UPDATE`,
			`SELECT id FROM storage_quota_objects ORDER BY id FOR UPDATE`,
		)
	}
	trafficActive, err := trafficSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if trafficActive {
		queries = append(queries,
			`SELECT owner_user_id FROM transfer_buckets ORDER BY owner_user_id, period_start_utc FOR UPDATE`,
			`SELECT resource_id FROM traffic_attempts ORDER BY id FOR UPDATE`,
			`SELECT period_start_utc FROM traffic_attempt_reservations ORDER BY traffic_attempt_id FOR UPDATE`,
		)
	}
	recyclePurgeActive, err := recyclePurgeSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if recyclePurgeActive {
		queries = append(queries,
			`SELECT resource_id FROM recycle_entries ORDER BY resource_id FOR UPDATE`,
			`SELECT id FROM purge_jobs ORDER BY id FOR UPDATE`,
		)
	}
	derivativeActive, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if derivativeActive {
		queries = append(queries, `SELECT id FROM resource_derivatives ORDER BY id FOR UPDATE`)
	}
	for _, query := range queries {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return ErrInternal
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil || id <= 0 {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		if err := rows.Close(); err != nil {
			return ErrInternal
		}
	}
	return nil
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
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}

func fromMicros(value int64) time.Time { return time.UnixMicro(value).UTC() }

func encodeInt64(value int64) []byte {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	return encoded[:]
}

func base64RawURLEncode(value []byte) string {
	return base64.RawURLEncoding.EncodeToString(value)
}

func (m *Manager) newActor(kind actorKind, credentialID, userID int64, lookup, credentialMAC []byte, metadata AuditMetadata, browserOrigin ...string) Actor {
	origin := ""
	if len(browserOrigin) == 1 {
		origin = browserOrigin[0]
	}
	actor := Actor{manager: m, kind: kind, credentialID: credentialID, userID: userID, lookup: append([]byte(nil), lookup...), credentialMAC: append([]byte(nil), credentialMAC...), source: metadata.Source, requestID: metadata.RequestID, browserOrigin: origin}
	key := m.keys.Sessions
	domain := "session-actor"
	if kind == actorToken || kind == actorTokenV2 {
		key = m.keys.Tokens
		domain = "token-actor"
		if kind == actorTokenV2 {
			domain = "token-v2-actor"
		}
	}
	actor.proof = keyedHMAC(key, domain, encodeInt64(credentialID), encodeInt64(userID), lookup, credentialMAC, []byte(metadata.Source), []byte(metadata.RequestID), []byte(origin))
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
	if actor.kind != actorSession && actor.kind != actorToken && actor.kind != actorTokenV2 {
		return false
	}
	expected := m.newActor(actor.kind, actor.credentialID, actor.userID, actor.lookup, actor.credentialMAC, AuditMetadata{Source: actor.source, RequestID: actor.requestID}, actor.browserOrigin)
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
	return m.newActor(actor.kind, actor.credentialID, actor.userID, actor.lookup, actor.credentialMAC, metadata, actor.browserOrigin), nil
}

func normalizeBrowserBinding(bindings []BrowserBinding) (string, error) {
	// Package-level non-HTTP integrations retain a fixed origin when omitted.
	// Network adapters always provide the request's verified origin explicitly.
	if len(bindings) == 0 {
		return "https://authn.invalid", nil
	}
	if len(bindings) != 1 {
		return "", ErrInvalidInput
	}
	origin, err := httpsecurity.CanonicalOrigin(bindings[0].Origin)
	if err != nil || origin != bindings[0].Origin {
		return "", ErrInvalidInput
	}
	return origin, nil
}

func rollback(tx *sql.Tx) { _ = tx.Rollback() }

func commit(tx *sql.Tx) error {
	if err := tx.Commit(); err != nil {
		return ErrInternal
	}
	return nil
}
