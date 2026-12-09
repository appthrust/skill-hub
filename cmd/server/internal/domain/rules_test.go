package domain

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func requireRuleError(t *testing.T, err error, status int, code string, details map[string]any) {
	t.Helper()
	var got *RuleError
	if !errors.As(err, &got) {
		t.Fatalf("expected RuleError %s, got %v", code, err)
	}
	if got.Status != status || got.Code != code || !reflect.DeepEqual(got.Details, details) || got.Message == "" {
		t.Fatalf("error = %#v; want status=%d code=%s details=%#v", got, status, code, details)
	}
}

func TestCan(t *testing.T) {
	all := []string{PermRead, PermPublish, PermReview, PermAdmin}
	columns := []struct {
		name   string
		caller Caller
	}{
		{"person", Caller{Kind: KindPerson, Person: Person{Sub: "owner"}, Permissions: all[:3]}},
		{"admin", Caller{Kind: KindPerson, Person: Person{Sub: "admin"}, Permissions: all}},
		{"user-key", Caller{Kind: KindPerson, Person: Person{Sub: "owner"}, KeyName: "key", Permissions: all}},
		{"agent-key", Caller{Kind: KindAgent, Person: Person{Sub: "agent:a"}, OwnerSub: "owner", KeyName: "key", Permissions: all}},
		{"agent-no-key", Caller{Kind: KindAgent, Person: Person{Sub: "agent:a"}, OwnerSub: "owner", Permissions: all}},
		{"reader", Caller{Kind: KindPerson, Person: Person{Sub: "reader"}, Permissions: []string{PermRead}}},
		{"maintainer", Caller{Kind: KindPerson, Person: Person{Sub: "owner"}}},
		{"feed", Caller{Kind: KindFeed, Person: Person{Sub: "feed:f"}, Permissions: all}},
		{"unknown", Caller{Kind: "component", Person: Person{Sub: "owner"}, Permissions: all}},
	}
	skill := &Skill{Name: "example", Status: StatusActive}
	own := Target{Skill: skill, Maintainers: []string{"owner"}}
	other := Target{Skill: skill, Maintainers: []string{"someone-else"}}
	rows := []struct {
		name   string
		action Action
		target Target
		want   []bool
	}{
		{"read", ActionRead, own, []bool{true, true, true, true, true, true, false, true, false}},
		{"publish-new", ActionPublish, Target{}, []bool{true, true, true, true, true, false, false, false, false}},
		{"publish-owned", ActionPublish, own, []bool{true, false, true, true, true, false, false, false, false}},
		{"publish-other", ActionPublish, other, []bool{false, false, false, false, false, false, false, false, false}},
		{"review", ActionReview, own, []bool{true, true, false, false, false, false, false, false, false}},
		{"set-status", ActionSetStatus, own, []bool{true, true, false, false, false, false, true, false, false}},
		{"set-other-status", ActionSetStatus, other, []bool{true, true, false, false, false, false, false, false, false}},
		{"leave-archive", ActionSetStatus, Target{Skill: &Skill{Status: StatusArchived}, Maintainers: own.Maintainers}, []bool{false, true, false, false, false, false, false, false, false}},
		{"archive", ActionArchive, own, []bool{false, true, false, false, false, false, false, false, false}},
		{"maintainers", ActionSetMaintainers, own, []bool{true, true, false, false, false, false, true, false, false}},
		{"other-maintainers", ActionSetMaintainers, other, []bool{false, true, false, false, false, false, false, false, false}},
		{"feedback", ActionFeedback, other, []bool{true, true, true, true, true, false, false, false, false}},
		{"agents", ActionManageAgents, own, []bool{false, true, false, false, false, false, false, false, false}},
		{"own-feeds", ActionManageFeeds, own, []bool{true, true, false, false, false, true, true, false, false}},
		{"all-feeds", ActionManageAllFeeds, own, []bool{false, true, false, false, false, false, false, false, false}},
		{"settings", ActionSettings, own, []bool{false, true, false, false, false, false, false, false, false}},
		{"unknown", Action("unknown"), own, []bool{false, false, false, false, false, false, false, false, false}},
	}
	for _, row := range rows {
		for i, col := range columns {
			t.Run(row.name+"/"+col.name, func(t *testing.T) {
				if got := Can(col.caller, row.action, row.target); got != row.want[i] {
					t.Errorf("Can = %v, want %v", got, row.want[i])
				}
			})
		}
	}
	for _, kind := range []string{KindPerson, KindAgent, KindFeed} {
		for _, action := range []Action{ActionRead, ActionPublish, ActionFeedback, ActionReview, ActionArchive, ActionManageAgents, ActionManageAllFeeds, ActionSettings} {
			t.Run("unscoped/"+kind+"/"+string(action), func(t *testing.T) {
				if Can(Caller{Kind: kind, Person: Person{Sub: "owner"}, OwnerSub: "owner"}, action, own) {
					t.Fatal("missing permission granted")
				}
			})
		}
	}
	t.Run("agent-is-maintainer", func(t *testing.T) {
		c := columns[3].caller
		if !Can(c, ActionPublish, Target{Skill: skill, Maintainers: []string{"agent:a"}}) {
			t.Fatal("direct agent maintainership denied")
		}
	})
	t.Run("person-cannot-borrow-owner", func(t *testing.T) {
		c := Caller{Kind: KindPerson, Person: Person{Sub: "other"}, OwnerSub: "owner", Permissions: all}
		if Can(c, ActionPublish, own) {
			t.Fatal("person borrowed agent-owner relationship")
		}
	})
}

