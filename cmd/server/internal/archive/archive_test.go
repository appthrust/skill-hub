package archive_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	skillarchive "github.com/appthrust/skill-hub/cmd/server/internal/archive"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
)

type entry struct {
	name   string
	data   []byte
	size   int64
	kind   byte
	mode   int64
	format tar.Format
}

func TestReadTarGzLayoutsAndLongNames(t *testing.T) {
	longPath := strings.Repeat("d", 99) + "/" + strings.Repeat("f", 100)
	for _, format := range []tar.Format{tar.FormatUSTAR, tar.FormatPAX, tar.FormatGNU} {
		for _, prefix := range []string{"", "demo/"} {
			t.Run(fmt.Sprintf("%s/%q", format, prefix), func(t *testing.T) {
				entries := []entry{
					{name: prefix + "scripts/", kind: tar.TypeDir, format: format},
					{name: prefix + "scripts/run", data: []byte("run"), mode: 0010, format: format},
					{name: prefix + longPath, data: []byte{0, 255}, format: format},
					{name: prefix + "SKILL.md", data: []byte("skill"), format: format},
				}
				if prefix != "" {
					entries = append(entries, entry{name: prefix, kind: tar.TypeDir, format: format})
				}
				got, err := skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, entries, 0)))
				if err != nil {
					t.Fatal(err)
				}
				want := []domain.FileContent{
					{Path: "SKILL.md", Data: []byte("skill")},
					{Path: longPath, Data: []byte{0, 255}},
					{Path: "scripts/run", Data: []byte("run"), Executable: true},
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("tree = %#v; want %#v", got, want)
				}
			})
		}
	}
}

func TestReadTarGzRejectsUnsafeEntries(t *testing.T) {
	cases := []struct {
		name    string
		entries []entry
	}{
		{"symlink", []entry{{name: "link", kind: tar.TypeSymlink}}},
		{"hardlink", []entry{{name: "link", kind: tar.TypeLink}}},
		{"device", []entry{{name: "device", kind: tar.TypeChar}}},
		{"fifo", []entry{{name: "fifo", kind: tar.TypeFifo}}},
		{"absolute", []entry{{name: "/etc/passwd"}}},
		{"parent", []entry{{name: "../outside"}}},
		{"nested parent", []entry{{name: "docs/../outside"}}},
		{"dot", []entry{{name: "./SKILL.md"}}},
		{"space", []entry{{name: "bad name"}}},
		{"backslash", []entry{{name: "docs\\file"}}},
		{"unicode", []entry{{name: "日本語"}}},
		{"empty segment", []entry{{name: "docs//file"}}},
		{"duplicate", []entry{{name: "SKILL.md"}, {name: "SKILL.md"}}},
		{"duplicate directory", []entry{{name: "docs/", kind: tar.TypeDir}, {name: "docs", kind: tar.TypeDir}}},
		{"file directory collision", []entry{{name: "docs"}, {name: "docs/", kind: tar.TypeDir}}},
		{"file ancestor", []entry{{name: "docs"}, {name: "docs/nested/file"}}},
		{"long path", []entry{{name: strings.Repeat("p", 100) + "/" + strings.Repeat("n", 100)}}},
		{"ustar unrepresentable", []entry{{name: strings.Repeat("n", 101), format: tar.FormatPAX}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// A root file prevents a common directory from being stripped.
			entries := append([]entry{{name: "README.md"}}, tc.entries...)
			_, err := skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, entries, 0)))
			assertRule(t, err, domain.CodeInvalidArchive, "reason", "")
		})
	}
}

func TestReadTarGzRejectsRegularTrailingSlash(t *testing.T) {
	// archive/tar's writer refuses this unsafe name. Produce a valid header,
	// then change its path and checksum without changing its regular type.
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	if err := tw.WriteHeader(&tar.Header{Name: "file", Mode: 0644, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	header := raw.Bytes()[:512]
	header[4] = '/'
	copy(header[148:156], "        ")
	var sum int
	for _, b := range header {
		sum += int(b)
	}
	copy(header[148:156], fmt.Sprintf("%06o\x00 ", sum))
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	if _, err := gz.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	_, err := skillarchive.ReadTarGz(bytes.NewReader(compressed.Bytes()))
	assertRule(t, err, domain.CodeInvalidArchive, "reason", "")
}

func TestReadTarGzAllowsLongParentDirectory(t *testing.T) {
	parent := strings.Repeat("p", 155)
	name := parent + "/" + strings.Repeat("n", 44)
	entries := []entry{
		{name: "SKILL.md"},
		{name: parent + "/", kind: tar.TypeDir, format: tar.FormatPAX},
		{name: name, data: []byte("long path"), format: tar.FormatPAX},
	}
	files, err := skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, entries, 0)))
	if err != nil || len(files) != 2 || files[1].Path != name {
		t.Fatalf("long parent directory: files=%#v error=%v", files, err)
	}
}

