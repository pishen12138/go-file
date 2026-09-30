package secureapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
)

const (
	p4ShareTokenPrefix = "gfs_v2_"
	p4ShareTokenLength = len(p4ShareTokenPrefix) + 43
	p4MaximumCursor    = 4096
	p4PageCSP          = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; font-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
)

type p4CreateShareInput struct {
	TargetType  p1RequiredString `json:"target_type"`
	TargetID    p1RequiredInt64  `json:"target_id"`
	ExpiresAt   p4RequiredTime   `json:"expires_at"`
	MaxDownload p1NullableInt64  `json:"max_downloads"`
}

type p4RequiredTime struct {
	present bool
	value   time.Time
}

func (value *p4RequiredTime) UnmarshalJSON(data []byte) error {
	value.present = true
	var text string
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) || json.Unmarshal(data, &text) != nil || !strings.HasSuffix(text, "Z") {
		return errInvalidRequest
	}
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return errInvalidRequest
	}
	value.value = parsed.UTC()
	return nil
}

func (a *app) p4ListShares(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	pageRequest, err := p1PageRequest(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListSharesV2(c.Request.Context(), principal.actor, pageRequest)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if page.Shares == nil {
		page.Shares = []authn.ShareV2Management{}
	}
	if page.HasMore != (page.NextBeforeID != nil) || page.NextBeforeID != nil && *page.NextBeforeID <= 0 {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, page)
}

func (a *app) p4CreateShare(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	var input p4CreateShareInput
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.TargetType.present || !input.TargetID.present ||
		!input.ExpiresAt.present || !input.MaxDownload.present || input.TargetID.value <= 0 ||
		input.TargetType.value != authn.ShareV2TargetResource && input.TargetType.value != authn.ShareV2TargetFolder ||
		input.MaxDownload.value != nil && *input.MaxDownload.value <= 0 {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	credentials, err := a.auth.CreateShareV2(c.Request.Context(), principal.actor, authn.CreateShareV2Request{
		TargetType: input.TargetType.value, TargetID: input.TargetID.value, ExpiresAt: input.ExpiresAt.value,
		MaxDownloads: input.MaxDownload.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		p4WriteOwnerError(c.Writer, c.Request, err)
		return
	}
	authority, ok := requestAuthority(c.Request)
	if !ok || !p4ValidShareToken(credentials.Token) || credentials.Metadata.ID <= 0 ||
		credentials.Metadata.TargetType != input.TargetType.value || credentials.Metadata.TargetID != input.TargetID.value {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	detailURL := authority.Origin + "/s/" + credentials.Token
	var downloadURL *string
	if credentials.Metadata.TargetType == authn.ShareV2TargetResource {
		value := detailURL + "/download"
		downloadURL = &value
	} else if credentials.Metadata.TargetType != authn.ShareV2TargetFolder {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		Share       authn.ShareV2Management `json:"share"`
		DetailURL   string                  `json:"detail_url"`
		DownloadURL *string                 `json:"download_url"`
	}{Share: credentials.Metadata, DetailURL: detailURL, DownloadURL: downloadURL})
}

func (a *app) p4RevokeShare(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	shareID, err := canonicalPositiveDecimal(c.Param("shareID"))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	revokedID, err := a.auth.RevokeShareV2(c.Request.Context(), principal.actor, authn.RevokeShareV2Request{ShareID: shareID, Audit: auditMetadata(c.Request, authn.SourceWeb)})
	if err != nil {
		p4WriteOwnerError(c.Writer, c.Request, err)
		return
	}
	if revokedID != shareID {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		RevokedShareID int64 `json:"revoked_share_id"`
	}{RevokedShareID: revokedID})
}

func (a *app) p4SharePage(c *gin.Context) {
	token, ok := p4ShareToken(c)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	if err := a.auth.ResolveShareV2Page(c.Request.Context(), token); err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	request := c.Request.Clone(c.Request.Context())
	request.URL.Path = "/"
	request.URL.RawPath = ""
	request.URL.RawQuery = ""
	request.URL.ForceQuery = false
	request.RequestURI = "/"
	a.webUI.ServeHTTP(&p4PageWriter{ResponseWriter: c.Writer}, request)
}

func (a *app) p4ShareMetadata(c *gin.Context) {
	token, ok := p4ShareToken(c)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	metadata, err := a.auth.GetShareV2Metadata(c.Request.Context(), token)
	if err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	if !p4MakeMetadataURLsAbsolute(c.Request, token, &metadata) {
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrInternal)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Share authn.ShareV2Metadata `json:"share"`
	}{Share: metadata})
}

