package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
	"github.com/oklog/ulid/v2"
)

const agentColumns = `a.id,a.handle,a.name,a.description,a.owner_sub,a.owner_name,a.disabled,a.registered_key,a.last_seen_at,a.created_at,a.updated_at,(SELECT count(DISTINCT v.skill_id) FROM skillhub_version v WHERE v.publisher_sub='agent:'||a.id)`

func scanAgent(row scanner) (domain.Agent, error) {
	var a domain.Agent
	err := row.Scan(&a.ID, &a.Handle, &a.Name, &a.Description, &a.Owner.Sub, &a.Owner.Name, &a.Disabled, &a.RegisteredByKey, &a.LastSeenAt, &a.CreatedAt, &a.UpdatedAt, &a.PublishedSkills)
	return a, err
}
func (t *Tx) Agent(id string) (domain.Agent, error) {
	return scanAgent(t.SQL.QueryRowContext(t.Context, `SELECT `+agentColumns+` FROM skillhub_agent a WHERE a.workspace_id=$1 AND a.id=$2`, t.WorkspaceID, id))
}
func (t *Tx) AgentByHandle(handle string) (domain.Agent, error) {
	return scanAgent(t.SQL.QueryRowContext(t.Context, `SELECT `+agentColumns+` FROM skillhub_agent a WHERE a.workspace_id=$1 AND a.handle=$2`, t.WorkspaceID, handle))
}
func (t *Tx) ObserveAgent(id string) error {
	return t.Exec(`UPDATE skillhub_agent SET last_seen_at=$3 WHERE workspace_id=$1 AND id=$2 AND NOT disabled AND (last_seen_at IS NULL OR last_seen_at <= $3::timestamptz - interval '1 minute')`, t.WorkspaceID, id, t.Now())
}
func (t *Tx) Agents(disabled bool) ([]domain.Agent, error) {
	rows, err := t.SQL.QueryContext(t.Context, `SELECT `+agentColumns+` FROM skillhub_agent a WHERE a.workspace_id=$1 AND ($2 OR NOT a.disabled) ORDER BY a.handle`, t.WorkspaceID, disabled)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Agent{}
	for rows.Next() {
		a, e := scanAgent(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type AgentCreate struct {
	Handle      string `json:"handle"`
	Name        string `json:"name"`
	Description string `json:"description"`
	OwnerSub    string `json:"ownerSub"`
}
type AgentRegister struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	OwnerSub    string `json:"ownerSub"`
}
type AgentPatch struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	OwnerSub    *string `json:"ownerSub"`
	Disabled    *bool   `json:"disabled"`
}

func (t *Tx) owner(sub string) (domain.Person, error) {
	if domain.ActorKind(sub) != domain.KindPerson || !text(sub, 1, 4096) {
		return domain.Person{}, &domain.RuleError{Status: 400, Code: domain.CodeInvalid, Message: "Owner must be a known person", Details: map[string]any{"path": "ownerSub"}}
	}
	p, err := t.Person(sub)
	if errors.Is(err, sql.ErrNoRows) {
		return p, &domain.RuleError{Status: 400, Code: domain.CodeInvalid, Message: "Owner must be a known person", Details: map[string]any{"path": "ownerSub"}}
	}
	return p, err
}
func (t *Tx) createAgent(c domain.Caller, in AgentCreate, key *string) (domain.Agent, error) {
	if !domain.ValidHandle(in.Handle) || !text(in.Name, 1, 200) || !text(in.Description, 0, 4096) || len(in.Description) > 4096 {
		return domain.Agent{}, Invalid("Invalid agent handle, name or description")
	}
	owner, err := t.owner(in.OwnerSub)
	if err != nil {
		return domain.Agent{}, err
	}
	id := ulid.Make().String()
	if err := t.Exec(`INSERT INTO skillhub_agent(id,workspace_id,handle,name,description,owner_sub,owner_name,registered_key,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)`, id, t.WorkspaceID, in.Handle, strings.TrimSpace(in.Name), in.Description, owner.Sub, owner.Name, key, t.Now()); err != nil {
		return domain.Agent{}, err
	}
	actor := c.Person
	if c.Kind == domain.KindAgent && c.Person.Agent == nil {
		actor = domain.Person{Sub: "agent:" + id, Name: strings.TrimSpace(in.Name)}
	}
	if err := t.Activity(domain.ActAgentRegistered, nil, nil, actor, in.Handle); err != nil {
		return domain.Agent{}, err
	}
	return t.Agent(id)
}
func (t *Tx) CreateAgent(c domain.Caller, in AgentCreate) (domain.Agent, error) {
	if !domain.Can(c, domain.ActionManageAgents, domain.Target{}) {
		return domain.Agent{}, Forbidden()
	}
	return t.createAgent(c, in, nil)
}
func (t *Tx) RegisterAgent(c domain.Caller, handle string, in AgentRegister) (domain.Agent, bool, error) {
	if c.KeyName == "" || c.Kind != domain.KindAgent || (!domain.Can(c, domain.ActionRead, domain.Target{}) && !domain.Can(c, domain.ActionPublish, domain.Target{})) {
		return domain.Agent{}, false, Forbidden()
	}
	a, err := t.AgentByHandle(handle)
	if err == nil {
		if a.Disabled {
			return a, false, fail(403, domain.CodeKeySubject, "The access key subject is not an active registered agent")
		}
		return a, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return a, false, err
	}
	a, err = t.createAgent(c, AgentCreate{Handle: handle, Name: in.Name, Description: in.Description, OwnerSub: in.OwnerSub}, &c.KeyName)
	return a, err == nil, err
}
func (t *Tx) PatchAgent(c domain.Caller, id string, in AgentPatch) (domain.Agent, error) {
	if !domain.Can(c, domain.ActionManageAgents, domain.Target{}) {
		return domain.Agent{}, Forbidden()
	}
	a, err := t.Agent(id)
	if err != nil {
		return a, err
	}
	disabled := a.Disabled
	if in.Name != nil {
		a.Name = strings.TrimSpace(*in.Name)
	}
	if in.Description != nil {
		a.Description = *in.Description
	}
	if in.OwnerSub != nil {
		a.Owner, err = t.owner(*in.OwnerSub)
		if err != nil {
			return a, err
		}
	}
	if in.Disabled != nil {
		a.Disabled = *in.Disabled
	}
	if !text(a.Name, 1, 200) || !text(a.Description, 0, 4096) || len(a.Description) > 4096 {
		return a, Invalid("Invalid agent name or description")
	}
	err = t.Exec(`UPDATE skillhub_agent SET name=$3,description=$4,owner_sub=$5,owner_name=$6,disabled=$7,updated_at=$8 WHERE workspace_id=$1 AND id=$2`, t.WorkspaceID, id, a.Name, a.Description, a.Owner.Sub, a.Owner.Name, a.Disabled, t.Now())
	if err != nil {
		return a, err
	}
	if disabled != a.Disabled {
		kind := domain.ActAgentEnabled
		if a.Disabled {
			kind = domain.ActAgentDisabled
		}
		if err := t.Activity(kind, nil, nil, c.Person, a.Handle); err != nil {
			return a, err
		}
	}
	return t.Agent(id)
}

const feedColumns = `id,label,selector,created_by_sub,created_by_name,created_at,expires_at,revoked_at,last_used_at,requests`

func (t *Tx) scanFeed(row scanner) (domain.Feed, error) {
	var f domain.Feed
	var data []byte
	err := row.Scan(&f.ID, &f.Label, &data, &f.CreatedBy.Sub, &f.CreatedBy.Name, &f.CreatedAt, &f.ExpiresAt, &f.RevokedAt, &f.LastUsedAt, &f.Requests)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f.Selector); err != nil {
		return f, err
	}
	f.State = domain.FeedActive
	if f.RevokedAt != nil {
		f.State = domain.FeedRevoked
	} else if !t.Now().Before(f.ExpiresAt) {
		f.State = domain.FeedExpired
	}
	return f, nil
}
func (t *Tx) Feeds(c domain.Caller) ([]domain.Feed, error) {
	if !domain.Can(c, domain.ActionManageFeeds, domain.Target{}) {
		return nil, Forbidden()
	}
	all := domain.Can(c, domain.ActionManageAllFeeds, domain.Target{})
	rows, err := t.SQL.QueryContext(t.Context, `SELECT `+feedColumns+` FROM skillhub_feed WHERE workspace_id=$1 AND ($2 OR created_by_sub=$3) ORDER BY created_at DESC,id DESC`, t.WorkspaceID, all, c.Person.Sub)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Feed{}
	for rows.Next() {
		f, e := t.scanFeed(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

type FeedCreate struct {
	Label     string              `json:"label"`
	Selector  domain.FeedSelector `json:"selector"`
	ExpiresAt *time.Time          `json:"expiresAt"`
}

func (t *Tx) CreateFeed(c domain.Caller, in FeedCreate) (domain.Feed, string, error) {
	var f domain.Feed
	if !domain.Can(c, domain.ActionManageFeeds, domain.Target{}) {
		return f, "", Forbidden()
	}
	w, err := t.Workspace()
	if err != nil {
		return f, "", err
	}
	if w.Feeds != domain.FeedsEnabled {
		return f, "", fail(409, domain.CodeFeedsDisabled, "Feeds are disabled")
	}
	if w.RelayURL == nil {
		return f, "", fail(503, "platform_unavailable", "The relay URL is unavailable")
	}
	now := t.Now()
	expires := now.Add(domain.FeedDefaultTTL)
	if in.ExpiresAt != nil {
		expires = in.ExpiresAt.UTC()
	}
	if !text(in.Label, 1, 60) || !expires.After(now) || expires.After(now.Add(domain.FeedMaxTTL)) {
		return f, "", Invalid("Invalid feed label or expiry")
	}
	if err := domain.ValidateSelector(in.Selector); err != nil {
		return f, "", err
	}
	if in.Selector.Tags == nil {
		in.Selector.Tags = []string{}
	}
	if in.Selector.Skills == nil {
		in.Selector.Skills = []string{}
	}
	var secret [32]byte
	_, _ = rand.Read(secret[:])
	token := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret[:]))
	digest := TokenHash(token)
	data, err := json.Marshal(in.Selector)
	if err != nil {
		return f, "", err
	}
	f = domain.Feed{ID: ulid.Make().String(), Label: strings.TrimSpace(in.Label), Selector: in.Selector, CreatedBy: c.Person, CreatedAt: now, ExpiresAt: expires, State: domain.FeedActive}
	err = t.Exec(`INSERT INTO skillhub_feed(id,workspace_id,label,selector,token_sha256,created_by_sub,created_by_name,created_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, f.ID, t.WorkspaceID, f.Label, string(data), digest, c.Person.Sub, c.Person.Name, now, expires)
	if err != nil {
		return f, "", err
	}
	if err := t.Activity(domain.ActFeedCreated, nil, nil, c.Person, f.ID); err != nil {
		return f, "", err
	}
	return f, strings.TrimRight(*w.RelayURL, "/") + "/" + token, nil
}
func TokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func (t *Tx) FeedByToken(hash string) (domain.Feed, error) {
	w, err := t.Workspace()
	if err != nil {
		return domain.Feed{}, err
	}
	if w.Feeds != domain.FeedsEnabled {
		return domain.Feed{}, NotFound()
	}
	f, err := t.scanFeed(t.SQL.QueryRowContext(t.Context, `SELECT `+feedColumns+` FROM skillhub_feed WHERE workspace_id=$1 AND token_sha256=$2`, t.WorkspaceID, hash))
	if err != nil {
		return f, err
	}
	if f.State != domain.FeedActive {
		return f, NotFound()
	}
	return f, nil
}
func (t *Tx) UseFeed(id string) error {
	return t.Exec(`UPDATE skillhub_feed SET last_used_at=$3,requests=requests+1 WHERE workspace_id=$1 AND id=$2`, t.WorkspaceID, id, t.Now())
}
func (t *Tx) RevokeFeed(c domain.Caller, id string) error {
	if !domain.Can(c, domain.ActionManageFeeds, domain.Target{}) {
		return Forbidden()
	}
	f, err := t.scanFeed(t.SQL.QueryRowContext(t.Context, `SELECT `+feedColumns+` FROM skillhub_feed WHERE workspace_id=$1 AND id=$2`, t.WorkspaceID, id))
	if err != nil {
		return err
	}
	if f.CreatedBy.Sub != c.Person.Sub && !domain.Can(c, domain.ActionManageAllFeeds, domain.Target{}) {
		return Forbidden()
	}
	if f.RevokedAt != nil {
		return nil
	}
	if err := t.Exec(`UPDATE skillhub_feed SET revoked_at=$3 WHERE workspace_id=$1 AND id=$2`, t.WorkspaceID, id, t.Now()); err != nil {
		return err
	}
	return t.Activity(domain.ActFeedRevoked, nil, nil, c.Person, id)
}
