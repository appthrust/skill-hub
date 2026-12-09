// Package archive reads an uploaded skill tree safely. Slice B owns it.
package archive

import (
	"io"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
)

// ReadTarGz reads a gzip-compressed tar of one skill tree.
//
// SKILL.md is at the archive root, or every entry sits under one common
// top-level directory, which is stripped. Only regular files and directories
// are accepted: a symlink, hardlink, device or other entry type, an absolute
// path, a ".." segment, a path domain.ValidPath refuses or a duplicate path is
// a *domain.RuleError with CodeInvalidArchive. Exceeding domain.MaxFiles,
// MaxFileBytes or MaxVersionBytes (unpacked; the reader stops reading as soon
// as a bound is passed) is CodeTooLarge. A file is Executable when any execute
// bit is set. PAX/GNU long names are supported. The result is sorted by path.
func ReadTarGz(r io.Reader) ([]domain.FileContent, error) { panic("not implemented") }
