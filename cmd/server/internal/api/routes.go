package api

import (
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/appthrust/skill-hub/cmd/server/internal/archive"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
	"github.com/appthrust/skill-hub/cmd/server/internal/store"
)

type routeDefinition struct {
	method, path string
	action       domain.Action
	handler      endpoint
}

func (a *API) routes() []routeDefinition {
	return []routeDefinition{
		{"GET", "/me", "", a.me}, {"GET", "/workspace", domain.ActionRead, a.workspaceGet}, {"PATCH", "/workspace", domain.ActionSettings, a.workspacePatch},
		{"GET", "/skills", domain.ActionRead, a.skills}, {"GET", "/skills/{name}", domain.ActionRead, a.skill}, {"PATCH", "/skills/{name}", "", a.skillPatch},
		{"GET", "/skills/{name}/versions", domain.ActionRead, a.versions}, {"GET", "/skills/{name}/versions/{rev}", domain.ActionRead, a.version}, {"POST", "/skills/{name}/versions", domain.ActionPublish, a.publish},
		{"GET", "/skills/{name}/versions/{rev}/files/{path...}", domain.ActionRead, a.file}, {"GET", "/skills/{name}/versions/{rev}/diff", domain.ActionRead, a.diff}, {"POST", "/skills/{name}/versions/{rev}/review", domain.ActionReview, a.review}, {"POST", "/skills/{name}/versions/{rev}/yank", domain.ActionReview, a.yank},
		{"GET", "/skills/{name}/feedback", domain.ActionRead, a.feedbackList}, {"PUT", "/skills/{name}/feedback", domain.ActionFeedback, a.feedback}, {"GET", "/skills/{name}/fetches", domain.ActionRead, a.fetches}, {"GET", "/review-queue", domain.ActionRead, a.reviewQueue}, {"GET", "/tags", domain.ActionRead, a.tags},
		{"GET", "/agents", domain.ActionRead, a.agents}, {"POST", "/agents", domain.ActionManageAgents, a.agentCreate}, {"PATCH", "/agents/{id}", domain.ActionManageAgents, a.agentPatch}, {"POST", "/agents/register", "", a.agentRegister}, {"GET", "/people", domain.ActionRead, a.people},
		{"GET", "/feeds", domain.ActionManageFeeds, a.feeds}, {"POST", "/feeds", domain.ActionManageFeeds, a.feedCreate}, {"DELETE", "/feeds/{id}", domain.ActionManageFeeds, a.feedRevoke}, {"GET", "/activity", domain.ActionRead, a.activity}, {"GET", "/setup", "", a.setup},
	}
}
func (a *API) me(s *request) (any, int, error) {
	c := s.caller
	return domain.Me{Kind: c.Kind, Sub: c.Person.Sub, Name: c.Person.Name, Permissions: c.Permissions, Agent: c.Person.Agent}, 200, nil
}
func (a *API) workspaceGet(s *request) (any, int, error) {
	w, err := a.workspaceWithRelay(s)
	return w, 200, err
}
func (a *API) workspacePatch(s *request) (any, int, error) {
	var p store.WorkspacePatch
	if err := decode(s, &p); err != nil {
		return nil, 0, err
	}
	w, err := s.tx.PatchWorkspace(s.caller, p)
	return w, 200, err
}
func pagination(r *http.Request) (int, int, error) {
	q := r.URL.Query()
	limit := 50
	offset := 0
	var err error
	if q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil || limit < 1 || limit > 200 {
			return 0, 0, store.Invalid("Limit must be between 1 and 200")
		}
	}
	if q.Has("cursor") {
		raw, e := base64.RawURLEncoding.DecodeString(q.Get("cursor"))
		if e != nil || !strings.HasPrefix(string(raw), "offset:") {
			return 0, 0, store.Invalid("Invalid cursor")
		}
		offset, err = strconv.Atoi(strings.TrimPrefix(string(raw), "offset:"))
		if err != nil || offset < 0 {
			return 0, 0, store.Invalid("Invalid cursor")
		}
	}
	return offset, limit, nil
}

