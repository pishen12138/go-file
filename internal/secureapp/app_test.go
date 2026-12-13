package secureapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
)

type fakeAuth struct {
	installationStatus      func(context.Context) (authn.InstallationStatus, error)
	reconcileTraffic        func(context.Context) error
	bootstrap               func(context.Context, authn.BootstrapNetworkRequest) (authn.User, error)
	begin                   func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error)
	login                   func(context.Context, authn.LoginRequest) (authn.SessionCredentials, error)
	recordDenial            func(context.Context, authn.AuthenticationDenialRequest) error
	authSession             func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error)
	verifyCSRF              func(context.Context, authn.Actor, string) error
	logout                  func(context.Context, authn.Actor, authn.AuditMetadata) error
	authToken               func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error)
	authTokenV2             func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error)
	createToken             func(context.Context, authn.Actor, authn.CreateTokenRequest) (authn.TokenCredentials, error)
	revokeToken             func(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	changePassword          func(context.Context, authn.Actor, authn.ChangePasswordRequest) (authn.SessionCredentials, error)
	createUser              func(context.Context, authn.Actor, authn.CreateUserRequest) (authn.User, error)
	resetPassword           func(context.Context, authn.Actor, authn.ResetUserPasswordRequest) error
	revokeUser              func(context.Context, authn.Actor, authn.UserMutationRequest) error
	setRole                 func(context.Context, authn.Actor, authn.SetUserRoleRequest) (authn.SessionCredentials, error)
	setStatus               func(context.Context, authn.Actor, authn.SetUserStatusRequest) (authn.SessionCredentials, error)
	requireReset            func(context.Context, authn.Actor, authn.UserMutationRequest) error
	invalidateAll           func(context.Context, authn.Actor, authn.AuditMetadata) (int64, error)
	httpListenerState       func(context.Context, authn.Actor) (authn.HTTPListenerState, error)
	setHTTPListener         func(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error)
	listResources           func(context.Context, authn.Actor, int64, int) (authn.ResourcePage, error)
	getResource             func(context.Context, authn.Actor, int64) (authn.Resource, error)
	admitResourceDownload   func(context.Context, authn.Actor, int64) (authn.ResourceDownloadDescriptor, error)
	commitResourceDownload  func(context.Context, authn.Actor, authn.ResourceDownloadDescriptor) error
	releaseTrafficDownload  func(context.Context, string) error
	settleTrafficDownload   func(context.Context, string, string, int64) error
	deleteResource          func(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	restoreResource         func(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	purgeResource           func(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	listSharesV2            func(context.Context, authn.Actor, authn.PageRequest) (authn.ShareV2Page, error)
	createShareV2           func(context.Context, authn.Actor, authn.CreateShareV2Request) (authn.ShareV2Credentials, error)
	revokeShareV2           func(context.Context, authn.Actor, authn.RevokeShareV2Request) (int64, error)
	getShareV2Metadata      func(context.Context, string) (authn.ShareV2Metadata, error)
	resolveShareV2Page      func(context.Context, string) error
	listShareV2Entries      func(context.Context, string, authn.ShareV2EntriesQuery) (authn.ShareV2EntriesPage, error)
	resolveShareV2Download  func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error)
	admitShareV2Download    func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error)
	resolveShareV2Thumbnail func(context.Context, string, int64) (authn.ShareV2ThumbnailDescriptor, error)
	admitShareV2Thumbnail   func(context.Context, string, int64) (authn.ShareV2ThumbnailDescriptor, error)
	commitShareV2Thumbnail  func(context.Context, string, authn.ShareV2ThumbnailDescriptor) (authn.ShareV2ThumbnailDescriptor, error)
	releaseShareV2Download  func(context.Context, string) error
	commitShareV2Download   func(context.Context, authn.ShareV2DownloadDescriptor) (authn.ShareV2DownloadDescriptor, error)
	settleShareV2Download   func(context.Context, string, string, ...int64) error
	listGroups              func(context.Context, authn.Actor, authn.PageRequest) (authn.GroupPage, error)
	getGroup                func(context.Context, authn.Actor, int64) (authn.Group, error)
	createGroup             func(context.Context, authn.Actor, authn.CreateGroupRequest) (authn.Group, error)
	replaceGroup            func(context.Context, authn.Actor, authn.ReplaceGroupRequest) (authn.Group, error)
	deleteGroup             func(context.Context, authn.Actor, authn.GroupMutationRequest) error
	listUsers               func(context.Context, authn.Actor, authn.PageRequest) (authn.UserPage, error)
	createUserInGroup       func(context.Context, authn.Actor, authn.CreateUserRequest) (authn.UserSummary, error)
	setUserGroup            func(context.Context, authn.Actor, authn.SetUserGroupRequest) (authn.UserSummary, error)
	getOverride             func(context.Context, authn.Actor, int64) (authn.UserPolicyOverride, error)
	replaceOverride         func(context.Context, authn.Actor, authn.ReplaceUserPolicyOverrideRequest) (authn.UserPolicyOverride, error)
	clearOverride           func(context.Context, authn.Actor, authn.ClearUserPolicyOverrideRequest) (authn.UserPolicyOverride, error)
	resolvePolicy           func(context.Context, authn.Actor) (authn.EffectivePolicy, error)
	authorizeCapability     func(context.Context, authn.Actor, authn.Capability) (authn.EffectivePolicy, error)
	listTokensV2            func(context.Context, authn.Actor, authn.PageRequest) (authn.TokenV2Page, error)
	createTokenV2           func(context.Context, authn.Actor, authn.CreateTokenV2Request) (authn.TokenV2Credentials, error)
	revokeTokenV2           func(context.Context, authn.Actor, authn.RevokeTokenV2Request) error
	getRootFolder           func(context.Context, authn.Actor) (authn.Folder, error)
	listFolders             func(context.Context, authn.Actor, int64) (authn.FolderPage, error)
	getFolder               func(context.Context, authn.Actor, int64) (authn.Folder, error)
	createFolder            func(context.Context, authn.Actor, authn.CreateFolderRequest) (authn.Folder, error)
	replaceFolder           func(context.Context, authn.Actor, authn.ReplaceFolderRequest) (authn.Folder, error)
	listResourcesV2         func(context.Context, authn.Actor, authn.ResourceV2Query) (authn.ResourceV2Page, error)
	getResourceV2           func(context.Context, authn.Actor, int64) (authn.ResourceV2, error)
	getUploadedV2           func(context.Context, authn.Actor, int64) (authn.ResourceV2, error)
	getUploadedImageV2      func(context.Context, authn.Actor, int64) (authn.ResourceV2, error)
	getUploadedImagePublish func(context.Context, authn.Actor, int64) (authn.ResourcePublication, error)
	replaceResourceV2       func(context.Context, authn.Actor, authn.ReplaceResourceV2Request) (authn.ResourceV2, error)
	patchResourceV2         func(context.Context, authn.Actor, authn.PatchResourceV2Request) (authn.ResourceV2, error)
	listTags                func(context.Context, authn.Actor) (authn.TagPage, error)
	getTag                  func(context.Context, authn.Actor, int64) (authn.Tag, error)
	createTag               func(context.Context, authn.Actor, authn.CreateTagRequest) (authn.Tag, error)
	replaceTag              func(context.Context, authn.Actor, authn.ReplaceTagRequest) (authn.Tag, error)
	deleteTag               func(context.Context, authn.Actor, authn.DeleteTagRequest) error
	listPublications        func(context.Context, authn.PublicPublicationQuery) (authn.PublicPublicationPage, error)
	getPublication          func(context.Context, string) (authn.PublicPublication, error)
	resolvePublic           func(context.Context, string) (authn.PublicDownloadDescriptor, error)
	admitPublic             func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error)
	commitPublic            func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error)
	getPublicationState     func(context.Context, authn.Actor, int64) (authn.ResourcePublication, error)
	publishResource         func(context.Context, authn.Actor, authn.PublishResourceRequest) (authn.ResourcePublication, error)
	unpublish               func(context.Context, authn.Actor, authn.UnpublishPublicationRequest) (authn.ResourcePublication, error)
	republish               func(context.Context, authn.Actor, authn.RepublishPublicationRequest) (authn.ResourcePublication, error)
	rotatePublication       func(context.Context, authn.Actor, authn.RotatePublicationRequest) (authn.ResourcePublication, error)
	adminPublish            func(context.Context, authn.Actor, authn.AdminPublishResourceRequest) (authn.ResourcePublication, error)
	adminHide               func(context.Context, authn.Actor, authn.AdminHidePublicationRequest) (authn.ResourcePublication, error)
	adminUnhide             func(context.Context, authn.Actor, authn.AdminUnhidePublicationRequest) (authn.ResourcePublication, error)
	adminRevoke             func(context.Context, authn.Actor, authn.AdminRevokePublicationRequest) (authn.ResourcePublication, error)
	adminRotate             func(context.Context, authn.Actor, authn.AdminRotatePublicationRequest) (authn.ResourcePublication, error)
	adminClearBlock         func(context.Context, authn.Actor, authn.AdminClearPublicationBlockRequest) (authn.ResourcePublication, error)
	bootstrapCalls          int
	statusCalls             int
	denialCalls             int
	beginCalls              int
	loginCalls              int
	sessionCalls            int
	tokenCalls              int
	beginBinding            func(authn.BrowserBinding)
	sessionBinding          func(authn.BrowserBinding)
	csrfBinding             func(authn.BrowserBinding)
}

func (f *fakeAuth) SiteIndexing(context.Context) (authn.SiteIndexingSetting, error) {
	return authn.SiteIndexingSetting{Version: 1}, nil
}
func (f *fakeAuth) AdminSiteIndexing(context.Context, authn.Actor) (authn.SiteIndexingSetting, error) {
	return authn.SiteIndexingSetting{}, authn.ErrInternal
}
func (f *fakeAuth) SetSiteIndexing(context.Context, authn.Actor, authn.SetSiteIndexingRequest) (authn.SiteIndexingSetting, error) {
	return authn.SiteIndexingSetting{}, authn.ErrInternal
}
func (f *fakeAuth) IndexablePublicIDs(context.Context) ([]string, error) { return nil, nil }

func (f *fakeAuth) InstallationStatus(ctx context.Context) (authn.InstallationStatus, error) {
	f.statusCalls++
	if f.installationStatus != nil {
		return f.installationStatus(ctx)
	}
	return authn.InstallationStatus{Installed: true}, nil
}

func (f *fakeAuth) ReconcileTraffic(ctx context.Context) error {
	if f.reconcileTraffic != nil {
		return f.reconcileTraffic(ctx)
	}
	return nil
}

func (f *fakeAuth) BootstrapNetwork(ctx context.Context, request authn.BootstrapNetworkRequest) (authn.User, error) {
	f.bootstrapCalls++
	if f.bootstrap != nil {
		return f.bootstrap(ctx, request)
	}
	return authn.User{}, authn.ErrInternal
}

func (f *fakeAuth) BeginLogin(ctx context.Context, metadata authn.AuditMetadata, bindings ...authn.BrowserBinding) (authn.SessionCredentials, error) {
	_ = bindings
	if f.beginBinding != nil && len(bindings) == 1 {
		f.beginBinding(bindings[0])
	}
	f.beginCalls++
	if f.begin != nil {
		return f.begin(ctx, metadata)
	}
	return authn.SessionCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) Login(ctx context.Context, request authn.LoginRequest) (authn.SessionCredentials, error) {
	f.loginCalls++
	if f.login != nil {
		return f.login(ctx, request)
	}
	return authn.SessionCredentials{}, authn.ErrInvalidCredentials
}

func (f *fakeAuth) RecordAuthenticationDenial(ctx context.Context, request authn.AuthenticationDenialRequest) error {
	f.denialCalls++
	if f.recordDenial != nil {
		return f.recordDenial(ctx, request)
	}
	return nil
}

func (f *fakeAuth) AuthenticateSession(ctx context.Context, raw string, metadata authn.AuditMetadata, bindings ...authn.BrowserBinding) (authn.SessionPrincipal, error) {
	_ = bindings
	if f.sessionBinding != nil && len(bindings) == 1 {
		f.sessionBinding(bindings[0])
	}
	f.sessionCalls++
	if f.authSession != nil {
		return f.authSession(ctx, raw, metadata)
	}
	return authn.SessionPrincipal{}, authn.ErrUnauthenticated
}

func (f *fakeAuth) VerifyCSRF(ctx context.Context, actor authn.Actor, token string, bindings ...authn.BrowserBinding) error {
	_ = bindings
	if f.csrfBinding != nil && len(bindings) == 1 {
		f.csrfBinding(bindings[0])
	}
	if f.verifyCSRF != nil {
		return f.verifyCSRF(ctx, actor, token)
	}
	return nil
}

func (f *fakeAuth) Logout(ctx context.Context, actor authn.Actor, metadata authn.AuditMetadata) error {
	if f.logout != nil {
		return f.logout(ctx, actor, metadata)
	}
	return nil
}

func (f *fakeAuth) AuthenticateToken(ctx context.Context, raw string, metadata authn.AuditMetadata, scopes ...authn.Scope) (authn.TokenPrincipal, error) {
	f.tokenCalls++
	if f.authToken != nil {
		return f.authToken(ctx, raw, metadata, scopes...)
	}
	return authn.TokenPrincipal{}, authn.ErrUnauthenticated
}

func (f *fakeAuth) AuthenticateTokenV2(ctx context.Context, raw string, metadata authn.AuditMetadata, scopes ...authn.TokenScope) (authn.TokenV2Principal, error) {
	f.tokenCalls++
	if f.authTokenV2 != nil {
		return f.authTokenV2(ctx, raw, metadata, scopes...)
	}
	return authn.TokenV2Principal{}, authn.ErrUnauthenticated
}

