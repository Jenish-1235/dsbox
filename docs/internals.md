# How dsbox works

Reference for people changing dsbox or debugging a devbox. The developer's
guide is [user-guide.md](user-guide.md); the operator's is
[operator-guide.md](operator-guide.md).

## Install, update and rollback

`install.sh` runs as the developer. It clones the repository into
`~/.devbox/src` (or uses the clone already there; `DEVBOX_REPO` overrides the
URL), builds `ds` into `~/.devbox/bin` with Go (from mise if Go isn't on PATH),
and runs `ds apply`, which installs every component. It is safe to rerun.

`ds update [ref]`:

1. fetches `~/.devbox/src`;
2. moves it to `ref` (a branch, tag or commit), or by default to what
   `DEVBOX_CHANNEL` points at: `main` (every change) or `release` (the newest
   `v*` tag);
3. rebuilds `ds` when the version changed, keeping the previous binary as
   `~/.devbox/state/*.prev`;
4. fast-forwards the ADLC clone (`~/.devbox/adlc`) to its branch on origin.
   Only a fast-forward, never prompting for a password: with commits of the
   developer's own, a detached HEAD, uncommitted changes the update would
   overwrite, or an origin it can't reach, it leaves the clone as it is and
   says why, and the update goes on;
5. applies every component.

If the build or install fails, the source goes back to the commit the
installed binary was built from, so source and binary never disagree.
`ds update` refuses to run when files in `~/.devbox/src` were changed by hand;
commit or discard them first. `ds rollback` returns to the version before the
last update or rollback, reusing the kept binary.

From the operator's machine, `just vm-update <name> [ref]` runs `ds update` on
a devbox, which is the way to try a branch on a real machine.

## Update notices

The `updates` component installs a systemd user timer that runs once a day and
shortly after boot. Its service runs `ds check-updates`, which fetches the
repository and writes `~/.devbox/state/updates.json`; it never installs
anything. The same run deletes screenshots in `~/.devbox/inbox` older than
7 days.

Every interactive shell runs `ds notices`, which reads only local files (and
writes the marker of the `ds setup` suggestion) and prints at most two lines
about updates, for example:

```
↑ devbox update available (3 changes) → ds update
```

It is silent when there is nothing to say. `ds status` reuses the cached
result when it is less than a day old. `ds doctor` checks that the timer is on
and that its last run worked. The timer needs lingering
(`provision.sh --only linger`) to run while the developer is logged out. Logs:
`journalctl --user -u devbox-check-updates`.

## Components

Each folder in `components/` is one part of the developer's setup, described by
`component.yaml`:

```yaml
name: tmux
description: what it gives the developer
requires:                 # commands that must exist (ds doctor checks)
  - tmux
  - { cmd: just, install: mise use -g just@latest }
files:                    # installed by ds update; edits are backed up first
  - { src: files/tmux.conf, dest: ~/.tmux.conf }
checks:                   # bash that exits 0 when healthy; ds doctor shows the last line it prints
  - { name: ..., run: ..., fix: ... }
after_apply:              # bash run after any of its files changed, in order
  - systemctl --user daemon-reload
os: linux                 # optional: skip the component elsewhere (e.g. a Mac)
feature: caves            # optional: ds doctor checks it only where the feature is on
```

| Component | What it does |
|---|---|
| `shell` | zsh with the starship prompt, history search, completions and aliases |
| `tmux` | tmux with mouse support, splits in the current folder, and bells passed on to the laptop |
| `toolchain` | Checks the languages, build tools and CLIs every project expects |
| `updates` | The daily update check |
| `web` | The pages behind `http://devbox` (projects, cheatsheet), `http://dbs.devbox` (databases) and `http://artifacts.devbox` (artifacts) |
| `restore` | Starts the projects that were running before a reboot |
| `welcome` | The status line in new terminals, tips, and the cheatsheet |
| `claude` | Claude Code instructions for the machine, and its bell and phone hooks |
| `caves-serve` | caves as a user service (`devbox-caves serve`), and `devbox-caves` to build and install it |

Before `ds` replaces a file, it copies the old one to
`~/.devbox/backups/<timestamp>/`, one folder per run; `ds diff` shows how the installed files differ from the managed
versions. A failed `after_apply` command is a warning, not a failed update: the
files stay in place, and the next `ds update` or `ds doctor --fix` runs the
commands again.

Managed files load a `.local` sibling (`~/.zshrc.local`, `~/.tmux.conf.local`)
for personal changes that updates never touch.

`systemctl --user` works from `sudo -iu <user>` and from SSM sessions too: `ds`
fills in `XDG_RUNTIME_DIR` and the user bus address when they are missing.

## Machine settings

`config/devbox.env` holds the non-secret machine settings: host name, apps
domain, HTTPS, the port range for dev servers, the update channel and the code
forge. `provision.sh --only config` installs it as `/etc/devbox/devbox.env`,
which `~/.zshenv` and the devbox services load. It is in git and readable by
everyone on the machine, so it holds no secrets.

The format is plain `KEY=value` with `#` comments: no quotes, spaces or `$`, so
systemd and the shell read it the same way. `ds config` shows the settings,
flags invalid ones, and says when `/etc` is behind the repository.

The file is the same for every devbox that installs from the same repository.
`DEVBOX_USER` and `DEVBOX_PROJECTS_DIR` can be overridden per machine in the
environment; the developer's account comes from `provision.sh --user` and
projects default to `~/projects`.

## Projects

`ds` runs projects as dev servers in the tmux session `dev`, one window per
project. Each project gets a stable port from `DEVBOX_PORT_MIN` to
`DEVBOX_PORT_MAX`, saved in `~/.devbox/state/ports.json`. Servers get `PORT`,
`HOST=0.0.0.0` and `DEV_ALLOWED_HOSTS` in their environment.

How a project starts, first match wins:

1. a `.devrc` file (its first non-comment line);
2. a `dev` recipe in the `justfile`;
3. a `dev` script in `package.json` (pnpm, bun, yarn or npm by lockfile; Vite
   gets `--port --host --strictPort`);
4. `compose.yaml`;
5. FastAPI (`uv run fastapi dev`);
6. `manage.py` (Django);
7. `go.mod`;
8. `Cargo.toml`.

`ds ls --brief` prints `<name>\t<url>` per running project and nothing
otherwise. It only asks tmux, so shells can call it at start.
`ds ls --json` prints a JSON array of `{"name", "running", "url"}` for every
project (`url` is `""` before a project has a port, `[]` when there are none),
and nothing else on stdout; caves reads it.
Project commands reject flags they don't take, so a misspelt or newer flag
fails instead of being ignored.
`DEVBOX_PROJECTS_DIR` and `DEVBOX_HOME` in the environment override the machine
settings (the tests use this).

`ds new` lists templates from the ADLC clone (`~/.devbox/adlc/templates`)
first, then the developer's own in `~/.devbox/templates`; a name in both places
is the ADLC one. ADLC templates are created with ADLC's own `just new`; the
developer's are copied. `empty` creates a project with only git, a README and
ADLC's agent rules and skills. `ds new` then commits, runs `just setup`, and
starts the project.

## Project links, HTTP and HTTPS

With `DEVBOX_APPS_DOMAIN=devbox`, provision step `names` runs dnsmasq on the
Tailscale interface only (`devbox-dns`), answering `*.devbox` with the devbox's
Tailscale address, and Caddy on ports 80 and 443 as the developer
(`devbox-web`). `ds` writes the routes to `~/.devbox/state/caddy/Caddyfile`.

The tailnet must send lookups for the apps domain to the devbox (split DNS):
see [operator-guide.md](operator-guide.md#4-tailscale).

With `DEVBOX_APPS_TLS=internal`, every project, `devbox`, `dbs.devbox` and `artifacts.devbox` also
answer on HTTPS, signed by Caddy's own CA (`tls internal`, kept in
`~/.local/share/caddy`). HTTP keeps working and is not redirected, for phones.
`ds cert` prints the root certificate's path and the one-time import for
Windows, macOS and Firefox; `http://devbox/root.crt` serves it. Websockets
(Vite and Next.js live reload) pass through Caddy on both.

`ds route add <name> <target>` saves a route in `~/.devbox/state/routes.json`
(`{"<name>": "<target>"}`) and rewrites the same Caddyfile, so
`<name>.<apps domain>` forwards to the target with the same http/https rules
as a project. A target is a port (`5173`, forwarded to `127.0.0.1`) or
`host:port` (an IP address, `[IPv6]` or a host name; never a URL, so nothing
else reaches the Caddyfile). Names are DNS labels starting with a letter; a
name with a saved port, a project folder or a running project is refused, as
are `dbs`, `artifacts`, `devbox` and the host name. If a project later takes
a route's name, the project keeps the site and the route is left out of the
Caddyfile (Caddy rejects a file that names a site twice); `ds route ls` marks
it. Changes to `routes.json` and the Caddyfile happen under a `flock` on
`~/.devbox/state/routes.lock`, so concurrent commands (caves adds one route per
agent) never lose one. `ds route add` prints the link as the last line of
stdout; `ds route ls --json` prints `[{"name", "target", "url"}]` (`[]` when
there are none) and nothing else; caves reads both. `ds route rm` of a name
that doesn't exist succeeds. Without an apps domain or the `names` step,
`ds route add` and `rm` fail and say why.

## Artifacts

`ds artifact submit` copies an HTML file into `~/.devbox/artifacts`
(`<project>/<slug>.html`, plus `index.json` with each title and its created
and updated times; folder `0700`, files `0600`). Project and slug are
lowercase letters, digits and `-`, so neither can hold a path; the index is
written atomically under a `flock` on `.lock`, which the pages take shared to
read. Files over 20 MB are refused.

`ds serve` answers `artifacts.<apps domain>` from the same folder (Caddy
sends it there with `devbox` and `dbs.devbox`; `artifacts` is a reserved
project name, like `dbs`):

| Path | |
|---|---|
| `/` | every artifact, newest first; filter by project (`?project=`) and title |
| `/<project>/<slug>` | a top bar and the artifact in an iframe with `sandbox="allow-scripts allow-popups allow-forms"` |
| `/<project>/<slug>/raw` | the file, with `Content-Security-Policy: sandbox allow-scripts allow-popups allow-forms` and `nosniff` |

- **Writing is local only.** The pages accept only `GET` and `HEAD`; only
  `ds`, running as the developer, writes the folder. Caddy makes laptop
  requests come from `127.0.0.1`, so nothing trusts the client address.
- **Artifacts can't reach the devbox pages.** Without `allow-same-origin` an
  artifact runs in an opaque origin, in the viewer and when opened raw, so its
  scripts can't read the hub, other artifacts or other `.devbox` sites (nor
  use cookies or `localStorage`). Scripts from CDNs still load.