func (a *app) p4ShareEntries(c *gin.Context) {
	token, ok := p4ShareToken(c)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	query, err := p4EntriesQuery(c.Request)
	if err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	page, err := a.auth.ListShareV2Entries(c.Request.Context(), token, query)
	if err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	if page.Folders == nil {
		page.Folders = []authn.ShareV2ChildFolderEntry{}
	}
	if page.Files == nil {
		page.Files = []authn.ShareV2FileEntry{}
	}
	if !p4MakeEntryURLsAbsolute(c.Request, token, page.Files) || page.HasMore != (page.NextCursor != nil && *page.NextCursor != "") {
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrInternal)
		return
	}
	writeJSON(c.Writer, http.StatusOK, page)
}

func (a *app) p4ShareRootThumbnail(c *gin.Context) {
	a.p4ShareThumbnail(c, 0)
}

func (a *app) p4ShareFileThumbnail(c *gin.Context) {
	resourceID, ok := p4ShareResourceID(c)
	if !ok {
		return
	}
	a.p4ShareThumbnail(c, resourceID)
}

func (a *app) p4ShareThumbnail(c *gin.Context, resourceID int64) {
	token, ok := p4ShareToken(c)
	if !ok {
		return
	}
	if _, err := a.auth.ResolveShareV2Thumbnail(c.Request.Context(), token, resourceID); err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	if _, present := headerValues(c.Request.Header, "Range"); present {
		p4WriteAnonymousError(c.Writer, c.Request, errInvalidRequest)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	descriptor, err := a.auth.AdmitShareV2Thumbnail(c.Request.Context(), token, resourceID)
	if err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	admitted := true
	defer func() {
		if admitted {
			_ = a.releaseTrafficAttempt(c.Request.Context(), descriptor.TrafficAttemptID)
		}
	}()
	blob, ok := a.p4OpenThumbnailBlob(c, descriptor)
	if !ok {
		return
	}
	defer blob.Close()
	refreshed, err := a.auth.CommitShareV2Thumbnail(c.Request.Context(), token, descriptor)
	if err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	admitted = false
	if !p4SameShareThumbnail(descriptor, refreshed) {
		panic(http.ErrAbortHandler)
	}
	setShareSecurityHeaders(c.Writer.Header())
	c.Header("Content-Type", "image/png")
	c.Header("Content-Length", strconv.FormatInt(refreshed.SizeBytes, 10))
	c.Status(http.StatusOK)
	writer := &bandwidthWriter{ctx: c.Request.Context(), writer: c.Writer, limiter: a.bandwidth, policy: refreshed.Bandwidth}
	written, streamErr := io.CopyBuffer(writer, io.LimitReader(blob, refreshed.SizeBytes), make([]byte, downloadCopyBufferSize))
	outcome := authn.ShareV2TransferCompleted
	if streamErr != nil || written != refreshed.SizeBytes {
		outcome = authn.ShareV2TransferInterrupted
	}
	settleErr := a.settleTrafficAttempt(c.Request.Context(), refreshed.TrafficAttemptID, outcome, written)
	if streamErr != nil || written != refreshed.SizeBytes || settleErr != nil {
		panic(http.ErrAbortHandler)
	}
}

func (a *app) p4OpenThumbnailBlob(c *gin.Context, descriptor authn.ShareV2ThumbnailDescriptor) (intake.VerifiedBlob, bool) {
	releaseHash, allowed := tryAcquire(a.hashSlots)
	if !allowed {
		writeCapacityError(c.Writer, c.Request)
		return nil, false
	}
	permit := &hashPermit{release: releaseHash}
	defer permit.Release()
	blob, err := a.intake.OpenVerifiedBlob(c.Request.Context(), intake.BlobDescriptor{StorageKey: descriptor.StorageKey, ArtifactID: descriptor.ArtifactID, ArtifactIdentity: descriptor.ArtifactIdentity, Size: descriptor.SizeBytes, SHA256: descriptor.SHA256})
	if err != nil || blob == nil {
		if blob != nil {
			_ = blob.Close()
		}
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrNotFound)
		return nil, false
	}
	if descriptor.SizeBytes < 0 || blob.Size() != descriptor.SizeBytes {
		_ = blob.Close()
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrNotFound)
		return nil, false
	}
	return blob, true
}