func (f *fakeAuth) CreateToken(ctx context.Context, actor authn.Actor, request authn.CreateTokenRequest) (authn.TokenCredentials, error) {
	if f.createToken != nil {
		return f.createToken(ctx, actor, request)
	}
	return authn.TokenCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) RevokeToken(ctx context.Context, actor authn.Actor, tokenID int64, metadata authn.AuditMetadata) error {
	if f.revokeToken != nil {
		return f.revokeToken(ctx, actor, tokenID, metadata)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) ChangePassword(ctx context.Context, actor authn.Actor, request authn.ChangePasswordRequest) (authn.SessionCredentials, error) {
	if f.changePassword != nil {
		return f.changePassword(ctx, actor, request)
	}
	return authn.SessionCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) CreateUser(ctx context.Context, actor authn.Actor, request authn.CreateUserRequest) (authn.User, error) {
	if f.createUser != nil {
		return f.createUser(ctx, actor, request)
	}
	return authn.User{}, authn.ErrInternal
}

func (f *fakeAuth) ResetPassword(ctx context.Context, actor authn.Actor, request authn.ResetUserPasswordRequest) error {
	if f.resetPassword != nil {
		return f.resetPassword(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) RevokeUserCredentials(ctx context.Context, actor authn.Actor, request authn.UserMutationRequest) error {
	if f.revokeUser != nil {
		return f.revokeUser(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) SetUserRole(ctx context.Context, actor authn.Actor, request authn.SetUserRoleRequest) (authn.SessionCredentials, error) {
	if f.setRole != nil {
		return f.setRole(ctx, actor, request)
	}
	return authn.SessionCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) SetUserStatus(ctx context.Context, actor authn.Actor, request authn.SetUserStatusRequest) (authn.SessionCredentials, error) {
	if f.setStatus != nil {
		return f.setStatus(ctx, actor, request)
	}
	return authn.SessionCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) RequirePasswordReset(ctx context.Context, actor authn.Actor, request authn.UserMutationRequest) error {
	if f.requireReset != nil {
		return f.requireReset(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) InvalidateAllSessions(ctx context.Context, actor authn.Actor, metadata authn.AuditMetadata) (int64, error) {
	if f.invalidateAll != nil {
		return f.invalidateAll(ctx, actor, metadata)
	}
	return 0, authn.ErrInternal
}

func (f *fakeAuth) HTTPListenerControlState(ctx context.Context, actor authn.Actor) (authn.HTTPListenerState, error) {
	if f.httpListenerState != nil {
		return f.httpListenerState(ctx, actor)
	}
	return authn.HTTPListenerState{}, authn.ErrInternal
}

func (f *fakeAuth) SetHTTPListenerControl(ctx context.Context, actor authn.Actor, request authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
	if f.setHTTPListener != nil {
		return f.setHTTPListener(ctx, actor, request)
	}
	return authn.HTTPListenerControlResult{}, authn.ErrInternal
}

func (f *fakeAuth) ListResources(ctx context.Context, actor authn.Actor, beforeID int64, limit int) (authn.ResourcePage, error) {
	if f.listResources != nil {
		return f.listResources(ctx, actor, beforeID, limit)
	}
	return authn.ResourcePage{}, authn.ErrInternal
}

func (f *fakeAuth) GetResource(ctx context.Context, actor authn.Actor, resourceID int64) (authn.Resource, error) {
	if f.getResource != nil {
		return f.getResource(ctx, actor, resourceID)
	}
	return authn.Resource{}, authn.ErrInternal
}

func (f *fakeAuth) AdmitResourceDownload(ctx context.Context, actor authn.Actor, resourceID int64) (authn.ResourceDownloadDescriptor, error) {
	if f.admitResourceDownload != nil {
		return f.admitResourceDownload(ctx, actor, resourceID)
	}
	resource, err := f.GetResource(ctx, actor, resourceID)
	return authn.ResourceDownloadDescriptor{Resource: resource}, err
}

func (f *fakeAuth) CommitResourceDownload(ctx context.Context, actor authn.Actor, resource authn.ResourceDownloadDescriptor) error {
	if f.commitResourceDownload != nil {
		return f.commitResourceDownload(ctx, actor, resource)
	}
	return nil
}

func (f *fakeAuth) AdmitResourcePreview(ctx context.Context, actor authn.Actor, resourceID int64) (authn.ResourceDownloadDescriptor, error) {
	return f.AdmitResourceDownload(ctx, actor, resourceID)
}

func (f *fakeAuth) ReleaseTrafficDownload(ctx context.Context, attemptID string) error {
	if f.releaseTrafficDownload != nil {
		return f.releaseTrafficDownload(ctx, attemptID)
	}
	return nil
}

func (f *fakeAuth) SettleTrafficDownload(ctx context.Context, attemptID, outcome string, actualBytes int64) error {
	if f.settleTrafficDownload != nil {
		return f.settleTrafficDownload(ctx, attemptID, outcome, actualBytes)
	}
	return nil
}

func (f *fakeAuth) DeleteResource(ctx context.Context, actor authn.Actor, resourceID int64, metadata authn.AuditMetadata) error {
	if f.deleteResource != nil {
		return f.deleteResource(ctx, actor, resourceID, metadata)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) RestoreResource(ctx context.Context, actor authn.Actor, resourceID int64, metadata authn.AuditMetadata) error {
	if f.restoreResource != nil {
		return f.restoreResource(ctx, actor, resourceID, metadata)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) RequestPermanentDelete(ctx context.Context, actor authn.Actor, resourceID int64, metadata authn.AuditMetadata) error {
	if f.purgeResource != nil {
		return f.purgeResource(ctx, actor, resourceID, metadata)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) ListSharesV2(ctx context.Context, actor authn.Actor, page authn.PageRequest) (authn.ShareV2Page, error) {
	if f.listSharesV2 != nil {
		return f.listSharesV2(ctx, actor, page)
	}
	return authn.ShareV2Page{}, authn.ErrInternal
}

func (f *fakeAuth) CreateShareV2(ctx context.Context, actor authn.Actor, request authn.CreateShareV2Request) (authn.ShareV2Credentials, error) {
	if f.createShareV2 != nil {
		return f.createShareV2(ctx, actor, request)
	}
	return authn.ShareV2Credentials{}, authn.ErrInternal
}

func (f *fakeAuth) RevokeShareV2(ctx context.Context, actor authn.Actor, request authn.RevokeShareV2Request) (int64, error) {
	if f.revokeShareV2 != nil {
		return f.revokeShareV2(ctx, actor, request)
	}
	return 0, authn.ErrInternal
}

func (f *fakeAuth) GetShareV2Metadata(ctx context.Context, token string) (authn.ShareV2Metadata, error) {
	if f.getShareV2Metadata != nil {
		return f.getShareV2Metadata(ctx, token)
	}
	return authn.ShareV2Metadata{}, authn.ErrNotFound
}

func (f *fakeAuth) ResolveShareV2Page(ctx context.Context, token string) error {
	if f.resolveShareV2Page != nil {
		return f.resolveShareV2Page(ctx, token)
	}
	return authn.ErrNotFound
}

func (f *fakeAuth) ListShareV2Entries(ctx context.Context, token string, query authn.ShareV2EntriesQuery) (authn.ShareV2EntriesPage, error) {
	if f.listShareV2Entries != nil {
		return f.listShareV2Entries(ctx, token, query)
	}
	return authn.ShareV2EntriesPage{}, authn.ErrNotFound
}

func (f *fakeAuth) ResolveShareV2Download(ctx context.Context, token string, resourceID int64) (authn.ShareV2DownloadDescriptor, error) {
	if f.resolveShareV2Download != nil {
		return f.resolveShareV2Download(ctx, token, resourceID)
	}
	return authn.ShareV2DownloadDescriptor{}, authn.ErrNotFound
}

func (f *fakeAuth) AdmitShareV2Download(ctx context.Context, token string, resourceID int64) (authn.ShareV2DownloadDescriptor, error) {
	if f.admitShareV2Download != nil {
		return f.admitShareV2Download(ctx, token, resourceID)
	}
	return authn.ShareV2DownloadDescriptor{}, authn.ErrNotFound
}

func (f *fakeAuth) ResolveShareV2Thumbnail(ctx context.Context, token string, resourceID int64) (authn.ShareV2ThumbnailDescriptor, error) {
	if f.resolveShareV2Thumbnail != nil {
		return f.resolveShareV2Thumbnail(ctx, token, resourceID)
	}
	return authn.ShareV2ThumbnailDescriptor{}, authn.ErrNotFound
}

func (f *fakeAuth) AdmitShareV2Thumbnail(ctx context.Context, token string, resourceID int64) (authn.ShareV2ThumbnailDescriptor, error) {
	if f.admitShareV2Thumbnail != nil {
		return f.admitShareV2Thumbnail(ctx, token, resourceID)
	}
	return authn.ShareV2ThumbnailDescriptor{}, authn.ErrNotFound
}

func (f *fakeAuth) CommitShareV2Thumbnail(ctx context.Context, token string, descriptor authn.ShareV2ThumbnailDescriptor) (authn.ShareV2ThumbnailDescriptor, error) {
	if f.commitShareV2Thumbnail != nil {
		return f.commitShareV2Thumbnail(ctx, token, descriptor)
	}
	return authn.ShareV2ThumbnailDescriptor{}, authn.ErrInternal
}

func (f *fakeAuth) ReleaseShareV2Download(ctx context.Context, attemptID string) error {
	if f.releaseShareV2Download != nil {
		return f.releaseShareV2Download(ctx, attemptID)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) CommitShareV2Download(ctx context.Context, descriptor authn.ShareV2DownloadDescriptor) (authn.ShareV2DownloadDescriptor, error) {
	if f.commitShareV2Download != nil {
		return f.commitShareV2Download(ctx, descriptor)
	}
	return authn.ShareV2DownloadDescriptor{}, authn.ErrInternal
}

func (f *fakeAuth) SettleShareV2Download(ctx context.Context, attemptID, outcome string, actualBytes ...int64) error {
	if f.settleShareV2Download != nil {
		return f.settleShareV2Download(ctx, attemptID, outcome, actualBytes...)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) ListGroups(ctx context.Context, actor authn.Actor, page authn.PageRequest) (authn.GroupPage, error) {
	if f.listGroups != nil {
		return f.listGroups(ctx, actor, page)
	}
	return authn.GroupPage{}, authn.ErrInternal
}

func (f *fakeAuth) GetGroup(ctx context.Context, actor authn.Actor, groupID int64) (authn.Group, error) {
	if f.getGroup != nil {
		return f.getGroup(ctx, actor, groupID)
	}
	return authn.Group{}, authn.ErrInternal
}

func (f *fakeAuth) CreateGroup(ctx context.Context, actor authn.Actor, request authn.CreateGroupRequest) (authn.Group, error) {
	if f.createGroup != nil {
		return f.createGroup(ctx, actor, request)
	}
	return authn.Group{}, authn.ErrInternal
}

func (f *fakeAuth) ReplaceGroup(ctx context.Context, actor authn.Actor, request authn.ReplaceGroupRequest) (authn.Group, error) {
	if f.replaceGroup != nil {
		return f.replaceGroup(ctx, actor, request)
	}
	return authn.Group{}, authn.ErrInternal
}

func (f *fakeAuth) DeleteGroup(ctx context.Context, actor authn.Actor, request authn.GroupMutationRequest) error {
	if f.deleteGroup != nil {
		return f.deleteGroup(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) ListUsers(ctx context.Context, actor authn.Actor, page authn.PageRequest) (authn.UserPage, error) {
	if f.listUsers != nil {
		return f.listUsers(ctx, actor, page)
	}
	return authn.UserPage{}, authn.ErrInternal
}

func (f *fakeAuth) CreateUserInGroup(ctx context.Context, actor authn.Actor, request authn.CreateUserRequest) (authn.UserSummary, error) {
	if f.createUserInGroup != nil {
		return f.createUserInGroup(ctx, actor, request)
	}
	return authn.UserSummary{}, authn.ErrInternal
}

func (f *fakeAuth) SetUserGroup(ctx context.Context, actor authn.Actor, request authn.SetUserGroupRequest) (authn.UserSummary, error) {
	if f.setUserGroup != nil {
		return f.setUserGroup(ctx, actor, request)
	}
	return authn.UserSummary{}, authn.ErrInternal
}

func (f *fakeAuth) GetUserPolicyOverride(ctx context.Context, actor authn.Actor, userID int64) (authn.UserPolicyOverride, error) {
	if f.getOverride != nil {
		return f.getOverride(ctx, actor, userID)
	}
	return authn.UserPolicyOverride{}, authn.ErrInternal
}

func (f *fakeAuth) ReplaceUserPolicyOverride(ctx context.Context, actor authn.Actor, request authn.ReplaceUserPolicyOverrideRequest) (authn.UserPolicyOverride, error) {
	if f.replaceOverride != nil {
		return f.replaceOverride(ctx, actor, request)
	}
	return authn.UserPolicyOverride{}, authn.ErrInternal
}

func (f *fakeAuth) ClearUserPolicyOverride(ctx context.Context, actor authn.Actor, request authn.ClearUserPolicyOverrideRequest) (authn.UserPolicyOverride, error) {
	if f.clearOverride != nil {
		return f.clearOverride(ctx, actor, request)
	}
	return authn.UserPolicyOverride{}, authn.ErrInternal
}

func (f *fakeAuth) ResolveEffectivePolicy(ctx context.Context, actor authn.Actor) (authn.EffectivePolicy, error) {
	if f.resolvePolicy != nil {
		return f.resolvePolicy(ctx, actor)
	}
	return authn.EffectivePolicy{}, authn.ErrInternal
}

func (f *fakeAuth) AuthorizeCapability(ctx context.Context, actor authn.Actor, capability authn.Capability) (authn.EffectivePolicy, error) {
	if f.authorizeCapability != nil {
		return f.authorizeCapability(ctx, actor, capability)
	}
	return authn.EffectivePolicy{}, authn.ErrInternal
}

func (f *fakeAuth) ListTokensV2(ctx context.Context, actor authn.Actor, page authn.PageRequest) (authn.TokenV2Page, error) {
	if f.listTokensV2 != nil {
		return f.listTokensV2(ctx, actor, page)
	}
	return authn.TokenV2Page{}, authn.ErrInternal
}

func (f *fakeAuth) CreateTokenV2(ctx context.Context, actor authn.Actor, request authn.CreateTokenV2Request) (authn.TokenV2Credentials, error) {
	if f.createTokenV2 != nil {
		return f.createTokenV2(ctx, actor, request)
	}
	return authn.TokenV2Credentials{}, authn.ErrInternal
}

func (f *fakeAuth) RevokeTokenV2(ctx context.Context, actor authn.Actor, request authn.RevokeTokenV2Request) error {
	if f.revokeTokenV2 != nil {
		return f.revokeTokenV2(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) GetRootFolder(ctx context.Context, actor authn.Actor) (authn.Folder, error) {
	if f.getRootFolder != nil {
		return f.getRootFolder(ctx, actor)
	}
	return authn.Folder{}, authn.ErrInternal
}

func (f *fakeAuth) ListFolders(ctx context.Context, actor authn.Actor, parentID int64) (authn.FolderPage, error) {
	if f.listFolders != nil {
		return f.listFolders(ctx, actor, parentID)
	}
	return authn.FolderPage{}, authn.ErrInternal
}

func (f *fakeAuth) GetFolder(ctx context.Context, actor authn.Actor, id int64) (authn.Folder, error) {
	if f.getFolder != nil {
		return f.getFolder(ctx, actor, id)
	}
	return authn.Folder{}, authn.ErrInternal
}

func (f *fakeAuth) CreateFolder(ctx context.Context, actor authn.Actor, request authn.CreateFolderRequest) (authn.Folder, error) {
	if f.createFolder != nil {
		return f.createFolder(ctx, actor, request)
	}
	return authn.Folder{}, authn.ErrInternal
}

func (f *fakeAuth) ReplaceFolder(ctx context.Context, actor authn.Actor, request authn.ReplaceFolderRequest) (authn.Folder, error) {
	if f.replaceFolder != nil {
		return f.replaceFolder(ctx, actor, request)
	}
	return authn.Folder{}, authn.ErrInternal
}

func (f *fakeAuth) ListResourcesV2(ctx context.Context, actor authn.Actor, query authn.ResourceV2Query) (authn.ResourceV2Page, error) {
	if f.listResourcesV2 != nil {
		return f.listResourcesV2(ctx, actor, query)
	}
	return authn.ResourceV2Page{}, authn.ErrInternal
}

func (f *fakeAuth) ListAdminResources(ctx context.Context, actor authn.Actor, query authn.PageRequest) (authn.AdminResourcePage, error) {
	return authn.AdminResourcePage{}, authn.ErrPermissionDenied
}

func (f *fakeAuth) GetAdminResource(ctx context.Context, actor authn.Actor, id int64) (authn.AdminResource, error) {
	return authn.AdminResource{}, authn.ErrPermissionDenied
}

func (f *fakeAuth) GetResourceV2(ctx context.Context, actor authn.Actor, id int64) (authn.ResourceV2, error) {
	if f.getResourceV2 != nil {
		return f.getResourceV2(ctx, actor, id)
	}
	return authn.ResourceV2{}, authn.ErrInternal
}

func (f *fakeAuth) GetUploadedResourceV2(ctx context.Context, actor authn.Actor, id int64) (authn.ResourceV2, error) {
	if f.getUploadedV2 != nil {
		return f.getUploadedV2(ctx, actor, id)
	}
	return authn.ResourceV2{}, authn.ErrInternal
}

func (f *fakeAuth) GetUploadedImageResourceV2(ctx context.Context, actor authn.Actor, id int64) (authn.ResourceV2, error) {
	if f.getUploadedImageV2 != nil {
		return f.getUploadedImageV2(ctx, actor, id)
	}
	return authn.ResourceV2{}, authn.ErrInternal
}

func (f *fakeAuth) GetUploadedImagePublication(ctx context.Context, actor authn.Actor, id int64) (authn.ResourcePublication, error) {
	if f.getUploadedImagePublish != nil {
		return f.getUploadedImagePublish(ctx, actor, id)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) ReplaceResourceV2(ctx context.Context, actor authn.Actor, request authn.ReplaceResourceV2Request) (authn.ResourceV2, error) {
	if f.replaceResourceV2 != nil {
		return f.replaceResourceV2(ctx, actor, request)
	}
	return authn.ResourceV2{}, authn.ErrInternal
}

func (f *fakeAuth) PatchResourceV2(ctx context.Context, actor authn.Actor, request authn.PatchResourceV2Request) (authn.ResourceV2, error) {
	if f.patchResourceV2 != nil {
		return f.patchResourceV2(ctx, actor, request)
	}
	return authn.ResourceV2{}, authn.ErrInternal
}

func (f *fakeAuth) ListTags(ctx context.Context, actor authn.Actor) (authn.TagPage, error) {
	if f.listTags != nil {
		return f.listTags(ctx, actor)
	}
	return authn.TagPage{}, authn.ErrInternal
}

func (f *fakeAuth) GetTag(ctx context.Context, actor authn.Actor, id int64) (authn.Tag, error) {
	if f.getTag != nil {
		return f.getTag(ctx, actor, id)
	}
	return authn.Tag{}, authn.ErrInternal
}

func (f *fakeAuth) CreateTag(ctx context.Context, actor authn.Actor, request authn.CreateTagRequest) (authn.Tag, error) {
	if f.createTag != nil {
		return f.createTag(ctx, actor, request)
	}
	return authn.Tag{}, authn.ErrInternal
}

func (f *fakeAuth) ReplaceTag(ctx context.Context, actor authn.Actor, request authn.ReplaceTagRequest) (authn.Tag, error) {
	if f.replaceTag != nil {
		return f.replaceTag(ctx, actor, request)
	}
	return authn.Tag{}, authn.ErrInternal
}

func (f *fakeAuth) DeleteTag(ctx context.Context, actor authn.Actor, request authn.DeleteTagRequest) error {
	if f.deleteTag != nil {
		return f.deleteTag(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) ListPublications(ctx context.Context, query authn.PublicPublicationQuery) (authn.PublicPublicationPage, error) {
	if f.listPublications != nil {
		return f.listPublications(ctx, query)
	}
	return authn.PublicPublicationPage{}, authn.ErrInternal
}

func (f *fakeAuth) GetPublicPublication(ctx context.Context, publicID string) (authn.PublicPublication, error) {
	if f.getPublication != nil {
		return f.getPublication(ctx, publicID)
	}
	return authn.PublicPublication{}, authn.ErrNotFound
}

func (f *fakeAuth) ResolvePublicDownload(ctx context.Context, publicID string) (authn.PublicDownloadDescriptor, error) {
	if f.resolvePublic != nil {
		return f.resolvePublic(ctx, publicID)
	}
	return authn.PublicDownloadDescriptor{}, authn.ErrNotFound
}

func (f *fakeAuth) AdmitPublicDownload(ctx context.Context, publicID string, expected authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
	if f.admitPublic != nil {
		return f.admitPublic(ctx, publicID, expected)
	}
	return expected, nil
}

func (f *fakeAuth) CommitPublicDownload(ctx context.Context, publicID string, expected authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
	if f.commitPublic != nil {
		return f.commitPublic(ctx, publicID, expected)
	}
	return authn.PublicDownloadDescriptor{}, authn.ErrNotFound
}

func (f *fakeAuth) GetResourcePublication(ctx context.Context, actor authn.Actor, resourceID int64) (authn.ResourcePublication, error) {
	if f.getPublicationState != nil {
		return f.getPublicationState(ctx, actor, resourceID)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) PublishResource(ctx context.Context, actor authn.Actor, request authn.PublishResourceRequest) (authn.ResourcePublication, error) {
	if f.publishResource != nil {
		return f.publishResource(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) UnpublishPublication(ctx context.Context, actor authn.Actor, request authn.UnpublishPublicationRequest) (authn.ResourcePublication, error) {
	if f.unpublish != nil {
		return f.unpublish(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) RepublishPublication(ctx context.Context, actor authn.Actor, request authn.RepublishPublicationRequest) (authn.ResourcePublication, error) {
	if f.republish != nil {
		return f.republish(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) RotatePublication(ctx context.Context, actor authn.Actor, request authn.RotatePublicationRequest) (authn.ResourcePublication, error) {
	if f.rotatePublication != nil {
		return f.rotatePublication(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) AdminPublishResource(ctx context.Context, actor authn.Actor, request authn.AdminPublishResourceRequest) (authn.ResourcePublication, error) {
	if f.adminPublish != nil {
		return f.adminPublish(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) AdminHidePublication(ctx context.Context, actor authn.Actor, request authn.AdminHidePublicationRequest) (authn.ResourcePublication, error) {
	if f.adminHide != nil {
		return f.adminHide(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) AdminUnhidePublication(ctx context.Context, actor authn.Actor, request authn.AdminUnhidePublicationRequest) (authn.ResourcePublication, error) {
	if f.adminUnhide != nil {
		return f.adminUnhide(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) AdminRevokePublication(ctx context.Context, actor authn.Actor, request authn.AdminRevokePublicationRequest) (authn.ResourcePublication, error) {
	if f.adminRevoke != nil {
		return f.adminRevoke(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) AdminRotatePublication(ctx context.Context, actor authn.Actor, request authn.AdminRotatePublicationRequest) (authn.ResourcePublication, error) {
	if f.adminRotate != nil {
		return f.adminRotate(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

func (f *fakeAuth) AdminClearPublicationBlock(ctx context.Context, actor authn.Actor, request authn.AdminClearPublicationBlockRequest) (authn.ResourcePublication, error) {
	if f.adminClearBlock != nil {
		return f.adminClearBlock(ctx, actor, request)
	}
	return authn.ResourcePublication{}, authn.ErrInternal
}

type fakeIntake struct {
	upload          func(context.Context, intake.Request) (intake.Result, error)
	recordRejection func(context.Context, intake.Principal, error) error
	openBlob        func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error)
	rejections      []error
}

func (f *fakeIntake) Upload(ctx context.Context, request intake.Request) (intake.Result, error) {
	if f.upload != nil {
		return f.upload(ctx, request)
	}
	return intake.Result{}, intake.ErrStore
}

func (f *fakeIntake) RecordRejection(ctx context.Context, principal intake.Principal, reason error) error {
	f.rejections = append(f.rejections, reason)
	if f.recordRejection != nil {
		return f.recordRejection(ctx, principal, reason)
	}
	return nil
}

func (f *fakeIntake) OpenVerifiedBlob(ctx context.Context, descriptor intake.BlobDescriptor) (intake.VerifiedBlob, error) {
	if f.openBlob != nil {
		return f.openBlob(ctx, descriptor)
	}
	return nil, intake.ErrVerification
}

func validOptions(t *testing.T, authentication *fakeAuth, uploads *fakeIntake) Options {
	t.Helper()
	policy, err := httpsecurity.NewHostPolicy(httpsecurity.HostPolicyAllowlist, []string{"app.example"})
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := httpsecurity.NewTrustedProxyEvaluator(nil)
	if err != nil {
		t.Fatal(err)
	}
	return Options{
		Auth: authentication, Intake: uploads, HostPolicy: policy,
		TrustedProxyEvaluator: proxy, RequestIDRandom: bytes.NewReader(bytes.Repeat([]byte{1}, 64<<10)),
		MaxUploadBytes: 1024, HSTSEnabled: true, Ready: func(context.Context) error { return nil },
	}
}

func newHandler(t *testing.T, authentication *fakeAuth, uploads *fakeIntake) http.Handler {
	t.Helper()
	handler, err := New(validOptions(t, authentication, uploads))
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

type fakeHTTPListenerRuntime struct {
	effective    authn.HTTPListenerDesiredState
	transition   HTTPListenerRuntimeTransition
	prepareErr   error
	prepareCalls int
	prepared     []authn.HTTPListenerDesiredState
}

func (f *fakeHTTPListenerRuntime) EffectiveState() authn.HTTPListenerDesiredState {
	return f.effective
}

func (f *fakeHTTPListenerRuntime) Prepare(_ context.Context, desired authn.HTTPListenerDesiredState) (HTTPListenerRuntimeTransition, error) {
	f.prepareCalls++
	f.prepared = append(f.prepared, desired)
	return f.transition, f.prepareErr
}

type fakeHTTPListenerTransition struct {
	commitErr   error
	commitCalls int
	abortCalls  int
	onCommit    func()
}

func (f *fakeHTTPListenerTransition) Commit() error {
	f.commitCalls++
	if f.onCommit != nil {
		f.onCommit()
	}
	return f.commitErr
}

func (f *fakeHTTPListenerTransition) Abort() {
	f.abortCalls++
}

func newHTTPListenerHandler(t *testing.T, authentication *fakeAuth, runtime HTTPListenerRuntimeControl, limiter RateLimiter) http.Handler {
	t.Helper()
	options := validOptions(t, authentication, &fakeIntake{})
	options.HTTPListenerControl = runtime
	options.RateLimiter = limiter
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func httpListenerSessionAuth() *fakeAuth {
	return &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{Role: authn.RoleAdmin}, nil
	}}
}

func httpListenerPUT(body io.Reader) *http.Request {
	r := request(http.MethodPut, "/admin/listeners/http", body)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	r.Header.Set("X-CSRF-Token", "csrf")
	browser(r)
	return r
}

func request(method, path string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, "https://app.example"+path, body)
	r.RemoteAddr = "192.0.2.10:1234"
	return r
}

func browser(r *http.Request) {
	r.Header.Set("Origin", "https://app.example")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if csrf := r.Header.Get("X-CSRF-Token"); csrf != "" {
		r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrf})
	}
}

func serve(handler http.Handler, r *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, r)
	return recorder
}

func waitForTestSignal(t *testing.T, signal <-chan struct{}, failure string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatal(failure)
	}
}

func assertSecurityHeaders(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	want := map[string]string{
		"Cache-Control":                "no-store",
		"Strict-Transport-Security":    httpsecurity.StrictTransportPolicy,
		"X-Content-Type-Options":       "nosniff",
		"Content-Security-Policy":      httpsecurity.ContentSecurityPolicy,
		"Cross-Origin-Resource-Policy": "same-origin",
		"Referrer-Policy":              "no-referrer",
	}
	for name, value := range want {
		if got := response.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	for name := range response.Header() {
		if strings.HasPrefix(strings.ToLower(name), "access-control-") {
			t.Errorf("unexpected CORS header %s", name)
		}
	}
}

func TestNewValidatesOptions(t *testing.T) {
	base := validOptions(t, &fakeAuth{}, &fakeIntake{})
	tests := []struct {
		name   string
		mutate func(*Options)
	}{
		{"auth", func(o *Options) { o.Auth = nil }},
		{"intake", func(o *Options) { o.Intake = nil }},
		{"host policy", func(o *Options) { o.HostPolicy = nil }},
		{"proxy", func(o *Options) { o.TrustedProxyEvaluator = nil }},
		{"random", func(o *Options) { o.RequestIDRandom = nil }},
		{"ready", func(o *Options) { o.Ready = nil }},
		{"HTTP listener typed nil", func(o *Options) { var control *fakeHTTPListenerRuntime; o.HTTPListenerControl = control }},
		{"zero clock", func(o *Options) { o.Clock = func() time.Time { return time.Time{} } }},
		{"negative max", func(o *Options) { o.MaxUploadBytes = -1 }},
		{"raised max", func(o *Options) { o.MaxUploadBytes = intake.HardMaxFileSize + 1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := base
			test.mutate(&options)
			if _, err := New(options); err == nil {
				t.Fatal("New() error = nil")
			}
		})
	}
	base.MaxUploadBytes = 0
	if _, err := New(base); err != nil {
		t.Fatalf("New() default max: %v", err)
	}
}

func TestRouteInventoryAndBoundary(t *testing.T) {
	authentication := &fakeAuth{}
	handler := newHandler(t, authentication, &fakeIntake{})

	health := request(http.MethodGet, "/healthz", nil)
	health.Header.Set(httpsecurity.RequestIDHeader, "attacker-controlled")
	response := serve(handler, health)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("health = %d %q", response.Code, response.Body.String())
	}
	assertSecurityHeaders(t, response)
	if got := response.Header().Get(httpsecurity.RequestIDHeader); got == "" || got == "attacker-controlled" {
		t.Fatalf("replacement request ID = %q", got)
	}

	required := []struct{ method, path string }{
		{http.MethodGet, "/readyz"}, {http.MethodGet, "/setup/status"}, {http.MethodGet, "/auth/session"},
		{http.MethodPost, "/bootstrap"}, {http.MethodPost, "/auth/login/begin"},
		{http.MethodPost, "/auth/login"}, {http.MethodPost, "/auth/logout"},
		{http.MethodPut, "/auth/password"}, {http.MethodPost, "/auth/sessions/invalidate-all"},
		{http.MethodPost, "/auth/tokens"}, {http.MethodDelete, "/auth/tokens/1"},
		{http.MethodPost, "/users"}, {http.MethodPut, "/users/1/password"},
		{http.MethodPut, "/users/1/role"}, {http.MethodPut, "/users/1/status"},
		{http.MethodPut, "/users/1/reset-required"}, {http.MethodPost, "/users/1/credentials/revoke"},
		{http.MethodPost, "/intakes"}, {http.MethodGet, "/resources"},
		{http.MethodGet, "/resources/1"}, {http.MethodGet, "/resources/1/download"},
		{http.MethodDelete, "/api/v1/resources/1"}, {http.MethodPost, "/api/v1/resources/1/restore"}, {http.MethodPost, "/api/v1/resources/1/purge"}, {http.MethodGet, "/api/v1/shares"},
		{http.MethodPost, "/api/v1/shares"}, {http.MethodDelete, "/api/v1/shares/1"},
	}
	for _, path := range []string{"/s/" + p4Token, "/s/" + p4Token + "/metadata", "/s/" + p4Token + "/entries"} {
		if methods := allowedMethods(path); len(methods) != 1 || methods[0] != http.MethodGet {
			t.Errorf("anonymous Share route %s methods = %v", path, methods)
		}
	}
	for _, route := range required {
		result := serve(handler, request(route.method, route.path, nil))
		if result.Code == http.StatusNotFound {
			t.Errorf("required route %s %s returned 404", route.method, route.path)
		}
		assertSecurityHeaders(t, result)
	}
	if methods := allowedMethods("/s/gfs_v1_token"); len(methods) != 1 || methods[0] != http.MethodGet {
		t.Fatalf("anonymous share route methods = %v", methods)
	}
	if methods := allowedMethods("/admin/listeners/http"); len(methods) != 2 || methods[0] != http.MethodGet || methods[1] != http.MethodPut {
		t.Fatalf("HTTP listener control route methods = %v", methods)
	}

	legacy := []string{"/status", "/login", "/logout", "/api/file", "/api/image", "/api/v1/file", "/upload", "/upload/x", "/image", "/image/x", "/explorer", "/video", "/healthz/", "/Healthz", "/auth//login"}
	for _, path := range legacy {
		result := serve(handler, request(http.MethodGet, path, nil))
		if result.Code != http.StatusNotFound || result.Header().Get("Location") != "" {
			t.Errorf("GET %s = %d Location %q", path, result.Code, result.Header().Get("Location"))
		}
	}

	for _, method := range []string{http.MethodHead, http.MethodOptions} {
		result := serve(handler, request(method, "/healthz", nil))
		if result.Code != http.StatusMethodNotAllowed || result.Header().Get("Location") != "" {
			t.Errorf("%s /healthz = %d Location %q", method, result.Code, result.Header().Get("Location"))
		}
		assertSecurityHeaders(t, result)
	}

	for name, r := range map[string]*http.Request{
		"query": request(http.MethodGet, "/healthz?x=1", nil),
		"range": request(http.MethodGet, "/healthz", nil),
	} {
		if name == "range" {
			r.Header.Set("Range", "bytes=0-1")
		}
		result := serve(handler, r)
		if result.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d", name, result.Code)
		}
	}

	insecureBody := &observingReader{data: []byte(`{"username":"admin","password":"password"}`)}
	insecure := httptest.NewRequest(http.MethodPost, "http://app.example/bootstrap", insecureBody)
	insecure.RemoteAddr = "192.0.2.10:1234"
	insecure.Header.Set("Authorization", "Bearer must-not-be-inspected")
	insecure.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "must-not-be-inspected"})
	if result := serve(handler, insecure); result.Code != http.StatusUpgradeRequired || insecureBody.read || authentication.bootstrapCalls != 0 || authentication.sessionCalls != 0 {
		t.Errorf("insecure status = %d body_read=%v bootstrap=%d session=%d", result.Code, insecureBody.read, authentication.bootstrapCalls, authentication.sessionCalls)
	}
	badRemote := request(http.MethodGet, "/healthz", nil)
	badRemote.RemoteAddr = "malformed"
	if result := serve(handler, badRemote); result.Code != http.StatusBadRequest {
		t.Errorf("malformed remote status = %d", result.Code)
	}

	proxy, err := httpsecurity.NewTrustedProxyEvaluator([]string{"192.0.2.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	options := validOptions(t, &fakeAuth{}, &fakeIntake{})
	options.TrustedProxyEvaluator = proxy
	proxied, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	malformed := request(http.MethodGet, "/healthz", nil)
	malformed.Header.Set("Forwarded", "for=bad, for=worse")
	if result := serve(proxied, malformed); result.Code != http.StatusBadRequest {
		t.Errorf("malformed forwarding status = %d", result.Code)
	}
}

func TestHTTPListenerControlUnavailableAndHTTPSPrecedeBodyAndAuthentication(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run("unavailable/"+method, func(t *testing.T) {
			authentication := httpListenerSessionAuth()
			body := &observingReader{data: []byte(`{"address":"must-not-be-read"}`)}
			r := request(method, "/admin/listeners/http", body)
			r.Header.Set("Authorization", "Bearer must-not-be-inspected")
			r.Header.Set("Cookie", authn.SessionCookieName+"=must-not-be-inspected")
			r.URL.RawQuery = "address=must-not-be-inspected"
			result := serve(newHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusNotFound, "not_found", "resource was not found")
			if body.read || authentication.sessionCalls != 0 || authentication.tokenCalls != 0 || authentication.denialCalls != 0 {
				t.Fatalf("unavailable route inspected request: body=%v session=%d token=%d denial=%d", body.read, authentication.sessionCalls, authentication.tokenCalls, authentication.denialCalls)
			}
		})

		t.Run("HTTP/"+method, func(t *testing.T) {
			authentication := httpListenerSessionAuth()
			body := &observingReader{data: []byte(`{"address":"must-not-be-read"}`)}
			r := httptest.NewRequest(method, "http://app.example/admin/listeners/http", body)
			r.RemoteAddr = "192.0.2.10:1234"
			r.Header.Set("Authorization", "Bearer must-not-be-inspected")
			r.Header.Set("Cookie", authn.InsecureHTTPSessionCookieName+"=must-not-be-inspected")
			runtime := &fakeHTTPListenerRuntime{}
			r.Header.Set("Range", "bytes=0-1")
			result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), r)
			assertErrorEnvelope(t, result, http.StatusUpgradeRequired, "https_required", "HTTPS is required")
			if len(result.Header().Values("Set-Cookie")) != 0 {
				t.Fatalf("HTTP route set cookies: %v", result.Header().Values("Set-Cookie"))
			}
			if body.read || authentication.sessionCalls != 0 || authentication.tokenCalls != 0 || authentication.denialCalls != 0 || runtime.prepareCalls != 0 {
				t.Fatalf("HTTP route inspected request: body=%v session=%d token=%d denial=%d prepare=%d", body.read, authentication.sessionCalls, authentication.tokenCalls, authentication.denialCalls, runtime.prepareCalls)
			}
		})
	}
}

func TestGetHTTPListenerControlDelegatesAdminSessionAndLimitsOutput(t *testing.T) {
	updatedAt := time.Date(2026, time.August, 11, 12, 13, 14, 123000000, time.UTC)
	stateCalls := 0
	authentication := httpListenerSessionAuth()
	authentication.httpListenerState = func(context.Context, authn.Actor) (authn.HTTPListenerState, error) {
		stateCalls++
		return authn.HTTPListenerState{
			ContractVersion: authn.HTTPListenerContractVersion,
			OperatorBinding: "tcp://0.0.0.0:8080 secret-address",
			DesiredState:    authn.HTTPListenerEnabled,
			StateVersion:    42,
			UpdatedAt:       updatedAt,
		}, nil
	}
	runtime := &fakeHTTPListenerRuntime{effective: authn.HTTPListenerDisabled}
	r := request(http.MethodGet, "/admin/listeners/http", nil)
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), r)
	if result.Code != http.StatusOK {
		t.Fatalf("GET listener status = %d body=%s", result.Code, result.Body.String())
	}
	var response map[string]interface{}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{
		"contract_version": float64(1), "desired_state": "enabled", "effective_state": "disabled",
		"state_version": "42", "updated_at": updatedAt.Format(time.RFC3339Nano), "controllable": true,
	}
	if len(response) != len(want) {
		t.Fatalf("GET listener fields = %#v", response)
	}
	for field, value := range want {
		if response[field] != value {
			t.Errorf("GET listener %s = %#v, want %#v", field, response[field], value)
		}
	}
	if strings.Contains(result.Body.String(), "operator") || strings.Contains(result.Body.String(), "address") || strings.Contains(result.Body.String(), "0.0.0.0") {
		t.Fatalf("GET listener leaked operator binding: %s", result.Body.String())
	}
	if authentication.sessionCalls != 1 || authentication.tokenCalls != 0 || stateCalls != 1 {
		t.Fatalf("GET listener delegation: session=%d token=%d state=%d", authentication.sessionCalls, authentication.tokenCalls, stateCalls)
	}
	permissionAuth := httpListenerSessionAuth()
	permissionAuth.httpListenerState = func(context.Context, authn.Actor) (authn.HTTPListenerState, error) {
		return authn.HTTPListenerState{}, authn.ErrPermissionDenied
	}
	permissionRequest := request(http.MethodGet, "/admin/listeners/http", nil)
	permissionRequest.Header.Set("Cookie", authn.SessionCookieName+"=session")
	assertErrorEnvelope(t, serve(newHTTPListenerHandler(t, permissionAuth, runtime, nil), permissionRequest), http.StatusForbidden, "permission_denied", "permission was denied")

	bearer := request(http.MethodGet, "/admin/listeners/http", nil)
	bearer.Header.Set("Authorization", "Bearer gfp_v1_rejected")
	rejected := serve(newHTTPListenerHandler(t, authentication, runtime, nil), bearer)
	assertErrorEnvelope(t, rejected, http.StatusUnauthorized, "authentication_failed", "authentication failed")
	if authentication.tokenCalls != 0 || stateCalls != 1 {
		t.Fatalf("bearer reached listener authority: token=%d state=%d", authentication.tokenCalls, stateCalls)
	}

	withBody := request(http.MethodGet, "/admin/listeners/http", strings.NewReader(`{}`))
	withBody.Header.Set("Cookie", authn.SessionCookieName+"=session")
	assertErrorEnvelope(t, serve(newHTTPListenerHandler(t, authentication, runtime, nil), withBody), http.StatusBadRequest, "invalid_request", "request is not valid")
	if stateCalls != 1 {
		t.Fatalf("GET with body reached authority %d times", stateCalls)
	}
}

func TestPutHTTPListenerControlAuthenticatesOriginAndCSRFFirst(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*http.Request)
	}{
		{name: "origin", prepare: func(r *http.Request) {
			r.Header.Del("Origin")
		}},
		{name: "CSRF", prepare: func(r *http.Request) {
			r.Header.Set("X-CSRF-Token", "different")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			authentication := httpListenerSessionAuth()
			body := &observingReader{data: []byte(`{"address":"must-not-be-read"}`)}
			r := httpListenerPUT(body)
			test.prepare(r)
			runtime := &fakeHTTPListenerRuntime{}
			result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), r)
			if result.Code != http.StatusForbidden {
				t.Fatalf("%s rejection = %d body=%s", test.name, result.Code, result.Body.String())
			}
			if body.read || runtime.prepareCalls != 0 {
				t.Fatalf("%s rejection read body=%v prepare=%d", test.name, body.read, runtime.prepareCalls)
			}
			if test.name == "origin" && authentication.sessionCalls != 0 {
				t.Fatalf("origin rejection authenticated session %d times", authentication.sessionCalls)
			}
		})
	}

	t.Run("over 8 KiB", func(t *testing.T) {
		authentication := httpListenerSessionAuth()
		runtime := &fakeHTTPListenerRuntime{}
		result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), httpListenerPUT(strings.NewReader(`{"contract_version":1,"desired_state":"enabled","expected_version":"7","current_password":"`+strings.Repeat("x", 8<<10)+`","risk_confirmation":"`+authn.HTTPListenerEnableRiskConfirmation+`"}`)))
		assertErrorEnvelope(t, result, http.StatusRequestEntityTooLarge, "payload_too_large", "request payload is too large")
		if runtime.prepareCalls != 0 {
			t.Fatalf("oversized request prepared transition %d times", runtime.prepareCalls)
		}
	})
}

func TestPutHTTPListenerControlRejectsBearerBeforeBody(t *testing.T) {
	authentication := httpListenerSessionAuth()
	body := &observingReader{data: []byte(`{"address":"must-not-be-read"}`)}
	r := request(http.MethodPut, "/admin/listeners/http", body)
	r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
	runtime := &fakeHTTPListenerRuntime{}
	result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), r)
	assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
	if body.read || authentication.tokenCalls != 0 || runtime.prepareCalls != 0 {
		t.Fatalf("PUT bearer inspected body or delegated: body=%v token=%d prepare=%d", body.read, authentication.tokenCalls, runtime.prepareCalls)
	}
}

func TestPutHTTPListenerControlStrictBody(t *testing.T) {
	valid := `{"contract_version":1,"desired_state":"enabled","expected_version":"7","current_password":"correct horse battery staple","risk_confirmation":"` + authn.HTTPListenerEnableRiskConfirmation + `"}`
	tests := []struct {
		name string
		body string
	}{
		{name: "unknown address", body: strings.TrimSuffix(valid, "}") + `,"address":"0.0.0.0"}`},
		{name: "duplicate", body: strings.Replace(valid, `"contract_version":1`, `"contract_version":1,"contract_version":1`, 1)},
		{name: "null contract", body: strings.Replace(valid, `"contract_version":1`, `"contract_version":null`, 1)},
		{name: "wrong contract", body: strings.Replace(valid, `"contract_version":1`, `"contract_version":2`, 1)},
		{name: "noncanonical version", body: strings.Replace(valid, `"expected_version":"7"`, `"expected_version":"07"`, 1)},
		{name: "numeric version", body: strings.Replace(valid, `"expected_version":"7"`, `"expected_version":7`, 1)},
		{name: "null password", body: strings.Replace(valid, `"current_password":"correct horse battery staple"`, `"current_password":null`, 1)},
		{name: "wrong risk", body: strings.Replace(valid, authn.HTTPListenerEnableRiskConfirmation, authn.HTTPListenerDisableRiskConfirmation, 1)},
		{name: "unknown desired", body: strings.Replace(valid, `"desired_state":"enabled"`, `"desired_state":"enable"`, 1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setCalls := 0
			authentication := httpListenerSessionAuth()
			authentication.setHTTPListener = func(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
				setCalls++
				return authn.HTTPListenerControlResult{}, nil
			}
			runtime := &fakeHTTPListenerRuntime{}
			result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), httpListenerPUT(strings.NewReader(test.body)))
			assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
			if runtime.prepareCalls != 0 || setCalls != 0 {
				t.Fatalf("invalid request reached mutation: prepare=%d set=%d", runtime.prepareCalls, setCalls)
			}
		})
	}
}

func TestPutHTTPListenerControlTransitionAndRotatedCredentials(t *testing.T) {
	now := time.Now().UTC()
	state := authn.HTTPListenerState{
		ContractVersion: authn.HTTPListenerContractVersion, DesiredState: authn.HTTPListenerEnabled,
		StateVersion: 8, UpdatedAt: now,
	}
	body := `{"contract_version":1,"desired_state":"enabled","expected_version":"7","current_password":"correct horse battery staple","risk_confirmation":"` + authn.HTTPListenerEnableRiskConfirmation + `"}`

	t.Run("prepare failure", func(t *testing.T) {
		setCalls := 0
		authentication := httpListenerSessionAuth()
		authentication.setHTTPListener = func(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
			setCalls++
			return authn.HTTPListenerControlResult{}, nil
		}
		runtime := &fakeHTTPListenerRuntime{prepareErr: errors.New("bind failed")}
		result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), httpListenerPUT(strings.NewReader(body)))
		assertErrorEnvelope(t, result, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable")
		if runtime.prepareCalls != 1 || setCalls != 0 {
			t.Fatalf("prepare failure: prepare=%d set=%d", runtime.prepareCalls, setCalls)
		}
	})

	t.Run("wrong password aborts", func(t *testing.T) {
		transition := &fakeHTTPListenerTransition{}
		authentication := httpListenerSessionAuth()
		authentication.setHTTPListener = func(_ context.Context, _ authn.Actor, request authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
			if string(request.CurrentPassword) != "correct horse battery staple" || request.ExpectedVersion != 7 || request.DesiredState != authn.HTTPListenerEnabled || request.RiskConfirmation != authn.HTTPListenerEnableRiskConfirmation || request.Audit.Source != authn.SourceWeb {
				t.Fatalf("SetHTTPListenerControl request = %#v", request)
			}
			return authn.HTTPListenerControlResult{}, authn.ErrReauthenticationFailed
		}
		runtime := &fakeHTTPListenerRuntime{transition: transition}
		result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), httpListenerPUT(strings.NewReader(body)))
		assertErrorEnvelope(t, result, http.StatusUnauthorized, "reauthentication_failed", "reauthentication failed")
		if transition.abortCalls != 1 || transition.commitCalls != 0 {
			t.Fatalf("wrong password transition: abort=%d commit=%d", transition.abortCalls, transition.commitCalls)
		}
	})

	t.Run("authentication panic aborts", func(t *testing.T) {
		transition := &fakeHTTPListenerTransition{}
		authentication := httpListenerSessionAuth()
		authentication.setHTTPListener = func(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
			panic("private listener authentication state")
		}
		runtime := &fakeHTTPListenerRuntime{transition: transition}
		result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), httpListenerPUT(strings.NewReader(body)))
		assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		if transition.abortCalls != 1 || transition.commitCalls != 0 || strings.Contains(result.Body.String(), "authentication") {
			t.Fatalf("panic transition/body: abort=%d commit=%d body=%q", transition.abortCalls, transition.commitCalls, result.Body.String())
		}
	})

	t.Run("runtime commit panic aborts", func(t *testing.T) {
		transition := &fakeHTTPListenerTransition{onCommit: func() { panic("private runtime listener state") }}
		authentication := httpListenerSessionAuth()
		authentication.setHTTPListener = func(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
			return authn.HTTPListenerControlResult{State: state}, nil
		}
		runtime := &fakeHTTPListenerRuntime{transition: transition}
		result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), httpListenerPUT(strings.NewReader(body)))
		assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		if transition.abortCalls != 1 || transition.commitCalls != 1 || strings.Contains(result.Body.String(), "runtime") {
			t.Fatalf("commit panic transition/body: abort=%d commit=%d body=%q", transition.abortCalls, transition.commitCalls, result.Body.String())
		}
	})

	for _, test := range []struct {
		name      string
		commitErr error
		status    int
	}{
		{name: "success", status: http.StatusOK},
		{name: "commit failure", commitErr: errors.New("activate failed"), status: http.StatusServiceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			runtime := &fakeHTTPListenerRuntime{effective: authn.HTTPListenerDisabled}
			transition := &fakeHTTPListenerTransition{commitErr: test.commitErr, onCommit: func() {
				if test.commitErr == nil {
					runtime.effective = authn.HTTPListenerEnabled
				}
			}}
			runtime.transition = transition
			authentication := httpListenerSessionAuth()
			authentication.setHTTPListener = func(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
				return authn.HTTPListenerControlResult{State: state, SessionCredentials: authn.SessionCredentials{
					Credential: "gfs_v1_rotated", ExpiresAt: now.Add(time.Hour), CSRFToken: "rotated-csrf",
				}}, nil
			}
			result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), httpListenerPUT(strings.NewReader(body)))
			if test.status == http.StatusOK {
				if result.Code != http.StatusOK {
					t.Fatalf("successful PUT = %d body=%s", result.Code, result.Body.String())
				}
				var response map[string]interface{}
				if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
					t.Fatal(err)
				}
				if len(response) != 7 || response["csrf_token"] != "rotated-csrf" || response["effective_state"] != "enabled" || response["state_version"] != "8" {
					t.Fatalf("successful PUT response = %#v", response)
				}
			} else {
				assertErrorEnvelope(t, result, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable")
			}
			cookies := result.Result().Cookies()
			if len(cookies) != 2 {
				t.Fatalf("rotated cookies = %#v", cookies)
			}
			seen := map[string]bool{}
			for _, cookie := range cookies {
				seen[cookie.Name] = true
				if !cookie.Secure || cookie.Path != "/" || cookie.Domain != "" || cookie.SameSite != http.SameSiteStrictMode {
					t.Errorf("rotated cookie attributes = %#v", cookie)
				}
			}
			if !seen[authn.SessionCookieName] || !seen[csrfCookieName] || transition.commitCalls != 1 || transition.abortCalls != 0 {
				t.Fatalf("rotated result: cookies=%v commit=%d abort=%d", seen, transition.commitCalls, transition.abortCalls)
			}
		})

	}

	t.Run("version conflict aborts", func(t *testing.T) {
		transition := &fakeHTTPListenerTransition{}
		authentication := httpListenerSessionAuth()
		authentication.setHTTPListener = func(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
			return authn.HTTPListenerControlResult{}, authn.ErrNoChange
		}
		runtime := &fakeHTTPListenerRuntime{transition: transition}
		result := serve(newHTTPListenerHandler(t, authentication, runtime, nil), httpListenerPUT(strings.NewReader(body)))
		assertErrorEnvelope(t, result, http.StatusConflict, "conflict", "request conflicts with current state")
		if transition.abortCalls != 1 || transition.commitCalls != 0 {
			t.Fatalf("conflict transition: abort=%d commit=%d", transition.abortCalls, transition.commitCalls)
		}
	})
}

func TestPutHTTPListenerControlReauthenticationRateLimit(t *testing.T) {
	limiter := &operationRateLimiter{denied: RateLimitPasswordReauthentication, retryAfter: 9 * time.Second}
	authentication := httpListenerSessionAuth()
	setCalls := 0
	authentication.setHTTPListener = func(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error) {
		setCalls++
		return authn.HTTPListenerControlResult{}, nil
	}
	runtime := &fakeHTTPListenerRuntime{}
	body := &observingReader{data: []byte(`{"must":"not be read"}`)}
	result := serve(newHTTPListenerHandler(t, authentication, runtime, limiter), httpListenerPUT(body))
	assertRateLimited(t, result)
	if result.Header().Get("Retry-After") != "9" || body.read || runtime.prepareCalls != 0 || setCalls != 0 {
		t.Fatalf("reauth rate limit: retry=%q body=%v prepare=%d set=%d", result.Header().Get("Retry-After"), body.read, runtime.prepareCalls, setCalls)
	}
	if len(limiter.calls) != 2 || limiter.calls[0] != RateLimitSessionAuthentication || limiter.calls[1] != RateLimitPasswordReauthentication {
		t.Fatalf("reauth limiter calls = %v", limiter.calls)
	}
}

func TestPasswordReauthenticationRateLimitPolicy(t *testing.T) {
	policy, ok := policyFor(RateLimitPasswordReauthentication)
	if !ok || policy.clientTokens != 5 || policy.globalTokens != 100 {
		t.Fatalf("password reauthentication policy = %#v valid=%v", policy, ok)
	}

	clock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	clientLimiter, err := newLocalRateLimiter(clock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 5; attempt++ {
		if allowed, _ := clientLimiter.Allow(net.ParseIP("192.0.2.10"), RateLimitPasswordReauthentication); !allowed {
			t.Fatalf("per-IP reauthentication attempt %d denied", attempt)
		}
	}
	if allowed, retry := clientLimiter.Allow(net.ParseIP("192.0.2.10"), RateLimitPasswordReauthentication); allowed || retry <= 0 {
		t.Fatalf("per-IP reauthentication overflow = %v retry=%v", allowed, retry)
	}

	globalLimiter, err := newLocalRateLimiter(clock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 100; attempt++ {
		ip := net.ParseIP(fmt.Sprintf("2001:db8:%x::1", attempt))
		if allowed, _ := globalLimiter.Allow(ip, RateLimitPasswordReauthentication); !allowed {
			t.Fatalf("global reauthentication attempt %d denied", attempt)
		}
	}
	if allowed, retry := globalLimiter.Allow(net.ParseIP("2001:db8:ffff::1"), RateLimitPasswordReauthentication); allowed || retry <= 0 {
		t.Fatalf("global reauthentication overflow = %v retry=%v", allowed, retry)
	}
}

func TestSetupStatusIsStableNoStoreJSON(t *testing.T) {
	status := authn.InstallationStatus{SetupAvailable: true}
	authentication := &fakeAuth{installationStatus: func(context.Context) (authn.InstallationStatus, error) {
		return status, nil
	}}
	handler := newHandler(t, authentication, &fakeIntake{})

	result := serve(handler, request(http.MethodGet, "/setup/status", nil))
	if result.Code != http.StatusOK || result.Body.String() != "{\"installed\":false,\"setup_available\":true}\n" {
		t.Fatalf("uninstalled setup status = %d %q", result.Code, result.Body.String())
	}
	assertSecurityHeaders(t, result)

	status = authn.InstallationStatus{Installed: true}
	result = serve(handler, request(http.MethodGet, "/setup/status", nil))
	if result.Code != http.StatusOK || result.Body.String() != "{\"installed\":true,\"setup_available\":false}\n" {
		t.Fatalf("installed setup status = %d %q", result.Code, result.Body.String())
	}
	if authentication.statusCalls != 2 || authentication.bootstrapCalls != 0 || authentication.denialCalls != 0 {
		t.Fatalf("status calls=%d bootstrap=%d denials=%d", authentication.statusCalls, authentication.bootstrapCalls, authentication.denialCalls)
	}
}

func TestAuthorityRejectedBeforeBodyAndCredentials(t *testing.T) {
	authentication := &fakeAuth{}
	handler := newHandler(t, authentication, &fakeIntake{})
	body := &observingReader{data: []byte(`{"username":"admin"}`)}
	r := httptest.NewRequest(http.MethodPost, "https://unknown.example/bootstrap", body)
	r.RemoteAddr = "192.0.2.10:1234"
	result := serve(handler, r)
	if result.Code != http.StatusMisdirectedRequest || body.read || authentication.bootstrapCalls != 0 || authentication.sessionCalls != 0 {
		t.Fatalf("unknown Host = status %d body_read=%v bootstrap=%d session=%d", result.Code, body.read, authentication.bootstrapCalls, authentication.sessionCalls)
	}

	malformed := request(http.MethodGet, "/healthz", nil)
	malformed.Host = "FILES.example"
	if result := serve(handler, malformed); result.Code != http.StatusBadRequest {
		t.Fatalf("malformed Host status = %d", result.Code)
	}
}

func TestMultiHostOriginUsesCurrentAuthority(t *testing.T) {
	policy, err := httpsecurity.NewHostPolicy(httpsecurity.HostPolicyAllowlist, []string{"app.example", "second.example"})
	if err != nil {
		t.Fatal(err)
	}
	var binding authn.BrowserBinding
	authentication := &fakeAuth{
		beginBinding: func(value authn.BrowserBinding) { binding = value },
		begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
			expires := time.Now().Add(time.Hour)
			return authn.SessionCredentials{Credential: "preauth", ExpiresAt: expires, CSRFToken: "csrf", Session: authn.SessionPrincipal{AbsoluteExpiresAt: expires}}, nil
		},
		bootstrap: func(context.Context, authn.BootstrapNetworkRequest) (authn.User, error) {
			return authn.User{ID: 1, Username: "admin", Role: authn.RoleAdmin, CreatedAt: time.Now()}, nil
		},
	}
	options := validOptions(t, authentication, &fakeIntake{})
	options.HostPolicy = policy
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}

	mismatch := request(http.MethodPost, "/auth/login/begin", nil)
	mismatch.Host = "second.example"
	mismatch.Header.Set("Origin", "https://app.example")
	mismatch.Header.Set("Sec-Fetch-Site", "same-origin")
	if result := serve(handler, mismatch); result.Code != http.StatusForbidden || authentication.beginCalls != 0 {
		t.Fatalf("mismatched current Origin = %d calls=%d", result.Code, authentication.beginCalls)
	}

	matched := request(http.MethodPost, "/auth/login/begin", nil)
	matched.Host = "second.example"
	matched.Header.Set("Origin", "https://second.example")
	matched.Header.Set("Sec-Fetch-Site", "same-origin")
	if result := serve(handler, matched); result.Code != http.StatusCreated || binding.Origin != "https://second.example" {
		t.Fatalf("matched current Origin = %d binding=%q", result.Code, binding.Origin)
	}

	secret := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	bootstrap := request(http.MethodPost, "/bootstrap", strings.NewReader(fmt.Sprintf(`{"username":"admin","password":"password","bootstrap_secret":%q}`, secret)))
	bootstrap.Host = "second.example"
	bootstrap.Header.Set("Content-Type", "application/json")
	bootstrap.Header.Set("Origin", "https://second.example")
	bootstrap.Header.Set("Sec-Fetch-Site", "same-origin")
	if result := serve(handler, bootstrap); result.Code != http.StatusCreated || authentication.bootstrapCalls != 1 {
		t.Fatalf("dynamic bootstrap Origin = %d calls=%d body=%s", result.Code, authentication.bootstrapCalls, result.Body.String())
	}
}

func TestHTTPFullCookiesHeaderAndHTTPSIsolation(t *testing.T) {
	expires := time.Now().Add(time.Hour)
	denialReason := ""
	createShareCalls := 0
	authentication := &fakeAuth{begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
		return authn.SessionCredentials{Credential: "http-preauth", ExpiresAt: expires, CSRFToken: "http-csrf", Session: authn.SessionPrincipal{AbsoluteExpiresAt: expires}}, nil
	}, login: func(_ context.Context, request authn.LoginRequest) (authn.SessionCredentials, error) {
		if request.PreAuthCookie != "http-preauth" || request.PreAuthCSRF != "http-csrf" || request.Binding.Origin != "http://app.example" {
			t.Fatalf("HTTP login request = %#v", request)
		}
		return authn.SessionCredentials{Credential: "http-session", ExpiresAt: expires, CSRFToken: "http-session-csrf", Session: authn.SessionPrincipal{UserID: 1, Username: "admin", Role: authn.RoleAdmin, AbsoluteExpiresAt: expires}}, nil
	}, authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{Actor: authn.Actor{}}, nil
	}, verifyCSRF: func(_ context.Context, _ authn.Actor, token string) error {
		if token != "http-session-csrf" {
			return authn.ErrCSRF
		}
		return nil
	}, createShareV2: func(_ context.Context, _ authn.Actor, request authn.CreateShareV2Request) (authn.ShareV2Credentials, error) {
		createShareCalls++
		return authn.ShareV2Credentials{Token: p4Token, Metadata: authn.ShareV2Management{ID: 9, TargetType: authn.ShareV2TargetResource, TargetID: request.TargetID}}, nil
	}, recordDenial: func(_ context.Context, request authn.AuthenticationDenialRequest) error {
		denialReason = request.Reason
		return nil
	}}
	options := validOptions(t, authentication, &fakeIntake{})
	options.HTTPAccessFull = true
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "http://app.example/auth/login/begin", nil)
	r.RemoteAddr = "192.0.2.10:1234"
	r.Header.Set("Origin", "http://app.example")
	result := serve(handler, r)
	if result.Code != http.StatusCreated || result.Header().Get("X-GFP-Insecure-Transport") != "true" || result.Header().Get("Strict-Transport-Security") != "" {
		t.Fatalf("HTTP begin = %d insecure=%q HSTS=%q begin=%d session=%d denial=%q body=%s", result.Code, result.Header().Get("X-GFP-Insecure-Transport"), result.Header().Get("Strict-Transport-Security"), authentication.beginCalls, authentication.sessionCalls, denialReason, result.Body.String())
	}
	cookies := result.Result().Cookies()
	if len(cookies) != 2 || cookies[0].Name != authn.InsecureHTTPSessionCookieName || cookies[1].Name != insecureCSRFCookieName || cookies[0].Secure || cookies[1].Secure || !cookies[0].HttpOnly || cookies[1].HttpOnly {
		t.Fatalf("HTTP cookies = %#v", cookies)
	}
	login := httptest.NewRequest(http.MethodPost, "http://app.example/auth/login", strings.NewReader(`{"username":"admin","password":"password"}`))
	login.RemoteAddr = "192.0.2.10:1234"
	login.Header.Set("Content-Type", "application/json")
	login.Header.Set("Origin", "http://app.example")
	login.Header.Set("X-CSRF-Token", "http-csrf")
	login.AddCookie(cookies[0])
	login.AddCookie(cookies[1])
	loginResult := serve(handler, login)
	if loginResult.Code != http.StatusOK || authentication.loginCalls != 1 {
		t.Fatalf("HTTP browser login = %d calls=%d body=%s", loginResult.Code, authentication.loginCalls, loginResult.Body.String())
	}
	loginCookies := loginResult.Result().Cookies()
	if len(loginCookies) != 2 || loginCookies[0].Name != authn.InsecureHTTPSessionCookieName || loginCookies[0].Value != "http-session" || loginCookies[1].Name != insecureCSRFCookieName || loginCookies[1].Value != "http-session-csrf" {
		t.Fatalf("HTTP login cookies = %#v", loginCookies)
	}
	shareBody := `{"target_type":"resource","target_id":7,"expires_at":"2030-01-01T00:00:00Z","max_downloads":null}`
	createShare := httptest.NewRequest(http.MethodPost, "http://app.example/api/v1/shares", strings.NewReader(shareBody))
	createShare.RemoteAddr = "192.0.2.10:1234"
	createShare.Header.Set("Content-Type", "application/json")
	createShare.Header.Set("Origin", "http://app.example")
	createShare.Header.Set("X-CSRF-Token", "http-session-csrf")
	createShare.AddCookie(loginCookies[0])
	createShare.AddCookie(loginCookies[1])
	if created := serve(handler, createShare); created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"detail_url":"http://app.example/s/`+p4Token+`"`) {
		t.Fatalf("HTTP state change = %d body=%s", created.Code, created.Body.String())
	}
	for _, test := range []struct {
		name       string
		headers    []string
		csrfCookie string
	}{
		{name: "missing header", csrfCookie: "http-session-csrf"},
		{name: "missing cookie", headers: []string{"http-session-csrf"}},
		{name: "mismatched header and cookie", headers: []string{"different"}, csrfCookie: "http-session-csrf"},
		{name: "duplicate header", headers: []string{"http-session-csrf", "http-session-csrf"}, csrfCookie: "http-session-csrf"},
		{name: "cryptographically invalid", headers: []string{"invalid"}, csrfCookie: "invalid"},
	} {
		t.Run("HTTP CSRF "+test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://app.example/api/v1/shares", strings.NewReader(shareBody))
			r.RemoteAddr = "192.0.2.10:1234"
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", "http://app.example")
			for _, value := range test.headers {
				r.Header.Add("X-CSRF-Token", value)
			}
			r.AddCookie(loginCookies[0])
			if test.csrfCookie != "" {
				r.AddCookie(&http.Cookie{Name: insecureCSRFCookieName, Value: test.csrfCookie})
			}
			if rejected := serve(handler, r); rejected.Code != http.StatusForbidden {
				t.Fatalf("HTTP invalid CSRF status = %d body=%s", rejected.Code, rejected.Body.String())
			}
		})
	}
	if createShareCalls != 1 {
		t.Fatalf("HTTP create Share calls = %d, want 1", createShareCalls)
	}

	crossSite := httptest.NewRequest(http.MethodPost, "http://app.example/auth/login/begin", nil)
	crossSite.RemoteAddr = "192.0.2.10:1234"
	crossSite.Header.Set("Origin", "http://app.example")
	crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	if rejected := serve(handler, crossSite); rejected.Code != http.StatusForbidden {
		t.Fatalf("HTTP cross-site Fetch Metadata status = %d", rejected.Code)
	}

	ui := httptest.NewRequest(http.MethodGet, "http://app.example/", nil)
	ui.RemoteAddr = "192.0.2.10:1234"
	uiResult := serve(handler, ui)
	if uiResult.Code != http.StatusOK || uiResult.Header().Get("X-GFP-Insecure-Transport") != "true" || !strings.Contains(uiResult.Body.String(), "insecure-transport-warning") {
		t.Fatalf("HTTP UI = %d header=%q", uiResult.Code, uiResult.Header().Get("X-GFP-Insecure-Transport"))
	}

	before := authentication.sessionCalls
	httpsSession := request(http.MethodGet, "/auth/session", nil)
	httpsSession.AddCookie(cookies[0])
	httpsSession.AddCookie(cookies[1])
	if result := serve(handler, httpsSession); result.Code != http.StatusUnauthorized || authentication.sessionCalls != before {
		t.Fatalf("HTTP cookies on HTTPS = %d auth calls=%d", result.Code, authentication.sessionCalls-before)
	}

	httpSession := httptest.NewRequest(http.MethodGet, "http://app.example/auth/session", nil)
	httpSession.RemoteAddr = "192.0.2.10:1234"
	httpSession.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "https-session"})
	httpSession.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "https-csrf"})
	if result := serve(handler, httpSession); result.Code != http.StatusUnauthorized || authentication.sessionCalls != before {
		t.Fatalf("HTTPS cookies on HTTP = %d auth calls=%d", result.Code, authentication.sessionCalls-before)
	}
}

func TestSessionCookieLifetimeUsesApplicationClock(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	r := request(http.MethodPost, "/auth/login/begin", nil)
	authority := httpsecurity.RequestAuthority{
		ClientIP: net.ParseIP("192.0.2.10"), Scheme: "https", Host: "app.example",
		Authority: "app.example", Origin: "https://app.example",
	}
	r = r.WithContext(context.WithValue(r.Context(), requestAuthorityContextKey{}, authority))
	credentials := authn.SessionCredentials{
		Credential: "preauth", ExpiresAt: now.Add(1500 * time.Millisecond), CSRFToken: "csrf",
		Cookie: http.Cookie{MaxAge: 3600},
	}
	result := httptest.NewRecorder()
	if !setSessionCookies(result, r, credentials, now) {
		t.Fatal("setSessionCookies() rejected valid credentials")
	}
	cookies := result.Result().Cookies()
	if len(cookies) != 2 || cookies[0].MaxAge != 1 || cookies[1].MaxAge != 1 {
		t.Fatalf("cookie Max-Age = %#v, want one second from application clock", cookies)
	}

	expired := httptest.NewRecorder()
	credentials.ExpiresAt = now
	if setSessionCookies(expired, r, credentials, now) || len(expired.Header().Values("Set-Cookie")) != 0 {
		t.Fatalf("expired credentials issued cookies: %v", expired.Header().Values("Set-Cookie"))
	}
}

func TestShareURLUsesVerifiedRequestAuthority(t *testing.T) {
	policy, err := httpsecurity.NewHostPolicy(httpsecurity.HostPolicyAllowlist, []string{"app.example", "second.example:8443"})
	if err != nil {
		t.Fatal(err)
	}
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		createShareV2: func(_ context.Context, _ authn.Actor, request authn.CreateShareV2Request) (authn.ShareV2Credentials, error) {
			return authn.ShareV2Credentials{Token: p4Token, Metadata: authn.ShareV2Management{ID: 9, TargetType: authn.ShareV2TargetResource, TargetID: request.TargetID}}, nil
		},
	}
	options := validOptions(t, authentication, &fakeIntake{})
	options.HostPolicy = policy
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	r := request(http.MethodPost, "/api/v1/shares", strings.NewReader(`{"target_type":"resource","target_id":7,"expires_at":"2030-01-01T00:00:00Z","max_downloads":null}`))
	r.Host = "second.example:8443"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	r.Header.Set("X-CSRF-Token", "csrf")
	r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "csrf"})
	r.Header.Set("Origin", "https://second.example:8443")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	result := serve(handler, r)
	if result.Code != http.StatusCreated || !strings.Contains(result.Body.String(), `"detail_url":"https://second.example:8443/s/`+p4Token+`"`) {
		t.Fatalf("share response = %d %s", result.Code, result.Body.String())
	}
}

func TestUIReadinessAndResourceQueryPolicy(t *testing.T) {
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		listResources: func(_ context.Context, _ authn.Actor, beforeID int64, limit int) (authn.ResourcePage, error) {
			if beforeID != 9 || limit != 3 {
				t.Fatalf("resource page = before %d limit %d", beforeID, limit)
			}
			return authn.ResourcePage{Resources: []authn.Resource{{ID: 8, OriginalFilename: "public.txt"}}}, nil
		},
	}
	options := validOptions(t, authentication, &fakeIntake{})
	readyErr := error(nil)
	options.Ready = func(context.Context) error { return readyErr }
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct{ path, contentType string }{
		{path: "/", contentType: "text/html; charset=utf-8"},
		{path: "/assets/app.css", contentType: "text/css; charset=utf-8"},
		{path: "/assets/app.js", contentType: "text/javascript; charset=utf-8"},
		{path: "/assets/vue.css", contentType: "text/css; charset=utf-8"},
		{path: "/assets/vue.js", contentType: "text/javascript; charset=utf-8"},
	} {
		result := serve(handler, request(http.MethodGet, test.path, nil))
		if result.Code != http.StatusOK || result.Header().Get("Content-Type") != test.contentType || result.Header().Get(httpsecurity.RequestIDHeader) == "" {
			t.Fatalf("GET %s = %d Content-Type %q Request-ID %q", test.path, result.Code, result.Header().Get("Content-Type"), result.Header().Get(httpsecurity.RequestIDHeader))
		}
		csp := result.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") || result.Header().Get("Strict-Transport-Security") != httpsecurity.StrictTransportPolicy {
			t.Fatalf("UI security headers for %s: CSP=%q HSTS=%q", test.path, csp, result.Header().Get("Strict-Transport-Security"))
		}
	}
	if result := serve(handler, request(http.MethodGet, "/?x=1", nil)); result.Code != http.StatusBadRequest {
		t.Fatalf("UI query status = %d", result.Code)
	}
	if result := serve(handler, request(http.MethodGet, "/readyz", nil)); result.Code != http.StatusNoContent {
		t.Fatalf("ready status = %d body=%s", result.Code, result.Body.String())
	}
	readyErr = errors.New("private database path")
	result := serve(handler, request(http.MethodGet, "/readyz", nil))
	assertErrorEnvelope(t, result, http.StatusServiceUnavailable, "service_unavailable", "service is not ready")
	if strings.Contains(result.Body.String(), "database") {
		t.Fatalf("readiness leaked internal error: %s", result.Body.String())
	}

	valid := request(http.MethodGet, "/resources?before_id=9&limit=3", nil)
	valid.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	if result := serve(handler, valid); result.Code != http.StatusOK || strings.Contains(result.Body.String(), "storage_key") {
		t.Fatalf("valid resource query = %d %s", result.Code, result.Body.String())
	}
	for _, query := range []string{
		"?", "?before_id=", "?before_id=0", "?before_id=01", "?before_id=1&before_id=2",
		"?limit=0", "?limit=101", "?limit=01", "?unknown=1", "?before_id=1%30",
	} {
		r := request(http.MethodGet, "/resources"+query, nil)
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
		if result := serve(handler, r); result.Code != http.StatusBadRequest {
			t.Errorf("resource query %q = %d body=%s", query, result.Code, result.Body.String())
		}
	}
}

func TestCreateShareCapacityIsConflictWithoutCapabilityLeak(t *testing.T) {
	const token = p4Token
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		createShareV2: func(context.Context, authn.Actor, authn.CreateShareV2Request) (authn.ShareV2Credentials, error) {
			return authn.ShareV2Credentials{Token: token}, authn.ErrShareCapacity
		},
	}
	r := request(http.MethodPost, "/api/v1/shares", strings.NewReader(`{"target_type":"resource","target_id":7,"expires_at":"2030-01-01T00:00:00Z","max_downloads":null}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	r.Header.Set("X-CSRF-Token", "csrf")
	browser(r)
	result := serve(newHandler(t, authentication, &fakeIntake{}), r)
	assertErrorEnvelope(t, result, http.StatusConflict, "conflict", "request conflicts with current state")
	if result.Header().Get("Retry-After") != "" || strings.Contains(result.Body.String(), token) {
		t.Fatalf("Share capacity response Retry-After=%q body=%s", result.Header().Get("Retry-After"), result.Body.String())
	}
}

func TestSessionRecoveryRequiresVerifiedCSRFCookie(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	verified := ""
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{
				UserID: 4, Username: "owner", Role: authn.RoleUser,
				IdleExpiresAt: now.Add(time.Minute), AbsoluteExpiresAt: now.Add(time.Hour),
			}, nil
		},
		verifyCSRF: func(_ context.Context, _ authn.Actor, token string) error {
			verified = token
			if token != "recovered-csrf" {
				return authn.ErrCSRF
			}
			return nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})
	r := request(http.MethodGet, "/auth/session", nil)
	r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "recovered-csrf"})
	result := serve(handler, r)
	if result.Code != http.StatusOK || verified != "recovered-csrf" || !strings.Contains(result.Body.String(), `"username":"owner"`) || !strings.Contains(result.Body.String(), "absolute_expires_at") {
		t.Fatalf("session recovery = %d verified=%q body=%s", result.Code, verified, result.Body.String())
	}

	for _, cookies := range [][]http.Cookie{
		{{Name: authn.SessionCookieName, Value: "session"}},
		{{Name: authn.SessionCookieName, Value: "session"}, {Name: csrfCookieName, Value: "wrong"}},
		{{Name: authn.SessionCookieName, Value: "session"}, {Name: csrfCookieName, Value: "recovered-csrf"}, {Name: csrfCookieName, Value: "duplicate"}},
	} {
		r := request(http.MethodGet, "/auth/session", nil)
		for index := range cookies {
			r.AddCookie(&cookies[index])
		}
		if result := serve(handler, r); result.Code != http.StatusUnauthorized {
			t.Errorf("invalid recovery cookies %#v = %d body=%s", cookies, result.Code, result.Body.String())
		}
	}
}

