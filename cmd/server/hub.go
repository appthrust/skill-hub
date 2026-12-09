package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/appthrust/appserver-go/appserver/identity"
	"github.com/appthrust/appserver-go/appserver/pending"
	"github.com/appthrust/appserver-go/appserver/platformclient"
	"github.com/appthrust/skill-hub/cmd/server/internal/api"
	"github.com/appthrust/skill-hub/cmd/server/internal/bootstrap"
	"github.com/appthrust/skill-hub/cmd/server/internal/store"
)

const storeOpenTimeout = 30 * time.Second

var storeRetryInitial = time.Second

func parseOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return nil, errors.New("URL must be an origin without credentials, a path, query, or fragment")
	}
	return u, nil
}
func publicOrigin(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, err := parseOrigin(raw)
	if err != nil {
		return "", err
	}
	ip := net.ParseIP(u.Hostname())
	loopback := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return "", errors.New("SKILL_HUB_PUBLIC_URL must be HTTPS (HTTP is allowed on loopback)")
	}
	return strings.TrimRight(raw, "/"), nil
}
func hubHandler(upstreamURL, projectID string) (*pending.Handler, func(), error) {
	auth, err := identity.New(identity.FromEnv("SKILL_HUB"))
	if err != nil {
		return nil, nil, err
	}
	publicURL, err := publicOrigin(os.Getenv("SKILL_HUB_PUBLIC_URL"))
	if err != nil {
		return nil, nil, err
	}
	if raw := os.Getenv("SKILL_HUB_DIRECTORY_PUBLIC_URL"); raw != "" {
		u, e := parseOrigin(raw)
		if e != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, nil, errors.New("SKILL_HUB_DIRECTORY_PUBLIC_URL must be an HTTP or HTTPS origin")
		}
	}
	relay := strings.TrimRight(os.Getenv("SKILL_HUB_RELAY_URL"), "/")
	if relay != "" {
		u, e := url.Parse(relay)
		if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, nil, errors.New("SKILL_HUB_RELAY_URL must be an HTTP or HTTPS URL without credentials, query or fragment")
		}
	}
	platform := platformclient.New(upstreamURL, projectID, platformclient.WithHTTPClient(auth.HTTPClient()))
	hub := pending.Serve(api.Unavailable())
	dsn := os.Getenv("SKILL_HUB_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		return hub, func() {}, nil
	}
	options := api.Options{PublicURL: publicURL, PlatformURL: strings.TrimRight(upstreamURL, "/"), RelayURL: relay, Version: os.Getenv("SKILL_HUB_RELEASE_VERSION")}
	files, err := bootstrap.Skill(bootstrap.Values{PublicURL: publicURL, AccessURL: options.PlatformURL, ProjectID: projectID, Version: options.Version})
	if err != nil {
		return nil, nil, err
	}
	seed := os.Getenv("SKILL_HUB_DEV_SEED") == "1"
	stop := pending.Connect("skill-hub database", storeRetryInitial, func(ctx context.Context) (io.Closer, error) {
		ctx, cancel := context.WithTimeout(ctx, storeOpenTimeout)
		defer cancel()
		database, err := store.Open(ctx, dsn)
		if err != nil {
			return nil, errors.New("database connection or migrations failed")
		}
		fail := func(err error) (io.Closer, error) { _ = database.Close(); return nil, err }
		if err := database.EnsureWorkspace(ctx, projectID); err != nil {
			return fail(err)
		}
		service := store.NewService(database, projectID)
		if relay != "" {
			if err := service.Do(ctx, true, func(t *store.Tx) error { return t.SetRelayURL(relay) }); err != nil {
				return fail(err)
			}
		}
		if err := service.Bootstrap(ctx, files); err != nil {
			return fail(err)
		}
		if seed {
			if err := service.SeedDev(ctx); err != nil {
				return fail(err)
			}
		}
		hub.Swap(api.New(database, auth, platform, projectID, options))
		return database, nil
	})
	return hub, stop, nil
}
