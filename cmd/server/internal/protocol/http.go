package protocol

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
)

type errorDetail struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type errorEnvelope struct {
	Error errorDetail `json:"error"`
}

func ruleResponse(err error) (int, errorEnvelope) {
	var rule *domain.RuleError
	if errors.As(err, &rule) {
		return rule.Status, errorEnvelope{errorDetail{rule.Code, rule.Message, rule.Details}}
	}
	return http.StatusInternalServerError, errorEnvelope{Error: errorDetail{Code: "internal", Message: "Internal server error"}}
}

func notFound() error {
	return &domain.RuleError{Status: http.StatusNotFound, Code: domain.CodeNotFound, Message: "Not found"}
}
func invalidRequest(message string) error {
	return &domain.RuleError{Status: http.StatusBadRequest, Code: domain.CodeInvalid, Message: message}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, body := ruleResponse(err)
	writeJSON(w, r, status, body)
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		status = http.StatusInternalServerError
		body = []byte(`{"error":{"code":"internal","message":"Internal server error"}}`)
	}
	writeBody(w, r, status, "application/json", body)
}

func writeBody(w http.ResponseWriter, r *http.Request, status int, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func recordFetch(reader registry.Reader, r *http.Request, versionID string, actor domain.Person) error {
	if r.Method == http.MethodHead {
		return nil
	}
	// Presence, including an empty header value, marks an update check.
	if _, ok := r.Header[http.CanonicalHeaderKey("X-Skills-Update-Check")]; ok {
		return nil
	}
	return reader.RecordFetch(r.Context(), versionID, actor)
}
