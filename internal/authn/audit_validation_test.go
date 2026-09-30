package authn

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCanonicalAuditEventRejectsUnboundedOrAmbiguousPayloads(t *testing.T) {
	base := func(after map[string]interface{}) auditRecord {
		values := map[string]interface{}{
			"owner_id":   int64(1),
			"size":       int64(1),
			"sha256":     strings.Repeat("a", 64),
			"durability": "file_and_directory_synced",
		}
		for key, value := range after {
			values[key] = value
		}
		actorID := int64(1)
		return auditRecord{
			ActorUserID: &actorID,
			AuthMethod:  AuthMethodSession,
			Metadata:    AuditMetadata{RequestID: "audit-validation", Source: SourceWeb},
			Event: auditEvent{
				TargetType: "upload", TargetID: strings.Repeat("b", 64), Action: "upload.committed",
				Result: "success", Reason: "upload_committed", After: values,
			},
		}
	}

	deep := interface{}("leaf")
	for depth := 0; depth <= maxAuditValueDepth; depth++ {
		deep = map[string]interface{}{"node": deep}
	}
	many := make([]interface{}, maxAuditValueNodes)
	for index := range many {
		many[index] = index
	}
	large := map[string]interface{}{
		"first":  strings.Repeat("a", maxAuditStringBytes),
		"second": strings.Repeat("b", maxAuditStringBytes),
		"third":  strings.Repeat("c", maxAuditStringBytes),
		"fourth": strings.Repeat("d", maxAuditStringBytes),
	}

	tests := []struct {
		name  string
		after map[string]interface{}
	}{
		{name: "unicode confusable key", after: map[string]interface{}{"p\u0430ssword": "value"}},
		{name: "excessive depth", after: map[string]interface{}{"root": deep}},
		{name: "excessive nodes", after: map[string]interface{}{"items": many}},
		{name: "excessive serialized bytes", after: large},
		{name: "excessive number", after: map[string]interface{}{"count": json.Number(strings.Repeat("1", maxAuditStringBytes+1))}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), base(test.after))
			if !errors.Is(err, ErrInvalidAuditEvent) {
				t.Fatalf("canonicalAuditEvent() error = %v, want ErrInvalidAuditEvent", err)
			}
		})
	}
}

func TestCanonicalAuditEventAcceptsStableScopeReason(t *testing.T) {
	record := auditRecord{
		AuthMethod: AuthMethodAPIToken,
		Metadata:   AuditMetadata{RequestID: "scope-denial", Source: SourceAPI},
		Event: auditEvent{
			TargetType: "api_token", TargetID: strings.Repeat("c", 64), Action: "auth.denied",
			Result: "denied", Reason: "scope_rejected",
		},
	}
	if _, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), record); err != nil {
		t.Fatalf("canonicalAuditEvent() error = %v", err)
	}
}

func TestCanonicalAuditEventAcceptsPermanentDeleteRequest(t *testing.T) {
	actorID := int64(7)
	record := auditRecord{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: AuditMetadata{RequestID: "purge-request", Source: SourceWeb}, Event: auditEvent{
		TargetType: "resource", TargetID: "9", Action: "resource.purge_request", Result: "success", Reason: "permanent_delete_requested",
		Before: map[string]interface{}{"state": "recycled"}, After: map[string]interface{}{"state": "purge_pending"},
	}}
	if _, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), record); err != nil {
		t.Fatalf("canonicalAuditEvent(permanent delete request) = %v", err)
	}
}

func TestCanonicalAuditEventEnforcesActionSchema(t *testing.T) {
	actorID := int64(7)
	base := auditRecord{
		ActorUserID: &actorID,
		AuthMethod:  AuthMethodSession,
		Metadata:    AuditMetadata{RequestID: "audit-schema", Source: SourceWeb},
		Event: auditEvent{
			TargetType: "api_token", TargetID: "9", Action: "token.create", Result: "success", Reason: "api_token_created",
			After: map[string]interface{}{"auth_version": int64(3), "binding": strings.Repeat("a", 64), "created_at": int64(1), "expires_at": int64(2), "scopes": "upload", "user_id": actorID},
		},
	}
	if _, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), base); err != nil {
		t.Fatalf("canonicalAuditEvent(valid) error = %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*auditRecord)
	}{
		{name: "unknown action", mutate: func(record *auditRecord) { record.Event.Action = "token.note" }},
		{name: "wrong result", mutate: func(record *auditRecord) { record.Event.Result = "failure" }},
		{name: "wrong reason", mutate: func(record *auditRecord) { record.Event.Reason = "request_failed" }},
		{name: "wrong value type", mutate: func(record *auditRecord) { record.Event.After["auth_version"] = "3" }},
		{name: "extra note", mutate: func(record *auditRecord) { record.Event.After["note"] = "correct horse battery staple" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			record := base
			record.Event.After = map[string]interface{}{"auth_version": int64(3), "binding": strings.Repeat("a", 64), "created_at": int64(1), "expires_at": int64(2), "scopes": "upload", "user_id": actorID}
			test.mutate(&record)
			if _, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), record); !errors.Is(err, ErrInvalidAuditEvent) {
				t.Fatalf("canonicalAuditEvent() error = %v, want ErrInvalidAuditEvent", err)
			}
		})
	}
}
