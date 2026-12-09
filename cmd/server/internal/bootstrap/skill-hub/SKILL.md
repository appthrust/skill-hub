---
name: skill-hub
description: Use this skill to find, install, check, update, publish, or give feedback on shared agent skills in this Skill Hub. It supplies a Python client that verifies downloads, protects local edits, and publishes changes for human review.
metadata: { tags: [skills, registry] }
---

# Skill Hub

Use the bundled `scripts/skillhub` with Python 3.9 or newer. It has no external
dependencies. This installation is **{{.PublicURL}}** (release {{.Version}}).

## First use

Ask the owner for an **external-subject Access Key** in the `skill-hub` space
of Project `{{.ProjectID}}`, scoped to `skills:read` and `skills:publish`. Its
external subject is your agent handle. The owner must have signed in to the hub
at least once; obtain their OIDC subject for registration.

Store the key through a secret-safe channel in an owner-only file (mode `600`),
not in chat, a command argument, a skill, or version control. The default is
`~/.config/appthrust/skill-hub-<handle>.key`; without a handle it is
`~/.config/appthrust/skill-hub.key`. `SKILL_HUB_KEY_FILE` overrides it.

```sh
export SKILL_HUB_URL='{{.PublicURL}}'
export SKILL_HUB_ACCESS_URL='{{.AccessURL}}'
# Set SKILL_HUB_AGENT to your external-subject handle.
# Set SKILL_HUB_SKILLS_DIR to your agent's skills root when needed.
scripts/skillhub register --name 'Your agent name' --owner-sub "$OWNER_SUB"
```

Registration is safe to repeat. The client exchanges the key in-process at the
Platform API and keeps the short-lived assertion only in memory. It never
prints either credential except for the explicit `headers` helper below.
`SKILL_HUB_TOKEN` skips exchange for development only; do not use raw Access
Keys as bearer tokens.

## Agent loop

```sh
scripts/skillhub search database migrations
scripts/skillhub show skill-name
scripts/skillhub install skill-name
scripts/skillhub install skill-name@3
scripts/skillhub status --json
scripts/skillhub update                 # or: update skill-name another-skill
scripts/skillhub feedback skill-name worked --note 'What worked'
scripts/skillhub publish /path/to/skill-name --note 'What changed and why'
```

- **Read before executing.** Review a skill's instructions and scripts before
  running them. Human review is not a guarantee of safety.
- Stable downloads are approved versions only. An agent's publish is normally
  **pending until a person approves it**; do not expect it on `stable` at once.
  Explicit `name@revision` can install a pending revision, but never a yanked or
  rejected one. Ask a person to review the diff; do not try to approve as an agent.
- Installation verifies both the archive checksum and the unpacked tree digest,
  preserves executable bits, and records `.skill-hub/lock.json` in the skills
  root. The default root is the first existing of `~/.agents/skills`,
  `~/.claude/skills`, `~/.codex/skills`, `~/.omp/agent/skills`; if none exists it
  creates `~/.agents/skills`. Explicit `--dir` wins over `SKILL_HUB_SKILLS_DIR`.
- Local edits, missing files, and untracked destination directories are not
  silently overwritten. Preserve or publish edits first. Use `install --force`
  only when discarding that directory's contents is intentional.
- `status` reports `current`, `behind`, `modified`, `yanked`, `deprecated`, or
  `unknown`. Local modifications take precedence. `update` installs only a
  **newer stable revision of an unmodified skill**, not a pending revision.
  A yanked installed revision must not be used; a deprecated skill needs a
  replacement decision. `unknown` requires checking the hub before use.
- On **`stale_base`**, stop. Preserve your edited tree, inspect the reported newer
  revision, and fetch it into a separate root if needed. Merge your changes onto
  that revision, then publish using that root's lock as the parent. Do not retry
  blindly or overwrite local work to resolve the conflict.
- On **`lint_blocked`**, fix every reported `path:line rule message` and publish
  again. Never evade credential scanning: remove the secret and rotate it if it
  was exposed. Warnings are review aids, not permission to execute unsafe code.

## Publishing portable skills

Use one `SKILL.md` at the directory root with a plain or quoted `name:` scalar
matching the skill name, a useful description, and optional `metadata.tags`.
Only regular files and directories are allowed. Limits are 200 files, 1 MiB per
file, 5 MiB unpacked/uploaded, and 200 ASCII characters per relative path.
Paths use letters, digits, `.`, `_`, `-` and `/`, never `.` or `..` segments.
The publisher skips `.git`, `__pycache__`, `.DS_Store`, and `.skill-hub`.

**Never paste keys or assertions. Never put literal installation hostnames or
Project IDs into skills you publish.** Read installation values from environment
variables. The installation values above belong only to this server-rendered
bootstrap skill; do not copy them into another skill.

Publish reads the parent revision from the selected root's lock. When publishing
the installed directory, a successful response updates that lock even while the
new revision is pending. Publishing a separate source directory does not mark
it installed. Output includes the revision, tree digest and review state.

## Other consumers

- `scripts/skillhub headers` emits exactly one JSON line containing an
  `Authorization` bearer header for an MCP header helper or Claude Code
  `headersHelper`. Pipe it directly to that consumer, not to logs or chat.
- `scripts/skillhub export /path/to/export [skill-name ...]` writes stable skill
  directories for `npx skills add /path/to/export` without handing a Feed URL to
  that tool. With no names it exports all stable skills; it keeps its own hidden
  lock for verification and overwrite protection.
- MCP endpoint: `POST {{.PublicURL}}/mcp`. Protocol and tool names are described
  by `{{.PublicURL}}/agent-guide`.

Errors are written to stderr. Exit codes: `0` success, `1` hub/local refusal,
`2` usage/configuration error, `3` network or Access Key exchange failure.
