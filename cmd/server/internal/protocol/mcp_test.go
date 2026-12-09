package protocol

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
)

func testCaller() domain.Caller {
	return domain.Caller{Kind: domain.KindAgent, Person: domain.Person{Sub: "agent:test", Name: "Test"}, Permissions: []string{domain.PermRead, domain.PermPublish}}
}
func mcpRequest(h http.Handler, method, body string, caller *domain.Caller, headers http.Header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://hub.test/mcp", strings.NewReader(body))
	if caller != nil {
		r = r.WithContext(registry.WithCaller(r.Context(), *caller))
	}
	r.Header = headers
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func toolRequest(t *testing.T, h http.Handler, name string, args any, caller *domain.Caller, headers http.Header) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 7, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
	if err != nil {
		t.Fatal(err)
	}
	return mcpRequest(h, "POST", string(body), caller, headers)
}
func toolValue(t *testing.T, w *httptest.ResponseRecorder, wantError bool) map[string]any {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
	}
	rpc := decodeObject(t, w)
	if rpc["jsonrpc"] != "2.0" || rpc["id"] != float64(7) {
		t.Fatal(rpc)
	}
	result, ok := rpc["result"].(map[string]any)
	if !ok {
		t.Fatal(rpc)
	}
	failed, _ := result["isError"].(bool)
	if failed != wantError {
		t.Fatal(result)
	}
	content := result["content"].([]any)
	if len(content) != 1 || content[0].(map[string]any)["type"] != "text" {
		t.Fatal(result)
	}
	var text any
	if err := json.Unmarshal([]byte(content[0].(map[string]any)["text"].(string)), &text); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(text, result["structuredContent"]) {
		t.Fatalf("different results: %v", result)
	}
	return result["structuredContent"].(map[string]any)
}

