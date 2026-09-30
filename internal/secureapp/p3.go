package secureapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
)

const (
	p3DefaultPublicationLimit = 20
	p3MaximumPublicationLimit = 100
	p3MaximumCursorLength     = 4096
	p3MaximumUsernameLength   = 191
)

type p3RevokeInput struct {
	Reason p3RequiredString `json:"reason"`
}

type p3ClearBlockInput struct {
	Publish p1RequiredBool `json:"publish"`
}

type p3RequiredString struct {
	present bool
	value   string
}

func (value *p3RequiredString) UnmarshalJSON(data []byte) error {
	value.present = true
	if !utf8.Valid(data) || string(data) == "null" || !p3JSONStringHasOnlyScalars(data) || json.Unmarshal(data, &value.value) != nil {
		return errInvalidRequest
	}
	return nil
}

func p3JSONStringHasOnlyScalars(data []byte) bool {
	if len(data) < 2 || data[0] != '"' || data[len(data)-1] != '"' {
		return false
	}
	for index := 1; index < len(data)-1; index++ {
		if data[index] != '\\' {
			continue
		}
		index++
		if index >= len(data)-1 || data[index] != 'u' {
			continue
		}
		if index+4 >= len(data) {
			return false
		}
		first, ok := p3JSONHex(data[index+1 : index+5])
		if !ok {
			return false
		}
		index += 4
		switch {
		case first >= 0xd800 && first <= 0xdbff:
			if index+6 >= len(data) || data[index+1] != '\\' || data[index+2] != 'u' {
				return false
			}
			second, ok := p3JSONHex(data[index+3 : index+7])
			if !ok || second < 0xdc00 || second > 0xdfff {
				return false
			}
			index += 6
		case first >= 0xdc00 && first <= 0xdfff:
			return false
		}
	}
	return true
}

func p3JSONHex(value []byte) (uint16, bool) {
	if len(value) != 4 {
		return 0, false
	}
	var result uint16
	for _, character := range value {
		result <<= 4
		switch {
		case character >= '0' && character <= '9':
			result |= uint16(character - '0')
		case character >= 'a' && character <= 'f':
			result |= uint16(character-'a') + 10
		case character >= 'A' && character <= 'F':
			result |= uint16(character-'A') + 10
		default:
			return 0, false
		}
	}
	return result, true
}

type p3PublicationMutation func(context.Context, authn.Actor, int64, authn.AuditMetadata) (authn.ResourcePublication, error)

