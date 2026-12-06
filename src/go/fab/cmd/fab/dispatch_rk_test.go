package main

import (
	"testing"

	"github.com/sahil87/fab-kit/src/go/fab/internal/pane"
)

func stubDispatchRKCapability(t *testing.T, capability pane.RKAvailability) {
	t.Helper()
	old := rkCapability
	rkCapability = func() pane.RKAvailability { return capability }
	t.Cleanup(func() { rkCapability = old })
}

const rkTestScript = `#!/bin/sh
set -eu
case "$*" in
  'mux send --help') printf '%s\n' 'Send refuses a draft with draft_present'; exit 0 ;;
esac
if [ -n "${FAB_TEST_RK_CALLS:-}" ]; then
  printf '%s\n' "$*" >> "$FAB_TEST_RK_CALLS"
fi
case "$1 $2" in
  'mux await')
    printf '{"ok":true,"result":{"report":"%s"}}\n' "${FAB_TEST_RK_READY_REPORT:-ready}" ;;
  'mux send')
    if [ -n "${FAB_TEST_RK_SEND_FAILURE:-}" ]; then
      printf '{"ok":false,"error":{"code":"operational","message":"hexokit refused the send","reason":"%s"}}\n' "$FAB_TEST_RK_SEND_FAILURE"
      exit 1
    fi
    if [ -n "${FAB_TEST_RK_SEND_ERROR:-}" ]; then
      printf '%s\n' "$FAB_TEST_RK_SEND_ERROR" >&2
      exit 1
    fi
    printf '{"ok":true,"result":{"report":"delivered","enter":true}}\n' ;;
  'mux capture'|'mux kill')
    verb=$2
    target=$3
    shift 3
    server=
    if [ "$1" = -L ]; then
      server=$2
      shift 2
    fi
    # Every fixture calling capture or kill must have a private socket directory.
    [ -n "${TMUX_TMPDIR:-}" ] || exit 1
    if [ "$verb" = capture ]; then
      [ "$#" = 3 ] && [ "$1 $2" = '--raw -l' ] || exit 2
      set -- capture-pane -t "$target" -p -S "-$3"
    else
      [ "$#" = 2 ] && [ "$1 $2" = '--force --json' ] || exit 2
      set -- kill-pane -t "$target"
    fi
    if [ -n "$server" ]; then
      set -- -L "$server" "$@"
    fi
    tmux "$@"
    if [ "$verb" = kill ]; then
      printf '{"ok":true,"result":{"report":"killed","target":"%s"}}\n' "$target"
    fi ;;
  *) printf 'unexpected hexokit arguments: %s\n' "$*" >&2; exit 1 ;;
esac
`