## After a reboot

`ds up` records the project in `~/.devbox/state/running.json`; `ds stop`
removes it. The `restore` component's user service runs `ds restore` at boot,
after waiting up to 60 seconds for Docker: it starts every recorded project
that isn't running and prints nothing when there's nothing to do. Logs:
`journalctl --user -u devbox-restore`. Docker Compose services come back on
their own when they have `restart: unless-stopped`.

## caves

The `caves-serve` component installs `~/.devbox/bin/devbox-caves`, the
`caves-serve` user service and the `caves-install` user service. Building
caves takes minutes, longer than an `after_apply` hook may run, so the hook
doesn't build it: its last command, `devbox-caves auto-install`, starts the
`caves-install` service (a oneshot running `devbox-caves install`, at nice
10, for at most an hour) and returns. Until caves is installed, the
`caves-serve` service's `ConditionPathExists` keeps it from starting; the
install starts it.

- `devbox-caves auto-install` starts the install only on a devbox with caves
  among its features (`/etc/devbox/features.env`, or `~/.devbox/state/features.env`
  from `ds setup <feature>`), while caves isn't installed or being
  installed, and once caves can be cloned: a clone already there, a
  repository git reaches without a prompt, or a GitHub repository with `gh`
  signed in. caves' repository is private, so on a new devbox the first
  `ds apply` (from `install.sh`) finds nobody signed in and only says so;
  `ds setup`'s caves step, after its GitHub one, starts it with
  `devbox-caves install --background`, without a question.
