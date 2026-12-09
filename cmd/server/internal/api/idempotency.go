package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/appthrust/skill-hub/cmd/server/internal/store"
)

func (a *API) execute(s *request, fn endpoint) (any, int, error) {
	key := s.r.Header.Get("Idempotency-Key")
	path := strings.TrimPrefix(s.r.URL.Path, BasePath)
	if key == "" || s.r.Method == http.MethodGet || s.r.Method == http.MethodHead || path == "/agents/register" || path == "/feeds" || strings.HasSuffix(path, "/versions") {
		return fn(s)
	}
	if !utf8.ValidString(key) || len(key) > 128 || strings.TrimSpace(key) == "" {
		return nil, 0, store.Invalid("Idempotency-Key must contain 1 to 128 characters")
	}
	data, err := io.ReadAll(http.MaxBytesReader(s.w, s.r.Body, 256<<10))
	if err != nil {
		return nil, 0, store.Invalid("Request body exceeds the size limit")
	}
	s.r.Body = io.NopCloser(bytes.NewReader(data))
	hash := sha256.New()
	for _, part := range []string{s.r.Method, s.r.URL.RequestURI(), s.r.Header.Get("Content-Type")} {
		_, _ = io.WriteString(hash, part)
		_, _ = hash.Write([]byte{0})
	}
	_, _ = hash.Write(data)
	fingerprint := hash.Sum(nil)
	cached, err := s.tx.Idempotency(s.caller.Person.Sub, key, fingerprint)
	if err != nil {
		return nil, 0, err
	}
	if cached != nil {
		return *cached, cached.Status, nil
	}
	var body any
	var status int
	err = s.tx.ResponseAttempt(func() error { var e error; body, status, e = fn(s); return e })
	response := store.Replay{Status: status, Body: []byte{}}
	if err != nil {
		capture := &responseCapture{header: http.Header{}}
		WriteError(capture, s.r, err)
		response.Status = capture.status
		response.Body = capture.Bytes()
	} else if status != 204 {
		response.Body, err = json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		response.Body = append(response.Body, '\n')
	}
	if err := s.tx.SaveIdempotency(s.caller.Person.Sub, key, fingerprint, response); err != nil {
		return nil, 0, err
	}
	return response, response.Status, nil
}

type responseCapture struct {
	bytes.Buffer
	header http.Header
	status int
}

func (w *responseCapture) Header() http.Header    { return w.header }
func (w *responseCapture) WriteHeader(status int) { w.status = status }
