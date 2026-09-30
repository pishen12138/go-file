package migrate

import (
	"errors"
	"fmt"
)

var (
	ErrNilDatabase                            = errors.New("migrate: nil database")
	ErrUnsupportedDialect                     = errors.New("migrate: unsupported dialect")
	ErrDirtyMigration                         = errors.New("migrate: dirty migration")
	ErrChecksumMismatch                       = errors.New("migrate: checksum mismatch")
	ErrCatalogMismatch                        = errors.New("migrate: catalog mismatch")
	ErrNewerVersion                           = errors.New("migrate: database has a newer migration version")
	ErrMigrationFailed                        = errors.New("migrate: migration failed")
	ErrLockUnavailable                        = errors.New("migrate: migration lock unavailable")
	ErrLockRelease                            = errors.New("migrate: migration lock release failed")
	ErrDatabaseSettings                       = errors.New("migrate: incompatible database settings")
	ErrReadOnlyDDL                            = errors.New("migrate: read-only transaction rejected schema change")
	ErrSchemaDrift                            = errors.New("migrate: live schema differs from catalog")
	ErrResourceAuthorityTransitionRequired    = errors.New("migrate: offline Resource authority transition required")
	ErrResourceAuthorityTransitionComplete    = errors.New("migrate: Resource authority transition is already complete")
	ErrLegacyTokenAuthorityTransitionRequired = errors.New("migrate: offline legacy token authority transition required")
	ErrLegacyTokenAuthorityTransitionComplete = errors.New("migrate: legacy token authority transition is already complete")
	ErrContentAuthorityTransitionRequired     = errors.New("migrate: offline content authority transition required")
	ErrContentAuthorityTransitionComplete     = errors.New("migrate: content authority transition is already complete")
	ErrShareAuthorityTransitionRequired       = errors.New("migrate: offline Share authority transition required")
	ErrShareAuthorityTransitionComplete       = errors.New("migrate: Share authority transition is already complete")
)

// ResourceAuthorityTransitionError prevents ordinary migration from assigning
// authority to Resource metadata that v4 did not authenticate completely.
type ResourceAuthorityTransitionError struct {
	Resources int64
}

func (e *ResourceAuthorityTransitionError) Error() string {
	return fmt.Sprintf("%v: %d Resource rows require digest-bound operator acceptance", ErrResourceAuthorityTransitionRequired, e.Resources)
}

func (e *ResourceAuthorityTransitionError) Unwrap() error {
	return ErrResourceAuthorityTransitionRequired
}

func (e *ResourceAuthorityTransitionError) Is(target error) bool {
	return target == ErrResourceAuthorityTransitionRequired || target == ErrSchemaDrift
}

// LegacyTokenAuthorityTransitionError prevents ordinary migration from
// assigning v2 token and group authority for an installed v6 database.
type LegacyTokenAuthorityTransitionError struct{}

func (e *LegacyTokenAuthorityTransitionError) Error() string {
	return ErrLegacyTokenAuthorityTransitionRequired.Error()
}

func (e *LegacyTokenAuthorityTransitionError) Unwrap() error {
	return ErrLegacyTokenAuthorityTransitionRequired
}

func (e *LegacyTokenAuthorityTransitionError) Is(target error) bool {
	return target == ErrLegacyTokenAuthorityTransitionRequired || target == ErrSchemaDrift
}

// ContentAuthorityTransitionError prevents ordinary migration from assigning
// content authority to a legacy Resource projection without operator sealing.
type ContentAuthorityTransitionError struct{}

func (e *ContentAuthorityTransitionError) Error() string {
	return ErrContentAuthorityTransitionRequired.Error()
}

func (e *ContentAuthorityTransitionError) Unwrap() error {
	return ErrContentAuthorityTransitionRequired
}

func (e *ContentAuthorityTransitionError) Is(target error) bool {
	return target == ErrContentAuthorityTransitionRequired || target == ErrSchemaDrift
}

// ShareAuthorityTransitionError prevents ordinary migration from replacing
// legacy Share bearer authority without digest-bound operator acceptance.
type ShareAuthorityTransitionError struct{}

func (e *ShareAuthorityTransitionError) Error() string {
	return ErrShareAuthorityTransitionRequired.Error()
}

func (e *ShareAuthorityTransitionError) Unwrap() error {
	return ErrShareAuthorityTransitionRequired
}

func (e *ShareAuthorityTransitionError) Is(target error) bool {
	return target == ErrShareAuthorityTransitionRequired || target == ErrSchemaDrift
}

// SchemaDriftError identifies a structural invariant without exposing row data.
type SchemaDriftError struct {
	Object string
	Detail string
}

