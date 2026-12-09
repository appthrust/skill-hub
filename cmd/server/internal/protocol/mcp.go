package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
)

const mcpBodyLimit = 8 << 20

type mcpHandler struct{ service registry.Service }

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolResult struct {
	Content           []textContent `json:"content"`
	StructuredContent any           `json:"structuredContent"`
	IsError           bool          `json:"isError,omitempty"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func rpcFault(w http.ResponseWriter, r *http.Request, status int, id json.RawMessage, code int, message string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	writeJSON(w, r, status, rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{code, message}})
}

func (h *mcpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, r, http.StatusMethodNotAllowed, errorEnvelope{Error: errorDetail{Code: domain.CodeInvalid, Message: "Use POST"}})
		return
	}
	caller, ok := registry.CallerFrom(r.Context())
	if !ok {
		writeError(w, r, &domain.RuleError{Status: 401, Code: domain.CodeUnauthorized, Message: "Authentication required"})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mcpBodyLimit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			rpcFault(w, r, 413, nil, -32600, "Request body exceeds 8 MiB")
		} else {
			rpcFault(w, r, 400, nil, -32700, "Parse error")
		}
		return
	}
	if !json.Valid(body) {
		rpcFault(w, r, 400, nil, -32700, "Parse error")
		return
	}
	var req rpcRequest
	trimmed := bytes.TrimSpace(body)
	if trimmed[0] != '{' || json.Unmarshal(body, &req) != nil || req.JSONRPC != "2.0" || req.Method == "" || !validRPCID(req.ID) {
		rpcFault(w, r, 400, nil, -32600, "Invalid Request")
		return
	}
	params := map[string]any{}
	if len(req.Params) != 0 {
		decoder := json.NewDecoder(bytes.NewReader(req.Params))
		decoder.UseNumber()
		if decoder.Decode(&params) != nil || params == nil {
			h.fault(w, r, req, -32602, "Invalid params")
			return
		}
	}
	var result any
	switch req.Method {
	case "initialize":
		if !validInitialize(params) {
			h.fault(w, r, req, -32602, "Invalid params")
			return
		}
		result = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "skill-hub", "version": "0.1.0"}}
	case "notifications/initialized":
		if len(req.ID) != 0 {
			rpcFault(w, r, 400, req.ID, -32600, "Invalid Request")
			return
		}
		w.WriteHeader(http.StatusAccepted)
		return
	case "ping":
		result = map[string]any{}
	case "tools/list":
		if cursor, ok := params["cursor"]; ok && cursor != "" {
			h.fault(w, r, req, -32602, "Invalid params")
			return
		}
		result = map[string]any{"tools": mcpTools}
	case "tools/call":
		name, ok := params["name"].(string)
		if !ok {
			h.fault(w, r, req, -32602, "Invalid params")
			return
		}
		var definition *toolDefinition
		for i := range mcpTools {
			if mcpTools[i].Name == name {
				definition = &mcpTools[i]
				break
			}
		}
		if definition == nil {
			h.fault(w, r, req, -32602, "Unknown tool")
			return
		}
		args := map[string]any{}
		if value, exists := params["arguments"]; exists {
			args, ok = value.(map[string]any)
			if !ok {
				h.fault(w, r, req, -32602, "Invalid params")
				return
			}
		}
		if !validSchema(args, definition.InputSchema) {
			h.fault(w, r, req, -32602, "Invalid params")
			return
		}
		var value any
		var toolErr error
		if !caller.Has(definition.permission) {
			toolErr = &domain.RuleError{Status: 403, Code: domain.CodeForbidden, Message: "Permission denied"}
		} else {
			value, toolErr = h.callTool(r, caller, name, args)
		}
		if toolErr != nil {
			_, value = ruleResponse(toolErr)
		}
		text, err := json.Marshal(value)
		if err != nil {
			_, value = ruleResponse(err)
			text, _ = json.Marshal(value)
			toolErr = err
		}
		result = toolResult{Content: []textContent{{Type: "text", Text: string(text)}}, StructuredContent: value, IsError: toolErr != nil}
	default:
		h.fault(w, r, req, -32601, "Method not found")
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, r, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result})
}

func (h *mcpHandler) fault(w http.ResponseWriter, r *http.Request, req rpcRequest, code int, message string) {
	// JSON-RPC notifications never receive a response, including errors.
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	rpcFault(w, r, http.StatusBadRequest, req.ID, code, message)
}

func validRPCID(id json.RawMessage) bool {
	if len(id) == 0 {
		return true
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(id))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil {
		return false
	}
	switch value.(type) {
	case nil, string, json.Number:
		return true
	default:
		return false
	}
}

func validInitialize(params map[string]any) bool {
	version, ok := params["protocolVersion"].(string)
	if !ok || version == "" {
		return false
	}
	if _, ok := params["capabilities"].(map[string]any); !ok {
		return false
	}
	client, ok := params["clientInfo"].(map[string]any)
	if !ok {
		return false
	}
	if _, ok := client["name"].(string); !ok {
		return false
	}
	_, ok = client["version"].(string)
	return ok
}
