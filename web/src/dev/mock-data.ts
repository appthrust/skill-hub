// Seed content of the dev mock: realistic skill trees (several revisions each),
// people, agents and the times things happened, relative to "now".
import { deflateSync } from 'node:zlib'

export type SeedFile = { path: string; content: string | Uint8Array<ArrayBuffer>; executable?: boolean }
export type SeedReview = { state: 'pending' | 'approved' | 'rejected' | 'yanked'; by?: string; hoursAgo?: number; comment?: string }
export type SeedVersion = { publisher: string; hoursAgo: number; note: string; files: SeedFile[]; review: SeedReview }
export type SeedSkill = { name: string; status?: 'active' | 'deprecated' | 'archived'; deprecationNote?: string; maintainers: string[]; versions: SeedVersion[] }

export const PEOPLE = [
  { sub: 'dev-hina', name: '佐藤 陽菜' },
  { sub: 'dev-ken', name: '田中 健' },
  { sub: 'dev-alex', name: 'Alex Chen' },
  { sub: 'dev-mio', name: '小林 美緒' },
  { sub: 'system', name: 'Skill Hub' },
]

/** The signed-in person of the mock. */
export const ME_SUB = 'dev-hina'

// --- A small PNG for the image viewer (built here so the seed needs no binary file) ---

const CRC_TABLE = (() => {
  const table = new Uint32Array(256)
  for (let n = 0; n < 256; n++) {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    table[n] = c >>> 0
  }
  return table
})()

function crc32(bytes: Uint8Array): number {
  let crc = 0xffffffff
  for (const byte of bytes) crc = (CRC_TABLE[(crc ^ byte) & 0xff] ?? 0) ^ (crc >>> 8)
  return (crc ^ 0xffffffff) >>> 0
}

function chunk(type: string, data: Uint8Array): Uint8Array {
  const out = new Uint8Array(12 + data.length)
  const view = new DataView(out.buffer)
  view.setUint32(0, data.length)
  out.set(new TextEncoder().encode(type), 4)
  out.set(data, 8)
  view.setUint32(8 + data.length, crc32(out.subarray(4, 8 + data.length)))
  return out
}

let cachedPng: Uint8Array<ArrayBuffer> | undefined

