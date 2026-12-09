// Package domain holds Skill Hub's vocabulary and pure rules.
//
// This file is the shared contract: its JSON shapes are design/API.md. Rules
// live in the sibling files and import nothing outside the standard library
// and gopkg.in/yaml.v3.
package domain

import (
	"encoding/json"
	"strings"
	"time"
)

// Limits of one version (design "Publish rules").
const (
	MaxFiles         = 200
	MaxFileBytes     = 1 << 20
	MaxVersionBytes  = 5 << 20
	MaxPathLen       = 200
	MaxNoteBytes     = 2 << 10
	MaxDescription   = 1024
	MaxTags          = 8
	MaxSubjects      = 256
	BootstrapSkill   = "skill-hub"
	SkillFile        = "SKILL.md"
	FeedDefaultTTL   = 90 * 24 * time.Hour
	FeedMaxTTL       = 365 * 24 * time.Hour
	SearchResultCap  = 200
	FeedbackNoteSize = 2 << 10
)

// Permission names (design D7). They have the shape of Access Key scopes.
const (
	PermRead    = "skills:read"
	PermPublish = "skills:publish"
	PermReview  = "skills:review"
	PermAdmin   = "skills:admin"
)

// Caller kinds.
const (
	KindPerson = "person"
	KindAgent  = "agent"
	KindFeed   = "feed"
	// KindSystem is the hub itself (bootstrap publish). Request authentication
	// never produces it; only server startup constructs such a Caller.
	KindSystem = "system"
)

// Person is an actor snapshot: a person (Sub is the OIDC subject), an agent
// (Sub is "agent:<id>") or a feed (Sub is "feed:<id>", Name is its label).
type Person struct {
	Sub   string         `json:"sub"`
	Name  string         `json:"name"`
	Agent *AgentIdentity `json:"agent,omitempty"`
}

// ActorKind derives the kind from the subject prefix.
func ActorKind(sub string) string {
	switch {
	case strings.HasPrefix(sub, "agent:"):
		return KindAgent
	case strings.HasPrefix(sub, "feed:"):
		return KindFeed
	}
	return KindPerson
}

func (p Person) MarshalJSON() ([]byte, error) {
	type person Person
	return json.Marshal(struct {
		person
		Kind string `json:"kind"`
	}{person(p), ActorKind(p.Sub)})
}

type AgentIdentity struct {
	ID       string `json:"id"`
	Handle   string `json:"handle"`
	Owner    Person `json:"owner"`
	Disabled bool   `json:"disabled"`
}

