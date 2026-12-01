#!/usr/bin/env bash
# e2e-ds-setup.sh — ds setup end to end on a devbox: the real ds binary of a
# checkout, driven in tmux, with a throwaway HOME, DEVBOX_HOME and /etc/devbox
# (DEVBOX_ETC), and fakes for everything that would touch the developer's
# accounts or services (gh and glab logins, systemctl, devbox-caves install).
# Prints each screen; the AWS account number is masked. On the devbox:
#   go build -o bin/ ./cmd/ds && scripts/e2e-ds-setup.sh "$PWD"
set -euo pipefail

REPO=${1:?usage: e2e-ds-setup.sh <dsbox checkout with bin/ds built>}
DS=$REPO/bin/ds
KEY=sk-test-not-a-real-key
T=$(mktemp -d /tmp/ds-setup-e2e.XXXXXX)
# One tmux server per ds run, its socket in $T, so a run never lands in the
# previous one's server while that exits, and no socket outlives the test.
RUNS=0
SOCK=
cleanup() {
  local i
  for ((i = 1; i <= RUNS; i++)); do tmux -S "$T/tmux-$i" kill-server 2>/dev/null || true; done
  rm -rf -- "$T"
}
trap cleanup EXIT

LOG=$T/fake.log      # every fake command's call, to check nothing leaked
CAPS=$T/captures.txt # every screen captured, to check the key isn't on one
mkdir -p "$T/fakebin" "$T/etc"
: >"$LOG"

# Fakes, first on PATH: no real login, no real service touched.
cat >"$T/fakebin/systemctl" <<'EOF'
#!/bin/bash
# Pretends caves-serve is running, and records what it was asked.
echo "systemctl $*" >>"$FAKELOG"
EOF
# fake_cli gh|glab: auth status says signed in once auth login has run.
fake_cli() {
  cat >"$T/fakebin/$1" <<EOF
#!/bin/bash
echo "$1 \$*" >>"\$FAKELOG"
case "\$*" in
  "auth status") [[ -e $T/$1-signed-in ]] ;;
  "auth login") echo "(fake $1) the browser part of the sign-in happens here"; touch $T/$1-signed-in ;;
  *) exit 2 ;;