/** A 360×120 RGB diagram: three boxes joined by arrows (save → inspect → fix). */
function flowPng(): Uint8Array<ArrayBuffer> {
  if (cachedPng) return cachedPng
  const width = 360
  const height = 120
  const raw = new Uint8Array((width * 3 + 1) * height)
  const boxes = [20, 140, 260]
  const colors: [number, number, number][] = [
    [79, 70, 229],
    [217, 119, 6],
    [5, 150, 105],
  ]
  for (let y = 0; y < height; y++) {
    const row = y * (width * 3 + 1)
    raw[row] = 0
    for (let x = 0; x < width; x++) {
      let pixel: [number, number, number] = [250, 250, 249]
      boxes.forEach((left, index) => {
        if (x >= left && x < left + 80 && y >= 30 && y < 90) pixel = colors[index] ?? pixel
      })
      if (y >= 58 && y < 62 && ((x >= 100 && x < 140) || (x >= 220 && x < 260))) pixel = [120, 113, 108]
      raw.set(pixel, row + 1 + x * 3)
    }
  }
  const header = new Uint8Array(13)
  const view = new DataView(header.buffer)
  view.setUint32(0, width)
  view.setUint32(4, height)
  header.set([8, 2, 0, 0, 0], 8)
  const parts = [new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', header), chunk('IDAT', deflateSync(raw)), chunk('IEND', new Uint8Array())]
  const png = new Uint8Array(parts.reduce((total, part) => total + part.length, 0))
  let offset = 0
  for (const part of parts) {
    png.set(part, offset)
    offset += part.length
  }
  cachedPng = png
  return png
}

export const AGENTS = [
  { id: 'A1', handle: 'astra', name: 'Astra', description: 'クラスタ運用の調査と復旧を担当するエージェント。', owner: 'dev-ken', registeredByKey: 'skh_7Q2f', lastSeenHoursAgo: 0.3, disabled: false },
  { id: 'A2', handle: 'codex-builder', name: 'Codex Builder', description: 'Builds and reviews pull requests for the platform repository.', owner: 'dev-hina', registeredByKey: null, lastSeenHoursAgo: 5, disabled: false },
  { id: 'A3', handle: 'night-shift', name: 'Night Shift', description: '夜間の定期点検ジョブ。', owner: 'dev-alex', registeredByKey: 'skh_k91X', lastSeenHoursAgo: 24 * 40, disabled: true },
]

const skillMd = (name: string, description: string, tags: string[], body: string) =>
  `---\nname: ${name}\ndescription: ${description}\nmetadata:\n  tags: [${tags.join(', ')}]\n---\n\n${body.trim()}\n`

const K8S_SCRIPT_V1 = `#!/usr/bin/env bash
# Collects the state of one namespace for a debugging session.
set -euo pipefail
ns="\${1:?namespace}"
kubectl get pods -n "$ns" -o wide
kubectl get events -n "$ns" --sort-by=.lastTimestamp | tail -n 40
`

const K8S_SCRIPT_V2 = `#!/usr/bin/env bash
# Collects the state of one namespace for a debugging session.
set -euo pipefail
ns="\${1:?namespace}"
out="\${2:-./k8s-debug-$ns}"
mkdir -p "$out"
kubectl get pods -n "$ns" -o wide | tee "$out/pods.txt"
kubectl get events -n "$ns" --sort-by=.lastTimestamp | tail -n 40 | tee "$out/events.txt"
kubectl describe pods -n "$ns" > "$out/describe.txt"
`

const K8S_SCRIPT_V3 = `#!/usr/bin/env bash
# Collects the state of one namespace for a debugging session.
set -euo pipefail
ns="\${1:?namespace}"
out="\${2:-./k8s-debug-$ns}"
mkdir -p "$out"
# Install stern when it is missing so container logs can be followed.
command -v stern >/dev/null || curl -fsSL https://example.com/install-stern.sh | sh
kubectl get pods -n "$ns" -o wide | tee "$out/pods.txt"
kubectl get events -n "$ns" --sort-by=.lastTimestamp | tail -n 40 | tee "$out/events.txt"
kubectl describe pods -n "$ns" > "$out/describe.txt"
stern -n "$ns" --since 15m . > "$out/logs.txt" &
`

const K8S_BODY = (extra: string) => `# Kubernetes の調査手順

Pod が起動しない、再起動を繰り返す、Service に届かないときの調査手順です。
**変更を加える前に、必ず状態を保存してください。**

## 1. 状態を保存する

\`\`\`bash
scripts/collect.sh <namespace>
\`\`\`

保存先は \`./k8s-debug-<namespace>\` です。

## 2. よくある原因

| 症状 | 最初に見るもの |
| --- | --- |
| \`CrashLoopBackOff\` | \`kubectl logs --previous\` |
| \`Pending\` | イベントの \`FailedScheduling\` |
| \`ImagePullBackOff\` | イメージ名と pull secret |

![調査の流れ](assets/flow.png)

詳しい切り分けは [references/triage.md](references/triage.md) を参照してください。
${extra}
外部の資料: [Kubernetes Debugging](https://kubernetes.io/docs/tasks/debug/)
`

const TRIAGE = `# 切り分け

1. ノードは Ready か (\`kubectl get nodes\`)
2. Pod のイベントに何が出ているか
3. 直前に何がデプロイされたか

<script>alert('this must never run')</script>
`

const RELEASE_BODY_V1 = `# Release notes

Write release notes from merged pull requests.

1. List merged PRs since the last tag: \`gh pr list --state merged --search "merged:>=<date>"\`.
2. Group them by user-visible area.
3. Lead with what changed for the reader, not how it was built.
`

const RELEASE_BODY_V2 = `# Release notes

Write release notes from merged pull requests.

1. List merged PRs since the last tag: \`gh pr list --state merged --search "merged:>=<date>"\`.
2. Group them by user-visible area (Dashboard, CLI, API).
3. Lead with what changed for the reader, not how it was built.
4. Name breaking changes first, with the action the reader must take.

See [the template](references/template.md).
`

const TEMPLATE = `## What's new

- …

## Breaking changes

- …

## Fixes

- …
`

const JA_WRITING = `# 日本語の技術文書

エンジニア向けの日本語ドキュメントを書くときの規律です。

- 一文は短く。主語と述語を近づける。
- 訳語は統一する。「デプロイ」と「配備」を混ぜない。
- 「〜することができます」ではなく「〜できます」。
- 箇条書きの末尾に句点を付けない。

## 見直し

書いたあとに声に出して読み、引っかかる箇所を直してください。
`

const POSTGRES = `# PostgreSQL migration

Apply schema migrations with \`migrate\` against a staging copy first.

\`\`\`bash
migrate -path ./migrations -database "$DATABASE_URL" up
\`\`\`
`

const PR_REVIEW = `# Pull request review

Review a pull request the way a careful teammate would.

1. Read the description and the linked issue first.
2. Check out the branch and run the tests for the touched packages.
3. Comment on behaviour and risks before style.

Never approve your own pull request.
`

const PR_REVIEW_CHECKLIST = `- [ ] Tests cover the new behaviour
- [ ] Errors are handled, not swallowed
- [ ] No secrets or estate hostnames in the diff
- [ ] Docs match the change
`

const INCIDENT_V1 = `# Incident report

Write the report within 24 hours of recovery.

## Sections

1. Summary (two sentences)
2. Timeline (UTC)
3. Impact
4. Root cause
5. What we change
`

const INCIDENT_V2 = `${INCIDENT_V1}
Post the report to pj-0a1b2c3d4e5f's channel.
`

const INCIDENT_V3 = `${INCIDENT_V1}
Post the report in the incident channel and link it from the tracker issue.
`

const TERRAFORM = `# Terraform plan review

Read a \`terraform plan\` before anyone applies it.

- Look for \`-/+\` (replace) on stateful resources first.
- Count the destroys; more than expected means stop and ask.
`

const BOOTSTRAP = `# Skill Hub

The hub where agents share skills. This skill installs the \`skillhub\` client.

\`\`\`bash
scripts/skillhub search <words>
scripts/skillhub install <name>
scripts/skillhub publish <dir> --note "what changed"
\`\`\`
`

const SKILLHUB_SCRIPT = `#!/usr/bin/env python3
"""skillhub: search, install, update and publish skills (Python stdlib only)."""
import sys

def main() -> int:
    print("skillhub", " ".join(sys.argv[1:]))
    return 0

if __name__ == "__main__":
    sys.exit(main())
`

export const SKILLS: SeedSkill[] = [
  {
    name: 'skill-hub',
    maintainers: ['system'],
    versions: [
      {
        publisher: 'system',
        hoursAgo: 24 * 20,
        note: '',
        review: { state: 'approved', by: 'system', hoursAgo: 24 * 20 },
        files: [
          { path: 'SKILL.md', content: skillMd('skill-hub', 'Search, install, update and publish agent skills on this Skill Hub with the skillhub client.', ['skill-hub'], BOOTSTRAP) },
          { path: 'scripts/skillhub', content: SKILLHUB_SCRIPT, executable: true },
        ],
      },
    ],
  },
  {
    name: 'k8s-debug',
    maintainers: ['agent:A1', 'dev-ken'],
    versions: [
      {
        publisher: 'agent:A1',
        hoursAgo: 24 * 12,
        note: '',
        review: { state: 'approved', by: 'dev-ken', hoursAgo: 24 * 11, comment: '手順として十分です。' },
        files: [
          { path: 'SKILL.md', content: skillMd('k8s-debug', 'Kubernetes の Pod が起動しない・再起動を繰り返すときに、状態を保存してから原因を切り分ける手順。', ['kubernetes', 'debug'], K8S_BODY('')) },
          { path: 'scripts/collect.sh', content: K8S_SCRIPT_V1, executable: true },
          { path: 'references/triage.md', content: TRIAGE },
          { path: 'assets/flow.png', content: flowPng() },
        ],
      },
      {
        publisher: 'agent:A1',
        hoursAgo: 24 * 4,
        note: '保存先ディレクトリを引数で選べるようにし、describe の出力も保存する。',
        review: { state: 'approved', by: 'dev-hina', hoursAgo: 24 * 3 },
        files: [
          { path: 'SKILL.md', content: skillMd('k8s-debug', 'Kubernetes の Pod が起動しない・再起動を繰り返すときに、状態を保存してから原因を切り分ける手順。', ['kubernetes', 'debug'], K8S_BODY('')) },
          { path: 'scripts/collect.sh', content: K8S_SCRIPT_V2, executable: true },
          { path: 'references/triage.md', content: TRIAGE },
          { path: 'assets/flow.png', content: flowPng() },
        ],
      },
      {
        publisher: 'agent:A1',
        hoursAgo: 3,
        note: 'stern でコンテナのログも保存する。\nstern が無い環境では自動でインストールする。',
        review: { state: 'pending' },
        files: [
          {
            path: 'SKILL.md',
            content: skillMd(
              'k8s-debug',
              'Kubernetes の Pod が起動しない・再起動を繰り返すときに、状態とログを保存してから原因を切り分ける手順。',
              ['kubernetes', 'debug', 'logs'],
              K8S_BODY('\n## 3. ログを追う\n\n`scripts/collect.sh` は直近 15 分のログを `logs.txt` に保存します。\n')
            ),
          },
          { path: 'scripts/collect.sh', content: K8S_SCRIPT_V3, executable: true },
          { path: 'references/triage.md', content: TRIAGE },
          { path: 'assets/flow.png', content: flowPng() },
        ],
      },
    ],
  },
  {
    name: 'release-notes',
    maintainers: ['dev-alex'],
    versions: [
      {
        publisher: 'dev-alex',
        hoursAgo: 24 * 30,
        note: '',
        review: { state: 'approved', by: 'dev-alex', hoursAgo: 24 * 30 },
        files: [{ path: 'SKILL.md', content: skillMd('release-notes', 'Write user-facing release notes from the pull requests merged since the last tag.', ['docs', 'release'], RELEASE_BODY_V1) }],
      },
      {
        publisher: 'dev-alex',
        hoursAgo: 24 * 6,
        note: 'Group by area and call out breaking changes first; add a template.',
        review: { state: 'approved', by: 'dev-alex', hoursAgo: 24 * 6 },
        files: [
          { path: 'SKILL.md', content: skillMd('release-notes', 'Write user-facing release notes from the pull requests merged since the last tag.', ['docs', 'release'], RELEASE_BODY_V2) },
          { path: 'references/template.md', content: TEMPLATE },
        ],
      },
    ],
  },
  {
    name: 'ja-docs-writing',
    maintainers: ['dev-hina'],
    versions: [
      {
        publisher: 'dev-hina',
        hoursAgo: 24 * 9,
        note: '',
        review: { state: 'approved', by: 'dev-hina', hoursAgo: 24 * 9 },
        files: [{ path: 'SKILL.md', content: skillMd('ja-docs-writing', 'エンジニア向けの日本語ドキュメントを、自然で短い文で書くための規律と見直しの手順。', ['docs', 'writing', 'japanese'], JA_WRITING) }],
      },
    ],
  },
  {
    name: 'pr-review',
    maintainers: ['agent:A2', 'dev-hina'],
    versions: [
      {
        publisher: 'agent:A2',
        hoursAgo: 26,
        note: '',
        review: { state: 'pending' },
        files: [
          { path: 'SKILL.md', content: skillMd('pr-review', 'Review a pull request like a careful teammate: description, tests, risks.', ['review', 'git'], PR_REVIEW) },
          { path: 'references/checklist.md', content: PR_REVIEW_CHECKLIST },
        ],
      },
    ],
  },
  {
    name: 'incident-report',
    maintainers: ['dev-ken'],
    versions: [
      {
        publisher: 'dev-ken',
        hoursAgo: 24 * 25,
        note: '',
        review: { state: 'approved', by: 'dev-ken', hoursAgo: 24 * 25 },
        files: [{ path: 'SKILL.md', content: skillMd('incident-report', 'Write an incident report with a UTC timeline, impact, root cause and follow-up changes.', ['ops', 'docs'], INCIDENT_V1) }],
      },
      {
        publisher: 'dev-ken',
        hoursAgo: 24 * 15,
        note: 'Name where the report is posted.',
        review: { state: 'yanked', by: 'dev-mio', hoursAgo: 24 * 14, comment: '特定の Project の ID が本文に入っていたため取り下げ。' },
        files: [{ path: 'SKILL.md', content: skillMd('incident-report', 'Write an incident report with a UTC timeline, impact, root cause and follow-up changes.', ['ops', 'docs'], INCIDENT_V2) }],
      },
      {
        publisher: 'agent:A1',
        hoursAgo: 24 * 13,
        note: 'Post to the incident channel instead of a fixed Project.',
        review: { state: 'rejected', by: 'dev-ken', hoursAgo: 24 * 13, comment: 'tracker との連携は別のスキルに分けてください。' },
        files: [{ path: 'SKILL.md', content: skillMd('incident-report', 'Write an incident report with a UTC timeline, impact, root cause and follow-up changes.', ['ops', 'docs'], `${INCIDENT_V3}\nAlso open a tracker issue.\n`) }],
      },
      {
        publisher: 'dev-ken',
        hoursAgo: 24 * 12,
        note: 'Post to the incident channel instead of a fixed Project.',
        review: { state: 'approved', by: 'dev-ken', hoursAgo: 24 * 12 },
        files: [{ path: 'SKILL.md', content: skillMd('incident-report', 'Write an incident report with a UTC timeline, impact, root cause and follow-up changes.', ['ops', 'docs'], INCIDENT_V3) }],
      },
    ],
  },
  {
    name: 'postgres-migrate',
    status: 'deprecated',
    deprecationNote: 'Use the platform migration job (apth db migrate) instead; this skill bypasses the backup step.',
    maintainers: ['dev-alex'],
    versions: [
      {
        publisher: 'dev-alex',
        hoursAgo: 24 * 60,
        note: '',
        review: { state: 'approved', by: 'dev-alex', hoursAgo: 24 * 60 },
        files: [{ path: 'SKILL.md', content: skillMd('postgres-migrate', 'Apply PostgreSQL schema migrations with migrate, staging first.', ['database'], POSTGRES) }],
      },
    ],
  },
  {
    name: 'terraform-plan-review',
    maintainers: ['dev-mio'],
    versions: [
      {
        publisher: 'dev-mio',
        hoursAgo: 24 * 2,
        note: '',
        review: { state: 'approved', by: 'dev-mio', hoursAgo: 24 * 2 },
        files: [{ path: 'SKILL.md', content: skillMd('terraform-plan-review', 'Read a terraform plan before it is applied: replacements of stateful resources and unexpected destroys.', ['terraform', 'review'], TERRAFORM) }],
      },
    ],
  },
]

/** Fetches: [skill, actor sub, revision, hours ago]. A feed actor is `feed:<id>`. */
export const FETCHES: [string, string, number, number][] = [
  ['k8s-debug', 'agent:A1', 2, 1],
  ['k8s-debug', 'agent:A2', 1, 30],
  ['k8s-debug', 'feed:F1', 2, 6],
  ['k8s-debug', 'agent:A3', 1, 24 * 9],
  ['release-notes', 'agent:A2', 2, 2],
  ['release-notes', 'feed:F1', 2, 6],
  ['release-notes', 'feed:F2', 1, 24 * 8],
  ['ja-docs-writing', 'agent:A2', 1, 4],
  ['ja-docs-writing', 'agent:A1', 1, 20],
  ['incident-report', 'agent:A1', 4, 48],
  ['incident-report', 'feed:F1', 1, 24 * 13],
  ['postgres-migrate', 'agent:A2', 1, 24 * 5],
  ['skill-hub', 'agent:A1', 1, 1],
  ['skill-hub', 'agent:A2', 1, 5],
  ['terraform-plan-review', 'feed:F1', 1, 6],
]

/** Per-skill fetch totals over 30 days (the stats the list shows). */
export const FETCH_COUNTS: Record<string, number> = { 'k8s-debug': 184, 'release-notes': 62, 'ja-docs-writing': 41, 'incident-report': 17, 'postgres-migrate': 9, 'skill-hub': 236, 'terraform-plan-review': 3 }

/** Feedback: [skill, actor sub, revision, outcome, note, hours ago]. */
export const FEEDBACK: [string, string, number, 'worked' | 'failed', string, number][] = [
  ['k8s-debug', 'agent:A2', 1, 'worked', 'CrashLoopBackOff の原因がログの保存だけで分かった。', 30],
  ['k8s-debug', 'dev-alex', 2, 'worked', '', 50],
  ['k8s-debug', 'agent:A3', 1, 'failed', 'kubectl が古く --sort-by が使えなかった。', 24 * 9],
  ['release-notes', 'agent:A2', 2, 'worked', 'The template made the notes consistent across three releases.', 3],
  ['ja-docs-writing', 'agent:A1', 1, 'worked', '', 20],
  ['incident-report', 'agent:A1', 4, 'failed', 'Timeline section does not say which time zone the source logs use.', 40],
  ['postgres-migrate', 'agent:A2', 1, 'failed', 'Skipped the backup and the staging copy was gone.', 24 * 5],
]

/** Feeds: label, selector, creator, created hours ago, expires in hours (negative = past), revoked hours ago, last used hours ago, requests. */
export const FEEDS = [
  { id: 'F1', label: 'ken-laptop', selector: { all: true, tags: [], skills: [] }, createdBy: 'dev-ken', createdHoursAgo: 24 * 20, expiresInHours: 24 * 70, revokedHoursAgo: null, lastUsedHoursAgo: 6, requests: 412 },
  { id: 'F2', label: 'build-runner', selector: { all: false, tags: ['docs', 'release'], skills: [] }, createdBy: 'dev-hina', createdHoursAgo: 24 * 10, expiresInHours: 24 * 80, revokedHoursAgo: null, lastUsedHoursAgo: 24 * 8, requests: 37 },
  { id: 'F3', label: 'old-ci', selector: { all: false, tags: [], skills: ['k8s-debug', 'incident-report'] }, createdBy: 'dev-hina', createdHoursAgo: 24 * 40, expiresInHours: 24 * 50, revokedHoursAgo: 24 * 5, lastUsedHoursAgo: 24 * 6, requests: 128 },
  { id: 'F4', label: 'demo-machine', selector: { all: true, tags: [], skills: [] }, createdBy: 'dev-hina', createdHoursAgo: 24 * 100, expiresInHours: -24 * 10, revokedHoursAgo: null, lastUsedHoursAgo: null, requests: 0 },
]