func TestResolve(t *testing.T) {
	versions := []VersionRef{
		{Revision: 6, Digest: "six", ReviewState: ReviewYanked},
		{Revision: 3, Digest: "three", ReviewState: ReviewApproved},
		{Revision: 5, Digest: "five", ReviewState: ReviewRejected},
		{Revision: 1, Digest: "one", ReviewState: ReviewApproved},
		{Revision: 4, Digest: "four", ReviewState: ReviewPending},
	}
	for _, tc := range []struct {
		name     string
		versions []VersionRef
		q        Qualifier
		rev      int
		status   int
		code     string
		details  map[string]any
	}{
		{"stable", versions, Qualifier{}, 3, 0, "", nil},
		{"latest", versions, Qualifier{Latest: true}, 4, 0, "", nil},
		{"revision", versions, Qualifier{Revision: 1}, 1, 0, "", nil},
		{"digest", versions, Qualifier{Digest: "four"}, 4, 0, "", nil},
		{"pending-revision", versions, Qualifier{Revision: 4}, 4, 0, "", nil},
		{"yanked", versions, Qualifier{Revision: 6}, 0, 410, CodeGone, map[string]any{"state": ReviewYanked}},
		{"rejected", versions, Qualifier{Digest: "five"}, 0, 410, CodeGone, map[string]any{"state": ReviewRejected}},
		{"unknown-revision", versions, Qualifier{Revision: 9}, 0, 404, CodeNotFound, nil},
		{"unknown-digest", versions, Qualifier{Digest: "absent"}, 0, 404, CodeNotFound, nil},
		{"empty", nil, Qualifier{}, 0, 404, CodeNotFound, nil},
		{"only-pending-stable", []VersionRef{versions[4]}, Qualifier{}, 0, 404, CodeNotFound, nil},
		{"only-pending-latest", []VersionRef{versions[4]}, Qualifier{Latest: true}, 4, 0, "", nil},
		{"only-gone-latest", []VersionRef{versions[0], versions[2]}, Qualifier{Latest: true}, 0, 404, CodeNotFound, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(tc.versions, tc.q)
			if tc.code != "" {
				requireRuleError(t, err, tc.status, tc.code, tc.details)
			} else if err != nil || got.Revision != tc.rev {
				t.Fatalf("Resolve = %#v, %v; want rev %d", got, err, tc.rev)
			}
		})
	}
}

