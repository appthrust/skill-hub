package store

import (
	"bytes"
	"database/sql"
	"errors"
	"time"

	"github.com/appthrust/skill-hub/cmd/server/internal/domain"
)

type Replay struct {
	Status int
	Body   []byte
}

func (t *Tx) Idempotency(actor, key string, hash []byte) (*Replay, error) {
	if err := t.Exec(`DELETE FROM skillhub_idempotency WHERE workspace_id=$1 AND expires_at<=$2`, t.WorkspaceID, t.Now()); err != nil {
		return nil, err
	}
	var previous []byte
	var r Replay
	err := t.SQL.QueryRowContext(t.Context, `SELECT request_hash,status,body FROM skillhub_idempotency WHERE workspace_id=$1 AND actor_sub=$2 AND key=$3`, t.WorkspaceID, actor, key).Scan(&previous, &r.Status, &r.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(previous, hash) {
		return nil, fail(409, domain.CodeConflict, "Idempotency-Key was already used for a different request")
	}
	return &r, nil
}
func (t *Tx) SaveIdempotency(actor, key string, hash []byte, r Replay) error {
	return t.Exec(`INSERT INTO skillhub_idempotency(workspace_id,actor_sub,key,request_hash,status,body,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, t.WorkspaceID, actor, key, hash, r.Status, r.Body, t.Now().Add(24*time.Hour))
}
func (t *Tx) ResponseAttempt(fn func() error) error {
	if err := t.Exec(`SAVEPOINT skillhub_response`); err != nil {
		return err
	}
	if err := fn(); err != nil {
		if e := t.Exec(`ROLLBACK TO SAVEPOINT skillhub_response`); e != nil {
			return e
		}
		if e := t.Exec(`RELEASE SAVEPOINT skillhub_response`); e != nil {
			return e
		}
		return translate(err)
	}
	return t.Exec(`RELEASE SAVEPOINT skillhub_response`)
}
