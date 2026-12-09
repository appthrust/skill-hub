#!/usr/bin/env python3
"""Offline subprocess tests for the shipped, stdlib-only skillhub client."""
import gzip
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import io
import json
import os
from pathlib import Path
import runpy
import subprocess
import sys
import tarfile
import tempfile
import threading
import unittest
from urllib.parse import parse_qs, unquote, urlsplit

CLIENT = Path(__file__).resolve().parents[1] / "cmd/server/internal/bootstrap/skill-hub/scripts/skillhub"
API = "/api/skill-hub/v1"
DISCOVERY = "/.well-known/agent-skills/"


def digest(files):
    manifest = "".join("%s  %s  %s\n" % (hashlib.sha256(data).hexdigest(), "755" if executable else "644", path)
                       for path, (data, executable) in sorted(files.items()))
    return "sha256:" + hashlib.sha256(manifest.encode()).hexdigest()


def archive(files, extra=None):
    out = io.BytesIO()
    with gzip.GzipFile(fileobj=out, mode="wb", mtime=0, filename="") as zipped:
        with tarfile.open(fileobj=zipped, mode="w", format=tarfile.PAX_FORMAT) as tar:
            for path, (data, executable) in sorted(files.items()):
                entry = tarfile.TarInfo(path)
                entry.size, entry.mode = len(data), 0o755 if executable else 0o644
                tar.addfile(entry, io.BytesIO(data))
            if extra is not None:
                tar.addfile(extra, io.BytesIO(b""))
    return out.getvalue()


def read_archive(payload):
    with tarfile.open(fileobj=io.BytesIO(payload), mode="r:gz") as tar:
        return {member.name: (tar.extractfile(member).read(), bool(member.mode & 0o111))
                for member in tar if member.isfile()}


def fixture(revision=1):
    return {"SKILL.md": (b"---\nname: sample\ndescription: A useful sample skill for offline client verification.\n---\n\nUse this skill.\n", False),
            "scripts/run": (("#!/bin/sh\nprintf 'revision %d\\n'\n" % revision).encode(), True),
            "references/note.md": (("revision %d\n" % revision).encode(), False)}