func TestMCPMethods(t *testing.T) {
	f := newFake(t)
	h := NewMCP(f, Hub{})
	c := testCaller()
	w := mcpRequest(h, "POST", `{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`, &c, nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Mcp-Session-Id") != "" {
		t.Fatal(w.Code, w.Header())
	}
	result := decodeObject(t, w)["result"].(map[string]any)
	if result["protocolVersion"] != "2025-06-18" || !reflect.DeepEqual(result["capabilities"], map[string]any{"tools": map[string]any{}}) || !reflect.DeepEqual(result["serverInfo"], map[string]any{"name": "skill-hub", "version": "0.1.0"}) {
		t.Fatal(result)
	}
	w = mcpRequest(h, "POST", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, &c, nil)
	if w.Code != 202 || w.Body.Len() != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = mcpRequest(h, "POST", `{"jsonrpc":"2.0","id":2,"method":"ping"}`, &c, nil)
	if w.Code != 200 || !reflect.DeepEqual(decodeObject(t, w)["result"], map[string]any{}) {
		t.Fatal(w.Code, w.Body.String())
	}
	w = mcpRequest(h, "POST", `{"jsonrpc":"2.0","id":null,"method":"tools/list"}`, &c, nil)
	tools := decodeObject(t, w)["result"].(map[string]any)["tools"].([]any)
	want := map[string][]string{"search_skills": {}, "get_skill": {"name"}, "read_skill_file": {"name", "path"}, "skill_status": {"installed"}, "publish_skill": {"name", "files"}, "report_feedback": {"name", "revision", "outcome"}}
	if len(tools) != len(want) {
		t.Fatal(tools)
	}
	for _, v := range tools {
		tool := v.(map[string]any)
		name := tool["name"].(string)
		required, ok := want[name]
		if !ok {
			t.Fatal(name)
		}
		schema := tool["inputSchema"].(map[string]any)
		if schema["type"] != "object" || schema["additionalProperties"] != false {
			t.Fatal(schema)
		}
		if len(required) > 0 {
			got := schema["required"].([]any)
			if len(got) != len(required) {
				t.Fatal(schema)
			}
			for i, key := range required {
				if got[i] != key {
					t.Fatal(schema)
				}
			}
		}
		properties := schema["properties"].(map[string]any)
		switch name {
		case "search_skills":
			limit := properties["limit"].(map[string]any)
			if limit["maximum"] != float64(50) || limit["default"] != float64(20) || limit["type"] != "integer" {
				t.Fatal(limit)
			}
		case "publish_skill":
			file := properties["files"].(map[string]any)["items"].(map[string]any)
			fields := file["properties"].(map[string]any)
			if fields["executable"].(map[string]any)["type"] != "boolean" || !reflect.DeepEqual(fields["encoding"].(map[string]any)["enum"], []any{"utf-8", "base64"}) {
				t.Fatal(file)
			}
		case "skill_status":
			if properties["installed"].(map[string]any)["type"] != "array" {
				t.Fatal(schema)
			}
		case "report_feedback":
			if !reflect.DeepEqual(properties["outcome"].(map[string]any)["enum"], []any{"worked", "failed"}) {
				t.Fatal(schema)
			}
		}
	}
	w = mcpRequest(h, "GET", "", &c, nil)
	if w.Code != 405 || w.Header().Get("Allow") != "POST" {
		t.Fatal(w.Code, w.Header())
	}
	w = mcpRequest(h, "POST", `{"jsonrpc":"2.0","id":1,"method":"ping"}`, nil, nil)
	if w.Code != 401 || decodeObject(t, w)["error"].(map[string]any)["code"] != "unauthenticated" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestMCPReadTools(t *testing.T) {
	f := newFake(t)
	h := NewMCP(f, Hub{})
	c := testCaller()
	value := toolValue(t, toolRequest(t, h, "search_skills", map[string]any{"query": "demo", "tag": "tools", "limit": 12}, &c, nil), false)
	skill := value["skills"].([]any)[0].(map[string]any)
	if skill["name"] != "demo" || skill["revision"] != float64(2) || skill["deprecated"] != true || skill["digest"] != f.versions[2].Version.Digest || f.searchQuery != "demo" || f.searchTag != "tools" || f.searchLimit != 12 {
		t.Fatal(skill, f.searchQuery, f.searchTag, f.searchLimit)
	}
	toolValue(t, toolRequest(t, h, "search_skills", map[string]any{}, &c, nil), false)
	if f.searchLimit != 20 {
		t.Fatal(f.searchLimit)
	}
	value = toolValue(t, toolRequest(t, h, "get_skill", map[string]any{"name": "demo", "revision": 3}, &c, nil), false)
	if value["revision"] != float64(3) || value["review"].(map[string]any)["state"] != "pending" || value["skillMd"] != string(f.files["SKILL.md"]) || len(value["files"].([]any)) != len(f.files) {
		t.Fatal(value)
	}
	if !reflect.DeepEqual(f.fetches, []string{"3"}) || !reflect.DeepEqual(f.actors, []domain.Person{c.Person}) {
		t.Fatal(f.fetches, f.actors)
	}
	for _, tc := range []struct {
		path, encoding, content string
		executable              bool
	}{
		{"scripts/run.sh", "utf-8", string(f.files["scripts/run.sh"]), true},
		{"data.bin", "base64", base64.StdEncoding.EncodeToString(f.files["data.bin"]), false},
		{"SKILL.md", "utf-8", string(f.files["SKILL.md"]), false},
	} {
		value = toolValue(t, toolRequest(t, h, "read_skill_file", map[string]any{"name": "demo", "path": tc.path}, &c, nil), false)
		if value["path"] != tc.path || value["encoding"] != tc.encoding || value["content"] != tc.content || value["executable"] != tc.executable {
			t.Fatal(value)
		}
	}
	if !reflect.DeepEqual(f.fetches, []string{"3", "2"}) {
		t.Fatal(f.fetches)
	}
	for _, tool := range []string{"get_skill", "read_skill_file"} {
		args := map[string]any{"name": "demo"}
		if tool == "read_skill_file" {
			args["path"] = "SKILL.md"
		}
		toolValue(t, toolRequest(t, h, tool, args, &c, http.Header{"X-Skills-Update-Check": {""}}), false)
	}
	if len(f.fetches) != 2 {
		t.Fatal(f.fetches)
	}
	installed := []registry.InstalledSkill{{Name: "demo", Digest: "sha256:local"}}
	value = toolValue(t, toolRequest(t, h, "skill_status", map[string]any{"installed": installed}, &c, nil), false)
	if value["skills"].([]any)[0].(map[string]any)["state"] != "behind" || !reflect.DeepEqual(f.installed, installed) || !reflect.DeepEqual(f.caller, c) {
		t.Fatal(value, f.installed, f.caller)
	}
}

func TestMCPWriteTools(t *testing.T) {
	f := newFake(t)
	h := NewMCP(f, Hub{})
	c := testCaller()
	value := toolValue(t, toolRequest(t, h, "publish_skill", map[string]any{"name": "demo", "parent": 2, "note": "new version", "files": []any{
		map[string]any{"path": "SKILL.md", "content": "# Skill"},
		map[string]any{"path": "run.bin", "content": "/wAB", "encoding": "base64", "executable": true},
	}}, &c, nil), false)
	if value["created"] != true || value["version"].(map[string]any)["revision"] != float64(3) {
		t.Fatal(value)
	}
	if f.publish.Name != "demo" || f.publish.Parent == nil || *f.publish.Parent != 2 || f.publish.Note != "new version" || !reflect.DeepEqual(f.publish.Files, []domain.FileContent{{Path: "SKILL.md", Data: []byte("# Skill")}, {Path: "run.bin", Executable: true, Data: []byte{255, 0, 1}}}) || !reflect.DeepEqual(f.caller, c) {
		t.Fatal(f.publish)
	}
	toolValue(t, toolRequest(t, h, "publish_skill", map[string]any{"name": "new", "files": []any{}}, &c, nil), false)
	if f.publish.Parent != nil || f.publish.Note != "" {
		t.Fatal(f.publish)
	}
	value = toolValue(t, toolRequest(t, h, "report_feedback", map[string]any{"name": "demo", "revision": 2, "outcome": "worked", "note": "useful"}, &c, nil), false)
	if value["revision"] != float64(2) || value["outcome"] != "worked" || value["note"] != "useful" || !reflect.DeepEqual(f.caller, c) {
		t.Fatal(value)
	}
	value = toolValue(t, toolRequest(t, h, "publish_skill", map[string]any{"name": "demo", "files": []any{map[string]any{"path": "bad", "content": "!", "encoding": "base64"}}}, &c, nil), true)
	if value["error"].(map[string]any)["code"] != "invalid_request" {
		t.Fatal(value)
	}
}

func TestMCPRefusals(t *testing.T) {
	cases := []struct {
		name       string
		args       map[string]any
		permission string
	}{
		{"search_skills", map[string]any{}, domain.PermRead},
		{"get_skill", map[string]any{"name": "demo"}, domain.PermRead},
		{"read_skill_file", map[string]any{"name": "demo", "path": "SKILL.md"}, domain.PermRead},
		{"skill_status", map[string]any{"installed": []any{}}, domain.PermRead},
		{"publish_skill", map[string]any{"name": "demo", "files": []any{}}, domain.PermPublish},
		{"report_feedback", map[string]any{"name": "demo", "revision": 2, "outcome": "failed"}, domain.PermPublish},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			h := NewMCP(f, Hub{})
			c := testCaller()
			c.Permissions = []string{domain.PermAdmin} // No implicit permission expansion in this adapter.
			value := toolValue(t, toolRequest(t, h, tc.name, tc.args, &c, nil), true)
			if value["error"].(map[string]any)["code"] != "forbidden" || len(f.fetches) != 0 || f.caller.Person.Sub != "" {
				t.Fatal(value, f.fetches, f.caller)
			}
			c.Permissions = []string{tc.permission}
			f.failure = &domain.RuleError{Status: 409, Code: domain.CodeStaleBase, Message: "Stale parent", Details: map[string]any{"latest": nil}}
			value = toolValue(t, toolRequest(t, h, tc.name, tc.args, &c, nil), true)
			if !reflect.DeepEqual(value, map[string]any{"error": map[string]any{"code": "stale_base", "message": "Stale parent", "details": map[string]any{"latest": nil}}}) {
				t.Fatal(value)
			}
			f.failure = errors.New("sensitive database details")
			w := toolRequest(t, h, tc.name, tc.args, &c, nil)
			value = toolValue(t, w, true)
			if value["error"].(map[string]any)["code"] != "internal" || strings.Contains(w.Body.String(), "sensitive") {
				t.Fatal(w.Body.String())
			}
		})
	}
	f := newFake(t)
	c := testCaller()
	value := toolValue(t, toolRequest(t, NewMCP(f, Hub{}), "get_skill", map[string]any{"name": "demo", "revision": 4}, &c, nil), true)
	if value["error"].(map[string]any)["code"] != "gone" {
		t.Fatal(value)
	}
}

