package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/appthrust/appserver-go/appserver/pgstore/testutil"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/store"
	"github.com/stretchr/testify/require"
)

func TestBootstrapStartupAndRestartHTTP(t *testing.T) {
	_, dsn := testutil.Database(t, store.Open)
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"member": true, "roles": []string{"Admin"}})
	}))
	defer platform.Close()
	t.Setenv("SKILL_HUB_DATABASE_URL", dsn)
	t.Setenv("SKILL_HUB_PUBLIC_URL", "http://127.0.0.1:8089")
	t.Setenv("PLATFORM_OIDC_ISSUER", "")
	t.Setenv("SKILL_HUB_ACCESS_AUDIENCE", "")
	t.Setenv("PLATFORM_ACCESS_ISSUER", "")
	var first domain.Version
	for attempt := range 2 {
		hub, closeHub, err := hubHandler(platform.URL, "test-project")
		require.NoError(t, err)
		require.Eventually(t, hub.Ready, 5*time.Second, 10*time.Millisecond)
		handler, err := newHandler(t.TempDir(), platform.URL, "test-project", hub, hub.Ready)
		require.NoError(t, err)
		r := httptest.NewRequest("GET", "/api/skill-hub/v1/skills/skill-hub/versions/1", nil)
		r.Header.Set("Authorization", "Bearer "+base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))+"."+base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"owner","email":"owner@example.test","name":"Owner"}`))+".")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		require.Equal(t, 200, w.Code)
		var v domain.Version
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &v))
		require.Equal(t, "system", v.Publisher.Sub)
		require.Equal(t, domain.ReviewApproved, v.Review.State)
		require.NotEmpty(t, v.Files)
		if attempt == 0 {
			first = v
		} else {
			require.Equal(t, first.ID, v.ID)
			require.Equal(t, first.Digest, v.Digest)
			require.Equal(t, first.PublishedAt, v.PublishedAt)
		}
		closeHub()
	}
	db, err := store.Open(context.Background(), dsn)
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, db.InWorkspace(context.Background(), "test-project", false, func(tx *store.Tx) error {
		vs, e := tx.Versions(domain.Caller{}, domain.BootstrapSkill, false, 0, 10)
		require.Len(t, vs, 1)
		return e
	}))
}
func TestPendingProbesStaticAndConfigurationHTTP(t *testing.T) {
	t.Setenv("PLATFORM_OIDC_ISSUER", "")
	t.Setenv("SKILL_HUB_ACCESS_AUDIENCE", "")
	t.Setenv("PLATFORM_ACCESS_ISSUER", "")
	t.Setenv("SKILL_HUB_DATABASE_URL", "postgres://postgres:postgres@127.0.0.1:1/postgres?sslmode=disable&connect_timeout=1")
	t.Setenv("SKILL_HUB_PUBLIC_URL", "http://127.0.0.1:8089")
	t.Setenv("SKILL_HUB_DIRECTORY_PUBLIC_URL", "https://directory.example")
	hub, stop, err := hubHandler("http://127.0.0.1:8091", "test-project")
	require.NoError(t, err)
	defer stop()
	static := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(static, "index.html"), []byte("<html>Skill Hub</html>"), 0600))
	handler, err := newHandler(static, "http://127.0.0.1:8091", "test-project", hub, hub.Ready)
	require.NoError(t, err)
	for _, tc := range []struct {
		path   string
		status int
	}{{"/healthz", 200}, {"/readyz", 503}, {"/config", 200}, {"/releasez", 503}, {"/skills/guide", 200}, {"/assets/missing.js", 404}, {"/api/skill-hub/v1/me", 503}, {"/.well-known/agent-skills/index.json", 503}, {"/api/skill-hub/v1/openapi.json", 200}} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		require.Equal(t, tc.status, w.Code, tc.path)
		if tc.path == "/config" {
			var config map[string]string
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &config))
			require.Equal(t, "test-project", config["projectId"])
			require.Equal(t, "https://directory.example", config["directoryUrl"])
		}
		if tc.path == "/skills/guide" {
			require.Contains(t, w.Body.String(), "Skill Hub")
		}
	}
}