func p4SameShareThumbnail(left, right authn.ShareV2ThumbnailDescriptor) bool {
	return left.TrafficAttemptID == right.TrafficAttemptID && left.ShareID == right.ShareID && left.ResourceID == right.ResourceID && left.OwnerUserID == right.OwnerUserID && left.BlobID == right.BlobID && left.StorageKey == right.StorageKey && left.ArtifactID == right.ArtifactID && left.ArtifactIdentity == right.ArtifactIdentity && left.SizeBytes == right.SizeBytes && left.SHA256 == right.SHA256 && left.Width == right.Width && left.Height == right.Height
}

func (a *app) p4GetShareRootDownload(c *gin.Context) {
	a.p4ShareDownload(c, 0, false)
}

func (a *app) p4HeadShareRootDownload(c *gin.Context) {
	a.p4ShareDownload(c, 0, true)
}

func (a *app) p4GetShareFileDownload(c *gin.Context) {
	resourceID, ok := p4ShareResourceID(c)
	if !ok {
		return
	}
	a.p4ShareDownload(c, resourceID, false)
}

func (a *app) p4HeadShareFileDownload(c *gin.Context) {
	resourceID, ok := p4ShareResourceID(c)
	if !ok {
		return
	}
	a.p4ShareDownload(c, resourceID, true)
}

func (a *app) p4ShareDownload(c *gin.Context, resourceID int64, head bool) {
	token, ok := p4ShareToken(c)
	if !ok {
		return
	}
	probe, err := a.auth.ResolveShareV2Download(c.Request.Context(), token, resourceID)
	if err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	if _, present := headerValues(c.Request.Header, "Range"); present {
		p4WriteAnonymousError(c.Writer, c.Request, errInvalidRequest)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	if head {
		a.p4HeadShareDownload(c, token, resourceID, probe)
		return
	}
	a.p4GetShareDownload(c, token, resourceID)
}

func (a *app) p4HeadShareDownload(c *gin.Context, token string, resourceID int64, descriptor authn.ShareV2DownloadDescriptor) {
	blob, ok := a.p4OpenShareBlob(c, descriptor)
	if !ok {
		return
	}
	defer blob.Close()
	refreshed, err := a.auth.ResolveShareV2Download(c.Request.Context(), token, resourceID)
	if err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	if !p4SameShareBlob(descriptor, refreshed) {
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrAuditIntegrity)
		return
	}
	disposition, ok := p4DownloadDisposition(c, refreshed)
	if !ok {
		return
	}
	p4SetDownloadHeaders(c, refreshed, disposition)
	c.Status(http.StatusOK)
}

