package secureapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/thumbnail"
)

// A single decode can retain both compressed bytes and a 40MP raster.
const maxBufferedImageBytes = 32 << 20
const imageProcessingTimeout = 10 * time.Second

func (a *app) p7UploadImage(c *gin.Context) {
	publish := c.Request.URL.RawQuery == "publish=true"
	if c.Request.URL.RawQuery != "" && !publish {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, bearerAttempt(c.Request))
		return
	}
	principal, err := a.p7AuthenticateImage(c.Request, publish)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, bearerAttempt(c.Request))
		return
	}
	a.p7UploadImageWithPrincipal(c, principal, publish, authn.CapabilityUploadAPI, true)
}

func (a *app) p7UploadImageSession(c *gin.Context) {
	publish := c.Request.URL.RawQuery == "publish=true"
	if c.Request.URL.RawQuery != "" && !publish {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	principal, ok := a.p2Authenticate(c, true)
	if !ok {
		return
	}
	a.p7UploadImageWithPrincipal(c, principal, publish, authn.CapabilityUploadWeb, false)
}

func (a *app) p7UploadImageWithPrincipal(c *gin.Context, principal authenticated, publish bool, capability authn.Capability, bearer bool) {
	if err := p2RejectUploadHeaders(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, bearer)
		return
	}
	var declaredSize *int64
	if _, present := headerValues(c.Request.Header, "X-File-Size"); present {
		size, err := canonicalFileSizeHeader(c.Request, min(a.maxUpload, int64(maxBufferedImageBytes)))
		if err != nil {
			writeMappedError(c.Writer, c.Request, err, bearer)
			return
		}
		declaredSize = &size
	}
	metadata, err := p2UploadResourceMetadata(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, bearer)
		return
	}
	policy, err := a.auth.AuthorizeCapability(c.Request.Context(), principal.actor, capability)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, bearer)
		return
	}
	if declaredSize != nil && policy.NumericLimits.MaxFileSizeBytes != 0 && *declaredSize > policy.NumericLimits.MaxFileSizeBytes {
		writeMappedError(c.Writer, c.Request, intake.ErrFileTooLarge, bearer)
		return
	}
	contentType, present, err := singleSyntaxHeader(c.Request, "Content-Type")
	if err != nil || !present {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, bearer)
		return
	}
	filename, declaredMIME, payload, err := a.p2UploadPayload(c.Writer, c.Request, contentType)
	if err != nil {
		if !errors.Is(err, intake.ErrFileTooLarge) {
			err = errInvalidRequest
		}
		writeMappedError(c.Writer, c.Request, err, bearer)
		return
	}
	releaseValidation, allowed := tryAcquire(a.imageSlots)
	if !allowed {
		writeCapacityError(c.Writer, c.Request)
		return
	}
	defer releaseValidation()
	maximum := min(a.maxUpload, int64(maxBufferedImageBytes))
	if policy.NumericLimits.MaxFileSizeBytes != 0 {
		maximum = min(maximum, policy.NumericLimits.MaxFileSizeBytes)
	}
	complete, err := io.ReadAll(io.LimitReader(payload, maximum+1))
	if err != nil || int64(len(complete)) > maximum {
		if err == nil {
			err = intake.ErrFileTooLarge
		} else if !errors.Is(err, intake.ErrFileTooLarge) {
			err = errInvalidRequest
		}
		writeMappedError(c.Writer, c.Request, err, bearer)
		return
	}
	expected := int64(len(complete))
	if declaredSize != nil && *declaredSize != expected {
		writeMappedError(c.Writer, c.Request, intake.ErrSizeMismatch, bearer)
		return
	}
	imageContext, cancelImage := context.WithTimeout(c.Request.Context(), imageProcessingTimeout)
	generated, err := thumbnail.Generate(imageContext, complete)
	cancelImage()
	if err != nil {
		writeMappedError(c.Writer, c.Request, intake.ErrTypeMismatch, bearer)
		return
	}
	declaredMIME = strings.ToLower(declaredMIME)
	if imageFilenameMIME(filename) != generated.SourceMIME || declaredMIME != "application/octet-stream" && declaredMIME != generated.SourceMIME {
		writeMappedError(c.Writer, c.Request, intake.ErrTypeMismatch, bearer)
		return
	}
	metadata.Image = &intake.ImageMetadata{DetectedMIME: generated.SourceMIME, Publish: publish}
	result, err := a.intake.Upload(c.Request.Context(), intake.Request{
		Principal: principal.actor, OriginalFilename: filename, DeclaredMIME: generated.SourceMIME,
		ExpectedSize: &expected, Payload: bytes.NewReader(complete), Metadata: metadata,
		Validate: func(ctx context.Context, payload []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !bytes.Equal(payload, complete) {
				return intake.ErrTypeMismatch
			}
			return nil
		},
	})
	releaseValidation()
	if err != nil {
		if errors.Is(err, intake.ErrCommitUnknown) {
			resourceID := result.ResourceID
			var unknown *intake.CommitUnknownError
			if errors.As(err, &unknown) && unknown.Result.ResourceID > 0 {
				resourceID = unknown.Result.ResourceID
			}
			writeCommitUnknown(c.Writer, c.Request, resourceID)
			return
		}
		writeMappedError(c.Writer, c.Request, err, bearer)
		return
	}
	if result.ResourceID <= 0 {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, bearer)
		return
	}
	thumbnailSize := int64(len(generated.Bytes))
	_, _ = a.intake.Upload(c.Request.Context(), intake.Request{
		Principal: principal.actor, OriginalFilename: "thumbnail.png", DeclaredMIME: generated.MIME,
		ExpectedSize: &thumbnailSize, Payload: bytes.NewReader(generated.Bytes), Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{
			ResourceID: result.ResourceID, Kind: "thumbnail", GeneratorVersion: int64(generated.Generator), Width: int64(generated.Width), Height: int64(generated.Height),
		}},
	})
	resource, err := a.auth.GetUploadedImageResourceV2(c.Request.Context(), principal.actor, result.ResourceID)
	if err != nil {
		writeCommitUnknown(c.Writer, c.Request, result.ResourceID)
		return
	}
	output, err := p2Resource(resource)
	if err != nil {
		writeCommitUnknown(c.Writer, c.Request, result.ResourceID)
		return
	}
	var publicID, publicURL *string
	if publish {
		state, err := a.auth.GetUploadedImagePublication(c.Request.Context(), principal.actor, result.ResourceID)
		if err != nil || state.Publication == nil {
			writeCommitUnknown(c.Writer, c.Request, result.ResourceID)
			return
		}
		authority, ok := requestAuthority(c.Request)
		if !ok {
			writeCommitUnknown(c.Writer, c.Request, result.ResourceID)
			return
		}
		publicID = &state.Publication.PublicID
		value := authority.Origin + "/u/" + state.Publication.PublicID + "/" + url.PathEscape(filename)
		publicURL = &value
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		Resource p2ResourceOutput `json:"resource"`
		PublicID *string          `json:"public_id"`
		URL      *string          `json:"url"`
	}{Resource: output, PublicID: publicID, URL: publicURL})
}

