package domain

// Signatures of the pure rules. Slice A replaces every body in this file and
// may split it into more files in this package; the exported names, parameters
// and results are the contract other packages compile against.

// Action is something a caller attempts; Can decides it.
type Action string

const (
	ActionRead           Action = "read"
	ActionPublish        Action = "publish"         // Target.Skill nil = a new skill
	ActionReview         Action = "review"          // approve, reject, yank
	ActionSetStatus      Action = "set_status"      // active <-> deprecated
	ActionArchive        Action = "archive"         // archived, and back
	ActionSetMaintainers Action = "set_maintainers" // of Target.Skill
	ActionFeedback       Action = "feedback"
	ActionManageAgents   Action = "manage_agents"
	ActionManageFeeds    Action = "manage_feeds" // create, list and revoke own feeds
	ActionManageAllFeeds Action = "manage_all_feeds"
	ActionSettings       Action = "settings"
)

// Target is what an action applies to. Maintainers are subjects ("<sub>" or
// "agent:<id>").
type Target struct {
	Skill       *Skill
	Maintainers []string
}

// Can is the only authorization decision point (design "Authorization").
func Can(c Caller, action Action, t Target) bool { panic("not implemented") }

// ValidName reports whether s is a skill name: ^[a-z0-9]+(-[a-z0-9]+)*$, 1..64.
func ValidName(s string) bool { panic("not implemented") }

// ValidHandle reports whether s is an agent handle: ^[a-z][a-z0-9-]{1,30}$.
func ValidHandle(s string) bool { panic("not implemented") }

// ValidTag reports whether s is a tag: ^[a-z0-9-]{1,24}$.
func ValidTag(s string) bool { panic("not implemented") }

// ValidPath reports whether p is an allowed file path of a skill tree.
func ValidPath(p string) bool { panic("not implemented") }

// ParseFrontmatter reads the YAML frontmatter of a SKILL.md. Tags are
// metadata.tags. It returns a *RuleError with CodeInvalidSkill on failure.
func ParseFrontmatter(skillMD []byte) (Frontmatter, error) { panic("not implemented") }

// ValidateTree checks a tree against the publish rules that need no stored
// state: file count and sizes (CodeTooLarge), paths and duplicates
// (CodeInvalidArchive), exactly one root SKILL.md whose frontmatter name equals
// name, description and tag bounds (CodeInvalidSkill). It returns the parsed
// frontmatter. Errors are *RuleError.
func ValidateTree(name string, files []FileContent) (Frontmatter, error) { panic("not implemented") }

// Manifest is the canonical listing the tree digest hashes: files sorted by
// path in byte order, one line each "<sha256 hex>  <644|755>  <path>\n".
func Manifest(files []FileContent) []byte { panic("not implemented") }

// TreeDigest is "sha256:" + hex(sha256(Manifest(files))).
func TreeDigest(files []FileContent) string { panic("not implemented") }

// Entries describes files as stored entries, sorted by path.
func Entries(files []FileContent) []FileEntry { panic("not implemented") }

// Lint returns the findings for a tree, ordered by (path, line, rule).
func Lint(files []FileContent) []Finding { panic("not implemented") }

// Blocked reports whether any finding has severity block.
func Blocked(findings []Finding) bool { panic("not implemented") }

// Resolve picks the version a qualifier names among a skill's versions
// (any order). Stable: highest approved. Latest: highest approved or pending.
// Revision or Digest: that version; rejected or yanked answers a *RuleError
// with CodeGone and Details{"state": ...}; unknown answers CodeNotFound.
func Resolve(versions []VersionRef, q Qualifier) (VersionRef, error) { panic("not implemented") }

// PublishDecision is the outcome of checking a publish against stored state.
type PublishDecision struct {
	// Unchanged: the digest equals the base version's; nothing is written and
	// the base version is the answer.
	Unchanged bool
	Revision  int    // revision to assign when not Unchanged
	Review    Review // initial review of the new version; By/At are set when approved at publish
}

// PublishInput is the stored state a publish is checked against.
type PublishInput struct {
	Caller      Caller
	Owner       *Person // the agent's owner as a Person; nil for people
	Workspace   Workspace
	Skill       *Skill // nil = the name is new
	Maintainers []string
	Versions    []VersionRef // every version of the skill
	Name        string
	Parent      *int
	Digest      string
	Note        string
	Findings    []Finding
}

// DecidePublish applies the rules of design "Publish rules" that need stored
// state, in that table's order: permission and maintainership (CodeForbidden),
// reserved or archived name (CodeNameTaken), parent equals the highest
// non-rejected revision (CodeStaleBase with Details{"latest": VersionRef}),
// unchanged digest, note required from revision 2 and bounded (CodeInvalid),
// block findings (CodeLintBlocked with Details{"findings": ...}). The initial
// review follows D4: a person's version is approved by the publisher; an
// agent's version is pending under agentPublish=review and approved by its
// owner under direct. now is supplied by the caller through Review.At after
// the call; DecidePublish leaves At nil.
func DecidePublish(in PublishInput) (PublishDecision, error) { panic("not implemented") }

// DecideReview checks a review transition: decision is "approve", "reject" or
// "yank". approve/reject need state pending; yank needs approved; otherwise
// CodeConflict. Returns the new state.
func DecideReview(current, decision string) (string, error) { panic("not implemented") }

// InitialMaintainers are the maintainers of a skill created by caller: the
// caller, and for an agent also its owner.
func InitialMaintainers(c Caller) []string { panic("not implemented") }

// SelectorMatches reports whether a stable skill (name, tags) is in a feed's
// selection.
func SelectorMatches(s FeedSelector, name string, tags []string) bool { panic("not implemented") }

// ValidateSelector checks a feed selector: exactly one of All, Tags, Skills is
// used; entries are valid tags or names; at most 50 entries.
func ValidateSelector(s FeedSelector) error { panic("not implemented") }
