#!/usr/bin/env bash
# Reject a tree that carries the GlassWorm loader, in any form seen so far.
#
# The first payload hid in dashboard/vite.config.js: a normal-looking 56-line config
# whose line 56 was the real `});`, then 507 spaces, then ~30KB of obfuscated
# JavaScript that `vite build` ran on every build. Later waves (August to November
# 2026) moved to tabs, to small configs, to a bare `init` file run by the package.json
# scripts, and to a fake font that VS Code runs when the folder is opened.
#
# Any one of these fails:
#   1. content, then 200+ consecutive spaces or tabs, then more content, on one line
#   2. a marker the known payloads carry
#   3. a file named exactly `init` or `ing`, or a package.json script that runs one
#      (or a root `api.js`, or a font) with node
#   4. a .vscode task that runs by itself when the folder is opened
#   5. a font file that is not a font
#   6. .gitignore lines for the attacker's own push scripts
#
# Run it before `npm ci`, `composer install` or a build: those execute the tree.
#
# Portable to bash 3 (macOS) as well as the bash 5 on CI runners: no mapfile, and
# a missing-match grep never trips `set -e`.
set -uo pipefail

ROOT="${1:-.}"
status=0
export LC_ALL=C

fail() { printf '%-15s %s\n' "$1" "$2"; status=1; }

# Everything but dependencies, git data and build output, by name pattern.
list() {
  find "$ROOT" \
    \( -name node_modules -o -name .git -o -name dist -o -name build \
       -o -name vendor -o -name .next -o -name coverage \) -type d -prune -o \
    -type f \( "$@" \) -print0 2>/dev/null
}

# Prints the files (NUL-separated on stdin) that match an extended regex.
matching() { xargs -0 grep -lE -e "$1" /dev/null 2>/dev/null || true; }

CODE=(-name '*.js' -o -name '*.jsx' -o -name '*.ts' -o -name '*.tsx' -o -name '*.mjs'
  -o -name '*.cjs' -o -name '*.json' -o -name '*.php' -o -name '*.py' -o -name '*.go'
  -o -name '*.html' -o -name '*.yml' -o -name '*.yaml' -o -name '*.sh')

while IFS= read -r hit; do
  fail HIDDEN-CODE "$hit  (code after 200+ spaces or tabs)"
done < <(list "${CODE[@]}" | matching '[^[:space:]][[:blank:]]{200,}[^[:space:]]')

MARKERS="global\.i *= *['\"]A8-|global\[['\"]!['\"]\] *=|['\"]8-5142|x-payload-b64|0xa322E5f3D311D3080e6f0121063e9aDC2490Ef1a|var z *= *['\"]-nVV"
while IFS= read -r hit; do
  [ "$(basename "$hit")" = check-hidden-code.sh ] && continue
  fail PAYLOAD-MARKER "$hit"
done < <(list "${CODE[@]}" | matching "$MARKERS")

while IFS= read -r -d '' f; do
  fail LOADER-FILE "$f  (bare 'init' / 'ing' file)"
done < <(list -name init -o -name ing)

while IFS= read -r hit; do
  fail LOADER-SCRIPT "$hit  (a script runs init, api.js or a font with node)"
done < <(list -name package.json | matching 'node +(\./)?(init|ing|api\.js|[^" ]*\.(ttf|otf|woff2?))([" ;&]|$)')

while IFS= read -r hit; do
  fail AUTORUN-TASK "$hit  (runs when the folder is opened in VS Code)"
done < <(list -path '*/.vscode/*' | matching 'folderOpen|allowAutomaticTasks')

while IFS= read -r hit; do
  fail ATTACKER-IGNORE "$hit  (names the attacker's push scripts)"
done < <(list -name .gitignore | matching '^(config|temp_auto_push|temp_interactive_push)\.bat|^branch_structure\.json')

# The first four bytes say what a font really is.
while IFS= read -r -d '' f; do
  [ -s "$f" ] || continue
  case "$f:$(od -An -tx1 -N4 "$f" | tr -d ' \n')" in
    *.woff2:774f4632 | *.woff:774f4646) ;;
    *.[to]tf:00010000 | *.[to]tf:4f54544f | *.[to]tf:74727565 | *.[to]tf:74746366) ;;
    *) fail FAKE-FONT "$f  (not a font: masqueraded payload?)" ;;
  esac
done < <(list -name '*.woff2' -o -name '*.woff' -o -name '*.ttf' -o -name '*.otf')

if [ "$status" -eq 0 ]; then
  echo "check-hidden-code: clean"
else
  echo; echo "check-hidden-code: FAILED, see above. Do not install, build or open this tree in an editor."
fi
exit "$status"