type Agent struct {
	ID              string     `json:"id"`
	Handle          string     `json:"handle"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	Owner           Person     `json:"owner"`
	Disabled        bool       `json:"disabled"`
	RegisteredByKey *string    `json:"registeredByKey"`
	PublishedSkills int        `json:"publishedSkills"`
	LastSeenAt      *time.Time `json:"lastSeenAt"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

func (a Agent) Person() Person {
	return Person{Sub: "agent:" + a.ID, Name: a.Name, Agent: &AgentIdentity{ID: a.ID, Handle: a.Handle, Owner: a.Owner, Disabled: a.Disabled}}
}

// Caller is the authenticated subject of one request with its permissions.
// Permissions come from a PermissionSource (design "Extension points").
type Caller struct {
	Kind        string
	Person      Person // for an agent: Agent.Person()
	Permissions []string
	// OwnerSub is the agent's owner subject; empty for people.
	OwnerSub string
	// KeyName is the Access Key name of a key caller; empty for a browser session.
	KeyName string
}

func (c Caller) Has(permission string) bool {
	for _, p := range c.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// FileContent is one file of a skill tree in memory.
type FileContent struct {
	Path       string
	Executable bool
	Data       []byte
}

// FileEntry is the stored description of one file.
type FileEntry struct {
	Path       string `json:"path"`
	Executable bool   `json:"executable"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
}

// Frontmatter is what the hub reads from SKILL.md.
type Frontmatter struct {
	Name        string
	Description string
	Tags        []string
}

const (
	SeverityBlock = "block"
	SeverityWarn  = "warn"
)

type Finding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Line     int    `json:"line"` // 0 when the finding is about the whole file
	Message  string `json:"message"`
}

const (
	ReviewPending  = "pending"
	ReviewApproved = "approved"
	ReviewRejected = "rejected"
	ReviewYanked   = "yanked"
)

type Review struct {
	State   string     `json:"state"`
	By      *Person    `json:"by"`
	At      *time.Time `json:"at"`
	Comment string     `json:"comment"`
}

// ArtifactFormat names one packaging of a version (design D9).
type ArtifactFormat string

const (
	FormatAgentSkillsTar  ArtifactFormat = "agentskills-tar"
	FormatClaudePluginZip ArtifactFormat = "claude-plugin-zip"
)

type ArtifactRef struct {
	Format ArtifactFormat `json:"format"`
	SHA256 string         `json:"sha256"` // 64 lowercase hex
	Size   int64          `json:"size"`
}

// Version is one immutable revision of a skill. Files and Findings are omitted
// (nil) in list responses.
type Version struct {
	ID          string        `json:"id"`
	Skill       string        `json:"skill"`
	Revision    int           `json:"revision"`
	Digest      string        `json:"digest"` // tree digest, "sha256:<hex>"
	Parent      *int          `json:"parent"`
	Note        string        `json:"note"`
	Description string        `json:"description"`
	Tags        []string      `json:"tags"`
	Publisher   Person        `json:"publisher"`
	PublishedAt time.Time     `json:"publishedAt"`
	Review      Review        `json:"review"`
	Size        int64         `json:"size"`
	FileCount   int           `json:"fileCount"`
	Artifacts   []ArtifactRef `json:"artifacts"`
	Files       []FileEntry   `json:"files,omitempty"`
	Findings    []Finding     `json:"findings,omitempty"`
}

// VersionRef is the part of a version that channel resolution needs.
type VersionRef struct {
	Revision    int       `json:"revision"`
	Digest      string    `json:"digest"`
	ReviewState string    `json:"reviewState"`
	Publisher   Person    `json:"publisher"`
	PublishedAt time.Time `json:"publishedAt"`
}

const (
	StatusActive     = "active"
	StatusDeprecated = "deprecated"
	StatusArchived   = "archived"
)

type SkillStats struct {
	Fetches30d int `json:"fetches30d"`
	Actors30d  int `json:"actors30d"`
	Worked     int `json:"worked"`
	Failed     int `json:"failed"`
}

// Skill carries Description and Tags of its stable version, or of its latest
// version while none is approved.
type Skill struct {
	Name            string      `json:"name"`
	Description     string      `json:"description"`
	Tags            []string    `json:"tags"`
	Status          string      `json:"status"`
	DeprecationNote string      `json:"deprecationNote"`
	Maintainers     []Person    `json:"maintainers"`
	Stable          *VersionRef `json:"stable"`
	Latest          *VersionRef `json:"latest"`
	PendingCount    int         `json:"pendingCount"`
	Stats           SkillStats  `json:"stats"`
	CreatedAt       time.Time   `json:"createdAt"`
	UpdatedAt       time.Time   `json:"updatedAt"`
}

const (
	OutcomeWorked = "worked"
	OutcomeFailed = "failed"
)

type Feedback struct {
	Actor     Person    `json:"actor"`
	Revision  int       `json:"revision"`
	Outcome   string    `json:"outcome"`
	Note      string    `json:"note"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// FetchRow is one actor's most recent fetch of a skill.
type FetchRow struct {
	Actor    Person    `json:"actor"`
	Revision int       `json:"revision"`
	Digest   string    `json:"digest"`
	At       time.Time `json:"at"`
	Current  bool      `json:"current"` // Revision is the stable revision
}

type FeedSelector struct {
	All    bool     `json:"all"`
	Tags   []string `json:"tags"`
	Skills []string `json:"skills"`
}

const (
	FeedActive  = "active"
	FeedRevoked = "revoked"
	FeedExpired = "expired"
)

type Feed struct {
	ID         string       `json:"id"`
	Label      string       `json:"label"`
	Selector   FeedSelector `json:"selector"`
	CreatedBy  Person       `json:"createdBy"`
	CreatedAt  time.Time    `json:"createdAt"`
	ExpiresAt  time.Time    `json:"expiresAt"`
	RevokedAt  *time.Time   `json:"revokedAt"`
	LastUsedAt *time.Time   `json:"lastUsedAt"`
	Requests   int64        `json:"requests"`
	State      string       `json:"state"`
}

const (
	AgentPublishReview = "review"
	AgentPublishDirect = "direct"
	FeedsEnabled       = "enabled"
	FeedsDisabled      = "disabled"
)

type Workspace struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	AgentPublish string  `json:"agentPublish"`
	Feeds        string  `json:"feeds"`
	RelayURL     *string `json:"relayUrl"` // feed mount origin+path prefix, without the token; null until discovered
}

type Activity struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Skill    *string   `json:"skill"`
	Revision *int      `json:"revision"`
	Actor    Person    `json:"actor"`
	At       time.Time `json:"at"`
	Detail   string    `json:"detail"`
}

// Activity kinds.
const (
	ActPublished         = "published"
	ActApproved          = "approved"
	ActRejected          = "rejected"
	ActYanked            = "yanked"
	ActDeprecated        = "deprecated"
	ActReactivated       = "reactivated"
	ActArchived          = "archived"
	ActMaintainers       = "maintainers_changed"
	ActAgentRegistered   = "agent_registered"
	ActAgentDisabled     = "agent_disabled"
	ActAgentEnabled      = "agent_enabled"
	ActFeedCreated       = "feed_created"
	ActFeedRevoked       = "feed_revoked"
	ActWorkspaceSettings = "workspace_settings"
)

type Me struct {
	Kind        string         `json:"kind"`
	Sub         string         `json:"sub"`
	Name        string         `json:"name"`
	Permissions []string       `json:"permissions"`
	Agent       *AgentIdentity `json:"agent,omitempty"`
}

type FileDiff struct {
	Path    string  `json:"path"`
	Change  string  `json:"change"` // added | removed | modified | mode
	Binary  bool    `json:"binary"`
	OldSize int64   `json:"oldSize"`
	NewSize int64   `json:"newSize"`
	Patch   *string `json:"patch"` // unified diff for text changes; null for binary, mode-only and files over 256 KiB
}

type Diff struct {
	Skill string     `json:"skill"`
	From  *int       `json:"from"` // null when To is the first revision
	To    int        `json:"to"`
	Files []FileDiff `json:"files"`
}

// Qualifier selects a version of a skill. The zero value is the stable channel.
type Qualifier struct {
	Latest   bool   // channel=latest
	Revision int    // rev=<n>; 0 = unset
	Digest   string // "sha256:<hex>" tree digest; "" = unset
}

// RuleError is a refusal with its API error code (design/API.md "Errors").
type RuleError struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

func (e *RuleError) Error() string { return e.Code + ": " + e.Message }

// Error codes shared by every surface.
const (
	CodeInvalid        = "invalid_request"
	CodeInvalidArchive = "invalid_archive"
	CodeInvalidSkill   = "invalid_skill"
	CodeTooLarge       = "too_large"
	CodeLintBlocked    = "lint_blocked"
	CodeNameTaken      = "name_taken"
	CodeStaleBase      = "stale_base"
	CodeConflict       = "conflict"
	CodeNotFound       = "not_found"
	CodeGone           = "gone"
	CodeForbidden      = "forbidden"
	CodeKeySubject     = "key_subject"
	CodeFeedsDisabled  = "feeds_disabled"
	CodeUnauthorized   = "unauthenticated"
	CodeUnavailable    = "skill_hub_store_unavailable"
)
