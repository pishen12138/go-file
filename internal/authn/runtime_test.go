package authn

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRegisterRuntimeCreatesAndReleasesDurableFence(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 2, 10)
	bootstrapAdmin(t, environment)
	ctx := context.Background()

	first, err := environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatalf("RegisterRuntime() error = %v", err)
	}
	if !first.Healthy() || !validOpaqueID(first.InstanceID()) || first.FencingToken() <= 0 {
		t.Fatalf("runtime lease = id=%q fence=%d healthy=%v", first.InstanceID(), first.FencingToken(), first.Healthy())
	}
	var state string
	var marker sql.NullInt64
	if err := environment.db.QueryRow(`SELECT state, current_marker FROM m6_runtime_instances WHERE instance_id = ? AND fencing_token = ?`, first.InstanceID(), first.FencingToken()).Scan(&state, &marker); err != nil {
		t.Fatal(err)
	}
	if state != "active" || !marker.Valid || marker.Int64 != 1 {
		t.Fatalf("durable runtime state = %q/%v", state, marker)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("RuntimeLease.Close() error = %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("second RuntimeLease.Close() error = %v", err)
	}
	if first.Healthy() {
		t.Fatal("closed runtime lease remained healthy")
	}
	select {
	case <-first.HealthLost():
	default:
		t.Fatal("closed runtime lease did not signal lost health")
	}
	if err := environment.db.QueryRow(`SELECT state FROM m6_runtime_instances WHERE instance_id = ? AND fencing_token = ?`, first.InstanceID(), first.FencingToken()).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "released" {
		t.Fatalf("released runtime state = %q", state)
	}
}

func TestRegisterRuntimeFencesReleasedAndActivePredecessors(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 2, 10)
	bootstrapAdmin(t, environment)
	ctx := context.Background()

	first, err := environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatalf("RegisterRuntime() after release error = %v", err)
	}
	if second.FencingToken() <= first.FencingToken() {
		t.Fatalf("fencing token did not increase: first=%d second=%d", first.FencingToken(), second.FencingToken())
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}

	now := environment.clock.Now().UnixMicro()
	predecessorID := strings.Repeat("P", 43)
	if _, err := environment.db.Exec(`INSERT INTO m6_runtime_instances (instance_id, current_marker, state, started_at, heartbeat_at, lease_expires_at, stopped_at, updated_at) VALUES (?, 1, 'active', ?, ?, ?, NULL, ?)`, predecessorID, now, now, now+int64(time.Minute/time.Microsecond), now); err != nil {
		t.Fatal(err)
	}
	third, err := environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatalf("RegisterRuntime() takeover error = %v", err)
	}
	defer third.Close()
	var predecessorState string
	var predecessorMarker sql.NullInt64
	if err := environment.db.QueryRow(`SELECT state, current_marker FROM m6_runtime_instances WHERE instance_id = ?`, predecessorID).Scan(&predecessorState, &predecessorMarker); err != nil {
		t.Fatal(err)
	}
	if predecessorState != "expired" || predecessorMarker.Valid {
		t.Fatalf("predecessor state = %q/%v, want expired/NULL", predecessorState, predecessorMarker)
	}
}

func TestRegisterRuntimeAllowsFreshStartWithoutCurrentRuntime(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 2, 10)
	bootstrapAdmin(t, environment)
	lease, err := environment.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatalf("RegisterRuntime() error = %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterRuntimeRetriesDurableInstanceIDCollision(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 2, 10)
	bootstrapAdmin(t, environment)
	firstRaw := bytes.Repeat([]byte{0x41}, shareV2TokenSize)
	secondRaw := bytes.Repeat([]byte{0x42}, shareV2TokenSize)
	environment.manager.random = bytes.NewReader(append(append([]byte(nil), firstRaw...), secondRaw...))
	now := environment.clock.Now().UnixMicro()
	if _, err := environment.db.Exec(`INSERT INTO m6_runtime_instances (instance_id, current_marker, state, started_at, heartbeat_at, lease_expires_at, stopped_at, updated_at) VALUES (?, NULL, 'released', ?, ?, ?, ?, ?)`, encodeOpaqueID(firstRaw), now, now, now+int64(time.Minute/time.Microsecond), now, now); err != nil {
		t.Fatal(err)
	}
	lease, err := environment.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatalf("RegisterRuntime() collision retry error = %v", err)
	}
	defer lease.Close()
	if lease.InstanceID() != encodeOpaqueID(secondRaw) {
		t.Fatalf("runtime instance ID = %q, want second candidate", lease.InstanceID())
	}
}

