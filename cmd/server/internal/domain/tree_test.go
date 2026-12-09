package domain

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestIdentifiers(t *testing.T) {
	for _, group := range []struct {
		name     string
		valid    func(string) bool
		accepted []string
		rejected []string
	}{
		{"name", ValidName, []string{"a", "0", "agent-skill-1", strings.Repeat("a", 64)}, []string{"", "Upper", "under_score", "-a", "a-", "a--b", "a/b", "a\n", "日本語", strings.Repeat("a", 65)}},
		{"handle", ValidHandle, []string{"ab", "a0", "a-", strings.Repeat("a", 31)}, []string{"", "a", "0a", "Ab", "a_b", strings.Repeat("a", 32)}},
		{"tag", ValidTag, []string{"a", "0", "-", "go-cli", strings.Repeat("a", 24)}, []string{"", "A", "a_b", "a/b", strings.Repeat("a", 25)}},
		{"path", ValidPath, []string{"SKILL.md", "scripts/run.sh", ".config/test", "a/.../b", "A-Z_0.9", strings.Repeat("a", 100), strings.Repeat("a", 99) + "/" + strings.Repeat("b", 100), strings.Repeat("a", 155) + "/" + strings.Repeat("b", 44)}, []string{"", "/root", "a/", "a//b", ".", "..", "a/./b", "a/../b", "a\\b", "a b", "a:b", "a\x00b", "日本語", strings.Repeat("a", 101), strings.Repeat("a", 156) + "/" + strings.Repeat("b", 43), strings.Repeat("a", 56) + "/" + strings.Repeat("b", 100) + "/" + strings.Repeat("c", 42), strings.Repeat("a", 100) + "/" + strings.Repeat("b", 100)}},
	} {
		t.Run(group.name, func(t *testing.T) {
			for _, value := range group.accepted {
				if !group.valid(value) {
					t.Errorf("rejected valid value %q", value)
				}
			}
			for _, value := range group.rejected {
				if group.valid(value) {
					t.Errorf("accepted invalid value %q", value)
				}
			}
		})
	}
}

func TestTreeDigest(t *testing.T) {
	// These SHA-256 vectors are independent of the implementation. The full
	// manifest is constructed by hand, including modes, spacing and newlines.
	const abcHash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	const goldenManifest = abcHash + "  644  SKILL.md\n" + emptyHash + "  755  scripts/run\n"
	goldenSum := sha256.Sum256([]byte(goldenManifest))
	goldenDigest := fmt.Sprintf("sha256:%x", goldenSum)
	files := []FileContent{{Path: "scripts/run", Executable: true}, {Path: "SKILL.md", Data: []byte("abc")}}
	if got := TreeDigest(files); got != goldenDigest {
		t.Fatalf("digest = %s, want %s", got, goldenDigest)
	}
	if got := string(Manifest(files)); got != goldenManifest {
		t.Fatalf("manifest = %q, want %q", got, goldenManifest)
	}
	wantEntries := []FileEntry{{Path: "SKILL.md", Size: 3, SHA256: abcHash}, {Path: "scripts/run", Executable: true, SHA256: emptyHash}}
	if got := Entries(files); !reflect.DeepEqual(got, wantEntries) {
		t.Fatalf("entries = %#v, want %#v", got, wantEntries)
	}
	for _, tc := range []struct {
		name  string
		files []FileContent
		same  bool
	}{
		{"reordered", []FileContent{files[1], files[0]}, true},
		{"content", []FileContent{{Path: "SKILL.md", Data: []byte("abd")}, files[0]}, false},
		{"path", []FileContent{{Path: "OTHER.md", Data: []byte("abc")}, files[0]}, false},
		{"executable", []FileContent{files[1], {Path: "scripts/run"}}, false},
		{"removed", []FileContent{files[1]}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if same := TreeDigest(tc.files) == goldenDigest; same != tc.same {
				t.Fatalf("digest equality = %v, want %v", same, tc.same)
			}
		})
	}
	if files[0].Path != "scripts/run" || files[1].Path != "SKILL.md" || string(files[1].Data) != "abc" {
		t.Fatal("digest operations mutated input")
	}
}

func skillFile(description, metadata string) FileContent {
	return FileContent{Path: SkillFile, Data: []byte("---\nname: example\ndescription: " + description + "\n" + metadata + "---\n# Body\n")}
}

