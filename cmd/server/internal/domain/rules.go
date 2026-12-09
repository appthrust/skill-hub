package domain

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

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
func Can(c Caller, action Action, t Target) bool {
	if c.Kind == KindSystem {
		return action == ActionPublish && c.Has(PermPublish)
	}
	if c.Kind != KindPerson && c.Kind != KindAgent && c.Kind != KindFeed {
		return false
	}
	if action == ActionRead {
		return c.Has(PermRead)
	}
	if c.Kind == KindFeed {
		return false
	}
	switch action {
	case ActionPublish:
		return c.Has(PermPublish) && (t.Skill == nil ||
			slices.Contains(t.Maintainers, c.Person.Sub) ||
			(c.Kind == KindAgent && slices.Contains(t.Maintainers, c.OwnerSub)))
	case ActionFeedback:
		return c.Has(PermPublish)
	}
	// A scope cannot turn a key or an agent into a browser reviewer/admin.
	if c.Kind != KindPerson || c.KeyName != "" {
		return false
	}
	switch action {
	case ActionReview:
		return c.Has(PermReview)
	case ActionSetStatus:
		if t.Skill != nil && t.Skill.Status == StatusArchived {
			return c.Has(PermAdmin)
		}
		return c.Has(PermAdmin) || c.Has(PermReview) || slices.Contains(t.Maintainers, c.Person.Sub)
	case ActionSetMaintainers:
		return c.Has(PermAdmin) || slices.Contains(t.Maintainers, c.Person.Sub)
	case ActionArchive, ActionManageAgents, ActionManageAllFeeds, ActionSettings:
		return c.Has(PermAdmin)
	case ActionManageFeeds:
		return true
	}
	return false
}

var (
	namePattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	handlePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	tagPattern    = regexp.MustCompile(`^[a-z0-9-]{1,24}$`)
	pathPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
)

// ValidName reports whether s is a skill name: ^[a-z0-9]+(-[a-z0-9]+)*$, 1..64.
func ValidName(s string) bool { return len(s) >= 1 && len(s) <= 64 && namePattern.MatchString(s) }

// ValidHandle reports whether s is an agent handle: ^[a-z][a-z0-9-]{1,30}$.
func ValidHandle(s string) bool { return handlePattern.MatchString(s) }

// ValidTag reports whether s is a tag: ^[a-z0-9-]{1,24}$.
func ValidTag(s string) bool { return tagPattern.MatchString(s) }

// ValidPath reports whether p is a relative skill path with allowed ASCII
// characters, no "."/".." segment, at most 200 bytes, and a ustar name/prefix
// split (name <= 100 bytes, prefix <= 155 bytes).
func ValidPath(p string) bool {
	if len(p) > MaxPathLen || !pathPattern.MatchString(p) {
		return false
	}
	for segment := range strings.SplitSeq(p, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	if len(p) <= 100 {
		return true
	}
	for i := range len(p) {
		if p[i] == '/' && i <= 155 && len(p)-i-1 <= 100 {
			return true
		}
	}
	return false
}

// ValidateTree checks a tree against the publish rules that need no stored
// state: file count and sizes (CodeTooLarge), paths and duplicates
// (CodeInvalidArchive), exactly one root SKILL.md whose frontmatter name equals
// name, description and tag bounds (CodeInvalidSkill). It returns the parsed
// frontmatter. Errors are *RuleError.
func ValidateTree(name string, files []FileContent) (Frontmatter, error) {
	if len(files) > MaxFiles {
		return Frontmatter{}, tooLarge("files")
	}
	seen := make(map[string]struct{}, len(files))
	skillIndex, size := -1, 0
	for i, f := range files {
		if len(f.Data) > MaxFileBytes {
			return Frontmatter{}, tooLarge("fileBytes")
		}
		size += len(f.Data)
		if size > MaxVersionBytes {
			return Frontmatter{}, tooLarge("versionBytes")
		}
		if !ValidPath(f.Path) {
			return Frontmatter{}, reasonError(CodeInvalidArchive, "invalid file path")
		}
		folded := strings.ToLower(f.Path)
		if _, exists := seen[folded]; exists {
			return Frontmatter{}, reasonError(CodeInvalidArchive, "duplicate file path")
		}
		seen[folded] = struct{}{}
		if f.Path == SkillFile {
			skillIndex = i
		}
	}
	for path := range seen {
		for i := range len(path) {
			if path[i] == '/' {
				if _, exists := seen[path[:i]]; exists {
					return Frontmatter{}, reasonError(CodeInvalidArchive, "file path is an ancestor of another file")
				}
			}
		}
	}
	if skillIndex < 0 {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "root SKILL.md is required")
	}
	fm, err := ParseFrontmatter(files[skillIndex].Data)
	if err != nil {
		return Frontmatter{}, err
	}
	if !ValidName(name) || fm.Name != name {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "frontmatter name must equal the valid skill name")
	}
	if strings.TrimSpace(fm.Description) == "" || utf8.RuneCountInString(fm.Description) > MaxDescription {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "description must contain 1 to 1024 characters")
	}
	if strings.IndexByte(fm.Description, 0) >= 0 {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "description must not contain NUL")
	}
	if len(fm.Tags) > MaxTags {
		return Frontmatter{}, reasonError(CodeInvalidSkill, "at most 8 tags are allowed")
	}
	for _, tag := range fm.Tags {
		if !ValidTag(tag) {
			return Frontmatter{}, reasonError(CodeInvalidSkill, "invalid tag")
		}
	}
	return fm, nil
}