- The `caves-install` unit's `ConditionPathExists=!` skips it once caves is
  installed, so starting it again is harmless. `devbox-caves install` takes a
  lock (`~/.devbox/state/caves-install.lock`, `flock`), so one run at a time
  builds in the checkout.
- How it is going comes from systemd (`ActiveState`: `activating` while it
  runs, `failed` after a failure): `devbox-caves status` (a `ds doctor`
  check) says it before caves is installed, `ds status` adds a line, and
  `ds setup caves` says it rather than starting a second one. A failed one is
  started again by `ds setup caves`, or the next `ds apply` that changes the
  component.

- `devbox-caves install` clones caves into `~/.devbox/caves` (with `gh` when
  it is signed in, so a private repository works; otherwise with `git`, never
  prompting), moves it to `DEVBOX_CAVES_REF`, builds the sandbox image
  (`make sandbox-image`) and the binary, keeping their output in
  `~/.devbox/logs/caves-build.log`, and installs the binary only once both
  are built. It records the commit, the binary's sha256 and the image ID in
  `~/.devbox/state/caves.json`. `--from <checkout>` builds that checkout as it
  is; `--no-restart` leaves the service alone.
- `devbox-caves serve` starts `caves serve --repos ~/projects` with the
  developer's login and `DEVBOX_CAVES_OPERATORS` as operators,
  `--sandbox-share ~/.devbox/adlc`, and `--sandbox-memory` set to a quarter of
  the machine's memory, between 1 and 16 GiB. On a machine set up with
  `agent_cloud`, it also passes the agent roles and the region
  (`--aws-sandbox-role`, `--aws-read-only-role`, `--aws-region`), once it has
  checked the sandbox role can be assumed; each agent's sandbox then gets its
  own short-lived credentials.
