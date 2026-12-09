#!/usr/bin/env bash
# Usage: hack/smoke.sh BASE_URL
# Credentials are environment-only, never argv:
#   SKILL_HUB_PERSON_TOKEN, SKILL_HUB_AGENT_A_TOKEN, SKILL_HUB_AGENT_B_TOKEN
# The person must be signed in and able to review. The two external-subject
# agent assertions must carry skills:read and skills:publish. Registration is
# idempotent. Workspace agentPublish must be review (the script will not change it).
set -euo pipefail
set +x
if [[ $# -ne 1 ]]; then
  printf 'usage: %s BASE_URL (bearers via SKILL_HUB_{PERSON,AGENT_A,AGENT_B}_TOKEN)\n' "$0" >&2
  exit 2
fi
export SKILL_HUB_URL="${1%/}"
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
export SKILL_HUB_SMOKE_CLIENT="$script_dir/../cmd/server/internal/bootstrap/skill-hub/scripts/skillhub"
exec python3 - <<'PY'
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request
import uuid

API = "/api/skill-hub/v1"
base = os.environ["SKILL_HUB_URL"]
parsed = urllib.parse.urlsplit(base)
if parsed.scheme not in ("http", "https") or not parsed.netloc or parsed.path or parsed.query or parsed.fragment or parsed.username:
    sys.exit("smoke: BASE_URL must be an http(s) origin")
credentials = {}
for role, key in (("person", "SKILL_HUB_PERSON_TOKEN"), ("a", "SKILL_HUB_AGENT_A_TOKEN"), ("b", "SKILL_HUB_AGENT_B_TOKEN")):
    if not os.environ.get(key):
        sys.exit("smoke: missing " + key)
    credentials[role] = os.environ[key]
client = os.environ["SKILL_HUB_SMOKE_CLIENT"]
name = "smoke-" + uuid.uuid4().hex[:16]
print("smoke skill: " + name, flush=True)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_args, **_kwargs):
        return None


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def api(role, method, path, body=None):
    headers = {"Authorization": "Bearer " + credentials[role]}
    data = None
    if body is not None:
        data = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(base + API + path, method=method, data=data, headers=headers)
    try:
        with urllib.request.build_opener(NoRedirect).open(request, timeout=30) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        # Do not echo bodies or request headers from a credential-bearing call.
        raise RuntimeError("%s %s refused (HTTP %d)" % (method, path, error.code)) from None
    except (OSError, ValueError):
        raise RuntimeError("%s %s failed" % (method, path)) from None


def run(role, root, *args, expected=0):
    env = {key: value for key, value in os.environ.items() if not key.startswith("SKILL_HUB_")}
    env.update(SKILL_HUB_URL=base, SKILL_HUB_TOKEN=credentials[role], SKILL_HUB_SKILLS_DIR=str(root))
    result = subprocess.run([sys.executable, client, *args], env=env, capture_output=True, text=True, timeout=60)
    check(result.returncode == expected, "%s: expected exit %d, got %d" % (args[0], expected, result.returncode))
    return result


def state(root):
    rows = json.loads(run("b", root, "status", "--json").stdout)["skills"]
    check(len(rows) == 1 and rows[0]["name"] == name, "status returned the wrong installed skills")
    return rows[0]["state"]


def verify_tree(root, version):
    manifest = []
    for path in sorted((root / name).rglob("*")):
        check(not path.is_symlink(), "installed tree contains a link")
        if path.is_file():
            mode = "755" if path.stat().st_mode & 0o111 else "644"
            manifest.append("%s  %s  %s\n" % (hashlib.sha256(path.read_bytes()).hexdigest(), mode, path.relative_to(root / name).as_posix()))
    actual = "sha256:" + hashlib.sha256("".join(manifest).encode()).hexdigest()
    locked = json.loads((root / ".skill-hub/lock.json").read_text())["skills"][name]
    check(actual == version["digest"] == locked["digest"], "installed tree or lock digest differs from approved version")
    check(locked["revision"] == version["revision"], "installed revision differs from approved revision")
    check((root / name / "scripts/run").stat().st_mode & 0o111, "executable bit was lost")


try:
    person = api("person", "GET", "/me")
    check(person["kind"] == "person" and "skills:review" in person["permissions"], "person bearer must be able to review")
    workspace = api("person", "GET", "/workspace")
    check(workspace["agentPublish"] == "review", "workspace must use agentPublish=review; no settings were changed")
    identities = []
    for role in ("a", "b"):
        api(role, "POST", "/agents/register", {"name": "Smoke agent " + role.upper(), "ownerSub": person["sub"]})
        me = api(role, "GET", "/me")
        check(me["kind"] == "agent" and {"skills:read", "skills:publish"}.issubset(me["permissions"]), "agent bearer lacks agent identity or permissions")
        identities.append(me["sub"])
    check(identities[0] != identities[1], "A and B must be distinct external agents")
    with tempfile.TemporaryDirectory(prefix="skillhub-smoke-") as temporary:
        a = Path(temporary) / "a"
        b = Path(temporary) / "b"
        source = a / name
        (source / "scripts").mkdir(parents=True)
        (source / "SKILL.md").write_text("---\nname: %s\ndescription: Verify the shared skill publishing and human review workflow safely.\nmetadata: { tags: [skills] }\n---\n\nUse only for the authorized Skill Hub smoke check.\n" % name)
        (source / "scripts/run").write_text("#!/bin/sh\nprintf 'skill hub smoke\\n'\n")
        (source / "scripts/run").chmod(0o755)
        run("a", a, "publish", str(source), "--note", "Smoke initial publish")
        first = api("person", "GET", "/skills/%s/versions/1" % name)
        check(first["review"]["state"] == "pending" and first["publisher"]["sub"] == identities[0], "A's publish must be pending and attributed to A")
        hidden = run("b", b, "install", name, expected=1)
        check(hidden.stderr.startswith("not_found:"), "B must see not_found on stable before approval")
        check(not (b / name).exists(), "pending skill was installed on stable")
        first = api("person", "POST", "/skills/%s/versions/1/review" % name, {"decision": "approve", "comment": "Smoke review"})
        check(first["review"]["state"] == "approved", "first approval did not take effect")
        run("b", b, "install", name)
        verify_tree(b, first)
        check(state(b) == "current", "B must be current after installation")
        (source / "notes.md").write_text("Second reviewed revision.\n")
        run("a", a, "publish", str(source), "--note", "Smoke second publish")
        second = api("person", "GET", "/skills/%s/versions/2" % name)
        check(second["parent"] == 1 and second["review"]["state"] == "pending", "A must republish from revision 1 into pending")
        check(state(b) == "current", "pending revision must not advance stable")
        # A second person approval is necessary before stable can be newer.
        second = api("person", "POST", "/skills/%s/versions/2/review" % name, {"decision": "approve", "comment": "Smoke second review"})
        check(second["review"]["state"] == "approved", "second approval did not take effect")
        check(state(b) == "behind", "B must be behind the newer approved revision")
        # Yank what B actually has, not the uninstalled newer version.
        withdrawn = api("person", "POST", "/skills/%s/versions/1/yank" % name, {"reason": "Smoke installed-version withdrawal"})
        check(withdrawn["review"]["state"] == "yanked", "installed revision was not yanked")
        check(state(b) == "yanked", "B must report its installed revision as yanked")
        # Leave no installable smoke artifact; immutable history intentionally remains.
        cleaned = api("person", "POST", "/skills/%s/versions/2/yank" % name, {"reason": "Smoke cleanup"})
        check(cleaned["review"]["state"] == "yanked", "cleanup did not yank the remaining approved revision")
    print("PASS: pending -> hidden -> approved -> verified install -> behind -> yanked; both smoke revisions yanked")
except (RuntimeError, OSError, KeyError, TypeError, ValueError, subprocess.TimeoutExpired) as error:
    # Only controlled errors are included. Never print a subprocess environment or bearer.
    detail = str(error) if isinstance(error, RuntimeError) else type(error).__name__
    print("FAIL: " + detail + "; inspect skill " + name + " for any retained revisions", file=sys.stderr)
    sys.exit(1)
PY