type gatedBlob struct {
	first       []byte
	second      []byte
	release     <-chan struct{}
	firstServed bool
	closed      bool
}

func (b *gatedBlob) Read(destination []byte) (int, error) {
	if !b.firstServed {
		b.firstServed = true
		return copy(destination, b.first), nil
	}
	if len(b.second) == 0 {
		return 0, io.EOF
	}
	<-b.release
	n := copy(destination, b.second)
	b.second = b.second[n:]
	return n, nil
}

func (b *gatedBlob) Close() error { b.closed = true; return nil }
func (b *gatedBlob) Size() int64  { return int64(len(b.first) + len(b.second)) }

type staticBlob struct {
	*bytes.Reader
	closed bool
}

func newStaticBlob(value []byte) *staticBlob {
	return &staticBlob{Reader: bytes.NewReader(value)}
}

func (b *staticBlob) Close() error { b.closed = true; return nil }
func (b *staticBlob) Size() int64  { return int64(b.Reader.Len()) }

type firstWriteRecorder struct {
	header     http.Header
	status     int
	body       bytes.Buffer
	firstWrite chan struct{}
	once       sync.Once
}

func (w *firstWriteRecorder) Header() http.Header { return w.header }
func (w *firstWriteRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *firstWriteRecorder) Write(value []byte) (int, error) {
	n, err := w.body.Write(value)
	w.once.Do(func() { close(w.firstWrite) })
	return n, err
}

