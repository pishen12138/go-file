package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"net"
	"strconv"
)

const httpListenerBindRequestID = "operator-http-listener-bind"

type httpListenerProjection struct {
	ContractVersion   int64
	OperatorBinding   []byte
	DesiredState      HTTPListenerDesiredState
	StateVersion      int64
	ProjectionBinding []byte
	UpdatedAt         int64
}

type httpListenerAuditState struct {
	ContractVersion int64
	OperatorBinding string
	DesiredState    HTTPListenerDesiredState
	StateVersion    int64
	UpdatedAt       int64
	Binding         string
}

func configuredHTTPListenerBinding(key HMACKey, config *HTTPListenerOperatorConfig) ([]byte, error) {
	if config == nil {
		return nil, nil
	}
	if config.Network != "tcp" || !canonicalHTTPListenAuthority(config.Address) {
		return nil, ErrInvalidOptions
	}
	return keyedHMAC(key, "operator-http-listener-v1", []byte(config.Network), []byte(config.Address)), nil
}

func canonicalHTTPListenAuthority(address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.String() != host {
		return false
	}
	portNumber, err := strconv.Atoi(port)
	return err == nil && portNumber > 0 && portNumber <= 65535 && strconv.Itoa(portNumber) == port && net.JoinHostPort(host, port) == address
}

func (m *Manager) httpListenerProjectionBinding(projection httpListenerProjection) []byte {
	return keyedHMAC(m.keys.Audit, "http-listener-control-v1",
		encodeInt64(projection.ContractVersion), projection.OperatorBinding, []byte(projection.DesiredState),
		encodeInt64(projection.StateVersion), encodeInt64(projection.UpdatedAt))
}

func validHTTPListenerProjection(projection httpListenerProjection) bool {
	return projection.ContractVersion == HTTPListenerContractVersion && len(projection.OperatorBinding) == sha256.Size &&
		(projection.DesiredState == HTTPListenerEnabled || projection.DesiredState == HTTPListenerDisabled) &&
		projection.StateVersion > 0 && len(projection.ProjectionBinding) == sha256.Size && projection.UpdatedAt > 0
}