esac
EOF
  chmod +x "$T/fakebin/$1"
}
fake_cli glab # gh stays the real one, signed out in a throwaway home, until part 2
chmod +x "$T"/fakebin/*

# new_home <name> [features line]: a throwaway home with a fake devbox-caves
# (install makes a fake caves; aws-flags is the real one from this branch).
new_home() {
  local h=$T/$1
  mkdir -p "$h/.devbox/bin"
  cat >"$h/.devbox/bin/devbox-caves" <<EOF
#!/bin/bash
echo "devbox-caves \$*" >>"\$FAKELOG"
case \$1 in
  install)
    echo "(fake devbox-caves) building caves and its sandbox image…"
    cat >$h/.devbox/bin/caves <<'CAVES'
#!/bin/bash
# Fake caves: says whether the key reached its environment, never the key.
if [[ \$(printf %s "\${ANTHROPIC_API_KEY-}" | sha256sum) == "\$WANT_SHA" ]]; then
  echo "fake caves: ANTHROPIC_API_KEY is in my environment and is the key typed"
else
  echo "fake caves: ANTHROPIC_API_KEY is missing or different"
fi
echo "fake caves: args: \$*"
CAVES
    chmod +x $h/.devbox/bin/caves
    echo "Installed caves (fake)" ;;
  aws-flags) exec $REPO/components/caves-serve/files/devbox-caves aws-flags ;;
  *) exit 1 ;;
esac
EOF
  chmod +x "$h/.devbox/bin/devbox-caves"
  echo "$h"
}

# ds_in <home> <args…>: start ds in a fresh tmux server, as the developer
# would in a terminal.
ds_in() {
  local h=$1
  shift
  if [[ -n $SOCK ]]; then tmux -S "$SOCK" kill-server 2>/dev/null || true; fi
  RUNS=$((RUNS + 1))
  SOCK=$T/tmux-$RUNS
  tmux -S "$SOCK" new-session -d -x 110 -y 50 \
    "env HOME=$h DEVBOX_HOME=$h/.devbox DEVBOX_ETC=$T/etc FAKELOG=$LOG PATH=$T/fakebin:$PATH $DS $*; echo \"[ds exited \$?]\"; sleep 3600"
}
redact() { sed -E 's/[0-9]{12}/<account>/g'; }
screen() { tmux -S "$SOCK" capture-pane -p -J | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}'; }
show() {
  printf '\n┌── screen: %s\n' "$1"
  screen | tee -a "$CAPS" | redact | sed 's/^/│ /'
  printf '└──\n'
}
wait_for() {
  local i
  for ((i = 0; i < 100; i++)); do
    if [[ $(screen) == *"$1"* ]]; then return 0; fi
    sleep 0.2
  done
  show "TIMED OUT waiting for: $1"
  exit 1
}
keys() {
  tmux -S "$SOCK" send-keys "$@"
  sleep 0.5
}
step() { printf '\n$ %s\n' "$*"; }

echo "=== 1. Features from /etc/devbox/features.env (caves, adlc, pushes, agent-cloud); a key typed"
printf 'DEVBOX_FEATURES=caves,adlc,pushes,agent-cloud\n' >"$T/etc/features.env"
H=$(new_home dev)
mkdir -p "$H/.devbox/adlc"
step "ds setup"
ds_in "$H" setup
wait_for "Sign in to GitHub now?" && show "GitHub, real gh signed out"
keys n
wait_for "Install caves now?" && keys n
wait_for "Sign caves in to a model" && show "caves: install left for later, model sign-in"
keys Enter
wait_for "Provider" && keys Enter
wait_for "API key" && keys -l "$KEY"
show "the key typed (hidden)"
keys Enter
wait_for "Restart caves now so it uses the key?" && show "restart offered (No is the default)"
keys Enter
wait_for "Turn on phone pushes now?" && keys n
wait_for "[ds exited" && show "the end"

step "stat -c '%a %n' ~/.devbox/secrets ~/.devbox/secrets/caves.env"
(cd "$H" && stat -c '%a %n' .devbox/secrets .devbox/secrets/caves.env)
step "sed 's/=.*/=<value hidden>/' ~/.devbox/secrets/caves.env"
sed 's/=.*/=<value hidden>/' "$H/.devbox/secrets/caves.env"
step "grep -cxF \"ANTHROPIC_API_KEY=\$KEY\" ~/.devbox/secrets/caves.env"
grep -cxF "ANTHROPIC_API_KEY=$KEY" "$H/.devbox/secrets/caves.env"
step "grep systemctl calls (restart must not be among them)"
grep '^systemctl' "$LOG"

echo
echo "=== 2. Run again: GitHub login and caves install accepted (fakes), the key kept"
fake_cli gh
step "ds setup"
ds_in "$H" setup
wait_for "Sign in to GitHub now?" && keys Enter
wait_for "Install caves now?" && show "GitHub signed in by the (fake) gh auth login"
keys Enter
wait_for "Add or replace a key for caves?" && show "caves installed (fake); the saved key named by provider only"
keys Enter
wait_for "Turn on phone pushes now?" && keys n
wait_for "[ds exited" && show "the end"

echo
echo "=== 3. devbox-caves serve (this branch) puts the key in caves' environment (fake caves)"
step "HOME=<throwaway> WANT_SHA=<sha256 of the key> devbox-caves serve"
env HOME="$H" WANT_SHA="$(printf %s "$KEY" | sha256sum)" FAKELOG="$LOG" \
  "$REPO/components/caves-serve/files/devbox-caves" serve 2>&1 | redact

echo
echo "=== 4. No /etc/devbox/features.env: asked, with the defaults; GitLab turned on, pushes off"
rm "$T/etc/features.env"
H2=$(new_home older)
step "ds setup"
ds_in "$H2" setup
wait_for "What should ds setup set up?" && show "asked, defaults on"
keys Down Down x Down x
show "pushes off, GitLab on"
keys Enter
wait_for "Sign in to GitLab now?" && show "GitHub already signed in (fake), GitLab asked"
keys n
wait_for "Install caves now?" && keys n
wait_for "Sign caves in to a model" && keys Down Enter
wait_for "[ds exited" && show "the end: ADLC missing in this home"
step "cat ~/.devbox/state/features.env"
cat "$H2/.devbox/state/features.env"
step "ds setup   (again: not asked again; Ctrl-C at the first question)"
ds_in "$H2" setup
wait_for "Sign in to GitLab now?" && keys C-c
wait_for "[ds exited" && show "stopped with Ctrl-C"