func TestResourceDownloadStreamsWithSafeHeadersAndConcealsAccess(t *testing.T) {
	release := make(chan struct{})
	blob := &gatedBlob{first: []byte("abc"), second: []byte("def"), release: release}
	resource := authn.Resource{
		ID: 7, OwnerID: 4, OriginalFilename: "report, final.txt", ContentType: "text/plain", Size: 6,
		SHA256: strings.Repeat("a", 64), Status: authn.ResourceStatusActive,
		StorageKey: strings.Repeat("b", 64), ArtifactID: strings.Repeat("c", 64), ArtifactIdentity: strings.Repeat("d", 48),
	}
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		getResource: func(_ context.Context, _ authn.Actor, resourceID int64) (authn.Resource, error) {
			if resourceID != resource.ID {
				return authn.Resource{}, authn.ErrNotFound
			}
			return resource, nil
		},
	}
	uploads := &fakeIntake{openBlob: func(_ context.Context, descriptor intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		if descriptor.StorageKey != resource.StorageKey || descriptor.ArtifactID != resource.ArtifactID || descriptor.ArtifactIdentity != resource.ArtifactIdentity || descriptor.Size != resource.Size || descriptor.SHA256 != resource.SHA256 {
			t.Fatalf("blob descriptor = %#v", descriptor)
		}
		return blob, nil
	}}
	handler := newHandler(t, authentication, uploads)
	r := request(http.MethodGet, "/resources/7/download", nil)
	r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	recorder := &firstWriteRecorder{header: make(http.Header), firstWrite: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(recorder, r)
		close(done)
	}()
	waitForTestSignal(t, recorder.firstWrite, "download was buffered until the blob finished")
	if recorder.body.String() != "abc" {
		t.Fatalf("first streamed bytes = %q", recorder.body.String())
	}
	close(release)
	waitForTestSignal(t, done, "download did not finish")
	if recorder.status != http.StatusOK || recorder.body.String() != "abcdef" || !blob.closed {
		t.Fatalf("download = status %d body %q closed=%v", recorder.status, recorder.body.String(), blob.closed)
	}
	wantHeaders := map[string]string{
		"Content-Type": "application/octet-stream", "Content-Length": "6", "Cache-Control": "no-store",
		"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		"Content-Security-Policy": httpsecurity.ContentSecurityPolicy,
	}
	for name, want := range wantHeaders {
		if got := recorder.header.Get(name); got != want {
			t.Errorf("download %s = %q, want %q", name, got, want)
		}
	}
	disposition, params, err := mime.ParseMediaType(recorder.header.Get("Content-Disposition"))
	if err != nil || disposition != "attachment" || params["filename"] != resource.OriginalFilename {
		t.Fatalf("Content-Disposition = %q parsed=%q %#v err=%v", recorder.header.Get("Content-Disposition"), disposition, params, err)
	}

	authentication.getResource = func(context.Context, authn.Actor, int64) (authn.Resource, error) {
		return authn.Resource{}, authn.ErrPermissionDenied
	}
	concealed := request(http.MethodGet, "/resources/7", nil)
	concealed.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	assertErrorEnvelope(t, serve(handler, concealed), http.StatusNotFound, "not_found", "resource was not found")
}