func TestDecidePublish(t *testing.T) {
	person := Person{Sub: "owner", Name: "Owner"}
	caller := Caller{Kind: KindPerson, Person: person, Permissions: []string{PermPublish}}
	base := VersionRef{Revision: 2, Digest: "old", ReviewState: ReviewPending, Publisher: person}
	parent := 2
	blocked := []Finding{{Rule: "secret.access-key", Severity: SeverityBlock, Path: "SKILL.md", Line: 2, Message: "Credential shape"}}
	fresh := func() PublishInput {
		return PublishInput{Caller: caller, Name: "example", Skill: &Skill{Name: "example", Status: StatusActive}, Maintainers: []string{person.Sub}, Versions: []VersionRef{base}, Parent: &parent, Digest: "new", Note: "Changed behavior", Workspace: Workspace{AgentPublish: AgentPublishReview}}
	}
	for _, tc := range []struct {
		name    string
		change  func(*PublishInput)
		status  int
		code    string
		details map[string]any
	}{
		{"no-permission", func(in *PublishInput) { in.Caller.Permissions = nil }, 403, CodeForbidden, nil},
		{"not-maintainer", func(in *PublishInput) { in.Maintainers = nil }, 403, CodeForbidden, nil},
		{"reserved", func(in *PublishInput) { in.Name = BootstrapSkill; in.Skill = nil; in.Parent = nil; in.Versions = nil }, 409, CodeNameTaken, nil},
		{"reserved-existing", func(in *PublishInput) { in.Name = BootstrapSkill }, 409, CodeNameTaken, nil},
		{"archived", func(in *PublishInput) { in.Skill.Status = StatusArchived }, 409, CodeNameTaken, nil},
		{"missing-parent", func(in *PublishInput) { in.Parent = nil }, 409, CodeStaleBase, map[string]any{"latest": base}},
		{"stale-parent", func(in *PublishInput) { n := 1; in.Parent = &n }, 409, CodeStaleBase, map[string]any{"latest": base}},
		{"new-with-parent", func(in *PublishInput) { in.Skill = nil; in.Versions = nil }, 409, CodeStaleBase, map[string]any{"latest": nil}},
		{"blank-note", func(in *PublishInput) { in.Note = " \t\n" }, 400, CodeInvalid, map[string]any{"path": "note"}},
		{"long-note", func(in *PublishInput) { in.Note = strings.Repeat("x", MaxNoteBytes+1) }, 400, CodeInvalid, map[string]any{"path": "note"}},
		{"multibyte-long-note", func(in *PublishInput) { in.Note = strings.Repeat("界", MaxNoteBytes/3+1) }, 400, CodeInvalid, map[string]any{"path": "note"}},
		{"invalid-utf8-note", func(in *PublishInput) { in.Note = "update\xff" }, 400, CodeInvalid, map[string]any{"path": "note"}},
		{"nul-note", func(in *PublishInput) { in.Note = "update\x00summary" }, 400, CodeInvalid, map[string]any{"path": "note"}},
		{"blocked", func(in *PublishInput) { in.Findings = blocked }, 422, CodeLintBlocked, map[string]any{"findings": blocked}},
		{"permission-first", func(in *PublishInput) {
			in.Caller.Permissions = nil
			in.Name = BootstrapSkill
			in.Parent = nil
			in.Note = ""
			in.Findings = blocked
		}, 403, CodeForbidden, nil},
		{"name-before-parent", func(in *PublishInput) {
			in.Skill.Status = StatusArchived
			in.Parent = nil
			in.Note = ""
			in.Findings = blocked
		}, 409, CodeNameTaken, nil},
		{"parent-before-unchanged", func(in *PublishInput) { in.Parent = nil; in.Digest = base.Digest }, 409, CodeStaleBase, map[string]any{"latest": base}},
		{"note-before-lint", func(in *PublishInput) { in.Note = ""; in.Findings = blocked }, 400, CodeInvalid, map[string]any{"path": "note"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := fresh()
			tc.change(&in)
			_, err := DecidePublish(in)
			requireRuleError(t, err, tc.status, tc.code, tc.details)
		})
	}
	for _, tc := range []struct {
		name      string
		change    func(*PublishInput)
		revision  int
		state     string
		by        *Person
		unchanged bool
	}{
		{"person", func(*PublishInput) {}, 3, ReviewApproved, &person, false},
		{"person-key", func(in *PublishInput) { in.Caller.KeyName = "user-key" }, 3, ReviewApproved, &person, false},
		{"new", func(in *PublishInput) { in.Skill = nil; in.Parent = nil; in.Versions = nil; in.Note = "" }, 1, ReviewApproved, &person, false},
		{"maximum-note", func(in *PublishInput) { in.Note = strings.Repeat("x", MaxNoteBytes) }, 3, ReviewApproved, &person, false},
		{"warn", func(in *PublishInput) { in.Findings = []Finding{{Severity: SeverityWarn}} }, 3, ReviewApproved, &person, false},
		{"agent-review", func(in *PublishInput) {
			in.Caller = Caller{Kind: KindAgent, Person: Person{Sub: "agent:a"}, OwnerSub: person.Sub, Permissions: []string{PermPublish}}
			in.Owner = &person
		}, 3, ReviewPending, nil, false},
		{"agent-default-review", func(in *PublishInput) {
			in.Caller = Caller{Kind: KindAgent, Person: Person{Sub: "agent:a"}, OwnerSub: person.Sub, Permissions: []string{PermPublish}}
			in.Workspace.AgentPublish = ""
			in.Owner = &person
		}, 3, ReviewPending, nil, false},
		{"agent-direct", func(in *PublishInput) {
			in.Caller = Caller{Kind: KindAgent, Person: Person{Sub: "agent:a"}, OwnerSub: person.Sub, Permissions: []string{PermPublish}}
			in.Owner = &person
			in.Workspace.AgentPublish = AgentPublishDirect
		}, 3, ReviewApproved, &person, false},
		{"unchanged-before-note-and-lint", func(in *PublishInput) { in.Digest = base.Digest; in.Note = ""; in.Findings = blocked }, 2, "", nil, true},
		{"rejected-not-base-but-counts-sequence", func(in *PublishInput) {
			in.Versions = append(in.Versions, VersionRef{Revision: 8, ReviewState: ReviewRejected})
		}, 9, ReviewApproved, &person, false},
		{"yanked-is-base", func(in *PublishInput) { in.Versions[0].ReviewState = ReviewYanked }, 3, ReviewApproved, &person, false},
		{"all-rejected", func(in *PublishInput) {
			in.Versions = []VersionRef{{Revision: 1, ReviewState: ReviewRejected}}
			in.Parent = nil
		}, 2, ReviewApproved, &person, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := fresh()
			tc.change(&in)
			got, err := DecidePublish(in)
			want := PublishDecision{Unchanged: tc.unchanged, Revision: tc.revision, Review: Review{State: tc.state, By: tc.by}}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("DecidePublish = %#v, %v; want %#v", got, err, want)
			}
		})
	}
	t.Run("bootstrap-system", func(t *testing.T) {
		in := fresh()
		in.Name = BootstrapSkill
		in.Caller.Kind = KindSystem
		in.Caller.Person = Person{Sub: "system", Name: "Skill Hub"}
		in.Maintainers = nil
		got, err := DecidePublish(in)
		if err != nil || got.Review.State != ReviewApproved || !reflect.DeepEqual(got.Review.By, &in.Caller.Person) || got.Review.At != nil {
			t.Fatalf("system publish = %#v, %v", got, err)
		}
	})
}

