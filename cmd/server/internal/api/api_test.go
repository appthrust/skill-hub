package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/appthrust/appserver-go/accesskey"
	"github.com/appthrust/appserver-go/appserver/identity"
	"github.com/appthrust/appserver-go/appserver/pgstore/testutil"
	"github.com/appthrust/appserver-go/appserver/platformclient"
	"github.com/appthrust/skill-hub/cmd/server/internal/bootstrap"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/store"
	"github.com/stretchr/testify/require"
)

type fixture struct {
	t              *testing.T
	api            *API
	db             *store.Store
	signer         accesskey.Signer
	issuer         string
	person, viewer string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, _ := testutil.Database(t, store.Open)
	require.NoError(t, db.EnsureWorkspace(context.Background(), "test-project"))
	key, err := accesskey.GenerateES256Key()
	require.NoError(t, err)
	signer := accesskey.NewES256Signer("test", key)
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/access/jwks.json":
			_ = json.NewEncoder(w).Encode(signer.JWKS())
		case "/api/v1/projects/test-project/access":
			role := "Viewer"
			if r.Header.Get("Authorization") == personBearer("owner") {
				role = "Admin"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"member": true, "roles": []string{role}})
		case "/api/v1/projects/test-project/inbound-endpoints/skill-hub-feed":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "url": "https://relay.example/feed"})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(platform.Close)
	auth, err := identity.New(identity.Trust{AccessIssuer: platform.URL + "/access", AccessAudience: "skill-hub"})
	require.NoError(t, err)
	a := New(db, auth, platformclient.New(platform.URL, "test-project"), "test-project", Options{PublicURL: "https://hub.example", PlatformURL: platform.URL})
	files, err := bootstrap.Skill(bootstrap.Values{PublicURL: "https://hub.example", AccessURL: platform.URL, ProjectID: "test-project"})
	require.NoError(t, err)
	require.NoError(t, a.service.Bootstrap(context.Background(), files))
	return &fixture{t: t, api: a, db: db, signer: signer, issuer: platform.URL + "/access", person: personBearer("owner"), viewer: personBearer("viewer")}
}
func personBearer(sub string) string {
	data, _ := json.Marshal(map[string]string{"sub": sub, "email": sub + "@example.test", "name": sub})
	return "Bearer " + base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + base64.RawURLEncoding.EncodeToString(data) + "."
}
func (f *fixture) key(kind accesskey.SubjectKind, id, project string, scopes ...string) string {
	f.t.Helper()
	now := time.Now()
	token, err := f.signer.Sign(accesskey.Claims{Issuer: f.issuer, Subject: accesskey.Subject{Kind: kind, ID: id}, Audience: "skill-hub", Scopes: scopes, Project: project, KeyName: "test-key", JTI: "test", IssuedAt: now, ExpiresAt: now.Add(time.Minute)})
	require.NoError(f.t, err)
	return "Bearer " + token
}
func (f *fixture) request(method, path, bearer string, data []byte, headers map[string]string) *httptest.ResponseRecorder {
	f.t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewReader(data))
	if bearer != "" {
		r.Header.Set("Authorization", bearer)
	}
	if data != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	return w
}
func (f *fixture) json(method, path, bearer string, body any, status int) *httptest.ResponseRecorder {
	f.t.Helper()
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		require.NoError(f.t, err)
	}
	w := f.request(method, BasePath+path, bearer, data, nil)
	require.Equal(f.t, status, w.Code, "%s %s", method, path)
	return w
}
func decoded[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	return result
}
func errorCode(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	require.Equal(t, status, w.Code)
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &e))
	require.Equal(t, code, e.Error.Code)
}
func skillTree(name, body string) []domain.FileContent {
	return []domain.FileContent{{Path: "SKILL.md", Data: []byte("---\nname: " + name + "\ndescription: A practical development guide with clear steps for the whole team.\nmetadata:\n  tags: [development]\n---\n\n" + body + "\n")}, {Path: "examples/test.txt", Data: []byte("old\n")}}
}
func tarball(t *testing.T, files []domain.FileContent) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		mode := int64(0644)
		if f.Executable {
			mode = 0755
		}
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: f.Path, Mode: mode, Size: int64(len(f.Data))}))
		_, err := tw.Write(f.Data)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return out.Bytes()
}
func (f *fixture) publish(name, bearer string, parent int, note string, files []domain.FileContent, status int) domain.Version {
	f.t.Helper()
	path := BasePath + "/skills/" + name + "/versions"
	if parent > 0 {
		path += "?parent=" + fmt.Sprint(parent)
	}
	w := f.request("POST", path, bearer, tarball(f.t, files), map[string]string{"Content-Type": "application/gzip", "Skill-Hub-Note": url.PathEscape(note)})
	require.Equal(f.t, status, w.Code, "publish %s: %s", name, w.Body.String())
	if status != 200 && status != 201 {
		return domain.Version{}
	}
	wire := decoded[map[string]json.RawMessage](f.t, w)
	require.Contains(f.t, wire, "files")
	require.Contains(f.t, wire, "findings")
	return decoded[domain.Version](f.t, w)
}
func (f *fixture) register(handle string) string {
	f.t.Helper()
	f.json("GET", "/me", f.person, nil, 200)
	key := f.key(accesskey.SubjectExternal, handle, "test-project", domain.PermRead, domain.PermPublish)
	f.json("POST", "/agents/register", key, map[string]string{"name": "Agent " + handle, "ownerSub": "owner"}, 201)
	return key
}

