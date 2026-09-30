package authn

import (
	"bytes"
	"database/sql"
	"testing"
)

func TestResourceV2LifecycleOverlayPreservesMetadata(t *testing.T) {
	createdAt := int64(10)
	manager := &Manager{keys: KeySet{Audit: HMACKey{Material: bytes.Repeat([]byte{1}, 32)}}}
	projection := resourceV2Projection{ID: 3, OwnerID: 7, FolderID: 4, BlobID: 3, Name: "file.txt", Kind: "file", CreatedAt: createdAt, UpdatedAt: createdAt, SizeBytes: 1, SHA256: bytes.Repeat([]byte{2}, 32), State: "active"}
	state := resourceV2MutationAuditState{
		binding:         manager.resourceV2Binding(projection),
		metadataBinding: manager.resourceV2MetadataBinding(projection),
		state:           "active", createdAt: createdAt, ownerID: 7, updatedAt: createdAt,
	}
	projection.Title, projection.Description = "title", "description"
	state.binding = manager.resourceV2Binding(projection)
	state.metadataBinding = manager.resourceV2MetadataBinding(projection)
	deleteRecord := auditRecord{ActorUserID: int64ptr(7), AuthMethod: AuthMethodSession, Event: auditEvent{
		TargetType: "resource", Result: "success", Reason: "resource_deleted", Action: "resource.delete",
		Before: map[string]interface{}{"binding": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "binding_version": int64(resourceBindingVersion), "status": ResourceStatusActive},
	}}
	deleted := projection
	deleted.State, deleted.RecycledAt, deleted.UpdatedAt = "recycled", sql.NullInt64{Int64: 20, Valid: true}, 20
	deleteRecord.Event.After = map[string]interface{}{"binding": "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", "binding_version": int64(resourceBindingVersion), "status": ResourceStatusDeleted}
	state, ok := manager.resourceV2LifecycleOverlay(state, deleteRecord, 20, projection)
	if !ok || state.state != "recycled" || state.recycledAt == nil || *state.recycledAt != 20 || state.updatedAt != 20 || state.binding != manager.resourceV2Binding(deleted) {
		t.Fatalf("delete overlay = %+v, ok=%v", state, ok)
	}
	restoreRecord := auditRecord{ActorUserID: int64ptr(7), AuthMethod: AuthMethodSession, Event: auditEvent{
		TargetType: "resource", Result: "success", Reason: "resource_restored", Action: "resource.restore",
		Before: map[string]interface{}{"binding": "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", "binding_version": int64(resourceBindingVersion), "status": ResourceStatusDeleted},
	}}
	restored := projection
	restored.UpdatedAt = 30
	restoreRecord.Event.After = map[string]interface{}{"binding": "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd", "binding_version": int64(resourceBindingVersion), "status": ResourceStatusActive}
	state, ok = manager.resourceV2LifecycleOverlay(state, restoreRecord, 30, projection)
	if !ok || state.state != "active" || state.recycledAt != nil || state.updatedAt != 30 || state.ownerID != 7 || state.createdAt != createdAt || state.metadataBinding != manager.resourceV2MetadataBinding(projection) || state.binding != manager.resourceV2Binding(restored) {
		t.Fatalf("restore overlay = %+v, ok=%v", state, ok)
	}
}

func int64ptr(value int64) *int64 { return &value }
