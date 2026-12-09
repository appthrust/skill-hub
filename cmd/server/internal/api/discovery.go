package api

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/appthrust/appserver-go/appserver/requestlog"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/protocol"
	"github.com/appthrust/skill-hub/cmd/server/internal/store"
)

func (a *API) workspaceWithRelay(s *request) (domain.Workspace, error) {
	w, err := s.tx.Workspace()
	if err != nil {
		return w, err
	}
	if a.options.RelayURL != "" {
		raw := strings.TrimRight(a.options.RelayURL, "/")
		if w.RelayURL == nil || *w.RelayURL != raw {
			if err := s.tx.SetRelayURL(raw); err != nil {
				return w, err
			}
			w.RelayURL = &raw
		}
		return w, nil
	}
	if w.RelayURL != nil || s.caller.Kind != domain.KindPerson || s.caller.KeyName != "" {
		return w, nil
	}
	req, err := http.NewRequestWithContext(s.r.Context(), http.MethodGet, strings.TrimRight(a.options.PlatformURL, "/")+"/api/v1/projects/"+url.PathEscape(a.workspace)+"/inbound-endpoints/skill-hub-feed", nil)
	if err != nil {
		return w, nil
	}
	req.Header.Set("Authorization", s.bearer)
	req.Header.Set("Accept", "application/json")
	client := *a.identity.HTTPClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		requestlog.SetOutcome(s.r, "degraded", "platform_unavailable")
		return w, nil
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return w, nil
	}
	var endpoint struct {
		URL   string `json:"url"`
		Ready bool   `json:"ready"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&endpoint) != nil || !endpoint.Ready {
		return w, nil
	}
	u, err := url.Parse(endpoint.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return w, nil
	}
	raw := strings.TrimRight(endpoint.URL, "/")
	if err := s.tx.SetRelayURL(raw); err != nil {
		return w, err
	}
	w.RelayURL = &raw
	return w, nil
}
func bootstrapPath(path string) bool {
	for _, prefix := range []string{"/.well-known/agent-skills/", "/.well-known/skills/", "/claude/plugins/"} {
		if strings.HasPrefix(path, prefix+domain.BootstrapSkill+"/") {
			return true
		}
	}
	return false
}
func (a *API) discovery(w http.ResponseWriter, r *http.Request) {
	c, _, _, err := a.authenticate(r, bootstrapPath(r.URL.Path))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if !domain.Can(c, domain.ActionRead, domain.Target{}) {
		WriteError(w, r, store.Forbidden())
		return
	}
	var workspace domain.Workspace
	err = a.service.Do(r.Context(), false, func(t *store.Tx) error { var e error; workspace, e = t.Workspace(); return e })
	if err != nil {
		WriteError(w, r, err)
		return
	}
	protocol.NewDiscovery(a.service, a.hub(workspace)).Serve(w, r, protocol.Mount{BaseURL: a.options.PublicURL, Selection: domain.FeedSelector{All: true}, Qualifiers: true, Actor: c.Person}, r.URL.Path)
}

type bucket struct {
	tokens float64
	at     time.Time
}
type feedLimiter struct {
	mu      sync.Mutex
	entries map[string]bucket
	cleaned time.Time
}

func (l *feedLimiter) allow(id string, now time.Time) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = map[string]bucket{}
	}
	if now.Sub(l.cleaned) >= time.Minute {
		for key, b := range l.entries {
			if now.Sub(b.at) >= time.Minute {
				delete(l.entries, key)
			}
		}
		l.cleaned = now
	}
	b, ok := l.entries[id]
	if !ok {
		b = bucket{tokens: 120, at: now}
	}
	b.tokens = math.Min(120, b.tokens+now.Sub(b.at).Seconds()*2)
	b.at = now
	if b.tokens < 1 {
		l.entries[id] = b
		return false, int(math.Ceil((1 - b.tokens) / 2))
	}
	b.tokens--
	l.entries[id] = b
	return true, 0
}
func (a *API) feed(w http.ResponseWriter, r *http.Request) {
	token, subpath, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/feed/"), "/")
	if !ok || token == "" {
		w.WriteHeader(404)
		return
	}
	subpath = "/" + subpath
	var feed domain.Feed
	var workspace domain.Workspace
	rateLimited := false
	err := a.service.Do(r.Context(), true, func(t *store.Tx) error {
		var e error
		feed, e = t.FeedByToken(store.TokenHash(token))
		if e != nil {
			return e
		}
		workspace, e = t.Workspace()
		if e != nil {
			return e
		}
		if workspace.RelayURL == nil {
			return store.NotFound()
		}
		allowed, _ := a.limiter.allow(feed.ID, t.Now())
		if !allowed {
			rateLimited = true
			return nil
		}
		return t.UseFeed(feed.ID)
	})
	if err != nil {
		w.WriteHeader(404)
		return
	}
	requestlog.SetOutcome(r, "feed", feed.ID)
	if rateLimited {
		w.Header().Set("Retry-After", "1")
		WriteError(w, r, failure(429, "rate_limited", "The feed request rate was exceeded"))
		return
	}
	protocol.NewDiscovery(a.service, a.hub(workspace)).Serve(w, r, protocol.Mount{BaseURL: strings.TrimRight(*workspace.RelayURL, "/") + "/" + token, Selection: feed.Selector, Qualifiers: false, Actor: domain.Person{Sub: "feed:" + feed.ID, Name: feed.Label}}, subpath)
}
