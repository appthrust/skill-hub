package protocol

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
)

type fakeService struct {
	versions               map[int]registry.Listed
	files                  map[string][]byte
	artifacts              map[domain.ArtifactFormat][]byte
	fetches                []string
	actors                 []domain.Person
	failure                error
	searchQuery, searchTag string
	searchLimit            int
	publish                registry.PublishRequest
	caller                 domain.Caller
	installed              []registry.InstalledSkill
	feedback               domain.Feedback
}

func newFake(t *testing.T) *fakeService {
	t.Helper()
	f := &fakeService{
		versions: make(map[int]registry.Listed),
		files: map[string][]byte{
			"SKILL.md":       []byte("---\nname: demo\ndescription: A test skill\n---\n# Demo\nRun scripts/run.sh.\n"),
			"scripts/run.sh": []byte("#!/bin/sh\nprintf 'demo\\n'\n"),
			"notes.md":       []byte("# Notes\n"), "data.bin": {0xff, 0, 1},
			"2.tar.gz": []byte("this is a file, not an archive"),
		},
		artifacts: make(map[domain.ArtifactFormat][]byte),
	}
	paths := make([]string, 0, len(f.files))
	for path := range f.files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var entries []domain.FileEntry
	var tarBytes, zipBytes bytes.Buffer
	gz := gzip.NewWriter(&tarBytes)
	tw := tar.NewWriter(gz)
	zw := zip.NewWriter(&zipBytes)
	for _, path := range paths {
		data := f.files[path]
		executable := path == "scripts/run.sh"
		mode := int64(0644)
		if executable {
			mode = 0755
		}
		sum := sha256.Sum256(data)
		entries = append(entries, domain.FileEntry{Path: path, Executable: executable, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
		if err := tw.WriteHeader(&tar.Header{Name: path, Mode: mode, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
		z, err := zw.Create("skills/demo/" + path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := z.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.artifacts[domain.FormatAgentSkillsTar] = tarBytes.Bytes()
	f.artifacts[domain.FormatClaudePluginZip] = zipBytes.Bytes()
	for revision, state := range map[int]string{1: domain.ReviewApproved, 2: domain.ReviewApproved, 3: domain.ReviewPending, 4: domain.ReviewYanked} {
		f.versions[revision] = registry.Listed{
			Skill:   domain.Skill{Name: "demo", Description: "A test skill", Tags: []string{"tools"}, Status: domain.StatusDeprecated, Stable: &domain.VersionRef{Revision: 2}},
			Version: domain.Version{ID: strconv.Itoa(revision), Skill: "demo", Revision: revision, Digest: "sha256:" + strings.Repeat(strconv.Itoa(revision), 64), Description: "A test skill", Tags: []string{"tools"}, Review: domain.Review{State: state}, Files: entries},
		}
	}
	return f
}

func fakeNotFound() error {
	return &domain.RuleError{Status: 404, Code: domain.CodeNotFound, Message: "Not found"}
}
func selected(sel domain.FeedSelector) bool {
	if sel.All {
		return true
	}
	for _, name := range sel.Skills {
		if name == "demo" {
			return true
		}
	}
	for _, tag := range sel.Tags {
		if tag == "tools" {
			return true
		}
	}
	return false
}
func (f *fakeService) List(_ context.Context, sel domain.FeedSelector) ([]registry.Listed, error) {
	if f.failure != nil {
		return nil, f.failure
	}
	if !selected(sel) {
		return []registry.Listed{}, nil
	}
	return []registry.Listed{f.versions[2]}, nil
}
func (f *fakeService) Search(ctx context.Context, sel domain.FeedSelector, query, tag string, limit int) ([]registry.Listed, error) {
	f.searchQuery, f.searchTag, f.searchLimit = query, tag, limit
	return f.List(ctx, sel)
}
func (f *fakeService) Resolve(_ context.Context, sel domain.FeedSelector, name string, q domain.Qualifier) (registry.Listed, error) {
	if f.failure != nil {
		return registry.Listed{}, f.failure
	}
	if name != "demo" || !selected(sel) {
		return registry.Listed{}, fakeNotFound()
	}
	rev := q.Revision
	if rev == 0 {
		rev = 2
		if q.Latest {
			rev = 3
		}
	}
	v, ok := f.versions[rev]
	if !ok {
		return registry.Listed{}, fakeNotFound()
	}
	if v.Version.Review.State == domain.ReviewYanked {
		return registry.Listed{}, &domain.RuleError{Status: 410, Code: domain.CodeGone, Message: "Version yanked", Details: map[string]any{"state": "yanked", "comment": "unsafe"}}
	}
	return v, nil
}
func (f *fakeService) File(_ context.Context, id, path string) (domain.FileEntry, []byte, error) {
	if f.failure != nil {
		return domain.FileEntry{}, nil, f.failure
	}
	data, ok := f.files[path]
	if !ok {
		return domain.FileEntry{}, nil, fakeNotFound()
	}
	return domain.FileEntry{Path: path, Executable: path == "scripts/run.sh", Size: int64(len(data))}, data, nil
}
func (f *fakeService) Artifact(_ context.Context, _ string, format domain.ArtifactFormat) (domain.ArtifactRef, []byte, error) {
	if f.failure != nil {
		return domain.ArtifactRef{}, nil, f.failure
	}
	data := f.artifacts[format]
	sum := sha256.Sum256(data)
	return domain.ArtifactRef{Format: format, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))}, data, nil
}
func (f *fakeService) RecordFetch(_ context.Context, id string, actor domain.Person) error {
	f.fetches = append(f.fetches, id)
	f.actors = append(f.actors, actor)
	return f.failure
}
func (f *fakeService) Publish(_ context.Context, caller domain.Caller, req registry.PublishRequest) (domain.Version, bool, error) {
	f.caller, f.publish = caller, req
	return f.versions[3].Version, true, f.failure
}
func (f *fakeService) Feedback(_ context.Context, caller domain.Caller, _ string, revision int, outcome, note string) (domain.Feedback, error) {
	f.caller = caller
	f.feedback = domain.Feedback{Actor: caller.Person, Revision: revision, Outcome: outcome, Note: note}
	return f.feedback, f.failure
}
func (f *fakeService) Status(_ context.Context, caller domain.Caller, installed []registry.InstalledSkill) ([]registry.InstalledStatus, error) {
	f.caller, f.installed = caller, installed
	return []registry.InstalledStatus{{Name: "demo", State: "behind", Stable: &domain.VersionRef{Revision: 2}}}, f.failure
}

func discoveryRequest(d *Discovery, m Mount, method, path string, headers http.Header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, m.BaseURL+path, nil)
	r.Header = headers
	w := httptest.NewRecorder()
	d.Serve(w, r, m, strings.SplitN(path, "?", 2)[0])
	return w
}
func decodeObject(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode (%d) %s: %v", w.Code, w.Body.String(), err)
	}
	return v
}
func testMount(base string, qualifiers bool) Mount {
	return Mount{BaseURL: base, Selection: domain.FeedSelector{All: true}, Qualifiers: qualifiers, Actor: domain.Person{Sub: "feed:test", Name: "Test"}}
}

// These are the consumer's isValidSkillEntryV2 rules, not our serializer's types.
func validV2Entry(e map[string]any) bool {
	name, nameOK := e["name"].(string)
	desc, descOK := e["description"].(string)
	link, linkOK := e["url"].(string)
	digest, digestOK := e["digest"].(string)
	return nameOK && len(name) >= 1 && len(name) <= 64 && regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(name) && descOK && len(desc) > 0 && len(desc) <= 1024 && (e["type"] == "archive" || e["type"] == "skill-md") && linkOK && link != "" && digestOK && regexp.MustCompile(`^sha256:[a-f0-9]{64}$`).MatchString(digest)
}

func TestDiscoveryIndexesAndArtifacts(t *testing.T) {
	for _, base := range []string{"https://hub.test", "https://relay.test/feed/test-token"} {
		t.Run(base, func(t *testing.T) {
			f := newFake(t)
			d := NewDiscovery(f, Hub{Name: "Workspace"})
			m := testMount(base, false)
			w := discoveryRequest(d, m, "GET", "/.well-known/agent-skills/index.json", nil)
			if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-cache" {
				t.Fatalf("index: %d %v", w.Code, w.Header())
			}
			index := decodeObject(t, w)
			if index["$schema"] != "https://schemas.agentskills.io/discovery/0.2.0/schema.json" {
				t.Fatal(index)
			}
			e := index["skills"].([]any)[0].(map[string]any)
			if !validV2Entry(e) || e["url"] != "demo/2.tar.gz" {
				t.Fatal(e)
			}
			indexURL, _ := url.Parse(base + "/.well-known/agent-skills/index.json")
			relative, _ := url.Parse(e["url"].(string))
			archiveURL := indexURL.ResolveReference(relative)
			if archiveURL.String() != base+"/.well-known/agent-skills/demo/2.tar.gz" {
				t.Fatal(archiveURL)
			}
			archive := discoveryRequest(d, m, "GET", strings.TrimPrefix(archiveURL.String(), base), nil)
			sum := sha256.Sum256(archive.Body.Bytes())
			if archive.Code != 200 || e["digest"] != fmt.Sprintf("sha256:%x", sum) {
				t.Fatalf("archive mismatch: %d %v", archive.Code, e)
			}
			if archive.Header().Get("Content-Type") != "application/gzip" || archive.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" || archive.Header().Get("Skill-Hub-Revision") != "2" || archive.Header().Get("Skill-Hub-Digest") != f.versions[2].Version.Digest || archive.Header().Get("Skill-Hub-Review") != "approved" {
				t.Fatal(archive.Header())
			}
			etag := w.Header().Get("ETag")
			bodyHash := sha256.Sum256(w.Body.Bytes())
			if etag != fmt.Sprintf(`"%x"`, bodyHash) {
				t.Fatalf("etag %s", etag)
			}
			for _, conditional := range []string{etag, `"another", W/` + etag, "*"} {
				cached := discoveryRequest(d, m, "GET", "/.well-known/agent-skills/index.json", http.Header{"If-None-Match": {conditional}})
				if cached.Code != 304 || cached.Body.Len() != 0 || cached.Header().Get("ETag") != etag {
					t.Fatalf("conditional: %d %s", cached.Code, cached.Body.String())
				}
			}
			legacy := decodeObject(t, discoveryRequest(d, m, "GET", "/.well-known/skills/index.json", nil))
			if _, ok := legacy["$schema"]; ok {
				t.Fatal(legacy)
			}
			le := legacy["skills"].([]any)[0].(map[string]any)
			if le["name"] != "demo" || le["description"] != "A test skill" || !reflect.DeepEqual(le["files"], []any{"2.tar.gz", "SKILL.md", "data.bin", "notes.md", "scripts/run.sh"}) {
				t.Fatal(le)
			}
			market := decodeObject(t, discoveryRequest(d, m, "GET", "/claude/marketplace.json", nil))
			plugin := market["plugins"].([]any)[0].(map[string]any)
			source := plugin["source"].(map[string]any)
			zipHash := sha256.Sum256(f.artifacts[domain.FormatClaudePluginZip])
			if market["name"] != "skill-hub" || market["owner"].(map[string]any)["name"] != "Workspace" || plugin["version"] != "2" || source["source"] != "archive" || source["url"] != base+"/claude/plugins/demo/2.zip" || source["sha256"] != fmt.Sprintf("%x", zipHash) {
				t.Fatal(market)
			}
			zipResponse := discoveryRequest(d, m, "GET", "/claude/plugins/demo/2.zip", nil)
			if zipResponse.Code != 200 || zipResponse.Header().Get("Content-Type") != "application/zip" || !bytes.Equal(zipResponse.Body.Bytes(), f.artifacts[domain.FormatClaudePluginZip]) {
				t.Fatal(zipResponse)
			}
			llms := discoveryRequest(d, m, "GET", "/llms.txt", nil)
			if llms.Header().Get("Content-Type") != "text/markdown; charset=utf-8" || !strings.Contains(llms.Body.String(), "## tools") || !strings.Contains(llms.Body.String(), "- [demo]("+base+"/.well-known/agent-skills/demo/SKILL.md): A test skill") || !strings.Contains(llms.Body.String(), base+"/.well-known/agent-skills/skill-hub/SKILL.md") {
				t.Fatal(llms.Body.String())
			}
		})
	}
}

