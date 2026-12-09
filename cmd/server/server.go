package main

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/appthrust/appserver-go/appserver/httpx"
	"github.com/appthrust/appserver-go/appserver/identity"
	"github.com/appthrust/appserver-go/appserver/launcher"
	"github.com/appthrust/appserver-go/appserver/pending"
	"github.com/appthrust/appserver-go/appserver/platformclient"
	"github.com/appthrust/appserver-go/appserver/platformenv"
	"github.com/appthrust/appserver-go/appserver/releaseidentity"
	"github.com/appthrust/appserver-go/appserver/requestlog"
	"github.com/appthrust/skill-hub/cmd/server/internal/api"
	"github.com/appthrust/skill-hub/cmd/server/internal/protocol"
)

func newHandler(staticDir, upstreamURL, projectID string, hub http.Handler, ready func() bool) (http.Handler, error) {
	if _, err := platformenv.Validate(upstreamURL, projectID); err != nil {
		return nil, err
	}
	auth, err := identity.New(identity.FromEnv("SKILL_HUB"))
	if err != nil {
		return nil, err
	}
	catalog := launcher.NewCatalog(platformclient.New(upstreamURL, projectID, platformclient.WithHTTPClient(auth.HTTPClient())), "skill-hub")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /config", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]string{"projectId": projectID, "publicUrl": strings.TrimRight(os.Getenv("SKILL_HUB_PUBLIC_URL"), "/"), "directoryUrl": os.Getenv("SKILL_HUB_DIRECTORY_PUBLIC_URL")})
	})
	mux.Handle("GET /launcher", launcher.NewHandler(catalog, auth.Authenticate))
	mux.Handle("GET /releasez", releaseidentity.NewHandler("SKILL_HUB", func(w http.ResponseWriter, r *http.Request) {
		requestlog.SetOutcome(r, "unavailable", "release_identity_unavailable")
		http.Error(w, "UI release status unavailable", 503)
	}))
	pending.Probes(mux, ready)
	if hub == nil {
		hub = api.Unavailable()
	}
	mux.Handle("/api/", hub)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/feed/") || protocol.Handles(r.URL.Path) || r.URL.Path == "/mcp" || r.URL.Path == "/agent-guide" {
			hub.ServeHTTP(w, r)
			return
		}
		serveStatic(w, r, staticDir)
	})
	return mux, nil
}
func serveStatic(w http.ResponseWriter, r *http.Request, root string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", 405)
		return
	}
	name := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")))
	info, err := os.Stat(name)
	asset := strings.HasPrefix(r.URL.Path, "/assets/")
	if err != nil || !info.Mode().IsRegular() {
		if asset {
			http.NotFound(w, r)
			return
		}
		name = filepath.Join(root, "index.html")
	}
	file, err := os.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if filepath.Base(name) == "index.html" {
		w.Header().Set("X-Content-Type-Options", "nosniff")
	} else if asset {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeContent(w, r, filepath.Base(name), info.ModTime(), file)
}