type page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func paged[T any](all []T, offset, limit int) page[T] {
	p := page[T]{Items: all}
	if len(all) > limit {
		p.Items = all[:limit]
		next := base64.RawURLEncoding.EncodeToString([]byte("offset:" + strconv.Itoa(offset+limit)))
		p.NextCursor = &next
	}
	return p
}
func (a *API) skills(s *request) (any, int, error) {
	offset, limit, err := pagination(s.r)
	if err != nil {
		return nil, 0, err
	}
	q := s.r.URL.Query()
	var statuses []string
	if q.Has("status") {
		statuses = strings.Split(q.Get("status"), ",")
	}
	list, err := s.tx.Skills(s.caller, store.SkillFilter{Query: q.Get("q"), Tag: q.Get("tag"), Publisher: q.Get("publisher"), Review: q.Get("review"), Sort: q.Get("sort"), Statuses: statuses, Offset: offset, Limit: limit + 1})
	return paged(list, offset, limit), 200, err
}
func skillName(s *request) (string, error) {
	name := s.r.PathValue("name")
	if !domain.ValidName(name) {
		return "", store.Invalid("Invalid skill name")
	}
	return name, nil
}
func versionArgs(s *request) (string, int, error) {
	name, err := skillName(s)
	if err != nil {
		return "", 0, err
	}
	rev, err := strconv.Atoi(s.r.PathValue("rev"))
	if err != nil || rev < 1 {
		return "", 0, store.Invalid("Revision must be a positive integer")
	}
	return name, rev, nil
}
func (a *API) skill(s *request) (any, int, error) {
	name, err := skillName(s)
	if err != nil {
		return nil, 0, err
	}
	v, err := s.tx.Skill(name)
	return v, 200, err
}
func (a *API) skillPatch(s *request) (any, int, error) {
	name, err := skillName(s)
	if err != nil {
		return nil, 0, err
	}
	var p store.SkillPatch
	if err := decode(s, &p); err != nil {
		return nil, 0, err
	}
	v, err := s.tx.PatchSkill(s.caller, name, p)
	return v, 200, err
}
func (a *API) versions(s *request) (any, int, error) {
	name, err := skillName(s)
	if err != nil {
		return nil, 0, err
	}
	return a.versionPage(s, name, false)
}
func (a *API) reviewQueue(s *request) (any, int, error) { return a.versionPage(s, "", true) }
func (a *API) versionPage(s *request, name string, pending bool) (any, int, error) {
	offset, limit, err := pagination(s.r)
	if err != nil {
		return nil, 0, err
	}
	list, err := s.tx.Versions(s.caller, name, pending, offset, limit+1)
	return paged(list, offset, limit), 200, err
}

type singleVersion struct {
	domain.Version
	Files    []domain.FileEntry `json:"files"`
	Findings []domain.Finding   `json:"findings"`
}

func single(v domain.Version) singleVersion {
	files, findings := v.Files, v.Findings
	if files == nil {
		files = []domain.FileEntry{}
	}
	if findings == nil {
		findings = []domain.Finding{}
	}
	return singleVersion{Version: v, Files: files, Findings: findings}
}
func (a *API) version(s *request) (any, int, error) {
	name, rev, err := versionArgs(s)
	if err != nil {
		return nil, 0, err
	}
	v, err := s.tx.Version(name, rev)
	return single(v), 200, err
}
func (a *API) publish(s *request) (any, int, error) {
	name, err := skillName(s)
	if err != nil {
		return nil, 0, err
	}
	media, _, err := mime.ParseMediaType(s.r.Header.Get("Content-Type"))
	if err != nil || media != "application/gzip" {
		return nil, 0, store.Invalid("Content-Type must be application/gzip")
	}
	var parent *int
	if s.r.URL.Query().Has("parent") {
		n, e := strconv.Atoi(s.r.URL.Query().Get("parent"))
		if e != nil || n < 1 {
			return nil, 0, store.Invalid("Parent must be a positive revision")
		}
		parent = &n
	}
	note, err := url.PathUnescape(s.r.Header.Get("Skill-Hub-Note"))
	if err != nil || !utf8.ValidString(note) {
		return nil, 0, store.Invalid("Skill-Hub-Note must be percent-encoded UTF-8")
	}
	reader := http.MaxBytesReader(s.w, s.r.Body, domain.MaxVersionBytes)
	files, readErr := archive.ReadTarGz(reader)
	_, drainErr := io.Copy(io.Discard, reader)
	var tooLarge *http.MaxBytesError
	if errors.As(readErr, &tooLarge) || errors.As(drainErr, &tooLarge) {
		return nil, 0, &domain.RuleError{Status: 413, Code: domain.CodeTooLarge, Message: "Compressed upload exceeds the limit", Details: map[string]any{"limit": "5 MiB compressed"}}
	}
	if readErr != nil {
		return nil, 0, readErr
	}
	if drainErr != nil {
		return nil, 0, store.Invalid("Could not read upload")
	}
	v, created, err := a.service.Publish(s.r.Context(), s.caller, registry.PublishRequest{Name: name, Parent: parent, Note: note, Files: files})
	status := 200
	if created {
		status = 201
	}
	return single(v), status, err
}