func reasonError(code, reason string) *RuleError {
	return &RuleError{Status: 400, Code: code, Message: reason, Details: map[string]any{"reason": reason}}
}

func tooLarge(limit string) *RuleError {
	return &RuleError{Status: 413, Code: CodeTooLarge, Message: "skill tree exceeds a limit", Details: map[string]any{"limit": limit}}
}

// Manifest is the canonical listing the tree digest hashes: files sorted by
// path in byte order, one line each "<sha256 hex>  <644|755>  <path>\n".
func Manifest(files []FileContent) []byte {
	var manifest bytes.Buffer
	for _, entry := range Entries(files) {
		mode := "644"
		if entry.Executable {
			mode = "755"
		}
		manifest.WriteString(entry.SHA256)
		manifest.WriteString("  ")
		manifest.WriteString(mode)
		manifest.WriteString("  ")
		manifest.WriteString(entry.Path)
		manifest.WriteByte('\n')
	}
	return manifest.Bytes()
}

// TreeDigest is "sha256:" + hex(sha256(Manifest(files))).
func TreeDigest(files []FileContent) string {
	sum := sha256.Sum256(Manifest(files))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Entries describes files as stored entries, sorted by path.
func Entries(files []FileContent) []FileEntry {
	entries := make([]FileEntry, len(files))
	for i, f := range files {
		sum := sha256.Sum256(f.Data)
		entries[i] = FileEntry{Path: f.Path, Executable: f.Executable, Size: int64(len(f.Data)), SHA256: hex.EncodeToString(sum[:])}
	}
	slices.SortFunc(entries, func(a, b FileEntry) int { return strings.Compare(a.Path, b.Path) })
	return entries
}

// Lint returns the findings for a tree, ordered by (path, line, rule).
func Lint(files []FileContent) []Finding {
	findings := make([]Finding, 0)
	for _, rule := range lintRules {
		findings = append(findings, rule(files)...)
	}
	slices.SortFunc(findings, func(a, b Finding) int {
		if order := strings.Compare(a.Path, b.Path); order != 0 {
			return order
		}
		if order := cmp.Compare(a.Line, b.Line); order != 0 {
			return order
		}
		return strings.Compare(a.Rule, b.Rule)
	})
	return findings
}

// Blocked reports whether any finding has severity block.
func Blocked(findings []Finding) bool {
	for _, finding := range findings {
		if finding.Severity == SeverityBlock {
			return true
		}
	}
	return false
}

// Resolve picks the version a qualifier names among a skill's versions
// (any order). Stable: highest approved. Latest: highest approved or pending.
// Revision or Digest: that version; rejected or yanked answers a *RuleError
// with CodeGone and Details{"state": ...}; unknown answers CodeNotFound.
func Resolve(versions []VersionRef, q Qualifier) (VersionRef, error) {
	var selected VersionRef
	explicit := q.Revision != 0 || q.Digest != ""
	for _, v := range versions {
		if explicit {
			if q.Revision != 0 && v.Revision != q.Revision || q.Digest != "" && v.Digest != q.Digest {
				continue
			}
			if v.ReviewState == ReviewRejected || v.ReviewState == ReviewYanked {
				return VersionRef{}, &RuleError{Status: 410, Code: CodeGone, Message: "version is no longer available", Details: map[string]any{"state": v.ReviewState}}
			}
			return v, nil
		}
		if v.ReviewState == ReviewApproved || q.Latest && v.ReviewState == ReviewPending {
			if v.Revision > selected.Revision {
				selected = v
			}
		}
	}
	if selected.Revision != 0 {
		return selected, nil
	}
	return VersionRef{}, &RuleError{Status: 404, Code: CodeNotFound, Message: "version not found"}
}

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
// unchanged parent digest (a non-parent duplicate is CodeConflict with
// Details{"existing": VersionRef}), note required from revision 2 and bounded (CodeInvalid),
// block findings (CodeLintBlocked with Details{"findings": ...}). The initial
// review follows D4: a person's version is approved by the publisher; an
// agent's version is pending under agentPublish=review and approved by its
// owner under direct. now is supplied by the caller through Review.At after
// the call; DecidePublish leaves At nil.
// Only KindSystem gets the bootstrap/maintainership exception, regardless of
// subject. Notes must be valid UTF-8 text without NUL.
func DecidePublish(in PublishInput) (PublishDecision, error) {
	target := Target{Skill: in.Skill, Maintainers: in.Maintainers}
	system := in.Caller.Kind == KindSystem
	if !Can(in.Caller, ActionPublish, target) {
		return PublishDecision{}, &RuleError{Status: 403, Code: CodeForbidden, Message: "publish permission and maintainership are required"}
	}
	if in.Name == BootstrapSkill && !system || in.Skill != nil && in.Skill.Status == StatusArchived {
		return PublishDecision{}, &RuleError{Status: 409, Code: CodeNameTaken, Message: "skill name is reserved or archived"}
	}
	var base *VersionRef
	next := 1
	for i := range in.Versions {
		v := &in.Versions[i]
		if v.Revision >= next {
			next = v.Revision + 1
		}
		if v.ReviewState != ReviewRejected && (base == nil || v.Revision > base.Revision) {
			base = v
		}
	}
	if base == nil && in.Parent != nil || base != nil && (in.Parent == nil || *in.Parent != base.Revision) {
		var latest any
		if base != nil {
			latest = *base
		}
		return PublishDecision{}, &RuleError{Status: 409, Code: CodeStaleBase, Message: "parent must be the highest non-rejected revision", Details: map[string]any{"latest": latest}}
	}
	if base != nil && in.Digest == base.Digest {
		return PublishDecision{Unchanged: true, Revision: base.Revision}, nil
	}
	for _, v := range in.Versions {
		if v.Digest == in.Digest {
			return PublishDecision{}, &RuleError{Status: 409, Code: CodeConflict, Message: fmt.Sprintf("this content is already revision %d", v.Revision), Details: map[string]any{"existing": v}}
		}
	}
	if !utf8.ValidString(in.Note) || strings.IndexByte(in.Note, 0) >= 0 {
		return PublishDecision{}, &RuleError{Status: 400, Code: CodeInvalid, Message: "note must be valid UTF-8 text without NUL", Details: map[string]any{"path": "note"}}
	}
	if next >= 2 && strings.TrimSpace(in.Note) == "" || len(in.Note) > MaxNoteBytes {
		return PublishDecision{}, &RuleError{Status: 400, Code: CodeInvalid, Message: "note is required from revision 2 and must not exceed 2048 bytes", Details: map[string]any{"path": "note"}}
	}
	if Blocked(in.Findings) {
		return PublishDecision{}, &RuleError{Status: 422, Code: CodeLintBlocked, Message: "skill tree has blocking lint findings", Details: map[string]any{"findings": in.Findings}}
	}
	review := Review{State: ReviewApproved}
	switch {
	case system || in.Caller.Kind == KindPerson:
		review.By = &in.Caller.Person
	case in.Workspace.AgentPublish == AgentPublishDirect:
		review.By = in.Owner
	default:
		review.State = ReviewPending
	}
	return PublishDecision{Revision: next, Review: review}, nil
}

// DecideReview checks a review transition: decision is "approve", "reject" or
// "yank". approve/reject need state pending; yank needs approved; otherwise
// CodeConflict. Returns the new state.
func DecideReview(current, decision string) (string, error) {
	switch {
	case current == ReviewPending && decision == "approve":
		return ReviewApproved, nil
	case current == ReviewPending && decision == "reject":
		return ReviewRejected, nil
	case current == ReviewApproved && decision == "yank":
		return ReviewYanked, nil
	}
	return "", &RuleError{Status: 409, Code: CodeConflict, Message: "review transition is not allowed"}
}

// InitialMaintainers are the maintainers of a skill created by caller: the
// caller, and for an agent also its owner.
func InitialMaintainers(c Caller) []string {
	if c.Kind == KindAgent {
		return []string{c.Person.Sub, c.OwnerSub}
	}
	return []string{c.Person.Sub}
}

// SelectorMatches reports whether a stable skill (name, tags) is in a feed's
// selection.
func SelectorMatches(s FeedSelector, name string, tags []string) bool {
	if name == BootstrapSkill || s.All || slices.Contains(s.Skills, name) {
		return true
	}
	for _, tag := range tags {
		if slices.Contains(s.Tags, tag) {
			return true
		}
	}
	return false
}

// ValidateSelector checks a feed selector: exactly one of All, Tags, Skills is
// used; entries are valid tags or names; at most 50 entries.
func ValidateSelector(s FeedSelector) error {
	used := 0
	if s.All {
		used++
	}
	if len(s.Tags) > 0 {
		used++
	}
	if len(s.Skills) > 0 {
		used++
	}
	valid := used == 1 && len(s.Tags)+len(s.Skills) <= 50
	for _, tag := range s.Tags {
		valid = valid && ValidTag(tag)
	}
	for _, name := range s.Skills {
		valid = valid && ValidName(name)
	}
	if !valid {
		return &RuleError{Status: 400, Code: CodeInvalid, Message: "selector must use exactly one of all, tags or skills, with at most 50 valid entries", Details: map[string]any{"path": "selector"}}
	}
	return nil
}