func TestDiscoverySelectionQualifiersAndErrors(t *testing.T) {
	f := newFake(t)
	d := NewDiscovery(f, Hub{})
	m := testMount("https://hub.test", false)
	for _, path := range []string{"/.well-known/agent-skills/demo/1.tar.gz", "/.well-known/agent-skills/demo/3.tar.gz", "/.well-known/agent-skills/demo/4.tar.gz", "/claude/plugins/demo/1.zip", "/claude/plugins/demo/3.zip", "/claude/plugins/demo/4.zip"} {
		w := discoveryRequest(d, m, "GET", path, nil)
		if w.Code != 404 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	for _, path := range []string{"/.well-known/agent-skills/demo/SKILL.md?channel=latest", "/.well-known/agent-skills/demo/SKILL.md?rev=4", "/.well-known/agent-skills/demo/SKILL.md?rev=nope&channel=invalid", "/.well-known/skills/demo/SKILL.md?rev=3"} {
		w := discoveryRequest(d, m, "GET", path, nil)
		if w.Code != 200 || w.Header().Get("Skill-Hub-Revision") != "2" {
			t.Fatalf("%s: %d %v", path, w.Code, w.Header())
		}
	}
	m.Qualifiers = true
	for _, path := range []string{"/.well-known/agent-skills/demo/1.tar.gz", "/.well-known/agent-skills/demo/3.tar.gz", "/claude/plugins/demo/3.zip", "/.well-known/agent-skills/demo/SKILL.md?channel=latest", "/.well-known/agent-skills/demo/SKILL.md?rev=3"} {
		w := discoveryRequest(d, m, "GET", path, nil)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	for _, path := range []string{"/.well-known/agent-skills/demo/4.tar.gz", "/claude/plugins/demo/4.zip", "/.well-known/agent-skills/demo/SKILL.md?rev=4"} {
		w := discoveryRequest(d, m, "GET", path, nil)
		e := decodeObject(t, w)["error"].(map[string]any)
		if w.Code != 410 || e["code"] != "gone" || e["details"].(map[string]any)["state"] != "yanked" {
			t.Fatal(w.Code, e)
		}
	}
	for _, query := range []string{"rev=0", "rev=-1", "rev=oops", "channel=invalid", "channel=latest&rev=2", "rev=2&rev=3"} {
		w := discoveryRequest(d, m, "GET", "/.well-known/agent-skills/demo/SKILL.md?"+query, nil)
		if w.Code != 400 {
			t.Fatalf("%s: %d", query, w.Code)
		}
	}
	m.Selection = domain.FeedSelector{Skills: []string{"other"}}
	w := discoveryRequest(d, m, "GET", "/.well-known/agent-skills/demo/2.tar.gz", nil)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
	index := decodeObject(t, discoveryRequest(d, m, "GET", "/.well-known/agent-skills/index.json", nil))
	if !reflect.DeepEqual(index["skills"], []any{}) {
		t.Fatal(index)
	}
	f.failure = errors.New("secret database cause")
	w = discoveryRequest(d, m, "GET", "/claude/marketplace.json", nil)
	if w.Code != 500 || decodeObject(t, w)["error"].(map[string]any)["code"] != "internal" || strings.Contains(w.Body.String(), "secret") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDiscoveryFilesAndFetches(t *testing.T) {
	for _, tc := range []struct {
		path, contentType string
		fetch             bool
	}{
		{"/.well-known/agent-skills/demo/SKILL.md", "text/markdown; charset=utf-8", true},
		{"/.well-known/skills/demo/SKILL.md", "text/markdown; charset=utf-8", true},
		{"/.well-known/agent-skills/demo/notes.md", "text/markdown; charset=utf-8", false},
		{"/.well-known/agent-skills/demo/scripts/run.sh", "text/plain; charset=utf-8", false},
		{"/.well-known/agent-skills/demo/data.bin", "application/octet-stream", false},
		{"/.well-known/agent-skills/demo/2.tar.gz", "application/gzip", true},
		{"/claude/plugins/demo/2.zip", "application/zip", true},
	} {
		for _, mode := range []string{"GET", "HEAD", "update"} {
			t.Run(tc.path+mode, func(t *testing.T) {
				f := newFake(t)
				d := NewDiscovery(f, Hub{})
				m := testMount("https://hub.test", true)
				method := mode
				headers := http.Header{}
				if mode == "update" {
					method = "GET"
					headers["X-Skills-Update-Check"] = []string{""}
				}
				w := discoveryRequest(d, m, method, tc.path, headers)
				if w.Code != 200 || w.Header().Get("Content-Type") != tc.contentType {
					t.Fatal(w.Code, w.Header())
				}
				if strings.HasSuffix(tc.path, ".md") || strings.HasSuffix(tc.path, ".sh") || strings.HasSuffix(tc.path, ".bin") {
					if w.Header().Get("X-Content-Type-Options") != "nosniff" {
						t.Fatal(w.Header())
					}
				}
				wantFetch := 0
				if tc.fetch && mode == "GET" {
					wantFetch = 1
				}
				if len(f.fetches) != wantFetch {
					t.Fatal(f.fetches)
				}
				if wantFetch == 1 && (f.fetches[0] != "2" || !reflect.DeepEqual(f.actors[0], m.Actor)) {
					t.Fatal(f.fetches, f.actors)
				}
				if mode == "HEAD" && w.Body.Len() != 0 {
					t.Fatal(w.Body.String())
				}
			})
		}
	}
}

func TestDiscoveryRoutes(t *testing.T) {
	f := newFake(t)
	d := NewDiscovery(f, Hub{})
	m := testMount("https://hub.test", true)
	for _, path := range []string{"/.well-known/agent-skills/index.json", "/.well-known/skills/index.json", "/.well-known/agent-skills/demo/SKILL.md", "/.well-known/skills/demo/2.tar.gz", "/claude/plugins/demo/2.zip", "/claude/marketplace.json", "/llms.txt"} {
		if !Handles(path) {
			t.Fatalf("not handled: %s", path)
		}
		w := discoveryRequest(d, m, "HEAD", path, nil)
		if w.Code != 200 || w.Body.Len() != 0 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		w = discoveryRequest(d, m, "POST", path, nil)
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	for _, path := range []string{"/", "/mcp", "/llms.txt/", "/claude/plugins/demo/file.zip", "/.well-known/agent-skills", "/.well-known/agent-skills/demo", "/claude/plugins/demo/2.zip/more"} {
		if Handles(path) {
			t.Fatalf("unexpected handled: %s", path)
		}
		w := discoveryRequest(d, m, "GET", path, nil)
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	w := discoveryRequest(d, m, "GET", "/.well-known/agent-skills/demo/missing", nil)
	if w.Code != 404 || decodeObject(t, w)["error"].(map[string]any)["code"] != "not_found" {
		t.Fatal(w.Code, w.Body.String())
	}
}