func TestResourceDownloadTrafficAdmissionReleaseAndQuota(t *testing.T) {
	resource := authn.ResourceDownloadDescriptor{
		TrafficAttemptID: strings.Repeat("T", 43), BlobID: 7,
		Resource: authn.Resource{ID: 7, OwnerID: 4, OriginalFilename: "traffic.bin", Size: 4,
			SHA256: strings.Repeat("a", 64), StorageKey: strings.Repeat("b", 64), ArtifactID: strings.Repeat("c", 64), ArtifactIdentity: strings.Repeat("d", 48)},
	}

	t.Run("open failure releases prewrite", func(t *testing.T) {
		openCalls, commitCalls, releaseCalls := 0, 0, 0
		authentication := &fakeAuth{
			authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
				return authn.SessionPrincipal{}, nil
			},
			getResource: func(context.Context, authn.Actor, int64) (authn.Resource, error) {
				return resource.Resource, nil
			},
			admitResourceDownload: func(context.Context, authn.Actor, int64) (authn.ResourceDownloadDescriptor, error) {
				return resource, nil
			},
			commitResourceDownload: func(context.Context, authn.Actor, authn.ResourceDownloadDescriptor) error {
				commitCalls++
				return nil
			},
			releaseTrafficDownload: func(_ context.Context, attemptID string) error {
				releaseCalls++
				if attemptID != resource.TrafficAttemptID {
					t.Fatalf("released attempt = %q", attemptID)
				}
				return nil
			},
		}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			openCalls++
			return nil, intake.ErrVerification
		}}
		r := request(http.MethodGet, "/resources/7/download", nil)
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
		assertErrorEnvelope(t, serve(newHandler(t, authentication, uploads), r), http.StatusInternalServerError, "internal_error", "request could not be completed")
		if openCalls != 1 || commitCalls != 0 || releaseCalls != 1 {
			t.Fatalf("calls = open:%d commit:%d release:%d", openCalls, commitCalls, releaseCalls)
		}
	})

	t.Run("quota stops before blob", func(t *testing.T) {
		openCalls := 0
		authentication := &fakeAuth{
			authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
				return authn.SessionPrincipal{}, nil
			},
			getResource: func(context.Context, authn.Actor, int64) (authn.Resource, error) { return resource.Resource, nil },
			admitResourceDownload: func(context.Context, authn.Actor, int64) (authn.ResourceDownloadDescriptor, error) {
				return authn.ResourceDownloadDescriptor{}, authn.ErrTrafficQuotaExceeded
			},
		}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			openCalls++
			return nil, errors.New("unexpected")
		}}
		r := request(http.MethodGet, "/resources/7/download", nil)
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
		assertErrorEnvelope(t, serve(newHandler(t, authentication, uploads), r), http.StatusForbidden, "traffic_quota_exceeded", "monthly traffic quota is exceeded")
		if openCalls != 0 {
			t.Fatalf("quota denial opened blob %d times", openCalls)
		}
	})

	t.Run("short read settles actual bytes", func(t *testing.T) {
		settledOutcome := ""
		settledBytes := int64(-1)
		authentication := &fakeAuth{
			authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
				return authn.SessionPrincipal{}, nil
			},
			getResource: func(context.Context, authn.Actor, int64) (authn.Resource, error) { return resource.Resource, nil },
			admitResourceDownload: func(context.Context, authn.Actor, int64) (authn.ResourceDownloadDescriptor, error) {
				return resource, nil
			},
			commitResourceDownload: func(context.Context, authn.Actor, authn.ResourceDownloadDescriptor) error { return nil },
			settleTrafficDownload: func(_ context.Context, _ string, outcome string, actualBytes int64) error {
				settledOutcome, settledBytes = outcome, actualBytes
				return nil
			},
		}
		blob := &p3ShortBlob{Reader: bytes.NewReader([]byte("ab")), size: resource.Size}
		handler := newHandler(t, authentication, &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) { return blob, nil }})
		r := request(http.MethodGet, "/resources/7/download", nil)
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
		result := httptest.NewRecorder()
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			handler.ServeHTTP(result, r)
		}()
		if recovered != http.ErrAbortHandler || result.Code != http.StatusOK || result.Body.String() != "ab" || settledOutcome != authn.ShareV2TransferInterrupted || settledBytes != 2 {
			t.Fatalf("short read = recovered:%#v status:%d body:%q settlement:%s/%d", recovered, result.Code, result.Body.String(), settledOutcome, settledBytes)
		}
	})
}

func TestDownloadAdmissionHashCapacityAndProbeIsolation(t *testing.T) {
	resource := authn.Resource{
		ID: 7, OwnerID: 4, OriginalFilename: "share.txt", ContentType: "text/plain", Size: 1,
		SHA256: strings.Repeat("a", 64), Status: authn.ResourceStatusActive,
		StorageKey: strings.Repeat("b", 64), ArtifactID: strings.Repeat("c", 64), ArtifactIdentity: strings.Repeat("d", 48),
	}
	started := make(chan struct{}, maxConcurrentBlobHashes)
	release := make(chan struct{})
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		getResource: func(context.Context, authn.Actor, int64) (authn.Resource, error) { return resource, nil },
	}
	uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		started <- struct{}{}
		<-release
		return newStaticBlob([]byte("x")), nil
	}}
	handler := newHandler(t, authentication, uploads)

	type result struct {
		response *httptest.ResponseRecorder
	}
	results := make(chan result, maxConcurrentBlobHashes)
	for index := 0; index < maxConcurrentBlobHashes; index++ {
		r := request(http.MethodGet, "/resources/7/download", nil)
		r.RemoteAddr = net.JoinHostPort(fmt.Sprintf("192.0.2.%d", index+1), "1234")
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
		go func() { results <- result{response: serve(handler, r)} }()
		waitForTestSignal(t, started, "download did not enter OpenVerifiedBlob")
	}

	blocked := request(http.MethodGet, "/resources/7/download", nil)
	blocked.RemoteAddr = "192.0.2.100:1234"
	blocked.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	overflow := serve(handler, blocked)
	assertErrorEnvelope(t, overflow, http.StatusServiceUnavailable, "service_unavailable", "service is at request capacity")
	if overflow.Header().Get("Retry-After") != "1" {
		t.Fatalf("hash capacity response = Retry-After %q body=%s", overflow.Header().Get("Retry-After"), overflow.Body.String())
	}
	if health := serve(handler, request(http.MethodGet, "/healthz", nil)); health.Code != http.StatusNoContent {
		t.Fatalf("health during Share hash saturation = %d %s", health.Code, health.Body.String())
	}

	close(release)
	for index := 0; index < maxConcurrentBlobHashes; index++ {
		completed := <-results
		if completed.response.Code != http.StatusOK || completed.response.Body.String() != "x" {
			t.Fatalf("completed download = %d %q", completed.response.Code, completed.response.Body.String())
		}
	}
	after := request(http.MethodGet, "/resources/7/download", nil)
	after.RemoteAddr = "192.0.2.101:1234"
	after.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	if response := serve(handler, after); response.Code != http.StatusOK || response.Body.String() != "x" {
		t.Fatalf("download after release = %d %q", response.Code, response.Body.String())
	}
}

func TestDownloadHashPermitReleasesOnVerificationError(t *testing.T) {
	resource := authn.Resource{ID: 1, OriginalFilename: "failed.bin", Size: 1}
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		getResource: func(context.Context, authn.Actor, int64) (authn.Resource, error) { return resource, nil },
	}
	uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		return nil, intake.ErrVerification
	}}
	handler := newHandler(t, authentication, uploads)
	for index := 0; index < maxConcurrentBlobHashes+2; index++ {
		r := request(http.MethodGet, "/resources/1/download", nil)
		r.RemoteAddr = net.JoinHostPort(fmt.Sprintf("198.51.100.%d", index+1), "1234")
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
		response := serve(handler, r)
		assertErrorEnvelope(t, response, http.StatusInternalServerError, "internal_error", "request could not be completed")
	}
}

func TestDirectPanicRecoveryBeforeAndAfterCommit(t *testing.T) {
	for _, test := range []struct {
		name       string
		handler    http.Handler
		wantStatus int
		wantBody   string
		wantAbort  bool
	}{
		{
			name: "before commit", wantStatus: http.StatusInternalServerError,
			handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("private path") }),
		},
		{
			name: "after commit", wantStatus: http.StatusOK, wantBody: "abc", wantAbort: true,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Length", "6")
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("abc"))
				panic("private path")
			}),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			random := bytes.NewReader(bytes.Repeat([]byte{2}, 32))
			handler := routeAwareRecovery(httpsecurity.RequestIDMiddleware(random)(test.handler))
			result := httptest.NewRecorder()
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				handler.ServeHTTP(result, request(http.MethodGet, "/resources/1/download", nil))
			}()
			if test.wantAbort && recovered != http.ErrAbortHandler || !test.wantAbort && recovered != nil {
				t.Fatalf("recovered panic = %#v, want abort=%v", recovered, test.wantAbort)
			}
			if result.Code != test.wantStatus || result.Header().Get(httpsecurity.RequestIDHeader) == "" || result.Header().Get("Strict-Transport-Security") != httpsecurity.StrictTransportPolicy || result.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("panic response = %d headers=%v", result.Code, result.Header())
			}
			if test.wantBody != "" {
				if result.Body.String() != test.wantBody || strings.Contains(result.Body.String(), "internal_error") {
					t.Fatalf("committed panic body = %q", result.Body.String())
				}
				return
			}
			assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
			if strings.Contains(result.Body.String(), "private") {
				t.Fatalf("panic leaked: %s", result.Body.String())
			}
		})
	}
}

func TestHSTSDisabledAcrossResponseAndRecoveryPaths(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		handler    http.Handler
		wantStatus int
		wantAbort  bool
	}{
		{
			name: "buffered normal", path: "/setup/status", wantStatus: http.StatusOK,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Strict-Transport-Security", "injected")
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_, _ = w.Write([]byte("{}"))
			}),
		},
		{
			name: "buffered error", path: "/setup/status", wantStatus: http.StatusBadRequest,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Strict-Transport-Security", "injected")
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"bad"}`))
			}),
		},
		{
			name: "buffered panic", path: "/setup/status", wantStatus: http.StatusInternalServerError,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Strict-Transport-Security", "injected")
				panic("private buffered panic")
			}),
		},
		{
			name: "direct normal", path: "/", wantStatus: http.StatusOK,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Strict-Transport-Security", "injected")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte("page"))
			}),
		},
		{
			name: "direct panic", path: "/", wantStatus: http.StatusInternalServerError,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Strict-Transport-Security", "injected")
				panic("private direct panic")
			}),
		},
		{
			name: "stream normal", path: "/resources/1/download", wantStatus: http.StatusOK,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Strict-Transport-Security", "injected")
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Length", "1")
				_, _ = w.Write([]byte("x"))
			}),
		},
		{
			name: "stream panic before commit", path: "/resources/1/download", wantStatus: http.StatusInternalServerError,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Strict-Transport-Security", "injected")
				panic("private stream panic")
			}),
		},
		{
			name: "stream panic after commit", path: "/resources/1/download", wantStatus: http.StatusOK, wantAbort: true,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Strict-Transport-Security", "injected")
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Length", "1")
				_, _ = w.Write([]byte("x"))
				panic("private committed stream panic")
			}),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := routeAwareRecovery(test.handler, false)
			result := httptest.NewRecorder()
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				handler.ServeHTTP(result, request(http.MethodGet, test.path, nil))
			}()
			if test.wantAbort && recovered != http.ErrAbortHandler || !test.wantAbort && recovered != nil {
				t.Fatalf("recovered panic = %#v, want abort=%v", recovered, test.wantAbort)
			}
			if result.Code != test.wantStatus || result.Header().Get("Strict-Transport-Security") != "" {
				t.Fatalf("response = %d HSTS=%q headers=%v", result.Code, result.Header().Get("Strict-Transport-Security"), result.Header())
			}
		})
	}
}

func TestHSTSDisabledOnApplicationHTTPSNormalErrorPanicAndStream(t *testing.T) {
	resource := authn.Resource{
		ID: 1, OriginalFilename: "dual.bin", Size: 1, StorageKey: strings.Repeat("a", 64),
		ArtifactID: strings.Repeat("b", 64), ArtifactIdentity: strings.Repeat("c", 48), SHA256: strings.Repeat("d", 64),
	}
	authentication := &fakeAuth{
		installationStatus: func(context.Context) (authn.InstallationStatus, error) {
			panic("private setup panic")
		},
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		getResource: func(context.Context, authn.Actor, int64) (authn.Resource, error) { return resource, nil },
	}
	uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		return newStaticBlob([]byte("x")), nil
	}}
	options := validOptions(t, authentication, uploads)
	options.HTTPAccessFull = true
	options.HSTSEnabled = false
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		path   string
		status int
	}{
		{name: "normal", path: "/", status: http.StatusOK},
		{name: "error", path: "/not-a-route", status: http.StatusNotFound},
		{name: "panic", path: "/setup/status", status: http.StatusInternalServerError},
		{name: "stream", path: "/resources/1/download", status: http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := request(http.MethodGet, test.path, nil)
			if test.name == "stream" {
				r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
			}
			response := serve(handler, r)
			if response.Code != test.status || response.Header().Get("Strict-Transport-Security") != "" {
				t.Fatalf("response = %d HSTS=%q body=%q", response.Code, response.Header().Get("Strict-Transport-Security"), response.Body.String())
			}
		})
	}
}

func TestBootstrapStrictJSONAndSecret(t *testing.T) {
	secret := bytes.Repeat([]byte{7}, 32)
	encoded := base64.RawURLEncoding.EncodeToString(secret)
	var captured authn.BootstrapNetworkRequest
	authentication := &fakeAuth{bootstrap: func(_ context.Context, request authn.BootstrapNetworkRequest) (authn.User, error) {
		captured = request
		captured.Password = append([]byte(nil), request.Password...)
		captured.Secret = append([]byte(nil), request.Secret...)
		return authn.User{ID: 3, Username: request.Username, Role: "admin", Status: "active", CreatedAt: time.Unix(10, 0).UTC()}, nil
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	body := fmt.Sprintf(`{"username":"admin","password":"correct horse","bootstrap_secret":%q}`, encoded)
	r := request(http.MethodPost, "/bootstrap", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	browser(r)
	result := serve(handler, r)
	if result.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d %s", result.Code, result.Body.String())
	}
	if captured.Username != "admin" || string(captured.Password) != "correct horse" || !bytes.Equal(captured.Secret, secret) {
		t.Fatalf("captured bootstrap = %#v", captured)
	}
	if captured.Audit.Source != authn.SourceWeb || captured.Audit.RequestID == "" {
		t.Fatalf("bootstrap audit = %#v", captured.Audit)
	}
	if strings.Contains(result.Body.String(), "correct horse") || strings.Contains(result.Body.String(), encoded) {
		t.Fatalf("response leaked secret: %s", result.Body.String())
	}

	for name, payload := range map[string]string{
		"unknown field":    fmt.Sprintf(`{"username":"admin","password":"password","bootstrap_secret":%q,"extra":true}`, encoded),
		"duplicate secret": fmt.Sprintf(`{"username":"admin","password":"password","bootstrap_secret":%q,"bootstrap_secret":%q}`, encoded, encoded),
		"padded secret":    fmt.Sprintf(`{"username":"admin","password":"password","bootstrap_secret":%q}`, encoded+"="),
		"short secret":     fmt.Sprintf(`{"username":"admin","password":"password","bootstrap_secret":%q}`, base64.RawURLEncoding.EncodeToString(secret[:31])),
	} {
		r := request(http.MethodPost, "/bootstrap", strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		browser(r)
		response := serve(handler, r)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d body %s", name, response.Code, response.Body.String())
		}
	}
	if authentication.bootstrapCalls != 1 {
		t.Fatalf("BootstrapNetwork calls = %d", authentication.bootstrapCalls)
	}
}

func TestBootstrapRejectsOriginAndFetchBeforeBodyOrAuth(t *testing.T) {
	authentication := &fakeAuth{}
	handler := newHandler(t, authentication, &fakeIntake{})
	tests := []struct {
		name   string
		origin string
		fetch  string
	}{
		{name: "missing origin", fetch: "same-origin"},
		{name: "wrong dynamic origin", origin: "https://attacker.example", fetch: "same-origin"},
		{name: "missing fetch", origin: "https://app.example"},
		{name: "wrong fetch", origin: "https://app.example", fetch: "cross-site"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := &observingReader{data: []byte(`{"username":"admin","password":"private","bootstrap_secret":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`)}
			r := request(http.MethodPost, "/bootstrap", body)
			r.Header.Set("Content-Type", "application/json")
			if test.origin != "" {
				r.Header.Set("Origin", test.origin)
			}
			if test.fetch != "" {
				r.Header.Set("Sec-Fetch-Site", test.fetch)
			}
			result := serve(handler, r)
			assertErrorEnvelope(t, result, http.StatusForbidden, "origin_rejected", "browser request was rejected")
			if body.read {
				t.Fatal("bootstrap body was read before browser boundary rejection")
			}
		})
	}
	if authentication.bootstrapCalls != 0 || authentication.statusCalls != 0 || authentication.denialCalls != 0 || authentication.sessionCalls != 0 {
		t.Fatalf("auth calls after boundary rejection: bootstrap=%d status=%d denial=%d session=%d", authentication.bootstrapCalls, authentication.statusCalls, authentication.denialCalls, authentication.sessionCalls)
	}
}

func TestLoginCookieLifecycleAndCredentialExclusivity(t *testing.T) {
	now := time.Now().UTC()
	coreCookie := func(value string) http.Cookie {
		return http.Cookie{Name: authn.SessionCookieName, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: now.Add(time.Hour), MaxAge: 3600}
	}
	var captured authn.LoginRequest
	authentication := &fakeAuth{
		begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
			return authn.SessionCredentials{Cookie: coreCookie("preauth"), CSRFToken: "begin-csrf", Session: authn.SessionPrincipal{AbsoluteExpiresAt: now.Add(time.Hour)}}, nil
		},
		login: func(_ context.Context, request authn.LoginRequest) (authn.SessionCredentials, error) {
			captured = request
			captured.Password = append([]byte(nil), request.Password...)
			return authn.SessionCredentials{Cookie: coreCookie("rotated"), CSRFToken: "session-csrf", Session: authn.SessionPrincipal{UserID: 4, Username: "admin", Role: "admin"}}, nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})

	begin := request(http.MethodPost, "/auth/login/begin", nil)
	browser(begin)
	result := serve(handler, begin)
	if result.Code != http.StatusCreated {
		t.Fatalf("begin login = %d %s", result.Code, result.Body.String())
	}
	assertSessionCookie(t, result, "preauth", false)

	login := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"password","redirect":"/files/../home?tab=1"}`))
	login.Header.Set("Content-Type", "application/json")
	login.Header.Set("Cookie", authn.SessionCookieName+"=preauth")
	login.Header.Set("X-CSRF-Token", "preauth-csrf")
	browser(login)
	result = serve(handler, login)
	if result.Code != http.StatusOK {
		t.Fatalf("login = %d %s", result.Code, result.Body.String())
	}
	assertSessionCookie(t, result, "rotated", false)
	if captured.PreAuthCookie != "preauth" || captured.PreAuthCSRF != "preauth-csrf" || string(captured.Password) != "password" {
		t.Fatalf("login request = %#v", captured)
	}
	if !strings.Contains(result.Body.String(), `"redirect":"/home?tab=1"`) {
		t.Fatalf("canonical redirect missing: %s", result.Body.String())
	}

	both := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"password"}`))
	both.Header.Set("Content-Type", "application/json")
	both.Header.Set("Cookie", authn.SessionCookieName+"=preauth")
	both.Header.Set("Authorization", "Bearer token")
	both.Header.Set("X-CSRF-Token", "csrf")
	browser(both)
	result = serve(handler, both)
	if result.Code != http.StatusUnauthorized || authentication.loginCalls != 1 {
		t.Fatalf("both mechanisms = %d, login calls %d", result.Code, authentication.loginCalls)
	}
	assertNoSessionCookie(t, result)

	authentication.login = func(_ context.Context, request authn.LoginRequest) (authn.SessionCredentials, error) {
		return authn.SessionCredentials{}, fmt.Errorf("database secret %s: %w", request.Password, authn.ErrInternal)
	}
	failure := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"do-not-echo"}`))
	failure.Header.Set("Content-Type", "application/json")
	failure.Header.Set("Cookie", authn.SessionCookieName+"=preauth")
	failure.Header.Set("X-CSRF-Token", "csrf")
	browser(failure)
	result = serve(handler, failure)
	if result.Code != http.StatusInternalServerError || strings.Contains(result.Body.String(), "do-not-echo") || strings.Contains(result.Body.String(), "database secret") {
		t.Fatalf("login failure = %d %s", result.Code, result.Body.String())
	}
	assertSessionCookie(t, result, "", true)
}

func TestBeginLoginReplacesOnlyOneStaleSessionCookie(t *testing.T) {
	now := time.Now().UTC()
	newPreAuth := func(value string) authn.SessionCredentials {
		return authn.SessionCredentials{
			Cookie:    http.Cookie{Name: authn.SessionCookieName, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: now.Add(time.Hour), MaxAge: 3600},
			CSRFToken: "new-csrf", Session: authn.SessionPrincipal{AbsoluteExpiresAt: now.Add(time.Hour)},
		}
	}

	t.Run("single stale cookie is replaced", func(t *testing.T) {
		authentication := &fakeAuth{
			authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
				return authn.SessionPrincipal{}, authn.ErrUnauthenticated
			},
			begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
				return newPreAuth("replacement"), nil
			},
		}
		r := request(http.MethodPost, "/auth/login/begin", nil)
		r.Header.Set("Cookie", authn.SessionCookieName+"=stale")
		browser(r)
		result := serve(newHandler(t, authentication, &fakeIntake{}), r)
		if result.Code != http.StatusCreated || authentication.sessionCalls != 1 || authentication.beginCalls != 1 {
			t.Fatalf("stale begin = %d session calls=%d begin calls=%d body=%s", result.Code, authentication.sessionCalls, authentication.beginCalls, result.Body.String())
		}
		assertSessionCookie(t, result, "replacement", false)
	})

	t.Run("valid cookie is rejected", func(t *testing.T) {
		authentication := &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		}}
		r := request(http.MethodPost, "/auth/login/begin", nil)
		r.Header.Set("Cookie", authn.SessionCookieName+"=valid")
		browser(r)
		result := serve(newHandler(t, authentication, &fakeIntake{}), r)
		assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
		if authentication.sessionCalls != 1 || authentication.beginCalls != 0 {
			t.Fatalf("valid cookie calls: session=%d begin=%d", authentication.sessionCalls, authentication.beginCalls)
		}
		assertNoSessionCookie(t, result)
	})

	for _, test := range []struct {
		name    string
		prepare func(*http.Request)
	}{
		{name: "duplicate cookies", prepare: func(r *http.Request) {
			r.Header.Add("Cookie", authn.SessionCookieName+"=first")
			r.Header.Add("Cookie", authn.SessionCookieName+"=second")
		}},
		{name: "mixed credentials", prepare: func(r *http.Request) {
			r.Header.Set("Cookie", authn.SessionCookieName+"=stale")
			r.Header.Set("Authorization", "Bearer token")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			authentication := &fakeAuth{}
			r := request(http.MethodPost, "/auth/login/begin", nil)
			test.prepare(r)
			browser(r)
			result := serve(newHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
			if authentication.sessionCalls != 0 || authentication.beginCalls != 0 {
				t.Fatalf("ambiguous credentials reached core: session=%d begin=%d", authentication.sessionCalls, authentication.beginCalls)
			}
			assertNoSessionCookie(t, result)
		})
	}
}

