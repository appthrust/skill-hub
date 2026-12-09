package store

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"unicode/utf8"

	"github.com/appthrust/skill-hub/cmd/server/internal/artifact"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/appthrust/skill-hub/cmd/server/internal/registry"
	"github.com/lib/pq"
	"github.com/oklog/ulid/v2"
	"github.com/pmezard/go-difflib/difflib"
)

const versionColumns = `v.id,s.name,v.revision,v.digest,v.parent,v.note,v.description,v.tags,v.publisher_sub,v.publisher_name,v.published_at,v.review_state,v.review_by_sub,v.review_by_name,v.review_at,v.review_comment,v.size,v.file_count,v.findings`

func scanVersion(row scanner) (domain.Version, error) {
	var v domain.Version
	var bySub, byName *string
	var findings []byte
	err := row.Scan(&v.ID, &v.Skill, &v.Revision, &v.Digest, &v.Parent, &v.Note, &v.Description, pq.Array(&v.Tags), &v.Publisher.Sub, &v.Publisher.Name, &v.PublishedAt, &v.Review.State, &bySub, &byName, &v.Review.At, &v.Review.Comment, &v.Size, &v.FileCount, &findings)
	if err != nil {
		return v, err
	}
	if bySub != nil {
		v.Review.By = &domain.Person{Sub: *bySub}
		if byName != nil {
			v.Review.By.Name = *byName
		}
	}
	err = json.Unmarshal(findings, &v.Findings)
	return v, err
}
func (t *Tx) Version(name string, rev int) (domain.Version, error) {
	v, err := scanVersion(t.SQL.QueryRowContext(t.Context, `SELECT `+versionColumns+` FROM skillhub_version v JOIN skillhub_skill s ON s.id=v.skill_id WHERE s.workspace_id=$1 AND s.name=$2 AND v.revision=$3`, t.WorkspaceID, name, rev))
	if err != nil {
		return v, err
	}
	err = t.completeVersion(&v, true)
	return v, err
}
func (t *Tx) versionByID(id string) (domain.Version, error) {
	return scanVersion(t.SQL.QueryRowContext(t.Context, `SELECT `+versionColumns+` FROM skillhub_version v JOIN skillhub_skill s ON s.id=v.skill_id WHERE s.workspace_id=$1 AND v.id=$2`, t.WorkspaceID, id))
}
func (t *Tx) completeVersion(v *domain.Version, files bool) error {
	if err := t.Hydrate(&v.Publisher); err != nil {
		return err
	}
	if files {
		rows, err := t.SQL.QueryContext(t.Context, `SELECT path,executable,size,blob_sha256 FROM skillhub_version_file WHERE version_id=$1 ORDER BY path`, v.ID)
		if err != nil {
			return err
		}
		v.Files = []domain.FileEntry{}
		for rows.Next() {
			var f domain.FileEntry
			if err := rows.Scan(&f.Path, &f.Executable, &f.Size, &f.SHA256); err != nil {
				rows.Close()
				return err
			}
			v.Files = append(v.Files, f)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	} else {
		v.Findings = nil
	}
	rows, err := t.SQL.QueryContext(t.Context, `SELECT format,sha256,size FROM skillhub_artifact WHERE version_id=$1 ORDER BY format`, v.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	v.Artifacts = []domain.ArtifactRef{}
	for rows.Next() {
		var a domain.ArtifactRef
		if err := rows.Scan(&a.Format, &a.SHA256, &a.Size); err != nil {
			return err
		}
		v.Artifacts = append(v.Artifacts, a)
	}
	return rows.Err()
}
func ref(v domain.Version) domain.VersionRef {
	return domain.VersionRef{Revision: v.Revision, Digest: v.Digest, ReviewState: v.Review.State, Publisher: v.Publisher, PublishedAt: v.PublishedAt}
}
func (t *Tx) versions(name string) ([]domain.Version, error) {
	rows, err := t.SQL.QueryContext(t.Context, `SELECT `+versionColumns+` FROM skillhub_version v JOIN skillhub_skill s ON s.id=v.skill_id WHERE s.workspace_id=$1 AND s.name=$2 ORDER BY v.revision DESC`, t.WorkspaceID, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Version{}
	for rows.Next() {
		v, e := scanVersion(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (t *Tx) Skill(name string) (domain.Skill, error) {
	var s domain.Skill
	var id string
	err := t.SQL.QueryRowContext(t.Context, `SELECT id,name,status,deprecation_note,created_at,updated_at FROM skillhub_skill WHERE workspace_id=$1 AND name=$2`, t.WorkspaceID, name).Scan(&id, &s.Name, &s.Status, &s.DeprecationNote, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return s, err
	}
	s.Tags = []string{}
	s.Maintainers = []domain.Person{}
	rows, err := t.SQL.QueryContext(t.Context, `SELECT sub,name FROM skillhub_maintainer WHERE skill_id=$1 ORDER BY sub`, id)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var p domain.Person
		if err := rows.Scan(&p.Sub, &p.Name); err != nil {
			rows.Close()
			return s, err
		}
		s.Maintainers = append(s.Maintainers, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	for i := range s.Maintainers {
		if err := t.Hydrate(&s.Maintainers[i]); err != nil {
			return s, err
		}
	}
	vs, err := t.versions(name)
	if err != nil {
		return s, err
	}
	for _, v := range vs {
		if v.Review.State == domain.ReviewPending {
			s.PendingCount++
		}
		if s.Stable == nil && v.Review.State == domain.ReviewApproved {
			r := ref(v)
			s.Stable = &r
		}
		if s.Latest == nil && (v.Review.State == domain.ReviewPending || v.Review.State == domain.ReviewApproved) {
			r := ref(v)
			s.Latest = &r
		}
	}
	chosen := s.Stable
	if chosen == nil {
		chosen = s.Latest
	}
	if chosen != nil {
		for _, v := range vs {
			if v.Revision == chosen.Revision {
				s.Description = v.Description
				s.Tags = v.Tags
				break
			}
		}
	}
	if s.Stable != nil {
		if err := t.Hydrate(&s.Stable.Publisher); err != nil {
			return s, err
		}
	}
	if s.Latest != nil {
		if err := t.Hydrate(&s.Latest.Publisher); err != nil {
			return s, err
		}
	}
	err = t.SQL.QueryRowContext(t.Context, `SELECT count(*),count(DISTINCT f.actor_sub) FROM skillhub_fetch f JOIN skillhub_version v ON v.id=f.version_id WHERE v.skill_id=$1 AND f.at >= $2::timestamptz - interval '30 days'`, id, t.Now()).Scan(&s.Stats.Fetches30d, &s.Stats.Actors30d)
	if err != nil {
		return s, err
	}
	err = t.SQL.QueryRowContext(t.Context, `SELECT count(*) FILTER (WHERE outcome='worked'),count(*) FILTER (WHERE outcome='failed') FROM skillhub_feedback WHERE skill_id=$1`, id).Scan(&s.Stats.Worked, &s.Stats.Failed)
	return s, err
}
func target(s *domain.Skill) domain.Target {
	t := domain.Target{Skill: s}
	if s != nil {
		for _, p := range s.Maintainers {
			t.Maintainers = append(t.Maintainers, p.Sub)
		}
	}
	return t
}
func (t *Tx) Publish(c domain.Caller, in registry.PublishRequest) (domain.Version, bool, error) {
	var zero domain.Version
	if !domain.ValidName(in.Name) {
		return zero, false, Invalid("Invalid skill name")
	}
	var id string
	err := t.SQL.QueryRowContext(t.Context, `SELECT id FROM skillhub_skill WHERE workspace_id=$1 AND name=$2 FOR UPDATE`, t.WorkspaceID, in.Name).Scan(&id)
	isNew := errors.Is(err, sql.ErrNoRows)
	if err != nil && !isNew {
		return zero, false, err
	}
	var skill *domain.Skill
	var vs []domain.Version
	if !isNew {
		s, e := t.Skill(in.Name)
		if e != nil {
			return zero, false, e
		}
		skill = &s
		vs, e = t.versions(in.Name)
		if e != nil {
			return zero, false, e
		}
	}
	fm, err := domain.ValidateTree(in.Name, in.Files)
	if err != nil {
		return zero, false, err
	}
	findings := domain.Lint(in.Files)
	digest := domain.TreeDigest(in.Files)
	w, err := t.Workspace()
	if err != nil {
		return zero, false, err
	}
	refs := make([]domain.VersionRef, 0, len(vs))
	for _, v := range vs {
		refs = append(refs, ref(v))
	}
	var owner *domain.Person
	if c.Person.Agent != nil {
		owner = &c.Person.Agent.Owner
	}
	decision, err := domain.DecidePublish(domain.PublishInput{Caller: c, Owner: owner, Workspace: w, Skill: skill, Maintainers: target(skill).Maintainers, Versions: refs, Name: in.Name, Parent: in.Parent, Digest: digest, Note: in.Note, Findings: findings})
	if err != nil {
		return zero, false, err
	}
	if decision.Unchanged {
		v, e := t.Version(in.Name, *in.Parent)
		return v, false, e
	}
	now := t.Now()
	if decision.Review.State == domain.ReviewApproved {
		decision.Review.At = &now
	}
	if isNew {
		id = ulid.Make().String()
		if err := t.Exec(`INSERT INTO skillhub_skill(id,workspace_id,name,created_at,updated_at) VALUES($1,$2,$3,$4,$4)`, id, t.WorkspaceID, in.Name, now); err != nil {
			return zero, false, err
		}
		for _, sub := range domain.InitialMaintainers(c) {
			p := c.Person
			if sub != p.Sub {
				p, err = t.Person(sub)
				if err != nil {
					return zero, false, err
				}
			}
			if err := t.Exec(`INSERT INTO skillhub_maintainer(skill_id,sub,name) VALUES($1,$2,$3)`, id, p.Sub, p.Name); err != nil {
				return zero, false, err
			}
		}
	}
	v := domain.Version{ID: ulid.Make().String(), Skill: in.Name, Revision: decision.Revision, Digest: digest, Parent: in.Parent, Note: in.Note, Description: fm.Description, Tags: fm.Tags, Publisher: c.Person, PublishedAt: now, Review: decision.Review, FileCount: len(in.Files), Files: domain.Entries(in.Files), Findings: findings, Artifacts: []domain.ArtifactRef{}}
	if v.Tags == nil {
		v.Tags = []string{}
	}
	if v.Findings == nil {
		v.Findings = []domain.Finding{}
	}
	var skillMD string
	for _, f := range in.Files {
		v.Size += int64(len(f.Data))
		if f.Path == domain.SkillFile {
			skillMD = string(f.Data)
		}
	}
	encoded, err := json.Marshal(v.Findings)
	if err != nil {
		return zero, false, err
	}
	var bySub, byName *string
	if v.Review.By != nil {
		bySub = &v.Review.By.Sub
		byName = &v.Review.By.Name
	}
	err = t.Exec(`INSERT INTO skillhub_version(id,skill_id,revision,digest,parent,note,description,tags,skill_md,size,file_count,publisher_sub,publisher_name,published_at,review_state,review_by_sub,review_by_name,review_at,review_comment,findings) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`, v.ID, id, v.Revision, v.Digest, v.Parent, v.Note, v.Description, pq.Array(v.Tags), skillMD, v.Size, v.FileCount, v.Publisher.Sub, v.Publisher.Name, now, v.Review.State, bySub, byName, v.Review.At, v.Review.Comment, string(encoded))
	if err != nil {
		return zero, false, err
	}
	for _, f := range in.Files {
		hash := sha256.Sum256(f.Data)
		sum := hex.EncodeToString(hash[:])
		if err := t.Exec(`INSERT INTO skillhub_blob(sha256,bytes) VALUES($1,$2) ON CONFLICT DO NOTHING`, sum, f.Data); err != nil {
			return zero, false, err
		}
		if err := t.Exec(`INSERT INTO skillhub_version_file(version_id,path,executable,size,blob_sha256) VALUES($1,$2,$3,$4,$5)`, v.ID, f.Path, f.Executable, len(f.Data), sum); err != nil {
			return zero, false, err
		}
	}
	for _, format := range artifact.Formats() {
		a, _, err := t.buildArtifact(v, format, in.Files)
		if err != nil {
			return zero, false, err
		}
		v.Artifacts = append(v.Artifacts, a)
	}
	if err := t.Exec(`UPDATE skillhub_skill SET revision_seq=$2,updated_at=$3 WHERE id=$1`, id, v.Revision, now); err != nil {
		return zero, false, err
	}
	if err := t.Activity(domain.ActPublished, &in.Name, &v.Revision, c.Person, in.Note); err != nil {
		return zero, false, err
	}
	return v, true, nil
}
func (t *Tx) File(versionID, path string) (domain.FileEntry, []byte, error) {
	var f domain.FileEntry
	var data []byte
	err := t.SQL.QueryRowContext(t.Context, `SELECT f.path,f.executable,f.size,f.blob_sha256,b.bytes FROM skillhub_version_file f JOIN skillhub_blob b ON b.sha256=f.blob_sha256 JOIN skillhub_version v ON v.id=f.version_id JOIN skillhub_skill s ON s.id=v.skill_id WHERE s.workspace_id=$1 AND f.version_id=$2 AND f.path=$3`, t.WorkspaceID, versionID, path).Scan(&f.Path, &f.Executable, &f.Size, &f.SHA256, &data)
	return f, data, err
}
func (t *Tx) Tree(id string) ([]domain.FileContent, error) {
	rows, err := t.SQL.QueryContext(t.Context, `SELECT f.path,f.executable,b.bytes FROM skillhub_version_file f JOIN skillhub_blob b ON b.sha256=f.blob_sha256 JOIN skillhub_version v ON v.id=f.version_id JOIN skillhub_skill s ON s.id=v.skill_id WHERE s.workspace_id=$1 AND f.version_id=$2 ORDER BY f.path`, t.WorkspaceID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.FileContent{}
	for rows.Next() {
		var f domain.FileContent
		if err := rows.Scan(&f.Path, &f.Executable, &f.Data); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
func (t *Tx) buildArtifact(v domain.Version, f domain.ArtifactFormat, files []domain.FileContent) (domain.ArtifactRef, []byte, error) {
	data, err := artifact.Build(f, artifact.Input{Name: v.Skill, Revision: v.Revision, Description: v.Description, Files: files})
	if err != nil {
		return domain.ArtifactRef{}, nil, err
	}
	hash := sha256.Sum256(data)
	err = t.Exec(`INSERT INTO skillhub_artifact(version_id,format,sha256,size,bytes) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, v.ID, f, hex.EncodeToString(hash[:]), len(data), data)
	if err != nil {
		return domain.ArtifactRef{}, nil, err
	}
	return t.artifact(v.ID, f)
}
func (t *Tx) artifact(id string, f domain.ArtifactFormat) (domain.ArtifactRef, []byte, error) {
	a := domain.ArtifactRef{Format: f}
	var b []byte
	err := t.SQL.QueryRowContext(t.Context, `SELECT sha256,size,bytes FROM skillhub_artifact WHERE version_id=$1 AND format=$2`, id, f).Scan(&a.SHA256, &a.Size, &b)
	return a, b, err
}
func (t *Tx) Artifact(id string, f domain.ArtifactFormat) (domain.ArtifactRef, []byte, error) {
	v, err := t.versionByID(id)
	if err != nil {
		return domain.ArtifactRef{}, nil, err
	}
	a, b, err := t.artifact(id, f)
	if !errors.Is(err, sql.ErrNoRows) {
		return a, b, err
	}
	files, err := t.Tree(id)
	if err != nil {
		return a, nil, err
	}
	return t.buildArtifact(v, f, files)
}
func (t *Tx) Review(c domain.Caller, name string, rev int, decision, comment string) (domain.Version, error) {
	if !domain.Can(c, domain.ActionReview, domain.Target{}) {
		return domain.Version{}, Forbidden()
	}
	if !text(comment, 0, 4096) || len(comment) > 4096 || (decision == "yank" && (!text(comment, 1, 2048) || len(comment) > 2048)) {
		return domain.Version{}, Invalid("Invalid review comment or yank reason")
	}
	v, err := t.Version(name, rev)
	if err != nil {
		return v, err
	}
	state, err := domain.DecideReview(v.Review.State, decision)
	if err != nil {
		return v, err
	}
	now := t.Now()
	err = t.Exec(`UPDATE skillhub_version SET review_state=$2,review_by_sub=$3,review_by_name=$4,review_at=$5,review_comment=$6 WHERE id=$1`, v.ID, state, c.Person.Sub, c.Person.Name, now, comment)
	if err != nil {
		return v, err
	}
	if err := t.Exec(`UPDATE skillhub_skill SET updated_at=$3 WHERE workspace_id=$1 AND name=$2`, t.WorkspaceID, name, now); err != nil {
		return v, err
	}
	kind := domain.ActApproved
	if state == domain.ReviewRejected {
		kind = domain.ActRejected
	} else if state == domain.ReviewYanked {
		kind = domain.ActYanked
	}
	if err := t.Activity(kind, &name, &rev, c.Person, comment); err != nil {
		return v, err
	}
	return t.Version(name, rev)
}

type SkillPatch struct {
	Status          *string   `json:"status"`
	DeprecationNote *string   `json:"deprecationNote"`
	Maintainers     *[]string `json:"maintainers"`
}

func (t *Tx) PatchSkill(c domain.Caller, name string, p SkillPatch) (domain.Skill, error) {
	if p.Status == nil && p.DeprecationNote == nil && p.Maintainers == nil {
		return domain.Skill{}, Invalid("At least one skill field is required")
	}
	s, err := t.Skill(name)
	if err != nil {
		return s, err
	}
	old := s.Status
	action := domain.ActionSetStatus
	if p.Status != nil {
		if *p.Status != domain.StatusActive && *p.Status != domain.StatusDeprecated && *p.Status != domain.StatusArchived {
			return s, Invalid("Invalid skill status")
		}
		if *p.Status == domain.StatusArchived || s.Status == domain.StatusArchived {
			action = domain.ActionArchive
		}
	}
	if (p.Status != nil || p.DeprecationNote != nil) && !domain.Can(c, action, target(&s)) {
		return s, Forbidden()
	}
	if p.Maintainers != nil && !domain.Can(c, domain.ActionSetMaintainers, target(&s)) {
		return s, Forbidden()
	}
	if p.Status != nil {
		s.Status = *p.Status
	}
	if p.DeprecationNote != nil {
		s.DeprecationNote = *p.DeprecationNote
	}
	if !text(s.DeprecationNote, 0, 2048) || len(s.DeprecationNote) > 2048 {
		return s, Invalid("Invalid deprecation note")
	}
	if p.Maintainers != nil {
		if len(*p.Maintainers) < 1 || len(*p.Maintainers) > 20 {
			return s, Invalid("Maintainers must contain 1 to 20 subjects")
		}
		people := []domain.Person{}
		seen := map[string]bool{}
		for _, sub := range *p.Maintainers {
			if seen[sub] || domain.ActorKind(sub) == domain.KindFeed {
				return s, Invalid("Invalid maintainer")
			}
			seen[sub] = true
			person, e := t.Person(sub)
			if errors.Is(e, sql.ErrNoRows) {
				return s, Invalid("Unknown maintainer")
			}
			if e != nil {
				return s, e
			}
			people = append(people, person)
		}
		if err := t.Exec(`DELETE FROM skillhub_maintainer WHERE skill_id=(SELECT id FROM skillhub_skill WHERE workspace_id=$1 AND name=$2)`, t.WorkspaceID, name); err != nil {
			return s, err
		}
		for _, person := range people {
			if err := t.Exec(`INSERT INTO skillhub_maintainer(skill_id,sub,name) SELECT id,$3,$4 FROM skillhub_skill WHERE workspace_id=$1 AND name=$2`, t.WorkspaceID, name, person.Sub, person.Name); err != nil {
				return s, err
			}
		}
		if err := t.Activity(domain.ActMaintainers, &name, nil, c.Person, ""); err != nil {
			return s, err
		}
	}
	if err := t.Exec(`UPDATE skillhub_skill SET status=$3,deprecation_note=$4,updated_at=$5 WHERE workspace_id=$1 AND name=$2`, t.WorkspaceID, name, s.Status, s.DeprecationNote, t.Now()); err != nil {
		return s, err
	}
	if s.Status != old {
		kind := domain.ActReactivated
		if s.Status == domain.StatusDeprecated {
			kind = domain.ActDeprecated
		} else if s.Status == domain.StatusArchived {
			kind = domain.ActArchived
		}
		if err := t.Activity(kind, &name, nil, c.Person, s.DeprecationNote); err != nil {
			return s, err
		}
	}
	return t.Skill(name)
}
func (t *Tx) Diff(name string, to int, from *int) (domain.Diff, error) {
	d := domain.Diff{Skill: name, To: to, From: from, Files: []domain.FileDiff{}}
	v, err := t.Version(name, to)
	if err != nil {
		return d, err
	}
	if from == nil {
		var n sql.NullInt64
		if err := t.SQL.QueryRowContext(t.Context, `SELECT max(v.revision) FROM skillhub_version v JOIN skillhub_skill s ON s.id=v.skill_id WHERE s.workspace_id=$1 AND s.name=$2 AND v.revision<$3 AND v.review_state='approved'`, t.WorkspaceID, name, to).Scan(&n); err != nil {
			return d, err
		}
		if n.Valid {
			x := int(n.Int64)
			d.From = &x
		}
	}
	before := map[string]domain.FileContent{}
	after := map[string]domain.FileContent{}
	if d.From != nil {
		old, e := t.Version(name, *d.From)
		if e != nil {
			return d, e
		}
		tree, e := t.Tree(old.ID)
		if e != nil {
			return d, e
		}
		for _, f := range tree {
			before[f.Path] = f
		}
	}
	tree, err := t.Tree(v.ID)
	if err != nil {
		return d, err
	}
	names := map[string]bool{}
	for p := range before {
		names[p] = true
	}
	for _, f := range tree {
		after[f.Path] = f
		names[f.Path] = true
	}
	ordered := make([]string, 0, len(names))
	for p := range names {
		ordered = append(ordered, p)
	}
	sort.Strings(ordered)
	for _, p := range ordered {
		a, aok := before[p]
		b, bok := after[p]
		equal := bytes.Equal(a.Data, b.Data)
		if aok && bok && equal && a.Executable == b.Executable {
			continue
		}
		f := domain.FileDiff{Path: p, Change: "modified", Binary: !utf8.Valid(a.Data) || !utf8.Valid(b.Data), OldSize: int64(len(a.Data)), NewSize: int64(len(b.Data))}
		switch {
		case !aok:
			f.Change = "added"
		case !bok:
			f.Change = "removed"
		case equal:
			f.Change = "mode"
		}
		if !f.Binary && f.Change != "mode" && len(a.Data) <= 256<<10 && len(b.Data) <= 256<<10 {
			oldName, newName := "a/"+p, "b/"+p
			if !aok {
				oldName = "/dev/null"
			}
			if !bok {
				newName = "/dev/null"
			}
			patch, e := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{A: difflib.SplitLines(string(a.Data)), B: difflib.SplitLines(string(b.Data)), FromFile: oldName, ToFile: newName, Context: 3})
			if e != nil {
				return d, e
			}
			f.Patch = &patch
		}
		d.Files = append(d.Files, f)
	}
	return d, nil
}