func TestParseFrontmatter(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		want Frontmatter
	}{
		{"simple", "---\nname: example\ndescription: Useful instructions\n---\nbody", Frontmatter{Name: "example", Description: "Useful instructions", Tags: []string{}}},
		{"bom-crlf", "\xef\xbb\xbf---\r\nname: example\r\ndescription: 日本語の説明\r\nmetadata:\r\n  tags: [go, cli]\r\n---\r\nbody", Frontmatter{Name: "example", Description: "日本語の説明", Tags: []string{"go", "cli"}}},
		{"closing-at-eof", "---\nname: example\ndescription: 'with: colon'\n---", Frontmatter{Name: "example", Description: "with: colon", Tags: []string{}}},
		{"multiline", "---\nname: example\ndescription: |-\n  first\n  second\nmetadata: {tags: []}\n---", Frontmatter{Name: "example", Description: "first\nsecond", Tags: []string{}}},
		{"unknown-fields", "---\nname: example\ndescription: text\ntags: [ignored]\nlicense: {anything: [1, true]}\nmetadata: {author: unknown}\n---", Frontmatter{Name: "example", Description: "text", Tags: []string{}}},
		{"quoted-types", "---\nname: '123'\ndescription: 'true'\nmetadata: {tags: ['123']}\n---", Frontmatter{Name: "123", Description: "true", Tags: []string{"123"}}},
		{"aliases", "---\nlabel: &label example\nname: *label\ndescription: description\nmetadata: {tags: [*label]}\n---", Frontmatter{Name: "example", Description: "description", Tags: []string{"example"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseFrontmatter([]byte(tc.text))
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("frontmatter = %#v, %v; want %#v", got, err, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		text   string
		reason string
	}{
		{"empty", "", "frontmatter must begin with ---"},
		{"body-first", "body\n---\nname: example\n---", "frontmatter must begin with ---"},
		{"leading-space", " ---\nname: example\n---", "frontmatter must begin with ---"},
		{"no-closing", "---\nname: example\ndescription: text", "frontmatter must end with ---"},
		{"malformed-yaml", "---\nname: [oops\n---", "frontmatter must be valid YAML"},
		{"root-list", "---\n- a\n---", "frontmatter must be valid YAML"},
		{"duplicate-name", "---\nname: a\nname: b\ndescription: text\n---", "frontmatter must be valid YAML"},
		{"second-document", "---\nname: example\ndescription: text\n...\nextra: doc\n---", "frontmatter must be a single YAML document"},
		{"missing-name", "---\ndescription: text\n---", "name must be a string"},
		{"number-name", "---\nname: 123\ndescription: text\n---", "name must be a string"},
		{"null-name", "---\nname: null\ndescription: text\n---", "name must be a string"},
		{"missing-description", "---\nname: example\n---", "description must be a string"},
		{"bool-description", "---\nname: example\ndescription: true\n---", "description must be a string"},
		{"list-description", "---\nname: example\ndescription: [text]\n---", "description must be a string"},
		{"metadata-scalar", "---\nname: example\ndescription: text\nmetadata: text\n---", "metadata must be a mapping"},
		{"metadata-null", "---\nname: example\ndescription: text\nmetadata: null\n---", "metadata must be a mapping"},
		{"tags-string", "---\nname: example\ndescription: text\nmetadata: {tags: go}\n---", "metadata.tags must be a list of strings"},
		{"tags-null", "---\nname: example\ndescription: text\nmetadata: {tags: null}\n---", "metadata.tags must be a list of strings"},
		{"tag-number", "---\nname: example\ndescription: text\nmetadata: {tags: [1]}\n---", "metadata.tags must be a list of strings"},
		{"tag-null", "---\nname: example\ndescription: text\nmetadata: {tags: [null]}\n---", "metadata.tags must be a list of strings"},
		{"tag-mapping", "---\nname: example\ndescription: text\nmetadata: {tags: [{name: go}]}\n---", "metadata.tags must be a list of strings"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseFrontmatter([]byte(tc.text))
			requireRuleError(t, err, 400, CodeInvalidSkill, map[string]any{"reason": tc.reason})
		})
	}
}

func TestValidateTreeRefusals(t *testing.T) {
	good := skillFile("A useful description", "metadata: {tags: [go]}\n")
	oneMiB := bytes.Repeat([]byte{'x'}, MaxFileBytes)
	totalLarge := []FileContent{good}
	for i := range 5 {
		totalLarge = append(totalLarge, FileContent{Path: fmt.Sprintf("file-%d", i), Data: oneMiB})
	}
	for _, tc := range []struct {
		name    string
		skill   string
		files   []FileContent
		status  int
		code    string
		details map[string]any
	}{
		{"too-many-files", "example", make([]FileContent, MaxFiles+1), 413, CodeTooLarge, map[string]any{"limit": "files"}},
		{"too-large-file", "example", []FileContent{good, {Path: "large", Data: make([]byte, MaxFileBytes+1)}}, 413, CodeTooLarge, map[string]any{"limit": "fileBytes"}},
		{"too-large-tree", "example", totalLarge, 413, CodeTooLarge, map[string]any{"limit": "versionBytes"}},
		{"invalid-path", "example", []FileContent{good, {Path: "../escape"}}, 400, CodeInvalidArchive, map[string]any{"reason": "invalid file path"}},
		{"non-ustar-path", "example", []FileContent{good, {Path: strings.Repeat("a", 101)}}, 400, CodeInvalidArchive, map[string]any{"reason": "invalid file path"}},
		{"duplicate", "example", []FileContent{good, good}, 400, CodeInvalidArchive, map[string]any{"reason": "duplicate file path"}},
		{"missing", "example", nil, 400, CodeInvalidSkill, map[string]any{"reason": "root SKILL.md is required"}},
		{"nested-only", "example", []FileContent{{Path: "nested/SKILL.md", Data: good.Data}}, 400, CodeInvalidSkill, map[string]any{"reason": "root SKILL.md is required"}},
		{"mismatched-name", "different", []FileContent{good}, 400, CodeInvalidSkill, map[string]any{"reason": "frontmatter name must equal the valid skill name"}},
		{"invalid-name", "bad_name", []FileContent{{Path: SkillFile, Data: bytes.ReplaceAll(good.Data, []byte("example"), []byte("bad_name"))}}, 400, CodeInvalidSkill, map[string]any{"reason": "frontmatter name must equal the valid skill name"}},
		{"no-frontmatter", "example", []FileContent{{Path: SkillFile, Data: []byte("body")}}, 400, CodeInvalidSkill, map[string]any{"reason": "frontmatter must begin with ---"}},
		{"empty-description", "example", []FileContent{skillFile("''", "")}, 400, CodeInvalidSkill, map[string]any{"reason": "description must contain 1 to 1024 characters"}},
		{"blank-description", "example", []FileContent{skillFile("'  '", "")}, 400, CodeInvalidSkill, map[string]any{"reason": "description must contain 1 to 1024 characters"}},
		{"nul-description", "example", []FileContent{skillFile(`"description\0text"`, "")}, 400, CodeInvalidSkill, map[string]any{"reason": "description must not contain NUL"}},
		{"long-description", "example", []FileContent{skillFile(strings.Repeat("界", MaxDescription+1), "")}, 400, CodeInvalidSkill, map[string]any{"reason": "description must contain 1 to 1024 characters"}},
		{"too-many-tags", "example", []FileContent{skillFile("text", "metadata: {tags: [a,b,c,d,e,f,g,h,i]}\n")}, 400, CodeInvalidSkill, map[string]any{"reason": "at most 8 tags are allowed"}},
		{"invalid-tag", "example", []FileContent{skillFile("text", "metadata: {tags: [Go]}\n")}, 400, CodeInvalidSkill, map[string]any{"reason": "invalid tag"}},
		{"case-duplicate", "example", []FileContent{good, {Path: "skill.md", Data: good.Data}}, 400, CodeInvalidArchive, map[string]any{"reason": "duplicate file path"}},
		{"ancestor-first", "example", []FileContent{good, {Path: "a"}, {Path: "a/b"}}, 400, CodeInvalidArchive, map[string]any{"reason": "file path is an ancestor of another file"}},
		{"descendant-first", "example", []FileContent{good, {Path: "a/b"}, {Path: "a"}}, 400, CodeInvalidArchive, map[string]any{"reason": "file path is an ancestor of another file"}},
		{"case-folded-ancestor", "example", []FileContent{good, {Path: "A/b/c"}, {Path: "a"}}, 400, CodeInvalidArchive, map[string]any{"reason": "file path is an ancestor of another file"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateTree(tc.skill, tc.files)
			requireRuleError(t, err, tc.status, tc.code, tc.details)
		})
	}
}

func TestValidateTreeBoundaries(t *testing.T) {
	good := skillFile(strings.Repeat("界", MaxDescription), "metadata: {tags: [a,b,c,d,e,f,g,h]}\n")
	padded := FileContent{Path: SkillFile, Data: make([]byte, MaxFileBytes)}
	copy(padded.Data, good.Data)
	for i := len(good.Data); i < len(padded.Data); i++ {
		padded.Data[i] = 'x'
	}
	maxSize := []FileContent{padded}
	for i := range 4 {
		maxSize = append(maxSize, FileContent{Path: fmt.Sprintf("file-%d", i), Data: padded.Data})
	}
	maxFiles := []FileContent{good}
	for i := range MaxFiles - 1 {
		maxFiles = append(maxFiles, FileContent{Path: fmt.Sprintf("file-%d", i)})
	}
	for _, tc := range []struct {
		name  string
		files []FileContent
	}{
		{"normal", []FileContent{good}},
		{"max-file-and-version-bytes", maxSize},
		{"max-files", maxFiles},
		{"nested-reference", []FileContent{good, {Path: "reference/SKILL.md", Data: []byte("reference")}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fm, err := ValidateTree("example", tc.files)
			if err != nil || fm.Name != "example" || fm.Description != strings.Repeat("界", MaxDescription) || len(fm.Tags) != 8 {
				t.Fatalf("ValidateTree = %#v, %v", fm, err)
			}
		})
	}
}
