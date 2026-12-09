package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
	"github.com/lib/pq"
)

// Service is the common transactional operation boundary for HTTP and MCP.
type Service struct {
	Store       *Store
	WorkspaceID string
}

var _ registry.Service = (*Service)(nil)

func NewService(s *Store, workspace string) *Service {
	return &Service{Store: s, WorkspaceID: workspace}
}
func (s *Service) Do(ctx context.Context, write bool, fn func(*Tx) error) error {
	return s.Store.InWorkspace(ctx, s.WorkspaceID, write, fn)
}
func (s *Service) Publish(ctx context.Context, c domain.Caller, r registry.PublishRequest) (v domain.Version, created bool, err error) {
	err = s.Do(ctx, true, func(t *Tx) error { var e error; v, created, e = t.Publish(c, r); return e })
	return
}
func (s *Service) Feedback(ctx context.Context, c domain.Caller, name string, revision int, outcome, note string) (f domain.Feedback, err error) {
	err = s.Do(ctx, true, func(t *Tx) error { var e error; f, e = t.Feedback(c, name, revision, outcome, note); return e })
	return
}
func (s *Service) File(ctx context.Context, id, path string) (entry domain.FileEntry, data []byte, err error) {
	err = s.Do(ctx, false, func(t *Tx) error { var e error; entry, data, e = t.File(id, path); return e })
	return
}
func (s *Service) Artifact(ctx context.Context, id string, format domain.ArtifactFormat) (a domain.ArtifactRef, data []byte, err error) {
	err = s.Do(ctx, true, func(t *Tx) error { var e error; a, data, e = t.Artifact(id, format); return e })
	return
}
func (s *Service) RecordFetch(ctx context.Context, id string, actor domain.Person) error {
	return s.Do(ctx, true, func(t *Tx) error {
		_, err := t.versionByID(id)
		if err != nil {
			return err
		}
		return t.Exec(`INSERT INTO skillhub_fetch(version_id,actor_sub,actor_name,day,at) VALUES($1,$2,$3,($4::timestamptz AT TIME ZONE 'UTC')::date,$4) ON CONFLICT DO NOTHING`, id, actor.Sub, actor.Name, t.Now())
	})
}
func (s *Service) Resolve(ctx context.Context, sel domain.FeedSelector, name string, q domain.Qualifier) (item registry.Listed, err error) {
	err = s.Do(ctx, false, func(t *Tx) error { var e error; item, e = t.Resolve(sel, name, q); return e })
	return
}
func (t *Tx) Resolve(sel domain.FeedSelector, name string, q domain.Qualifier) (registry.Listed, error) {
	var out registry.Listed
	s, err := t.Skill(name)
	if err != nil {
		return out, err
	}
	if s.Status == domain.StatusArchived || !domain.SelectorMatches(sel, s.Name, s.Tags) {
		return out, NotFound()
	}
	vs, err := t.versions(name)
	if err != nil {
		return out, err
	}
	refs := make([]domain.VersionRef, 0, len(vs))
	for _, v := range vs {
		refs = append(refs, ref(v))
	}
	chosen, err := domain.Resolve(refs, q)
	if err != nil {
		var rule *domain.RuleError
		if errors.As(err, &rule) && rule.Code == domain.CodeGone {
			for _, v := range vs {
				if (q.Revision != 0 && v.Revision == q.Revision) || (q.Digest != "" && v.Digest == q.Digest) {
					rule.Details["comment"] = v.Review.Comment
					break
				}
			}
		}
		return out, err
	}
	v, err := t.Version(name, chosen.Revision)
	return registry.Listed{Skill: s, Version: v}, err
}
func (s *Service) List(ctx context.Context, sel domain.FeedSelector) ([]registry.Listed, error) {
	return s.Search(ctx, sel, "", "", 0)
}
func (s *Service) Search(ctx context.Context, sel domain.FeedSelector, query, tag string, limit int) (out []registry.Listed, err error) {
	out = []registry.Listed{}
	err = s.Do(ctx, false, func(t *Tx) error {
		rows, e := t.SQL.QueryContext(t.Context, `SELECT s.name FROM skillhub_skill s JOIN skillhub_version v ON v.skill_id=s.id AND v.revision=(SELECT max(revision) FROM skillhub_version WHERE skill_id=s.id AND review_state='approved') WHERE s.workspace_id=$1 AND s.status<>'archived' AND ($2='' OR strpos(lower(s.name||' '||v.description||' '||array_to_string(v.tags,' ')||' '||v.skill_md),lower($2))>0) AND ($3='' OR $3=ANY(v.tags)) ORDER BY s.name`, t.WorkspaceID, query, tag)
		if e != nil {
			return e
		}
		names := []string{}
		for rows.Next() {
			var name string
			if e := rows.Scan(&name); e != nil {
				rows.Close()
				return e
			}
			names = append(names, name)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if limit > domain.SearchResultCap {
			limit = domain.SearchResultCap
		}
		for _, name := range names {
			item, e := t.Resolve(sel, name, domain.Qualifier{})
			var rule *domain.RuleError
			if errors.As(translate(e), &rule) && rule.Code == domain.CodeNotFound {
				continue
			}
			if e != nil {
				return e
			}
			out = append(out, item)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
		return nil
	})
	return
}
func (s *Service) Status(ctx context.Context, c domain.Caller, installed []registry.InstalledSkill) (out []registry.InstalledStatus, err error) {
	if !domain.Can(c, domain.ActionRead, domain.Target{}) {
		return nil, Forbidden()
	}
	if len(installed) > domain.MaxSubjects {
		return nil, Invalid("Too many installed skills")
	}
	out = []registry.InstalledStatus{}
	err = s.Do(ctx, false, func(t *Tx) error {
		for _, i := range installed {
			status := registry.InstalledStatus{Name: i.Name, State: "unknown"}
			skill, e := t.Skill(i.Name)
			if errors.Is(e, sql.ErrNoRows) {
				out = append(out, status)
				continue
			}
			if e != nil {
				return e
			}
			if skill.Status == domain.StatusArchived {
				out = append(out, status)
				continue
			}
			status.Stable = skill.Stable
			vs, e := t.versions(i.Name)
			if e != nil {
				return e
			}
			for _, v := range vs {
				if v.Digest == i.Digest {
					r := ref(v)
					status.Have = &r
					break
				}
			}
			switch {
			case status.Have == nil:
				status.State = "modified"
			case status.Have.ReviewState == domain.ReviewYanked:
				status.State = "yanked"
			case skill.Status == domain.StatusDeprecated:
				status.State = "deprecated"
			case skill.Stable != nil && status.Have.Revision == skill.Stable.Revision:
				status.State = "current"
			default:
				status.State = "behind"
			}
			out = append(out, status)
		}
		return nil
	})
	return
}
func (t *Tx) Feedback(c domain.Caller, name string, revision int, outcome, note string) (domain.Feedback, error) {
	if !domain.Can(c, domain.ActionFeedback, domain.Target{}) {
		return domain.Feedback{}, Forbidden()
	}
	status, err := t.VisibleSkill(c, name)
	if err != nil {
		return domain.Feedback{}, err
	}
	if status == domain.StatusArchived {
		return domain.Feedback{}, fail(409, domain.CodeConflict, "Archived skills do not accept feedback")
	}
	if (outcome != domain.OutcomeWorked && outcome != domain.OutcomeFailed) || !text(note, 0, domain.FeedbackNoteSize) || len(note) > domain.FeedbackNoteSize {
		return domain.Feedback{}, Invalid("Invalid feedback outcome or note")
	}
	if _, err := t.Version(name, revision); err != nil {
		return domain.Feedback{}, err
	}
	f := domain.Feedback{Actor: c.Person, Revision: revision, Outcome: outcome, Note: note, UpdatedAt: t.Now()}
	err = t.Exec(`INSERT INTO skillhub_feedback(skill_id,actor_sub,actor_name,revision,outcome,note,updated_at) SELECT id,$3,$4,$5,$6,$7,$8 FROM skillhub_skill WHERE workspace_id=$1 AND name=$2 ON CONFLICT(skill_id,actor_sub) DO UPDATE SET actor_name=excluded.actor_name,revision=excluded.revision,outcome=excluded.outcome,note=excluded.note,updated_at=excluded.updated_at`, t.WorkspaceID, name, c.Person.Sub, c.Person.Name, revision, outcome, note, f.UpdatedAt)
	return f, err
}
func (t *Tx) FeedbackList(name string) ([]domain.Feedback, error) {
	if _, err := t.Skill(name); err != nil {
		return nil, err
	}
	rows, err := t.SQL.QueryContext(t.Context, `SELECT f.actor_sub,f.actor_name,f.revision,f.outcome,f.note,f.updated_at FROM skillhub_feedback f JOIN skillhub_skill s ON s.id=f.skill_id WHERE s.workspace_id=$1 AND s.name=$2 ORDER BY f.updated_at DESC,f.actor_sub LIMIT 200`, t.WorkspaceID, name)
	if err != nil {
		return nil, err
	}
	out := []domain.Feedback{}
	for rows.Next() {
		var f domain.Feedback
		if err := rows.Scan(&f.Actor.Sub, &f.Actor.Name, &f.Revision, &f.Outcome, &f.Note, &f.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, f)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		if err := t.Hydrate(&out[i].Actor); err != nil {
			return nil, err
		}
	}
	return out, nil
}
func (t *Tx) Fetches(name string) ([]domain.FetchRow, error) {
	s, err := t.Skill(name)
	if err != nil {
		return nil, err
	}
	rows, err := t.SQL.QueryContext(t.Context, `SELECT actor_sub,actor_name,revision,digest,at FROM (SELECT DISTINCT ON (f.actor_sub) f.actor_sub,f.actor_name,v.revision,v.digest,f.at FROM skillhub_fetch f JOIN skillhub_version v ON v.id=f.version_id JOIN skillhub_skill s ON s.id=v.skill_id WHERE s.workspace_id=$1 AND s.name=$2 ORDER BY f.actor_sub,f.at DESC,v.revision DESC) latest ORDER BY at DESC,actor_sub LIMIT 200`, t.WorkspaceID, name)
	if err != nil {
		return nil, err
	}
	out := []domain.FetchRow{}
	for rows.Next() {
		var f domain.FetchRow
		if err := rows.Scan(&f.Actor.Sub, &f.Actor.Name, &f.Revision, &f.Digest, &f.At); err != nil {
			rows.Close()
			return nil, err
		}
		f.Current = s.Stable != nil && s.Stable.Revision == f.Revision
		out = append(out, f)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		if err := t.Hydrate(&out[i].Actor); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type SkillFilter struct {
	Query, Tag, Publisher, Review, Sort string
	Statuses                            []string
	Offset, Limit                       int
}

func (t *Tx) Skills(c domain.Caller, f SkillFilter) ([]domain.Skill, error) {
	if len(f.Statuses) == 0 {
		f.Statuses = []string{domain.StatusActive, domain.StatusDeprecated}
	}
	for _, status := range f.Statuses {
		switch status {
		case domain.StatusActive, domain.StatusDeprecated:
		case domain.StatusArchived:
			if !domain.Can(c, domain.ActionSettings, domain.Target{}) {
				return nil, Forbidden()
			}
		default:
			return nil, Invalid("Invalid status filter")
		}
	}
	if (f.Publisher != "" && f.Publisher != "person" && f.Publisher != "agent") || (f.Review != "" && f.Review != "pending") {
		return nil, Invalid("Invalid publisher or review filter")
	}
	order := "s.updated_at DESC,s.name"
	switch f.Sort {
	case "", "updated":
	case "name":
		order = "s.name"
	case "fetches":
		order = "(SELECT count(*) FROM skillhub_fetch f JOIN skillhub_version x ON x.id=f.version_id WHERE x.skill_id=s.id AND f.at >= $8::timestamptz - interval '30 days') DESC,s.name"
	default:
		return nil, Invalid("Invalid sort")
	}
	rows, err := t.SQL.QueryContext(t.Context, `SELECT s.name FROM skillhub_skill s LEFT JOIN LATERAL (SELECT * FROM skillhub_version WHERE skill_id=s.id AND review_state IN ('approved','pending') ORDER BY (review_state='approved') DESC,revision DESC LIMIT 1) v ON true WHERE s.workspace_id=$1 AND s.status=ANY($2) AND ($3='' OR strpos(lower(s.name||' '||coalesce(v.description,'')||' '||coalesce(array_to_string(v.tags,' '),'')||' '||coalesce(v.skill_md,'')),lower($3))>0) AND ($4='' OR $4=ANY(v.tags)) AND ($5='' OR ($5='agent')=(v.publisher_sub LIKE 'agent:%')) AND ($6='' OR EXISTS(SELECT 1 FROM skillhub_version p WHERE p.skill_id=s.id AND p.review_state='pending')) AND $8::timestamptz IS NOT NULL ORDER BY `+order+` LIMIT $7 OFFSET $9`, t.WorkspaceID, pq.Array(f.Statuses), f.Query, f.Tag, f.Publisher, f.Review, f.Limit, t.Now(), f.Offset)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, name)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []domain.Skill{}
	for _, name := range names {
		s, e := t.Skill(name)
		if e != nil {
			return nil, e
		}
		out = append(out, s)
	}
	return out, nil
}
func (t *Tx) Versions(c domain.Caller, name string, pending bool, offset, limit int) ([]domain.Version, error) {
	if !pending {
		if _, err := t.Skill(name); err != nil {
			return nil, err
		}
	}
	order := "v.revision DESC"
	if pending {
		order = "v.published_at,v.id"
	}
	rows, err := t.SQL.QueryContext(t.Context, `SELECT `+versionColumns+` FROM skillhub_version v JOIN skillhub_skill s ON s.id=v.skill_id WHERE s.workspace_id=$1 AND (($2 AND v.review_state='pending') OR (NOT $2 AND s.name=$3)) AND ($6 OR s.status<>'archived') ORDER BY `+order+` LIMIT $4 OFFSET $5`, t.WorkspaceID, pending, name, limit, offset, c.KeyName == "")
	if err != nil {
		return nil, err
	}
	out := []domain.Version{}
	for rows.Next() {
		v, e := scanVersion(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		if err := t.completeVersion(&out[i], false); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type TagCount struct {
	Tag    string `json:"tag"`
	Skills int    `json:"skills"`
}

func (t *Tx) Tags() ([]TagCount, error) {
	rows, err := t.SQL.QueryContext(t.Context, `SELECT tag,count(*) FROM skillhub_skill s JOIN skillhub_version v ON v.skill_id=s.id AND v.revision=(SELECT max(revision) FROM skillhub_version WHERE skill_id=s.id AND review_state='approved') CROSS JOIN LATERAL unnest(v.tags) tag WHERE s.workspace_id=$1 AND s.status<>'archived' GROUP BY tag ORDER BY tag`, t.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var tag TagCount
		if err := rows.Scan(&tag.Tag, &tag.Skills); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}
func (t *Tx) Activities(c domain.Caller, skill string, offset, limit int) ([]domain.Activity, error) {
	rows, err := t.SQL.QueryContext(t.Context, `SELECT id,kind,skill_name,revision,actor_sub,actor_name,at,detail FROM skillhub_activity a WHERE workspace_id=$1 AND ($2='' OR skill_name=$2) AND ($5 OR skill_name IS NULL OR EXISTS(SELECT 1 FROM skillhub_skill s WHERE s.workspace_id=a.workspace_id AND s.name=a.skill_name AND s.status<>'archived')) ORDER BY at DESC,id DESC LIMIT $3 OFFSET $4`, t.WorkspaceID, skill, limit, offset, c.KeyName == "")
	if err != nil {
		return nil, err
	}
	out := []domain.Activity{}
	for rows.Next() {
		var a domain.Activity
		if err := rows.Scan(&a.ID, &a.Kind, &a.Skill, &a.Revision, &a.Actor.Sub, &a.Actor.Name, &a.At, &a.Detail); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		if err := t.Hydrate(&out[i].Actor); err != nil {
			return nil, err
		}
	}
	return out, nil
}
func (s *Service) Bootstrap(ctx context.Context, files []domain.FileContent) error {
	return s.Do(ctx, true, func(t *Tx) error {
		c := domain.Caller{Kind: domain.KindSystem, Person: domain.Person{Sub: "system", Name: "Skill Hub"}, Permissions: []string{domain.PermPublish}}
		vs, err := t.versions(domain.BootstrapSkill)
		if err != nil {
			return err
		}
		var parent *int
		for _, v := range vs {
			if v.Review.State != domain.ReviewRejected {
				n := v.Revision
				parent = &n
				break
			}
		}
		_, _, err = s.Publish(t.ContextWithTx(), c, registry.PublishRequest{Name: domain.BootstrapSkill, Parent: parent, Note: "Update the built-in Skill Hub guide", Files: files})
		return err
	})
}
func (s *Service) SeedDev(ctx context.Context) error {
	return s.Do(ctx, true, func(t *Tx) error {
		var count int
		if err := t.SQL.QueryRowContext(t.Context, `SELECT count(*) FROM skillhub_skill WHERE workspace_id=$1 AND name<>$2`, t.WorkspaceID, domain.BootstrapSkill).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return nil
		}
		c := domain.Caller{Kind: domain.KindPerson, Person: domain.Person{Sub: "system", Name: "Skill Hub"}, Permissions: []string{domain.PermRead, domain.PermPublish}}
		for _, name := range []string{"review-checklist", "release-notes"} {
			body := "---\nname: " + name + "\ndescription: A reusable checklist for careful development and clear team communication.\nmetadata:\n  tags: [development]\n---\n\n# " + strings.ReplaceAll(name, "-", " ") + "\n\nRead the changed files, describe the result, and verify the affected behavior.\n"
			if _, _, err := t.Publish(c, registry.PublishRequest{Name: name, Files: []domain.FileContent{{Path: domain.SkillFile, Data: []byte(body)}}}); err != nil {
				return err
			}
		}
		return nil
	})
}
