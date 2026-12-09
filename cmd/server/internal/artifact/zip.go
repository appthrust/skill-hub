package artifact

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
)

type pluginManifest struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

const pluginManifestPath = ".claude-plugin/plugin.json"

func buildPluginZip(in Input) ([]byte, error) {
	manifest, err := json.Marshal(pluginManifest{
		Name: in.Name, Version: strconv.Itoa(in.Revision), Description: in.Description,
	})
	if err != nil {
		return nil, err
	}
	manifest = append(manifest, '\n')
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	// The manifest sorts before skills/, and Build has sorted the skill files.
	if err := writeZipFile(zw, pluginManifestPath, manifest, false); err != nil {
		return nil, err
	}
	for _, file := range in.Files {
		if err := writeZipFile(zw, "skills/"+in.Name+"/"+file.Path, file.Data, file.Executable); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func writeZipFile(zw *zip.Writer, name string, data []byte, executable bool) error {
	mode := uint32(0100644)
	if executable {
		mode = 0100755
	}
	// CreateRaw avoids data descriptors, timestamp extras and compression.
	// DOS's first representable date is 1980-01-01; no wall-clock fields leak.
	h := &zip.FileHeader{
		Name: name, Method: zip.Store, CreatorVersion: 3<<8 | 20, ReaderVersion: 20,
		ModifiedDate: 1<<5 | 1, ModifiedTime: 0, ExternalAttrs: mode << 16,
		CRC32: crc32.ChecksumIEEE(data), CompressedSize64: uint64(len(data)),
		UncompressedSize64: uint64(len(data)),
	}
	w, err := zw.CreateRaw(h)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func unpackPluginZip(data []byte) ([]domain.FileContent, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("invalid plugin zip: %w", err)
	}
	if len(zr.File) > domain.MaxFiles+1 {
		return nil, fmt.Errorf("plugin zip exceeds file count limit")
	}
	var manifest pluginManifest
	var manifestFound bool
	for _, f := range zr.File {
		if f.Name != pluginManifestPath {
			continue
		}
		if manifestFound {
			return nil, fmt.Errorf("duplicate plugin manifest")
		}
		manifestFound = true
		body, err := readZipFile(f)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &manifest); err != nil {
			return nil, fmt.Errorf("invalid plugin manifest: %w", err)
		}
	}
	if !manifestFound || manifest.Name == "" || manifest.Name == "." || manifest.Name == ".." || strings.ContainsAny(manifest.Name, "/\\") {
		return nil, fmt.Errorf("missing or invalid plugin manifest name")
	}
	prefix := "skills/" + manifest.Name + "/"
	files := make([]domain.FileContent, 0, len(zr.File)-1)
	seen := make(map[string]bool)
	var total uint64
	for _, f := range zr.File {
		if f.Name == pluginManifestPath {
			continue
		}
		name, ok := strings.CutPrefix(f.Name, prefix)
		if !ok || name == "" || name == "." || name == ".." || path.Clean(name) != name || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
			return nil, fmt.Errorf("invalid plugin skill path %q", f.Name)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate plugin skill path %q", name)
		}
		seen[name] = true
		if f.UncompressedSize64 > domain.MaxVersionBytes-total {
			return nil, fmt.Errorf("plugin zip exceeds unpacked size limit")
		}
		body, err := readZipFile(f)
		if err != nil {
			return nil, err
		}
		total += uint64(len(body))
		files = append(files, domain.FileContent{Path: name, Data: body, Executable: f.Mode().Perm()&0111 != 0})
	}
	slices.SortFunc(files, func(a, b domain.FileContent) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	if !f.Mode().IsRegular() {
		return nil, fmt.Errorf("plugin zip contains non-regular entry %q", f.Name)
	}
	if f.UncompressedSize64 > domain.MaxFileBytes {
		return nil, fmt.Errorf("plugin zip exceeds per-file size limit")
	}
	r, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("open plugin file: %w", err)
	}
	defer r.Close()
	body := make([]byte, int(f.UncompressedSize64))
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, fmt.Errorf("read plugin file: %w", err)
	}
	// Read through EOF to verify the CRC, even if ReadFull ended exactly at
	// the declared length, and detect an understated uncompressed size.
	var extra [1]byte
	if n, err := r.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("invalid plugin file size or checksum: %q", f.Name)
	}
	return body, nil
}