func (a *app) p7AuthenticateImage(r *http.Request, publish bool) (authenticated, error) {
	state, inspectErr := inspectCredentials(r)
	if err := a.allow(r, RateLimitTokenAuthentication); err != nil {
		return authenticated{}, err
	}
	if inspectErr != nil || !state.authorization || state.cookieHeader {
		return authenticated{}, a.boundaryDenial(r, authn.AuthMethodAPIToken, "authentication_method_rejected", authn.ErrUnauthenticated)
	}
	raw, err := httpsecurity.ParseBearerAuthorization(r)
	if err != nil || !strings.HasPrefix(raw, "gfp_v2_") {
		return authenticated{}, a.boundaryDenial(r, authn.AuthMethodAPIToken, "authentication_method_rejected", authn.ErrUnauthenticated)
	}
	scopes := []authn.TokenScope{authn.TokenScopeUploadImage}
	if publish {
		scopes = append(scopes, authn.TokenScopePublishPublic)
	}
	principal, err := a.auth.AuthenticateTokenV2(r.Context(), raw, auditMetadata(r, authn.SourceAPI), scopes...)
	if err != nil {
		return authenticated{}, err
	}
	return authenticated{actor: principal.Actor, bearer: true}, nil
}

func imageFilenameMIME(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return ""
	}
}
