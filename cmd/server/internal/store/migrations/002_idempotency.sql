CREATE TABLE skillhub_idempotency (
  workspace_id text NOT NULL REFERENCES skillhub_workspace(id) ON DELETE CASCADE,
  actor_sub text NOT NULL,
  key text NOT NULL,
  request_hash bytea NOT NULL,
  status integer NOT NULL,
  body bytea NOT NULL,
  expires_at timestamptz NOT NULL,
  PRIMARY KEY (workspace_id, actor_sub, key)
);
CREATE INDEX skillhub_idempotency_expiry ON skillhub_idempotency(expires_at);