echo
echo "=== 5. ds setup <step>"
printf 'DEVBOX_FEATURES=caves,adlc,pushes,agent-cloud\n' >"$T/etc/features.env"
touch "$T/glab-signed-in"
step "ds setup gitlab   (gitlab is off on this devbox; glab signed in)"
ds_in "$H" setup gitlab
wait_for "[ds exited" && show "one step"
step "cat ~/.devbox/state/features.env"
cat "$H/.devbox/state/features.env"
step "ds setup agent-cloud"
ds_in "$H" setup agent-cloud
wait_for "[ds exited" && show "report only"
step "ds setup nope"
env HOME="$H" DEVBOX_HOME="$H/.devbox" DEVBOX_ETC="$T/etc" "$DS" setup nope 2>&1 || echo "[exit $?]"
step "ds setup caves gitlab"
env HOME="$H" DEVBOX_HOME="$H/.devbox" DEVBOX_ETC="$T/etc" "$DS" setup caves gitlab 2>&1 || echo "[exit $?]"
step "ds setup </dev/null   (no terminal)"
env HOME="$H" DEVBOX_HOME="$H/.devbox" DEVBOX_ETC="$T/etc" "$DS" setup </dev/null 2>&1 || echo "[exit $?]"

echo
echo "=== 6. ds doctor checks caves only where it is on"
H3=$(new_home nocaves)
ln -s "$REPO" "$H3/.devbox/src"
ln -s "$REPO" "$H/.devbox/src"
printf 'DEVBOX_FEATURES=adlc,pushes\n' >"$T/etc/features.env"
step "ds doctor   (features: adlc,pushes), the caves-serve section"
env HOME="$H3" DEVBOX_HOME="$H3/.devbox" DEVBOX_ETC="$T/etc" FAKELOG="$LOG" PATH="$T/fakebin:$PATH" NO_COLOR=1 \
  "$DS" doctor 2>&1 | awk '/^Component: caves-serve/,/^$/' || true
step "ds setup caves   (caves is off on this devbox now: set up by name)"
ds_in "$H" setup caves
wait_for "Add or replace a key for caves?" && keys Enter
wait_for "[ds exited" && show "caves by name"
step "cat ~/.devbox/state/features.env"
cat "$H/.devbox/state/features.env"
step "ds doctor   (features: adlc,pushes, plus caves set up by name), the caves-serve section"
env HOME="$H" DEVBOX_HOME="$H/.devbox" DEVBOX_ETC="$T/etc" FAKELOG="$LOG" PATH="$T/fakebin:$PATH" NO_COLOR=1 \
  "$DS" doctor 2>&1 | awk '/^Component: caves-serve/,/^$/' || true

echo
echo "=== 7. The suggestion in new terminals: once, only on a devbox made with features"
H4=$(new_home fresh)
for i in 1 2; do
  step "ds notices   (run $i, features.env present)"
  env HOME="$H4" DEVBOX_HOME="$H4/.devbox" DEVBOX_ETC="$T/etc" NO_COLOR=1 "$DS" notices
done
rm "$T/etc/features.env"
H5=$(new_home made-before)
step "ds notices   (no features.env)"
env HOME="$H5" DEVBOX_HOME="$H5/.devbox" DEVBOX_ETC="$T/etc" NO_COLOR=1 "$DS" notices
echo "[nothing printed above]"

echo
echo "=== 8. The key appears nowhere but the secrets file"
step "grep -rlF \"\$KEY\" <every screen, the fakes' log, every throwaway file>"
grep -rlF -- "$KEY" "$T" | sed "s|$T|<tmp>|" || true
echo "(only the secrets file is listed above)"
