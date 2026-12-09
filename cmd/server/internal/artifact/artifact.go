// Package artifact builds the distribution formats of a version (design D9).
// Formats are registered alongside their builder, unpacker and media type.
package artifact

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	skillarchive "github.com/appthrust/skill-hub/cmd/server/internal/archive"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
)

// Input is what a builder packages.
type Input struct {
	Name        string
	Revision    int
	Description string
	Files       []domain.FileContent
}

// Formats lists the registered formats in a stable order.
func Formats() []domain.ArtifactFormat {
	formats := make([]domain.ArtifactFormat, 0, len(registered))
	for format := range registered {
		formats = append(formats, format)
	}
	slices.Sort(formats)
	return formats
}

// Build packages a version. It is pure and deterministic: the same Input gives
// the same bytes on every call and every Go release the module supports
// (entries sorted by path, mtime zero, uid/gid 0, modes 0644/0755, a fixed
// compression setting that does not depend on library defaults: tar.gz and zip
// entries are written with stored or explicitly configured deflate so a
// compress/flate change cannot alter bytes already published; see the package
// tests for the pinned golden digests).
//
//   - agentskills-tar: ustar tar.gz, files at the archive root.
//   - claude-plugin-zip: zip with .claude-plugin/plugin.json
//     {"name","version":"<revision>","description"} and skills/<name>/<path>.
//
// An unknown format is an error.
func Build(format domain.ArtifactFormat, in Input) ([]byte, error) {
	codec, ok := registered[format]
	if !ok {
		return nil, fmt.Errorf("unknown artifact format %q", format)
	}
	// Sorting must not mutate the caller's tree. The file bytes stay shared.
	in.Files = slices.Clone(in.Files)
	slices.SortFunc(in.Files, func(a, b domain.FileContent) int {
		return strings.Compare(a.Path, b.Path)
	})
	return codec.build(in)
}

// Unpack returns the skill tree inside an artifact, sorted by path, so that
// domain.TreeDigest(Unpack(Build(f, in))) == domain.TreeDigest(in.Files).
func Unpack(format domain.ArtifactFormat, data []byte) ([]domain.FileContent, error) {
	codec, ok := registered[format]
	if !ok {
		return nil, fmt.Errorf("unknown artifact format %q", format)
	}
	return codec.unpack(data)
}

// ContentType is the media type a format is served with.
func ContentType(format domain.ArtifactFormat) string {
	return registered[format].contentType
}

type codec struct {
	contentType string
	build       func(Input) ([]byte, error)
	unpack      func([]byte) ([]domain.FileContent, error)
}

var registered = map[domain.ArtifactFormat]codec{
	domain.FormatAgentSkillsTar: {
		contentType: "application/gzip",
		build:       buildTarGz,
		unpack: func(data []byte) ([]domain.FileContent, error) {
			return skillarchive.ReadTarGz(bytes.NewReader(data))
		},
	},
	domain.FormatClaudePluginZip: {
		contentType: "application/zip",
		build:       buildPluginZip,
		unpack:      unpackPluginZip,
	},
}