func TestRegisterRuntimeRejectsRequestedDurableInstanceIDCollision(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 2, 10)
	bootstrapAdmin(t, environment)
	instanceID := strings.Repeat("R", shareV2IDLength)
	now := environment.clock.Now().UnixMicro()
	if _, err := environment.db.Exec(`INSERT INTO m6_runtime_instances (instance_id, current_marker, state, started_at, heartbeat_at, lease_expires_at, stopped_at, updated_at) VALUES (?, NULL, 'released', ?, ?, ?, ?, ?)`, instanceID, now, now, now+int64(time.Minute/time.Microsecond), now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.registerRuntime(context.Background(), instanceID, time.Minute); !errors.Is(err, ErrConflict) {
		t.Fatalf("registerRuntime(colliding requested ID) error = %v, want ErrConflict", err)
	}
}

func TestRuntimeHeartbeatExtendsLiveLease(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 2, 10)
	bootstrapAdmin(t, environment)
	lease, err := environment.manager.registerRuntime(context.Background(), "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()

	var oldHeartbeat, oldExpiry int64
	if err := environment.db.QueryRow(`SELECT heartbeat_at, lease_expires_at FROM m6_runtime_instances WHERE fencing_token = ?`, lease.FencingToken()).Scan(&oldHeartbeat, &oldExpiry); err != nil {
		t.Fatal(err)
	}
	now := time.UnixMicro(oldHeartbeat).Add(10 * time.Second)
	environment.clock.Set(now)
	if err := environment.manager.heartbeatRuntime(context.Background(), lease); err != nil {
		t.Fatalf("heartbeatRuntime() error = %v", err)
	}
	var heartbeat, expiry int64
	if err := environment.db.QueryRow(`SELECT heartbeat_at, lease_expires_at FROM m6_runtime_instances WHERE fencing_token = ?`, lease.FencingToken()).Scan(&heartbeat, &expiry); err != nil {
		t.Fatal(err)
	}
	if heartbeat != now.UnixMicro() || expiry != now.Add(time.Minute).UnixMicro() || expiry <= oldExpiry {
		t.Fatalf("heartbeat/expiry = %d/%d, want %d/%d (old expiry %d)", heartbeat, expiry, now.UnixMicro(), now.Add(time.Minute).UnixMicro(), oldExpiry)
	}
}

func TestRuntimeHeartbeatCannotReviveExpiredLease(t *testing.T) {
	for _, test := range []struct {
		name   string
		offset time.Duration
	}{
		{name: "expiry boundary", offset: 0},
		{name: "past expiry", offset: time.Microsecond},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 2, 10)
			bootstrapAdmin(t, environment)
			lease, err := environment.manager.registerRuntime(context.Background(), "", time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			var heartbeat, expiry int64
			if err := environment.db.QueryRow(`SELECT heartbeat_at, lease_expires_at FROM m6_runtime_instances WHERE fencing_token = ?`, lease.FencingToken()).Scan(&heartbeat, &expiry); err != nil {
				t.Fatal(err)
			}
			environment.clock.Set(time.UnixMicro(expiry).Add(test.offset))
			if err := environment.manager.heartbeatRuntime(context.Background(), lease); !errors.Is(err, ErrServiceUnavailable) {
				t.Fatalf("heartbeatRuntime() error = %v, want ErrServiceUnavailable", err)
			}
			var gotHeartbeat, gotExpiry int64
			if err := environment.db.QueryRow(`SELECT heartbeat_at, lease_expires_at FROM m6_runtime_instances WHERE fencing_token = ?`, lease.FencingToken()).Scan(&gotHeartbeat, &gotExpiry); err != nil {
				t.Fatal(err)
			}
			if gotHeartbeat != heartbeat || gotExpiry != expiry {
				t.Fatalf("expired lease changed from %d/%d to %d/%d", heartbeat, expiry, gotHeartbeat, gotExpiry)
			}
			if err := lease.Close(); !errors.Is(err, ErrServiceUnavailable) {
				t.Fatalf("RuntimeLease.Close() error = %v, want ErrServiceUnavailable", err)
			}
		})
	}
}

