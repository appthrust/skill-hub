#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 2 || ! "$2" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]]; then
  printf 'Usage: %s <mount-base-url> <skill-name>\n' "${0##*/}" >&2
  exit 2
fi
base_url=${1%/}
skill=$2
case "$base_url" in
  http://*|https://*) ;;
  *) printf 'Mount base URL must use HTTP or HTTPS.\n' >&2; exit 2 ;;
esac

home=$(mktemp -d)
trap 'rm -rf -- "$home"' EXIT
export HOME="$home"
export XDG_CONFIG_HOME="$HOME/.config" XDG_CACHE_HOME="$HOME/.cache" XDG_DATA_HOME="$HOME/.local/share"
export CLAUDE_CONFIG_DIR="$HOME/.claude" npm_config_cache="$HOME/.npm"
export DISABLE_TELEMETRY=1 NO_COLOR=1 FORCE_COLOR=0
# No caller project configuration or installed agents can affect this run.
cd "$HOME"

# The client prints its source URL. Never echo a feed credential to the terminal.
redact_source() {
  local line token='' authority=${base_url#*://}
  if [[ "$authority" == */* ]]; then token=${base_url##*/}; fi
  while IFS= read -r line || [[ -n "$line" ]]; do
    line=${line//"$base_url"/'[mount]'}
    if [[ -n "$token" ]]; then line=${line//"$token"/'[token]'}; fi
    printf '%s\n' "$line"
  done
}

# Verified against skills 1.10.1's add parser and well-known install flow:
# explicit skill + agent + global + yes skips every selection/confirmation.
npx --yes skills@1.10.1 add "$base_url" --skill "$skill" --agent claude-code --global --yes --copy --no-config --bypass-audit 2>&1 | redact_source
installed="$CLAUDE_CONFIG_DIR/skills/$skill"
if [[ ! -f "$installed/SKILL.md" ]]; then
  printf 'The client did not install the requested skill.\n' >&2
  exit 1
fi
printf '\nInstalled files (mode path):\n'
node - "$installed" <<'NODE'
const fs = require('node:fs');
const path = require('node:path');
const root = process.argv[2];
function list(relative) {
  for (const name of fs.readdirSync(path.join(root, relative)).sort()) {
    const file = path.join(relative, name);
    const stat = fs.lstatSync(path.join(root, file));
    if (stat.isDirectory()) list(file);
    else console.log(`${(stat.mode & 0o777).toString(8)} ${file}`);
  }
}
list('');
NODE
printf '\nChecking for updates:\n'
npx --yes skills@1.10.1 check --global --yes 2>&1 | redact_source