func TestMCPProtocolFaults(t *testing.T) {
	f := newFake(t)
	h := NewMCP(f, Hub{})
	c := testCaller()
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{`, -32700}, {`{} {}`, -32700}, {`null`, -32600}, {`[]`, -32600}, {`1`, -32600},
		{`{"id":1,"method":"ping"}`, -32600}, {`{"jsonrpc":"1.0","id":1,"method":"ping"}`, -32600},
		{`{"jsonrpc":"2.0","id":{},"method":"ping"}`, -32600}, {`{"jsonrpc":"2.0","id":true,"method":"ping"}`, -32600},
		{`{"jsonrpc":"2.0","id":1,"method":2}`, -32600},
		{`{"jsonrpc":"2.0","id":1,"method":"missing"}`, -32601},
		{`{"jsonrpc":"2.0","id":1,"method":"initialize"}`, -32602},
		{`{"jsonrpc":"2.0","id":1,"method":"notifications/initialized"}`, -32600},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":[]}`, -32602},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":null}`, -32602},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"next"}}`, -32602},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"unknown"}}`, -32602},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_skill","arguments":{}}}`, -32602},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_skill","arguments":null}}`, -32602},
	} {
		w := mcpRequest(h, "POST", tc.body, &c, nil)
		envelope := decodeObject(t, w)
		if envelope["error"].(map[string]any)["code"] != float64(tc.code) {
			t.Fatalf("%s: %s", tc.body, w.Body.String())
		}
		if _, ok := envelope["result"]; ok {
			t.Fatal(envelope)
		}
	}
	for _, tc := range []struct {
		name string
		args any
	}{
		{"search_skills", map[string]any{"limit": 51}}, {"search_skills", map[string]any{"limit": 0}}, {"search_skills", map[string]any{"limit": 1.5}},
		{"get_skill", map[string]any{"name": "demo", "revision": -1}}, {"get_skill", map[string]any{"name": true}},
		{"read_skill_file", map[string]any{"name": "demo"}}, {"skill_status", map[string]any{"installed": []any{map[string]any{"name": "demo"}}}},
		{"publish_skill", map[string]any{"name": "demo", "files": []any{map[string]any{"path": "file", "content": "abc", "encoding": "hex"}}}},
		{"publish_skill", map[string]any{"name": "demo", "files": []any{map[string]any{"path": "file", "content": "abc", "executable": "yes"}}}},
		{"report_feedback", map[string]any{"name": "demo", "revision": 2, "outcome": "maybe"}},
		{"search_skills", map[string]any{"unexpected": true}},
	} {
		w := toolRequest(t, h, tc.name, tc.args, &c, nil)
		if decodeObject(t, w)["error"].(map[string]any)["code"] != float64(-32602) {
			t.Fatal(tc, w.Body.String())
		}
	}
	w := mcpRequest(h, "POST", `{"jsonrpc":"2.0","method":"unknown"}`, &c, nil)
	if w.Code != 202 || w.Body.Len() != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = mcpRequest(h, "POST", strings.Repeat(" ", (8<<20)+1), &c, nil)
	if w.Code != 413 || decodeObject(t, w)["error"].(map[string]any)["code"] != float64(-32600) {
		t.Fatal(w.Code, w.Body.String())
	}
}
