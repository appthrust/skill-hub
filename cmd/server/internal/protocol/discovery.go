package protocol

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
)

const agentSkillsPath = "/.well-known/agent-skills/"
const legacySkillsPath = "/.well-known/skills/"

// Routes retain the original path: cleaning it would turn a traversal into a
// different, valid request. The registry validates names and file paths.
type discoveryRoute struct {
	kind, name, file string
	revision         string
	legacy           bool
}

func parseRoute(path string) discoveryRoute {
	switch path {
	case agentSkillsPath + "index.json":
		return discoveryRoute{kind: "index"}
	case legacySkillsPath + "index.json":
		return discoveryRoute{kind: "index", legacy: true}
	case "/claude/marketplace.json":
		return discoveryRoute{kind: "marketplace"}
	case "/llms.txt":
		return discoveryRoute{kind: "llms"}
	}
	for _, prefix := range []string{agentSkillsPath, legacySkillsPath, "/claude/plugins/"} {
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		name, file, ok := strings.Cut(rest, "/")
		if !ok || name == "" || file == "" {
			return discoveryRoute{}
		}
		route := discoveryRoute{kind: "file", name: name, file: file, legacy: prefix == legacySkillsPath}
		suffix := ".tar.gz"
		if prefix == "/claude/plugins/" {
			suffix = ".zip"
		}
		if revision, ok := strings.CutSuffix(file, suffix); ok && digits(revision) && !route.legacy {
			route.kind, route.revision = "tar", revision
			if prefix == "/claude/plugins/" {
				route.kind = "zip"
			}
		} else if prefix == "/claude/plugins/" {
			return discoveryRoute{}
		}
		return route
	}
	return discoveryRoute{}
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (d *Discovery) serve(w http.ResponseWriter, r *http.Request, m Mount, subpath string) error {
	route := parseRoute(subpath)
	switch route.kind {
	case "index", "marketplace", "llms":
		return d.catalog(w, r, m, route)
	case "file", "tar", "zip":
		q := domain.Qualifier{}
		if route.revision != "" {
			rev, err := strconv.Atoi(route.revision)
			if err != nil || rev < 1 {
				return notFound()
			}
			if m.Qualifiers {
				q.Revision = rev
			}
		} else if m.Qualifiers && !route.legacy {
			var err error
			q, err = queryQualifier(r.URL.RawQuery)
			if err != nil {
				return err
			}
		}
		item, err := d.reader.Resolve(r.Context(), m.Selection, route.name, q)
		if err != nil {
			return err
		}
		// A feed never resolves the explicitly named revision: this both prevents
		// pending downloads and hides whether a non-stable version is gone.
		if route.revision != "" && !m.Qualifiers {
			rev, _ := strconv.Atoi(route.revision)
			if item.Version.Revision != rev {
				return notFound()
			}
		}
		var body []byte
		var contentType string
		if route.kind == "file" {
			_, body, err = d.reader.File(r.Context(), item.Version.ID, route.file)
			contentType = fileContentType(route.file, body)
		} else {
			format := domain.FormatAgentSkillsTar
			contentType = "application/gzip"
			if route.kind == "zip" {
				format = domain.FormatClaudePluginZip
				contentType = "application/zip"
			}
			_, body, err = d.reader.Artifact(r.Context(), item.Version.ID, format)
		}
		if err != nil {
			return err
		}
		if route.kind != "file" || route.file == domain.SkillFile {
			if err := recordFetch(d.reader, r, item.Version.ID, m.Actor); err != nil {
				return err
			}
		}
		w.Header().Set("Skill-Hub-Revision", strconv.Itoa(item.Version.Revision))
		w.Header().Set("Skill-Hub-Digest", item.Version.Digest)
		w.Header().Set("Skill-Hub-Review", item.Version.Review.State)
		if route.kind == "file" {
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Content-Type-Options", "nosniff")
		} else {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		}
		writeBody(w, r, http.StatusOK, contentType, body)
		return nil
	default:
		return notFound()
	}
}

func queryQualifier(raw string) (domain.Qualifier, error) {
	q := domain.Qualifier{}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return q, invalidRequest("Invalid query")
	}
	if channels, ok := values["channel"]; ok {
		if len(channels) != 1 || (channels[0] != "stable" && channels[0] != "latest") {
			return q, invalidRequest("Invalid channel")
		}
		q.Latest = channels[0] == "latest"
	}
	if revisions, ok := values["rev"]; ok {
		if len(revisions) != 1 || values.Has("channel") || !digits(revisions[0]) {
			return q, invalidRequest("Invalid revision qualifier")
		}
		q.Revision, err = strconv.Atoi(revisions[0])
		if err != nil || q.Revision < 1 {
			return q, invalidRequest("Invalid revision qualifier")
		}
	}
	return q, nil
}

