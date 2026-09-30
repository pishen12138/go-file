package secureapp

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
)

func (a *app) p6RecycleResource(c *gin.Context) {
	a.p6ChangeResourceState(c, "active", http.StatusNoContent, a.auth.DeleteResource)
}

func (a *app) p6RestoreResource(c *gin.Context) {
	a.p6ChangeResourceState(c, "recycled", http.StatusNoContent, a.auth.RestoreResource)
}

func (a *app) p6PurgeResource(c *gin.Context) {
	a.p6ChangeResourceState(c, "recycled", http.StatusAccepted, a.auth.RequestPermanentDelete)
}

func (a *app) p6ChangeResourceState(c *gin.Context, expected string, success int, change func(context.Context, authn.Actor, int64, authn.AuditMetadata) error) {
	principal, ok := a.p2Authenticate(c, true)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil || c.Request.URL.RawQuery != "" || c.Request.URL.ForceQuery {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	resourceID, ok := p2PathID(c, "resourceID")
	if !ok {
		return
	}
	resource, err := a.auth.GetResourceV2(c.Request.Context(), principal.actor, resourceID)
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	if resource.State != expected {
		writeMappedError(c.Writer, c.Request, authn.ErrConflict, true)
		return
	}
	if err := change(c.Request.Context(), principal.actor, resourceID, auditMetadata(c.Request, authn.SourceWeb)); err != nil {
		if errors.Is(err, authn.ErrConflict) {
			writeMappedError(c.Writer, c.Request, err, true)
			return
		}
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	c.Status(success)
}