func (a *app) p3ListPublications(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	query, err := p3PublicPublicationQuery(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListPublications(c.Request.Context(), query)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if page.HasMore != (page.NextCursor != "") || len(page.NextCursor) > p3MaximumCursorLength {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	if page.Publications == nil {
		page.Publications = []authn.PublicPublication{}
	}
	for index := range page.Publications {
		if page.Publications[index].Tags == nil {
			page.Publications[index].Tags = []string{}
		}
	}
	writeJSON(c.Writer, http.StatusOK, page)
}

func (a *app) p3GetPublicPublication(c *gin.Context) {
	publicID, ok := p3PathPublicID(c)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	publication, err := a.auth.GetPublicPublication(c.Request.Context(), publicID)
	if err != nil {
		p3WritePublicError(c.Writer, c.Request, err)
		return
	}
	if publication.Tags == nil {
		publication.Tags = []string{}
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Publication authn.PublicPublication `json:"publication"`
	}{Publication: publication})
}

func (a *app) p3PublicPage(c *gin.Context) {
	publicID, ok := p3PathPublicID(c)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if _, err := a.auth.ResolvePublicDownload(c.Request.Context(), publicID); err != nil {
		p3WritePublicError(c.Writer, c.Request, err)
		return
	}
	setting, err := a.auth.SiteIndexing(c.Request.Context())
	if err != nil || !setting.Enabled {
		c.Header("X-Robots-Tag", "noindex, nofollow")
	}
	request := c.Request.Clone(c.Request.Context())
	request.URL.Path = "/"
	request.URL.RawPath = ""
	request.URL.RawQuery = ""
	request.URL.ForceQuery = false
	request.RequestURI = "/"
	a.webUI.ServeHTTP(c.Writer, request)
}

func (a *app) p3GetPublicAttachment(c *gin.Context) {
	a.p3PublicAttachment(c, false)
}

func (a *app) p3HeadPublicAttachment(c *gin.Context) {
	a.p3PublicAttachment(c, true)
}

func (a *app) p3PublicAttachment(c *gin.Context, head bool) {
	publicID, ok := p3PathPublicID(c)
	if !ok {
		return
	}
	descriptor, err := a.auth.ResolvePublicDownload(c.Request.Context(), publicID)
	if err != nil {
		p3WritePublicError(c.Writer, c.Request, err)
		return
	}
	if _, present := headerValues(c.Request.Header, "Range"); present {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	inlineMIME := p3ApprovedInlineMIME(descriptor.InlineMIME)
	var blob intake.VerifiedBlob
	var payload io.Reader
	etag := ""
	conditionalMatch := false
	if inlineMIME != "" {
		etag = `"` + descriptor.SHA256 + `"`
		values, present := headerValues(c.Request.Header, "If-None-Match")
		conditionalMatch = present && len(values) == 1 && values[0] == etag
	}
	if conditionalMatch {
		blob, payload, inlineMIME, err = a.p3OpenPublicInline(c, descriptor, inlineMIME)
		if err != nil {
			return
		}
		defer blob.Close()
		if inlineMIME != "" {
			current, resolveErr := a.auth.ResolvePublicDownload(c.Request.Context(), publicID)
			if resolveErr != nil {
				p3WritePublicError(c.Writer, c.Request, resolveErr)
				return
			}
			if current.PublicID != publicID || !p3SameStoredBlob(descriptor, current) {
				writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
				return
			}
			p3SetPublicInlineHeaders(c.Writer.Header(), inlineMIME, etag)
			c.Status(http.StatusNotModified)
			return
		}
	}
	preopened := blob != nil
	if !head {
		descriptor, err = a.auth.AdmitPublicDownload(c.Request.Context(), publicID, descriptor)
		if err != nil {
			p3WritePublicError(c.Writer, c.Request, err)
			return
		}
	}
	admitted := descriptor.TrafficAttemptID != ""
	defer func() {
		if admitted {
			_ = a.releaseTrafficAttempt(c.Request.Context(), descriptor.TrafficAttemptID)
		}
	}()
	if blob == nil {
		if inlineMIME != "" {
			blob, payload, inlineMIME, err = a.p3OpenPublicInline(c, descriptor, inlineMIME)
			if err != nil {
				return
			}
			defer blob.Close()
			preopened = true
		}
	}
	if blob == nil {
		releaseHash, allowed := tryAcquire(a.hashSlots)
		if !allowed {
			writeCapacityError(c.Writer, c.Request)
			return
		}
		permit := &hashPermit{release: releaseHash}
		defer permit.Release()
		blob, err = a.intake.OpenVerifiedBlob(c.Request.Context(), p3BlobDescriptor(descriptor))
		permit.Release()
		if err != nil {
			if blob != nil {
				_ = blob.Close()
			}
			writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
			return
		}
		if blob != nil {
			defer blob.Close()
			payload = blob
		}
	}
	if blob == nil {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	if descriptor.PublicID != publicID || descriptor.SizeBytes < 0 || !preopened && blob.Size() != descriptor.SizeBytes {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	dispositionType := "attachment"
	if inlineMIME != "" {
		dispositionType = "inline"
	}
	if mime.FormatMediaType(dispositionType, map[string]string{"filename": descriptor.Name}) == "" {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	var refreshed authn.PublicDownloadDescriptor
	var writer *countingWriter
	intent := false
	outcome := authn.ShareV2TransferInterrupted
	if head {
		refreshed, err = a.auth.ResolvePublicDownload(c.Request.Context(), publicID)
	} else {
		refreshed, err = a.auth.CommitPublicDownload(c.Request.Context(), publicID, descriptor)
		if err == nil {
			admitted = false
			writer = &countingWriter{Writer: &bandwidthWriter{ctx: c.Request.Context(), writer: c.Writer, limiter: a.bandwidth, policy: refreshed.Bandwidth}}
			intent = refreshed.TrafficAttemptID != ""
			defer func() {
				if intent {
					_ = a.settleTrafficAttempt(c.Request.Context(), refreshed.TrafficAttemptID, outcome, writer.written)
				}
			}()
		}
	}
	if err != nil {
		p3WritePublicError(c.Writer, c.Request, err)
		return
	}
	if refreshed.PublicID != publicID || !p3SameStoredBlob(descriptor, refreshed) {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	refreshedMIME := inlineMIME
	dispositionType = "attachment"
	if refreshedMIME != "" {
		dispositionType = "inline"
	}
	disposition := mime.FormatMediaType(dispositionType, map[string]string{"filename": refreshed.Name})
	if disposition == "" {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	if refreshedMIME == "" {
		c.Header("Content-Type", "application/octet-stream")
		c.Header("Cache-Control", "no-store")
	} else {
		p3SetPublicInlineHeaders(c.Writer.Header(), refreshedMIME, `"`+refreshed.SHA256+`"`)
	}
	c.Header("Content-Disposition", disposition)
	c.Header("Content-Length", strconv.FormatInt(refreshed.SizeBytes, 10))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Content-Security-Policy", httpsecurity.ContentSecurityPolicy)
	c.Status(http.StatusOK)
	if head {
		return
	}
	written, err := io.CopyBuffer(writer, io.LimitReader(payload, refreshed.SizeBytes), make([]byte, downloadCopyBufferSize))
	if err == nil && written == refreshed.SizeBytes {
		outcome = authn.ShareV2TransferCompleted
	}
	settleErr := a.settleTrafficAttempt(c.Request.Context(), refreshed.TrafficAttemptID, outcome, written)
	if settleErr == nil {
		intent = false
	}
	if err != nil || written != refreshed.SizeBytes || settleErr != nil {
		panic(http.ErrAbortHandler)
	}
}

func (a *app) p3OpenPublicInline(c *gin.Context, descriptor authn.PublicDownloadDescriptor, expectedMIME string) (intake.VerifiedBlob, io.Reader, string, error) {
	releaseHash, allowed := tryAcquire(a.hashSlots)
	if !allowed {
		writeCapacityError(c.Writer, c.Request)
		return nil, nil, "", errInvalidRequest
	}
	defer releaseHash()
	blob, err := a.intake.OpenVerifiedBlob(c.Request.Context(), p3BlobDescriptor(descriptor))
	if err != nil || blob == nil {
		if blob != nil {
			_ = blob.Close()
		}
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return nil, nil, "", authn.ErrInternal
	}
	if descriptor.SizeBytes < 0 || blob.Size() != descriptor.SizeBytes {
		_ = blob.Close()
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return nil, nil, "", authn.ErrInternal
	}
	prefix := make([]byte, min(int64(512), descriptor.SizeBytes))
	n, readErr := io.ReadFull(blob, prefix)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		_ = blob.Close()
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return nil, nil, "", authn.ErrInternal
	}
	prefix = prefix[:n]
	if n == 0 || http.DetectContentType(prefix) != expectedMIME {
		expectedMIME = ""
	}
	return blob, io.MultiReader(bytes.NewReader(prefix), blob), expectedMIME, nil
}

func p3BlobDescriptor(descriptor authn.PublicDownloadDescriptor) intake.BlobDescriptor {
	return intake.BlobDescriptor{
		StorageKey: descriptor.StorageKey, ArtifactID: descriptor.ArtifactID,
		ArtifactIdentity: descriptor.ArtifactIdentity, Size: descriptor.SizeBytes, SHA256: descriptor.SHA256,
	}
}

func p3SameStoredBlob(left, right authn.PublicDownloadDescriptor) bool {
	return left.ResourceID == right.ResourceID && left.OwnerUserID == right.OwnerUserID && left.BlobID == right.BlobID &&
		left.StorageKey == right.StorageKey && left.ArtifactID == right.ArtifactID &&
		left.ArtifactIdentity == right.ArtifactIdentity && left.SizeBytes == right.SizeBytes && left.SHA256 == right.SHA256 && left.InlineMIME == right.InlineMIME
}

func p3ApprovedInlineMIME(value string) string {
	switch value {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return value
	default:
		return ""
	}
}

func p3SetPublicInlineHeaders(header http.Header, contentType, etag string) {
	stripCORS(header)
	header.Set("Content-Type", contentType)
	header.Set("Cache-Control", "public, max-age=60, must-revalidate")
	header.Set("ETag", etag)
	header.Set("Access-Control-Allow-Origin", "*")
	header.Set("Cross-Origin-Resource-Policy", "cross-origin")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Content-Security-Policy", httpsecurity.ContentSecurityPolicy)
}

func (a *app) p3GetResourcePublication(c *gin.Context) {
	principal, ok := a.p3Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	resourceID, ok := p3PathID(c, "resourceID")
	if !ok {
		return
	}
	state, err := a.auth.GetResourcePublication(c.Request.Context(), principal.actor, resourceID)
	if err != nil {
		p3WriteOwnerError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, state)
}

func (a *app) p3PublishResource(c *gin.Context) {
	principal, ok := a.p3Authenticate(c, true)
	if !ok {
		return
	}
	resourceID, ok := p3PathID(c, "resourceID")
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	state, err := a.auth.PublishResource(c.Request.Context(), principal.actor, authn.PublishResourceRequest{
		ResourceID: resourceID, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		p3WriteOwnerError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, state)
}

func (a *app) p3UnpublishPublication(c *gin.Context) {
	a.p3OwnerPublicationMutation(c, func(ctx context.Context, actor authn.Actor, id int64, audit authn.AuditMetadata) (authn.ResourcePublication, error) {
		return a.auth.UnpublishPublication(ctx, actor, authn.UnpublishPublicationRequest{PublicationID: id, Audit: audit})
	})
}

func (a *app) p3RepublishPublication(c *gin.Context) {
	a.p3OwnerPublicationMutation(c, func(ctx context.Context, actor authn.Actor, id int64, audit authn.AuditMetadata) (authn.ResourcePublication, error) {
		return a.auth.RepublishPublication(ctx, actor, authn.RepublishPublicationRequest{PublicationID: id, Audit: audit})
	})
}

func (a *app) p3RotatePublication(c *gin.Context) {
	a.p3OwnerPublicationMutation(c, func(ctx context.Context, actor authn.Actor, id int64, audit authn.AuditMetadata) (authn.ResourcePublication, error) {
		return a.auth.RotatePublication(ctx, actor, authn.RotatePublicationRequest{PublicationID: id, Audit: audit})
	})
}

func (a *app) p3OwnerPublicationMutation(c *gin.Context, mutation p3PublicationMutation) {
	principal, ok := a.p3Authenticate(c, true)
	if !ok {
		return
	}
	publicationID, ok := p3PathID(c, "publicationID")
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	state, err := mutation(c.Request.Context(), principal.actor, publicationID, auditMetadata(c.Request, authn.SourceWeb))
	if err != nil {
		p3WriteOwnerError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, state)
}

func (a *app) p3AdminPublishResource(c *gin.Context) {
	principal, ok := a.p3Authenticate(c, true)
	if !ok {
		return
	}
	resourceID, ok := p3PathID(c, "resourceID")
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	state, err := a.auth.AdminPublishResource(c.Request.Context(), principal.actor, authn.AdminPublishResourceRequest{
		ResourceID: resourceID, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, state)
}

func (a *app) p3AdminHidePublication(c *gin.Context) {
	a.p3AdminPublicationMutation(c, func(ctx context.Context, actor authn.Actor, id int64, audit authn.AuditMetadata) (authn.ResourcePublication, error) {
		return a.auth.AdminHidePublication(ctx, actor, authn.AdminHidePublicationRequest{PublicationID: id, Audit: audit})
	})
}

func (a *app) p3AdminUnhidePublication(c *gin.Context) {
	a.p3AdminPublicationMutation(c, func(ctx context.Context, actor authn.Actor, id int64, audit authn.AuditMetadata) (authn.ResourcePublication, error) {
		return a.auth.AdminUnhidePublication(ctx, actor, authn.AdminUnhidePublicationRequest{PublicationID: id, Audit: audit})
	})
}

func (a *app) p3AdminRotatePublication(c *gin.Context) {
	a.p3AdminPublicationMutation(c, func(ctx context.Context, actor authn.Actor, id int64, audit authn.AuditMetadata) (authn.ResourcePublication, error) {
		return a.auth.AdminRotatePublication(ctx, actor, authn.AdminRotatePublicationRequest{PublicationID: id, Audit: audit})
	})
}

func (a *app) p3AdminPublicationMutation(c *gin.Context, mutation p3PublicationMutation) {
	principal, ok := a.p3Authenticate(c, true)
	if !ok {
		return
	}
	publicationID, ok := p3PathID(c, "publicationID")
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	state, err := mutation(c.Request.Context(), principal.actor, publicationID, auditMetadata(c.Request, authn.SourceWeb))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, state)
}

func (a *app) p3AdminRevokePublication(c *gin.Context) {
	principal, ok := a.p3Authenticate(c, true)
	if !ok {
		return
	}
	publicationID, ok := p3PathID(c, "publicationID")
	if !ok {
		return
	}
	var input p3RevokeInput
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.Reason.present || p3ValidPublicationReason(input.Reason.value) != nil {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	state, err := a.auth.AdminRevokePublication(c.Request.Context(), principal.actor, authn.AdminRevokePublicationRequest{
		PublicationID: publicationID, Reason: input.Reason.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, state)
}

func (a *app) p3AdminClearPublicationBlock(c *gin.Context) {
	principal, ok := a.p3Authenticate(c, true)
	if !ok {
		return
	}
	resourceID, ok := p3PathID(c, "resourceID")
	if !ok {
		return
	}
	var input p3ClearBlockInput
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.Publish.present {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	state, err := a.auth.AdminClearPublicationBlock(c.Request.Context(), principal.actor, authn.AdminClearPublicationBlockRequest{
		ResourceID: resourceID, Publish: input.Publish.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, state)
}

func (a *app) p3Authenticate(c *gin.Context, mutation bool) (authenticated, bool) {
	principal, err := a.authenticate(c.Request, nil, true, mutation)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return authenticated{}, false
	}
	return principal, true
}

func p3PathID(c *gin.Context, name string) (int64, bool) {
	id, err := canonicalPositiveDecimal(c.Param(name))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return 0, false
	}
	return id, true
}

func p3PathPublicID(c *gin.Context) (string, bool) {
	publicID := c.Param("publicID")
	if rawPublicID, ok := p3RawPublicID(c.Request); !ok || rawPublicID != publicID || !p3ValidPublicID(publicID) {
		writeError(c.Writer, c.Request, http.StatusNotFound, "not_found", "resource was not found", false)
		return "", false
	}
	return publicID, true
}

func p3RawPublicID(r *http.Request) (string, bool) {
	if r.URL.RawPath == "" {
		return p3PublicIDFromPath(r.URL.Path)
	}
	return p3PublicIDFromPath(r.URL.RawPath)
}

func p3PublicIDFromPath(path string) (string, bool) {
	parts := strings.Split(path, "/")
	switch {
	case len(parts) == 5 && parts[0] == "" && parts[1] == "api" && parts[2] == "v1" && parts[3] == "publications" && parts[4] != "":
		return parts[4], true
	case len(parts) == 3 && parts[0] == "" && parts[1] == "r" && parts[2] != "":
		return parts[2], true
	case len(parts) == 4 && parts[0] == "" && parts[1] == "u" && parts[2] != "" && parts[3] != "":
		return parts[2], true
	default:
		return "", false
	}
}

func p3ValidPublicID(value string) bool {
	if len(value) != 43 {
		return false
	}
	for index := range value {
		character := value[index]
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func p3WritePublicError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, authn.ErrNotFound) || errors.Is(err, authn.ErrPermissionDenied) {
		writeError(w, r, http.StatusNotFound, "not_found", "resource was not found", false)
		return
	}
	writeMappedError(w, r, err, false)
}

func p3WriteOwnerError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, authn.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "not_found", "resource was not found", false)
		return
	}
	writeMappedError(w, r, err, false)
}

func p3PublicPublicationQuery(r *http.Request) (authn.PublicPublicationQuery, error) {
	query := authn.PublicPublicationQuery{Sort: authn.PublicPublicationSortLatest, Limit: p3DefaultPublicationLimit}
	if r.URL.RawQuery == "" {
		if r.URL.ForceQuery {
			return authn.PublicPublicationQuery{}, errInvalidRequest
		}
		return query, nil
	}
	seen := make(map[string]bool, 7)
	for _, field := range strings.Split(r.URL.RawQuery, "&") {
		name, raw, found := strings.Cut(field, "=")
		if !found || name == "" || raw == "" || seen[name] || strings.ContainsAny(name, "%+") || !utf8.ValidString(name) {
			return authn.PublicPublicationQuery{}, errInvalidRequest
		}
		seen[name] = true
		switch name {
		case "q", "tag", "publisher":
			if strings.Contains(raw, "+") {
				return authn.PublicPublicationQuery{}, errInvalidRequest
			}
			value, err := url.QueryUnescape(raw)
			if err != nil || value == "" || !utf8.ValidString(value) {
				return authn.PublicPublicationQuery{}, errInvalidRequest
			}
			switch name {
			case "q":
				if p3ValidTrimmedText(value, 255) != nil {
					return authn.PublicPublicationQuery{}, errInvalidRequest
				}
				query.Query = value
			case "tag":
				if p3ValidTrimmedText(value, 255) != nil {
					return authn.PublicPublicationQuery{}, errInvalidRequest
				}
				query.Tag = value
			case "publisher":
				if p3ValidTrimmedText(value, p3MaximumUsernameLength) != nil {
					return authn.PublicPublicationQuery{}, errInvalidRequest
				}
				query.Publisher = value
			}
		case "type":
			if strings.ContainsAny(raw, "%+") || !utf8.ValidString(raw) || raw != "file" && raw != "text" && raw != "image" {
				return authn.PublicPublicationQuery{}, errInvalidRequest
			}
			query.Type = raw
		case "sort":
			if strings.ContainsAny(raw, "%+") || !utf8.ValidString(raw) ||
				raw != authn.PublicPublicationSortLatest && raw != authn.PublicPublicationSortViews && raw != authn.PublicPublicationSortDownloads {
				return authn.PublicPublicationQuery{}, errInvalidRequest
			}
			query.Sort = raw
			query.SortPresent = true
		case "cursor":
			if strings.ContainsAny(raw, "%+") || !utf8.ValidString(raw) || len(raw) > p3MaximumCursorLength {
				return authn.PublicPublicationQuery{}, errInvalidRequest
			}
			query.Cursor = raw
		case "limit":
			if strings.ContainsAny(raw, "%+") || !utf8.ValidString(raw) {
				return authn.PublicPublicationQuery{}, errInvalidRequest
			}
			limit, err := canonicalPositiveDecimal(raw)
			if err != nil || limit > p3MaximumPublicationLimit {
				return authn.PublicPublicationQuery{}, errInvalidRequest
			}
			query.Limit = int(limit)
		default:
			return authn.PublicPublicationQuery{}, errInvalidRequest
		}
	}
	return query, nil
}

func p3ValidTrimmedText(value string, maximum int) error {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maximum || strings.TrimSpace(value) != value {
		return errInvalidRequest
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return errInvalidRequest
		}
	}
	return nil
}

func p3ValidPublicationReason(value string) error {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 1024 || strings.TrimSpace(value) != value {
		return errInvalidRequest
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return errInvalidRequest
		}
	}
	return nil
}