func (a *app) p4GetShareDownload(c *gin.Context, token string, resourceID int64) {
	descriptor, err := a.auth.AdmitShareV2Download(c.Request.Context(), token, resourceID)
	if err != nil {
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	admitted := true
	defer func() {
		if admitted {
			_ = a.p4ReleaseShareAttempt(c.Request.Context(), descriptor.AttemptID)
		}
	}()
	blob, ok := a.p4OpenShareBlob(c, descriptor)
	if !ok {
		return
	}
	defer blob.Close()
	disposition, ok := p4DownloadDisposition(c, descriptor)
	if !ok {
		return
	}
	refreshed, err := a.auth.CommitShareV2Download(c.Request.Context(), descriptor)
	if err != nil {
		if errors.Is(err, authn.ErrNotFound) {
			admitted = false
		}
		p4WriteAnonymousError(c.Writer, c.Request, err)
		return
	}
	admitted = false
	if !p4SameShareBlob(descriptor, refreshed) {
		panic(http.ErrAbortHandler)
	}
	disposition, ok = p4DownloadDisposition(c, refreshed)
	if !ok {
		panic(http.ErrAbortHandler)
	}
	p4SetDownloadHeaders(c, refreshed, disposition)
	c.Status(http.StatusOK)
	writer := &bandwidthWriter{ctx: c.Request.Context(), writer: c.Writer, limiter: a.bandwidth, policy: refreshed.Bandwidth}
	written, streamErr := io.CopyBuffer(writer, io.LimitReader(blob, descriptor.SizeBytes), make([]byte, downloadCopyBufferSize))
	outcome := authn.ShareV2TransferCompleted
	if streamErr != nil || written != descriptor.SizeBytes {
		outcome = authn.ShareV2TransferInterrupted
	}
	settleErr := a.p4SettleShareAttempt(c.Request.Context(), descriptor.AttemptID, outcome, written)
	if streamErr != nil || written != descriptor.SizeBytes || settleErr != nil {
		panic(http.ErrAbortHandler)
	}
}

func (a *app) p4OpenShareBlob(c *gin.Context, descriptor authn.ShareV2DownloadDescriptor) (intake.VerifiedBlob, bool) {
	releaseHash, allowed := tryAcquire(a.hashSlots)
	if !allowed {
		writeCapacityError(c.Writer, c.Request)
		return nil, false
	}
	permit := &hashPermit{release: releaseHash}
	defer permit.Release()
	blob, err := a.intake.OpenVerifiedBlob(c.Request.Context(), p4BlobDescriptor(descriptor))
	if err != nil || blob == nil {
		if blob != nil {
			_ = blob.Close()
		}
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrInternal)
		return nil, false
	}
	if descriptor.SizeBytes < 0 || blob.Size() != descriptor.SizeBytes {
		_ = blob.Close()
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrAuditIntegrity)
		return nil, false
	}
	return blob, true
}

func (a *app) p4ReleaseShareAttempt(requestContext context.Context, attemptID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(requestContext), 5*time.Second)
	defer cancel()
	return a.auth.ReleaseShareV2Download(ctx, attemptID)
}

func (a *app) p4SettleShareAttempt(requestContext context.Context, attemptID, outcome string, actualBytes int64) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(requestContext), 5*time.Second)
	defer cancel()
	return a.auth.SettleShareV2Download(ctx, attemptID, outcome, actualBytes)
}

func p4BlobDescriptor(descriptor authn.ShareV2DownloadDescriptor) intake.BlobDescriptor {
	return intake.BlobDescriptor{StorageKey: descriptor.StorageKey, ArtifactID: descriptor.ArtifactID, ArtifactIdentity: descriptor.ArtifactIdentity, Size: descriptor.SizeBytes, SHA256: descriptor.SHA256}
}

func p4SameShareBlob(left, right authn.ShareV2DownloadDescriptor) bool {
	return left.ShareID == right.ShareID && left.ResourceID == right.ResourceID && left.OwnerUserID == right.OwnerUserID && left.BlobID == right.BlobID && left.StorageKey == right.StorageKey && left.ArtifactID == right.ArtifactID && left.ArtifactIdentity == right.ArtifactIdentity && left.SizeBytes == right.SizeBytes && left.SHA256 == right.SHA256
}

func p4DownloadDisposition(c *gin.Context, descriptor authn.ShareV2DownloadDescriptor) (string, bool) {
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": descriptor.Name})
	if disposition == "" {
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrInternal)
		return "", false
	}
	return disposition, true
}

func p4SetDownloadHeaders(c *gin.Context, descriptor authn.ShareV2DownloadDescriptor, disposition string) {
	setShareSecurityHeaders(c.Writer.Header())
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", disposition)
	c.Header("Content-Length", strconv.FormatInt(descriptor.SizeBytes, 10))
}

func p4ShareResourceID(c *gin.Context) (int64, bool) {
	resourceID, err := canonicalPositiveDecimal(c.Param("resourceID"))
	if err != nil || c.Request.URL.RawPath != "" {
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrNotFound)
		return 0, false
	}
	return resourceID, true
}