func assertSessionCookie(t *testing.T, response *httptest.ResponseRecorder, value string, deleted bool) {
	t.Helper()
	cookies := response.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("Set-Cookie count = %d (%v)", len(cookies), response.Header().Values("Set-Cookie"))
	}
	session, csrf := cookies[0], cookies[1]
	if session.Name != authn.SessionCookieName || session.Value != value || session.Path != "/" || session.Domain != "" || !session.Secure || !session.HttpOnly || session.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie = %#v", session)
	}
	if csrf.Name != csrfCookieName || csrf.Path != "/" || csrf.Domain != "" || !csrf.Secure || csrf.HttpOnly || csrf.SameSite != http.SameSiteStrictMode {
		t.Fatalf("CSRF cookie = %#v", csrf)
	}
	if deleted && (session.MaxAge >= 0 || csrf.MaxAge >= 0) {
		t.Fatalf("deletion cookie MaxAge = %d/%d", session.MaxAge, csrf.MaxAge)
	}
	if !deleted && (csrf.Value == "" || csrf.Expires != session.Expires || csrf.MaxAge != session.MaxAge) {
		t.Fatalf("CSRF cookie lifetime/value = %#v, session = %#v", csrf, session)
	}
}

func assertNoSessionCookie(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	if values := response.Header().Values("Set-Cookie"); len(values) != 0 {
		t.Fatalf("unexpected Set-Cookie = %v", values)
	}
}

func TestTokenMutationsRequireBrowserSession(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	var createRequests []authn.CreateTokenRequest
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		createToken: func(_ context.Context, _ authn.Actor, request authn.CreateTokenRequest) (authn.TokenCredentials, error) {
			createRequests = append(createRequests, request)
			return authn.TokenCredentials{Token: "raw-token-once", Metadata: authn.APIToken{ID: 9, Name: request.Name, Scopes: request.Scopes, ExpiresAt: request.ExpiresAt, CreatedAt: now}}, nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})

	session := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"browser","scopes":["upload"],"expires_at":"2030-01-02T03:04:05Z"}`))
	session.Header.Set("Content-Type", "application/json")
	session.Header.Set("Cookie", authn.SessionCookieName+"=session")
	session.Header.Set("X-CSRF-Token", "csrf")
	browser(session)
	result := serve(handler, session)
	if result.Code != http.StatusCreated || authentication.sessionCalls != 1 || authentication.tokenCalls != 0 {
		t.Fatalf("session token create = %d, session calls %d token calls %d: %s", result.Code, authentication.sessionCalls, authentication.tokenCalls, result.Body.String())
	}
	if strings.Count(result.Body.String(), "raw-token-once") != 1 || createRequests[0].Audit.Source != authn.SourceWeb {
		t.Fatalf("session response/request = %s %#v", result.Body.String(), createRequests[0])
	}

	bearer := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"api","scopes":["upload"],"expires_at":"2030-01-02T03:04:05Z"}`))
	bearer.Header.Set("Content-Type", "application/json")
	bearer.Header.Set("Authorization", "Bearer strict-token")
	result = serve(handler, bearer)
	if result.Code != http.StatusUnauthorized || authentication.tokenCalls != 0 || len(createRequests) != 1 {
		t.Fatalf("bearer token create = %d token calls %d create calls %d: %s", result.Code, authentication.tokenCalls, len(createRequests), result.Body.String())
	}

	both := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"bad","scopes":["upload"]}`))
	both.Header.Set("Content-Type", "application/json")
	both.Header.Set("Cookie", authn.SessionCookieName+"=session")
	both.Header.Set("Authorization", "Bearer strict-token")
	result = serve(handler, both)
	if result.Code != http.StatusUnauthorized || result.Header().Get("WWW-Authenticate") != "" || len(createRequests) != 1 {
		t.Fatalf("both auth create = %d WWW %q calls %d", result.Code, result.Header().Get("WWW-Authenticate"), len(createRequests))
	}

	nullExpiry := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"bad","scopes":["upload"],"expires_at":null}`))
	nullExpiry.Header.Set("Content-Type", "application/json")
	nullExpiry.Header.Set("Cookie", authn.SessionCookieName+"=session")
	nullExpiry.Header.Set("X-CSRF-Token", "csrf")
	browser(nullExpiry)
	result = serve(handler, nullExpiry)
	if result.Code != http.StatusBadRequest || len(createRequests) != 1 {
		t.Fatalf("null expiry = %d calls %d", result.Code, len(createRequests))
	}
}

type observingReader struct {
	data []byte
	read bool
}

func (r *observingReader) Read(buffer []byte) (int, error) {
	r.read = true
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(buffer, r.data)
	r.data = r.data[n:]
	return n, nil
}

func (r *observingReader) Close() error { return nil }

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
}

func (recorder *deadlineRecorder) SetReadDeadline(deadline time.Time) error {
	recorder.deadlines = append(recorder.deadlines, deadline)
	return nil
}

func TestScopedReadDeadlinePersistsForUnreadBody(t *testing.T) {
	for _, test := range []struct {
		path    string
		timeout time.Duration
	}{
		{path: "/bootstrap", timeout: shortBodyReadTimeout},
		{path: "/intakes", timeout: uploadBodyReadTimeout},
	} {
		t.Run(test.path, func(t *testing.T) {
			handler := scopedReadDeadline(bufferedRecovery(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rejected"})
			})))
			r := request(http.MethodPost, test.path, strings.NewReader("unread"))
			recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
			started := time.Now()
			handler.ServeHTTP(recorder, r)

			if len(recorder.deadlines) != 2 {
				t.Fatalf("read deadlines = %v; want route and immediate deadlines", recorder.deadlines)
			}
			if delta := recorder.deadlines[0].Sub(started); delta < test.timeout-time.Second || delta > test.timeout+time.Second {
				t.Fatalf("route deadline delta = %v; want approximately %v", delta, test.timeout)
			}
			if recorder.deadlines[1].After(time.Now()) || recorder.deadlines[1].IsZero() {
				t.Fatalf("final read deadline = %v; want immediate non-zero deadline", recorder.deadlines[1])
			}
			if !r.Close || recorder.Header().Get("Connection") != "close" {
				t.Fatalf("unread request close state = %v, Connection=%q", r.Close, recorder.Header().Get("Connection"))
			}
		})
	}
}

func TestUnreadHTTP2BodyDoesNotCloseConnection(t *testing.T) {
	handler := scopedReadDeadline(bufferedRecovery(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rejected"})
	})))
	r := request(http.MethodPost, "/intakes", strings.NewReader("unread"))
	r.Proto = "HTTP/2.0"
	r.ProtoMajor = 2
	r.ProtoMinor = 0
	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(recorder, r)
	if r.Close || recorder.Header().Get("Connection") != "" {
		t.Fatalf("HTTP/2 unread body closed connection: Close=%v Connection=%q", r.Close, recorder.Header().Get("Connection"))
	}
	if len(recorder.deadlines) != 2 || recorder.deadlines[1].IsZero() || recorder.deadlines[1].After(time.Now()) {
		t.Fatalf("HTTP/2 read deadlines = %v; want route and immediate stream deadlines", recorder.deadlines)
	}
}

func TestScopedReadDeadlineClearsAfterConsumedBody(t *testing.T) {
	handler := scopedReadDeadline(bufferedRecovery(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		writeJSON(w, http.StatusOK, map[string]string{"status": "consumed"})
	})))
	r := request(http.MethodPost, "/bootstrap", strings.NewReader("consumed"))
	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(recorder, r)
	if len(recorder.deadlines) != 2 || !recorder.deadlines[1].IsZero() {
		t.Fatalf("read deadlines = %v; want route deadline followed by clear", recorder.deadlines)
	}
}

func TestConcurrentRequestLimitFailsFast(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	firstDone := make(chan struct{})
	handler := limitConcurrentRequests(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusNoContent)
	}), 1)
	go func() {
		handler.ServeHTTP(httptest.NewRecorder(), request(http.MethodGet, "/healthz", nil))
		close(firstDone)
	}()
	waitForTestSignal(t, started, "first request did not acquire the request slot")

	response := serve(handler, request(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Retry-After") != "1" {
		t.Fatalf("capacity response = %d Retry-After=%q", response.Code, response.Header().Get("Retry-After"))
	}
	var envelope errorEnvelope
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || envelope.Error.Code != "service_unavailable" {
		t.Fatalf("capacity response JSON = %#v, %v", envelope, err)
	}
	close(release)
	waitForTestSignal(t, firstDone, "first request did not release the request slot")
}

func TestIntakeAuthenticatesBeforeReadAndCommitUnknown(t *testing.T) {
	authentication := &fakeAuth{authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
		return authn.TokenPrincipal{}, authn.ErrUnauthenticated
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	payload := &observingReader{data: []byte("private payload")}
	r := request(http.MethodPost, "/intakes", payload)
	r.ContentLength = int64(len(payload.data))
	r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
	r.Header.Set("Content-Type", "text/plain")
	r.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	result := serve(handler, r)
	if result.Code != http.StatusUnauthorized || payload.read {
		t.Fatalf("unauthorized intake = %d read=%v body=%s", result.Code, payload.read, result.Body.String())
	}
	if result.Header().Get("Connection") != "close" || !r.Close {
		t.Fatalf("unread rejected body kept connection reusable: Connection=%q Close=%v", result.Header().Get("Connection"), r.Close)
	}
	if result.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("WWW-Authenticate = %q", result.Header().Get("WWW-Authenticate"))
	}

	storageKey := strings.Repeat("a", 64)
	authentication.authToken = func(_ context.Context, _ string, metadata authn.AuditMetadata, scopes ...authn.Scope) (authn.TokenPrincipal, error) {
		if metadata.Source != authn.SourceAPI || len(scopes) != 1 || scopes[0] != authn.ScopeUpload {
			t.Fatalf("token metadata/scopes = %#v %v", metadata, scopes)
		}
		return authn.TokenPrincipal{}, nil
	}
	uploads := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
		data, err := io.ReadAll(request.Payload)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "plain text" || request.ExpectedSize == nil || *request.ExpectedSize != 10 || request.OriginalFilename != "note.txt" || request.DeclaredMIME != "text/plain" {
			t.Fatalf("intake request = %#v data=%q", request, data)
		}
		result := intake.Result{ResourceID: 17, StorageKey: storageKey, OriginalFilename: request.OriginalFilename, MIME: request.DeclaredMIME, Size: 10}
		return result, &intake.CommitUnknownError{Result: result, Cause: errors.New("database password and C:/private/path")}
	}}
	handler = newHandler(t, authentication, uploads)
	r = request(http.MethodPost, "/intakes", strings.NewReader("plain text"))
	r.Header.Set("Content-Length", "10")
	r.Header.Set("Authorization", "Bearer gfp_v1_accepted")
	r.Header.Set("Content-Type", "text/plain")
	r.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	result = serve(handler, r)
	if result.Code != http.StatusServiceUnavailable || strings.Contains(result.Body.String(), storageKey) || !strings.Contains(result.Body.String(), `"resource_id":17`) {
		t.Fatalf("commit unknown = %d %s", result.Code, result.Body.String())
	}
	if strings.Contains(result.Body.String(), "password") || strings.Contains(result.Body.String(), "private/path") {
		t.Fatalf("commit unknown leaked error: %s", result.Body.String())
	}
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
		Reconciliation struct {
			ResourceID int64 `json:"resource_id"`
		} `json:"reconciliation"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || response.Error.Code != "commit_unknown" || response.Reconciliation.ResourceID != 17 {
		t.Fatalf("commit unknown JSON = %#v, %v", response, err)
	}
}

func TestLegacyBearerIsCutOffBeforeAuthenticationAndIntake(t *testing.T) {
	legacyToken := strings.Repeat("01234567", 4)
	var denials []authn.AuthenticationDenialRequest
	authentication := &fakeAuth{recordDenial: func(_ context.Context, request authn.AuthenticationDenialRequest) error {
		denials = append(denials, request)
		return nil
	}}
	uploadCalls := 0
	uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
		uploadCalls++
		return intake.Result{}, nil
	}}
	handler := newHandler(t, authentication, uploads)

	payload := &observingReader{data: []byte("token=" + legacyToken)}
	r := request(http.MethodPost, "/intakes", payload)
	r.ContentLength = int64(len(payload.data))
	r.Header.Set("Content-Length", strconv.FormatInt(r.ContentLength, 10))
	r.Header.Set("Authorization", "Bearer "+legacyToken)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	result := serve(handler, r)
	assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
	if got := result.Header().Values("WWW-Authenticate"); len(got) != 1 || got[0] != "Bearer" {
		t.Fatalf("WWW-Authenticate = %q, want exactly Bearer", got)
	}
	if payload.read || authentication.tokenCalls != 0 || authentication.sessionCalls != 0 || uploadCalls != 0 || len(uploads.rejections) != 0 {
		t.Fatalf("legacy cutoff read=%v token_calls=%d session_calls=%d upload_calls=%d rejections=%d", payload.read, authentication.tokenCalls, authentication.sessionCalls, uploadCalls, len(uploads.rejections))
	}
	if len(denials) != 1 || denials[0].Method != authn.AuthMethodAPIToken || denials[0].Reason != "authentication_method_rejected" {
		t.Fatalf("legacy cutoff denials = %#v", denials)
	}
	if strings.Contains(result.Body.String(), legacyToken) || strings.Contains(fmt.Sprint(result.Header()), legacyToken) || strings.Contains(fmt.Sprint(denials), legacyToken) {
		t.Fatal("legacy token crossed the generic rejection boundary")
	}
	assertNoSessionCookie(t, result)

	for _, test := range []struct {
		name       string
		path       string
		body       string
		prepare    func(*http.Request)
		wantStatus int
		wantCode   string
	}{
		{
			name: "cookie", path: "/intakes", wantStatus: http.StatusUnauthorized, wantCode: "authentication_failed",
			prepare: func(r *http.Request) { r.Header.Set("Cookie", "token="+legacyToken) },
		},
		{
			name: "query", path: "/intakes?token=" + legacyToken, wantStatus: http.StatusBadRequest, wantCode: "invalid_request",
		},
		{
			name: "form", path: "/intakes", body: "token=" + legacyToken, wantStatus: http.StatusUnauthorized, wantCode: "authentication_failed",
			prepare: func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") },
		},
	} {
		t.Run("no "+test.name+" fallback", func(t *testing.T) {
			body := &observingReader{data: []byte(test.body)}
			r := request(http.MethodPost, test.path, body)
			if test.body != "" {
				r.ContentLength = int64(len(test.body))
				r.Header.Set("Content-Length", strconv.Itoa(len(test.body)))
			}
			if test.prepare != nil {
				test.prepare(r)
			}
			response := serve(handler, r)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), test.wantStatus)
			}
			var envelope errorEnvelope
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || envelope.Error.Code != test.wantCode {
				t.Fatalf("response = %#v, %v; want code %q", envelope, err, test.wantCode)
			}
			if body.read || authentication.tokenCalls != 0 || authentication.sessionCalls != 0 || uploadCalls != 0 || len(uploads.rejections) != 0 {
				t.Fatalf("fallback read=%v token_calls=%d session_calls=%d upload_calls=%d rejections=%d", body.read, authentication.tokenCalls, authentication.sessionCalls, uploadCalls, len(uploads.rejections))
			}
			if strings.Contains(response.Body.String(), legacyToken) || strings.Contains(fmt.Sprint(response.Header()), legacyToken) {
				t.Fatal("fallback rejection exposed the legacy token")
			}
			assertNoSessionCookie(t, response)
		})
	}
}

func TestMultipartIntakeIsBoundedStrictAndStreaming(t *testing.T) {
	authentication := &fakeAuth{authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
		return authn.TokenPrincipal{}, nil
	}}
	payload := bytes.Repeat([]byte("p"), 768)
	body, contentType := multipartUploadBody(t, payload, false, false)
	observed := &countingReader{reader: bytes.NewReader(body), maximum: 64}
	uploads := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
		if observed.read >= int64(len(body)) {
			t.Fatal("multipart adapter consumed the complete request before invoking intake")
		}
		data, err := io.ReadAll(request.Payload)
		if err != nil {
			return intake.Result{}, err
		}
		if !bytes.Equal(data, payload) || request.ExpectedSize == nil || *request.ExpectedSize != int64(len(payload)) || request.OriginalFilename != "note.txt" || request.DeclaredMIME != "text/plain" {
			t.Fatalf("multipart intake request = %#v payload=%d", request, len(data))
		}
		return intake.Result{ResourceID: 1, StorageKey: strings.Repeat("b", 64), OriginalFilename: request.OriginalFilename, MIME: request.DeclaredMIME, Size: int64(len(data))}, nil
	}}
	r := multipartRequest(observed, int64(len(body)), contentType, int64(len(payload)))
	result := serve(newHandler(t, authentication, uploads), r)
	if result.Code != http.StatusCreated || observed.read != int64(len(body)) {
		t.Fatalf("multipart upload status/read = %d/%d of %d: %s", result.Code, observed.read, len(body), result.Body.String())
	}

	tests := []struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{
		{name: "declared file too large", body: body, contentType: contentType, fileSize: 1025, wantStatus: http.StatusRequestEntityTooLarge, wantReason: intake.ErrFileTooLarge},
		{name: "declared size mismatch", body: body, contentType: contentType, fileSize: int64(len(payload) + 1), streamError: true, wantStatus: http.StatusBadRequest, wantReason: intake.ErrSizeMismatch},
		{name: "chunked", body: body, contentType: contentType, fileSize: int64(len(payload)), chunked: true, wantStatus: http.StatusLengthRequired, wantReason: intake.ErrExpectedSize},
	}
	oversizedFile, oversizedFileType := multipartUploadBody(t, bytes.Repeat([]byte("x"), 1025), false, false)
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "actual file too large", body: oversizedFile, contentType: oversizedFileType, fileSize: 1024, streamError: true, wantStatus: http.StatusRequestEntityTooLarge, wantReason: intake.ErrFileTooLarge})
	duplicate, duplicateType := multipartUploadBody(t, payload, true, false)
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "duplicate file", body: duplicate, contentType: duplicateType, fileSize: int64(len(payload)), streamError: true, wantStatus: http.StatusBadRequest, wantReason: intake.ErrInvalidRequest})
	unexpected, unexpectedType := multipartUploadBody(t, payload, false, true)
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "unexpected field", body: unexpected, contentType: unexpectedType, fileSize: int64(len(payload)), streamError: true, wantStatus: http.StatusBadRequest, wantReason: intake.ErrInvalidRequest})
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "malformed boundary", body: body[:len(body)-8], contentType: contentType, fileSize: int64(len(payload)), streamError: true, wantStatus: http.StatusBadRequest, wantReason: intake.ErrInvalidRequest})
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "request metadata overflow", body: bytes.Repeat([]byte("x"), int(1024+intake.RequestMetadataAllowance+1)), contentType: contentType, fileSize: 1024, wantStatus: http.StatusRequestEntityTooLarge, wantReason: intake.ErrFileTooLarge})

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var streamedError error
			rejections := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
				data, err := io.ReadAll(request.Payload)
				if err != nil {
					streamedError = err
					return intake.Result{}, err
				}
				if int64(len(data)) > 1024 {
					streamedError = intake.ErrFileTooLarge
					return intake.Result{}, streamedError
				}
				if request.ExpectedSize == nil || int64(len(data)) != *request.ExpectedSize {
					streamedError = intake.ErrSizeMismatch
					return intake.Result{}, streamedError
				}
				return intake.Result{}, nil
			}}
			r := multipartRequest(bytes.NewReader(test.body), int64(len(test.body)), test.contentType, test.fileSize)
			if test.chunked {
				r.Header.Del("Content-Length")
				r.ContentLength = -1
				r.TransferEncoding = []string{"chunked"}
			}
			result := serve(newHandler(t, authentication, rejections), r)
			if test.streamError {
				if result.Code != test.wantStatus || !errors.Is(streamedError, test.wantReason) || len(rejections.rejections) != 0 {
					t.Fatalf("response/stream/rejections = %d/%v/%#v body=%s; want %d/%v", result.Code, streamedError, rejections.rejections, result.Body.String(), test.wantStatus, test.wantReason)
				}
				return
			}
			if result.Code != test.wantStatus || len(rejections.rejections) != 1 || !errors.Is(rejections.rejections[0], test.wantReason) {
				t.Fatalf("response/rejections = %d/%#v body=%s; want %d/%v", result.Code, rejections.rejections, result.Body.String(), test.wantStatus, test.wantReason)
			}
		})
	}
}

func TestMultipartRejectionsDoNotDrainUnreadParts(t *testing.T) {
	const boundary = "test-boundary"
	tests := []struct {
		name     string
		body     string
		readBody bool
	}{
		{
			name: "invalid first part",
			body: "--" + boundary + "\r\n" +
				"Content-Disposition: form-data; name=\"unexpected\"\r\n" +
				"Content-Type: text/plain\r\n\r\n",
		},
		{
			name: "extra second part",
			body: "--" + boundary + "\r\n" +
				"Content-Disposition: form-data; name=\"file\"; filename=\"note.txt\"\r\n" +
				"Content-Type: text/plain\r\n\r\n" +
				"x\r\n--" + boundary + "\r\n" +
				"Content-Disposition: form-data; name=\"file\"; filename=\"second.txt\"\r\n" +
				"Content-Type: text/plain\r\n\r\n",
			readBody: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := &failAfterFirstRead{data: []byte(test.body), err: errors.New("unread body was drained")}
			requestSize := int64(len(test.body) + 100)
			r := multipartRequest(body, requestSize, "multipart/form-data; boundary="+boundary, 1)
			_, _, _, payload, err := (&app{maxUpload: 1024}).uploadPayload(httptest.NewRecorder(), r, r.Header.Get("Content-Type"))
			if test.readBody && err == nil {
				_, err = io.ReadAll(payload)
			}
			if !errors.Is(err, intake.ErrInvalidRequest) {
				t.Fatalf("multipart rejection error = %v; want ErrInvalidRequest", err)
			}
			if body.reads != 1 {
				t.Fatalf("body reads = %d; rejected part was drained", body.reads)
			}
		})
	}
}

func TestMultipartInitialMetadataHasIndependentLimit(t *testing.T) {
	const boundary = "metadata-boundary"
	prefix := "--" + boundary + "\r\nX-Fill: "
	body := prefix + strings.Repeat("x", int(intake.RequestMetadataAllowance)+512-len(prefix))
	authentication := &fakeAuth{authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
		return authn.TokenPrincipal{}, nil
	}}
	uploads := &fakeIntake{}
	r := multipartRequest(strings.NewReader(body), int64(len(body)), "multipart/form-data; boundary="+boundary, 1024)
	result := serve(newHandler(t, authentication, uploads), r)
	if result.Code != http.StatusRequestEntityTooLarge || len(uploads.rejections) != 1 || !errors.Is(uploads.rejections[0], intake.ErrFileTooLarge) {
		t.Fatalf("response/rejections = %d/%#v body=%s; want metadata limit rejection", result.Code, uploads.rejections, result.Body.String())
	}
}

func TestMultipartExtraPartHeaderProbeIsBounded(t *testing.T) {
	const boundary = "probe-boundary"
	first := "--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"note.txt\"\r\n" +
		"Content-Type: text/plain\r\n\r\n" +
		"x\r\n--" + boundary + "\r\n"
	body := &segmentedReader{segments: [][]byte{[]byte(first), []byte("Content-Disposition: form-data; name=\"file\"\r\n\r\nblocked")}}
	requestSize := int64(len(first) + len(body.segments[1]))
	r := multipartRequest(body, requestSize, "multipart/form-data; boundary="+boundary, 1)
	_, _, _, payload, err := (&app{maxUpload: 1024}).uploadPayload(httptest.NewRecorder(), r, r.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("uploadPayload() error = %v", err)
	}
	if _, err := io.ReadAll(payload); !errors.Is(err, intake.ErrInvalidRequest) {
		t.Fatalf("extra part error = %v; want ErrInvalidRequest", err)
	}
	maximumProbe := len("\r\n--" + boundary + "--\r\n")
	if body.afterFirst > maximumProbe {
		t.Fatalf("extra part header bytes read = %d; want at most %d", body.afterFirst, maximumProbe)
	}
}

func multipartUploadBody(t *testing.T, payload []byte, duplicate, unexpected bool) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="note.txt"`},
		"Content-Type":        {"text/plain"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatal(err)
	}
	if duplicate {
		part, err = writer.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {`form-data; name="file"; filename="second.txt"`},
			"Content-Type":        {"text/plain"},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte("second"))
	}
	if unexpected {
		if err := writer.WriteField("description", "unexpected"); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func multipartRequest(body io.Reader, contentLength int64, contentType string, fileSize int64) *http.Request {
	r := request(http.MethodPost, "/intakes", body)
	r.ContentLength = contentLength
	r.Header.Set("Content-Length", strconv.FormatInt(contentLength, 10))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("X-File-Size", strconv.FormatInt(fileSize, 10))
	r.Header.Set("Authorization", "Bearer gfp_v1_accepted")
	return r
}

type countingReader struct {
	reader  io.Reader
	read    int64
	maximum int
}

type failAfterFirstRead struct {
	data  []byte
	err   error
	reads int
}

type segmentedReader struct {
	segments   [][]byte
	afterFirst int
}

func (r *segmentedReader) Read(buffer []byte) (int, error) {
	for len(r.segments) > 0 && len(r.segments[0]) == 0 {
		r.segments = r.segments[1:]
	}
	if len(r.segments) == 0 {
		return 0, io.EOF
	}
	n := copy(buffer, r.segments[0])
	if len(r.segments) == 1 {
		r.afterFirst += n
	}
	r.segments[0] = r.segments[0][n:]
	return n, nil
}

func (r *failAfterFirstRead) Read(buffer []byte) (int, error) {
	r.reads++
	if r.reads > 1 {
		return 0, r.err
	}
	return copy(buffer, r.data), nil
}

func (r *countingReader) Read(buffer []byte) (int, error) {
	if r.maximum > 0 && len(buffer) > r.maximum {
		buffer = buffer[:r.maximum]
	}
	n, err := r.reader.Read(buffer)
	r.read += int64(n)
	return n, err
}

func TestEveryIntakeUnauthorizedResponseChallengesBearer(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*http.Request)
		auth    *fakeAuth
	}{
		{name: "missing credentials", auth: &fakeAuth{}},
		{name: "malformed authorization", auth: &fakeAuth{}, prepare: func(r *http.Request) {
			r.Header.Set("Authorization", "not-bearer")
		}},
		{name: "rejected bearer", auth: &fakeAuth{authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
			return authn.TokenPrincipal{}, authn.ErrUnauthenticated
		}}, prepare: func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
		}},
		{name: "rejected session", auth: &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, authn.ErrUnauthenticated
		}}, prepare: func(r *http.Request) {
			r.Header.Set("Cookie", authn.SessionCookieName+"=rejected")
			browser(r)
		}},
		{name: "ambiguous credentials", auth: &fakeAuth{}, prepare: func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
			r.Header.Set("Cookie", authn.SessionCookieName+"=rejected")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := request(http.MethodPost, "/intakes", nil)
			if test.prepare != nil {
				test.prepare(r)
			}
			result := serve(newHandler(t, test.auth, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
			if got := result.Header().Values("WWW-Authenticate"); len(got) != 1 || got[0] != "Bearer" {
				t.Fatalf("WWW-Authenticate = %q, want exactly Bearer", got)
			}
		})
	}
}