func TestDecideReview(t *testing.T) {
	for _, state := range []string{ReviewPending, ReviewApproved, ReviewRejected, ReviewYanked} {
		for _, decision := range []string{"approve", "reject", "yank", "unknown"} {
			t.Run(state+"/"+decision, func(t *testing.T) {
				want := ""
				if state == ReviewPending && decision == "approve" {
					want = ReviewApproved
				}
				if state == ReviewPending && decision == "reject" {
					want = ReviewRejected
				}
				if state == ReviewApproved && decision == "yank" {
					want = ReviewYanked
				}
				got, err := DecideReview(state, decision)
				if want == "" {
					requireRuleError(t, err, 409, CodeConflict, nil)
				} else if err != nil || got != want {
					t.Fatalf("transition = %q, %v; want %q", got, err, want)
				}
			})
		}
	}
}

func TestInitialMaintainers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		caller Caller
		want   []string
	}{
		{"person", Caller{Kind: KindPerson, Person: Person{Sub: "alice"}}, []string{"alice"}},
		{"agent", Caller{Kind: KindAgent, Person: Person{Sub: "agent:a"}, OwnerSub: "alice"}, []string{"agent:a", "alice"}},
		{"system", Caller{Kind: KindPerson, Person: Person{Sub: "system"}}, []string{"system"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := InitialMaintainers(tc.caller); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("maintainers = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSelectors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		s       FeedSelector
		valid   bool
		matches bool
	}{
		{"all", FeedSelector{All: true}, true, true},
		{"any-tag", FeedSelector{Tags: []string{"other", "go"}}, true, true},
		{"unmatched-tag", FeedSelector{Tags: []string{"other"}}, true, false},
		{"skill", FeedSelector{Skills: []string{"other", "example"}}, true, true},
		{"unmatched-skill", FeedSelector{Skills: []string{"other"}}, true, false},
		{"empty", FeedSelector{}, false, false},
		{"all-tags", FeedSelector{All: true, Tags: []string{"go"}}, false, false},
		{"all-skills", FeedSelector{All: true, Skills: []string{"example"}}, false, false},
		{"tags-skills", FeedSelector{Tags: []string{"go"}, Skills: []string{"example"}}, false, false},
		{"invalid-tag", FeedSelector{Tags: []string{"Go"}}, false, false},
		{"invalid-name", FeedSelector{Skills: []string{"bad_name"}}, false, false},
		{"empty-entry", FeedSelector{Tags: []string{""}}, false, false},
		{"duplicates", FeedSelector{Tags: []string{"go", "go"}}, true, true},
		{"50", FeedSelector{Tags: strings.Fields(strings.Repeat("go ", 50))}, true, true},
		{"51", FeedSelector{Tags: strings.Fields(strings.Repeat("go ", 51))}, false, false},
		{"51-skills", FeedSelector{Skills: strings.Fields(strings.Repeat("example ", 51))}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSelector(tc.s)
			if !tc.valid {
				requireRuleError(t, err, 400, CodeInvalid, map[string]any{"path": "selector"})
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := SelectorMatches(tc.s, "example", []string{"go", "cli"}); got != tc.matches {
				t.Fatalf("matches = %v", got)
			}
			if !SelectorMatches(tc.s, BootstrapSkill, nil) {
				t.Fatal("bootstrap must always be selected")
			}
		})
	}
}

func TestDecidePublishDuplicateContent(t *testing.T) {
	for _, state := range []string{ReviewApproved, ReviewPending, ReviewRejected, ReviewYanked} {
		t.Run(state, func(t *testing.T) {
			older := VersionRef{Revision: 1, Digest: "original", ReviewState: state}
			base := VersionRef{Revision: 2, Digest: "changed", ReviewState: ReviewApproved}
			parent := 2
			in := PublishInput{
				Caller: Caller{Kind: KindPerson, Person: Person{Sub: "owner"}, Permissions: []string{PermPublish}},
				Skill:  &Skill{Name: "example", Status: StatusActive},
				Name:   "example", Maintainers: []string{"owner"},
				Versions: []VersionRef{base, older}, Parent: &parent,
				Digest:   older.Digest, // Missing note and block must not hide the duplicate.
				Findings: []Finding{{Severity: SeverityBlock}},
			}
			_, err := DecidePublish(in)
			requireRuleError(t, err, 409, CodeConflict, map[string]any{"existing": older})
			if err.Error() != "conflict: this content is already revision 1" {
				t.Fatalf("duplicate error = %v", err)
			}
			in.Parent = nil
			_, err = DecidePublish(in)
			requireRuleError(t, err, 409, CodeStaleBase, map[string]any{"latest": base})
		})
	}
}

func TestPublishSystemRequiresInternalCaller(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind string
		key  string
	}{
		{"person-session", KindPerson, ""},
		{"user-key", KindPerson, "key"},
		{"agent-key", KindAgent, "key"},
		{"agent-without-key", KindAgent, ""},
		{"feed", KindFeed, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := PublishInput{
				Caller: Caller{Kind: tc.kind, KeyName: tc.key, Person: Person{Sub: "system"}, Permissions: []string{PermPublish}},
				Name:   "example", Skill: &Skill{Name: "example", Status: StatusActive},
				Digest: "new",
			}
			_, err := DecidePublish(in)
			requireRuleError(t, err, 403, CodeForbidden, nil)

			in.Skill = nil
			in.Name = BootstrapSkill
			_, err = DecidePublish(in)
			if tc.kind == KindFeed {
				requireRuleError(t, err, 403, CodeForbidden, nil)
			} else {
				requireRuleError(t, err, 409, CodeNameTaken, nil)
			}

			if tc.kind == KindAgent {
				in.Name = "example"
				decision, err := DecidePublish(in)
				if err != nil || decision.Review.State != ReviewPending || decision.Review.By != nil {
					t.Fatalf("agent must still require review: %#v, %v", decision, err)
				}
			}
		})
	}
}

func TestCanSystem(t *testing.T) {
	caller := Caller{Kind: KindSystem, Person: Person{Sub: "system"}, Permissions: []string{PermRead, PermPublish, PermReview, PermAdmin}}
	target := Target{Skill: &Skill{Name: BootstrapSkill}}
	for _, action := range []Action{ActionRead, ActionPublish, ActionReview, ActionSetStatus, ActionArchive, ActionSetMaintainers, ActionFeedback, ActionManageAgents, ActionManageFeeds, ActionManageAllFeeds, ActionSettings} {
		t.Run(string(action), func(t *testing.T) {
			if got := Can(caller, action, target); got != (action == ActionPublish) {
				t.Fatalf("system Can(%s) = %v", action, got)
			}
		})
	}
	caller.Permissions = nil
	if Can(caller, ActionPublish, target) {
		t.Fatal("system must still hold skills:publish")
	}
}