func fileContentType(path string, data []byte) string {
	if strings.HasSuffix(strings.ToLower(path), ".md") {
		return "text/markdown; charset=utf-8"
	}
	if utf8.Valid(data) {
		// NUL and binary control bytes are valid UTF-8 but are not text.
		text := true
		for _, b := range data {
			if (b < 0x20 && b != '\t' && b != '\n' && b != '\r' && b != '\f') || b == 0x7f {
				text = false
				break
			}
		}
		if text {
			return "text/plain; charset=utf-8"
		}
	}
	return "application/octet-stream"
}

type archiveEntry struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Digest      string `json:"digest"`
}

type legacyEntry struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Files       []string `json:"files"`
}

type pluginEntry struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Version     string       `json:"version"`
	Source      pluginSource `json:"source"`
}

type pluginSource struct {
	Source string `json:"source"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

func (d *Discovery) catalog(w http.ResponseWriter, r *http.Request, m Mount, route discoveryRoute) error {
	items, err := d.reader.List(r.Context(), m.Selection)
	if err != nil {
		return err
	}
	var response any
	switch route.kind {
	case "index":
		if route.legacy {
			entries := make([]legacyEntry, 0, len(items))
			for _, item := range items {
				files := make([]string, 0, len(item.Version.Files))
				for _, file := range item.Version.Files {
					files = append(files, file.Path)
				}
				entries = append(entries, legacyEntry{item.Skill.Name, item.Version.Description, files})
			}
			response = struct {
				Skills []legacyEntry `json:"skills"`
			}{entries}
		} else {
			entries := make([]archiveEntry, 0, len(items))
			for _, item := range items {
				ref, _, err := d.reader.Artifact(r.Context(), item.Version.ID, domain.FormatAgentSkillsTar)
				if err != nil {
					return err
				}
				entries = append(entries, archiveEntry{item.Skill.Name, "archive", item.Version.Description, fmt.Sprintf("%s/%d.tar.gz", item.Skill.Name, item.Version.Revision), "sha256:" + ref.SHA256})
			}
			response = struct {
				Schema string         `json:"$schema"`
				Skills []archiveEntry `json:"skills"`
			}{"https://schemas.agentskills.io/discovery/0.2.0/schema.json", entries}
		}
	case "marketplace":
		plugins := make([]pluginEntry, 0, len(items))
		for _, item := range items {
			ref, _, err := d.reader.Artifact(r.Context(), item.Version.ID, domain.FormatClaudePluginZip)
			if err != nil {
				return err
			}
			plugins = append(plugins, pluginEntry{item.Skill.Name, item.Version.Description, strconv.Itoa(item.Version.Revision), pluginSource{"archive", fmt.Sprintf("%s/claude/plugins/%s/%d.zip", m.BaseURL, item.Skill.Name, item.Version.Revision), ref.SHA256}})
		}
		response = map[string]any{"name": "skill-hub", "owner": map[string]string{"name": d.hub.Name}, "plugins": plugins}
	case "llms":
		var body strings.Builder
		fmt.Fprintf(&body, "# Skill Hub\n\n%s's registry of agent skills, reviewed by people.\n\n## Getting started\n\nInstall the [skill-hub bootstrap skill](%s%sskill-hub/SKILL.md) and follow its instructions to publish and fetch skills.\n", markdownText(d.hub.Name), m.BaseURL, agentSkillsPath)
		groups := make(map[string][]string)
		for _, item := range items {
			tag := "Other"
			if len(item.Version.Tags) > 0 {
				tag = item.Version.Tags[0]
			}
			groups[tag] = append(groups[tag], fmt.Sprintf("- [%s](%s%s%s/SKILL.md): %s\n", item.Skill.Name, m.BaseURL, agentSkillsPath, item.Skill.Name, markdownText(item.Version.Description)))
		}
		tags := make([]string, 0, len(groups))
		for tag := range groups {
			tags = append(tags, tag)
		}
		sort.Strings(tags)
		for _, tag := range tags {
			fmt.Fprintf(&body, "\n## %s\n\n", markdownText(tag))
			for _, entry := range groups[tag] {
				body.WriteString(entry)
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		writeBody(w, r, http.StatusOK, "text/markdown; charset=utf-8", []byte(body.String()))
		return nil
	}
	body, err := json.Marshal(response)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-cache")
	if route.kind == "index" && !route.legacy {
		etag := fmt.Sprintf(`"%x"`, sha256.Sum256(body))
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Type", "application/json")
		for _, line := range r.Header.Values("If-None-Match") {
			for _, candidate := range strings.Split(line, ",") {
				candidate = strings.TrimSpace(candidate)
				if candidate == "*" || strings.TrimPrefix(candidate, "W/") == etag {
					w.WriteHeader(http.StatusNotModified)
					return nil
				}
			}
		}
	}
	writeBody(w, r, http.StatusOK, "application/json", body)
	return nil
}

func markdownText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;", "#", "\\#", "`", "\\`").Replace(s)
}