func TestPanicReturnsGenericJSON(t *testing.T) {
	secret := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	authentication := &fakeAuth{bootstrap: func(context.Context, authn.BootstrapNetworkRequest) (authn.User, error) {
		panic("credential and database path")
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	r := request(http.MethodPost, "/bootstrap", strings.NewReader(fmt.Sprintf(`{"username":"admin","password":"panic-password","bootstrap_secret":%q}`, secret)))
	r.Header.Set("Content-Type", "application/json")
	browser(r)
	result := serve(handler, r)
	if result.Code != http.StatusInternalServerError || strings.Contains(result.Body.String(), "credential") || strings.Contains(result.Body.String(), "panic-password") {
		t.Fatalf("panic response = %d %s", result.Code, result.Body.String())
	}
	assertSecurityHeaders(t, result)
	if result.Header().Get(httpsecurity.RequestIDHeader) == "" || !strings.Contains(result.Body.String(), result.Header().Get(httpsecurity.RequestIDHeader)) {
		t.Fatalf("panic request ID headers/body = %q %s", result.Header().Get(httpsecurity.RequestIDHeader), result.Body.String())
	}
}

func TestNilPanicReturnsGenericJSON(t *testing.T) {
	secret := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	authentication := &fakeAuth{bootstrap: func(context.Context, authn.BootstrapNetworkRequest) (authn.User, error) {
		panic(nil)
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	r := request(http.MethodPost, "/bootstrap", strings.NewReader(fmt.Sprintf(`{"username":"admin","password":"panic-password","bootstrap_secret":%q}`, secret)))
	r.Header.Set("Content-Type", "application/json")
	browser(r)
	result := serve(handler, r)
	assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
	assertSecurityHeaders(t, result)
}

func TestLogoutAndRevoke(t *testing.T) {
	var logoutCalls int
	var revokedID int64
	authentication := &fakeAuth{
		authSession: func(_ context.Context, raw string, metadata authn.AuditMetadata) (authn.SessionPrincipal, error) {
			if raw != "session" || metadata.Source != authn.SourceWeb {
				t.Fatalf("session authentication = %q %#v", raw, metadata)
			}
			return authn.SessionPrincipal{}, nil
		},
		verifyCSRF: func(_ context.Context, _ authn.Actor, token string) error {
			if token != "csrf" {
				t.Fatalf("CSRF token = %q", token)
			}
			return nil
		},
		logout: func(_ context.Context, _ authn.Actor, metadata authn.AuditMetadata) error {
			logoutCalls++
			if metadata.Source != authn.SourceWeb {
				t.Fatalf("logout metadata = %#v", metadata)
			}
			return nil
		},
		revokeToken: func(_ context.Context, _ authn.Actor, tokenID int64, metadata authn.AuditMetadata) error {
			revokedID = tokenID
			if metadata.Source != authn.SourceWeb {
				t.Fatalf("revoke metadata = %#v", metadata)
			}
			return authn.ErrPermissionDenied
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})

	logout := request(http.MethodPost, "/auth/logout", nil)
	logout.Header.Set("Cookie", authn.SessionCookieName+"=session")
	logout.Header.Set("X-CSRF-Token", "csrf")
	browser(logout)
	result := serve(handler, logout)
	if result.Code != http.StatusNoContent || result.Body.Len() != 0 || logoutCalls != 1 {
		t.Fatalf("logout = %d %q calls=%d", result.Code, result.Body.String(), logoutCalls)
	}
	assertSessionCookie(t, result, "", true)

	revoke := request(http.MethodDelete, "/auth/tokens/17", nil)
	revoke.Header.Set("Authorization", "Bearer manager")
	result = serve(handler, revoke)
	if result.Code != http.StatusUnauthorized || revokedID != 0 || authentication.tokenCalls != 0 {
		t.Fatalf("bearer revoke = %d id=%d body=%s", result.Code, revokedID, result.Body.String())
	}

	revoke = request(http.MethodDelete, "/auth/tokens/17", nil)
	revoke.Header.Set("Cookie", authn.SessionCookieName+"=session")
	revoke.Header.Set("X-CSRF-Token", "csrf")
	browser(revoke)
	result = serve(handler, revoke)
	if result.Code != http.StatusNotFound || revokedID != 17 {
		t.Fatalf("concealed revoke = %d id=%d body=%s", result.Code, revokedID, result.Body.String())
	}

	for _, id := range []string{"0", "01", "+1", "-1", "1.0"} {
		revokedID = 0
		r := request(http.MethodDelete, "/auth/tokens/"+id, nil)
		r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		r.Header.Set("X-CSRF-Token", "csrf")
		browser(r)
		response := serve(handler, r)
		if response.Code != http.StatusBadRequest || revokedID != 0 {
			t.Errorf("revoke ID %q = %d, core ID %d", id, response.Code, revokedID)
		}
	}
}

func TestRequestIDRandomFailureIsJSON(t *testing.T) {
	options := validOptions(t, &fakeAuth{}, &fakeIntake{})
	options.RequestIDRandom = strings.NewReader("")
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	result := serve(handler, request(http.MethodGet, "/healthz", nil))
	if result.Code != http.StatusInternalServerError || result.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("random failure = %d %q %s", result.Code, result.Header().Get("Content-Type"), result.Body.String())
	}
	var response errorEnvelope
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || response.Error.Code != "internal_error" || response.Error.RequestID != "" {
		t.Fatalf("random failure JSON = %#v, %v", response, err)
	}
	assertSecurityHeaders(t, result)
}

func TestLoginRejectsOriginBeforeCookieInspection(t *testing.T) {
	authentication := &fakeAuth{}
	handler := newHandler(t, authentication, &fakeIntake{})
	tests := []struct {
		name   string
		origin string
		fetch  string
	}{
		{name: "cross origin", origin: "https://attacker.example", fetch: "same-origin"},
		{name: "missing fetch", origin: "https://app.example"},
		{name: "cross site fetch", origin: "https://app.example", fetch: "cross-site"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"password"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Add("Cookie", authn.SessionCookieName+"=first")
			r.Header.Add("Cookie", authn.SessionCookieName+"=second")
			r.Header.Set("Authorization", "Bearer ambiguous")
			if test.origin != "" {
				r.Header.Set("Origin", test.origin)
			}
			if test.fetch != "" {
				r.Header.Set("Sec-Fetch-Site", test.fetch)
			}
			result := serve(handler, r)
			assertErrorEnvelope(t, result, http.StatusForbidden, "origin_rejected", "browser request was rejected")
			assertNoSessionCookie(t, result)
		})
	}
	if authentication.loginCalls != 0 {
		t.Fatalf("Login calls = %d, want 0", authentication.loginCalls)
	}
}

func TestLoginErrorClassesAndCookieClearing(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		status  int
		code    string
		message string
	}{
		{name: "invalid credentials", err: fmt.Errorf("wrapped: %w", authn.ErrInvalidCredentials), status: http.StatusUnauthorized, code: "login_failed", message: "login failed"},
		{name: "password reset", err: authn.ErrPasswordResetRequired, status: http.StatusUnauthorized, code: "login_failed", message: "login failed"},
		{name: "authentication capacity", err: authn.ErrAuthenticationCapacity, status: http.StatusTooManyRequests, code: "too_many_requests", message: "too many requests"},
		{name: "csrf", err: authn.ErrCSRF, status: http.StatusForbidden, code: "csrf_rejected", message: "browser request was rejected"},
		{name: "unauthenticated is not a login credential result", err: authn.ErrUnauthenticated, status: http.StatusInternalServerError, code: "internal_error", message: "request could not be completed"},
		{name: "internal", err: authn.ErrInternal, status: http.StatusInternalServerError, code: "internal_error", message: "request could not be completed"},
		{name: "audit", err: authn.ErrAudit, status: http.StatusInternalServerError, code: "internal_error", message: "request could not be completed"},
		{name: "audit integrity", err: authn.ErrAuditIntegrity, status: http.StatusInternalServerError, code: "internal_error", message: "request could not be completed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			authentication := &fakeAuth{login: func(context.Context, authn.LoginRequest) (authn.SessionCredentials, error) {
				return authn.SessionCredentials{}, test.err
			}}
			handler := newHandler(t, authentication, &fakeIntake{})
			r := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"password"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Cookie", authn.SessionCookieName+"=unambiguous-preauth")
			r.Header.Set("X-CSRF-Token", "csrf")
			browser(r)
			result := serve(handler, r)
			assertErrorEnvelope(t, result, test.status, test.code, test.message)
			assertSessionCookie(t, result, "", true)
			if authentication.loginCalls != 1 {
				t.Fatalf("Login calls = %d, want 1", authentication.loginCalls)
			}
		})
	}
}

func TestDeleteResourceUnknownRequiresReadbackBeforeRetry(t *testing.T) {
	response := httptest.NewRecorder()
	handler := httpsecurity.RequestIDMiddleware(bytes.NewReader(bytes.Repeat([]byte{0x5e}, 16)))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeMappedError(w, r, authn.ErrDeleteResourceUnknown, false)
	}))
	handler.ServeHTTP(response, request(http.MethodDelete, "/resources/1", nil))
	assertErrorEnvelope(t, response, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable")
	if retryAfter := response.Header().Get("Retry-After"); retryAfter != "" {
		t.Fatalf("Retry-After = %q, want empty", retryAfter)
	}
}

func TestRateLimitFloodStopsBeforeCoreCalls(t *testing.T) {
	authentication := &fakeAuth{
		begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
			return authn.SessionCredentials{}, authn.ErrInternal
		},
		authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
			return authn.TokenPrincipal{}, authn.ErrUnauthenticated
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})
	for i := 0; i < 6; i++ {
		r := request(http.MethodPost, "/auth/login/begin", nil)
		browser(r)
		result := serve(handler, r)
		if i < 5 {
			assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		} else {
			assertRateLimited(t, result)
		}
	}
	if authentication.beginCalls != 5 {
		t.Fatalf("BeginLogin calls = %d, want 5", authentication.beginCalls)
	}

	for i := 0; i < 6; i++ {
		r := request(http.MethodPost, "/intakes", nil)
		r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
		result := serve(handler, r)
		if i < 5 {
			assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
		} else {
			assertRateLimited(t, result)
		}
	}
	if authentication.tokenCalls != 5 {
		t.Fatalf("AuthenticateToken calls = %d, want 5", authentication.tokenCalls)
	}
	malformed := request(http.MethodPost, "/intakes", nil)
	malformed.Header.Set("Authorization", "not-bearer")
	assertRateLimited(t, serve(handler, malformed))
	if authentication.tokenCalls != 5 {
		t.Fatalf("malformed Authorization reached durable authentication; calls = %d", authentication.tokenCalls)
	}
}

func TestSuccessfulSessionAuthenticationDoesNotConsumeTokenRateLimit(t *testing.T) {
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
			return authn.TokenPrincipal{}, authn.ErrUnauthenticated
		},
	}
	uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
		return intake.Result{ResourceID: 1}, nil
	}}
	handler := newHandler(t, authentication, uploads)

	for i := 0; i < 20; i++ {
		r := request(http.MethodPost, "/intakes", strings.NewReader(""))
		r.Header.Set("Content-Length", "0")
		r.Header.Set("Content-Type", "text/plain")
		r.Header.Set("Content-Disposition", `attachment; filename="empty.txt"`)
		r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		r.Header.Set("X-CSRF-Token", "csrf")
		browser(r)
		if result := serve(handler, r); result.Code != http.StatusCreated {
			t.Fatalf("session request %d = %d %s", i+1, result.Code, result.Body.String())
		}
	}
	if authentication.sessionCalls != 20 {
		t.Fatalf("AuthenticateSession calls = %d, want 20", authentication.sessionCalls)
	}

	token := request(http.MethodPost, "/intakes", nil)
	token.Header.Set("Authorization", "Bearer gfp_v1_rejected")
	result := serve(handler, token)
	assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
	if authentication.tokenCalls != 1 {
		t.Fatalf("AuthenticateToken calls = %d, want 1", authentication.tokenCalls)
	}
}