func TestReleaseRuntimeRejectsExpiredLeaseWithoutMarkingReleased(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 2, 10)
	bootstrapAdmin(t, environment)
	lease, err := environment.manager.registerRuntime(context.Background(), "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var expiry int64
	if err := environment.db.QueryRow(`SELECT lease_expires_at FROM m6_runtime_instances WHERE fencing_token = ?`, lease.FencingToken()).Scan(&expiry); err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(time.UnixMicro(expiry))
	if err := lease.Close(); !errors.Is(err, ErrServiceUnavailable) {
		t.Fatalf("RuntimeLease.Close() error = %v, want ErrServiceUnavailable", err)
	}
	var state string
	var marker, stopped sql.NullInt64
	if err := environment.db.QueryRow(`SELECT state, current_marker, stopped_at FROM m6_runtime_instances WHERE fencing_token = ?`, lease.FencingToken()).Scan(&state, &marker, &stopped); err != nil {
		t.Fatal(err)
	}
	if state != "active" || !marker.Valid || marker.Int64 != 1 || stopped.Valid {
		t.Fatalf("expired release changed runtime to state=%q marker=%v stopped=%v", state, marker, stopped)
	}
}

func TestRegisterRuntimeTakeoverReconcilesPredecessorAttempts(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	predecessor, err := fixture.environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	maximum := int64(2)
	created, err := fixture.environment.manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := fixture.environment.manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil {
		t.Fatal(err)
	}
	writeIntent, err := fixture.environment.manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.environment.manager.CommitShareV2Download(ctx, writeIntent); err != nil {
		t.Fatal(err)
	}
	assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 1, 1, 1, "write_intent")
	if err := predecessor.Close(); !errors.Is(err, ErrConflict) {
		t.Fatalf("predecessor Close() error = %v, want ErrConflict", err)
	}

	fixture.environment.clock.Set(fixture.environment.clock.Now().Add(time.Second))
	successorManager := secondManager(t, fixture.environment)
	successor, err := successorManager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatalf("RegisterRuntime(takeover) error = %v", err)
	}
	t.Cleanup(func() { _ = successor.Close() })
	if successor.FencingToken() <= predecessor.FencingToken() {
		t.Fatalf("successor fence %d is not greater than predecessor fence %d", successor.FencingToken(), predecessor.FencingToken())
	}

	var predecessorState string
	var predecessorMarker sql.NullInt64
	if err := fixture.environment.db.QueryRow(`SELECT state, current_marker FROM m6_runtime_instances WHERE fencing_token = ?`, predecessor.FencingToken()).Scan(&predecessorState, &predecessorMarker); err != nil {
		t.Fatal(err)
	}
	if predecessorState != "expired" || predecessorMarker.Valid {
		t.Fatalf("predecessor state = %q/%v, want expired/NULL", predecessorState, predecessorMarker)
	}
	var current int64
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m6_runtime_instances WHERE instance_id = ? AND fencing_token = ? AND current_marker = 1 AND state = 'active'`, successor.InstanceID(), successor.FencingToken()).Scan(&current); err != nil || current != 1 {
		t.Fatalf("successor current rows = %d, %v; want 1", current, err)
	}
	var admittedState, writeIntentState string
	var admittedVersion, writeIntentVersion int64
	if err := fixture.environment.db.QueryRow(`SELECT state, state_version FROM m6_transfer_attempts WHERE id = ?`, admitted.AttemptID).Scan(&admittedState, &admittedVersion); err != nil {
		t.Fatal(err)
	}
	if err := fixture.environment.db.QueryRow(`SELECT state, state_version FROM m6_transfer_attempts WHERE id = ?`, writeIntent.AttemptID).Scan(&writeIntentState, &writeIntentVersion); err != nil {
		t.Fatal(err)
	}
	if admittedState != "released_prewrite" || admittedVersion != 2 || writeIntentState != "unknown" || writeIntentVersion != 3 {
		t.Fatalf("reconciled attempts = %s/v%d and %s/v%d", admittedState, admittedVersion, writeIntentState, writeIntentVersion)
	}
	var reserved, consumed, policyVersion, downloads, events, open int64
	if err := fixture.environment.db.QueryRow(`SELECT reserved_downloads, consumed_downloads, version FROM m6_share_download_policies WHERE share_id = ?`, created.Metadata.ID).Scan(&reserved, &consumed, &policyVersion); err != nil {
		t.Fatal(err)
	}
	if err := fixture.environment.db.QueryRow(`SELECT download_count FROM m6_share_counters WHERE share_id = ?`, created.Metadata.ID).Scan(&downloads); err != nil {
		t.Fatal(err)
	}
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m6_share_access_events WHERE share_id = ? AND kind = 'download'`, created.Metadata.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m6_transfer_attempts WHERE runtime_fencing_token = ? AND state IN ('admitted', 'write_intent')`, predecessor.FencingToken()).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if reserved != 0 || consumed != 1 || policyVersion != 5 || downloads != 1 || events != 1 || open != 0 {
		t.Fatalf("takeover ledger = reserved:%d consumed:%d version:%d downloads:%d events:%d open:%d", reserved, consumed, policyVersion, downloads, events, open)
	}
	tx, err := fixture.environment.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	if err := successorManager.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		t.Fatalf("post-takeover durable verification error = %v", err)
	}
}

func TestRegisterRuntimeFailsClosedWithoutCurrentButWithUnclosedAttempt(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	predecessor, err := fixture.environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	maximum := int64(1)
	created, err := fixture.environment.manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.environment.manager.AdmitShareV2Download(ctx, created.Token, 0); err != nil {
		t.Fatal(err)
	}
	if err := predecessor.Close(); !errors.Is(err, ErrConflict) {
		t.Fatalf("predecessor Close() error = %v, want ErrConflict", err)
	}
	successorManager := secondManager(t, fixture.environment)
	now := fixture.environment.clock.Now().UnixMicro()
	if _, err := fixture.environment.db.Exec(`UPDATE m6_runtime_instances SET current_marker = NULL, state = 'expired', stopped_at = ?, updated_at = ? WHERE fencing_token = ?`, now, now, predecessor.FencingToken()); err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m6_runtime_instances`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := successorManager.RegisterRuntime(ctx); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("RegisterRuntime() error = %v, want ErrAuditIntegrity", err)
	}
	var after, current int64
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*), COUNT(current_marker) FROM m6_runtime_instances`).Scan(&after, &current); err != nil {
		t.Fatal(err)
	}
	if after != before || current != 0 {
		t.Fatalf("failed registration changed runtimes: rows %d -> %d, current=%d", before, after, current)
	}
}

func TestRegisterRuntimeTakeoverReconcilesTrafficReservations(t *testing.T) {
	fixture := newShareV2TrafficTestFixture(t)
	ctx := context.Background()
	predecessor, err := fixture.environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	maximum := int64(2)
	created, err := fixture.environment.manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	var groupID int64
	if err := fixture.environment.db.QueryRow(`SELECT group_id FROM m3_user_group_memberships WHERE user_id = ?`, fixture.owner.ID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	group, err := fixture.environment.manager.GetGroup(ctx, fixture.adminSession.Session.Actor, groupID)
	if err != nil {
		t.Fatal(err)
	}
	group.NumericLimits.MonthlyEgressBytes = 2 * fixture.resource.Size
	if _, err := fixture.environment.manager.ReplaceGroup(ctx, fixture.adminSession.Session.Actor, ReplaceGroupRequest{
		GroupID: group.ID, ExpectedPolicyVersion: group.PolicyVersion, Name: group.Name, Status: group.Status,
		Capabilities: group.Capabilities, NumericLimits: group.NumericLimits, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	admitted, err := fixture.environment.manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil {
		t.Fatal(err)
	}
	writeIntent, err := fixture.environment.manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.environment.manager.CommitShareV2Download(ctx, writeIntent); err != nil {
		t.Fatal(err)
	}
	if err := predecessor.Close(); !errors.Is(err, ErrConflict) {
		t.Fatalf("predecessor Close() error = %v, want ErrConflict", err)
	}
	fixture.environment.clock.Set(fixture.environment.clock.Now().Add(time.Second))
	successorManager := secondManager(t, fixture.environment)
	successor, err := successorManager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = successor.Close() })
	assertShareV2TrafficLedger(t, fixture, admitted.AttemptID, "released_prewrite", "settled", fixture.resource.Size, 0, 0, fixture.resource.Size)
	assertShareV2TrafficLedger(t, fixture, writeIntent.AttemptID, "unknown", "unknown", fixture.resource.Size, 0, 0, fixture.resource.Size)

	if _, err := fixture.environment.db.Exec(`UPDATE traffic_attempts SET finalized_at = finalized_at + 1 WHERE id = ?`, writeIntent.AttemptID); err != nil {
		t.Fatal(err)
	}
	tx, err := fixture.environment.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	if err := successorManager.verifyShareV2DurableRowsTx(ctx, tx); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("verifyShareV2DurableRowsTx(tampered traffic identity) error = %v, want ErrAuditIntegrity", err)
	}
}
