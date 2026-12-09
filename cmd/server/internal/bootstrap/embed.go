// Package bootstrap carries the skill the hub serves about itself (design D6)
// and the agent protocol document. The primary owns this file; slice D owns
// everything under skill-hub/ and agent-guide.md.
package bootstrap

import (
	"bytes"
	"embed"
	"io/fs"
	"sort"
	"strings"
	"text/template"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
)

//go:embed all:skill-hub agent-guide.md
var content embed.FS

// Values are the installation values Markdown files may reference as
// {{.PublicURL}} and so on. Non-Markdown files are served verbatim.
type Values struct {
	PublicURL string // https://skill-hub.<project>.<baseDomain>
	AccessURL string // origin apth access-keys exchange posts to (= PLATFORM_API_URL)
	ProjectID string
	Version   string // release version, may be empty
}

func render(name string, data []byte, v Values) ([]byte, error) {
	if !strings.HasSuffix(name, ".md") {
		return data, nil
	}
	t, err := template.New(name).Option("missingkey=error").Parse(string(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := t.Execute(&out, v); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Skill returns the bootstrap skill's tree rendered with v, sorted by path.
// Files under scripts/ are executable.
func Skill(v Values) ([]domain.FileContent, error) {
	var files []domain.FileContent
	err := fs.WalkDir(content, "skill-hub", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := content.ReadFile(p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, "skill-hub/")
		data, err = render(rel, data, v)
		if err != nil {
			return err
		}
		files = append(files, domain.FileContent{Path: rel, Executable: strings.HasPrefix(rel, "scripts/"), Data: data})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, err
}

// AgentGuide returns the agent protocol document rendered with v.
func AgentGuide(v Values) ([]byte, error) {
	data, err := content.ReadFile("agent-guide.md")
	if err != nil {
		return nil, err
	}
	return render("agent-guide.md", data, v)
}
