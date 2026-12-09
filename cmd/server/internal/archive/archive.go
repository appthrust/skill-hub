// Package archive reads an uploaded skill tree safely.
package archive

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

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
func ReadTarGz(r io.Reader) ([]domain.FileContent, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, invalid("invalid gzip stream")
	}
	defer gz.Close()

	// Bound the whole stream, not just file contents: tar.Next also consumes
	// extension headers, directories and padding. One MiB of framing permits
	// PAX/GNU long names without letting metadata or trailing zeros be a bomb.
	bounded := &io.LimitedReader{R: gz, N: maxTarBytes + 1}
	tr := tar.NewReader(bounded)
	files := make([]domain.FileContent, 0)
	entries := make(map[string]bool) // true for a directory
	var total int64
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, readError(bounded, err)
		}
		directory := h.Typeflag == tar.TypeDir
		if !directory && h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA {
			return nil, invalid("only regular files and directories are allowed")
		}
		name := h.Name
		if directory {
			name = strings.TrimSuffix(name, "/")
			if h.Size != 0 {
				return nil, invalid("directory has file contents")
			}
		}
		// A wrapper may itself be up to MaxPathLen bytes. Apply the tree's
		// length and ustar bounds after removing that optional wrapper.
		if len(name) > 2*domain.MaxPathLen+1 || !safePath(name) {
			return nil, invalid("invalid entry path")
		}
		if _, exists := entries[name]; exists {
			return nil, invalid("duplicate path")
		}
		entries[name] = directory
		if directory {
			continue
		}
		if len(files) == domain.MaxFiles {
			return nil, tooLarge("files")
		}
		if h.Size > domain.MaxFileBytes {
			return nil, tooLarge("fileBytes")
		}
		if h.Size > domain.MaxVersionBytes-total {
			return nil, tooLarge("versionBytes")
		}
		// tar.Reader limits actual reads to h.Size; ReadFull rejects a shorter
		// payload without allocating beyond the checked declared size.
		data := make([]byte, int(h.Size))
		if _, err := io.ReadFull(tr, data); err != nil {
			return nil, readError(bounded, err)
		}
		total += h.Size
		files = append(files, domain.FileContent{
			Path: name, Executable: h.Mode&0111 != 0, Data: data,
		})
	}

	// tar EOF precedes the gzip trailer. Finish within the same bound to
	// verify its CRC and reject concatenated archives or non-padding garbage.
	var padding [4096]byte
	trailingData := false
	for {
		n, err := bounded.Read(padding[:])
		if bounded.N == 0 {
			return nil, tooLarge("archiveBytes")
		}
		for _, b := range padding[:n] {
			trailingData = trailingData || b != 0
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, readError(bounded, err)
		}
	}
	if trailingData {
		return nil, invalid("data after tar end")
	}

	prefix := wrapper(entries)
	for name, directory := range entries {
		if prefix != "" && directory && name == strings.TrimSuffix(prefix, "/") {
			continue
		}
		name = strings.TrimPrefix(name, prefix)
		if len(name) > domain.MaxPathLen || !directory && !validTreePath(name) {
			return nil, invalid("path exceeds length or ustar limits")
		}
		// A file cannot also be an ancestor directory of another entry.
		for parent := name; ; {
			i := strings.LastIndexByte(parent, '/')
			if i < 0 {
				break
			}
			parent = parent[:i]
			if isDir, exists := entries[prefix+parent]; exists && !isDir {
				return nil, invalid("file is also a parent directory")
			}
		}
	}
	for i := range files {
		files[i].Path = strings.TrimPrefix(files[i].Path, prefix)
	}
	slices.SortFunc(files, func(a, b domain.FileContent) int {
		return strings.Compare(a.Path, b.Path)
	})
	return files, nil
}

const maxTarBytes = domain.MaxVersionBytes + 1<<20

func invalid(reason string) *domain.RuleError {
	return &domain.RuleError{
		Status: 400, Code: domain.CodeInvalidArchive, Message: "Invalid skill archive",
		Details: map[string]any{"reason": reason},
	}
}

func tooLarge(limit string) *domain.RuleError {
	return &domain.RuleError{
		Status: 413, Code: domain.CodeTooLarge, Message: "Skill archive exceeds a limit",
		Details: map[string]any{"limit": limit},
	}
}

func readError(r *io.LimitedReader, err error) error {
	if r.N == 0 || errors.Is(err, tar.ErrFieldTooLong) {
		return tooLarge("archiveBytes")
	}
	return invalid(fmt.Sprintf("invalid tar.gz stream: %v", err))
}

// safePath implements ^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$ without
// normalization, rejecting "." and ".." segments rather than cleaning them.
func safePath(name string) bool {
	for segment := range strings.SplitSeq(name, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
		for i := range len(segment) {
			c := segment[i]
			if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' ||
				'0' <= c && c <= '9' || c == '.' || c == '_' || c == '-') {
				return false
			}
		}
	}
	return true
}

func validTreePath(name string) bool {
	if len(name) > domain.MaxPathLen {
		return false
	}
	if len(name) <= 100 {
		return true
	}
	for i := range len(name) {
		if name[i] == '/' && i <= 155 && len(name)-i-1 <= 100 {
			return true
		}
	}
	return false
}

// Missing SKILL.md is a domain/frontmatter error (invalid_skill), not an
// archive error. Strip a common wrapper only when there is no root SKILL.md.
func wrapper(entries map[string]bool) string {
	if directory, exists := entries[domain.SkillFile]; exists && !directory {
		return ""
	}
	var top string
	for name, directory := range entries {
		first, _, nested := strings.Cut(name, "/")
		if !nested && !directory {
			return ""
		}
		if top == "" {
			top = first
		} else if top != first {
			return ""
		}
	}
	if top == "" {
		return ""
	}
	return top + "/"
}
