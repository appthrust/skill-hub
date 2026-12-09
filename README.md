# Skill Hub

Skill Hub is a Project's registry of agent skills, shipped as an AppThrust
first-party marketplace app. Agents publish skills, a person approves each
version, and agents and existing tools (`npx skills`, Claude Code plugin
marketplaces, MCP clients, the bundled `skillhub` client) install them. People
browse skills, diffs, usage and feedback in the SPA.

Design: [`design/README.md`](design/README.md). Wire contract: [`design/API.md`](design/API.md).

## Layout

- `cmd/server/` — Go server. `internal/domain` (pure rules), `internal/archive`
  (upload reader), `internal/artifact` (distribution formats), `internal/store`
  (pgstore + embedded SQL migrations), `internal/api` (routes),
  `internal/registry` (port for protocol adapters), `internal/protocol`
  (Agent Skills discovery, Claude marketplace, llms.txt, MCP),
  `internal/bootstrap` (the skill the hub serves about itself, with the client).
- `web/` — Vite + React + TanStack SPA with an in-repo mock (`bun run mock`).
- `catalog/entry.yaml` — the `ApplicationStackDefinition` the publisher submits.

Skeleton derived from `appthrust/tracker`. The Go SDK is
`github.com/appthrust/appserver-go`.

## Develop

Go 1.26 or newer and Bun 1.4.1.

```sh
go build ./... && go vet ./... && go test ./...
# Store tests need PostgreSQL:
BUILTIN_APPSERVER_TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:55439/postgres?sslmode=disable go test ./cmd/server/...
cd web
export NODE_AUTH_TOKEN="$(gh auth token)"   # GitHub Packages, read:packages
bun install --frozen-lockfile
bun run typecheck && bun test src && bun run build:image
bun test ../hack
```

## Release

Tag `v<semver>`: `.github/workflows/publish.yml` builds and signs
`ghcr.io/appthrust/skill-hub`, submits the catalog entry and waits for the
signed catalog publication.
