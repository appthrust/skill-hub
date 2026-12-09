package domain

import (
	"bytes"
	"io"

	"gopkg.in/yaml.v3"
)

// ParseFrontmatter reads the YAML frontmatter of a SKILL.md. Tags are
// metadata.tags. It returns a *RuleError with CodeInvalidSkill on failure.
func ParseFrontmatter(skillMD []byte) (Frontmatter, error) {
	skillMD = bytes.TrimPrefix(skillMD, []byte("\xef\xbb\xbf"))
	opening, rest, found := bytes.Cut(skillMD, []byte{'\n'})
	if !found || !delimiter(opening) {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "frontmatter must begin with ---")
	}
	for offset := 0; offset <= len(rest); {
		line, _, hasNewline := bytes.Cut(rest[offset:], []byte{'\n'})
		if delimiter(line) {
			return decodeFrontmatter(rest[:offset])
		}
		if !hasNewline {
			break
		}
		offset += len(line) + 1
	}
	return Frontmatter{}, reasonError(CodeInvalidSkill, "frontmatter must end with ---")
}

func delimiter(line []byte) bool {
	return bytes.Equal(bytes.TrimSuffix(line, []byte{'\r'}), []byte("---"))
}

func decodeFrontmatter(data []byte) (Frontmatter, error) {
	var header struct {
		Name        yaml.Node `yaml:"name"`
		Description yaml.Node `yaml:"description"`
		Metadata    yaml.Node `yaml:"metadata"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&header); err != nil {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "frontmatter must be valid YAML")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "frontmatter must be a single YAML document")
	}
	name, ok := yamlString(&header.Name)
	if !ok {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "name must be a string")
	}
	description, ok := yamlString(&header.Description)
	if !ok {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "description must be a string")
	}
	fm := Frontmatter{Name: name, Description: description, Tags: []string{}}
	if header.Metadata.Kind == 0 {
		return fm, nil
	}
	metadata := yamlValue(&header.Metadata)
	if metadata.Kind != yaml.MappingNode {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "metadata must be a mapping")
	}
	var fields struct {
		Tags yaml.Node `yaml:"tags"`
	}
	if err := metadata.Decode(&fields); err != nil {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "metadata must be a mapping")
	}
	if fields.Tags.Kind == 0 {
		return fm, nil
	}
	tags := yamlValue(&fields.Tags)
	if tags.Kind != yaml.SequenceNode {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "metadata.tags must be a list of strings")
	}
	fm.Tags = make([]string, len(tags.Content))
	for i, value := range tags.Content {
		tag, ok := yamlString(value)
		if !ok {
			return Frontmatter{}, reasonError(CodeInvalidSkill, "metadata.tags must be a list of strings")
		}
		fm.Tags[i] = tag
	}
	return fm, nil
}

func yamlValue(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

func yamlString(node *yaml.Node) (string, bool) {
	node = yamlValue(node)
	return node.Value, node.Kind == yaml.ScalarNode && node.Tag == "!!str"
}
