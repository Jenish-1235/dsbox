#!/usr/bin/env bash
# e2e-ds-lock.sh — ds apply, ds update and ds rollback take one lock: two at
# once take turns, and the ds apply that ds update runs with the new binary
# inherits the lock instead of waiting for its own parent.
#
# The real ds, built from this checkout, on a throwaway DEVBOX_HOME whose
# only component, "slow", installs one file and whose after_apply takes 3
# seconds, writing when it begins and ends. Nothing outside the folder is
# touched.
#   scripts/e2e-ds-lock.sh "$PWD"
#
# How this can fail, listed before the check was written:
#  1. Two ds apply at once both run: their hooks overlap, and ds.json is
#     written by both.
#  2. The second fails instead of waiting, or waits forever.
#  3. A ds apply whose parent holds the lock (DS_LOCK_HELD) waits for it.
set -euo pipefail

REPO=${1:?usage: e2e-ds-lock.sh <dsbox checkout>}
REPO=$(cd "$REPO" && pwd)
T=$(mktemp -d /tmp/ds-lock-e2e.XXXXXX)
trap 'rm -rf -- "$T"' EXIT
fails=0
# must <what> <command…>: ok when the command succeeds.
must() {
  local what=$1
  shift
  if "$@"; then echo "ok   $what"; else echo "FAIL $what"; fails=$((fails + 1)); fi
}

(cd "$REPO" && go build -o "$T/ds" ./cmd/ds)
export HOME=$T/home DEVBOX_HOME=$T/devbox DEVBOX_ETC=$T/etc NO_COLOR=1
mkdir -p "$HOME" "$DEVBOX_ETC" "$DEVBOX_HOME/src/components/slow/files"
cat >"$DEVBOX_HOME/src/components/slow/component.yaml" <<'YAML'
name: slow
description: one file, and a hook that takes a while
files:
  - src: files/note.txt
    dest: ~/note.txt
after_apply:
  - echo "begin $PPID $(date +%s.%N)" >> ~/hooks.log; sleep 3; echo "end $PPID $(date +%s.%N)" >> ~/hooks.log
YAML

echo "first" >"$DEVBOX_HOME/src/components/slow/files/note.txt"
"$T/ds" apply >"$T/one.txt" 2>&1 &
first=$!
sleep 0.5
echo "second" >"$DEVBOX_HOME/src/components/slow/files/note.txt"
"$T/ds" apply >"$T/two.txt" 2>&1
second=$?
wait "$first"
echo "== the first ds apply"; sed 's/^/  /' "$T/one.txt"
echo "== the second, started while the first ran"; sed 's/^/  /' "$T/two.txt"
echo "== the hooks"; sed -E 's/ [0-9]+\.[0-9]+$//; s/ [0-9]+$//; s/^/  /' "$HOME/hooks.log"

must "the second waits for the first, and says so" grep -q "Waiting for another ds update or ds apply" "$T/two.txt"
must "both end well" test "$second" = 0
must "their hooks take turns: begin, end, begin, end" \
  test "$(cut -d" " -f1 "$HOME/hooks.log" | tr "\n" " ")" = "begin end begin end "
must "the file is the second's" test "$(cat "$HOME/note.txt")" = second
must "ds.json is whole" python3 -c "import json, sys; json.load(open(sys.argv[1]))" "$DEVBOX_HOME/state/ds.json"

echo "== a ds apply whose parent holds the lock"
exec 9>"$DEVBOX_HOME/state/ds.lock"
flock 9
echo "third" >"$DEVBOX_HOME/src/components/slow/files/note.txt"
if DS_LOCK_HELD=1 timeout 20 "$T/ds" apply >"$T/three.txt" 2>&1; then held=0; else held=$?; fi
must "it runs at once" test "$held" = 0
must "without waiting for its parent" test -z "$(grep Waiting "$T/three.txt")"
flock -u 9
exec 9>&-

echo "$fails FAIL"
exit "$fails"