func TestGlobalRateLimitIncludesSuccessfulSessionAuthentication(t *testing.T) {
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		createToken: func(context.Context, authn.Actor, authn.CreateTokenRequest) (authn.TokenCredentials, error) {
			return authn.TokenCredentials{}, authn.ErrInternal
		},
	}
	options := validOptions(t, authentication, &fakeIntake{})
	options.Clock = func() time.Time { return time.Unix(1_700_000_000, 0) }
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 501; i++ {
		r := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"child","scopes":["upload"],"expires_at":"2030-01-02T03:04:05Z"}`))
		r.RemoteAddr = net.JoinHostPort(fmt.Sprintf("2001:db8:%x::1", i), "1234")
		r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.Header.Set("Content-Type", "application/json")
		browser(r)
		result := serve(handler, r)
		if i <= 500 {
			assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		} else {
			assertRateLimited(t, result)
		}
	}
	if authentication.sessionCalls != 500 {
		t.Fatalf("AuthenticateSession calls = %d, want 500", authentication.sessionCalls)
	}
}

func TestTrustedProxyClientsHaveDistinctRateLimits(t *testing.T) {
	proxy, err := httpsecurity.NewTrustedProxyEvaluator([]string{"192.0.2.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	authentication := &fakeAuth{begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
		return authn.SessionCredentials{}, authn.ErrInternal
	}}
	options := validOptions(t, authentication, &fakeIntake{})
	options.TrustedProxyEvaluator = proxy
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}

	begin := func(remote, forwarded string) *httptest.ResponseRecorder {
		r := request(http.MethodPost, "/auth/login/begin", nil)
		r.RemoteAddr = net.JoinHostPort(remote, "1234")
		r.Header.Set("X-Forwarded-For", forwarded)
		browser(r)
		return serve(handler, r)
	}
	for i := 1; i <= 5; i++ {
		client := fmt.Sprintf("2001:db8::%x", i)
		if result := begin("192.0.2.10", client); result.Code != http.StatusInternalServerError {
			t.Fatalf("trusted /64 client %s attempt %d = %d", client, i, result.Code)
		}
	}
	assertRateLimited(t, begin("192.0.2.10", "2001:0db8:0:0:ffff::1"))

	for i := 1; i <= 5; i++ {
		client := fmt.Sprintf("2001:db8:0:1::%x", i)
		if result := begin("192.0.2.10", client); result.Code != http.StatusInternalServerError {
			t.Fatalf("independent trusted /64 client %s attempt %d = %d", client, i, result.Code)
		}
	}
	assertRateLimited(t, begin("192.0.2.10", "2001:db8:0:1::ffff"))

	for i := 0; i < 5; i++ {
		if result := begin("198.51.100.10", fmt.Sprintf("203.0.113.%d", i+1)); result.Code != http.StatusInternalServerError {
			t.Fatalf("untrusted spoof attempt %d = %d", i+1, result.Code)
		}
	}
	assertRateLimited(t, begin("198.51.100.10", "203.0.113.250"))
	if authentication.beginCalls != 15 {
		t.Fatalf("BeginLogin calls = %d, want 15", authentication.beginCalls)
	}
}

func TestInjectedLimiterReceivesAuthenticationOperation(t *testing.T) {
	proxy, err := httpsecurity.NewTrustedProxyEvaluator([]string{"192.0.2.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		operation RateLimitOperation
		prepare   func(*http.Request)
	}{
		{name: "token", operation: RateLimitTokenAuthentication, prepare: func(r *http.Request) {
			r.Header.Set("Authorization", "malformed")
		}},
		{name: "session", operation: RateLimitSessionAuthentication, prepare: func(r *http.Request) {
			r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			limiter := &recordingRateLimiter{allowed: false, retryAfter: 7 * time.Second}
			authentication := &fakeAuth{}
			counting := &countingProxyEvaluator{TrustedProxyEvaluator: proxy}
			options := validOptions(t, authentication, &fakeIntake{})
			options.TrustedProxyEvaluator = counting
			options.RateLimiter = limiter
			handler, err := New(options)
			if err != nil {
				t.Fatal(err)
			}
			r := request(http.MethodPost, "/auth/tokens", nil)
			r.Header.Set("Forwarded", `for="[2001:db8::7]:443";proto=https`)
			test.prepare(r)
			result := serve(handler, r)
			assertRateLimited(t, result)
			if result.Header().Get("Retry-After") != "7" || authentication.tokenCalls != 0 || authentication.sessionCalls != 0 {
				t.Fatalf("limited auth: Retry-After=%q token calls=%d session calls=%d", result.Header().Get("Retry-After"), authentication.tokenCalls, authentication.sessionCalls)
			}
			if len(limiter.calls) != 1 || limiter.calls[0].operation != test.operation || !limiter.calls[0].ip.Equal(net.ParseIP("2001:db8::7")) {
				t.Fatalf("limiter calls = %#v", limiter.calls)
			}
			if counting.calls != 1 {
				t.Fatalf("proxy Evaluate calls = %d, want 1", counting.calls)
			}
		})
	}
}

func TestPreAuthCapacityAndUploadErrorMappings(t *testing.T) {
	authentication := &fakeAuth{begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
		return authn.SessionCredentials{}, authn.ErrPreAuthCapacity
	}, authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
		return authn.TokenPrincipal{}, nil
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	begin := request(http.MethodPost, "/auth/login/begin", nil)
	browser(begin)
	capacity := serve(handler, begin)
	assertRateLimited(t, capacity)
	if capacity.Header().Get("Retry-After") != "600" {
		t.Fatalf("pre-auth Retry-After = %q, want 600", capacity.Header().Get("Retry-After"))
	}

	missing := request(http.MethodPost, "/intakes", strings.NewReader("plain text"))
	uploads := &fakeIntake{}
	handler = newHandler(t, authentication, uploads)
	missing.Header.Set("Authorization", "Bearer gfp_v1_accepted")
	missing.Header.Set("Content-Type", "text/plain")
	missing.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	assertErrorEnvelope(t, serve(handler, missing), http.StatusLengthRequired, "length_required", "content length is required")
	if len(uploads.rejections) != 1 || !errors.Is(uploads.rejections[0], intake.ErrExpectedSize) {
		t.Fatalf("missing-length rejection audit = %#v, want ErrExpectedSize", uploads.rejections)
	}

	for _, test := range []struct {
		name        string
		contentType string
		disposition string
		wantReason  error
	}{
		{name: "content type", contentType: "not a mime", disposition: `attachment; filename="note.txt"`, wantReason: intake.ErrTypeMismatch},
		{name: "filename", contentType: "text/plain", disposition: `inline; filename="note.txt"`, wantReason: intake.ErrInvalidRequest},
	} {
		t.Run("pre-intake audit/"+test.name, func(t *testing.T) {
			rejections := &fakeIntake{}
			r := request(http.MethodPost, "/intakes", strings.NewReader("plain text"))
			r.Header.Set("Content-Length", "10")
			r.Header.Set("Authorization", "Bearer gfp_v1_accepted")
			r.Header.Set("Content-Type", test.contentType)
			r.Header.Set("Content-Disposition", test.disposition)
			result := serve(newHandler(t, authentication, rejections), r)
			if result.Code < 400 || len(rejections.rejections) != 1 || !errors.Is(rejections.rejections[0], test.wantReason) {
				t.Fatalf("response/rejections = %d/%#v, want one %v", result.Code, rejections.rejections, test.wantReason)
			}
		})
	}

	for _, test := range []struct {
		name       string
		err        error
		status     int
		code       string
		retryAfter bool
	}{
		{name: "active content", err: intake.ErrActiveContent, status: http.StatusUnsupportedMediaType, code: "unsupported_media_type"},
		{name: "type mismatch", err: intake.ErrTypeMismatch, status: http.StatusUnsupportedMediaType, code: "unsupported_media_type"},
		{name: "too many", err: intake.ErrTooManyConcurrent, status: http.StatusTooManyRequests, code: "too_many_requests", retryAfter: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
				return intake.Result{}, test.err
			}}
			h := newHandler(t, authentication, uploads)
			r := request(http.MethodPost, "/intakes", strings.NewReader("plain text"))
			r.Header.Set("Content-Length", "10")
			r.Header.Set("Authorization", "Bearer gfp_v1_accepted")
			r.Header.Set("Content-Type", "text/plain")
			r.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
			result := serve(h, r)
			message := "content type is not supported"
			if test.retryAfter {
				message = "too many requests"
			}
			assertErrorEnvelope(t, result, test.status, test.code, message)
			if test.retryAfter && result.Header().Get("Retry-After") != "1" {
				t.Fatalf("Retry-After = %q, want 1", result.Header().Get("Retry-After"))
			}
		})
	}
}

func TestLocalRateLimiterPoliciesConcurrencyCapacityAndRefill(t *testing.T) {
	clock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	limiter, err := newLocalRateLimiter(clock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	ip := net.ParseIP("2001:db8::1")
	start := make(chan struct{})
	results := make(chan bool, 40)
	var wait sync.WaitGroup
	for i := 0; i < 40; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			allowed, _ := limiter.Allow(ip, RateLimitBeginLogin)
			results <- allowed
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	allowed := 0
	for result := range results {
		if result {
			allowed++
		}
	}
	if allowed != 5 {
		t.Fatalf("concurrent begin-login allowances = %d, want 5", allowed)
	}
	clock.Advance(12 * time.Second)
	if ok, retry := limiter.Allow(net.ParseIP("2001:0db8:0:0:0:0:0:1"), RateLimitBeginLogin); !ok || retry != 0 {
		t.Fatalf("refilled canonical IPv6 allowance = %v, retry %v", ok, retry)
	}

	prefixClock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	prefixes, err := newLocalRateLimiter(prefixClock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 5; i++ {
		if ok, _ := prefixes.Allow(net.ParseIP(fmt.Sprintf("2001:db8::%x", i)), RateLimitTokenAuthentication); !ok {
			t.Fatalf("same /64 token attempt %d denied", i)
		}
	}
	if ok, retry := prefixes.Allow(net.ParseIP("2001:db8::ffff"), RateLimitTokenAuthentication); ok || retry <= 0 {
		t.Fatalf("rotated same /64 allowance = %v, retry %v", ok, retry)
	}
	for i := 1; i <= 5; i++ {
		if ok, _ := prefixes.Allow(net.ParseIP(fmt.Sprintf("2001:db8:0:1::%x", i)), RateLimitTokenAuthentication); !ok {
			t.Fatalf("independent /64 token attempt %d denied", i)
		}
	}
	for i := 0; i < 5; i++ {
		if ok, _ := prefixes.Allow(net.ParseIP("192.0.2.1"), RateLimitTokenAuthentication); !ok {
			t.Fatalf("IPv4 token attempt %d denied", i+1)
		}
	}
	if ok, _ := prefixes.Allow(net.ParseIP("192.0.2.2"), RateLimitTokenAuthentication); !ok {
		t.Fatal("distinct IPv4 client shared a token bucket")
	}

	globalClock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	global, err := newLocalRateLimiter(globalClock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 500; i++ {
		if ok, _ := global.Allow(net.ParseIP(fmt.Sprintf("2001:db8:%x::1", i)), RateLimitTokenAuthentication); !ok {
			t.Fatalf("global token attempt %d denied", i)
		}
	}
	if ok, retry := global.Allow(net.ParseIP("2001:db8:ffff::1"), RateLimitTokenAuthentication); ok || retry <= 0 {
		t.Fatalf("global token overflow allowance = %v, retry %v", ok, retry)
	}
	globalClock.Advance(time.Minute)
	if ok, _ := global.Allow(net.ParseIP("2001:db8:ffff::1"), RateLimitTokenAuthentication); !ok {
		t.Fatal("global token limit did not refill after one minute")
	}

	capacityClock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	bounded, err := newLocalRateLimiter(capacityClock.Now, 2)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := bounded.Allow(net.ParseIP("192.0.2.1"), RateLimitBeginLogin); !ok {
		t.Fatal("first bounded key denied")
	}
	if ok, _ := bounded.Allow(net.ParseIP("192.0.2.1"), RateLimitTokenAuthentication); !ok {
		t.Fatal("second bounded key denied")
	}
	if ok, retry := bounded.Allow(net.ParseIP("192.0.2.2"), RateLimitBeginLogin); ok || retry <= 0 || len(bounded.clients) != 2 {
		t.Fatalf("capacity overflow = %v retry=%v entries=%d", ok, retry, len(bounded.clients))
	}
	capacityClock.Advance(time.Minute)
	if ok, _ := bounded.Allow(net.ParseIP("192.0.2.2"), RateLimitBeginLogin); !ok || len(bounded.clients) > 2 {
		t.Fatalf("capacity did not reclaim deterministically: allowed=%v entries=%d", ok, len(bounded.clients))
	}
	capacityClock.Set(time.Unix(1_699_999_999, 0))
	if ok, retry := bounded.Allow(net.ParseIP("192.0.2.2"), RateLimitBeginLogin); ok || retry != time.Minute {
		t.Fatalf("rewound clock allowance = %v retry=%v", ok, retry)
	}
}

func TestRequestRateLimiterPseudonymsBoundsAndFailClosed(t *testing.T) {
	clock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	limiter, err := newRequestRateLimiter(clock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	ip := net.ParseIP("192.0.2.1")
	for index := 0; index < requestRateLimit; index++ {
		if allowed, retry := limiter.Allow(ip, nil); !allowed || retry != 0 {
			t.Fatalf("site request %d allowed=%v retry=%v", index+1, allowed, retry)
		}
	}
	if allowed, retry := limiter.Allow(ip, nil); allowed || retry <= 0 {
		t.Fatalf("site overflow allowed=%v retry=%v", allowed, retry)
	}

	ipv6Site, err := newRequestRateLimiter(clock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < requestRateLimit; index++ {
		client := net.ParseIP(fmt.Sprintf("2001:db8:10:20::%x", index+1))
		if allowed, retry := ipv6Site.Allow(client, nil); !allowed || retry != 0 {
			t.Fatalf("same-/64 site request %d allowed=%v retry=%v", index+1, allowed, retry)
		}
	}
	if allowed, retry := ipv6Site.Allow(net.ParseIP("2001:db8:10:20::ffff"), nil); allowed || retry <= 0 {
		t.Fatalf("same-/64 site overflow allowed=%v retry=%v", allowed, retry)
	}
	if allowed, retry := ipv6Site.Allow(net.ParseIP("2001:db8:10:21::1"), nil); !allowed || retry != 0 {
		t.Fatalf("different-/64 site request allowed=%v retry=%v", allowed, retry)
	}
	if len(ipv6Site.site) != 2 {
		t.Fatalf("site IPv6 /64 entries = %d, want 2", len(ipv6Site.site))
	}

	key := bytes.Repeat([]byte{0x71}, capabilityPseudonymKeyLength)
	token := "gfs_v1_never-store-this-raw-capability"
	pseudonym := capabilityPseudonym(key, token)
	if pseudonym == capabilityPseudonym(bytes.Repeat([]byte{0x72}, capabilityPseudonymKeyLength), token) || pseudonym == capabilityPseudonym(key, token+"-different") {
		t.Fatal("capability pseudonym did not bind both the dedicated key and token")
	}
	for index := 0; index < requestRateLimit; index++ {
		client := net.ParseIP(fmt.Sprintf("2001:db8:%x::1", index+1))
		if allowed, retry := limiter.Allow(client, &pseudonym); !allowed || retry != 0 {
			t.Fatalf("capability request %d allowed=%v retry=%v", index+1, allowed, retry)
		}
	}
	if allowed, retry := limiter.Allow(net.ParseIP("2001:db8:ffff::1"), &pseudonym); allowed || retry <= 0 {
		t.Fatalf("capability overflow allowed=%v retry=%v", allowed, retry)
	}
	if len(limiter.capabilities) != 1 {
		t.Fatalf("capability map entries = %d, want one pseudonym", len(limiter.capabilities))
	}

	shareClients, err := newRequestRateLimiter(clock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < requestRateLimit; index++ {
		client := net.ParseIP(fmt.Sprintf("2001:db8:30:40::%x", index+1))
		capability := capabilityPseudonym(key, fmt.Sprintf("rotating-capability-%d", index))
		if allowed, retry := shareClients.Allow(client, &capability); !allowed || retry != 0 {
			t.Fatalf("same-/64 Share request %d allowed=%v retry=%v", index+1, allowed, retry)
		}
	}
	shareClientKey, valid := canonicalIPKey(net.ParseIP("2001:db8:30:40::1"))
	if !valid {
		t.Fatal("Share client IPv6 fixture is invalid")
	}
	shareClients.mu.Lock()
	siteBucket := shareClients.site[shareClientKey]
	siteBucket.tokens = requestRateLimit
	shareClients.site[shareClientKey] = siteBucket
	shareClients.mu.Unlock()
	overflowCapability := capabilityPseudonym(key, "overflow-capability")
	if allowed, retry := shareClients.Allow(net.ParseIP("2001:db8:30:40::ffff"), &overflowCapability); allowed || retry <= 0 {
		t.Fatalf("same-/64 Share per-IP overflow allowed=%v retry=%v", allowed, retry)
	}
	isolatedCapability := capabilityPseudonym(key, "isolated-capability")
	if allowed, retry := shareClients.Allow(net.ParseIP("2001:db8:30:41::1"), &isolatedCapability); !allowed || retry != 0 {
		t.Fatalf("different-/64 Share request allowed=%v retry=%v", allowed, retry)
	}
	if len(shareClients.shareClients) != 2 {
		t.Fatalf("Share client IPv6 /64 entries = %d, want 2", len(shareClients.shareClients))
	}

	bounded, err := newRequestRateLimiter(clock.Now, 2)
	if err != nil {
		t.Fatal(err)
	}
	if allowed, _ := bounded.Allow(net.ParseIP("198.51.100.1"), nil); !allowed {
		t.Fatal("first bounded site request denied")
	}
	if allowed, _ := bounded.Allow(net.ParseIP("198.51.100.2"), nil); !allowed {
		t.Fatal("second bounded site request denied")
	}
	if allowed, retry := bounded.Allow(net.ParseIP("198.51.100.3"), nil); allowed || retry <= 0 || len(bounded.site) != 2 {
		t.Fatalf("bounded overflow allowed=%v retry=%v entries=%d", allowed, retry, len(bounded.site))
	}
}

func TestDownloadAdmissionDimensionsAndIdempotentRelease(t *testing.T) {
	t.Run("per IP", func(t *testing.T) {
		admission := newDownloadAdmission(maxConcurrentDownloads, maxDownloadsPerIP, maxDownloadsPerShare)
		ip := net.ParseIP("192.0.2.1")
		releases := make([]func(), 0, maxDownloadsPerIP)
		for index := 0; index < maxDownloadsPerIP; index++ {
			capability := capabilityPseudonym([]byte("dedicated-test-key-material-12345"), fmt.Sprintf("cap-%d", index))
			release, allowed := admission.TryAcquire(ip, &capability)
			if !allowed {
				t.Fatalf("per-IP acquisition %d denied", index+1)
			}
			releases = append(releases, release)
		}
		if _, allowed := admission.TryAcquire(ip, nil); allowed {
			t.Fatal("per-IP overflow allowed")
		}
		releases[0]()
		releases[0]()
		if release, allowed := admission.TryAcquire(ip, nil); !allowed {
			t.Fatal("idempotently released per-IP permit was not reusable")
		} else {
			release()
		}
		for _, release := range releases[1:] {
			release()
		}
	})

	t.Run("per IPv6 /64", func(t *testing.T) {
		admission := newDownloadAdmission(maxConcurrentDownloads, maxDownloadsPerIP, maxDownloadsPerShare)
		releases := make([]func(), 0, maxDownloadsPerIP)
		for index := 0; index < maxDownloadsPerIP; index++ {
			client := net.ParseIP(fmt.Sprintf("2001:db8:50:60::%x", index+1))
			capability := capabilityPseudonym([]byte("dedicated-test-key-material-12345"), fmt.Sprintf("ipv6-cap-%d", index))
			release, allowed := admission.TryAcquire(client, &capability)
			if !allowed {
				t.Fatalf("same-/64 download acquisition %d denied", index+1)
			}
			releases = append(releases, release)
		}
		overflowCapability := capabilityPseudonym([]byte("dedicated-test-key-material-12345"), "ipv6-overflow")
		if _, allowed := admission.TryAcquire(net.ParseIP("2001:db8:50:60::ffff"), &overflowCapability); allowed {
			t.Fatal("same-/64 download overflow allowed")
		}
		isolatedCapability := capabilityPseudonym([]byte("dedicated-test-key-material-12345"), "ipv6-isolated")
		isolatedRelease, allowed := admission.TryAcquire(net.ParseIP("2001:db8:50:61::1"), &isolatedCapability)
		if !allowed {
			t.Fatal("different-/64 download acquisition denied")
		}
		if len(admission.clients) != 2 {
			t.Fatalf("download IPv6 /64 entries = %d, want 2", len(admission.clients))
		}
		isolatedRelease()
		for _, release := range releases {
			release()
		}
	})

	t.Run("per Share", func(t *testing.T) {
		admission := newDownloadAdmission(maxConcurrentDownloads, maxDownloadsPerIP, maxDownloadsPerShare)
		capability := capabilityPseudonym([]byte("dedicated-test-key-material-12345"), "shared")
		var releases []func()
		for index := 0; index < maxDownloadsPerShare; index++ {
			release, allowed := admission.TryAcquire(net.ParseIP(fmt.Sprintf("198.51.100.%d", index+1)), &capability)
			if !allowed {
				t.Fatalf("per-Share acquisition %d denied", index+1)
			}
			releases = append(releases, release)
		}
		if _, allowed := admission.TryAcquire(net.ParseIP("198.51.100.100"), &capability); allowed {
			t.Fatal("per-Share overflow allowed")
		}
		for _, release := range releases {
			release()
		}
	})

	t.Run("global", func(t *testing.T) {
		admission := newDownloadAdmission(maxConcurrentDownloads, maxDownloadsPerIP, maxDownloadsPerShare)
		releases := make([]func(), 0, maxConcurrentDownloads)
		for index := 0; index < maxConcurrentDownloads; index++ {
			ip := net.ParseIP(fmt.Sprintf("2001:db8:%x::1", index+1))
			release, allowed := admission.TryAcquire(ip, nil)
			if !allowed {
				t.Fatalf("global acquisition %d denied", index+1)
			}
			releases = append(releases, release)
		}
		if _, allowed := admission.TryAcquire(net.ParseIP("2001:db8:ffff::1"), nil); allowed {
			t.Fatal("global overflow allowed")
		}
		for _, release := range releases {
			release()
		}
	})
}

func TestAggregateBandwidthLimiterHonorsContext(t *testing.T) {
	limiter := newAggregateBandwidthLimiter(time.Now, 1)
	limiter.mu.Lock()
	limiter.global.tokens = 0
	limiter.global.last = time.Now()
	limiter.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if err := limiter.Wait(ctx, authn.DownloadBandwidthPolicy{GlobalBPS: 1}, downloadCopyBufferSize); !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait(canceled) error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("canceled bandwidth wait took %v", elapsed)
	}
}

func TestAggregateBandwidthLimiterSharesGroupAndUserBuckets(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := newAggregateBandwidthLimiter(func() time.Time { return now }, 100)
	first := authn.DownloadBandwidthPolicy{GlobalBPS: 100, GroupID: 7, GroupBPS: 2, UserID: 11, UserBPS: 1}
	if err := limiter.Wait(context.Background(), first, 1); err != nil {
		t.Fatal(err)
	}
	if limiter.global.tokens != 99 || limiter.groups[7].tokens != 1 || limiter.users[11].tokens != 0 {
		t.Fatalf("first deduction = global:%v group:%v user:%v", limiter.global.tokens, limiter.groups[7].tokens, limiter.users[11].tokens)
	}
	otherUser := authn.DownloadBandwidthPolicy{GlobalBPS: 100, GroupID: 7, GroupBPS: 2, UserID: 12}
	if err := limiter.Wait(context.Background(), otherUser, 1); err != nil {
		t.Fatal(err)
	}
	if limiter.groups[7].tokens != 0 || limiter.global.tokens != 98 {
		t.Fatalf("shared Group deduction = group:%v global:%v", limiter.groups[7].tokens, limiter.global.tokens)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := limiter.Wait(ctx, first, 1); !errors.Is(err, context.Canceled) || limiter.global.tokens != 98 {
		t.Fatalf("canceled request deducted tokens: err=%v global=%v", err, limiter.global.tokens)
	}
	otherGroup := authn.DownloadBandwidthPolicy{GlobalBPS: 100, GroupID: 8, GroupBPS: 2, UserID: 11, UserBPS: 1}
	if err := limiter.Wait(ctx, otherGroup, 1); !errors.Is(err, context.Canceled) || limiter.users[11].tokens != 0 {
		t.Fatalf("same user across Groups bypassed user bucket: err=%v user=%v", err, limiter.users[11].tokens)
	}
}

func TestConcurrentBandwidthWriters(t *testing.T) {
	const rate = 64 << 10
	data := make([]byte, rate)
	for _, tc := range []struct {
		name                string
		global, group, user int64
	}{{"global", rate, 0, 0}, {"group", 0, rate, 0}, {"user", 0, 0, rate / 2}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			limiter := newAggregateBandwidthLimiter(time.Now, tc.global)
			start := make(chan struct{})
			results := make(chan error, 2)
			for _, id := range []int64{11, 12} {
				go func() {
					policy := authn.DownloadBandwidthPolicy{GlobalBPS: tc.global, GroupID: 7, GroupBPS: tc.group, UserID: id, UserBPS: tc.user}
					w := bandwidthWriter{ctx: ctx, writer: io.Discard, limiter: limiter, policy: policy}
					<-start
					_, err := w.Write(data)
					results <- err
				}()
			}
			began := time.Now()
			close(start)
			first, second := <-results, <-results
			elapsed := time.Since(began)
			// The first 64 KiB use the initial burst; the next 64 KiB need one second.
			if first != nil || second != nil || elapsed < time.Second {
				t.Fatalf("elapsed=%v errors=%v/%v", elapsed, first, second)
			}
			t.Logf("elapsed=%v post-burst aggregate=%.0f B/s", elapsed, rate/elapsed.Seconds())
		})
	}
}

func TestBandwidthWriterSplitsLowRateAndPreservesPartialBytes(t *testing.T) {
	limiter := newAggregateBandwidthLimiter(time.Now, 1)
	ctx, cancel := context.WithCancel(context.Background())
	var payload bytes.Buffer
	firstByte := make(chan struct{}, 1)
	writer := &bandwidthWriter{ctx: ctx, writer: signalWriter{Writer: &payload, signal: firstByte}, limiter: limiter, policy: authn.DownloadBandwidthPolicy{GlobalBPS: 1}}
	done := make(chan struct{})
	var written int
	var writeErr error
	go func() {
		written, writeErr = writer.Write([]byte("abc"))
		close(done)
	}()
	select {
	case <-firstByte:
	case <-time.After(time.Second):
		cancel()
		<-done
		t.Fatal("first byte was delayed by full 3-byte request")
	}
	cancel()
	<-done
	if written != 1 || !errors.Is(writeErr, context.Canceled) || payload.String() != "a" {
		t.Fatalf("interrupted writer = written:%d err:%v payload:%q", written, writeErr, payload.String())
	}
}

type signalWriter struct {
	io.Writer
	signal chan<- struct{}
}

func (w signalWriter) Write(value []byte) (int, error) {
	n, err := w.Writer.Write(value)
	select {
	case w.signal <- struct{}{}:
	default:
	}
	return n, err
}

func TestDownloadAdmissionConfiguredLimits(t *testing.T) {
	admission := newDownloadAdmission(2, 1, 1)
	share := capabilityPseudonym([]byte("dedicated-test-key-material-12345"), "shared")
	first, ok := admission.TryAcquire(net.ParseIP("192.0.2.1"), &share)
	if !ok {
		t.Fatal("first configured download denied")
	}
	if _, ok := admission.TryAcquire(net.ParseIP("192.0.2.1"), nil); ok {
		t.Fatal("configured IP limit bypassed")
	}
	if _, ok := admission.TryAcquire(net.ParseIP("192.0.2.2"), &share); ok {
		t.Fatal("configured Share limit bypassed")
	}
	second, ok := admission.TryAcquire(net.ParseIP("192.0.2.2"), nil)
	if !ok {
		t.Fatal("second configured download denied")
	}
	if _, ok := admission.TryAcquire(net.ParseIP("192.0.2.3"), nil); ok {
		t.Fatal("configured global limit bypassed")
	}
	first()
	second()
}

type rateLimitCall struct {
	ip        net.IP
	operation RateLimitOperation
}

type recordingRateLimiter struct {
	allowed    bool
	retryAfter time.Duration
	calls      []rateLimitCall
}

type operationRateLimiter struct {
	denied     RateLimitOperation
	retryAfter time.Duration
	calls      []RateLimitOperation
}

func (l *operationRateLimiter) Allow(_ net.IP, operation RateLimitOperation) (bool, time.Duration) {
	l.calls = append(l.calls, operation)
	if operation == l.denied {
		return false, l.retryAfter
	}
	return true, 0
}

func (l *recordingRateLimiter) Allow(ip net.IP, operation RateLimitOperation) (bool, time.Duration) {
	l.calls = append(l.calls, rateLimitCall{ip: append(net.IP(nil), ip...), operation: operation})
	return l.allowed, l.retryAfter
}

type countingProxyEvaluator struct {
	TrustedProxyEvaluator
	calls int
}

func (e *countingProxyEvaluator) Evaluate(r *http.Request) (httpsecurity.ClientInfo, error) {
	e.calls++
	return e.TrustedProxyEvaluator.Evaluate(r)
}

type rateLimitTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *rateLimitTestClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *rateLimitTestClock) Advance(duration time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(duration)
	c.mu.Unlock()
}

func (c *rateLimitTestClock) Set(now time.Time) {
	c.mu.Lock()
	c.now = now
	c.mu.Unlock()
}

func assertErrorEnvelope(t *testing.T, result *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()
	if result.Code != status {
		t.Fatalf("status = %d body=%s, want %d", result.Code, result.Body.String(), status)
	}
	var response errorEnvelope
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if response.Error.Code != code || response.Error.Message != message || response.Error.RequestID == "" || response.Error.RequestID != result.Header().Get(httpsecurity.RequestIDHeader) {
		t.Fatalf("error response = %#v request header=%q", response.Error, result.Header().Get(httpsecurity.RequestIDHeader))
	}
}

func assertRateLimited(t *testing.T, result *httptest.ResponseRecorder) {
	t.Helper()
	assertErrorEnvelope(t, result, http.StatusTooManyRequests, "too_many_requests", "too many requests")
	retry := result.Header().Get("Retry-After")
	if retry == "" || retry[0] == '0' {
		t.Fatalf("Retry-After = %q, want canonical positive decimal", retry)
	}
	for i := range retry {
		if retry[i] < '0' || retry[i] > '9' {
			t.Fatalf("Retry-After = %q, want canonical positive decimal", retry)
		}
	}
}
