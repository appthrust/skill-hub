// Package protocol holds the adapters that present the registry to existing
// clients (design D5, D9, "HTTP surface"). Slice G owns it. Adapters hold no
// state and import only registry, domain and the standard library.
package protocol

import (
	"net/http"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
)

// Hub is the installation-wide information adapters render.
type Hub struct {
	Name      string // workspace name, the marketplace owner
	PublicURL string // app origin, no trailing slash
	ProjectID string
}

// Mount is one entrance to the discovery routes (design "HTTP surface",
// mount table). The API authenticates the request (bearer or feed token) and
// then calls Discovery.Serve with the mount it resolved.
type Mount struct {
	// BaseURL is the absolute URL the mount's routes hang under, no trailing
	// slash: the app origin, or the relay URL including the feed token.
	// Absolute links (marketplace.json, llms.txt) are built from it.
	BaseURL   string
	Selection domain.FeedSelector
	// Qualifiers allows ?channel=latest and ?rev=<n>; a feed mount ignores them.
	Qualifiers bool
	// Actor is recorded for fetches.
	Actor domain.Person
}

// Discovery serves, relative to a mount:
//
//	GET /.well-known/agent-skills/index.json
//	GET /.well-known/agent-skills/{name}/{revision}.tar.gz
//	GET /.well-known/agent-skills/{name}/{file...}
//	GET /.well-known/skills/index.json
//	GET /.well-known/skills/{name}/{file...}
//	GET /claude/marketplace.json
//	GET /claude/plugins/{name}/{revision}.zip
//	GET /llms.txt
//
// HEAD is answered for every GET. Anything else under the mount is 404.
type Discovery struct {
	reader registry.Reader
	hub    Hub
}

// NewDiscovery builds the adapter set over a reader.
func NewDiscovery(reader registry.Reader, hub Hub) *Discovery {
	return &Discovery{reader: reader, hub: hub}
}

// Serve answers one request. subpath is the request path relative to the
// mount and starts with "/".
func (d *Discovery) Serve(w http.ResponseWriter, r *http.Request, m Mount, subpath string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, r, notFound())
		return
	}
	if err := d.serve(w, r, m, subpath); err != nil {
		writeError(w, r, err)
	}
}

// Handles reports whether subpath is one of the discovery routes, so the API
// can route without knowing them.
func Handles(subpath string) bool {
	route := parseRoute(subpath)
	return route.kind != ""
}

// NewMCP serves MCP over Streamable HTTP (POST, stateless, JSON responses,
// tools only) at whatever path it is mounted on. The caller is
// registry.CallerFrom(r.Context()); a request without one is 401.
func NewMCP(service registry.Service, hub Hub) http.Handler {
	return &mcpHandler{service: service}
}