class FakeHub:
    def __init__(self):
        self.versions = []
        self.published = []
        self.requests = []
        self.refusal = None
        self.skill_status = "active"
        self.exchange_failure = False
        self.exchange_audience = "skill-hub"
        self.served_archive = None
        self.header_digest = None
        self.add(fixture())

    def add(self, files, state="approved"):
        revision = len(self.versions) + 1
        data = archive(files)
        version = {"id": str(revision), "skill": "sample", "revision": revision, "digest": digest(files),
                   "parent": revision - 1 or None, "note": "", "description": "A sample skill", "tags": [],
                   "publisher": {"sub": "agent:a", "name": "Agent A", "kind": "agent"},
                   "publishedAt": "2026-01-01T00:00:00Z", "review": {"state": state, "by": None, "at": None, "comment": ""},
                   "size": sum(len(v[0]) for v in files.values()), "fileCount": len(files),
                   "artifacts": [{"format": "agentskills-tar", "sha256": hashlib.sha256(data).hexdigest(), "size": len(data)}],
                   "files": [{"path": path, "sha256": hashlib.sha256(content).hexdigest(), "size": len(content), "executable": executable}
                             for path, (content, executable) in sorted(files.items())], "findings": []}
        self.versions.append((version, data, files))
        return version

    def stable(self):
        return next((v for v in reversed(self.versions) if v[0]["review"]["state"] == "approved"), None)

    @staticmethod
    def ref(version):
        return {"revision": version["revision"], "digest": version["digest"], "reviewState": version["review"]["state"],
                "publisher": version["publisher"], "publishedAt": version["publishedAt"]}

    def handler(self):
        hub = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_args):
                pass

            def reply(self, payload, status=200, headers=None):
                if not isinstance(payload, bytes):
                    payload = json.dumps(payload).encode()
                self.send_response(status)
                self.send_header("Content-Length", str(len(payload)))
                for name, value in (headers or {}).items():
                    self.send_header(name, value)
                self.end_headers()
                self.wfile.write(payload)

            def error(self, code, message, status=400, details=None):
                self.reply({"error": {"code": code, "message": message, "details": details or {}}}, status)

            def do_GET(self):
                self.handle_request()

            def do_POST(self):
                self.handle_request()

            def do_PUT(self):
                self.handle_request()

            def handle_request(self):
                parsed = urlsplit(self.path)
                path = parsed.path
                body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
                hub.requests.append((self.command, self.path, dict(self.headers), body))
                if path == "/api/v1/access/token":
                    if hub.exchange_failure:
                        self.error("access_key_denied", "do not echo fixture-access", 403)
                    else:
                        self.reply({"token": "signed.fixture.assertion", "audience": hub.exchange_audience,
                                    "expiresAt": "2026-01-01T00:05:00Z", "scopes": ["skills:read", "skills:publish"]})
                    return
                if self.headers.get("Authorization") not in ("Bearer test-bearer", "Bearer signed.fixture.assertion"):
                    self.error("unauthenticated", "bearer required", 401)
                    return
                if path == API + "/agents/register":
                    self.reply({"id": "a", "handle": "test-agent"}, 201)
                elif path == DISCOVERY + "index.json":
                    stable = hub.stable()
                    self.reply({"$schema": "https://schemas.agentskills.io/discovery/0.2.0/schema.json", "skills": [] if stable is None else [
                        {"name": "sample", "type": "archive", "description": stable[0]["description"],
                         "url": "sample/%d.tar.gz" % stable[0]["revision"],
                         "digest": "sha256:" + hashlib.sha256(stable[1]).hexdigest()}]})
                elif path.startswith(DISCOVERY + "sample/"):
                    leaf = path.rsplit("/", 1)[1]
                    if leaf == "SKILL.md":
                        revision = parse_qs(parsed.query).get("rev")
                        record = hub.versions[int(revision[0]) - 1] if revision else hub.stable()
                        if record is None:
                            self.error("not_found", "no stable version", 404)
                        else:
                            self.reply(record[2]["SKILL.md"][0])
                        return
                    revision = int(leaf.split(".")[0])
                    version, data, _ = hub.versions[revision - 1]
                    if version["review"]["state"] in ("yanked", "rejected"):
                        self.error("gone", "version withdrawn", 410, {"state": version["review"]["state"]})
                    else:
                        self.reply(hub.served_archive if hub.served_archive is not None else data, headers={
                            "Skill-Hub-Revision": str(revision), "Skill-Hub-Digest": hub.header_digest or version["digest"],
                            "Skill-Hub-Review": version["review"]["state"]})
                elif path == API + "/skills/sample":
                    stable = hub.stable()
                    self.reply({"name": "sample", "status": hub.skill_status,
                                "stable": hub.ref(stable[0]) if stable else None,
                                "latest": hub.ref(hub.versions[-1][0])})
                elif path == API + "/skills/sample/versions" and self.command == "POST":
                    parent = parse_qs(parsed.query).get("parent", [None])[0]
                    note = unquote(self.headers.get("Skill-Hub-Note", ""))
                    hub.published.append((body, parent, note, dict(self.headers)))
                    latest = hub.versions[-1][0] if hub.versions else None
                    if hub.refusal:
                        code, message, status, details = hub.refusal
                        self.error(code, message, status, details)
                    elif parent != (str(latest["revision"]) if latest else None):
                        self.error("stale_base", "parent is not latest", 409, {"latest": hub.ref(latest) if latest else None})
                    else:
                        files = read_archive(body)
                        if latest and digest(files) == latest["digest"]:
                            self.reply(latest)
                        else:
                            version = hub.add(files, "pending")
                            version["note"] = note
                            self.reply(version, 201)
                elif path.startswith(API + "/skills/sample/versions/"):
                    revision = int(path.rsplit("/", 1)[1])
                    if revision > len(hub.versions):
                        self.error("not_found", "unknown revision", 404)
                    else:
                        self.reply(hub.versions[revision - 1][0])
                elif path == API + "/skills/sample/feedback":
                    self.reply(json.loads(body))
                else:
                    self.error("not_found", "no such route", 404)
        return Handler


class ClientTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.client = runpy.run_path(str(CLIENT))

    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.home = Path(self.temporary.name)
        self.root = self.home / "skills"
        self.hub = FakeHub()
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), self.hub.handler())
        self.thread = threading.Thread(target=self.server.serve_forever, kwargs={"poll_interval": 0.01}, daemon=True)
        self.thread.start()
        self.addCleanup(self.stop_server)
        self.url = "http://127.0.0.1:%d" % self.server.server_port
        self.env = {key: value for key, value in os.environ.items() if not key.startswith("SKILL_HUB_")}
        self.env.update(HOME=str(self.home), SKILL_HUB_URL=self.url, SKILL_HUB_TOKEN="test-bearer", SKILL_HUB_SKILLS_DIR=str(self.root))

    def stop_server(self):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join()

    def run_client(self, *args, code=0, env=None):
        result = subprocess.run([sys.executable, str(CLIENT), *args], env=self.env if env is None else env,
                                capture_output=True, text=True, timeout=10)
        self.assertEqual(result.returncode, code, result.stderr)
        return result

    def lock(self, root=None):
        return json.loads(((root or self.root) / ".skill-hub/lock.json").read_text())

    def state(self):
        return json.loads(self.run_client("status", "--json").stdout)["skills"][0]["state"]

    def test_install_digest_executable_and_lock(self):
        self.run_client("install", "sample")
        lock = self.lock()
        self.assertEqual(lock["version"], 1)
        self.assertEqual(lock["source"], self.url)
        self.assertEqual(lock["skills"]["sample"]["revision"], 1)
        self.assertTrue(lock["skills"]["sample"]["installedAt"].endswith("Z"))
        self.assertEqual(lock["skills"]["sample"]["digest"], digest(fixture()))
        for path, (data, executable) in fixture().items():
            installed = self.root / "sample" / path
            self.assertEqual(installed.read_bytes(), data)
            self.assertEqual(installed.stat().st_mode & 0o777, 0o755 if executable else 0o644)
        self.assertEqual(self.state(), "current")

    def test_tampered_archive_and_tree_header_refused(self):
        self.hub.served_archive = archive(fixture(99))
        result = self.run_client("install", "sample", code=1)
        self.assertIn("digest_mismatch:", result.stderr)
        self.assertFalse((self.root / "sample").exists())
        self.hub.served_archive = None
        self.hub.header_digest = "sha256:" + "0" * 64
        result = self.run_client("install", "sample", code=1)
        self.assertIn("digest_mismatch:", result.stderr)
        self.assertFalse((self.root / ".skill-hub/lock.json").exists())

    def test_unsafe_archive_members_refused_before_writes(self):
        for name, kind in (("../escaped", tarfile.REGTYPE), ("/absolute", tarfile.REGTYPE),
                           ("link", tarfile.SYMTYPE), ("hard", tarfile.LNKTYPE),
                           ("device", tarfile.CHRTYPE), ("SKILL.md", tarfile.REGTYPE)):
            with self.subTest(name=name):
                member = tarfile.TarInfo(name)
                member.type, member.linkname = kind, "SKILL.md"
                payload = archive(fixture(), member)
                version, _, files = self.hub.versions[0]
                self.hub.versions[0] = (version, payload, files)
                result = self.run_client("install", "sample", code=1)
                self.assertIn("invalid_archive:", result.stderr)
                self.assertFalse((self.root / "sample").exists())
        self.assertFalse((self.home / "escaped").exists())

    def test_modifications_and_untracked_directory_protected(self):
        self.run_client("install", "sample")
        path = self.root / "sample/references/note.md"
        path.write_text("local edits\n")
        old_lock = self.lock()
        self.assertEqual(self.state(), "modified")
        self.hub.add(fixture(2))
        self.assertIn("modified", self.run_client("update").stdout)
        self.run_client("install", "sample", code=1)
        self.assertEqual(path.read_text(), "local edits\n")
        self.assertEqual(self.lock(), old_lock)
        (self.root / ".skill-hub/lock.json").unlink()
        self.assertIn("without a lock", self.run_client("install", "sample", code=1).stderr)
        self.run_client("install", "sample", "--force")
        self.assertEqual(path.read_bytes(), fixture(2)["references/note.md"][0])

    def test_update_ignores_pending_then_installs_new_stable(self):
        self.run_client("install", "sample")
        version = self.hub.add(fixture(2), "pending")
        self.assertEqual(self.state(), "current")
        self.run_client("update", "sample")
        self.assertEqual(self.lock()["skills"]["sample"]["revision"], 1)
        version["review"]["state"] = "approved"
        self.assertEqual(self.state(), "behind")
        self.run_client("update", "sample")
        self.assertEqual(self.lock()["skills"]["sample"]["revision"], 2)
        self.assertEqual(self.state(), "current")

    def test_yanked_deprecated_and_unknown_states(self):
        self.run_client("install", "sample")
        self.hub.skill_status = "deprecated"
        self.assertEqual(self.state(), "deprecated")
        self.hub.versions[0][0]["review"]["state"] = "yanked"
        self.assertEqual(self.state(), "yanked")
        self.hub.versions[0][0]["review"]["state"] = "rejected"
        self.assertEqual(self.state(), "unknown")
        (self.root / "sample/SKILL.md").unlink()
        self.assertEqual(self.state(), "modified")

    def test_explicit_revision_can_install_pending_but_not_yanked(self):
        self.hub.add(fixture(2), "pending")
        self.run_client("install", "sample@2")
        self.assertEqual(self.lock()["skills"]["sample"]["revision"], 2)
        self.hub.versions[1][0]["review"]["state"] = "yanked"
        self.assertIn("gone:", self.run_client("install", "sample@2", code=1).stderr)

    def test_publish_body_parent_note_determinism_and_lock(self):
        self.run_client("install", "sample")
        path = self.root / "sample"
        (path / "references/note.md").write_text("new content\n")
        note = "Improve notes: 日本語 / 100%"
        result = self.run_client("publish", str(path), "--note", note)
        self.assertIn("sample@2", result.stdout)
        self.assertIn("pending", result.stdout)
        body, parent, sent_note, headers = self.hub.published[-1]
        self.assertEqual(parent, "1")
        self.assertEqual(sent_note, note)
        self.assertEqual(headers["Content-Type"], "application/gzip")
        self.assertIn("%", headers["Skill-Hub-Note"])
        files = read_archive(body)
        expected = fixture()
        expected["references/note.md"] = (b"new content\n", False)
        self.assertEqual(files, expected)
        self.assertEqual(self.lock()["skills"]["sample"]["digest"], digest(files))
        self.assertEqual(self.lock()["skills"]["sample"]["revision"], 2)
        with tarfile.open(fileobj=io.BytesIO(body), mode="r:gz") as tar:
            members = tar.getmembers()
            self.assertEqual([m.name for m in members], sorted(expected))
            self.assertTrue(all(m.uid == 0 and m.gid == 0 and m.mtime == 0 for m in members))
        self.assertEqual(body[4:8], b"\0\0\0\0")
        os.utime(path / "SKILL.md", (12345, 12345))
        self.run_client("publish", str(path), "--note", note)
        self.assertEqual(self.hub.published[-1][0], body)
        self.assertEqual(len(self.hub.versions), 2)  # 200 unchanged still updates/retains the lock.

    def test_publish_skips_metadata_and_does_not_track_uninstalled_tree(self):
        source = self.home / "source"
        for path, (data, executable) in fixture().items():
            target = source / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
            target.chmod(0o755 if executable else 0o644)
        for path in (".git/config", "__pycache__/junk", ".DS_Store", ".skill-hub/lock.json"):
            target = source / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(b"ignored metadata")
        self.hub.versions.clear()
        self.run_client("publish", str(source))
        body, parent, _, _ = self.hub.published[-1]
        self.assertIsNone(parent)
        self.assertEqual(read_archive(body), fixture())
        self.assertFalse((self.root / ".skill-hub/lock.json").exists())

    def test_stale_base_and_lint_blocked_stop_without_retry(self):
        self.run_client("install", "sample")
        lock = self.lock()
        self.hub.refusal = ("stale_base", "fetch and merge", 409, {"latest": {"revision": 9, "digest": "sha256:" + "a" * 64}})
        result = self.run_client("publish", str(self.root / "sample"), code=1)
        self.assertIn("stale_base: fetch and merge", result.stderr)
        self.assertIn("newer revision: 9", result.stderr)
        self.assertEqual(len(self.hub.published), 1)
        self.hub.refusal = ("lint_blocked", "fix findings", 422, {"findings": [
            {"path": "SKILL.md", "line": 8, "rule": "credential", "message": "credential shape found", "severity": "block"}]})
        result = self.run_client("publish", str(self.root / "sample"), code=1)
        self.assertIn("SKILL.md:8 credential credential shape found", result.stderr)
        self.assertEqual(len(self.hub.published), 2)
        self.assertEqual(self.lock(), lock)

    def test_headers_are_exactly_one_json_line(self):
        result = self.run_client("headers")
        self.assertEqual(result.stdout, '{"Authorization":"Bearer test-bearer"}\n')
        self.assertEqual(result.stderr, "")
        self.assertFalse(self.hub.requests)

    def test_exchange_in_process_cached_and_never_echoes_key(self):
        key = self.home / ".config/appthrust/skill-hub-test-agent.key"
        key.parent.mkdir(parents=True)
        key.write_text("fixture-access\n")
        key.chmod(0o600)
        env = dict(self.env, SKILL_HUB_AGENT="test-agent", SKILL_HUB_ACCESS_URL=self.url)
        del env["SKILL_HUB_TOKEN"]
        result = self.run_client("install", "sample", env=env)
        exchanges = [req for req in self.hub.requests if req[1] == "/api/v1/access/token"]
        self.assertEqual(len(exchanges), 1)
        self.assertEqual(json.loads(exchanges[0][3]), {"key": "fixture-access"})
        self.assertNotIn("fixture-access", result.stdout + result.stderr)
        self.assertNotIn("signed.fixture.assertion", result.stdout + result.stderr)
        self.hub.exchange_failure = True
        result = self.run_client("headers", code=3, env=env)
        self.assertEqual(result.stdout, "")
        self.assertNotIn("fixture-access", result.stderr)
        self.hub.exchange_failure = False
        self.hub.exchange_audience = "another-app"
        self.run_client("headers", code=3, env=env)
        key.chmod(0o644)
        self.assertIn("owner-only", self.run_client("headers", code=3, env=env).stderr)

    def test_register_search_show_feedback_and_export(self):
        self.run_client("register", "--name", "Agent", "--owner-sub", "person-sub", "--description", "A test agent")
        body = json.loads(self.hub.requests[-1][3])
        self.assertEqual(body, {"name": "Agent", "ownerSub": "person-sub", "description": "A test agent"})
        self.assertIn("sample", self.run_client("search", "SAMPLE").stdout)
        self.assertEqual(self.run_client("search", "absent").stdout, "")
        self.assertEqual(self.run_client("show", "sample").stdout, fixture()["SKILL.md"][0].decode())
        self.run_client("install", "sample")
        self.run_client("feedback", "sample", "worked", "--note", "It worked")
        self.assertEqual(json.loads(self.hub.requests[-1][3]), {"revision": 1, "outcome": "worked", "note": "It worked"})
        destination = self.home / "export"
        self.run_client("export", str(destination))
        self.assertEqual((destination / "sample/SKILL.md").read_bytes(), fixture()["SKILL.md"][0])
        self.assertEqual(self.lock(destination)["skills"]["sample"]["revision"], 1)

    def test_directory_default_precedence_and_source_fence(self):
        env = dict(self.env)
        del env["SKILL_HUB_SKILLS_DIR"]
        (self.home / ".claude/skills").mkdir(parents=True)
        (self.home / ".omp/agent/skills").mkdir(parents=True)
        self.run_client("install", "sample", env=env)
        self.assertTrue((self.home / ".claude/skills/sample/SKILL.md").is_file())
        explicit = self.home / "explicit"
        self.run_client("--dir", str(explicit), "install", "sample")
        self.assertTrue((explicit / "sample/SKILL.md").is_file())
        self.assertFalse(self.root.exists())
        lock_path = explicit / ".skill-hub/lock.json"
        changed = self.lock(explicit)
        changed["source"] = "https://different.invalid"
        lock_path.write_text(json.dumps(changed))
        self.assertIn("another hub", self.run_client("install", "sample", "--dir", str(explicit), code=1).stderr)

    def test_usage_and_network_exit_codes(self):
        self.run_client("install", "../bad", code=2)
        self.run_client("install", "sample@0", code=2)
        self.run_client("register", code=2)
        server = ThreadingHTTPServer(("127.0.0.1", 0), self.hub.handler())
        port = server.server_port
        server.server_close()
        env = dict(self.env, SKILL_HUB_URL="http://127.0.0.1:%d" % port)
        self.assertIn("network_error:", self.run_client("search", env=env, code=3).stderr)

    def test_digest_matches_hand_written_manifest(self):
        # SHA256("abc") and SHA256("") are fixed published test vectors. Mode and
        # byte-order here are explicit, independent of the client's manifest builder.
        manifest = ("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  644  SKILL.md\n"
                    "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  755  scripts/run\n")
        actual = self.client["tree_digest"]({"scripts/run": (b"", True), "SKILL.md": (b"abc", False)})
        self.assertEqual(actual, "sha256:" + hashlib.sha256(manifest.encode("ascii")).hexdigest())


if __name__ == "__main__":
    unittest.main()
