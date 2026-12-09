package protocol

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
)

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	permission  string
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}
func stringSchema() map[string]any   { return map[string]any{"type": "string"} }
func revisionSchema() map[string]any { return map[string]any{"type": "integer", "minimum": 1} }
func arraySchema(items map[string]any) map[string]any {
	return map[string]any{"type": "array", "items": items}
}

// Immutable protocol descriptions; no sessions or registry data are cached.
var mcpTools = []toolDefinition{
	{"search_skills", "Search stable skills by text and tag.", objectSchema(map[string]any{
		"query": stringSchema(), "tag": stringSchema(), "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 50, "default": 20},
	}), domain.PermRead},
	{"get_skill", "Get a skill's metadata and SKILL.md.", objectSchema(map[string]any{
		"name": stringSchema(), "revision": revisionSchema(),
	}, "name"), domain.PermRead},
	{"read_skill_file", "Read a file from a skill version.", objectSchema(map[string]any{
		"name": stringSchema(), "path": stringSchema(), "revision": revisionSchema(),
	}, "name", "path"), domain.PermRead},
	{"skill_status", "Compare installed tree digests with the hub.", objectSchema(map[string]any{
		"installed": arraySchema(objectSchema(map[string]any{"name": stringSchema(), "digest": stringSchema()}, "name", "digest")),
	}, "installed"), domain.PermRead},
	{"publish_skill", "Publish a complete skill tree for review.", objectSchema(map[string]any{
		"name": stringSchema(), "parent": revisionSchema(), "note": stringSchema(),
		"files": arraySchema(objectSchema(map[string]any{
			"path": stringSchema(), "content": stringSchema(), "executable": map[string]any{"type": "boolean", "default": false},
			"encoding": map[string]any{"type": "string", "enum": []string{"utf-8", "base64"}, "default": "utf-8"},
		}, "path", "content")),
	}, "name", "files"), domain.PermPublish},
	{"report_feedback", "Report whether a skill version worked.", objectSchema(map[string]any{
		"name": stringSchema(), "revision": revisionSchema(), "outcome": map[string]any{"type": "string", "enum": []string{"worked", "failed"}}, "note": stringSchema(),
	}, "name", "revision", "outcome"), domain.PermPublish},
}

// Validate the same JSON Schema subset tools/list advertises, before dispatch.
// Domain constraints (paths, names, limits and lifecycle) remain the service's.
func validSchema(value any, schema map[string]any) bool {
	switch schema["type"] {
	case "object":
		object, ok := value.(map[string]any)
		if !ok {
			return false
		}
		properties := schema["properties"].(map[string]any)
		if required, ok := schema["required"].([]string); ok {
			for _, key := range required {
				if _, ok := object[key]; !ok {
					return false
				}
			}
		}
		for key, v := range object {
			child, ok := properties[key].(map[string]any)
			if !ok || !validSchema(v, child) {
				return false
			}
		}
	case "array":
		array, ok := value.([]any)
		if !ok {
			return false
		}
		for _, v := range array {
			if !validSchema(v, schema["items"].(map[string]any)) {
				return false
			}
		}
	case "string":
		s, ok := value.(string)
		if !ok {
			return false
		}
		if enum, ok := schema["enum"].([]string); ok {
			for _, candidate := range enum {
				if s == candidate {
					return true
				}
			}
			return false
		}
	case "integer":
		n, ok := value.(json.Number)
		if !ok {
			return false
		}
		integer, err := strconv.Atoi(string(n))
		if err != nil {
			return false
		}
		if min, ok := schema["minimum"].(int); ok && integer < min {
			return false
		}
		if max, ok := schema["maximum"].(int); ok && integer > max {
			return false
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return false
		}
	default:
		return false
	}
	return true
}

func argString(args map[string]any, key string) string { s, _ := args[key].(string); return s }
func argInt(args map[string]any, key string) int {
	n, _ := args[key].(json.Number)
	i, _ := strconv.Atoi(string(n))
	return i
}

