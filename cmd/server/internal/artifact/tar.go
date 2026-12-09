package artifact

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"strings"
)

func buildTarGz(in Input) ([]byte, error) {
	// Pin every byte of ustar ourselves, including numeric field padding and
	// checksum spelling. No extension headers or compression library are used.
	size := 1024
	for _, file := range in.Files {
		size += 512 + (len(file.Data)+511)/512*512
	}
	gz := storedGzip{data: make([]byte, 0, size+size/65535*5+23)}
	gz.data = append(gz.data, 0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 255)
	var zeros [512]byte
	for _, file := range in.Files {
		name, prefix, ok := splitUSTAR(file.Path)
		if !ok {
			return nil, fmt.Errorf("path %q cannot be represented in ustar", file.Path)
		}
		var header [512]byte
		copy(header[0:100], name)
		mode := uint64(0644)
		if file.Executable {
			mode = 0755
		}
		octal(header[100:108], mode)
		octal(header[108:116], 0) // uid
		octal(header[116:124], 0) // gid
		octal(header[124:136], uint64(len(file.Data)))
		octal(header[136:148], 0) // Unix epoch
		copy(header[148:156], "        ")
		header[156] = '0'
		copy(header[257:263], "ustar\x00")
		copy(header[263:265], "00")
		octal(header[329:337], 0) // device major
		octal(header[337:345], 0) // device minor
		copy(header[345:500], prefix)
		var sum uint64
		for _, b := range header {
			sum += uint64(b)
		}
		octal(header[148:155], sum)
		header[155] = ' '
		gz.write(header[:])
		gz.write(file.Data)
		if remainder := len(file.Data) % 512; remainder != 0 {
			gz.write(zeros[:512-remainder])
		}
	}
	gz.write(zeros[:])
	gz.write(zeros[:])
	return gz.finish(), nil
}

func splitUSTAR(path string) (name, prefix string, ok bool) {
	if len(path) <= 100 {
		return path, "", path != ""
	}
	for i := strings.LastIndexByte(path, '/'); i > 0; i = strings.LastIndexByte(path[:i], '/') {
		if i <= 155 && len(path)-i-1 <= 100 {
			return path[i+1:], path[:i], true
		}
	}
	return "", "", false
}

// octal writes fixed-width zero-padded octal followed by NUL.
func octal(dst []byte, value uint64) {
	dst[len(dst)-1] = 0
	for i := len(dst) - 2; i >= 0; i-- {
		dst[i] = '0' + byte(value&7)
		value >>= 3
	}
}

// storedGzip implements RFC 1952 with RFC 1951 stored blocks, not flate.
// Blocks are always 65535 bytes except the final block (possibly empty),
// independent of write boundaries or Go's compression implementation.
type storedGzip struct {
	data []byte
	used int
	crc  uint32
	size uint32
}

func (g *storedGzip) write(p []byte) {
	g.crc = crc32.Update(g.crc, crc32.IEEETable, p)
	g.size += uint32(len(p))
	for len(p) > 0 {
		if g.used == 0 {
			// A full, non-final stored block. Finish patches a partial block
			// in place, avoiding an intermediate buffer and payload copy.
			g.data = append(g.data, 0, 255, 255, 0, 0)
		}
		n := min(65535-g.used, len(p))
		g.data = append(g.data, p[:n]...)
		g.used = (g.used + n) % 65535
		p = p[n:]
	}
}

func (g *storedGzip) finish() []byte {
	if g.used == 0 {
		g.data = append(g.data, 1, 0, 0, 255, 255)
	} else {
		header := g.data[len(g.data)-g.used-5:]
		header[0] = 1
		binary.LittleEndian.PutUint16(header[1:3], uint16(g.used))
		binary.LittleEndian.PutUint16(header[3:5], ^uint16(g.used))
	}
	g.data = binary.LittleEndian.AppendUint32(g.data, g.crc)
	g.data = binary.LittleEndian.AppendUint32(g.data, g.size)
	return g.data
}
