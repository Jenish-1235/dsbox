#!/usr/bin/env bash
# e2e-caves-install.sh — a new devbox's developer half, end to end: the real
# install.sh of a checkout in a throwaway HOME, DEVBOX_HOME and /etc/devbox
# (DEVBOX_ETC), on a devbox made with caves. ds apply starts caves' install in
# the background with nobody asking; ds status, ds doctor and ds setup say how
# it goes; it ends with caves running.
#
# What would touch the machine is faked, first on PATH: systemctl (a small
# stand-in for the user's systemd that runs the caves-* units from the unit
# files ds installed, with %h as the throwaway home, and only records the
# rest), make, cargo, node and docker (no image is built or tagged, nothing
# compiled: the fake cargo "builds" a fake caves after a few seconds), and gh
# (signed out until its auth login; its repo clone clones a small local
# repository standing in for caves'). caves' repository is private, so git's
# own look at it, which is not faked, fails without a sign-in, as on a new
# devbox.
#   scripts/e2e-caves-install.sh "$PWD"
set -euo pipefail

REPO=${1:?usage: e2e-caves-install.sh <dsbox checkout>}
REPO=$(cd "$REPO" && pwd)
T=$(mktemp -d /tmp/caves-install-e2e.XXXXXX)
SOCKS=()
cleanup() {
  local pidfile sock
  # Each unit ran in a session of its own: stop all of it, caves included.
  for pidfile in "$T"/*/sd/*.pid; do
    [[ -e $pidfile ]] && kill -- "-$(cat "$pidfile")" 2>/dev/null || true
  done
  for sock in "${SOCKS[@]}"; do tmux -S "$sock" kill-server 2>/dev/null || true; done
  rm -rf -- "$T"
}
trap cleanup EXIT

# Go's caches are the developer's own, so install.sh needn't download and
# compile everything again; go itself, as mise installed it.
GO_PATH_DIR=$(dirname "$(mise which go 2>/dev/null || command -v go)")
GOCACHE=$(go env GOCACHE)
GOMODCACHE=$(go env GOMODCACHE)
export GOCACHE GOMODCACHE

# fakes <home>: the stand-ins, in <home>/.local/bin, which is on the caves-*
# units' PATH ahead of /usr/bin, as it is on the developer's.
fakes() {
  local h=$1 bin=$1/.local/bin
  mkdir -p "$bin" "$h/sd"
  cat >"$bin/systemctl" <<'EOF'
#!/bin/bash
# A stand-in for systemctl --user. caves-* units run from their unit files
# (Type, ExecStart, Environment=PATH, ConditionPathExists, %h); every call
# is written to $HOME/sd/calls. State is in $HOME/sd: <unit>.pid while it
# runs, <unit>.rc once a oneshot ended, <unit>.log as its journal. A timer
# runs nothing here: it is active once started.
set -u
sd=$HOME/sd
echo "systemctl $*" >>"$sd/calls"
args=()
for a in "$@"; do
  case $a in --user | --no-block | --quiet | --now) ;; *) args+=("$a") ;; esac
done
verb=${args[0]:-}
unit=""
for a in "${args[@]}"; do
  case $a in *.service | *.timer) unit=$a ;; esac
done
file=$HOME/.config/systemd/user/$unit
key() { sed -n "s/^$1=//p" "$file" | tail -n 1 | sed "s|%h|$HOME|g"; }
running() { [[ -e $sd/$unit.pid ]] && kill -0 "$(cat "$sd/$unit.pid")" 2>/dev/null; }
state() {
  if [[ $unit == *.timer ]]; then
    if [[ -e $sd/$unit.active ]]; then echo active; else echo inactive; fi
    return
  fi
  if running; then
    if [[ $(key Type) == oneshot ]]; then echo activating; else echo active; fi
  elif [[ -e $sd/$unit.rc && $(cat "$sd/$unit.rc") != 0 ]]; then echo failed
  else echo inactive; fi
}
start() {
  if [[ $unit == *.timer ]]; then touch "$sd/$unit.active"; return 0; fi
  [[ $unit == caves-* ]] || return 0 # only caves' units run here
  if running; then
    [[ $verb == restart ]] || return 0
    kill -- "-$(cat "$sd/$unit.pid")" 2>/dev/null
    sleep 0.2
  fi
  local cond
  cond=$(key ConditionPathExists)
  if [[ -n $cond ]]; then
    if [[ $cond == !* ]]; then [[ ! -e ${cond#!} ]]; else [[ -e $cond ]]; fi ||
      { echo "$unit: skipped, condition ConditionPathExists=$cond not met" >>"$sd/$unit.log"; return 0; }
  fi
  rm -f "$sd/$unit.rc"
  date '+%a %Y-%m-%d %H:%M:%S %Z' >"$sd/$unit.started"
  local path
  path=$(key Environment | sed -n 's/^PATH=//p')
  # Its own session, like a service: it outlives the command that started it.
  setsid env -i HOME="$HOME" USER="$USER" PATH="$path" DEVBOX_ETC="${DEVBOX_ETC:-}" \
    bash -c 'eval "$1" >>"$2.log" 2>&1; rc=$?; echo $rc >"$2.rc"; date "+%a %Y-%m-%d %H:%M:%S %Z" >"$2.ended"; exit $rc' \
    _ "$(key ExecStart)" "$sd/$unit" </dev/null >/dev/null 2>&1 &
  echo $! >"$sd/$unit.pid"
}
case $verb in
  daemon-reload) ;;
  enable)
    touch "$sd/$unit.enabled"
    if [[ " $* " == *" --now "* ]]; then verb=start; start; fi ;;
  is-enabled) [[ -e $sd/$unit.enabled ]] || exit 1 ;;
  is-active) [[ $(state) == active ]] || exit 3 ;;
  start | restart) start ;;
  show)
    for ((i = 1; i < ${#args[@]}; i++)); do
      case ${args[i]} in
        ActiveState) v=$(state) ;;
        ExecMainStartTimestamp) v=$(cat "$sd/$unit.started" 2>/dev/null) ;;
        ExecMainExitTimestamp) v=$(cat "$sd/$unit.ended" 2>/dev/null) ;;
        *) continue ;;
      esac
      if [[ " $* " == *" --value "* ]]; then echo "$v"; else echo "${args[i]}=$v"; fi
    done ;;
  *) ;;
esac
exit 0
EOF
  cat >"$bin/make" <<'EOF'
#!/bin/bash
# Fake make: what the sandbox image build would be asked; nothing is built.
echo "fake make $* (in $PWD)" >>"$HOME/sd/calls"
echo "(fake) building the sandbox image"
sleep "${FAKE_BUILD_SECONDS:-6}"
EOF
  cat >"$bin/cargo" <<'EOF'
#!/bin/bash
# Fake cargo: "builds" a caves that, as caves serve, prints its arguments
# and waits; FAKE_CARGO_FAILS makes the build fail.
echo "fake cargo $* (in $PWD)" >>"$HOME/sd/calls"
if [[ -e $HOME/FAKE_CARGO_FAILS ]]; then
  echo "error[E0425]: cannot find value \`oops\` in this scope (fake)"
  exit 101
fi
sleep "${FAKE_BUILD_SECONDS:-6}"
mkdir -p target/release
cat >target/release/caves <<'CAVES'
#!/bin/bash
echo "fake caves: $*"
exec sleep 3600
CAVES
chmod +x target/release/caves
EOF
  cat >"$bin/node" <<'EOF'
#!/bin/bash
# Fake node: the web app's build is make's, faked too; install only asks
# whether node is there.
echo "v22.0.0 (fake)"
EOF
  cat >"$bin/docker" <<'EOF'
#!/bin/bash
# Fake docker: the sandbox image has one ID; tagging and untagging it work
# and change nothing; nothing else answers.
echo "fake docker $*" >>"$HOME/sd/calls"
case "$*" in
  "image inspect -f {{.Id}} caves-sandbox:dev") echo "sha256:fake0000caves0sandbox0image" ;;
  "tag caves-sandbox:building-"*" caves-sandbox:dev" | "image rm caves-sandbox:building-"*) ;;
  *) exit 1 ;;
esac
EOF
  cat >"$bin/gh" <<'EOF'
#!/bin/bash
# Fake gh: signed out until auth login; repo clone clones the stand-in.
echo "gh $*" >>"$HOME/sd/calls"
case "$1 $2" in
  "auth status") [[ -e $HOME/gh-signed-in ]] ;;
  "auth login") echo "(fake gh) the browser part of the sign-in happens here"; touch "$HOME/gh-signed-in" ;;
  "repo clone") [[ -e $HOME/gh-signed-in ]] && git clone --quiet "$(cat "$HOME/fake-caves-repo")" "$4" ;;
  *) exit 2 ;;
esac
EOF
  chmod +x "$bin"/*
  echo "$CAVES_REPO" >"$h/fake-caves-repo"
}

# The stand-in for caves' repository: a commit on main is all devbox-caves
# install needs, since the build is faked.
CAVES_REPO=$T/caves-repo
git init --quiet -b main "$CAVES_REPO"
echo "stand-in for caves" >"$CAVES_REPO/README"
git -C "$CAVES_REPO" add README
git -C "$CAVES_REPO" -c user.name=e2e -c user.email=e2e@example.com commit --quiet -m "caves stand-in"

# new_devbox <name> <features>: a throwaway developer on a devbox made with
# those features: its home, /etc/devbox/features.env, ~/.devbox/src (this
# checkout, as install.sh finds a clone), and ADLC as provision clones it.
new_devbox() {
  local h=$T/$1
  mkdir -p "$h/etc" "$h/.devbox/adlc"
  printf 'DEVBOX_FEATURES=%s\n' "$2" >"$h/etc/features.env"
  ln -s "$REPO" "$h/.devbox/src"
  fakes "$h"
  echo "$h"
}

# as <home> <command…>: run a command as that developer would, in a login
# shell's environment: their PATH, no tmux or gh of the real one.
as() {
  local h=$1
  shift
  env -i HOME="$h" USER="$USER" LANG=C.UTF-8 TERM=xterm NO_COLOR=1 \
    PATH="$h/.devbox/bin:$h/.local/bin:$GO_PATH_DIR:/usr/local/bin:/usr/bin:/bin" \
    DEVBOX_ETC="$h/etc" GOCACHE="$GOCACHE" GOMODCACHE="$GOMODCACHE" \
    TMUX_TMPDIR="$T" XDG_RUNTIME_DIR="$h/sd" "$@"
}
step() { printf '\n$ %s\n' "$*"; }
indent() { sed "s|$T|<tmp>|g; s/^/  /"; }
wait_until() { # <seconds> <description> <test…>
  local n=$1 what=$2 i
  shift 2
  for ((i = 0; i < n * 5; i++)); do
    if "$@"; then return 0; fi
    sleep 0.2
  done
  echo "TIMED OUT after ${n}s waiting for: $what"
  exit 1
}

echo "=== 1. A devbox made with caves: install.sh (the operator guide's step 5), signed out of GitHub"
H=$(new_devbox dev caves,adlc,pushes)
step "cat /etc/devbox/features.env"
cat "$H/etc/features.env"
step "\$HOME/.devbox/src/install.sh"
as "$H" "$H/.devbox/src/install.sh" 2>&1 | indent
step "systemctl and gh calls from ds apply"
grep -E 'caves|^gh' "$H/sd/calls" | indent
echo "  (no start of caves-install: its repository is private, and nobody is signed in yet)"
step "devbox-caves auto-install   (what ds apply ran)"
as "$H" devbox-caves auto-install 2>&1 | indent
step "ds doctor   (the caves-serve section)"
as "$H" ds doctor 2>&1 | awk '/^Component: caves-serve/,/^$/' | indent || true

echo
echo "=== 2. First login: ds setup. The GitHub sign-in is the only thing caves needs a person for"
# setup_in <home> <args…>: ds setup in a terminal of its own (a tmux server
# per run), as the developer would run it.
SOCK=
setup_in() {
  local h=$1
  shift
  SOCK=$T/tmux-${#SOCKS[@]}
  SOCKS+=("$SOCK")
  tmux -S "$SOCK" new-session -d -x 110 -y 45 \
    "env -i HOME=$h USER=$USER LANG=C.UTF-8 TERM=xterm-256color NO_COLOR=1 PATH=$h/.devbox/bin:$h/.local/bin:/usr/bin:/bin DEVBOX_ETC=$h/etc XDG_RUNTIME_DIR=$h/sd TMUX_TMPDIR=$T ds setup $*; echo '[ds exited '\$?']'; sleep 600"
}
screen() { tmux -S "$SOCK" capture-pane -p -J | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}'; }
on_screen() { tmux -S "$SOCK" capture-pane -p | grep -qF "$1"; }
step "ds setup"
setup_in "$H"
wait_until 20 "the GitHub question" on_screen "Sign in to GitHub now?"
tmux -S "$SOCK" send-keys Enter
wait_until 20 "the model sign-in question" on_screen "Sign caves in to a model"
screen | indent
echo "  (Later, then no phone pushes for now)"
tmux -S "$SOCK" send-keys Down Enter
wait_until 20 "the pushes question" on_screen "Turn on phone pushes now?"
tmux -S "$SOCK" send-keys n
wait_until 20 "ds setup to end" on_screen "ds exited"
screen | sed -n '/Phone pushes/,$p' | indent

echo
echo "=== 3. While it builds: ds status, ds doctor, a second install by hand"
step "ds status"
as "$H" ds status 2>&1 | indent || true
step "ds doctor   (the caves-serve section)"
as "$H" ds doctor 2>&1 | awk '/^Component: caves-serve/,/^$/' | indent || true
step "devbox-caves install"
as "$H" devbox-caves install 2>&1 | indent || true

echo
echo "=== 4. It ends by itself, and caves runs"
wait_until 120 "the background install to end" test -e "$H/sd/caves-install.service.rc"
step "journalctl --user -u caves-install   (the stand-in's journal)"
indent <"$H/sd/caves-install.service.log"
step "what the install ran"
grep -E '^(fake (make|cargo|docker (image|tag))|gh repo|systemctl --user (is-enabled|restart) caves-serve)' "$H/sd/calls" | indent
wait_until 10 "caves serve to start" grep -q "fake caves" "$H/sd/caves-serve.service.log"
step "journalctl --user -u caves-serve"
indent <"$H/sd/caves-serve.service.log"
step "ds status"
as "$H" ds status 2>&1 | indent || true
step "ds doctor   (the caves-serve section)"
as "$H" ds doctor 2>&1 | awk '/^Component: caves-serve/,/^$/' | indent || true
step "tail -n 2 \$HOME/.devbox/logs/caves-build.log"
tail -n 2 "$H/.devbox/logs/caves-build.log" | indent

echo
echo "=== 5. Idempotent: ds apply again, devbox-caves auto-install again"
: >"$H/sd/calls"
step "ds apply"
as "$H" ds apply 2>&1 | indent
step "devbox-caves auto-install"
as "$H" devbox-caves auto-install 2>&1 | indent
step "systemctl calls since"
indent <"$H/sd/calls"
echo "  (no start of caves-install)"

echo
echo "=== 6. Signed in to GitHub already (or a public repository): install.sh alone ends with caves running"
S=$(new_devbox signed-in caves,adlc,pushes)
touch "$S/gh-signed-in"
step "\$HOME/.devbox/src/install.sh   (output trimmed to caves' lines)"
as "$S" "$S/.devbox/src/install.sh" 2>&1 | grep -E 'caves|Done' | indent
wait_until 120 "the background install to end" test -e "$S/sd/caves-install.service.rc"
wait_until 10 "caves serve to start" grep -q "fake caves" "$S/sd/caves-serve.service.log"
step "journalctl --user -u caves-serve"
indent <"$S/sd/caves-serve.service.log"

echo
echo "=== 7. A build that fails: ds status and ds doctor say so; ds setup caves starts it again"
F=$(new_devbox failing caves)
touch "$F/gh-signed-in" "$F/FAKE_CARGO_FAILS"
step "\$HOME/.devbox/src/install.sh   (output trimmed to caves' lines)"
as "$F" "$F/.devbox/src/install.sh" 2>&1 | grep -E 'caves|Done' | indent
wait_until 120 "the background install to end" test -e "$F/sd/caves-install.service.rc"
step "ds status"
as "$F" ds status 2>&1 | indent || true
step "ds doctor   (the caves-serve section)"
as "$F" ds doctor 2>&1 | awk '/^Component: caves-serve/,/^$/' | indent || true
step "tail -n 3 \$HOME/.devbox/logs/caves-build.log"
tail -n 3 "$F/.devbox/logs/caves-build.log" | indent
step "ds setup caves   (the build is fixed meanwhile; Later for the key)"
rm "$F/FAKE_CARGO_FAILS"
setup_in "$F" caves
wait_until 20 "the model sign-in question" on_screen "Sign caves in to a model"
tmux -S "$SOCK" send-keys Down Enter
wait_until 20 "ds setup to end" on_screen "ds exited"
screen | indent
wait_until 120 "caves serve to start" grep -q "fake caves" "$F/sd/caves-serve.service.log"
step "journalctl --user -u caves-serve"
indent <"$F/sd/caves-serve.service.log"

echo
echo "=== 8. A devbox made without caves: nothing starts"
N=$(new_devbox nocaves adlc,pushes)
touch "$N/gh-signed-in"
step "\$HOME/.devbox/src/install.sh   (output trimmed to caves' lines)"
as "$N" "$N/.devbox/src/install.sh" 2>&1 | grep -E 'caves|Done' | indent
step "devbox-caves auto-install"
as "$N" devbox-caves auto-install 2>&1 | indent
step "grep -c 'start.*caves-install' calls"
grep -c 'start.*caves-install' "$N/sd/calls" | indent || true

echo
echo "=== 9. ds apply restarts caves only when what it runs from changed (a restart stops every agent)"
: >"$H/sd/calls"
step "devbox-caves apply   (nothing changed since caves started)"
as "$H" devbox-caves apply 2>&1 | indent
step "systemctl calls"
indent <"$H/sd/calls"
echo "  (no restart of caves-serve)"
: >"$H/sd/calls"
step "echo DEVBOX_CAVES_OPERATORS=ann >> ~/.devbox/config.env; devbox-caves apply"
echo DEVBOX_CAVES_OPERATORS=ann >>"$H/.devbox/config.env"
as "$H" devbox-caves apply 2>&1 | indent
step "systemctl calls"
indent <"$H/sd/calls"
wait_until 10 "caves serve to start again with ann" grep -q -- "--operator ann" "$H/sd/caves-serve.service.log"
step "journalctl --user -u caves-serve   (its last line)"
tail -n 1 "$H/sd/caves-serve.service.log" | indent
: >"$H/sd/calls"
step "devbox-caves apply   (again: nothing changed since)"
as "$H" devbox-caves apply 2>&1 | indent
step "systemctl calls"
indent <"$H/sd/calls"
