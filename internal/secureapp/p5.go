package secureapp

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
)

type trafficStatsService interface {
	GetMyStats(context.Context, authn.Actor) (authn.MyStats, error)
	GetAdminStats(context.Context, authn.Actor) (authn.AdminStats, error)
	GetPublicationStats(context.Context, authn.Actor, int) (authn.PublicationStats, error)
}

var _ trafficStatsService = (*authn.Manager)(nil)

func (a *app) p5PublicationStats(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	q, err := p2Query(c.Request, map[string]bool{"days": true})
	if err != nil || requireEmptyBody(c.Request) != nil || (q["days"] != "7" && q["days"] != "30") {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	service, ok := a.auth.(trafficStatsService)
	if !ok {
		writeMappedError(c.Writer, c.Request, authn.ErrServiceUnavailable, false)
		return
	}
	days := 7
	if q["days"] == "30" {
		days = 30
	}
	stats, err := service.GetPublicationStats(c.Request.Context(), principal.actor, days)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, stats)
}

func (a *app) p5GetMyStats(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil || c.Request.URL.RawQuery != "" || c.Request.URL.ForceQuery {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	service, ok := a.auth.(trafficStatsService)
	if !ok {
		writeMappedError(c.Writer, c.Request, authn.ErrServiceUnavailable, false)
		return
	}
	stats, err := service.GetMyStats(c.Request.Context(), principal.actor)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, stats)
}

func (a *app) p5GetAdminStats(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil || c.Request.URL.RawQuery != "" || c.Request.URL.ForceQuery {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	service, ok := a.auth.(trafficStatsService)
	if !ok {
		writeMappedError(c.Writer, c.Request, authn.ErrServiceUnavailable, false)
		return
	}
	stats, err := service.GetAdminStats(c.Request.Context(), principal.actor)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, stats)
}