func (h *mcpHandler) callTool(r *http.Request, caller domain.Caller, name string, args map[string]any) (any, error) {
	ctx := r.Context()
	sel := domain.FeedSelector{All: true}
	switch name {
	case "search_skills":
		limit := 20
		if _, ok := args["limit"]; ok {
			limit = argInt(args, "limit")
		}
		items, err := h.service.Search(ctx, sel, argString(args, "query"), argString(args, "tag"), limit)
		if err != nil {
			return nil, err
		}
		skills := make([]map[string]any, 0, len(items))
		for _, item := range items {
			skills = append(skills, map[string]any{"name": item.Skill.Name, "description": item.Version.Description, "tags": nonNil(item.Version.Tags), "revision": item.Version.Revision, "digest": item.Version.Digest, "deprecated": item.Skill.Status == domain.StatusDeprecated})
		}
		return map[string]any{"skills": skills}, nil
	case "get_skill", "read_skill_file":
		item, err := h.service.Resolve(ctx, sel, argString(args, "name"), domain.Qualifier{Revision: argInt(args, "revision")})
		if err != nil {
			return nil, err
		}
		path := domain.SkillFile
		if name == "read_skill_file" {
			path = argString(args, "path")
		}
		file, data, err := h.service.File(ctx, item.Version.ID, path)
		if err != nil {
			return nil, err
		}
		if path == domain.SkillFile {
			if err := recordFetch(h.service, r, item.Version.ID, caller.Person); err != nil {
				return nil, err
			}
		}
		if name == "get_skill" {
			return map[string]any{"name": item.Skill.Name, "description": item.Version.Description, "tags": nonNil(item.Version.Tags), "revision": item.Version.Revision, "digest": item.Version.Digest, "review": item.Version.Review, "files": nonNil(item.Version.Files), "skillMd": string(data)}, nil
		}
		encoding, content := "utf-8", ""
		if utf8.Valid(data) {
			content = string(data)
		} else {
			encoding = "base64"
			content = base64.StdEncoding.EncodeToString(data)
		}
		return map[string]any{"path": file.Path, "executable": file.Executable, "encoding": encoding, "content": content}, nil
	case "skill_status":
		input := args["installed"].([]any)
		installed := make([]registry.InstalledSkill, 0, len(input))
		for _, value := range input {
			skill := value.(map[string]any)
			installed = append(installed, registry.InstalledSkill{Name: argString(skill, "name"), Digest: argString(skill, "digest")})
		}
		skills, err := h.service.Status(ctx, caller, installed)
		return map[string]any{"skills": nonNil(skills)}, err
	case "publish_skill":
		req := registry.PublishRequest{Name: argString(args, "name"), Note: argString(args, "note")}
		if _, ok := args["parent"]; ok {
			parent := argInt(args, "parent")
			req.Parent = &parent
		}
		input := args["files"].([]any)
		req.Files = make([]domain.FileContent, 0, len(input))
		for _, value := range input {
			file := value.(map[string]any)
			content := argString(file, "content")
			var data []byte
			if argString(file, "encoding") == "base64" {
				var err error
				data, err = base64.StdEncoding.DecodeString(content)
				if err != nil {
					return nil, invalidRequest("Invalid base64 file content")
				}
			} else {
				data = []byte(content)
			}
			executable, _ := file["executable"].(bool)
			req.Files = append(req.Files, domain.FileContent{Path: argString(file, "path"), Executable: executable, Data: data})
		}
		version, created, err := h.service.Publish(ctx, caller, req)
		return map[string]any{"created": created, "version": version}, err
	case "report_feedback":
		return h.service.Feedback(ctx, caller, argString(args, "name"), argInt(args, "revision"), argString(args, "outcome"), argString(args, "note"))
	default:
		return nil, fmt.Errorf("unknown tool")
	}
}

func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
