// Package registry is the port between the hub's operations (implemented by
// the api/store slice) and the protocol adapters (well-known discovery, Claude
// marketplace, llms.txt, MCP). Adapters depend on this package and on domain
// only. The primary owns this file; a change here is a contract change.
package registry

import (
	"context"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
)

// Listed is one skill with the version a mount serves for it.
type Listed struct {
	Skill   domain.Skill
	Version domain.Version // Files and Artifacts are populated; Findings are not
}

// Reader is the read side every discovery adapter uses. Errors that describe a
// refusal are *domain.RuleError (CodeNotFound, CodeGone); anything else is an
// internal failure.
type Reader interface {
	// List returns the stable version of every non-archived skill in the
	// selection, ordered by name. The bootstrap skill is included for every
	// selection.
	List(ctx context.Context, sel domain.FeedSelector) ([]Listed, error)
	// Search is List narrowed by a case-insensitive substring over name,
	// description, tags and the stable SKILL.md body, and by tag; at most
	// limit results (capped at domain.SearchResultCap).
	Search(ctx context.Context, sel domain.FeedSelector, query, tag string, limit int) ([]Listed, error)
	// Resolve returns one version of a skill inside the selection.
	Resolve(ctx context.Context, sel domain.FeedSelector, name string, q domain.Qualifier) (Listed, error)
	// File returns one file of a version.
	File(ctx context.Context, versionID, path string) (domain.FileEntry, []byte, error)
	// Artifact returns the stored bytes of one format of a version, building
	// and storing them first when the format was registered after the version.
	Artifact(ctx context.Context, versionID string, format domain.ArtifactFormat) (domain.ArtifactRef, []byte, error)
	// RecordFetch notes that actor fetched a version today. Idempotent.
	RecordFetch(ctx context.Context, versionID string, actor domain.Person) error
}

// PublishRequest is a publish from any surface, already unpacked.
type PublishRequest struct {
	Name   string
	Parent *int
	Note   string
	Files  []domain.FileContent
}

// InstalledSkill is what a client reports it has.
type InstalledSkill struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

// InstalledStatus compares one installed skill with the hub.
type InstalledStatus struct {
	Name   string             `json:"name"`
	State  string             `json:"state"` // current | behind | modified | yanked | deprecated | unknown
	Have   *domain.VersionRef `json:"have"`  // the version with the reported digest, when the hub knows it
	Stable *domain.VersionRef `json:"stable"`
}

// Service adds the authenticated operations MCP exposes. Each method applies
// the same rules as its API route for the given caller.
type Service interface {
	Reader
	// Publish returns the version and whether it was created (false = unchanged).
	Publish(ctx context.Context, caller domain.Caller, req PublishRequest) (domain.Version, bool, error)
	Feedback(ctx context.Context, caller domain.Caller, skill string, revision int, outcome, note string) (domain.Feedback, error)
	Status(ctx context.Context, caller domain.Caller, installed []InstalledSkill) ([]InstalledStatus, error)
}

type callerKey struct{}

// WithCaller attaches the authenticated caller for handlers behind the API's
// authentication.
func WithCaller(ctx context.Context, c domain.Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerFrom returns the caller attached by WithCaller.
func CallerFrom(ctx context.Context) (domain.Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(domain.Caller)
	return c, ok
}
