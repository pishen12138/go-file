package authn

import (
	"context"
	"crypto/sha256"
	"database/sql"

	"go-file/internal/migrate"
)

// LegacyTokenAuthorityTransitionOperation returns the key-aware v6-to-v7
// callback consumed only by migrate's offline coordinator. Inspection binds
// the complete authenticated legacy inventory to the current audit head. Seal
// refuses a digest mismatch before writing any P1 authority row.
func (maintenance *Maintenance) LegacyTokenAuthorityTransitionOperation(expectedDigest string) migrate.LegacyTokenAuthorityOperation {
	return func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if maintenance == nil || maintenance.manager == nil || tx == nil {
			return "", ErrInvalidOptions
		}
		if err := validateContext(ctx); err != nil {
			return "", err
		}
		maintenance.mu.Lock()
		defer maintenance.mu.Unlock()
		m := maintenance.manager
		if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
			return "", err
		}
		digest, err := m.legacyTokenInventoryDigestTx(ctx, tx)
		if err != nil {
			return "", err
		}
		if !seal {
			return digest, nil
		}
		if len(expectedDigest) != sha256.Size*2 || !validLowerHex(expectedDigest, sha256.Size*2) || digest != expectedDigest {
			return "", ErrInvalidInput
		}
		if err := ensureNoP1RowsTx(ctx, tx); err != nil {
			return "", err
		}
		now := m.now()
		if now.IsZero() {
			return "", ErrInvalidInput
		}
		record := auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: p1AuthorityRequestID, Source: SourceCLI}}
		if err := m.appendDefaultP1AuthorityTx(ctx, tx, now, digest, record); err != nil {
			return "", err
		}
		if err := m.verifyP1AuthorityRowsTx(ctx, tx); err != nil {
			return "", err
		}
		return digest, nil
	}
}
