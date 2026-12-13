package authn

import (
	"context"
	"database/sql"
	"math"
	"strconv"
	"time"
)

// rebindRestoredUsersTx rotates every snapshot password inside the same
// transaction as bearer revocation. Audit replay rejects unrecorded changes.
func (m *Manager) rebindRestoredUsersTx(ctx context.Context, tx *sql.Tx, now time.Time, username string, passwordValue, recoveryHash, blockedHash []byte) (int64, int64, error) {
	var recoveryID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM m1_users WHERE username = ? AND role = 'admin' AND status = 'active'`, username).Scan(&recoveryID); err != nil || recoveryID <= 0 {
		return 0, 0, ErrInvalidInput
	}
	p1, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	if p1 {
		policy, err := m.effectivePolicyTx(ctx, tx, recoveryID)
		if err != nil || !policy.Capabilities.CanLogin || policy.Group.Status != GroupStatusActive {
			return 0, 0, ErrInvalidInput
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m1_users ORDER BY CASE WHEN id = ? THEN 0 ELSE 1 END, id`, recoveryID)
	if err != nil {
		return 0, 0, ErrInternal
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return 0, 0, ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, 0, ErrInternal
	}
	if err := rows.Close(); err != nil || len(ids) == 0 || ids[0] != recoveryID {
		return 0, 0, ErrAuditIntegrity
	}
	for _, id := range ids {
		before, err := readUserAuthorityProjection(ctx, tx, id)
		if err != nil || before.AuthVersion == math.MaxInt64 || now.UnixMicro() < before.UpdatedAt {
			return 0, 0, ErrAuditIntegrity
		}
		// No snapshot account password may become the recovery password.
		verified, err := m.password.Verify(ctx, string(before.PasswordHash), passwordValue)
		if err != nil {
			return 0, 0, ErrAuditIntegrity
		}
		if verified.Valid {
			return 0, 0, ErrInvalidInput
		}
		hash, reset := blockedHash, "1"
		if id == recoveryID {
			hash, reset = recoveryHash, "0"
		}
		result, err := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, reset_required = ?, auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`, hash, reset, now.UnixMicro(), id, before.AuthVersion)
		if err != nil {
			return 0, 0, ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return 0, 0, ErrAuditIntegrity
		}
		after, err := readUserAuthorityProjection(ctx, tx, id)
		if err != nil {
			return 0, 0, err
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
			TargetType: "user", TargetID: strconv.FormatInt(id, 10), Action: "user.restore_rebind", Result: "success", Reason: "restored_password_invalidated",
			Before: m.userAuthorityAuditState(before), After: m.userAuthorityAuditState(after),
		}}); err != nil {
			return 0, 0, err
		}
	}
	return recoveryID, int64(len(ids)), nil
}
