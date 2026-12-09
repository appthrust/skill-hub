-- Skill Hub schema (design "Storage"). One workspace per installation; its id
-- is PLATFORM_PROJECT_ID. Actor columns hold a subject: an OIDC sub,
-- "agent:<id>" or "feed:<id>", with a display-name snapshot beside it.

CREATE TABLE skillhub_workspace (
  id            text PRIMARY KEY,
  name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
  agent_publish text NOT NULL DEFAULT 'review' CHECK (agent_publish IN ('review','direct')),
  feeds         text NOT NULL DEFAULT 'enabled' CHECK (feeds IN ('enabled','disabled')),
  relay_url     text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE skillhub_agent (
  id             text PRIMARY KEY,
  workspace_id   text NOT NULL REFERENCES skillhub_workspace(id) ON DELETE CASCADE,
  handle         text NOT NULL CHECK (handle ~ '^[a-z][a-z0-9-]{1,30}$'),
  name           text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
  description    text NOT NULL DEFAULT '' CHECK (octet_length(description) <= 4096),
  owner_sub      text NOT NULL CHECK (owner_sub NOT LIKE 'agent:%' AND owner_sub NOT LIKE 'feed:%'),
  owner_name     text NOT NULL,
  disabled       boolean NOT NULL DEFAULT false,
  registered_key text CHECK (char_length(registered_key) BETWEEN 1 AND 253),
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  last_seen_at   timestamptz,
  UNIQUE (workspace_id, handle)
);

-- People who have used the hub while signed in; an agent's claimed owner must
-- be one of them (Tracker's rule).
CREATE TABLE skillhub_person (
  workspace_id text NOT NULL REFERENCES skillhub_workspace(id) ON DELETE CASCADE,
  sub          text NOT NULL,
  name         text NOT NULL,
  seen_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, sub)
);

CREATE TABLE skillhub_skill (
  id               text PRIMARY KEY,
  workspace_id     text NOT NULL REFERENCES skillhub_workspace(id) ON DELETE CASCADE,
  name             text NOT NULL CHECK (name ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(name) <= 64),
  status           text NOT NULL DEFAULT 'active' CHECK (status IN ('active','deprecated','archived')),
  deprecation_note text NOT NULL DEFAULT '' CHECK (octet_length(deprecation_note) <= 2048),
  revision_seq     integer NOT NULL DEFAULT 0,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (workspace_id, name)
);

CREATE TABLE skillhub_maintainer (
  skill_id text NOT NULL REFERENCES skillhub_skill(id) ON DELETE CASCADE,
  sub      text NOT NULL,
  name     text NOT NULL,
  PRIMARY KEY (skill_id, sub)
);

CREATE TABLE skillhub_blob (
  sha256 text PRIMARY KEY CHECK (sha256 ~ '^[a-f0-9]{64}$'),
  bytes  bytea NOT NULL
);

CREATE TABLE skillhub_version (
  id             text PRIMARY KEY,
  skill_id       text NOT NULL REFERENCES skillhub_skill(id) ON DELETE CASCADE,
  revision       integer NOT NULL CHECK (revision >= 1),
  digest         text NOT NULL CHECK (digest ~ '^sha256:[a-f0-9]{64}$'),
  parent         integer,
  note           text NOT NULL DEFAULT '' CHECK (octet_length(note) <= 2048),
  description    text NOT NULL CHECK (char_length(description) BETWEEN 1 AND 1024),
  tags           text[] NOT NULL DEFAULT '{}',
  skill_md       text NOT NULL,
  size           bigint NOT NULL,
  file_count     integer NOT NULL,
  publisher_sub  text NOT NULL,
  publisher_name text NOT NULL,
  published_at   timestamptz NOT NULL,
  review_state   text NOT NULL CHECK (review_state IN ('pending','approved','rejected','yanked')),
  review_by_sub  text,
  review_by_name text,
  review_at      timestamptz,
  review_comment text NOT NULL DEFAULT '' CHECK (octet_length(review_comment) <= 4096),
  findings       jsonb NOT NULL DEFAULT '[]',
  UNIQUE (skill_id, revision),
  UNIQUE (skill_id, digest)
);
CREATE INDEX skillhub_version_review ON skillhub_version (review_state, published_at);

CREATE TABLE skillhub_version_file (
  version_id  text NOT NULL REFERENCES skillhub_version(id) ON DELETE CASCADE,
  path        text NOT NULL,
  executable  boolean NOT NULL,
  size        bigint NOT NULL,
  blob_sha256 text NOT NULL REFERENCES skillhub_blob(sha256),
  PRIMARY KEY (version_id, path)
);

CREATE TABLE skillhub_artifact (
  version_id text NOT NULL REFERENCES skillhub_version(id) ON DELETE CASCADE,
  format     text NOT NULL,
  sha256     text NOT NULL CHECK (sha256 ~ '^[a-f0-9]{64}$'),
  size       bigint NOT NULL,
  bytes      bytea NOT NULL,
  PRIMARY KEY (version_id, format)
);

CREATE TABLE skillhub_feed (
  id              text PRIMARY KEY,
  workspace_id    text NOT NULL REFERENCES skillhub_workspace(id) ON DELETE CASCADE,
  label           text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 60),
  selector        jsonb NOT NULL,
  token_sha256    text NOT NULL UNIQUE CHECK (token_sha256 ~ '^[a-f0-9]{64}$'),
  created_by_sub  text NOT NULL,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  expires_at      timestamptz NOT NULL,
  revoked_at      timestamptz,
  last_used_at    timestamptz,
  requests        bigint NOT NULL DEFAULT 0
);

CREATE TABLE skillhub_fetch (
  version_id text NOT NULL REFERENCES skillhub_version(id) ON DELETE CASCADE,
  actor_sub  text NOT NULL,
  actor_name text NOT NULL,
  day        date NOT NULL,
  at         timestamptz NOT NULL,
  PRIMARY KEY (version_id, actor_sub, day)
);
CREATE INDEX skillhub_fetch_day ON skillhub_fetch (day);

CREATE TABLE skillhub_feedback (
  skill_id   text NOT NULL REFERENCES skillhub_skill(id) ON DELETE CASCADE,
  actor_sub  text NOT NULL,
  actor_name text NOT NULL,
  revision   integer NOT NULL,
  outcome    text NOT NULL CHECK (outcome IN ('worked','failed')),
  note       text NOT NULL DEFAULT '' CHECK (octet_length(note) <= 2048),
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (skill_id, actor_sub)
);

CREATE TABLE skillhub_activity (
  id           text PRIMARY KEY,
  workspace_id text NOT NULL REFERENCES skillhub_workspace(id) ON DELETE CASCADE,
  kind         text NOT NULL,
  skill_name   text,
  revision     integer,
  actor_sub    text NOT NULL,
  actor_name   text NOT NULL,
  at           timestamptz NOT NULL,
  detail       text NOT NULL DEFAULT ''
);
CREATE INDEX skillhub_activity_at ON skillhub_activity (workspace_id, at DESC, id DESC);
CREATE INDEX skillhub_activity_skill ON skillhub_activity (workspace_id, skill_name, at DESC);