func TestReadTarGzLimits(t *testing.T) {
	t.Run("file count boundary", func(t *testing.T) {
		entries := []entry{{name: "SKILL.md"}}
		for i := 1; i < domain.MaxFiles; i++ {
			entries = append(entries, entry{name: fmt.Sprintf("file-%03d", i)})
		}
		files, err := skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, entries, 0)))
		if err != nil || len(files) != domain.MaxFiles {
			t.Fatalf("200 files: count=%d error=%v", len(files), err)
		}
		entries = append(entries, entry{name: "extra"})
		_, err = skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, entries, 0)))
		assertRule(t, err, domain.CodeTooLarge, "limit", "files")
	})
	t.Run("declared file size", func(t *testing.T) {
		// No payload exists: refusal must happen before attempting to read it.
		var out bytes.Buffer
		gz := gzip.NewWriter(&out)
		tw := tar.NewWriter(gz)
		if err := tw.WriteHeader(&tar.Header{Name: "SKILL.md", Mode: 0644, Size: domain.MaxFileBytes + 1}); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		_, err := skillarchive.ReadTarGz(bytes.NewReader(out.Bytes()))
		assertRule(t, err, domain.CodeTooLarge, "limit", "fileBytes")
	})
	t.Run("unpacked size boundary", func(t *testing.T) {
		entries := []entry{{name: "SKILL.md", size: domain.MaxFileBytes}}
		for i := 1; i < 5; i++ {
			entries = append(entries, entry{name: fmt.Sprintf("file-%d", i), size: domain.MaxFileBytes})
		}
		if _, err := skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, entries, 0))); err != nil {
			t.Fatalf("exact limit rejected: %v", err)
		}
		entries = append(entries, entry{name: "extra", size: 1})
		_, err := skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, entries, 0)))
		assertRule(t, err, domain.CodeTooLarge, "limit", "versionBytes")
	})
	t.Run("gzip bomb after tar EOF", func(t *testing.T) {
		bomb := makeArchive(t, []entry{{name: "SKILL.md"}}, 12<<20)
		r := &countingReader{r: bytes.NewReader(bomb)}
		_, err := skillarchive.ReadTarGz(r)
		assertRule(t, err, domain.CodeTooLarge, "limit", "archiveBytes")
		if r.n >= len(bomb) {
			t.Fatalf("reader consumed the whole bomb: %d bytes", r.n)
		}
	})
	t.Run("directory metadata bomb", func(t *testing.T) {
		entries := make([]entry, 13000)
		for i := range entries {
			entries[i] = entry{name: fmt.Sprintf("dir-%d/", i), kind: tar.TypeDir}
		}
		_, err := skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, entries, 0)))
		assertRule(t, err, domain.CodeTooLarge, "limit", "archiveBytes")
	})
}

func TestReadTarGzRejectsCorruption(t *testing.T) {
	good := makeArchive(t, []entry{{name: "SKILL.md", data: []byte("skill")}}, 0)
	badCRC := append([]byte(nil), good...)
	badCRC[len(badCRC)-8] ^= 1
	var understated bytes.Buffer
	gz := gzip.NewWriter(&understated)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "SKILL.md", Mode: 0644, Size: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("short")); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"not gzip":             []byte("not an archive"),
		"truncated gzip":       good[:len(good)-1],
		"checksum":             badCRC,
		"truncated file":       understated.Bytes(),
		"concatenated archive": append(append([]byte(nil), good...), good...),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := skillarchive.ReadTarGz(bytes.NewReader(data))
			assertRule(t, err, domain.CodeInvalidArchive, "reason", "")
		})
	}
}

func TestReadTarGzLeavesMissingSkillToDomain(t *testing.T) {
	got, err := skillarchive.ReadTarGz(bytes.NewReader(makeArchive(t, []entry{{name: "README.md", data: []byte("readme")}}, 0)))
	if err != nil || len(got) != 1 || got[0].Path != "README.md" {
		t.Fatalf("safe tree with missing SKILL.md = %#v, %v", got, err)
	}
}

func assertRule(t *testing.T, err error, code, key, value string) {
	t.Helper()
	var rule *domain.RuleError
	if !errors.As(err, &rule) {
		t.Fatalf("error = %v; want *domain.RuleError", err)
	}
	status := 400
	if code == domain.CodeTooLarge {
		status = 413
	}
	got, ok := rule.Details[key].(string)
	if rule.Code != code || rule.Status != status || !ok || got == "" || value != "" && got != value {
		t.Fatalf("error = %#v; want %s/%d, %s=%q", rule, code, status, key, value)
	}
}

func makeArchive(t *testing.T, entries []entry, trailingZeros int64) []byte {
	t.Helper()
	var out bytes.Buffer
	gz, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		size := e.size
		if e.data != nil {
			size = int64(len(e.data))
		}
		kind := e.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		h := &tar.Header{Name: e.name, Mode: e.mode, Size: size, Typeflag: kind, Format: e.format}
		if kind == tar.TypeLink || kind == tar.TypeSymlink {
			h.Linkname = "SKILL.md"
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.data != nil {
			if _, err := tw.Write(e.data); err != nil {
				t.Fatal(err)
			}
		} else if _, err := io.CopyN(tw, zeroReader{}, size); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(gz, zeroReader{}, trailingZeros); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

type countingReader struct {
	r io.Reader
	n int
}

func (r *countingReader) Read(p []byte) (int, error) {
	if len(p) > 32 {
		p = p[:32]
	}
	n, err := r.r.Read(p)
	r.n += n
	return n, err
}