- Stopping `caves-serve` (a restart, a reboot) sends SIGTERM to caves serve
  alone (`KillMode=mixed`): it stops its agents and removes their sandboxes
  itself, within 40 seconds. Whatever is left after
  `TimeoutStopSec=60` (an agent's processes, a `docker exec`) is killed.
- `ds d` groups containers labelled `caves.agent` by `caves.cave` (the cave's
  title; `caves` alone without it) between the compose projects and Other,
  and names each by `caves.title` and `caves.owner` (falling back to the
  container name). The labels are free text, so escape sequences, control
  characters and newlines are removed before they're shown.
- On the tailnet: unless `DEVBOX_CAVES_TAILSCALE=off`, `devbox-caves serve`
  waits up to 30 seconds for Tailscale to be up (the user's services can
  start first at boot; not when it waits for a login) and passes
  `--tailscale`, so caves also listens on the machine's tailnet address,
  port 7421, and takes each person there to be their Tailscale login
  (`tailscale whois`); tagged devices and unknown addresses are refused. It
  also passes `--tailscale-owner $USER` when the installed caves takes it:
  the other devices of the machine's own Tailscale login are the developer,
  an operator; a connection from the machine's own address is not. It
  writes the link, `http://<short tailnet name>:7421/` (`DEVBOX_CAVES_PORT`
  sets the port, here and on the tailnet), to
  `~/.devbox/state/caves-tailnet` (removed when caves starts without
  Tailscale), which the devbox page and `ds` show. `devbox-caves tailnet`
  (a `ds doctor` check) asks for the page there by that name.
- `ds notify --click <link>` gives a push the link tapping it opens (ntfy's
  `Click` header; http and https only). caves passes its web app's link on
  the tailnet, on the cave the push is about.
- `devbox-caves serve` also exports the model keys from `ds setup caves`
  (`~/.devbox/secrets/caves.env`; see [First login](#first-login-ds-setup)),
  and `devbox-caves aws-flags` prints the AWS flags it would pass, nothing
  when the roles can't be assumed.
- `devbox-caves status` (a `ds doctor` check) compares the installed binary and
  `caves-sandbox:dev` with what was recorded, so a binary or image rebuilt on
  its own is reported, and prints what is wrong on stdout, where `ds doctor`
  reads it.
- `devbox-caves sandbox-network` (a `ds doctor` check) starts a throwaway
  `caves-sandbox:dev` container on the network caves' sandboxes use
  (`caves-sandbox` once caves has made it, else Docker's `bridge`, as older
  caves used; another as its argument) and lists what answers: an IMDSv2
  token or credentials at 169.254.169.254, Tailscale's resolver
  (100.100.100.100), and every port this machine listens on (`ss -ltn`), at
  `host.docker.internal` (the Docker host) and at the machine's tailnet
  address. Its line names the network. It fails when anything answers, and
  says "not checked" without Docker or the image; it never pulls. What keeps
  a sandbox from each is in [Sandbox network](#sandbox-network).
- `devbox-caves prune`, run daily by the `caves-prune` timer (where caves is
  installed; `ds doctor` checks the timer is on), removes what caves and its
  checks leave behind, a line for each in
  `journalctl --user -u caves-prune`; `--dry-run` lists it and removes
  nothing:
  - `caves-sandbox:*` tags tagged over a day ago whose image no container
    (running or stopped) uses, never `caves-sandbox:dev` nor the
    `--sandbox-image` of a running `caves serve`;
  - dangling images, and Docker's build cache beyond
    `DEVBOX_CAVES_BUILD_CACHE_MAX` (default 10GB, `docker builder prune
    --max-used-space`); while an install runs (its lock is held), neither
    images nor the build cache;
  - the `caves-cache` volume when it is over `DEVBOX_CAVES_CACHE_MAX` (default
    10GB) and no container has it; the next sandbox makes it again, empty;
  - the developer's own folders in `/tmp` named `.tmp*` or `caves-*` and
    unchanged for a day, unless one of their processes has its working
    folder or an open file there, or a container mounts it.

  Nothing is forced: Docker refuses an image or volume a container uses.

## Sandbox network

caves runs every sandbox on its Docker network `caves-sandbox`, the bridge
`caves0`, with `enable_icc=false` so that sandboxes don't reach each other.
Provision step `sandboxnet` firewalls `caves0`:

| A sandbox reaching | is kept from it by |
|---|---|
| The instance's credentials (169.254.169.254) | The instance's metadata settings, IMDSv2 only and hop limit 1 (`infra/main.tf`); the firewall drops 169.254.0.0/16 too |
| This machine, at any of its addresses (ssh, Caddy, dev servers on 0.0.0.0) | The firewall: only replies to connections the machine made come in, which is how Caddy reaches an agent's dev server |
| Services on 127.0.0.1 | Their address |
| The tailnet, Tailscale's resolver 100.100.100.100 among it | The firewall: 100.64.0.0/10 and fd7a:115c:a1e0::/48 are dropped |
| The VPC, other containers, private networks | The firewall: 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, IPv6 ULA (fc00::/7), and multicast, link-local and reserved ranges are dropped |
| DNS | Allowed to the resolvers in `/run/systemd/resolve/resolv.conf` (the VPC's, 172.31.0.2 in the default VPC, which Docker gives containers) and the VPC resolver's other address, 169.254.169.253 |
| The internet | Nothing: package registries, GitHub and AWS's APIs stay open |

- `/usr/local/sbin/devbox-sandbox-firewall` (from
  `provision/sandbox-firewall.sh`) loads the rules as one nftables table,
  `inet devbox-sandbox`, replaced whole on every load; it touches no other
  table. `--print` shows the rules it would load, without root.
- It is a table of its own rather than rules in Docker's `DOCKER-USER`: in
  nftables a drop in any table is final, but an accept only ends the chain it
  is in. Tailscale's `ts-forward` chain accepts everything leaving on
  `tailscale0`, and comes before `DOCKER-USER` in `FORWARD` whenever
  tailscaled started after Docker, so `DOCKER-USER` would never see a
  sandbox's packets to the tailnet.
- `devbox-sandbox-firewall.service` loads it at boot, after the network is up
  (to read the resolver) and before Docker starts any container. Docker and
  Tailscale restarts leave the table alone. If the machine's resolver changes,
  `sudo systemctl restart devbox-sandbox-firewall` loads it again;
  `sudo nft list table inet devbox-sandbox` shows what is loaded.
- `inet` covers IPv6 too. Docker gives `caves0` no IPv6 here (the network is
  IPv4 only, and IPv6 is off inside its containers), but the same rules hold
  if it ever does.
- The rules key on `caves0`, so they hold whatever subnet Docker picks, and
  load before the network exists. Containers on other networks, the
  developer's own among them, are unaffected; so is a caves sandbox on
  `bridge`, as older caves made them.
- `scripts/e2e-sandbox-firewall.sh` shows the rules at work without root: a
  throwaway container with `NET_ADMIN` in its own network namespace only
  loads them on an interface it names `caves0`, beside chains that accept
  everything, and routes for a second one. Every address it should not reach
  answers before the rules are loaded, and none does after, while DNS, the
  internet and a connection to the sandbox's server still work.

## First login: `ds setup`

`ds setup [step]` reads the features from `/etc/devbox/features.env`
(`DEVBOX_FEATURES=…`, written once by cloud-init from `just new-devbox`;
`DEVBOX_ETC` moves it, for tests) and from the developer's own
`~/.devbox/state/features.env`, same format. The developer's file holds what
`ds setup` asked for where the machine's file is missing, and each feature
set up by name that the machine wasn't made with. Both are read with the
`devbox.env` parser, so a malformed file is an error, not "nothing on"; a
feature name this `ds` doesn't know (from a newer dsbox) is left out with a
warning. `internal/setup` decides the steps (GitHub always, first, since
`devbox-caves install` clones with `gh`; then one per feature, in a fixed
order) and `cmd/ds/setup.go` asks with `huh` and runs them. It needs a
terminal; `Ctrl-C` in a question stops and prints the summary so far.

| Step | Checks first | Runs, after a yes |
|---|---|---|
| `github`, `gitlab` | `gh` / `glab auth status` | `gh` / `glab auth login` on the terminal |
| `caves` | `~/.devbox/bin/caves` | `devbox-caves install`, then the model key (below) |
| `pushes` | the ntfy topic file | `ds notify setup`, in the same process |
| `adlc` | `~/.devbox/adlc` | nothing; `provision/user.sh` clones it |
| `agent-cloud` | `devbox-caves aws-flags` | nothing: it reports whether the agent roles can be assumed |
| `deploy-previews` | `devbox-caves aws-flags` | nothing: it reports whether caves gets the preview teardown role and ADLC's module |

The model key: the person picks a provider and types the key in a hidden
field. It is checked to be one line of printable ASCII (so it can't add a
second variable to the file) and the error never repeats it. `ds` writes it
itself, never through a command line, to `~/.devbox/secrets/caves.env` as
`<PROVIDER>_API_KEY=<key>` (the names caves reads, from caves'
`crates/uh-ai/src/env_api_keys.rs`), replacing that provider's line and
keeping the others. The folder is made `0700` and the file is a temporary
file created `0600` and renamed into place, so it is never readable by others,
even for a moment, and a crash leaves the old file or the new one.
`devbox-caves serve` reads it line by line (never `source`: a key is data,
not shell) and exports each `NAME=value` into caves' environment. If
`caves-serve` is running, `ds setup` offers to restart it (No is the
default). caves' own sign-ins (`/login`, kept in `~/.caves/auth.json`) are
only reported.

`ds notices` suggests `ds setup` once, on a devbox with
`/etc/devbox/features.env`; `~/.devbox/state/setup-suggested` records that
it did, or that `ds setup` ran. A component with `feature: <name>` in its
`component.yaml` (`caves-serve` has `feature: caves`) is left unchecked by
`ds doctor` where the features are known and that one is off.

## Memory guard

Provision step `memguard` installs earlyoom (`/etc/default/earlyoom`). At 4%
free memory and 10% free swap it stops the process with the highest score,
preferring dev servers and compilers (node, next-server, vite, esbuild, tsc,
go, cargo, rustc, python, java) and avoiding system services, Docker, Caddy,
tmux and `ds`. `ds doctor` says when it stopped something in the last 24 hours.

## Claude Code: bell, phone pushes and screenshots

The `claude` component installs `~/.claude/devbox.md`, which tells Claude Code
how the machine works, and adds one import line for it to the developer's
`~/.claude/CLAUDE.md`. It also merges two hooks into `~/.claude/settings.json`,
for `Stop` and for `Notification` (permission and input prompts), with jq
(`devbox-claude-hooks`); the developer's other settings and hooks stay.

- `ds notify bell` returns `{"terminalSequence":"\u0007"}`, so Claude Code
  rings the bell itself (hooks have no terminal). tmux passes bells on from any
  window (`bell-action any`), so the laptop's terminal can flash or mark the
  tab.
- `ds notify hook` (asynchronous) pushes to the phone through ntfy, but only
  once `ds notify setup` has saved a private topic in
  `~/.config/devbox/ntfy-topic`. A push is the project name and a fixed text,
  never code or prompts; at most one per 30 seconds per project, with a
  5-second timeout. Failures go to `~/.devbox/logs/notify.log`.
  `DEVBOX_NTFY_SERVER` points at a self-hosted ntfy server instead of ntfy.sh.

Screenshots: Claude Code over SSH can't read the laptop's clipboard, but it
reads image paths. `laptop/windows/devbox-paste.ps1` (Ctrl+Alt+V, set up by
`laptop/windows/install.ps1`) and `laptop/mac/devbox-paste.sh` upload the
clipboard image to `~/.devbox/inbox/` with scp and copy its full path. `ds
inbox` lists them; the daily update check and `ds inbox` delete those older
than 7 days.

`ds notify --title <title> <message>` sends a push by hand with that title;
without `--title` the title is the name of the folder it is sent from. caves
sends its pushes this way, titled `caves`.

## Troubleshooting

| Symptom | Where to look |
|---|---|
| Anything | `ds doctor`, then `ds doctor --fix` to reapply components |
| A `ds route` link answers "Nothing answers at …" | The target isn't listening (or the container moved to another address): `ds route ls`, then `ds route add` it again |
| `<project>.devbox` doesn't resolve | `tailscale dns status` on the devbox should list the apps domain; `systemctl status devbox-dns` |
| Link resolves but doesn't answer | `journalctl -u devbox-web -n 20`; `ds logs <project>` |
| `ds cert` says there is no certificate | Caddy creates it when it first serves HTTPS: `journalctl -u devbox-web -n 20` |
| Projects didn't come back after a reboot | `journalctl --user -u devbox-restore` |
| No update notices | `journalctl --user -u devbox-check-updates`; lingering must be on (`provision.sh --only linger`) |
| `ds update` refuses | Local changes in `~/.devbox/src`: commit or discard them |
| A process was killed | earlyoom; `ds doctor` reports it |
| A caves sandbox reaches this machine or the tailnet | `devbox-caves sandbox-network`; `systemctl status devbox-sandbox-firewall` (`provision.sh --only sandboxnet`) |
| A caves sandbox can't resolve names | The firewall allows DNS only to the resolvers it read at boot: `devbox-sandbox-firewall --print`, then `sudo systemctl restart devbox-sandbox-firewall` |
| Phone pushes don't arrive | `ds notify` shows whether they're on; `~/.devbox/logs/notify.log` |

## Publishing: GitHub or GitLab

`DEVBOX_FORGE` (the developer's own in `~/.devbox/config.env`, else the machine's in `config/devbox.env`) picks where `ds publish` creates a
project that has no `origin` yet: `github` (the default, also when unset) or
`gitlab`. Both use the developer's own logins (`gh`, `glab`); `ds doctor`
checks the ones the forge needs.

```sh
ds publish [name]          # push to origin; with none, create a private repo on the forge first
ds publish --github        # gitlab: mirror to GitHub without asking (--no-github: never)
ds publish --gitlab        # github: keep a copy on GitLab without asking (--no-gitlab: never)
ds mirrors                 # every GitHub mirror or GitLab copy, whether it's in sync, and a fix
```

`ds publish` works on the project you're in (or `name`). Whatever the forge,
an `origin` on github.com or on GitLab gets pushed to (every branch and tag),
as long as that forge's CLI is logged in; an `origin` anywhere else stops it
with how to move it.

With `github`:

- No `origin`: creates a private repo `<gh user>/<name>` (or reuses an empty
  one of that name; one with branches stops it), adds it as `origin` in the
  protocol `gh` is set to use, and pushes every branch and tag; `main`
  becomes the default branch. Then, if `glab` is logged in, it asks "Copy to
  GitLab? (y/N)". `--github` and `--no-github` are refused.
- Copy on GitLab: gitlab.com's free plan can't pull from GitHub, so the copy
  is kept by `git push`. `ds publish` creates a private project
  `<glab user>/<repo name>` described as `Copy of https://github.com/<repo>`
  (an existing one is used only if it's this repo's copy or is empty with no
  description), pushes every branch and tag to it, and adds it as a second
  push URL of `origin` (after GitHub's own). From then on every `git push`
  from that clone updates both, and `ds publish` pushes to both. Changes made
  on GitHub itself (a merged pull request, an edit on the website) reach GitLab
  with the next `git pull` and `git push`. No token is stored; it uses the
  `glab` login. To stop: `git remote set-url --delete --push origin <gitlab URL>`.

With `gitlab`, GitLab is the source of truth and GitHub an optional read-only
mirror:

- No `origin`: creates a private project in the developer's GitLab namespace (or reuses
  an empty one of that name; one with commits stops it), adds it as `origin`
  and pushes every branch and tag; `main` becomes the default branch. Then it
  asks "Mirror to GitHub? (y/N)" (not when `origin` is on GitHub already).
- Mirror: a private GitHub repo `<gh user>/<name>` (issues and wiki off,
  described as a mirror; an existing repo is used only if it's this
  project's mirror or has no branches), plus a GitLab push mirror of every
  branch with divergent refs overwritten. The mirror authenticates with the
  `gh` login's token (`gh auth token`), which only ever travels in the API
  request body. GitLab stores that token with the mirror, and it can reach
  every repo the developer's `gh` login can (scopes `repo`, `read:org` and often
  `workflow`); a fine-grained GitHub token limited to Contents write on the
  mirror repo is the safer choice. `ds publish` then syncs and waits up to 90s until GitHub has every local branch at
  its local commit (GitLab may run a requested sync minutes later, so the
  branches decide, not the mirror's timestamps).
- Reruns reuse the project, repo and mirror; a failed mirror is replaced
  with the current token, so `gh auth login` then `ds publish --github` fixes
  a rejected token. Without a terminal and without a flag it doesn't mirror.

gitlab.com allows a burst of 100 API requests per user, so `ds mirrors` doesn't
ask about every project: it lists the developer's GitHub repos (`gh`) and checks the GitLab
projects with a GitHub repo of the same name, a GitHub repo described as
`Mirror of <its GitLab URL>`, or a mirror seen before. A mirror to a renamed
repo, or on a group's project, is found once it's been seen (e.g. after
`ds publish --github`). With no GitHub repos (or no `gh` login) and no mirror
seen before, it doesn't ask GitLab at all.

The daily `devbox-check-updates` service also runs `ds check-mirrors`, which
writes `~/.devbox/state/mirrors.json`; `ds notices` then prints e.g.
`! mirror shop → GitHub failing since 2d → ds mirrors`. `ds publish` and
`ds mirrors` refresh the file too, so a fixed mirror stops the notice at once.
With `github`, `ds mirrors` and `ds check-mirrors` instead list the
developer's GitLab projects described as copies and compare their branches
with GitHub's (no `glab` login: nothing to check). A copy that differs gives
`! GitLab copy of shop differs from GitHub since 2d → ds mirrors`; `git pull`
then `git push` in the project fixes it. `ds doctor` checks the `glab` login
once a copy exists, and before that only says it's needed for copies.
