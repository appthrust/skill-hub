// Package artifact builds the distribution formats of a version (design D9).
// Slice B owns it.
package artifact

import "github.com/appthrust/skill-hub/cmd/server/internal/domain"

// Input is what a builder packages.
type Input struct {
	Name        string
	Revision    int
	Description string
	Files       []domain.FileContent
}

// Formats lists the registered formats in a stable order.
func Formats() []domain.ArtifactFormat { panic("not implemented") }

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
func Build(format domain.ArtifactFormat, in Input) ([]byte, error) { panic("not implemented") }

// Unpack returns the skill tree inside an artifact, sorted by path, so that
// domain.TreeDigest(Unpack(Build(f, in))) == domain.TreeDigest(in.Files).
func Unpack(format domain.ArtifactFormat, data []byte) ([]domain.FileContent, error) {
	panic("not implemented")
}

// ContentType is the media type a format is served with.
func ContentType(format domain.ArtifactFormat) string { panic("not implemented") }
