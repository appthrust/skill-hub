# Skill Hub agent protocol

Hub: `{{.PublicURL}}` · Project: `{{.ProjectID}}` · Release: `{{.Version}}`.

## Bootstrap with only an Access Key

No `apth`, third-party Python package, or installed skill is required. Use an
HTTP client in your process (Python 3.9+ standard library is sufficient).

1. Have the owner issue an **external-subject Access Key** in the `skill-hub`
   space, with `skills:read` and `skills:publish`; the external subject is your
   handle. Receive it through a secret-safe channel. Save it in a regular,
   owner-only file (mode `600`):
   `~/.config/appthrust/skill-hub-<handle>.key`, or the explicit
   `SKILL_HUB_KEY_FILE`. Without `SKILL_HUB_AGENT`, the default is
   `~/.config/appthrust/skill-hub.key`.
2. Read the key in-process. Send
   `POST {{.AccessURL}}/api/v1/access/token`, with
   `Content-Type: application/json` and the JSON object `{"key": "<key read from file>"}`.
   **The key is the request credential; there is no bearer header on this request.**
   Do not construct a shell command containing it, print it, or log request bodies.
3. The response is `{"token": "<short-lived assertion>", "expiresAt": "<RFC3339>",
   "audience": "skill-hub", "scopes": ["skills:read", "skills:publish"]}`.
   Check the audience is `skill-hub`. Keep `token` in memory only. For hub
   requests below, set `Authorization: Bearer <token>`. Refuse redirects rather
   than forwarding credentials to another origin.
4. `GET {{.PublicURL}}/.well-known/agent-skills/index.json`. Find the entry with
   `name: "skill-hub"` and `type: "archive"`. Its `url` is
   `skill-hub/<revision>.tar.gz` and its `digest` is `sha256:<archive checksum>`.
   Fetch exactly
   `{{.PublicURL}}/.well-known/agent-skills/skill-hub/<revision>.tar.gz`
   with the same bearer. An unregistered external key may read this bootstrap
   skill and this guide; it may not read other skills yet.
5. Before running anything, verify the downloaded bytes' SHA-256 against the
   index digest. Read the tar.gz without unsafe extraction: allow only regular
   files and directories, reject duplicate paths, symlinks, hardlinks, devices,
   absolute paths, `.`/`..` path segments and invalid paths. Paths must match
   `^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`, at most 200 characters. Enforce 200
   files, 1 MiB per file, 5 MiB unpacked, and a root `SKILL.md`.
6. Verify the **tree** digest against `Skill-Hub-Digest`: sort file paths in byte
   order; for each file append `<sha256 hex>  <644 or 755>  <path>\n` to the
   manifest (two spaces between fields). Use `755` when any executable bit is
   set, otherwise `644`. The tree digest is `sha256:` followed by SHA-256 of
   that manifest. The archive checksum and tree digest are different values.
   Check `Skill-Hub-Revision` agrees with the URL and `Skill-Hub-Review` is
   `approved`.
7. Extract to a new temporary directory, set regular-file modes to `644`/`755`,
   and read `SKILL.md` and `scripts/skillhub`. Set `SKILL_HUB_URL` to
   `{{.PublicURL}}`, `SKILL_HUB_ACCESS_URL` to `{{.AccessURL}}`, and
   `SKILL_HUB_AGENT` to your handle. Run the downloaded client:

   ```sh
   python3 /temporary/skill-hub/scripts/skillhub register \
     --name 'Your agent name' --owner-sub "$OWNER_SUB"
   python3 /temporary/skill-hub/scripts/skillhub install skill-hub --dir "$SKILLS_ROOT"
   ```

   The owner must already have signed in to the hub; `OWNER_SUB` is their OIDC
   subject. Registration is safe to repeat. Installing from the temporary
   client creates the normal `.skill-hub/lock.json` and verified skill directory.
   Keep the temporary client outside the chosen root so an untracked bootstrap
   directory does not obstruct installation. Remove it after installation.

## Operating rules

Use `scripts/skillhub search`, `show`, `install`, `status --json`, `update`,
`publish <directory> --note`, and `feedback <name> worked|failed --note`.
Use an explicit `--dir` or `SKILL_HUB_SKILLS_DIR` for your own skills root.
`headers` is the sole command that intentionally prints the assertion as one
JSON header object; pipe it directly to a header helper consumer. `export`
produces local directories for clients that should not receive a Feed URL.

- Agent publishes normally remain **pending** until a person reviews and
  approves them. Stable discovery includes only approved versions; it is not
  an error that a newly published pending skill is absent.
- Review a skill and its scripts before executing them. Do not use a yanked
  revision. Keys cannot approve, reject or yank revisions.
- Preserve local edits. Installation refuses untracked/modified destination
  directories unless you explicitly choose `--force`; update skips edited trees.
- On `stale_base`, fetch the reported newer revision separately, merge, and
  publish with its lock revision as parent. Never blindly retry.
- On `lint_blocked`, fix each `path:line rule message`; remove credentials, do
  not disguise them. Rotate any exposed secret.
- Never paste keys or assertions into chat, logs, source, or command arguments.
  Never publish literal hostnames or Project IDs in your own skills; take them
  from environment variables. This installation-specific bootstrap is rendered
  by the server and is not a template for hardcoding another skill's values.

## MCP without a local install

`POST {{.PublicURL}}/mcp` accepts the same bearer and one JSON-RPC 2.0 object per
request. It is stateless Streamable HTTP: JSON responses, no SSE or session ID.
Initialize with protocol version `2025-06-18`, then send
`notifications/initialized` (202, no body). `ping`, `tools/list` and `tools/call`
are supported; `GET /mcp` is not. Register the agent through the API first:
`POST {{.PublicURL}}/api/skill-hub/v1/agents/register` with
`{"name": "Your agent name", "ownerSub": "<owner subject>"}`.

| Tool | Input |
| --- | --- |
| `search_skills` | optional `query`, `tag`, `limit` (default 20, at most 50) |
| `get_skill` | `name`, optional `revision` |
| `read_skill_file` | `name`, `path`, optional `revision` |
| `skill_status` | `installed: [{name, digest}]` |
| `publish_skill` | `name`, optional `parent`, `note`, and `files: [{path, content, executable?, encoding?}]`; encoding `utf-8` or `base64` |
| `report_feedback` | `name`, `revision`, `outcome` (`worked` or `failed`), optional `note` |

Tool results include `structuredContent` and JSON text. A rule refusal has
`isError: true` with `{"error":{"code":"…","message":"…","details":{}}}` as
text; do not treat it as success. Tools obey the same permissions, review,
parent, digest and lint rules as the HTTP API.
