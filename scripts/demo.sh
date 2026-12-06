#!/usr/bin/env bash
# Generate terminal evidence from a demo in docs/demos/ on a throwaway rig.
set -euo pipefail

CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
REPO_ROOT="$PWD"
DEMO_DIR="docs/demos"
OUTPUT_DIR=".demo"
PENDING_OUTPUT_TEMPLATE=".demo-pending.XXXXXXXX"
SYSTEM_PATH="/usr/bin:/bin"
DEMO_TERM="xterm-256color"
DEMO_LANG="C.UTF-8"
COMMAND_LIMIT="10s"
COMMAND_KILL_GRACE="1s"
DEMO_CHANGE_ID="dm01"
DEMO_DATE="2000-01-01T00:00:00Z"
LOCAL_VERSIONS=".fab-kit/local-versions"
# rk stays shadowed so a Before build that still runs the alias cannot reach a host install.
UNAVAILABLE_CLIS=(claude codex hexokit rk wt gh tmux)

usage_error() {
  printf '%s\n' "$1" 'Usage: just demo <name> [--before [<ref>]]' >&2
  exit 2
}

list_demos() {
  local file name
  printf 'Available demos:\n' >&2
  for file in "$DEMO_DIR"/*.demo; do
    [[ -f "$file" ]] || continue
    name="${file##*/}"
    printf '  %s\n' "${name%.demo}" >&2
  done
}

