package authn

import (
	"context"
	"errors"
	"testing"
)

func TestResourcePatchPreservesCurrentMetadataAndOwnerScope(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 6, 14)
	admin := bootstrapAdmin(t, environment)
	other, password := addUser(t, environment, "patch-other", RoleUser)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, password, SourceWeb)
	ctx, manager := context.Background(), environment.manager
	root, err := manager.GetRootFolder(ctx, session.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	destination, err := manager.CreateFolder(ctx, session.Session.Actor, CreateFolderRequest{ParentFolderID: root.ID, Name: "destination", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	first, err := manager.CreateTag(ctx, session.Session.Actor, CreateTagRequest{Name: "first", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	second, err := manager.CreateTag(ctx, session.Session.Actor, CreateTagRequest{Name: "second", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := manager.CreateTag(ctx, otherSession.Session.Actor, CreateTagRequest{Name: "foreign", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	foreignRoot, err := manager.GetRootFolder(ctx, otherSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	upload := uploadAuditedResource(t, environment, service, session.Session.Actor, "original.txt")
	_, err = manager.ReplaceResourceV2(ctx, session.Session.Actor, ReplaceResourceV2Request{ResourceID: upload.ID, FolderID: root.ID, Name: "current.txt", Title: "current title", Description: "current description", TagIDs: []int64{first.ID}, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	patch := func(action string, folder int64, tags []int64) ResourceV2 {
		t.Helper()
		value, err := manager.PatchResourceV2(ctx, session.Session.Actor, PatchResourceV2Request{ResourceID: upload.ID, Action: action, FolderID: folder, TagIDs: tags, Audit: requestAudit(SourceWeb)})
		if err != nil || value.Name != "current.txt" || value.Title != "current title" || value.Description != "current description" {
			t.Fatalf("patch: %+v %v", value, err)
		}
		return value
	}
	if value := patch("move", destination.ID, nil); value.FolderID != destination.ID || len(value.Tags) != 1 {
		t.Fatal(value)
	}
	if value := patch("add_tags", 0, []int64{second.ID}); len(value.Tags) != 2 || value.FolderID != destination.ID {
		t.Fatal(value)
	}
	audits := auditEventCount(t, environment.db)
	patch("add_tags", 0, []int64{second.ID})
	if auditEventCount(t, environment.db) != audits {
		t.Fatal("no-change patch wrote an audit")
	}
	if value := patch("remove_tags", 0, []int64{first.ID}); len(value.Tags) != 1 || value.Tags[0].ID != second.ID {
		t.Fatal(value)
	}
	foreignUpload := uploadAuditedResource(t, environment, service, otherSession.Session.Actor, "foreign.txt")
	for _, request := range []PatchResourceV2Request{
		{ResourceID: foreignUpload.ID, Action: "move", FolderID: root.ID},
		{ResourceID: upload.ID, Action: "move", FolderID: foreignRoot.ID},
		{ResourceID: upload.ID, Action: "add_tags", TagIDs: []int64{foreign.ID}},
		{ResourceID: upload.ID, Action: "remove_tags", TagIDs: []int64{foreign.ID}},
	} {
		request.Audit = requestAudit(SourceWeb)
		if _, err := manager.PatchResourceV2(ctx, session.Session.Actor, request); !errors.Is(err, ErrNotFound) {
			t.Fatalf("foreign patch: %v", err)
		}
	}
	for _, request := range []PatchResourceV2Request{
		{ResourceID: upload.ID, Action: "move", FolderID: root.ID, TagIDs: []int64{}},
		{ResourceID: upload.ID, Action: "add_tags", TagIDs: []int64{second.ID, second.ID}},
		{ResourceID: upload.ID, Action: "remove_tags"},
		{ResourceID: upload.ID, Action: "replace", FolderID: root.ID},
	} {
		request.Audit = requestAudit(SourceWeb)
		if _, err := manager.PatchResourceV2(ctx, session.Session.Actor, request); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid patch: %v", err)
		}
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_patch_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'resource_v2.replace' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.PatchResourceV2(ctx, session.Session.Actor, PatchResourceV2Request{ResourceID: upload.ID, Action: "move", FolderID: root.ID, Audit: requestAudit(SourceWeb)}); err == nil {
		t.Fatal("audit failure accepted")
	}
	if _, err := environment.db.Exec(`DROP TRIGGER reject_patch_audit`); err != nil {
		t.Fatal(err)
	}
	if value, err := manager.GetResourceV2(ctx, session.Session.Actor, upload.ID); err != nil || value.FolderID != destination.ID {
		t.Fatalf("audit rollback: %+v %v", value, err)
	}
	if err := manager.DeleteResource(ctx, session.Session.Actor, upload.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.PatchResourceV2(ctx, session.Session.Actor, PatchResourceV2Request{ResourceID: upload.ID, Action: "move", FolderID: root.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("recycled patch: %v", err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatal(err)
	}
}
