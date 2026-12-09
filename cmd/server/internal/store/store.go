package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/appthrust/appserver-go/appserver/pgstore"
	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/lib/pq"
	"github.com/oklog/ulid/v2"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	*pgstore.Store
	Now func() time.Time
}
type Tx struct {
	*pgstore.Tx
	WorkspaceID string
	clock       func() time.Time
}
type scanner interface{ Scan(...any) error }
type txKey struct{}

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := pgstore.Open(ctx, dsn, migrations, "skillhub_schema_migrations")
	if err != nil {
		return nil, err
	}
	return &Store{Store: db}, nil
}
func (s *Store) InWorkspace(ctx context.Context, workspace string, write bool, fn func(*Tx) error) error {
	if tx, ok := ctx.Value(txKey{}).(*Tx); ok && tx.WorkspaceID == workspace {
		return translate(fn(tx))
	}
	return translate(s.Store.Do(ctx, write, func(base *pgstore.Tx) error { return fn(&Tx{Tx: base, WorkspaceID: workspace, clock: s.Now}) }))
}
func (t *Tx) ContextWithTx() context.Context { return context.WithValue(t.Context, txKey{}, t) }
func (t *Tx) Now() time.Time {
	if t.clock != nil {
		return t.clock().UTC().Truncate(time.Microsecond)
	}
	return time.Now().UTC().Truncate(time.Microsecond)
}
func (s *Store) EnsureWorkspace(ctx context.Context, id string) error {
	return s.InWorkspace(ctx, id, true, func(t *Tx) error {
		return t.Exec(`INSERT INTO skillhub_workspace(id,name) VALUES($1,$1) ON CONFLICT DO NOTHING`, id)
	})
}
func fail(status int, code, message string) *domain.RuleError {
	return &domain.RuleError{Status: status, Code: code, Message: message}
}
func Invalid(message string) *domain.RuleError { return fail(400, domain.CodeInvalid, message) }
func Forbidden() *domain.RuleError {
	return fail(403, domain.CodeForbidden, "This operation is not permitted")
}
func NotFound() *domain.RuleError { return fail(404, domain.CodeNotFound, "Resource not found") }
func translate(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return NotFound()
	}
	var pg *pq.Error
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return fail(409, domain.CodeConflict, "This value is already in use")
		case "23503", "23514":
			return Invalid("A referenced resource or value is invalid")
		}
	}
	return err
}
func text(s string, min, max int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(strings.TrimSpace(s)) >= min && utf8.RuneCountInString(s) <= max
}
func (t *Tx) Activity(kind string, skill *string, revision *int, actor domain.Person, detail string) error {
	return t.Exec(`INSERT INTO skillhub_activity(id,workspace_id,kind,skill_name,revision,actor_sub,actor_name,at,detail) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, ulid.Make().String(), t.WorkspaceID, kind, skill, revision, actor.Sub, actor.Name, t.Now(), detail)
}
func (t *Tx) Workspace() (domain.Workspace, error) {
	var w domain.Workspace
	err := t.SQL.QueryRowContext(t.Context, `SELECT id,name,agent_publish,feeds,relay_url FROM skillhub_workspace WHERE id=$1`, t.WorkspaceID).Scan(&w.ID, &w.Name, &w.AgentPublish, &w.Feeds, &w.RelayURL)
	return w, err
}
func (t *Tx) SetRelayURL(raw string) error {
	return t.Exec(`UPDATE skillhub_workspace SET relay_url=$2 WHERE id=$1`, t.WorkspaceID, raw)
}

type WorkspacePatch struct {
	Name         *string `json:"name"`
	AgentPublish *string `json:"agentPublish"`
	Feeds        *string `json:"feeds"`
}

func (t *Tx) PatchWorkspace(c domain.Caller, p WorkspacePatch) (domain.Workspace, error) {
	if !domain.Can(c, domain.ActionSettings, domain.Target{}) {
		return domain.Workspace{}, Forbidden()
	}
	w, err := t.Workspace()
	if err != nil {
		return w, err
	}
	if p.Name != nil {
		w.Name = strings.TrimSpace(*p.Name)
	}
	if p.AgentPublish != nil {
		w.AgentPublish = *p.AgentPublish
	}
	if p.Feeds != nil {
		w.Feeds = *p.Feeds
	}
	if !text(w.Name, 1, 100) || (w.AgentPublish != domain.AgentPublishReview && w.AgentPublish != domain.AgentPublishDirect) || (w.Feeds != domain.FeedsEnabled && w.Feeds != domain.FeedsDisabled) {
		return w, Invalid("Invalid workspace settings")
	}
	if err = t.Exec(`UPDATE skillhub_workspace SET name=$2,agent_publish=$3,feeds=$4,updated_at=$5 WHERE id=$1`, w.ID, w.Name, w.AgentPublish, w.Feeds, t.Now()); err != nil {
		return w, err
	}
	return w, t.Activity(domain.ActWorkspaceSettings, nil, nil, c.Person, "")
}
func (t *Tx) UpsertPerson(p domain.Person) error {
	return t.Exec(`INSERT INTO skillhub_person(workspace_id,sub,name,seen_at) VALUES($1,$2,$3,$4) ON CONFLICT(workspace_id,sub) DO UPDATE SET name=excluded.name,seen_at=excluded.seen_at`, t.WorkspaceID, p.Sub, p.Name, t.Now())
}
func (t *Tx) Person(sub string) (domain.Person, error) {
	if strings.HasPrefix(sub, "agent:") {
		a, e := t.Agent(strings.TrimPrefix(sub, "agent:"))
		return a.Person(), e
	}
	var p domain.Person
	err := t.SQL.QueryRowContext(t.Context, `SELECT sub,name FROM skillhub_person WHERE workspace_id=$1 AND sub=$2`, t.WorkspaceID, sub).Scan(&p.Sub, &p.Name)
	return p, err
}
func (t *Tx) People(q string) ([]domain.Person, error) {
	rows, err := t.SQL.QueryContext(t.Context, `SELECT sub,name FROM skillhub_person WHERE workspace_id=$1 AND (strpos(lower(name),lower($2))>0 OR strpos(lower(sub),lower($2))>0) ORDER BY name,sub LIMIT 50`, t.WorkspaceID, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Person{}
	for rows.Next() {
		var p domain.Person
		if err := rows.Scan(&p.Sub, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Hydrate restores agent identity on stored actor snapshots without forwarding keys upstream.
func (t *Tx) Hydrate(p *domain.Person) error {
	if domain.ActorKind(p.Sub) != domain.KindAgent {
		return nil
	}
	a, err := t.Agent(strings.TrimPrefix(p.Sub, "agent:"))
	if err != nil {
		return err
	}
	p.Agent = a.Person().Agent
	return nil
}

// VisibleSkill retains browser history while excluding archived content from keys.
func (t *Tx) VisibleSkill(c domain.Caller, name string) (string, error) {
	var status string
	err := t.SQL.QueryRowContext(t.Context, `SELECT status FROM skillhub_skill WHERE workspace_id=$1 AND name=$2`, t.WorkspaceID, name).Scan(&status)
	if err != nil {
		return "", err
	}
	if status == domain.StatusArchived && c.KeyName != "" {
		return "", NotFound()
	}
	return status, nil
}