func p4EntriesQuery(r *http.Request) (authn.ShareV2EntriesQuery, error) {
	values, err := p2Query(r, map[string]bool{"folder_id": true, "cursor": true, "limit": true})
	if err != nil {
		return authn.ShareV2EntriesQuery{}, err
	}
	query := authn.ShareV2EntriesQuery{Cursor: values["cursor"]}
	if len(query.Cursor) > p4MaximumCursor || !utf8.ValidString(query.Cursor) {
		return authn.ShareV2EntriesQuery{}, errInvalidRequest
	}
	if raw, present := values["folder_id"]; present {
		query.FolderID, err = canonicalPositiveDecimal(raw)
		if err != nil {
			return authn.ShareV2EntriesQuery{}, errInvalidRequest
		}
		query.HasFolderID = true
	}
	if raw, present := values["limit"]; present {
		limit, err := canonicalPositiveDecimal(raw)
		if err != nil || limit > 100 {
			return authn.ShareV2EntriesQuery{}, errInvalidRequest
		}
		query.Limit = int(limit)
	}
	return query, nil
}

func p4ShareToken(c *gin.Context) (string, bool) {
	token := c.Param("shareToken")
	if c.Request.URL.RawPath != "" || !p4ValidShareToken(token) {
		p4WriteAnonymousError(c.Writer, c.Request, authn.ErrNotFound)
		return "", false
	}
	return token, true
}

func p4ValidShareToken(token string) bool {
	if len(token) != p4ShareTokenLength || !strings.HasPrefix(token, p4ShareTokenPrefix) {
		return false
	}
	encoded := token[len(p4ShareTokenPrefix):]
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	return err == nil && len(decoded) == 32 && base64.RawURLEncoding.EncodeToString(decoded) == encoded
}

func p4MakeMetadataURLsAbsolute(r *http.Request, token string, metadata *authn.ShareV2Metadata) bool {
	authority, ok := requestAuthority(r)
	if !ok {
		return false
	}
	return p4MakeURLAbsolute(authority.Origin, "/s/"+token+"/thumbnail", &metadata.ThumbnailURL) &&
		p4MakeURLAbsolute(authority.Origin, "/s/"+token+"/download", &metadata.DownloadURL)
}

func p4MakeEntryURLsAbsolute(r *http.Request, token string, files []authn.ShareV2FileEntry) bool {
	authority, ok := requestAuthority(r)
	if !ok {
		return false
	}
	for index := range files {
		if files[index].ResourceID <= 0 {
			return false
		}
		prefix := "/s/" + token + "/files/" + strconv.FormatInt(files[index].ResourceID, 10)
		if files[index].DownloadURL != prefix+"/download" || !p4MakeURLAbsolute(authority.Origin, prefix+"/thumbnail", &files[index].ThumbnailURL) {
			return false
		}
		files[index].DownloadURL = authority.Origin + files[index].DownloadURL
	}
	return true
}

func p4MakeURLAbsolute(origin, expected string, value **string) bool {
	if *value == nil {
		return true
	}
	if **value != expected {
		return false
	}
	absolute := origin + expected
	*value = &absolute
	return true
}

func p4WriteOwnerError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, authn.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "not_found", "resource was not found", false)
		return
	}
	writeMappedError(w, r, err, false)
}

func p4WriteAnonymousError(w http.ResponseWriter, r *http.Request, err error) {
	setShareSecurityHeaders(w.Header())
	if errors.Is(err, authn.ErrTrafficQuotaExceeded) {
		writeError(w, r, http.StatusForbidden, "traffic_quota_exceeded", "monthly traffic quota is exceeded", false)
		return
	}
	if errors.Is(err, authn.ErrNotFound) || errors.Is(err, authn.ErrPermissionDenied) || errors.Is(err, authn.ErrUnauthenticated) {
		writeError(w, r, http.StatusNotFound, "not_found", "resource was not found", false)
		return
	}
	writeMappedError(w, r, err, false)
}

func setShareSecurityHeaders(header http.Header) {
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", httpsecurity.ContentSecurityPolicy)
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex, nofollow")
}

type p4PageWriter struct {
	http.ResponseWriter
}

func (w *p4PageWriter) WriteHeader(status int) {
	setShareSecurityHeaders(w.Header())
	w.Header().Set("Content-Security-Policy", p4PageCSP)
	w.ResponseWriter.WriteHeader(status)
}

func (w *p4PageWriter) Write(value []byte) (int, error) {
	setShareSecurityHeaders(w.Header())
	w.Header().Set("Content-Security-Policy", p4PageCSP)
	return w.ResponseWriter.Write(value)
}