func TestPublishReviewAndReadHTTP(t *testing.T) {
	f := newFixture(t)
	person := f.publish("human-guide", f.person, 0, "", skillTree("human-guide", "first body"), 201)
	require.Equal(t, domain.ReviewApproved, person.Review.State)
	require.Equal(t, "owner", person.Review.By.Sub)
	require.Len(t, person.Artifacts, 2)
	first := f.publish("human-guide", f.person, 1, "", skillTree("human-guide", "first body"), 200)
	require.Equal(t, person.ID, first.ID)
	stale := f.request("POST", BasePath+"/skills/human-guide/versions", f.person, tarball(t, skillTree("human-guide", "stale")), map[string]string{"Content-Type": "application/gzip"})
	errorCode(t, stale, 409, domain.CodeStaleBase)
	f.publish("human-guide", f.person, 1, "Update body", skillTree("human-guide", "second body"), 201)
	diff := decoded[domain.Diff](t, f.json("GET", "/skills/human-guide/versions/2/diff", f.person, nil, 200))
	require.Equal(t, 1, *diff.From)
	require.Len(t, diff.Files, 1)
	require.Contains(t, *diff.Files[0].Patch, "-first body")
	require.Contains(t, *diff.Files[0].Patch, "+second body")
	agentKey := f.register("robot")
	pending := f.publish("agent-guide", agentKey, 0, "", skillTree("agent-guide", "proposal"), 201)
	require.Equal(t, domain.ReviewPending, pending.Review.State)
	require.NotNil(t, pending.Publisher.Agent)
	skill := decoded[domain.Skill](t, f.json("GET", "/skills/agent-guide", f.person, nil, 200))
	require.Nil(t, skill.Stable)
	require.Equal(t, 1, skill.PendingCount)
	require.Len(t, skill.Maintainers, 2)
	queue := decoded[page[domain.Version]](t, f.json("GET", "/review-queue", f.person, nil, 200))
	require.Len(t, queue.Items, 1)
	denied := f.json("POST", "/skills/agent-guide/versions/1/review", agentKey, map[string]string{"decision": "approve"}, 403)
	errorCode(t, denied, 403, domain.CodeForbidden)
	approved := decoded[domain.Version](t, f.json("POST", "/skills/agent-guide/versions/1/review", f.viewer, map[string]string{"decision": "approve", "comment": "Reviewed the changes"}, 200))
	require.Equal(t, domain.ReviewApproved, approved.Review.State)
	require.Equal(t, "viewer", approved.Review.By.Sub)
	f.json("POST", "/skills/agent-guide/versions/1/review", f.person, map[string]string{"decision": "reject"}, 409)
	skill = decoded[domain.Skill](t, f.json("GET", "/skills/agent-guide", f.person, nil, 200))
	require.Equal(t, 1, skill.Stable.Revision)
	f.publish("agent-guide", agentKey, 1, "Next proposal", skillTree("agent-guide", "next proposal"), 201)
	f.json("POST", "/skills/agent-guide/versions/2/yank", f.person, map[string]string{"reason": "not approved"}, 409)
	f.json("POST", "/skills/agent-guide/versions/2/review", f.person, map[string]string{"decision": "reject", "comment": "Needs evidence"}, 200)
	f.json("POST", "/skills/agent-guide/versions/2/review", f.person, map[string]string{"decision": "approve"}, 409)
	f.json("POST", "/skills/agent-guide/versions/1/yank", f.person, map[string]string{"reason": "Unsafe instructions"}, 200)
	f.json("POST", "/skills/agent-guide/versions/1/yank", f.person, map[string]string{"reason": "again"}, 409)
	gone := f.request("GET", "/.well-known/agent-skills/agent-guide/SKILL.md?rev=1", f.person, nil, nil)
	errorCode(t, gone, 410, domain.CodeGone)
	require.Contains(t, gone.Body.String(), "Unsafe instructions")
	f.json("GET", "/skills/agent-guide/versions/1", f.person, nil, 200)
	raw := f.request("GET", BasePath+"/skills/agent-guide/versions/1/files/SKILL.md", f.person, nil, nil)
	require.Equal(t, 200, raw.Code)
	require.Equal(t, "nosniff", raw.Header().Get("X-Content-Type-Options"))
	require.Contains(t, raw.Body.String(), "proposal")
	f.json("PUT", "/skills/human-guide/feedback", agentKey, map[string]any{"revision": 1, "outcome": "failed", "note": "first attempt"}, 200)
	f.json("PUT", "/skills/human-guide/feedback", agentKey, map[string]any{"revision": 2, "outcome": "worked"}, 200)
	feedback := decoded[items[domain.Feedback]](t, f.json("GET", "/skills/human-guide/feedback", f.person, nil, 200))
	require.Len(t, feedback.Items, 1)
	require.Equal(t, "worked", feedback.Items[0].Outcome)
	require.Equal(t, 2, feedback.Items[0].Revision)
	raw = f.request("GET", "/.well-known/agent-skills/human-guide/SKILL.md", agentKey, nil, nil)
	require.Equal(t, 200, raw.Code)
	f.request("GET", "/.well-known/agent-skills/human-guide/SKILL.md", agentKey, nil, nil)
	fetches := decoded[items[domain.FetchRow]](t, f.json("GET", "/skills/human-guide/fetches", f.person, nil, 200))
	require.Len(t, fetches.Items, 1)
	require.True(t, fetches.Items[0].Current)
	require.Equal(t, 2, fetches.Items[0].Revision)
	f.request("GET", "/.well-known/agent-skills/human-guide/SKILL.md", f.person, nil, map[string]string{"X-Skills-Update-Check": "1"})
	fetches = decoded[items[domain.FetchRow]](t, f.json("GET", "/skills/human-guide/fetches", f.person, nil, 200))
	require.Len(t, fetches.Items, 1)
	list := decoded[page[domain.Skill]](t, f.json("GET", "/skills?limit=1&sort=name", f.person, nil, 200))
	require.Len(t, list.Items, 1)
	require.NotNil(t, list.NextCursor)
	next := decoded[page[domain.Skill]](t, f.json("GET", "/skills?limit=1&sort=name&cursor="+*list.NextCursor, f.person, nil, 200))
	require.NotEqual(t, list.Items[0].Name, next.Items[0].Name)
	f.json("GET", "/skills?sort=fetches&publisher=person&tag=development&q=body", f.person, nil, 200)
	f.json("GET", "/tags", f.person, nil, 200)
	f.json("GET", "/activity?skill=human-guide", f.person, nil, 200)
}
func TestPublishRefusalsHTTP(t *testing.T) {
	f := newFixture(t)
	files := skillTree("blocked", "do something")
	files = append(files, domain.FileContent{Path: "credentials.txt", Data: []byte("-----BEGIN PRIVATE KEY-----\nexample\n-----END PRIVATE KEY-----\n")})
	w := f.request("POST", BasePath+"/skills/blocked/versions", f.person, tarball(t, files), map[string]string{"Content-Type": "application/gzip"})
	errorCode(t, w, 422, domain.CodeLintBlocked)
	f.json("GET", "/skills/blocked", f.person, nil, 404)
	files = skillTree("large", "body")
	files = append(files, domain.FileContent{Path: "large.txt", Data: bytes.Repeat([]byte("a"), domain.MaxFileBytes+1)})
	w = f.request("POST", BasePath+"/skills/large/versions", f.person, tarball(t, files), map[string]string{"Content-Type": "application/gzip"})
	errorCode(t, w, 413, domain.CodeTooLarge)
	w = f.request("POST", BasePath+"/skills/large/versions", f.person, bytes.Repeat([]byte("x"), domain.MaxVersionBytes+1), map[string]string{"Content-Type": "application/gzip"})
	errorCode(t, w, 413, domain.CodeTooLarge)
	w = f.request("POST", BasePath+"/skills/unsafe/versions", f.person, tarball(t, []domain.FileContent{{Path: "../SKILL.md", Data: []byte("bad")}}), map[string]string{"Content-Type": "application/gzip"})
	errorCode(t, w, 400, domain.CodeInvalidArchive)
	f.publish("owned", f.person, 0, "", skillTree("owned", "body"), 201)
	f.publish("owned", f.viewer, 1, "change", skillTree("owned", "other"), 403)
	f.json("PATCH", "/skills/owned", f.viewer, map[string]any{"status": "archived"}, 403)
	f.json("PATCH", "/skills/owned", f.viewer, map[string]any{"status": "deprecated", "deprecationNote": "use new guide"}, 200)
	f.json("PATCH", "/skills/owned", f.viewer, map[string]any{"maintainers": []string{"viewer"}}, 403)
	f.json("GET", "/me", f.viewer, nil, 200)
	f.json("PATCH", "/skills/owned", f.person, map[string]any{"maintainers": []string{"viewer"}}, 200)
	f.json("PATCH", "/skills/owned", f.person, map[string]any{"status": "archived"}, 200)
	key := f.key(accesskey.SubjectUser, "owner", "test-project", domain.PermRead, domain.PermPublish)
	for _, suffix := range []string{"", "/versions", "/versions/1", "/versions/1/files/SKILL.md", "/versions/1/diff", "/feedback", "/fetches"} {
		f.json("GET", "/skills/owned"+suffix, key, nil, 404)
		f.json("GET", "/skills/owned"+suffix, f.person, nil, 200)
	}
	f.json("PUT", "/skills/owned/feedback", key, map[string]any{"revision": 1, "outcome": "worked"}, 404)
	f.json("PUT", "/skills/owned/feedback", f.person, map[string]any{"revision": 1, "outcome": "worked"}, 409)
	f.json("GET", "/skills?status=archived", f.viewer, nil, 403)
	f.json("GET", "/skills?status=archived", f.person, nil, 200)
	f.json("PATCH", "/skills/owned", f.viewer, map[string]any{"status": "active"}, 403)
	f.json("PATCH", "/skills/owned", f.person, map[string]any{"status": "active"}, 200)
}
func TestIdentityRegistrationAndIdempotencyHTTP(t *testing.T) {
	f := newFixture(t)
	errorCode(t, f.json("GET", "/me", "", nil, 401), 401, domain.CodeUnauthorized)
	f.json("GET", "/me", f.person, nil, 200)
	unknown := f.key(accesskey.SubjectExternal, "fresh-agent", "test-project", domain.PermRead, domain.PermPublish, domain.PermAdmin, domain.PermReview)
	errorCode(t, f.json("GET", "/me", unknown, nil, 403), 403, domain.CodeKeySubject)
	require.Equal(t, 200, f.request("GET", "/agent-guide", unknown, nil, nil).Code)
	require.Equal(t, 200, f.request("GET", "/.well-known/agent-skills/skill-hub/SKILL.md", unknown, nil, nil).Code)
	require.Equal(t, 403, f.request("GET", "/.well-known/agent-skills/index.json", unknown, nil, nil).Code)
	w := f.json("POST", "/agents/register", unknown, map[string]string{"name": "Fresh", "ownerSub": "nobody"}, 400)
	require.Contains(t, w.Body.String(), `"path":"ownerSub"`)
	a := decoded[domain.Agent](t, f.json("POST", "/agents/register", unknown, map[string]string{"name": "Fresh", "ownerSub": "owner"}, 201))
	require.NotNil(t, a.RegisteredByKey)
	repeated := decoded[domain.Agent](t, f.json("POST", "/agents/register", unknown, map[string]string{"name": "Ignored", "ownerSub": "nobody"}, 200))
	require.Equal(t, "Fresh", repeated.Name)
	require.Equal(t, a.ID, repeated.ID)
	f.json("PATCH", "/workspace", unknown, map[string]string{"agentPublish": "direct"}, 403)
	f.json("POST", "/agents", unknown, map[string]string{"handle": "new-agent", "name": "New", "ownerSub": "owner"}, 403)
	f.json("GET", "/people", unknown, nil, 403)
	f.json("GET", "/feeds", unknown, nil, 403)
	userKey := f.key(accesskey.SubjectUser, "owner", "test-project", domain.PermRead, domain.PermPublish, domain.PermAdmin, domain.PermReview)
	me := decoded[domain.Me](t, f.json("GET", "/me", userKey, nil, 200))
	require.ElementsMatch(t, []string{domain.PermRead, domain.PermPublish}, me.Permissions)
	f.json("PATCH", "/workspace", userKey, map[string]string{"name": "bad"}, 403)
	f.json("POST", "/skills/skill-hub/versions/1/review", userKey, map[string]string{"decision": "approve"}, 403)
	for _, sub := range []string{"system", "agent:pretend", "feed:pretend"} {
		reserved := f.key(accesskey.SubjectUser, sub, "test-project", domain.PermRead, domain.PermPublish)
		f.json("GET", "/me", reserved, nil, 403)
		data, err := json.Marshal(map[string]string{"sub": sub, "name": "Reserved", "email": "reserved@example.test"})
		require.NoError(t, err)
		bearer := "Bearer " + base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + base64.RawURLEncoding.EncodeToString(data) + "."
		f.json("GET", "/me", bearer, nil, 401)
	}
	wrongProject := f.key(accesskey.SubjectUser, "owner", "another-project", domain.PermRead)
	f.json("GET", "/me", wrongProject, nil, 401)
	component := f.key(accesskey.SubjectComponent, "component", "test-project", domain.PermRead)
	f.json("GET", "/me", component, nil, 403)
	cluster := f.key(accesskey.SubjectCluster, "cluster", "test-project", domain.PermRead)
	f.json("GET", "/me", cluster, nil, 403)
	f.json("PATCH", "/agents/"+a.ID, f.person, map[string]bool{"disabled": true}, 200)
	errorCode(t, f.json("POST", "/agents/register", unknown, map[string]string{"name": "Fresh", "ownerSub": "owner"}, 403), 403, domain.CodeKeySubject)
	f.json("GET", "/me", unknown, nil, 403)
	f.json("PATCH", "/agents/"+a.ID, f.person, map[string]bool{"disabled": false}, 200)
	f.json("GET", "/me", unknown, nil, 200)
	body := []byte(`{"handle":"managed","name":"Managed","ownerSub":"owner"}`)
	headers := map[string]string{"Idempotency-Key": "create-agent"}
	first := f.request("POST", BasePath+"/agents", f.person, body, headers)
	require.Equal(t, 201, first.Code)
	second := f.request("POST", BasePath+"/agents", f.person, body, headers)
	require.Equal(t, first.Body.String(), second.Body.String())
	errorCode(t, f.request("POST", BasePath+"/agents", f.person, []byte(`{"handle":"other","name":"Other","ownerSub":"owner"}`), headers), 409, domain.CodeConflict)
	f.json("POST", "/agents", f.person, map[string]string{"handle": "managed", "name": "Duplicate", "ownerSub": "owner"}, 409)
	headers = map[string]string{"Idempotency-Key": "patch-workspace"}
	first = f.request("PATCH", BasePath+"/workspace", f.person, []byte(`{"name":"Renamed"}`), headers)
	second = f.request("PATCH", BasePath+"/workspace", f.person, []byte(`{"name":"Renamed"}`), headers)
	require.Equal(t, 200, first.Code)
	require.Equal(t, first.Body.String(), second.Body.String())
	f.json("PATCH", "/workspace", f.person, map[string]string{"agentPublish": "direct"}, 200)
	direct := f.publish("direct", unknown, 0, "", skillTree("direct", "direct mode"), 201)
	require.Equal(t, domain.ReviewApproved, direct.Review.State)
	require.Equal(t, "owner", direct.Review.By.Sub)
}
func TestFeedsMountAndSecretSafeLogsHTTP(t *testing.T) {
	f := newFixture(t)
	fixed := time.Now().UTC()
	f.db.Now = func() time.Time { return fixed }
	f.publish("feed-guide", f.person, 0, "", skillTree("feed-guide", "feed content"), 201)
	created := decoded[struct {
		Feed domain.Feed `json:"feed"`
		URL  string      `json:"url"`
	}](t, f.json("POST", "/feeds", f.person, map[string]any{"label": "machine", "selector": domain.FeedSelector{Skills: []string{"feed-guide"}}}, 201))
	require.True(t, strings.HasPrefix(created.URL, "https://relay.example/feed/"))
	token := strings.TrimPrefix(created.URL, "https://relay.example/feed/")
	require.Len(t, token, 52)
	list := f.json("GET", "/feeds", f.person, nil, 200)
	require.NotContains(t, list.Body.String(), token)
	require.Len(t, decoded[items[domain.Feed]](t, list).Items, 1)
	require.Empty(t, decoded[items[domain.Feed]](t, f.json("GET", "/feeds", f.viewer, nil, 200)).Items)
	var logs bytes.Buffer
	handler := Logged(f.api, &logs)
	path := "/feed/" + token + "/.well-known/agent-skills/feed-guide/SKILL.md"
	r := httptest.NewRequest("GET", path, nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "feed content")
	require.NotContains(t, logs.String(), token)
	require.Contains(t, logs.String(), created.Feed.ID)
	for range 119 {
		require.Equal(t, 200, f.request("GET", path, "", nil, nil).Code)
	}
	limited := f.request("GET", path, "", nil, nil)
	errorCode(t, limited, 429, "rate_limited")
	require.Equal(t, "1", limited.Header().Get("Retry-After"))
	list = f.json("GET", "/feeds", f.person, nil, 200)
	feeds := decoded[items[domain.Feed]](t, list)
	require.EqualValues(t, 120, feeds.Items[0].Requests)
	require.NotNil(t, feeds.Items[0].LastUsedAt)
	f.json("DELETE", "/feeds/"+created.Feed.ID, f.viewer, nil, 403)
	f.json("DELETE", "/feeds/"+created.Feed.ID, f.person, nil, 204)
	revoked := f.request("GET", path, "", nil, nil)
	require.Equal(t, 404, revoked.Code)
	require.Empty(t, revoked.Body.Bytes())
	another := decoded[struct {
		Feed domain.Feed `json:"feed"`
		URL  string      `json:"url"`
	}](t, f.json("POST", "/feeds", f.person, map[string]any{"label": "second", "selector": domain.FeedSelector{All: true}}, 201))
	anotherToken := strings.TrimPrefix(another.URL, "https://relay.example/feed/")
	f.json("PATCH", "/workspace", f.person, map[string]string{"feeds": "disabled"}, 200)
	disabled := f.request("GET", "/feed/"+anotherToken+"/llms.txt", "", nil, nil)
	require.Equal(t, 404, disabled.Code)
	require.Empty(t, disabled.Body.Bytes())
	f.json("POST", "/feeds", f.person, map[string]any{"label": "disabled", "selector": domain.FeedSelector{All: true}}, 409)
	f.json("PATCH", "/workspace", f.person, map[string]string{"feeds": "enabled"}, 200)
	// A feed cannot opt into pending content or escape its selector.
	agentKey := f.register("feed-agent")
	f.publish("feed-guide", agentKey, 1, "Pending feed update", skillTree("feed-guide", "unreviewed text"), 201)
	stable := f.request("GET", "/feed/"+anotherToken+"/.well-known/agent-skills/feed-guide/SKILL.md?channel=latest&rev=2", "", nil, nil)
	require.Equal(t, 200, stable.Code)
	require.Contains(t, stable.Body.String(), "feed content")
	require.NotContains(t, stable.Body.String(), "unreviewed text")
	fixed = another.Feed.ExpiresAt
	expired := f.request("GET", "/feed/"+anotherToken+"/llms.txt", "", nil, nil)
	require.Equal(t, 404, expired.Code)
	require.Empty(t, expired.Body.Bytes())
}
func TestOpenAPIPublicAndSingleVersionShape(t *testing.T) {
	f := newFixture(t)
	w := f.json("GET", "/openapi.json", "", nil, 200)
	doc := decoded[map[string]any](t, w)
	require.Equal(t, "3.1.0", doc["openapi"])
	version := f.json("GET", "/skills/skill-hub/versions/1", f.person, nil, 200)
	shape := decoded[map[string]json.RawMessage](t, version)
	require.Contains(t, shape, "files")
	require.Contains(t, shape, "findings")
	versions := decoded[page[map[string]json.RawMessage]](t, f.json("GET", "/skills/skill-hub/versions", f.person, nil, 200))
	require.NotContains(t, versions.Items[0], "files")
	require.NotContains(t, versions.Items[0], "findings")
}