func (m *Manager) readHTTPListenerProjection(ctx context.Context, query rowQueryer) (httpListenerProjection, error) {
	var projection httpListenerProjection
	err := query.QueryRowContext(ctx, `SELECT contract_version, operator_binding, desired_state, state_version, projection_binding, updated_at FROM m1_http_listener_control WHERE id = 1`).
		Scan(&projection.ContractVersion, &projection.OperatorBinding, &projection.DesiredState, &projection.StateVersion, &projection.ProjectionBinding, &projection.UpdatedAt)
	if err == sql.ErrNoRows {
		return httpListenerProjection{}, ErrNotFound
	}
	if err != nil {
		return httpListenerProjection{}, ErrAuditIntegrity
	}
	if !validHTTPListenerProjection(projection) || subtle.ConstantTimeCompare(m.httpListenerProjectionBinding(projection), projection.ProjectionBinding) != 1 {
		return httpListenerProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func (m *Manager) newHTTPListenerProjection(state HTTPListenerDesiredState, version, updatedAt int64) (httpListenerProjection, error) {
	if len(m.operatorHTTPListenerBinding) != sha256.Size {
		return httpListenerProjection{}, ErrNotFound
	}
	projection := httpListenerProjection{
		ContractVersion: HTTPListenerContractVersion,
		OperatorBinding: append([]byte(nil), m.operatorHTTPListenerBinding...),
		DesiredState:    state, StateVersion: version, UpdatedAt: updatedAt,
	}
	projection.ProjectionBinding = m.httpListenerProjectionBinding(projection)
	if !validHTTPListenerProjection(projection) {
		return httpListenerProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func (m *Manager) insertHTTPListenerProjectionTx(ctx context.Context, tx *sql.Tx, projection httpListenerProjection) error {
	if !validHTTPListenerProjection(projection) || subtle.ConstantTimeCompare(m.httpListenerProjectionBinding(projection), projection.ProjectionBinding) != 1 {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_http_listener_control (id, contract_version, operator_binding, desired_state, state_version, projection_binding, updated_at) VALUES (1, ?, ?, ?, ?, ?, ?)`,
		projection.ContractVersion, projection.OperatorBinding, projection.DesiredState, projection.StateVersion, projection.ProjectionBinding, projection.UpdatedAt)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) httpListenerState(projection httpListenerProjection) HTTPListenerState {
	return HTTPListenerState{
		ContractVersion: projection.ContractVersion,
		OperatorBinding: hex.EncodeToString(projection.OperatorBinding),
		DesiredState:    projection.DesiredState,
		StateVersion:    projection.StateVersion,
		UpdatedAt:       fromMicros(projection.UpdatedAt),
	}
}

func (m *Manager) httpListenerAuditState(projection httpListenerProjection) map[string]interface{} {
	return map[string]interface{}{
		"binding":          hex.EncodeToString(projection.ProjectionBinding),
		"contract_version": projection.ContractVersion,
		"desired_state":    string(projection.DesiredState),
		"operator_binding": hex.EncodeToString(projection.OperatorBinding),
		"state_version":    projection.StateVersion,
		"updated_at":       projection.UpdatedAt,
	}
}

func readHTTPListenerAuditState(value map[string]interface{}, risk bool) (httpListenerAuditState, string, bool) {
	state := httpListenerAuditState{}
	var contractOK, operatorOK, desiredOK, versionOK, updatedOK, bindingOK bool
	state.ContractVersion, contractOK = auditIntegerField(value, "contract_version")
	state.OperatorBinding, operatorOK = auditStringField(value, "operator_binding")
	desired, desiredOK := auditStringField(value, "desired_state")
	state.DesiredState = HTTPListenerDesiredState(desired)
	state.StateVersion, versionOK = auditIntegerField(value, "state_version")
	state.UpdatedAt, updatedOK = auditIntegerField(value, "updated_at")
	state.Binding, bindingOK = auditStringField(value, "binding")
	fields := []string{"binding", "contract_version", "desired_state", "operator_binding", "state_version", "updated_at"}
	riskAcknowledgement := ""
	riskOK := !risk
	if risk {
		fields = append(fields, "risk_acknowledgement")
		riskAcknowledgement, riskOK = auditStringField(value, "risk_acknowledgement")
	}
	valid := auditExactFields(value, fields...) && contractOK && state.ContractVersion == HTTPListenerContractVersion &&
		operatorOK && validLowerHex(state.OperatorBinding, sha256.Size*2) && desiredOK &&
		(state.DesiredState == HTTPListenerEnabled || state.DesiredState == HTTPListenerDisabled) && versionOK && state.StateVersion > 0 &&
		updatedOK && state.UpdatedAt > 0 && bindingOK && validLowerHex(state.Binding, sha256.Size*2) && riskOK
	return state, riskAcknowledgement, valid
}

func sameHTTPListenerAuditState(left, right httpListenerAuditState) bool {
	return left.ContractVersion == right.ContractVersion && left.DesiredState == right.DesiredState &&
		left.StateVersion == right.StateVersion && left.UpdatedAt == right.UpdatedAt &&
		subtle.ConstantTimeCompare([]byte(left.OperatorBinding), []byte(right.OperatorBinding)) == 1 &&
		subtle.ConstantTimeCompare([]byte(left.Binding), []byte(right.Binding)) == 1
}

func (m *Manager) validBoundHTTPListenerAuditState(state httpListenerAuditState) bool {
	operatorBinding, err := hex.DecodeString(state.OperatorBinding)
	if err != nil || len(operatorBinding) != sha256.Size {
		return false
	}
	projection := httpListenerProjection{
		ContractVersion: state.ContractVersion, OperatorBinding: operatorBinding, DesiredState: state.DesiredState,
		StateVersion: state.StateVersion, UpdatedAt: state.UpdatedAt,
	}
	expected := hex.EncodeToString(m.httpListenerProjectionBinding(projection))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(state.Binding)) == 1
}

func (m *Manager) verifyHTTPListenerControlProjectionTx(ctx context.Context, tx *sql.Tx) error {
	applied, err := m.httpListenerControlSchemaApplied(ctx, tx)
	if err != nil {
		return err
	}
	if !applied {
		var events int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action IN ('listener.http.bind', 'listener.http.enable', 'listener.http.disable', 'listener.http.restore_disable')`).Scan(&events); err != nil || events != 0 {
			return ErrAuditIntegrity
		}
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action IN ('listener.http.bind', 'listener.http.enable', 'listener.http.disable', 'listener.http.restore_disable') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	type transition struct {
		eventID  int64
		occurred int64
		record   auditRecord
	}
	var transitions []transition
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil || eventID <= 0 || occurred <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		transitions = append(transitions, transition{eventID: eventID, occurred: occurred, record: record})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	var durableRows int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_http_listener_control`).Scan(&durableRows); err != nil || durableRows < 0 || durableRows > 1 {
		return ErrAuditIntegrity
	}
	var current httpListenerAuditState
	bound := false
	for _, transition := range transitions {
		eventID, occurred, record := transition.eventID, transition.occurred, transition.record
		switch record.Event.Action {
		case "listener.http.bind":
			after, _, ok := readHTTPListenerAuditState(record.Event.After, false)
			if bound || !ok || !m.validBoundHTTPListenerAuditState(after) || after.DesiredState != HTTPListenerDisabled || after.StateVersion != 1 || after.UpdatedAt != occurred {
				return ErrAuditIntegrity
			}
			current, bound = after, true
		case "listener.http.enable", "listener.http.disable":
			before, _, beforeOK := readHTTPListenerAuditState(record.Event.Before, false)
			after, risk, afterOK := readHTTPListenerAuditState(record.Event.After, true)
			desired, acknowledgement := HTTPListenerEnabled, HTTPListenerEnableRiskConfirmation
			if record.Event.Action == "listener.http.disable" {
				desired, acknowledgement = HTTPListenerDisabled, HTTPListenerDisableRiskConfirmation
			}
			if !bound || !beforeOK || !afterOK || !sameHTTPListenerAuditState(current, before) || !m.validBoundHTTPListenerAuditState(after) ||
				after.DesiredState != desired || before.DesiredState == desired || after.StateVersion != before.StateVersion+1 ||
				after.UpdatedAt != occurred || after.UpdatedAt < before.UpdatedAt ||
				subtle.ConstantTimeCompare([]byte(after.OperatorBinding), []byte(before.OperatorBinding)) != 1 || risk != acknowledgement {
				return ErrAuditIntegrity
			}
			states, authorityErr := m.userAuthorityStatesBeforeTx(ctx, tx, eventID)
			if authorityErr != nil || record.ActorUserID == nil || !activeAuditAdministrator(states[*record.ActorUserID]) {
				return ErrAuditIntegrity
			}
			current = after
		case "listener.http.restore_disable":
			before, _, beforeOK := readHTTPListenerAuditState(record.Event.Before, false)
			after, _, afterOK := readHTTPListenerAuditState(record.Event.After, false)
			if !bound || !beforeOK || !afterOK || !sameHTTPListenerAuditState(current, before) || !m.validBoundHTTPListenerAuditState(after) ||
				before.DesiredState != HTTPListenerEnabled || after.DesiredState != HTTPListenerDisabled || after.StateVersion != before.StateVersion+1 ||
				after.UpdatedAt != occurred || after.UpdatedAt < before.UpdatedAt ||
				subtle.ConstantTimeCompare([]byte(after.OperatorBinding), []byte(before.OperatorBinding)) != 1 {
				return ErrAuditIntegrity
			}
			current = after
		default:
			return ErrAuditIntegrity
		}
	}
	projection, rowErr := m.readHTTPListenerProjection(ctx, tx)
	if !bound {
		if durableRows == 0 && rowErr == ErrNotFound {
			return nil
		}
		return ErrAuditIntegrity
	}
	if durableRows != 1 || rowErr != nil {
		return ErrAuditIntegrity
	}
	durable := m.httpListenerAuditState(projection)
	durableState, _, ok := readHTTPListenerAuditState(durable, false)
	if !ok || !sameHTTPListenerAuditState(current, durableState) {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) httpListenerControlSchemaApplied(ctx context.Context, query rowQueryer) (bool, error) {
	var ledgerRows, tableRows int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = 6 AND dirty = 0`).Scan(&ledgerRows); err != nil || ledgerRows < 0 || ledgerRows > 1 {
		return false, ErrAuditIntegrity
	}
	tableQuery := `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'm1_http_listener_control'`
	if m.dialect == "mysql" {
		tableQuery = `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'm1_http_listener_control'`
	}
	if err := query.QueryRowContext(ctx, tableQuery).Scan(&tableRows); err != nil || tableRows < 0 || tableRows > 1 || tableRows != ledgerRows {
		return false, ErrAuditIntegrity
	}
	return ledgerRows == 1, nil
}
