package secureapp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go-file/internal/authn"
)

type adminResourceOutput struct {
	OwnerUserID int64                     `json:"owner_user_id"`
	Resource    p2ResourceOutput          `json:"resource"`
	Publication authn.ResourcePublication `json:"publication_state"`
}

func adminResource(value authn.AdminResource) (adminResourceOutput, error) {
	resource, err := p2Resource(value.Resource)
	return adminResourceOutput{value.Resource.OwnerUserID, resource, value.Publication}, err
}

func (a *app) p8GetAdminResource(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	resourceID, ok := p1PathID(c, "resourceID")
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	value, err := a.auth.GetAdminResource(c.Request.Context(), principal.actor, resourceID)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	output, err := adminResource(value)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, output)
}

func (a *app) p8ListAdminResources(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	request, err := p1PageRequest(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListAdminResources(c.Request.Context(), principal.actor, request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	items := make([]adminResourceOutput, len(page.Resources))
	for i, value := range page.Resources {
		resource, err := adminResource(value)
		if err != nil {
			writeMappedError(c.Writer, c.Request, err, false)
			return
		}
		items[i] = resource
	}
	var next *int64
	if page.HasMore {
		next = &page.NextBeforeID
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Resources    []adminResourceOutput `json:"resources"`
		HasMore      bool                  `json:"has_more"`
		NextBeforeID *int64                `json:"next_before_id"`
	}{items, page.HasMore, next})
}
