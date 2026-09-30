package secureapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/thumbnail"
)

type p2RequiredInt64Slice struct {
	present bool
	value   []int64
}

func (value *p2RequiredInt64Slice) UnmarshalJSON(data []byte) error {
	value.present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) || json.Unmarshal(data, &value.value) != nil {
		return errInvalidRequest
	}
	return nil
}

type p2FolderCreateInput struct {
	Name     p1RequiredString `json:"name"`
	ParentID p1RequiredInt64  `json:"parent_id"`
}

type p2FolderReplaceInput struct {
	Name     p1RequiredString `json:"name"`
	ParentID p1RequiredInt64  `json:"parent_id"`
}

type p2ResourceReplaceInput struct {
	FolderID    p1RequiredInt64      `json:"folder_id"`
	Name        p1RequiredString     `json:"name"`
	Title       p1RequiredString     `json:"title"`
	Description p1RequiredString     `json:"description"`
	TagIDs      p2RequiredInt64Slice `json:"tag_ids"`
}

type p2TagInput struct {
	Name p1RequiredString `json:"name"`
}

type p2ResourcePatchInput struct {
	Action   p1RequiredString     `json:"action"`
	FolderID p1RequiredInt64      `json:"folder_id"`
	TagIDs   p2RequiredInt64Slice `json:"tag_ids"`
}