type fileResponse struct {
	path string
	data []byte
}

func (f fileResponse) write(w http.ResponseWriter) {
	typ := "application/octet-stream"
	if utf8.Valid(f.data) {
		typ = "text/plain; charset=utf-8"
		if strings.HasSuffix(strings.ToLower(f.path), ".md") {
			typ = "text/markdown; charset=utf-8"
		}
	} else {
		detected := http.DetectContentType(f.data)
		switch detected {
		case "image/png", "image/jpeg", "image/webp":
			typ = detected
		}
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if typ == "application/octet-stream" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.path}))
	}
	_, _ = w.Write(f.data)
}
func (a *API) file(s *request) (any, int, error) {
	name, rev, err := versionArgs(s)
	if err != nil {
		return nil, 0, err
	}
	path := s.r.PathValue("path")
	if !domain.ValidPath(path) {
		return nil, 0, store.Invalid("Invalid file path")
	}
	v, err := s.tx.Version(name, rev)
	if err != nil {
		return nil, 0, err
	}
	_, data, err := a.service.File(s.r.Context(), v.ID, path)
	return fileResponse{path, data}, 200, err
}
func (a *API) diff(s *request) (any, int, error) {
	name, rev, err := versionArgs(s)
	if err != nil {
		return nil, 0, err
	}
	var from *int
	if s.r.URL.Query().Has("from") {
		n, e := strconv.Atoi(s.r.URL.Query().Get("from"))
		if e != nil || n < 1 {
			return nil, 0, store.Invalid("From must be a positive revision")
		}
		from = &n
	}
	d, err := s.tx.Diff(name, rev, from)
	return d, 200, err
}
func (a *API) review(s *request) (any, int, error) {
	name, rev, err := versionArgs(s)
	if err != nil {
		return nil, 0, err
	}
	var in struct {
		Decision string `json:"decision"`
		Comment  string `json:"comment"`
	}
	if err := decode(s, &in); err != nil {
		return nil, 0, err
	}
	if in.Decision != "approve" && in.Decision != "reject" {
		return nil, 0, store.Invalid("Decision must be approve or reject")
	}
	v, err := s.tx.Review(s.caller, name, rev, in.Decision, in.Comment)
	return single(v), 200, err
}
func (a *API) yank(s *request) (any, int, error) {
	name, rev, err := versionArgs(s)
	if err != nil {
		return nil, 0, err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(s, &in); err != nil {
		return nil, 0, err
	}
	v, err := s.tx.Review(s.caller, name, rev, "yank", in.Reason)
	return single(v), 200, err
}
func (a *API) feedbackList(s *request) (any, int, error) {
	name, err := skillName(s)
	if err != nil {
		return nil, 0, err
	}
	list, err := s.tx.FeedbackList(name)
	return items[domain.Feedback]{list}, 200, err
}
func (a *API) feedback(s *request) (any, int, error) {
	name, err := skillName(s)
	if err != nil {
		return nil, 0, err
	}
	var in struct {
		Revision int    `json:"revision"`
		Outcome  string `json:"outcome"`
		Note     string `json:"note"`
	}
	if err := decode(s, &in); err != nil {
		return nil, 0, err
	}
	f, err := a.service.Feedback(s.r.Context(), s.caller, name, in.Revision, in.Outcome, in.Note)
	return f, 200, err
}
func (a *API) fetches(s *request) (any, int, error) {
	name, err := skillName(s)
	if err != nil {
		return nil, 0, err
	}
	list, err := s.tx.Fetches(name)
	return items[domain.FetchRow]{list}, 200, err
}
func (a *API) tags(s *request) (any, int, error) {
	list, err := s.tx.Tags()
	return items[store.TagCount]{list}, 200, err
}
func (a *API) agents(s *request) (any, int, error) {
	disabled := false
	if s.r.URL.Query().Has("includeDisabled") {
		switch s.r.URL.Query().Get("includeDisabled") {
		case "true":
			disabled = true
		case "false":
		default:
			return nil, 0, store.Invalid("includeDisabled must be true or false")
		}
	}
	list, err := s.tx.Agents(disabled)
	return items[domain.Agent]{list}, 200, err
}
func (a *API) agentCreate(s *request) (any, int, error) {
	var in store.AgentCreate
	if err := decode(s, &in); err != nil {
		return nil, 0, err
	}
	v, err := s.tx.CreateAgent(s.caller, in)
	return v, 201, err
}
func (a *API) agentPatch(s *request) (any, int, error) {
	var in store.AgentPatch
	if err := decode(s, &in); err != nil {
		return nil, 0, err
	}
	v, err := s.tx.PatchAgent(s.caller, s.r.PathValue("id"), in)
	return v, 200, err
}
func (a *API) agentRegister(s *request) (any, int, error) {
	var in store.AgentRegister
	if err := decode(s, &in); err != nil {
		return nil, 0, err
	}
	v, created, err := s.tx.RegisterAgent(s.caller, s.handle, in)
	status := 200
	if created {
		status = 201
	}
	return v, status, err
}
func (a *API) people(s *request) (any, int, error) {
	if s.caller.Kind != domain.KindPerson || s.caller.KeyName != "" {
		return nil, 0, store.Forbidden()
	}
	list, err := s.tx.People(s.r.URL.Query().Get("q"))
	return items[domain.Person]{list}, 200, err
}
func (a *API) feeds(s *request) (any, int, error) {
	list, err := s.tx.Feeds(s.caller)
	return items[domain.Feed]{list}, 200, err
}
func (a *API) feedCreate(s *request) (any, int, error) {
	var in store.FeedCreate
	if err := decode(s, &in); err != nil {
		return nil, 0, err
	}
	if _, err := a.workspaceWithRelay(s); err != nil {
		return nil, 0, err
	}
	f, url, err := s.tx.CreateFeed(s.caller, in)
	return struct {
		Feed domain.Feed `json:"feed"`
		URL  string      `json:"url"`
	}{f, url}, 201, err
}
func (a *API) feedRevoke(s *request) (any, int, error) {
	return nil, 204, s.tx.RevokeFeed(s.caller, s.r.PathValue("id"))
}
func (a *API) activity(s *request) (any, int, error) {
	offset, limit, err := pagination(s.r)
	if err != nil {
		return nil, 0, err
	}
	list, err := s.tx.Activities(s.caller, s.r.URL.Query().Get("skill"), offset, limit+1)
	return paged(list, offset, limit), 200, err
}
func (a *API) setup(s *request) (any, int, error) {
	if !domain.Can(s.caller, domain.ActionManageFeeds, domain.Target{}) {
		return nil, 0, store.Forbidden()
	}
	w, err := a.workspaceWithRelay(s)
	return struct {
		ProjectID      string   `json:"projectId"`
		PublicURL      string   `json:"publicUrl"`
		AccessURL      string   `json:"accessUrl"`
		RelayURL       *string  `json:"relayUrl"`
		AccessKeySpace string   `json:"accessKeySpace"`
		Scopes         []string `json:"scopes"`
		BootstrapURL   string   `json:"bootstrapUrl"`
	}{a.workspace, a.options.PublicURL, a.options.PlatformURL, w.RelayURL, "skill-hub", []string{domain.PermRead, domain.PermPublish}, a.options.PublicURL + "/agent-guide"}, 200, err
}