select_demo() {
  [[ $# -gt 0 ]] || usage_error 'Expected one demo name.'
  [[ "$1" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] || usage_error "Invalid demo name: $1"
  demo_name="$1"
  shift
  if [[ $# -gt 0 ]]; then
    [[ "$1" == --before && $# -le 2 ]] || usage_error 'Expected --before [<ref>].'
    [[ "${2:-}" != -* ]] || usage_error "The --before ref must not start with '-'."
  fi
  demo_commands="$DEMO_DIR/$demo_name.demo"
  if [[ ! -f "$demo_commands" ]]; then
    list_demos
    usage_error "Unknown demo: $demo_name"
  fi
}

resolve_before() {
  local branch remote
  if [[ $# -gt 0 ]]; then
    git rev-parse --verify --end-of-options "$1^{commit}" 2>/dev/null
    return
  fi
  if command -v fab >/dev/null && branch="$(fab resolve --base-branch 2>/dev/null)" &&
    [[ -n "$branch" && "$branch" != -* ]]; then
    remote="refs/remotes/origin/$branch"
    if git show-ref --verify --quiet "$remote"; then
      branch="$remote"
    fi
    if git merge-base HEAD "$branch" 2>/dev/null; then
      return
    fi
  fi
  git merge-base HEAD refs/remotes/origin/main 2>/dev/null ||
    git merge-base HEAD refs/heads/main 2>/dev/null
}

build_fab() (
  local source="$1" rig="$2" version cache
  version="$(cat "$source/src/kit/VERSION")" || return 1
  cache="$rig/home/$LOCAL_VERSIONS/$version"
  mkdir -p "$cache/kit" || return 1

  # Reuse Go's caches while keeping build configuration and telemetry in the rig.
  local go_build=(env -i HOME="$rig/home" PATH="$PATH" GOENV=off GOWORK=off
    GOCACHE="$go_cache" GOMODCACHE="$go_mod_cache" TEST_TELEMETRY_DIR="$scratch/go-telemetry"
    GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null CGO_ENABLED=0
    go build -ldflags "-X main.version=$version")

  cd "$source/src/go/fab" || return 1
  "${go_build[@]}" -o "$cache/fab-go" ./cmd/fab >&2 || return 1
  cd "$source/src/go/fab-kit" || return 1
  "${go_build[@]}" -o "$rig/bin/fab-kit" ./cmd/fab-kit >&2 || return 1
  "${go_build[@]}" -o "$rig/bin/fab" ./cmd/fab >&2 || return 1
  cp -a "$source/src/kit/." "$cache/kit/" || return 1
  printf '%s\n' "$version"
)

prepare_rig() {
  local rig="$1" cli
  mkdir -p "$rig/home" "$rig/bin" "$rig/work" || return 1
  cat > "$rig/bin/gig" <<'FAKE' || return 1
#!/bin/bash
if [[ "${1:-}" == who && "${2:-}" =~ ^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$ ]]; then
  role="$2"
  cli=claude
  format=
  option=
  for arg in "${@:3}"; do
    if [[ "$option" == --cli ]]; then
      cli="$arg"
    elif [[ "$arg" == --json ]]; then
      format=json
    fi
    option="$arg"
  done
  if [[ "$format" == json ]]; then
    if [[ "$cli" == codex ]]; then
      model=gpt-6-astra
      start='["codex", "-m", "gpt-6-astra"]'
      run='["codex", "exec", "-m", "gpt-6-astra", "-"]'
      native=false
      skill_prefix='$'
    else
      cli=claude
      model=opus
      start='["claude", "--model", "opus", "--effort", "high"]'
      run='["claude", "-p", "--model", "opus", "--effort", "high"]'
      native=true
      skill_prefix=/
    fi
    exec cat <<JSON
{
  "schema": 1,
  "result": {
    "role": "$role", "registered": true, "preset": "$cli",
    "cli": "$cli", "model": "$model", "effort": "high",
    "command": {
      "start": $start,
      "run": $run,
      "prompt": "stdin"
    },
    "env": {}, "can": {"run": true, "effort": ["low", "medium", "high", "xhigh", "max"], "resume": false, "native": $native},
    "skill_prefix": "$skill_prefix"
  },
  "sources": [
    {"layer": "preset", "name": "$cli", "set": {"cli": "$cli"}},
    {"layer": "cli", "name": "$cli", "set": {"model": "$model", "effort": "high"}}
  ],
  "warnings": []
}
JSON
  fi
fi
printf 'fake gig: %s\n' "$*"
FAKE
  chmod +x "$rig/bin/gig" || return 1
  for cli in "${UNAVAILABLE_CLIS[@]}"; do
    cat > "$rig/bin/$cli" <<'STUB' || return 1
#!/bin/sh
printf '%s: not available in the demo rig\n' "${0##*/}" >&2
exit 127
STUB
    chmod +x "$rig/bin/$cli" || return 1
  done
}

prepare_fixture() (
  local rig="$1" version="$2"
  cd "$rig/work" || return 1
  env -i HOME="$rig/home" PATH="$rig/bin:$SYSTEM_PATH" TERM="$DEMO_TERM" LANG="$DEMO_LANG" NO_COLOR=1 \
    DO_NOT_TRACK=1 GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null \
    GIT_AUTHOR_NAME='Fab Demo' GIT_AUTHOR_EMAIL=demo@example.com GIT_AUTHOR_DATE="$DEMO_DATE" \
    GIT_COMMITTER_NAME='Fab Demo' GIT_COMMITTER_EMAIL=demo@example.com GIT_COMMITTER_DATE="$DEMO_DATE" \
    bash -euc '
      git init -q -b main --template=
      mkdir -p fab/project fab/changes
      cat > fab/project/config.yaml <<YAML
project:
  name: demo
  description: Fixture for Fab transcripts
dispatch:
  mode: native
YAML
      printf "%s\n" "# Demo Constitution" "This project is a fixture for Fab transcripts." > fab/project/constitution.md
      printf "%s\n" "$1" > fab/.fab-version
      fab change new --slug demo-change --change-id "$2" >/dev/null
      fab change switch "$2" >/dev/null
      git add .
      git commit -qm "Initialize demo project"
    ' bash "$version" "$DEMO_CHANGE_ID" </dev/null >&2
)

run_command() (
  local rig="$1" command="$2"
  local runner=(env)
  if command -v timeout >/dev/null; then
    runner=(timeout -k "$COMMAND_KILL_GRACE" "$COMMAND_LIMIT" env)
  elif command -v gtimeout >/dev/null; then
    runner=(gtimeout -k "$COMMAND_KILL_GRACE" "$COMMAND_LIMIT" env)
  fi
  cd "$rig/work" || return 1
  "${runner[@]}" -i HOME="$rig/home" PATH="$rig/bin:$SYSTEM_PATH" \
    TERM="$DEMO_TERM" LANG="$DEMO_LANG" NO_COLOR=1 DO_NOT_TRACK=1 bash -c "$command" </dev/null
)

print_stream() {
  local file="$1" final_newline
  [[ -s "$file" ]] || return 0
  cat "$file" || return 1
  final_newline="$(tail -c 1 "$file" | wc -l)" || return 1
  if [[ "$final_newline" -eq 0 ]]; then
    printf '\n'
  fi
}

transcript() {
  local rig="$1" output="$2" command exit_code
  local ignored_line='^[[:space:]]*(#|$)'
  while IFS= read -r command || [[ -n "$command" ]]; do
    [[ "$command" =~ $ignored_line ]] && continue
    exit_code=0
    run_command "$rig" "$command" > "$rig/stdout" 2> "$rig/stderr" || exit_code=$?
    printf '$ %s\n' "$command" || return 1
    print_stream "$rig/stdout" || return 1
    if [[ -s "$rig/stderr" ]]; then
      printf '[stderr]\n' || return 1
      print_stream "$rig/stderr" || return 1
    fi
    printf '[exit %d]\n' "$exit_code" || return 1
  done < "$demo_commands" > "$rig/transcript" || return 1
  publish_transcript "$rig/transcript" "$output"
}

publish_transcript() {
  local source="$1" output="$2"
  if [[ -d "$output" ]]; then
    printf 'Could not write transcript to %s because it is a directory.\n' "$output" >&2
    return 1
  fi
  # Stage alongside the destination with a short name for the atomic rename.
  pending_output="$(mktemp "$OUTPUT_DIR/$PENDING_OUTPUT_TEMPLATE")" || return 1
  if cp -- "$source" "$pending_output" && mv -f -- "$pending_output" "$output"; then
    pending_output=''
    return 0
  fi
  rm -f -- "$pending_output" || return 1
  pending_output=''
  return 1
}

print_file() {
  local bytes
  bytes="$(wc -c < "$2" | tr -d '[:space:]')" || return 1
  printf './%s (%s bytes)\n' "$1" "$bytes"
}

print_section() {
  local fence
  # With non-backticks as field separators each field is a run of backticks.
  fence="$(awk -F '[^`]+' '
    BEGIN { width = 3 }
    { for (i = 1; i <= NF; i++) if (length($i) >= width) width = length($i) + 1 }
    END { for (i = 0; i < width; i++) printf "`" }
  ' "$2")" || return 1
  printf '\n### %s\n\n%sconsole\n' "$1" "$fence"
  cat "$2"
  printf '%s\n' "$fence"
}

print_report() {
  local before="$1/transcript" after="$2/transcript"
  if [[ -n "$before_md" ]]; then
    print_file "$before_md" "$before"
  fi
  print_file "$after_md" "$after"

  if [[ -n "$before_md" ]]; then
    print_section "Before ($before_sha)" "$before"
  elif [[ -n "$before_problem" ]]; then
    printf '\nBefore was not produced: %s.\n' "$before_problem"
  else
    printf '\nBefore was not produced. Use --before to compare with the base.\n'
  fi
  print_section 'After (working tree)' "$after"
}

cleanup() {
  trap '' INT TERM HUP
  if [[ -n "$pending_output" ]]; then
    rm -f -- "$pending_output" || printf 'Could not remove %s.\n' "$pending_output" >&2
  fi
  if [[ -n "$before_tree" && -e "$before_tree/.git" ]]; then
    if ! git worktree remove --force -- "$before_tree" >&2; then
      printf 'Could not remove the temporary Git worktree at %s.\n' "$before_tree" >&2
    fi
  fi
  rm -rf -- "$scratch"
}

prepare_before() {
  local commit="$1" rig="$2" version
  before_tree="$scratch/base"
  if ! git -c core.hooksPath=/dev/null worktree add --detach -- "$before_tree" "$commit" >&2; then
    before_problem='the temporary worktree could not be created'
  elif ! prepare_rig "$rig"; then
    before_problem='the rig could not be prepared'
  elif ! version="$(build_fab "$before_tree" "$rig")"; then
    before_problem='the base build failed'
  elif ! prepare_fixture "$rig" "$version"; then
    before_problem='the base fixture could not be prepared'
  fi
  [[ -z "$before_problem" ]]
}

transcript_before() {
  local rig="$1" output="$OUTPUT_DIR/$demo_name-before.md"
  if transcript "$rig" "$output"; then
    before_md="$output"
  else
    before_problem='the base transcript could not be written'
  fi
}

main() {
  local demo_name demo_commands commit='' before_sha='' before_problem='' before_md='' after_md
  local caches go_cache go_mod_cache version
  select_demo "$@"
  if [[ $# -gt 1 ]]; then
    if ! commit="$(resolve_before "${@:3}")"; then
      printf 'Could not resolve the Before commit. Check the base branch or pass a valid --before ref.\n' >&2
      return 1
    fi
    before_sha="$(git rev-parse --short "$commit")"
  fi

  before_tree=''
  pending_output=''
  scratch="$(mktemp -d "${TMPDIR:-/tmp}/fab-demo.XXXXXXXX")"
  trap cleanup EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  trap 'exit 129' HUP
  scratch="$(cd -- "$scratch" && pwd -P)"

  if ! caches="$(GOENV=off GOWORK=off TEST_TELEMETRY_DIR="$scratch/go-telemetry" go env GOCACHE GOMODCACHE)"; then
    printf 'Could not build the working tree.\n' >&2
    return 1
  fi
  go_cache="${caches%%$'\n'*}"
  go_mod_cache="${caches#*$'\n'}"

  mkdir -p "$OUTPUT_DIR"
  local before_rig="$scratch/before" after_rig="$scratch/after"
  if [[ -n "$commit" ]] && prepare_before "$commit" "$before_rig"; then
    transcript_before "$before_rig"
  fi

  printf 'Building fab from the working tree\n' >&2
  prepare_rig "$after_rig"
  if ! version="$(build_fab "$REPO_ROOT" "$after_rig")"; then
    printf 'Could not build the working tree.\n' >&2
    return 1
  fi
  if ! prepare_fixture "$after_rig" "$version"; then
    printf 'Could not prepare the working-tree fixture.\n' >&2
    return 1
  fi
  after_md="$OUTPUT_DIR/$demo_name-after.md"
  transcript "$after_rig" "$after_md"
  print_report "$before_rig" "$after_rig"
}

main "$@"
