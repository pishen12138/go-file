package authn

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/intake"
)

func TestP2ContentInputValidation(t *testing.T) {
	for _, test := range []struct {
		name  string
		check func(string) error
		good  string
		bad   []string
	}{
		{name: "folder", check: validateFolderName, good: "Projects", bad: []string{" Projects", "Projects ", "a/b", "a\\b", "line\nfeed", ""}},
		{name: "resource", check: validateResourceName, good: "report.txt", bad: []string{" report.txt", "report.txt ", "a/b", "a\\b", "line\nfeed", ""}},
		{name: "tag", check: validateTagName, good: "priority", bad: []string{" priority", "priority ", "line\nfeed", ""}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.check(test.good); err != nil {
				t.Fatalf("valid input error = %v", err)
			}
			for _, value := range test.bad {
				if err := test.check(value); !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("check(%q) error = %v, want ErrInvalidInput", value, err)
				}
			}
		})
	}
	if err := validateResourceName(strings.Repeat("a", 1025)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("oversized resource name error = %v, want ErrInvalidInput", err)
	}
	if err := validateContentInputText("title\x00", 0, 255, false); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("control character error = %v, want ErrInvalidInput", err)
	}
	if _, err := normalizeTagIDs([]int64{2, 1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("out-of-order tag IDs error = %v, want ErrInvalidInput", err)
	}
	if _, err := normalizeTagIDs([]int64{1, 1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("duplicate tag IDs error = %v, want ErrInvalidInput", err)
	}
	query, err := normalizeResourceV2Query(ResourceV2Query{})
	if err != nil || query.Limit != defaultResourceV2Page || query.State != "active" {
		t.Fatalf("normalizeResourceV2Query() = %+v, %v", query, err)
	}
	if _, err := normalizeResourceV2Query(ResourceV2Query{Query: " search "}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("whitespace query error = %v, want ErrInvalidInput", err)
	}
	if _, err := normalizeResourceV2Query(ResourceV2Query{State: "all"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("all state error = %v, want ErrInvalidInput", err)
	}
}

func TestP2ContentHappyPathAndBoundCursor(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ctx := context.Background()

	root, err := environment.manager.GetRootFolder(ctx, session.Session.Actor)
	if err != nil || root.OwnerUserID != admin.ID || root.ParentFolderID != nil || root.Name != "" {
		t.Fatalf("GetRootFolder() = %+v, %v", root, err)
	}
	projects, err := environment.manager.CreateFolder(ctx, session.Session.Actor, CreateFolderRequest{ParentFolderID: root.ID, Name: "Projects", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatalf("CreateFolder(Projects) error = %v", err)
	}
	archive, err := environment.manager.CreateFolder(ctx, session.Session.Actor, CreateFolderRequest{ParentFolderID: projects.ID, Name: "Archive", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatalf("CreateFolder(Archive) error = %v", err)
	}
	archive, err = environment.manager.ReplaceFolder(ctx, session.Session.Actor, ReplaceFolderRequest{FolderID: archive.ID, ParentFolderID: root.ID, Name: "Filed", Audit: requestAudit(SourceWeb)})
	if err != nil || archive.ParentFolderID == nil || *archive.ParentFolderID != root.ID || archive.Name != "Filed" {
		t.Fatalf("ReplaceFolder() = %+v, %v", archive, err)
	}
	folders, err := environment.manager.ListFolders(ctx, session.Session.Actor, root.ID)
	if err != nil || len(folders.Folders) != 2 {
		t.Fatalf("ListFolders(root) = %+v, %v", folders, err)
	}

	blue, err := environment.manager.CreateTag(ctx, session.Session.Actor, CreateTagRequest{Name: "blue", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatalf("CreateTag(blue) error = %v", err)
	}
	important, err := environment.manager.CreateTag(ctx, session.Session.Actor, CreateTagRequest{Name: "priority", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatalf("CreateTag(priority) error = %v", err)
	}
	important, err = environment.manager.ReplaceTag(ctx, session.Session.Actor, ReplaceTagRequest{TagID: important.ID, Name: "important", Audit: requestAudit(SourceWeb)})
	if err != nil || important.Name != "important" {
		t.Fatalf("ReplaceTag() = %+v, %v", important, err)
	}

	service := newIntakeService(t, environment)
	first := uploadAuditedResource(t, environment, service, session.Session.Actor, "first.txt")
	second := uploadAuditedResource(t, environment, service, session.Session.Actor, "second.txt")
	for index, resource := range []Resource{first, second} {
		value, err := environment.manager.ReplaceResourceV2(ctx, session.Session.Actor, ReplaceResourceV2Request{
			ResourceID: resource.ID, FolderID: archive.ID, Name: resource.OriginalFilename, Title: "Workbench item",
			Description: "fully replaced metadata", TagIDs: []int64{blue.ID, important.ID}, Audit: requestAudit(SourceWeb),
		})
		if err != nil || value.FolderID != archive.ID || value.Title != "Workbench item" || len(value.Tags) != 2 {
			t.Fatalf("ReplaceResourceV2(%d) = %+v, %v", index, value, err)
		}
	}

	query := ResourceV2Query{FolderID: archive.ID, TagID: important.ID, Query: "Workbench", Limit: 1}
	page, err := environment.manager.ListResourcesV2(ctx, session.Session.Actor, query)
	if err != nil || len(page.Resources) != 1 || !page.HasMore || page.NextCursor == "" {
		t.Fatalf("ListResourcesV2(first) = %+v, %v", page, err)
	}
	query.Cursor = page.NextCursor
	next, err := environment.manager.ListResourcesV2(ctx, session.Session.Actor, query)
	if err != nil || len(next.Resources) != 1 || next.HasMore || next.Resources[0].ID == page.Resources[0].ID {
		t.Fatalf("ListResourcesV2(next) = %+v, %v", next, err)
	}
	query.Query = "different"
	if _, err := environment.manager.ListResourcesV2(ctx, session.Session.Actor, query); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ListResourcesV2(reused cursor) error = %v, want ErrInvalidInput", err)
	}
	replacement := byte('A')
	if page.NextCursor[len(page.NextCursor)-1] == replacement {
		replacement = 'B'
	}
	tampered := page.NextCursor[:len(page.NextCursor)-1] + string(replacement)
	if _, err := environment.manager.ListResourcesV2(ctx, session.Session.Actor, ResourceV2Query{Cursor: tampered, FolderID: archive.ID, TagID: important.ID, Query: "Workbench", Limit: 1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ListResourcesV2(tampered cursor) error = %v, want ErrInvalidInput", err)
	}

	if err := environment.manager.DeleteTag(ctx, session.Session.Actor, DeleteTagRequest{TagID: blue.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("DeleteTag() error = %v", err)
	}
	got, err := environment.manager.GetResourceV2(ctx, session.Session.Actor, first.ID)
	if err != nil || len(got.Tags) != 1 || got.Tags[0].ID != important.ID {
		t.Fatalf("GetResourceV2(after tag deletion) = %+v, %v", got, err)
	}
	if _, err := environment.manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestP2ContentOwnerCycleNameAndSessionOnlyRejections(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	admin := bootstrapAdmin(t, environment)
	other, otherPassword := addUser(t, environment, "p2-other", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)
	ctx := context.Background()
	adminRoot, err := environment.manager.GetRootFolder(ctx, adminSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	otherRoot, err := environment.manager.GetRootFolder(ctx, otherSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := environment.manager.CreateFolder(ctx, adminSession.Session.Actor, CreateFolderRequest{ParentFolderID: adminRoot.ID, Name: "parent", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	child, err := environment.manager.CreateFolder(ctx, adminSession.Session.Actor, CreateFolderRequest{ParentFolderID: parent.ID, Name: "child", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.ReplaceFolder(ctx, adminSession.Session.Actor, ReplaceFolderRequest{FolderID: parent.ID, ParentFolderID: child.ID, Name: parent.Name, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("ReplaceFolder(cycle) error = %v, want ErrConflict", err)
	}
	if _, err := environment.manager.ReplaceFolder(ctx, adminSession.Session.Actor, ReplaceFolderRequest{FolderID: adminRoot.ID, ParentFolderID: child.ID, Name: "root", Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("ReplaceFolder(root) error = %v, want ErrConflict", err)
	}
	if _, err := environment.manager.CreateFolder(ctx, adminSession.Session.Actor, CreateFolderRequest{ParentFolderID: parent.ID, Name: child.Name, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("CreateFolder(duplicate) error = %v, want ErrConflict", err)
	}
	if _, err := environment.manager.ReplaceFolder(ctx, adminSession.Session.Actor, ReplaceFolderRequest{FolderID: child.ID, ParentFolderID: otherRoot.ID, Name: child.Name, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ReplaceFolder(cross owner) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.GetFolder(ctx, adminSession.Session.Actor, otherRoot.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetFolder(admin cross owner) error = %v, want ErrNotFound", err)
	}
	otherTag, err := environment.manager.CreateTag(ctx, otherSession.Session.Actor, CreateTagRequest{Name: "other-tag", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, adminSession.Session.Actor, "owner.txt")
	if _, err := environment.manager.ReplaceResourceV2(ctx, adminSession.Session.Actor, ReplaceResourceV2Request{ResourceID: resource.ID, FolderID: parent.ID, Name: "owner.txt", TagIDs: []int64{otherTag.ID}, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ReplaceResourceV2(cross owner tag) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.GetResourceV2(ctx, otherSession.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetResourceV2(non-owner) error = %v, want ErrNotFound", err)
	}

	token, err := environment.manager.CreateTokenV2(ctx, adminSession.Session.Actor, CreateTokenV2Request{Name: "p2-bearer", Scopes: []TokenScope{TokenScopeUploadFile}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := environment.manager.AuthenticateTokenV2(ctx, token.Secret, requestAudit(SourceAPI), TokenScopeUploadFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.ListTags(ctx, principal.Actor); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("ListTags(Bearer) error = %v, want ErrUnauthenticated", err)
	}
}

func TestGetUploadedResourceV2Authority(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	owner := bootstrapAdmin(t, environment)
	other, otherPassword := addUser(t, environment, "upload-reader-other", RoleUser)
	ownerSession := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)
	ctx := context.Background()
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, ownerSession.Session.Actor, "authority.txt")

	got, err := environment.manager.GetUploadedResourceV2(ctx, ownerSession.Session.Actor, resource.ID)
	if err != nil || got.ID != resource.ID || got.OwnerUserID != owner.ID || got.State != "active" {
		t.Fatalf("GetUploadedResourceV2(Session owner) = %+v, %v", got, err)
	}
	if _, err := environment.manager.GetUploadedResourceV2(ctx, otherSession.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetUploadedResourceV2(foreign owner) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.GetUploadedResourceV2(ctx, Actor{}, resource.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("GetUploadedResourceV2(invalid actor) error = %v, want ErrUnauthenticated", err)
	}
	legacyActor := environment.manager.newActor(actorToken, 1, owner.ID, bytes.Repeat([]byte{1}, lookupLength), bytes.Repeat([]byte{2}, 32), requestAudit(SourceAPI))
	if _, err := environment.manager.GetUploadedResourceV2(ctx, legacyActor, resource.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("GetUploadedResourceV2(legacy token actor) error = %v, want ErrUnauthenticated", err)
	}

	token, err := environment.manager.CreateTokenV2(ctx, ownerSession.Session.Actor, CreateTokenV2Request{Name: "upload-reader", Scopes: []TokenScope{TokenScopeUploadFile}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := environment.manager.AuthenticateTokenV2(ctx, token.Secret, requestAudit(SourceAPI), TokenScopeUploadFile)
	if err != nil {
		t.Fatal(err)
	}
	got, err = environment.manager.GetUploadedResourceV2(ctx, principal.Actor, resource.ID)
	if err != nil || got.ID != resource.ID || got.OwnerUserID != owner.ID || got.State != "active" {
		t.Fatalf("GetUploadedResourceV2(TokenV2 owner) = %+v, %v", got, err)
	}
	if _, err := environment.manager.ListResourcesV2(ctx, principal.Actor, ResourceV2Query{}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("ListResourcesV2(TokenV2) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.GetResourceV2(ctx, principal.Actor, resource.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("GetResourceV2(TokenV2) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.ReplaceResourceV2(ctx, principal.Actor, ReplaceResourceV2Request{ResourceID: resource.ID, FolderID: got.FolderID, Name: got.Name, Audit: requestAudit(SourceAPI)}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("ReplaceResourceV2(TokenV2) error = %v, want ErrUnauthenticated", err)
	}

	imageToken, err := environment.manager.CreateTokenV2(ctx, ownerSession.Session.Actor, CreateTokenV2Request{Name: "image-reader", Scopes: []TokenScope{TokenScopeUploadImage}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	imagePrincipal, err := environment.manager.AuthenticateTokenV2(ctx, imageToken.Secret, requestAudit(SourceAPI), TokenScopeUploadImage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.GetUploadedResourceV2(ctx, imagePrincipal.Actor, resource.ID); !errors.Is(err, ErrInsufficientScope) {
		t.Fatalf("GetUploadedResourceV2(upload:image token) error = %v, want ErrInsufficientScope", err)
	}
	if err := environment.manager.RevokeTokenV2(ctx, ownerSession.Session.Actor, RevokeTokenV2Request{TokenID: token.Metadata.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.GetUploadedResourceV2(ctx, principal.Actor, resource.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("GetUploadedResourceV2(revoked TokenV2) error = %v, want ErrUnauthenticated", err)
	}
	if err := environment.manager.DeleteResource(ctx, ownerSession.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.GetUploadedResourceV2(ctx, ownerSession.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetUploadedResourceV2(recycled resource) error = %v, want ErrNotFound", err)
	}
}

func TestP2ContentProjectionTamperingFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*testing.T, testEnvironment, Folder, Tag, Resource)
	}{
		{name: "folder", mutate: func(t *testing.T, environment testEnvironment, folder Folder, _ Tag, _ Resource) {
			if _, err := environment.db.Exec(`UPDATE m4_folders SET name = 'tampered', active_name = 'tampered' WHERE id = ?`, folder.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "resource metadata", mutate: func(t *testing.T, environment testEnvironment, _ Folder, _ Tag, resource Resource) {
			if _, err := environment.db.Exec(`UPDATE m4_resources SET title = 'tampered' WHERE id = ?`, resource.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "tag", mutate: func(t *testing.T, environment testEnvironment, _ Folder, tag Tag, _ Resource) {
			if _, err := environment.db.Exec(`UPDATE m4_tags SET name = 'tampered' WHERE id = ?`, tag.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "resource tags", mutate: func(t *testing.T, environment testEnvironment, _ Folder, tag Tag, resource Resource) {
			if _, err := environment.db.Exec(`DELETE FROM m4_resource_tags WHERE resource_id = ? AND tag_id = ?`, resource.ID, tag.ID); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 3, 8)
			admin := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
			ctx := context.Background()
			root, err := environment.manager.GetRootFolder(ctx, session.Session.Actor)
			if err != nil {
				t.Fatal(err)
			}
			folder, err := environment.manager.CreateFolder(ctx, session.Session.Actor, CreateFolderRequest{ParentFolderID: root.ID, Name: "bound", Audit: requestAudit(SourceWeb)})
			if err != nil {
				t.Fatal(err)
			}
			tag, err := environment.manager.CreateTag(ctx, session.Session.Actor, CreateTagRequest{Name: "bound", Audit: requestAudit(SourceWeb)})
			if err != nil {
				t.Fatal(err)
			}
			resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "bound.txt")
			if _, err := environment.manager.ReplaceResourceV2(ctx, session.Session.Actor, ReplaceResourceV2Request{ResourceID: resource.ID, FolderID: folder.ID, Name: resource.OriginalFilename, Title: "bound", TagIDs: []int64{tag.ID}, Audit: requestAudit(SourceWeb)}); err != nil {
				t.Fatal(err)
			}
			test.mutate(t, environment, folder, tag, resource)
			if _, err := environment.manager.VerifyAuditChain(ctx); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain() error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestP2UploadMetadataAtomicCommitOwnershipAndAudit(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 6, 8)
	owner := bootstrapAdmin(t, environment)
	other, otherPassword := addUser(t, environment, "upload-other", RoleUser)
	ownerSession := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)
	ctx := context.Background()
	ownerRoot, err := environment.manager.GetRootFolder(ctx, ownerSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	otherRoot, err := environment.manager.GetRootFolder(ctx, otherSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := environment.manager.CreateFolder(ctx, ownerSession.Session.Actor, CreateFolderRequest{ParentFolderID: ownerRoot.ID, Name: "Reports", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	tag, err := environment.manager.CreateTag(ctx, ownerSession.Session.Actor, CreateTagRequest{Name: "quarterly", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	otherTag, err := environment.manager.CreateTag(ctx, otherSession.Session.Actor, CreateTagRequest{Name: "other", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	bound, err := environment.manager.BindActor(ctx, ownerSession.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	payload := []byte("atomic upload metadata")

	for _, test := range []struct {
		name     string
		metadata intake.Metadata
	}{
		{name: "wrong-owner folder", metadata: intake.Metadata{FolderID: otherRoot.ID}},
		{name: "wrong-owner tag", metadata: intake.Metadata{FolderID: folder.ID, TagIDs: []int64{otherTag.ID}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			size := int64(len(payload))
			_, err := service.Upload(ctx, intake.Request{Principal: bound, OriginalFilename: "rejected.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload), Metadata: test.metadata})
			if !errors.Is(err, ErrNotFound) {
				t.Fatalf("Upload() error = %v; want ErrNotFound", err)
			}
			var intakes int64
			if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_upload_intakes`).Scan(&intakes); err != nil || intakes != 0 {
				t.Fatalf("rejected metadata intake count = %d, %v; want zero", intakes, err)
			}
		})
	}

	size := int64(len(payload))
	metadata := intake.Metadata{FolderID: folder.ID, Title: "Quarterly report", Description: "Source archive", TagIDs: []int64{tag.ID}}
	result, err := service.Upload(ctx, intake.Request{Principal: bound, OriginalFilename: "report.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload), Metadata: metadata})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	resource, err := environment.manager.GetResourceV2(ctx, ownerSession.Session.Actor, result.ResourceID)
	if err != nil || resource.FolderID != folder.ID || resource.Title != metadata.Title || resource.Description != metadata.Description || len(resource.Tags) != 1 || resource.Tags[0].ID != tag.ID {
		t.Fatalf("GetResourceV2() = %+v, %v", resource, err)
	}
	var reservedAfter string
	if err := environment.db.QueryRow(`SELECT after_json FROM m1_audit_events WHERE action = 'upload.reserved' AND target_id = ?`, result.StorageKey).Scan(&reservedAfter); err != nil {
		t.Fatal(err)
	}
	wantReserved := `{"description":"Source archive","folder_id":` + strconv.FormatInt(folder.ID, 10) + `,"owner_id":` + strconv.FormatInt(owner.ID, 10) + `,"size":` + strconv.FormatInt(size, 10) + `,"storage_key":"` + result.StorageKey + `","tag_ids":[` + strconv.FormatInt(tag.ID, 10) + `],"title":"Quarterly report"}`
	if reservedAfter != wantReserved {
		t.Fatalf("upload.reserved after_json = %s; want %s", reservedAfter, wantReserved)
	}
	var initializeCount int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'resource_v2' AND target_id = ? AND action = 'resource_v2.initialize' AND result = 'success'`, strconv.FormatInt(result.ResourceID, 10)).Scan(&initializeCount); err != nil || initializeCount != 1 {
		t.Fatalf("resource_v2.initialize count = %d, %v; want one", initializeCount, err)
	}
	if _, err := environment.manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}

	t.Run("initialization audit rollback", func(t *testing.T) {
		if _, err := environment.db.Exec(`CREATE TRIGGER reject_p2_initialize BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'resource_v2.initialize' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
			t.Fatal(err)
		}
		defer environment.db.Exec(`DROP TRIGGER reject_p2_initialize`)
		key := strings.Repeat("a", 64)
		reservation := intake.Reservation{StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "rollback.txt", DeclaredMIME: "text/plain", ExpectedSize: 3, Metadata: metadata}
		store := environment.manager.IntakeStore()
		if err := store.Reserve(ctx, reservation, reservationAudit(reservation)); err != nil {
			t.Fatal(err)
		}
		if err := store.ExpectArtifact(ctx, reservation); err != nil {
			t.Fatal(err)
		}
		identity := strings.Repeat("c", 48)
		if err := store.BindArtifact(ctx, intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
			t.Fatal(err)
		}
		commit := intake.Result{StorageKey: key, ArtifactIdentity: identity, OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: reservation.OriginalFilename, MIME: reservation.DeclaredMIME, Size: 3, SHA256: strings.Repeat("b", 64), Durability: intake.DurabilityFileSyncedDirectoryUnsupported, Metadata: metadata}
		if _, err := store.CommitWithAudit(ctx, commit, intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Size: 3, SHA256: commit.SHA256}); !errors.Is(err, intake.ErrCommitAborted) {
			t.Fatalf("CommitWithAudit() error = %v; want ErrCommitAborted", err)
		}
		var status string
		var legacyCount, blobCount, contentCount, associationCount int64
		if err := environment.db.QueryRow(`SELECT status FROM m1_upload_intakes WHERE storage_key = ?`, key).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if err := environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m2_resources WHERE id = (SELECT id FROM m1_upload_intakes WHERE storage_key = ?)), (SELECT COUNT(*) FROM m4_blobs WHERE storage_key = ?), (SELECT COUNT(*) FROM m4_resources WHERE id = (SELECT id FROM m1_upload_intakes WHERE storage_key = ?)), (SELECT COUNT(*) FROM m4_resource_tags WHERE resource_id = (SELECT id FROM m1_upload_intakes WHERE storage_key = ?))`, key, key, key, key).Scan(&legacyCount, &blobCount, &contentCount, &associationCount); err != nil {
			t.Fatal(err)
		}
		if status != "reserved" || legacyCount != 0 || blobCount != 0 || contentCount != 0 || associationCount != 0 {
			t.Fatalf("rolled back state status=%q legacy=%d blobs=%d content=%d tags=%d", status, legacyCount, blobCount, contentCount, associationCount)
		}
	})

	canUploadWeb := false
	if _, err := environment.manager.ReplaceUserPolicyOverride(ctx, ownerSession.Session.Actor, ReplaceUserPolicyOverrideRequest{UserID: owner.ID, ExpectedPolicyVersion: 1, Capabilities: NullablePolicyCapabilities{CanUploadWeb: &canUploadWeb}, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	deniedKey := strings.Repeat("f", 64)
	denied := intake.Reservation{StorageKey: deniedKey, ArtifactID: intakeArtifactID(deniedKey), OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "denied.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
	if err := environment.manager.IntakeStore().Reserve(ctx, denied, reservationAudit(denied)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("Reserve(revoked can_upload_web) error = %v; want ErrPermissionDenied", err)
	}
	var deniedCount int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_upload_intakes WHERE storage_key = ?`, deniedKey).Scan(&deniedCount); err != nil || deniedCount != 0 {
		t.Fatalf("revoked can_upload_web intake count = %d, %v; want zero", deniedCount, err)
	}
}

func TestP2UploadActorV2RevalidationAndMetadataTamper(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 6, 8)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	ctx := context.Background()
	token, err := environment.manager.CreateTokenV2(ctx, session.Session.Actor, CreateTokenV2Request{Name: "uploader", Scopes: []TokenScope{TokenScopeUploadFile}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := environment.manager.AuthenticateTokenV2(ctx, token.Secret, requestAudit(SourceAPI), TokenScopeUploadFile)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := environment.manager.BindActor(ctx, principal.Actor, requestAudit(SourceAPI))
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("d", 64)
	reservation := intake.Reservation{StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "api.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
	store := environment.manager.IntakeStore()
	if err := store.Reserve(ctx, reservation, reservationAudit(reservation)); err != nil {
		t.Fatalf("Reserve(actorTokenV2) error = %v", err)
	}

	canUploadAPI := false
	if _, err := environment.manager.ReplaceUserPolicyOverride(ctx, session.Session.Actor, ReplaceUserPolicyOverrideRequest{UserID: owner.ID, ExpectedPolicyVersion: 1, Capabilities: NullablePolicyCapabilities{CanUploadAPI: &canUploadAPI}, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(ctx, reservation); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("ExpectArtifact(revoked can_upload_api) error = %v; want ErrPermissionDenied", err)
	}

	canUploadAPI = true
	if _, err := environment.manager.ReplaceUserPolicyOverride(ctx, session.Session.Actor, ReplaceUserPolicyOverrideRequest{UserID: owner.ID, ExpectedPolicyVersion: 2, Capabilities: NullablePolicyCapabilities{CanUploadAPI: &canUploadAPI}, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	tampered := reservation
	tampered.Metadata.Title = "changed"
	if err := store.ExpectArtifact(ctx, tampered); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("ExpectArtifact(changed metadata) error = %v; want ErrPermissionDenied", err)
	}
	if err := store.ExpectArtifact(ctx, reservation); err != nil {
		t.Fatalf("ExpectArtifact(restored authority) error = %v", err)
	}
	identity := strings.Repeat("e", 48)
	if err := store.BindArtifact(ctx, intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatal(err)
	}
	commit := intake.Result{StorageKey: key, ArtifactIdentity: identity, OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: reservation.OriginalFilename, MIME: reservation.DeclaredMIME, Size: 3, SHA256: strings.Repeat("a", 64), Durability: intake.DurabilityFileSyncedDirectoryUnsupported}
	canUploadAPI = false
	if _, err := environment.manager.ReplaceUserPolicyOverride(ctx, session.Session.Actor, ReplaceUserPolicyOverrideRequest{UserID: owner.ID, ExpectedPolicyVersion: 3, Capabilities: NullablePolicyCapabilities{CanUploadAPI: &canUploadAPI}, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CommitWithAudit(ctx, commit, intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Size: 3, SHA256: commit.SHA256}); !errors.Is(err, intake.ErrCommitAborted) {
		t.Fatalf("CommitWithAudit(revoked can_upload_api) error = %v; want ErrCommitAborted", err)
	}
	canUploadAPI = true
	if _, err := environment.manager.ReplaceUserPolicyOverride(ctx, session.Session.Actor, ReplaceUserPolicyOverrideRequest{UserID: owner.ID, ExpectedPolicyVersion: 4, Capabilities: NullablePolicyCapabilities{CanUploadAPI: &canUploadAPI}, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	resourceID, err := store.CommitWithAudit(ctx, commit, intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Size: 3, SHA256: commit.SHA256})
	if err != nil || resourceID <= 0 {
		t.Fatalf("CommitWithAudit(actorTokenV2) = %d, %v", resourceID, err)
	}
	var commitMethod, initializeMethod string
	if err := environment.db.QueryRow(`SELECT auth_method FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.committed'`, key).Scan(&commitMethod); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT auth_method FROM m1_audit_events WHERE target_type = 'resource_v2' AND target_id = ? AND action = 'resource_v2.initialize'`, strconv.FormatInt(resourceID, 10)).Scan(&initializeMethod); err != nil {
		t.Fatal(err)
	}
	if commitMethod != string(AuthMethodAPIToken) || initializeMethod != string(AuthMethodAPIToken) {
		t.Fatalf("Bearer audit methods commit=%q initialize=%q; want API token", commitMethod, initializeMethod)
	}
	if _, err := environment.manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain(Bearer commit) error = %v", err)
	}

	imageToken, err := environment.manager.CreateTokenV2(ctx, session.Session.Actor, CreateTokenV2Request{Name: "image-only", Scopes: []TokenScope{TokenScopeUploadImage}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	imagePrincipal, err := environment.manager.AuthenticateTokenV2(ctx, imageToken.Secret, requestAudit(SourceAPI), TokenScopeUploadImage)
	if err != nil {
		t.Fatal(err)
	}
	imageBound, err := environment.manager.BindActor(ctx, imagePrincipal.Actor, requestAudit(SourceAPI))
	if err != nil {
		t.Fatal(err)
	}
	imageKey := strings.Repeat("f", 64)
	imageReservation := intake.Reservation{StorageKey: imageKey, ArtifactID: intakeArtifactID(imageKey), OwnerID: imageBound.OwnerID(), Principal: imageBound, OriginalFilename: "image.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
	if err := store.Reserve(ctx, imageReservation, reservationAudit(imageReservation)); !errors.Is(err, ErrInsufficientScope) {
		t.Fatalf("Reserve(upload:image token) error = %v; want ErrInsufficientScope", err)
	}

	var afterJSON string
	if err := environment.db.QueryRow(`SELECT after_json FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.reserved'`, key).Scan(&afterJSON); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET after_json = ? WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.reserved'`, strings.Replace(afterJSON, `"title":""`, `"title":"tampered"`, 1), key); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.LookupRecovery(ctx, key); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("LookupRecovery(tampered reservation metadata) error = %v; want ErrAuditIntegrity", err)
	}
}

func TestP2UploadActorPolicyRaceReturnsFileTooLarge(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	ctx := context.Background()
	bound, err := environment.manager.BindActor(ctx, session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("9", 64)
	reservation := intake.Reservation{
		StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "policy-race.txt", DeclaredMIME: "text/plain", ExpectedSize: 4,
	}
	store := environment.manager.IntakeStore()
	if err := store.Reserve(ctx, reservation, reservationAudit(reservation)); err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	maximum := int64(3)
	if _, err := environment.manager.ReplaceUserPolicyOverride(ctx, session.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: owner.ID, ExpectedPolicyVersion: 1, NumericLimits: NullablePolicyLimits{MaxFileSizeBytes: &maximum}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(ctx, reservation); !errors.Is(err, intake.ErrFileTooLarge) {
		t.Fatalf("ExpectArtifact(tightened maximum) error = %v, want intake.ErrFileTooLarge", err)
	}
}