func (e *SchemaDriftError) Error() string {
	return fmt.Sprintf("%v: %s: %s", ErrSchemaDrift, e.Object, e.Detail)
}

func (e *SchemaDriftError) Unwrap() error { return ErrSchemaDrift }

// DialectError reports an unsupported SQL dialect.
type DialectError struct {
	Dialect Dialect
}

func (e *DialectError) Error() string {
	return fmt.Sprintf("%v: %q", ErrUnsupportedDialect, e.Dialect)
}

func (e *DialectError) Unwrap() error { return ErrUnsupportedDialect }

// RepairPlan describes the manual forward-fix required for a dirty migration.
// It is informational and deliberately contains no executable repair SQL: an
// operator must inspect partial schema effects and review a forward migration
// before changing the ledger.
type RepairPlan struct {
	Dialect          Dialect
	Version          int64
	Name             string
	ExpectedChecksum string
	ManualForwardFix string
}

// DirtyMigrationError reports a previous migration attempt that did not finish.
type DirtyMigrationError struct {
	Version int64
	Name    string
	Repair  RepairPlan
}

func (e *DirtyMigrationError) Error() string {
	return fmt.Sprintf("%v: version %d (%s)", ErrDirtyMigration, e.Version, e.Name)
}

func (e *DirtyMigrationError) Unwrap() error { return ErrDirtyMigration }

// DatabaseSettingsError reports a database or session setting that cannot
// provide the semantics required by the migration catalog.
type DatabaseSettingsError struct {
	Dialect  Dialect
	Setting  string
	Expected string
	Actual   string
	Cause    error
}

func (e *DatabaseSettingsError) Error() string {
	message := fmt.Sprintf("%v: %s %s: expected %s, got %s", ErrDatabaseSettings, e.Dialect, e.Setting, e.Expected, e.Actual)
	if e.Cause != nil {
		message += fmt.Sprintf(": %v", e.Cause)
	}
	return message
}

func (e *DatabaseSettingsError) Unwrap() error { return e.Cause }

func (e *DatabaseSettingsError) Is(target error) bool {
	return target == ErrDatabaseSettings || errors.Is(e.Cause, target)
}

// ChecksumMismatchError reports catalog SQL that differs from applied SQL.
type ChecksumMismatchError struct {
	Version  int64
	Name     string
	Expected string
	Actual   string
}

func (e *ChecksumMismatchError) Error() string {
	return fmt.Sprintf("%v: version %d (%s): expected %s, got %s", ErrChecksumMismatch, e.Version, e.Name, e.Expected, e.Actual)
}

func (e *ChecksumMismatchError) Unwrap() error { return ErrChecksumMismatch }

// CatalogMismatchError reports a ledger row that cannot be matched exactly to
// the local ordered catalog.
type CatalogMismatchError struct {
	Version int64
	Detail  string
}

func (e *CatalogMismatchError) Error() string {
	return fmt.Sprintf("%v: version %d: %s", ErrCatalogMismatch, e.Version, e.Detail)
}

func (e *CatalogMismatchError) Unwrap() error { return ErrCatalogMismatch }

// NewerVersionError reports a ledger version unknown to this binary.
type NewerVersionError struct {
	Version       int64
	LatestVersion int64
}

func (e *NewerVersionError) Error() string {
	return fmt.Sprintf("%v: database version %d, latest catalog version %d", ErrNewerVersion, e.Version, e.LatestVersion)
}

func (e *NewerVersionError) Unwrap() error { return ErrNewerVersion }

// MigrationError identifies the statement that failed. A dirty ledger row is
// retained unless StateErr reports that the failure state could not be saved.
type MigrationError struct {
	Version   int64
	Name      string
	Statement int
	Cause     error
	StateErr  error
}

func (e *MigrationError) Error() string {
	message := fmt.Sprintf("%v: version %d (%s), statement %d: %v", ErrMigrationFailed, e.Version, e.Name, e.Statement, e.Cause)
	if e.StateErr != nil {
		message += fmt.Sprintf("; could not preserve failure state: %v", e.StateErr)
	}
	return message
}

func (e *MigrationError) Unwrap() error { return e.Cause }

func (e *MigrationError) Is(target error) bool {
	return target == ErrMigrationFailed || errors.Is(e.StateErr, target)
}

type combinedError struct {
	primary   error
	secondary error
}

func (e *combinedError) Error() string {
	return fmt.Sprintf("%v; additionally: %v", e.primary, e.secondary)
}

func (e *combinedError) Unwrap() error { return e.primary }

func (e *combinedError) Is(target error) bool {
	return errors.Is(e.primary, target) || errors.Is(e.secondary, target)
}
