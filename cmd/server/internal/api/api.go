package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/appthrust/appserver-go/accesskey"
	"github.com/appthrust/appserver-go/appserver/httpx"
	"github.com/appthrust/appserver-go/appserver/identity"
	"github.com/appthrust/appserver-go/appserver/platformclient"
	"github.com/appthrust/appserver-go/appserver/requestlog"
	"github.com/appthrust/skill-hub/cmd/server/internal/bootstrap"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/protocol"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
	"github.com/appthrust/skill-hub/cmd/server/internal/store"
)

const BasePath = "/api/skill-hub/v1"

type Options struct{ PublicURL, PlatformURL, RelayURL, Version string }
type API struct {
	store     *store.Store
	service   *store.Service
	identity  *identity.Authenticator
	platform  *platformclient.Client
	workspace string
	options   Options
	mux       *http.ServeMux
	limiter   feedLimiter
}
type request struct {
	r              *http.Request
	w              http.ResponseWriter
	tx             *store.Tx
	caller         domain.Caller
	bearer, handle string
}
type endpoint func(*request) (any, int, error)
type items[T any] struct {
	Items []T `json:"items"`
}

func New(db *store.Store, auth *identity.Authenticator, platform *platformclient.Client, workspace string, options Options) *API {
	a := &API{store: db, service: store.NewService(db, workspace), identity: auth, platform: platform, workspace: workspace, options: options, mux: http.NewServeMux()}
	a.mux.HandleFunc("GET "+BasePath+"/openapi.json", func(w http.ResponseWriter, r *http.Request) { serveOpenAPI(w) })
	for _, route := range a.routes() {
		a.route(route)
	}
	a.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if _, _, _, err := a.authenticate(r, false); err != nil {
			WriteError(w, r, err)
			return
		}
		WriteError(w, r, store.NotFound())
	})
	return a
}
func Unavailable() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == BasePath+"/openapi.json" {
			serveOpenAPI(w)
			return
		}
		WriteError(w, r, &domain.RuleError{Status: 503, Code: domain.CodeUnavailable, Message: "The Skill Hub database is not available"})
	})
}
func (a *API) Service() *store.Service { return a.service }
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case strings.HasPrefix(r.URL.Path, "/feed/"):
		a.feed(w, r)
	case r.URL.Path == "/mcp":
		a.mcp(w, r)
	case r.URL.Path == "/agent-guide":
		a.guide(w, r)
	case protocol.Handles(r.URL.Path):
		a.discovery(w, r)
	default:
		a.mux.ServeHTTP(w, r)
	}
}
func (a *API) authenticate(r *http.Request, unregistered bool) (domain.Caller, string, string, error) {
	claims, bearer, err := a.identity.Authenticate(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		if errors.Is(err, identity.ErrUnavailable) {
			return domain.Caller{}, "", "", failure(503, "identity_unavailable", "The identity provider is temporarily unavailable")
		}
		log.Printf("skill-hub auth rejected: method=%s path=%q reason=%s", r.Method, SafePath(r.URL.Path), rejectionReason(err))
		return domain.Caller{}, "", "", failure(401, domain.CodeUnauthorized, "A valid bearer token is required")
	}
	c := domain.Caller{Kind: domain.KindPerson, Person: domain.Person{Sub: claims.Principal.Subject, Name: claims.Name}, Permissions: []string{}}
	var handle string
	if claims.Principal.Kind == "key" {
		if claims.Principal.Project != a.workspace || claims.Principal.KeyName == "" {
			return c, "", "", failure(401, domain.CodeUnauthorized, "A valid bearer token is required")
		}
		sub, err := accesskey.ParseSubject(claims.Principal.Subject)
		if err != nil || (sub.Kind != accesskey.SubjectUser && sub.Kind != accesskey.SubjectExternal) {
			return c, "", "", failure(403, domain.CodeKeySubject, "Only user or registered external access keys can call this API")
		}
		if sub.Kind == accesskey.SubjectUser && (sub.ID == "system" || domain.ActorKind(sub.ID) != domain.KindPerson) {
			return c, "", "", failure(403, domain.CodeKeySubject, "The access key subject is not a person")
		}
		c.KeyName = claims.Principal.KeyName
		c.Person = domain.Person{Sub: sub.ID, Name: sub.ID}
		for _, p := range claims.Principal.Scopes {
			if p == domain.PermRead || p == domain.PermPublish {
				c.Permissions = append(c.Permissions, p)
			}
		}
		if sub.Kind == accesskey.SubjectExternal {
			c.Kind = domain.KindAgent
			handle = sub.ID
		}
		err = a.service.Do(r.Context(), true, func(t *store.Tx) error {
			if c.Kind == domain.KindAgent {
				agent, e := t.AgentByHandle(handle)
				if errors.Is(e, sql.ErrNoRows) {
					if unregistered {
						return nil
					}
					return failure(403, domain.CodeKeySubject, "Register the external key with POST /agents/register")
				}
				if e != nil {
					return e
				}
				if agent.Disabled {
					return failure(403, domain.CodeKeySubject, "The access key subject is not an active registered agent")
				}
				c.Person = agent.Person()
				c.OwnerSub = agent.Owner.Sub
				return t.ObserveAgent(agent.ID)
			}
			p, e := t.Person(c.Person.Sub)
			if errors.Is(e, sql.ErrNoRows) {
				return nil
			}
			if e == nil {
				c.Person = p
			}
			return e
		})
		return c, "", handle, err
	}
	if c.Person.Name == "" {
		c.Person.Name = c.Person.Sub
	}
	if domain.ActorKind(c.Person.Sub) != domain.KindPerson || c.Person.Sub == "system" {
		return c, "", "", failure(401, domain.CodeUnauthorized, "A valid person subject is required")
	}
	c.Permissions = []string{domain.PermRead, domain.PermPublish, domain.PermReview}
	access, err := a.platform.Access(r.Context(), c.Person.Sub, bearer)
	if err != nil {
		return c, "", "", failure(503, "identity_unavailable", "The platform role is temporarily unavailable")
	}
	if !access.NotMember && access.Role == "Admin" {
		c.Permissions = append(c.Permissions, domain.PermAdmin)
	}
	err = a.service.Do(r.Context(), true, func(t *store.Tx) error { return t.UpsertPerson(c.Person) })
	return c, bearer, "", err
}
func (a *API) route(def routeDefinition) {
	a.mux.HandleFunc(def.method+" "+BasePath+def.path, func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		c, bearer, handle, err := a.authenticate(r, def.path == "/agents/register")
		if err != nil {
			WriteError(w, r, err)
			return
		}
		if def.action != "" && !domain.Can(c, def.action, domain.Target{}) {
			WriteError(w, r, store.Forbidden())
			return
		}
		s := &request{r: r, w: w, caller: c, bearer: bearer, handle: handle}
		var body any
		var status int
		err = a.service.Do(ctx, def.method != "GET" || def.path == "/workspace" || def.path == "/setup", func(t *store.Tx) error {
			s.tx = t
			s.r = r.WithContext(t.ContextWithTx())
			if def.method == http.MethodGet && c.KeyName != "" && r.PathValue("name") != "" {
				name, err := skillName(s)
				if err != nil {
					return err
				}
				if _, err := t.VisibleSkill(c, name); err != nil {
					return err
				}
			}
			var e error
			body, status, e = a.execute(s, def.handler)
			return e
		})
		if err != nil {
			WriteError(w, r, err)
			return
		}
		if replay, ok := body.(store.Replay); ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(replay.Status)
			_, _ = w.Write(replay.Body)
			return
		}
		if raw, ok := body.(fileResponse); ok {
			raw.write(w)
			return
		}
		if status == 204 {
			w.WriteHeader(status)
			return
		}
		httpx.WriteJSON(w, status, body)
	})
}
func failure(status int, code, message string) *domain.RuleError {
	return &domain.RuleError{Status: status, Code: code, Message: message}
}
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var rule *domain.RuleError
	if !errors.As(err, &rule) {
		rule = failure(503, domain.CodeUnavailable, "The Skill Hub database is not available")
	}
	if r != nil {
		if rule.Status == http.StatusUnauthorized {
			expireEdgeSession(w, r)
		}
		requestlog.SetError(r, httpx.Fail(rule.Status, rule.Code, rule.Message))
	}
	httpx.WriteJSON(w, rule.Status, map[string]any{"error": struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details,omitempty"`
	}{rule.Code, rule.Message, rule.Details}})
}
func decode(s *request, target any) error {
	media, _, err := mime.ParseMediaType(s.r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return store.Invalid("Content-Type must be application/json")
	}
	data, err := io.ReadAll(http.MaxBytesReader(s.w, s.r.Body, 256<<10))
	if err != nil {
		return store.Invalid("Request body exceeds the size limit")
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return store.Invalid("Request body must be a JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		return store.Invalid("Request body contains invalid or unknown fields")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return store.Invalid("Invalid request body")
	}
	for field, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return store.Invalid(field + " cannot be null")
		}
	}
	return nil
}
func (a *API) values() bootstrap.Values {
	return bootstrap.Values{PublicURL: a.options.PublicURL, AccessURL: a.options.PlatformURL, ProjectID: a.workspace, Version: a.options.Version}
}
func (a *API) hub(w domain.Workspace) protocol.Hub {
	return protocol.Hub{Name: w.Name, PublicURL: a.options.PublicURL, ProjectID: a.workspace}
}
func (a *API) mcp(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(405)
		return
	}
	c, _, _, err := a.authenticate(r, false)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var workspace domain.Workspace
	err = a.service.Do(r.Context(), false, func(t *store.Tx) error { var e error; workspace, e = t.Workspace(); return e })
	if err != nil {
		WriteError(w, r, err)
		return
	}
	protocol.NewMCP(a.service, a.hub(workspace)).ServeHTTP(w, r.WithContext(registry.WithCaller(r.Context(), c)))
}
func (a *API) guide(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(405)
		return
	}
	c, _, _, err := a.authenticate(r, true)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if !domain.Can(c, domain.ActionRead, domain.Target{}) && !domain.Can(c, domain.ActionPublish, domain.Target{}) {
		WriteError(w, r, store.Forbidden())
		return
	}
	data, err := bootstrap.AgentGuide(a.values())
	if err != nil {
		WriteError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	if r.Method != "HEAD" {
		_, _ = w.Write(data)
	}
}
