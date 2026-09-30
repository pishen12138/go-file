package secureapp

import (
	"encoding/xml"
	"net/http"

	"github.com/gin-gonic/gin"
	"go-file/internal/authn"
)

func (a *app) p8GetIndexing(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	setting, err := a.auth.AdminSiteIndexing(c.Request.Context(), principal.actor)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, setting)
}

func (a *app) p8PutIndexing(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	var input struct {
		Enabled         p1RequiredBool  `json:"enabled"`
		ExpectedVersion p1RequiredInt64 `json:"expected_version"`
	}
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.Enabled.present || !input.ExpectedVersion.present || input.ExpectedVersion.value <= 0 {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	setting, err := a.auth.SetSiteIndexing(c.Request.Context(), principal.actor, authn.SetSiteIndexingRequest{Enabled: input.Enabled.value, ExpectedVersion: input.ExpectedVersion.value, Audit: auditMetadata(c.Request, authn.SourceWeb)})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, setting)
}

func (a *app) p8Robots(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	setting, err := a.auth.SiteIndexing(c.Request.Context())
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !setting.Enabled {
		c.Header("X-Robots-Tag", "noindex, nofollow")
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.Header("Cache-Control", "no-store")
		c.String(http.StatusOK, "User-agent: *\nDisallow: /\n")
		return
	}
	authority, ok := requestAuthority(c.Request)
	if !ok {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.String(http.StatusOK, "User-agent: *\nDisallow: /s/\nDisallow: /api/\nDisallow: /auth/\nDisallow: /assets/\nDisallow: /u/\nSitemap: "+authority.Origin+"/sitemap.xml\n")
}

func (a *app) p8Sitemap(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	ids, err := a.auth.IndexablePublicIDs(c.Request.Context())
	if err != nil {
		p3WritePublicError(c.Writer, c.Request, err)
		return
	}
	setting, err := a.auth.SiteIndexing(c.Request.Context())
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !setting.Enabled {
		writeError(c.Writer, c.Request, http.StatusNotFound, "not_found", "resource was not found", false)
		return
	}
	authority, ok := requestAuthority(c.Request)
	if !ok {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	type location struct {
		URL string `xml:"loc"`
	}
	urls := make([]location, 0, len(ids)+1)
	urls = append(urls, location{authority.Origin + "/"})
	for _, id := range ids {
		urls = append(urls, location{authority.Origin + "/r/" + id})
	}
	contents, err := xml.Marshal(struct {
		XMLName   xml.Name   `xml:"urlset"`
		Namespace string     `xml:"xmlns,attr"`
		URLs      []location `xml:"url"`
	}{Namespace: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: urls})
	if err != nil {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.String(http.StatusOK, xml.Header+string(contents))
}