type p2FolderOutput struct {
	ID        int64     `json:"id"`
	ParentID  *int64    `json:"parent_id"`
	Name      *string   `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type p2TagOutput struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type p2ResourceOutput struct {
	ID          int64     `json:"id"`
	FolderID    int64     `json:"folder_id"`
	Name        string    `json:"name"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	TagIDs      []int64   `json:"tag_ids"`
	Type        string    `json:"type"`
	State       string    `json:"state"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func p2Folder(folder authn.Folder) p2FolderOutput {
	var name *string
	if folder.ParentFolderID != nil {
		value := folder.Name
		name = &value
	}
	return p2FolderOutput{
		ID: folder.ID, ParentID: folder.ParentFolderID, Name: name,
		CreatedAt: folder.CreatedAt, UpdatedAt: folder.UpdatedAt,
	}
}

func p2Tag(tag authn.Tag) p2TagOutput {
	return p2TagOutput{ID: tag.ID, Name: tag.Name, CreatedAt: tag.CreatedAt, UpdatedAt: tag.UpdatedAt}
}

func p2Resource(resource authn.ResourceV2) (p2ResourceOutput, error) {
	tagIDs := make([]int64, len(resource.Tags))
	seen := make(map[int64]bool, len(resource.Tags))
	for index, tag := range resource.Tags {
		if tag.ID <= 0 || seen[tag.ID] {
			return p2ResourceOutput{}, authn.ErrInternal
		}
		seen[tag.ID] = true
		tagIDs[index] = tag.ID
	}
	sort.Slice(tagIDs, func(i, j int) bool { return tagIDs[i] < tagIDs[j] })
	return p2ResourceOutput{
		ID: resource.ID, FolderID: resource.FolderID, Name: resource.Name, Title: resource.Title,
		Description: resource.Description, TagIDs: tagIDs, Type: resource.Kind, State: resource.State,
		SizeBytes: resource.SizeBytes, CreatedAt: resource.CreatedAt, UpdatedAt: resource.UpdatedAt,
	}, nil
}

func (a *app) p2Authenticate(c *gin.Context, mutation bool) (authenticated, bool) {
	principal, err := a.authenticate(c.Request, nil, true, mutation)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return authenticated{}, false
	}
	return principal, true
}

func p2PathID(c *gin.Context, name string) (int64, bool) {
	id, err := canonicalPositiveDecimal(c.Param(name))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return 0, false
	}
	return id, true
}

func p2WriteObjectError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, authn.ErrPermissionDenied) {
		writeError(w, r, http.StatusNotFound, "not_found", "resource was not found", false)
		return
	}
	writeMappedError(w, r, err, false)
}

func (a *app) p2GetRootFolder(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	folder, err := a.auth.GetRootFolder(c.Request.Context(), principal.actor)
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Folder p2FolderOutput `json:"folder"`
	}{Folder: p2Folder(folder)})
}

func (a *app) p2ListFolders(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	values, err := p2Query(c.Request, map[string]bool{"parent_id": true})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	parentID := int64(0)
	if raw, present := values["parent_id"]; present {
		parentID, err = canonicalPositiveDecimal(raw)
	} else {
		root, rootErr := a.auth.GetRootFolder(c.Request.Context(), principal.actor)
		err, parentID = rootErr, root.ID
	}
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	page, err := a.auth.ListFolders(c.Request.Context(), principal.actor, parentID)
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	folders := make([]p2FolderOutput, len(page.Folders))
	for index := range page.Folders {
		folders[index] = p2Folder(page.Folders[index])
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Folders []p2FolderOutput `json:"folders"`
	}{Folders: folders})
}

func (a *app) p2CreateFolder(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, true)
	if !ok {
		return
	}
	var input p2FolderCreateInput
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.Name.present || p2ValidFolderName(input.Name.value) != nil || input.ParentID.present && input.ParentID.value <= 0 {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	parentID := input.ParentID.value
	if !input.ParentID.present {
		root, err := a.auth.GetRootFolder(c.Request.Context(), principal.actor)
		if err != nil {
			p2WriteObjectError(c.Writer, c.Request, err)
			return
		}
		parentID = root.ID
	}
	folder, err := a.auth.CreateFolder(c.Request.Context(), principal.actor, authn.CreateFolderRequest{
		ParentFolderID: parentID, Name: input.Name.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		Folder p2FolderOutput `json:"folder"`
	}{Folder: p2Folder(folder)})
}

func (a *app) p2GetFolder(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	folderID, ok := p2PathID(c, "folderID")
	if !ok {
		return
	}
	folder, err := a.auth.GetFolder(c.Request.Context(), principal.actor, folderID)
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Folder p2FolderOutput `json:"folder"`
	}{Folder: p2Folder(folder)})
}

func (a *app) p2ReplaceFolder(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, true)
	if !ok {
		return
	}
	folderID, ok := p2PathID(c, "folderID")
	if !ok {
		return
	}
	var input p2FolderReplaceInput
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.Name.present || !input.ParentID.present || input.ParentID.value <= 0 || p2ValidFolderName(input.Name.value) != nil {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	folder, err := a.auth.ReplaceFolder(c.Request.Context(), principal.actor, authn.ReplaceFolderRequest{
		FolderID: folderID, ParentFolderID: input.ParentID.value, Name: input.Name.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Folder p2FolderOutput `json:"folder"`
	}{Folder: p2Folder(folder)})
}

func (a *app) p2ListResources(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	query, err := p2ResourceQuery(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListResourcesV2(c.Request.Context(), principal.actor, query)
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	resources := make([]p2ResourceOutput, len(page.Resources))
	for index := range page.Resources {
		resources[index], err = p2Resource(page.Resources[index])
		if err != nil {
			writeMappedError(c.Writer, c.Request, err, false)
			return
		}
	}
	var next *string
	if page.HasMore && page.NextCursor != "" {
		value := page.NextCursor
		next = &value
	} else if page.HasMore || page.NextCursor != "" {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Resources  []p2ResourceOutput `json:"resources"`
		HasMore    bool               `json:"has_more"`
		NextCursor *string            `json:"next_cursor"`
	}{Resources: resources, HasMore: page.HasMore, NextCursor: next})
}

func (a *app) p2GetResource(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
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
	output, err := p2Resource(resource)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Resource p2ResourceOutput `json:"resource"`
	}{Resource: output})
}

func (a *app) p2ReplaceResource(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, true)
	if !ok {
		return
	}
	resourceID, ok := p2PathID(c, "resourceID")
	if !ok {
		return
	}
	var input p2ResourceReplaceInput
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.FolderID.present || !input.Name.present || !input.Title.present || !input.Description.present || !input.TagIDs.present ||
		input.FolderID.value <= 0 || p2ValidResourceName(input.Name.value) != nil || p2ValidText(input.Title.value, 255, false) != nil ||
		p2ValidText(input.Description.value, 4096, false) != nil || p2ValidTagIDs(input.TagIDs.value) != nil {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	resource, err := a.auth.ReplaceResourceV2(c.Request.Context(), principal.actor, authn.ReplaceResourceV2Request{
		ResourceID: resourceID, FolderID: input.FolderID.value, Name: input.Name.value, Title: input.Title.value,
		Description: input.Description.value, TagIDs: input.TagIDs.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	output, err := p2Resource(resource)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Resource p2ResourceOutput `json:"resource"`
	}{Resource: output})
}

func (a *app) p2PatchResource(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, true)
	if !ok {
		return
	}
	id, ok := p2PathID(c, "resourceID")
	if !ok {
		return
	}
	var input p2ResourcePatchInput
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.Action.present ||
		(input.Action.value != "move" && input.Action.value != "add_tags" && input.Action.value != "remove_tags") ||
		input.Action.value == "move" && (!input.FolderID.present || input.FolderID.value <= 0 || input.TagIDs.present) ||
		input.Action.value != "move" && (input.FolderID.present || !input.TagIDs.present || len(input.TagIDs.value) == 0 || p2ValidTagIDs(input.TagIDs.value) != nil) {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	resource, err := a.auth.PatchResourceV2(c.Request.Context(), principal.actor, authn.PatchResourceV2Request{
		ResourceID: id, Action: input.Action.value, FolderID: input.FolderID.value, TagIDs: input.TagIDs.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	output, err := p2Resource(resource)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Resource p2ResourceOutput `json:"resource"`
	}{Resource: output})
}

func (a *app) p2ListTags(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListTags(c.Request.Context(), principal.actor)
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	tags := make([]p2TagOutput, len(page.Tags))
	for index := range page.Tags {
		tags[index] = p2Tag(page.Tags[index])
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Tags []p2TagOutput `json:"tags"`
	}{Tags: tags})
}

func (a *app) p2CreateTag(c *gin.Context) {
	a.p2WriteTag(c, true)
}

func (a *app) p2GetTag(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	tagID, ok := p2PathID(c, "tagID")
	if !ok {
		return
	}
	tag, err := a.auth.GetTag(c.Request.Context(), principal.actor, tagID)
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Tag p2TagOutput `json:"tag"`
	}{Tag: p2Tag(tag)})
}

func (a *app) p2ReplaceTag(c *gin.Context) {
	a.p2WriteTag(c, false)
}

func (a *app) p2WriteTag(c *gin.Context, create bool) {
	principal, ok := a.p2Authenticate(c, true)
	if !ok {
		return
	}
	tagID := int64(0)
	if !create {
		tagID, ok = p2PathID(c, "tagID")
		if !ok {
			return
		}
	}
	var input p2TagInput
	if err := p1DecodeJSON(c.Request, &input); err != nil || !input.Name.present || p2ValidText(input.Name.value, 255, true) != nil || input.Name.value == "" {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	var tag authn.Tag
	var err error
	if create {
		tag, err = a.auth.CreateTag(c.Request.Context(), principal.actor, authn.CreateTagRequest{Name: input.Name.value, Audit: auditMetadata(c.Request, authn.SourceWeb)})
	} else {
		tag, err = a.auth.ReplaceTag(c.Request.Context(), principal.actor, authn.ReplaceTagRequest{TagID: tagID, Name: input.Name.value, Audit: auditMetadata(c.Request, authn.SourceWeb)})
	}
	if err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	status := http.StatusOK
	if create {
		status = http.StatusCreated
	}
	writeJSON(c.Writer, status, struct {
		Tag p2TagOutput `json:"tag"`
	}{Tag: p2Tag(tag)})
}

func (a *app) p2DeleteTag(c *gin.Context) {
	principal, ok := a.p2Authenticate(c, true)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	tagID, ok := p2PathID(c, "tagID")
	if !ok {
		return
	}
	if err := a.auth.DeleteTag(c.Request.Context(), principal.actor, authn.DeleteTagRequest{TagID: tagID, Audit: auditMetadata(c.Request, authn.SourceWeb)}); err != nil {
		p2WriteObjectError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		DeletedTagID int64 `json:"deleted_tag_id"`
	}{DeletedTagID: tagID})
}

func p2Query(r *http.Request, allowed map[string]bool) (map[string]string, error) {
	values := make(map[string]string, len(allowed))
	if r.URL.RawQuery == "" {
		if r.URL.ForceQuery {
			return nil, errInvalidRequest
		}
		return values, nil
	}
	for _, field := range strings.Split(r.URL.RawQuery, "&") {
		name, raw, found := strings.Cut(field, "=")
		if !found || name == "" || raw == "" || !allowed[name] {
			return nil, errInvalidRequest
		}
		if strings.ContainsAny(name, "%+") || !utf8.ValidString(name) {
			return nil, errInvalidRequest
		}
		if _, duplicate := values[name]; duplicate {
			return nil, errInvalidRequest
		}
		value := raw
		if name == "q" {
			var err error
			value, err = url.QueryUnescape(raw)
			if err != nil || value == "" || !utf8.ValidString(value) {
				return nil, errInvalidRequest
			}
		} else if strings.ContainsAny(raw, "%+") || !utf8.ValidString(raw) {
			return nil, errInvalidRequest
		}
		values[name] = value
	}
	return values, nil
}

func p2ResourceQuery(r *http.Request) (authn.ResourceV2Query, error) {
	values, err := p2Query(r, map[string]bool{"cursor": true, "limit": true, "folder_id": true, "q": true, "tag_id": true, "type": true, "state": true, "created_from": true, "created_to": true, "publication": true})
	if err != nil {
		return authn.ResourceV2Query{}, err
	}
	query := authn.ResourceV2Query{Cursor: values["cursor"], Kind: values["type"], State: values["state"], Query: values["q"], CreatedFrom: values["created_from"], CreatedTo: values["created_to"], Publication: values["publication"]}
	for _, date := range []string{query.CreatedFrom, query.CreatedTo} {
		if date == "" {
			continue
		}
		parsed, parseErr := time.Parse("2006-01-02", date)
		if parseErr != nil || parsed.Format("2006-01-02") != date || parsed.Year() < 1970 || parsed.Year() > 9998 {
			return authn.ResourceV2Query{}, errInvalidRequest
		}
	}
	if query.CreatedFrom != "" && query.CreatedTo != "" && query.CreatedFrom > query.CreatedTo || query.Publication != "" && query.Publication != "public" && query.Publication != "private" || query.State == "recycled" && query.Publication != "" {
		return authn.ResourceV2Query{}, errInvalidRequest
	}
	if query.Cursor != "" && (len(query.Cursor) > 4096 || !utf8.ValidString(query.Cursor)) {
		return authn.ResourceV2Query{}, errInvalidRequest
	}
	if query.Kind != "" && query.Kind != "file" && query.Kind != "text" && query.Kind != "image" || query.State != "" && query.State != "active" && query.State != "recycled" || query.Query != "" && p2ValidText(query.Query, 255, true) != nil {
		return authn.ResourceV2Query{}, errInvalidRequest
	}
	if raw, present := values["limit"]; present {
		parsed, err := canonicalPositiveDecimal(raw)
		if err != nil || parsed > 100 {
			return authn.ResourceV2Query{}, errInvalidRequest
		}
		query.Limit = int(parsed)
	}
	if raw, present := values["folder_id"]; present {
		query.FolderID, err = canonicalPositiveDecimal(raw)
		if err != nil {
			return authn.ResourceV2Query{}, errInvalidRequest
		}
	}
	if raw, present := values["tag_id"]; present {
		query.TagID, err = canonicalPositiveDecimal(raw)
		if err != nil {
			return authn.ResourceV2Query{}, errInvalidRequest
		}
	}
	return query, nil
}

func p2ValidText(value string, maximum int, trimmed bool) error {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maximum || trimmed && strings.TrimSpace(value) != value {
		return errInvalidRequest
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return errInvalidRequest
		}
	}
	return nil
}

func p2ValidFolderName(value string) error {
	if value == "" || p2ValidText(value, 255, true) != nil || strings.ContainsAny(value, "/\\\x00") {
		return errInvalidRequest
	}
	return nil
}

func p2ValidResourceName(value string) error {
	if value == "" || len(value) > 1024 || p2ValidText(value, 1024, true) != nil || strings.ContainsAny(value, "/\\\x00") {
		return errInvalidRequest
	}
	return nil
}

func p2ValidTagIDs(values []int64) error {
	if len(values) > 100 {
		return errInvalidRequest
	}
	for index, value := range values {
		if value <= 0 || index > 0 && value <= values[index-1] {
			return errInvalidRequest
		}
	}
	return nil
}

func (a *app) p2AuthenticateUpload(r *http.Request) (authenticated, error) {
	if _, present := headerValues(r.Header, "Authorization"); !present {
		return a.authenticate(r, nil, true, true)
	}
	if err := a.allow(r, RateLimitTokenAuthentication); err != nil {
		return authenticated{}, err
	}
	raw, err := httpsecurity.ParseBearerAuthorization(r)
	if err != nil || !strings.HasPrefix(raw, "gfp_v2_") {
		return authenticated{}, a.boundaryDenial(r, authn.AuthMethodAPIToken, "authentication_method_rejected", authn.ErrUnauthenticated)
	}
	principal, err := a.auth.AuthenticateTokenV2(r.Context(), raw, auditMetadata(r, authn.SourceAPI), authn.TokenScopeUploadFile)
	if err != nil {
		return authenticated{}, err
	}
	return authenticated{actor: principal.Actor, bearer: true}, nil
}

func (a *app) p2UploadFile(c *gin.Context) {
	a.p2UploadFileOrText(c, false)
}

func (a *app) p2UploadText(c *gin.Context) {
	a.p2UploadFileOrText(c, true)
}

func (a *app) p2UploadFileOrText(c *gin.Context, text bool) {
	if text && c.Request.URL.RawQuery != "" {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	var principal authenticated
	var err error
	if text {
		var ok bool
		principal, ok = a.p2Authenticate(c, true)
		if !ok {
			return
		}
	} else {
		principal, err = a.p2AuthenticateUpload(c.Request)
	}
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, bearerAttempt(c.Request))
		return
	}
	expected, metadata, err := a.p2UploadMetadata(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	capability := authn.CapabilityUploadWeb
	if principal.bearer {
		capability = authn.CapabilityUploadAPI
	}
	policy, err := a.auth.AuthorizeCapability(c.Request.Context(), principal.actor, capability)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, principal.bearer)
		return
	}
	if maximum := policy.NumericLimits.MaxFileSizeBytes; maximum != 0 && expected > maximum {
		writeMappedError(c.Writer, c.Request, intake.ErrFileTooLarge, false)
		return
	}
	contentType, present, err := singleSyntaxHeader(c.Request, "Content-Type")
	if err != nil || !present {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	filename, declaredMIME, payload, err := a.p2UploadPayload(c.Writer, c.Request, contentType)
	if err != nil {
		if errors.Is(err, intake.ErrTypeMismatch) || errors.Is(err, intake.ErrExpectedSize) || errors.Is(err, errLengthRequired) {
			err = errInvalidRequest
		}
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if text {
		if expected > 1<<20 {
			writeMappedError(c.Writer, c.Request, intake.ErrFileTooLarge, false)
			return
		}
		if declaredMIME != "text/plain" || !strings.HasSuffix(strings.ToLower(filename), ".txt") {
			writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
			return
		}
		metadata.Text = true
	}
	var imageSource bytes.Buffer
	var releaseImage func()
	if expected <= maxBufferedImageBytes && (declaredMIME == "image/png" || declaredMIME == "image/jpeg" || declaredMIME == "image/gif" || declaredMIME == "image/webp") {
		if release, ok := tryAcquire(a.imageSlots); ok {
			releaseImage = release
			defer releaseImage()
			payload = io.TeeReader(payload, &imageSource)
		}
	}
	result, err := a.intake.Upload(c.Request.Context(), intake.Request{
		Principal: principal.actor, OriginalFilename: filename, DeclaredMIME: declaredMIME,
		ExpectedSize: &expected, Payload: payload, Metadata: metadata,
	})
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
		writeMappedError(c.Writer, c.Request, err, principal.bearer)
		return
	}
	if result.ResourceID <= 0 {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	if imageSource.Len() != 0 {
		imageContext, cancelImage := context.WithTimeout(c.Request.Context(), imageProcessingTimeout)
		generated, generateErr := thumbnail.Generate(imageContext, imageSource.Bytes())
		cancelImage()
		if generateErr == nil && generated.SourceMIME == declaredMIME {
			size := int64(len(generated.Bytes))
			_, _ = a.intake.Upload(c.Request.Context(), intake.Request{
				Principal: principal.actor, OriginalFilename: "thumbnail.png", DeclaredMIME: generated.MIME,
				ExpectedSize: &size, Payload: bytes.NewReader(generated.Bytes), Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{
					ResourceID: result.ResourceID, Kind: "thumbnail", GeneratorVersion: int64(generated.Generator), Width: int64(generated.Width), Height: int64(generated.Height),
				}},
			})
		}
	}
	resource, err := a.auth.GetUploadedResourceV2(c.Request.Context(), principal.actor, result.ResourceID)
	if err != nil {
		writeCommitUnknown(c.Writer, c.Request, result.ResourceID)
		return
	}
	output, err := p2Resource(resource)
	if err != nil {
		writeCommitUnknown(c.Writer, c.Request, result.ResourceID)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		Resource p2ResourceOutput `json:"resource"`
	}{Resource: output})
}

func (a *app) p2UploadMetadata(r *http.Request) (int64, intake.Metadata, error) {
	if err := p2RejectUploadHeaders(r); err != nil {
		return 0, intake.Metadata{}, err
	}
	expected, err := canonicalFileSizeHeader(r, a.maxUpload)
	if err != nil {
		return 0, intake.Metadata{}, err
	}
	metadata, err := p2UploadResourceMetadata(r)
	return expected, metadata, err
}

func p2UploadResourceMetadata(r *http.Request) (intake.Metadata, error) {
	metadata := intake.Metadata{}
	var err error
	if value, present, err := p2UploadHeader(r, "X-Folder-ID", false, false); err != nil {
		return intake.Metadata{}, err
	} else if present {
		metadata.FolderID, err = canonicalPositiveDecimal(value)
		if err != nil {
			return intake.Metadata{}, errInvalidRequest
		}
	}
	if metadata.Title, _, err = p2UploadHeader(r, "X-Resource-Title", true, true); err != nil || p2ValidText(metadata.Title, 255, false) != nil {
		return intake.Metadata{}, errInvalidRequest
	}
	if metadata.Description, _, err = p2UploadHeader(r, "X-Resource-Description", true, true); err != nil || p2ValidText(metadata.Description, 4096, false) != nil {
		return intake.Metadata{}, errInvalidRequest
	}
	if value, present, err := p2UploadHeader(r, "X-Tag-IDs", false, true); err != nil {
		return intake.Metadata{}, err
	} else if present {
		parts := strings.Split(value, ",")
		if len(parts) > 100 {
			return intake.Metadata{}, errInvalidRequest
		}
		metadata.TagIDs = make([]int64, len(parts))
		for index, part := range parts {
			metadata.TagIDs[index], err = canonicalPositiveDecimal(part)
			if err != nil {
				return intake.Metadata{}, errInvalidRequest
			}
		}
		if p2ValidTagIDs(metadata.TagIDs) != nil {
			return intake.Metadata{}, errInvalidRequest
		}
	}
	return metadata, nil
}

func p2UploadHeader(r *http.Request, name string, allowEmpty, allowComma bool) (string, bool, error) {
	values, present := headerValues(r.Header, name)
	if !present {
		return "", false, nil
	}
	if len(values) != 1 || !utf8.ValidString(values[0]) || !allowEmpty && values[0] == "" || !allowComma && strings.Contains(values[0], ",") {
		return "", true, errInvalidRequest
	}
	return values[0], true, nil
}

func p2RejectUploadHeaders(r *http.Request) error {
	allowedMetadata := map[string]bool{
		"x-file-size": true, "x-folder-id": true, "x-resource-title": true,
		"x-resource-description": true, "x-tag-ids": true,
	}
	for name := range r.Header {
		lower := strings.ToLower(name)
		if strings.Contains(lower, "publish") {
			return errInvalidRequest
		}
		metadataNamespace := strings.HasPrefix(lower, "x-file-") || strings.HasPrefix(lower, "x-folder-") || strings.HasPrefix(lower, "x-resource-") || strings.HasPrefix(lower, "x-tag-")
		if metadataNamespace && !allowedMetadata[lower] {
			return errInvalidRequest
		}
	}
	return nil
}

func (a *app) p2UploadPayload(w http.ResponseWriter, r *http.Request, contentType string) (string, string, io.Reader, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" || len(params) != 1 || params["boundary"] == "" {
		return "", "", nil, errInvalidRequest
	}
	maximumRequest := a.maxUpload + intake.RequestMetadataAllowance
	requestSize, err := p2RequestLength(r, maximumRequest)
	if err != nil {
		return "", "", nil, err
	}
	if _, present, err := singleSyntaxHeader(r, "Content-Disposition"); err != nil || present {
		return "", "", nil, errInvalidRequest
	}
	tracker := newMultipartTailReader(http.MaxBytesReader(w, r.Body, maximumRequest+1), len(params["boundary"])+8)
	metadata := &multipartMetadataReader{reader: tracker, remaining: intake.RequestMetadataAllowance}
	reader := multipart.NewReader(metadata, params["boundary"])
	part, err := reader.NextRawPart()
	if err != nil {
		if errors.Is(err, errMultipartMetadataTooLarge) {
			return "", "", nil, intake.ErrFileTooLarge
		}
		return "", "", nil, errInvalidRequest
	}
	filename, declaredMIME, err := strictMultipartFilePart(part)
	if err != nil {
		return "", "", nil, err
	}
	metadata.unlimited = true
	payload := &multipartPayload{
		part: part, reader: reader, tracker: tracker, metadata: metadata, requestSize: requestSize,
		finalBoundary: []byte("\r\n--" + params["boundary"] + "--\r\n"),
	}
	return filename, declaredMIME, payload, nil
}

func p2RequestLength(r *http.Request, maximum int64) (int64, error) {
	transferValues, transferHeader := headerValues(r.Header, "Transfer-Encoding")
	contentLengthValues, contentLengthHeader := headerValues(r.Header, "Content-Length")
	if len(r.TransferEncoding) > 1 || len(r.TransferEncoding) == 1 && !strings.EqualFold(r.TransferEncoding[0], "chunked") {
		return 0, errInvalidRequest
	}
	chunked := len(r.TransferEncoding) == 1
	if transferHeader {
		if !chunked || len(transferValues) != 1 || !strings.EqualFold(transferValues[0], "chunked") {
			return 0, errInvalidRequest
		}
	}
	if chunked {
		if contentLengthHeader || r.ContentLength != -1 {
			return 0, errInvalidRequest
		}
		return -1, nil
	}
	if contentLengthHeader {
		if len(contentLengthValues) != 1 || contentLengthValues[0] == "" || len(contentLengthValues[0]) > 1 && contentLengthValues[0][0] == '0' {
			return 0, errInvalidRequest
		}
		parsed, err := strconv.ParseInt(contentLengthValues[0], 10, 64)
		if err != nil || parsed < 0 || parsed != r.ContentLength || strconv.FormatInt(parsed, 10) != contentLengthValues[0] {
			return 0, errInvalidRequest
		}
	}
	if r.ContentLength < -1 {
		return 0, errInvalidRequest
	}
	if r.ContentLength > maximum {
		return 0, intake.ErrFileTooLarge
	}
	return r.ContentLength, nil
}
