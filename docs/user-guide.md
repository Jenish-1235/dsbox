# Using a devbox

A devbox is a Linux machine in AWS that does the heavy work: code, Docker,
builds and agents run there. The laptop only shows things: the terminal, the
editor and the browser. Closing the laptop doesn't stop anything running on the
devbox.

Quick reference: `ds cheat` in the terminal, or `http://devbox/` in the
browser. Setting up a laptop for the first time: [laptop-setup.md](laptop-setup.md).

## The machine

The operator chooses the size. The defaults:

| | |
|---|---|
| Size | 4 vCPU, 32 GiB RAM (`r7i.xlarge`, x86); `m7i.xlarge` has 16 GiB |
| Disk | 500 GB for home and Docker, snapshotted every night (7 kept), plus a 50 GB OS disk |
| OS | Ubuntu 24.04, security updates installed automatically every day |
| Reachable | Only from the developer's own Tailscale devices (laptop, phone). Nothing is open to the internet |

## Connecting

- **Terminal:** `ssh devbox`, or a terminal profile that runs
  `ssh -t devbox "tmux new -A -s main"` to open the tmux workspace directly.
- **Cursor or VS Code:** Remote-SSH to `devbox`. Files and processes stay on
  the devbox; the editor feels local.
- **Browser, Postman, database tools and phone:** project links (below).
  Tailscale has to be on.

## First login: `ds setup`

`ds setup` signs you in and sets up what this devbox was made with (the
features the operator chose with `just new-devbox`, in
`/etc/devbox/features.env`). A new devbox suggests it once, in the first
terminal. Each step says what it does and can be left for later; what is set
up already is said and skipped, so it can be run again at any time.

| Step | When | What it does |
|---|---|---|
| GitHub | always | `gh auth login`, unless `gh auth status` says signed in |
| GitLab | `gitlab` | the same with `glab` |
| caves | `caves` | starts caves' install in the background if it isn't installed and isn't being installed (no question; the steps after it go on meanwhile), then a model sign-in: an API key you type (hidden), or later |
| Phone pushes | `pushes` | `ds notify setup`, unless pushes are on |
| ADLC | `adlc` | checks `~/.devbox/adlc` is there |
| Agent cloud access | `agent-cloud` | says whether caves gives agents their AWS roles (made with the machine) |
| Deploy previews | `deploy-previews` | says whether caves deploys previews (made with the machine) |

- It ends with a summary: what is set, what was left, and `ds setup <step>`
  to come back to one (`github`, `gitlab`, `caves`, `pushes`, `adlc`,
  `agent-cloud`, `deploy-previews`).
- `ds setup <step>` works for a feature the devbox wasn't made with too
  (`ds setup gitlab`); from then on `ds setup` and `ds doctor` count it as on.
- On a devbox made before `just new-devbox` there is no features file: the
  first `ds setup` asks which features to set up (caves, ADLC and phone
  pushes on, GitLab off) and remembers the answer.
- A key typed for caves goes to `~/.devbox/secrets/caves.env`, which only you
  can read, and nowhere else: not the screen, a log, or the repository. caves
  reads it when it starts; `ds setup` offers to restart it (agents running
  then stop), and otherwise it's used from caves' next start. To sign in
  later: `ds setup caves`, or `/login` in caves, which also takes a Claude or
  ChatGPT subscription in the browser.
- `Ctrl-C` in a question stops there and shows what was done.

## Projects: `ds`

| Command | |
|---|---|
| `ds` | projects and their links |
| `ds new` | pick a template and a name; the project is created and started |
| `ds new <template> <name>` | the same, without the questions: template copied, git repo, `just setup`, started, link printed |
| `ds templates` | the templates, for example `nextjs`, `react-vite`, `ddd-golang`, and `empty` |
| `ds up [name]` | start it (inside the project folder, no name needed) and print its link |
| `ds stop [name]` | stop it, and keep it stopped after a reboot |
| `ds logs [name] -f` | follow its output |
| `ds attach [name]` | open its window, e.g. to use Vite's shortcuts; `Ctrl-b d` leaves it running |
| `ds url [name]` | print its link |
| `ds restore` | start every project that was running before a reboot (runs by itself at boot) |
| `ds publish [name]` | put the project on GitHub or GitLab as a new private repository |

- Projects live in `~/projects`. Servers run in the background (tmux session
  `dev`) and keep running when the laptop is closed.
- Each project keeps the same port, so its link never changes.
- A project that didn't come from a template still works. `ds up` detects
  Node (pnpm, npm, bun or yarn), Vite, Next.js, Docker Compose, FastAPI,
  Django, Go and Rust. For anything else, put the start command in a `.devrc`
  file in the project, for example `pnpm dev --port $PORT --host 0.0.0.0`.
  The server must listen on `$PORT` and `0.0.0.0`.
- Projects started with `ds up` start again by themselves after a reboot;
  `ds stop` keeps one stopped.

## Links: no ports to remember

| Link | What |
|---|---|
| `https://<project>.devbox` | the app, in the browser, Postman or on a phone (`http://` works too) |
| `http://devbox/` | every project, running or stopped, plus the cheatsheet |
| `http://dbs.devbox/` | running databases, grouped by project, with connection strings to copy |
| `http://artifacts.devbox/` | HTML artifacts (design docs, reports, dashboards) from every project |
| `devbox:<port>` | databases and other Docker services, e.g. `devbox:5432` in DBeaver or TablePlus |

- Type the trailing `/` the first time (`shop.devbox/`) so the browser doesn't
  search for it.
- A project that isn't running answers with how to start it. An unknown name
  points to `http://devbox/`.
- HTTPS links need the devbox's certificate trusted once per laptop: `ds cert`
  shows how. Phones can keep using `http://`.

### A link to anything else: `ds route`

A server `ds up` didn't start (a one-off `python3 -m http.server`, a tool
listening on its own port) or a Docker container can have a link too:

```sh
ds route add preview 5173              # https://preview.devbox → port 5173 here
ds route add api-v2 172.17.0.5:8000    # → a container's address
ds route ls                            # every route (--json for programs)
ds route rm preview                    # remove it
```

- `ds route add` prints the link as its last line. Adding a name again
  replaces its target.
- The name is lowercase letters, digits and `-`, starting with a letter (at
  most 63 characters). A project's name and the devbox's own (`dbs`,
  `artifacts`, `devbox`) are refused.
- Routes stay until `ds route rm`, through reboots. A route whose target
  isn't answering says so instead of an error page.
- caves uses routes to give each agent's preview a link.

## Artifacts: `ds artifact`

`https://artifacts.devbox` collects the HTML artifacts that you and Claude
make in any project: design docs, reports, dashboards, diagrams. It lists
them newest first, with a project picker and a title filter, and works on a
phone.

```sh
ds artifact submit report.html --title "Load test report"   # prints its link
ds artifact submit out/x.html --title "…" --slug load-test --project shop
ds artifact ls                       # every artifact, newest first
ds artifact url shop/load-test       # print its link
ds artifact rm shop/load-test        # delete it
```

- The project is the one you're in (like `ds up`); the slug is the file name
  (`Load Test.html` → `load-test`). Submitting the same project and slug again
  replaces it and moves it to the top.
- An artifact is one self-contained `.html` file of at most 20 MB: inline CSS
  and JS, or CDN links pinned to a version. Images and scripts next to it on
  disk aren't copied.
- Claude Code submits finished design docs, reports and dashboards by itself
  and replies with the link. Their sources (e.g. Markdown) stay in the
  project.
- Each artifact opens under a slim bar (back, title, project, open raw) in a
  sandbox: its scripts run, but can't reach the hub or other devbox pages,
  and can't use cookies or `localStorage`.
- Only commands on the devbox can add or delete artifacts; the page only
  shows them. They're kept in `~/.devbox/artifacts` and survive reboots and
  updates.

## Docker: `ds d`

`ds d` (or `ds docker`) shows containers grouped by project. caves agents'
containers are grouped by cave (`caves: checkout redesign`), each row named
by the agent's title and owner (`fixer (ana)`); agents from older caves are
under `caves` with their container name. Logs, shell, restart, stop and start
work on them as on any container; `P` (compose actions) doesn't apply.

| Key | |
|---|---|
| `enter` | logs |
| `s` | a shell in the container |
| `r` / `x` / `u` | restart / stop / start |
| `c` | copy a database connection string, for DBeaver or `.env` |
| `P` | actions for the whole project |
| `/` | filter |
| `2` | disk use, with pruning |
| `?` | every key |

`lzd` (lazydocker) is the raw view of every container, with logs and stats.

## Templates and ADLC

Templates come from [ADLC](https://github.com/Jenish-1235/adlc), a set of
agent rules, language standards, skills and project templates. The devbox
keeps a copy in `~/.devbox/adlc`. Personal templates go in
`~/.devbox/templates/<name>/`; `ds new` copies them.

- Template projects have `just` recipes: `just setup`, `just dev`,
  `just test`, `just lint`, `just up` / `just down` (local databases).
  `just --list` shows them.
- Agents in a template project read `AGENTS.md`, which points to ADLC's
  policies, standards and skills, so they write code to the same standard.
- Database ports in compose files come from variables
  (`DB_PORT=5433 just up`), so projects don't clash.

## Publishing

`ds publish` in a project (or `ds publish <name>`) creates a private
repository and pushes the project to it. `DEVBOX_FORGE` decides where:
`github` (the default) uses the `gh` login and, if you're logged in to
GitLab, can also keep a copy there that every `git push` updates; `gitlab`
uses the `glab` login and can also mirror the project to GitHub. `ds mirrors`
shows whether the copies are in sync. To choose for yourself, put
`DEVBOX_FORGE=gitlab` (or `github`) in `~/.devbox/config.env`; `ds config`
shows the setting in effect. Log in to `gh` (and
`glab`, for GitLab) once first: see [laptop-setup.md](laptop-setup.md#7-logins-on-the-devbox).

## Claude Code

- `claude` knows this machine. It runs apps with `ds up` and replies with the
  link, submits finished HTML artifacts with `ds artifact submit`, keeps
  servers listening where the laptop can reach them, follows ADLC in template
  projects, and asks before using `sudo`.
- `~/.claude/CLAUDE.md` belongs to the developer. The devbox only adds one
  import line for its own guide.
- When Claude finishes or waits for input, the terminal bell rings, from any
  tmux window.
- `ds notify setup` adds a phone push through the ntfy app. A push contains the
  project name and a fixed text, never code or prompts, at most once per 30
  seconds per project. `ds notify off` stops pushes; the bell stays.
- Screenshots: a helper on the laptop uploads the clipboard image and copies
  its path, which Claude can read. `ds inbox` lists what arrived; files are
  kept 7 days. Set-up: [laptop-setup.md](laptop-setup.md#9-screenshots-for-claude-code).

## caves: agents in a shared room

[caves](https://github.com/Sauhard74/caves) runs cloud agents on the devbox,
each in its own Docker sandbox, in a room you share with a code. It keeps
working when the laptop closes.

- On a devbox made with caves, it installs itself: the sandbox image and a
  Rust build, a few minutes in the background, then it starts. caves'
  repository is private, so the install waits for your GitHub sign-in: when
  `install.sh` finds you signed in it starts right away, otherwise `ds setup`
  starts it right after you sign in (`ds setup caves` any time). `ds status` and
  `ds doctor` say while it runs or if it failed;
  `journalctl --user -u caves-install -f` follows it, and the build's output
  is kept in `~/.devbox/logs/caves-build.log`.
- `devbox-caves install` builds caves and its sandbox image and starts it, in
  the terminal; run it again to update. `DEVBOX_CAVES_REF` in
  `~/.devbox/config.env` picks a branch or tag (default `main`). One install
  runs at a time.
- Its web app is on your tailnet at `http://devbox:7421`, linked at the top of
  `http://devbox` and under your projects in `ds`: open it on the laptop or
  the phone. There you are your Tailscale login, with no name to type, and
  your own devices (the laptop and phone signed in to the devbox's Tailscale
  account) are you, the devbox's user. Someone else your tailnet lets reach
  the devbox comes in as their own login and can't run your projects;
  tagged devices are refused. `DEVBOX_CAVES_TAILSCALE=off` in
  `~/.devbox/config.env` keeps it on the devbox only; then either `ssh devbox`
  and run `caves`, or `ssh -L 7421:127.0.0.1:7421 devbox` and open
  `http://localhost:7421`.
- Phone pushes from caves (a card waiting, someone at the door, an agent
  done) open that cave in the web app when tapped.
- Agents can work on your projects in `~/projects`. Their code runs in a
  container with a quarter of the machine's memory, and ADLC's rules and skills
  are there read-only. With agent cloud access (`agent_cloud`), each agent also
  gets AWS credentials of its own: it can create and change, never delete, in
  the agents' VPC, and the account's audit trail names the agent.
- Whoever you are in caves can start and stop the machine's projects from it if
  that name is your login, or is listed in `DEVBOX_CAVES_OPERATORS`
  (comma-separated) in `~/.devbox/config.env`.
- `ds doctor` checks that it runs, that it answers on the tailnet, that caves
  and its sandbox image were built together, and that a sandbox reaches neither the machine's AWS
  credentials, the tailnet nor the machine's own services, on a devbox with
  caves among its features. `devbox-caves sandbox-network` runs that last
  check alone and lists what a sandbox reaches. A firewall on caves' network
  keeps sandboxes to the internet and DNS; a devbox provisioned before it
  needs `sudo ~/.devbox/src/provision/provision.sh --only sandboxnet` once.
- `ds d` shows the agents' containers grouped by cave, with each agent's
  title and owner.
- Once a day, `devbox-caves prune` removes what caves and its checks leave
  behind: sandbox images nothing uses, Docker's build cache beyond 10GB, the
  sandboxes' shared cache beyond 10GB, and your test folders in `/tmp` that
  haven't changed for a day. It never touches a running container or anything
  in use. `devbox-caves prune --dry-run` shows what it would remove;
  `journalctl --user -u caves-prune` what it did.

## Terminal

| Keys | |
|---|---|
| `t` | the tmux workspace; `Ctrl-b d` leaves it running |
| `Ctrl-b \|` / `Ctrl-b -` | split the screen |
| `Ctrl-R` | search every command run before |
| type + `↑` | find earlier commands that start with what was typed |
| `z <folder>` | jump to a folder visited before |
| `p` | go to `~/projects` |
| `lg` | git (lazygit) |
| `lzd` | Docker (lazydocker): containers, logs, stats |
| `ports` | what's listening, and which program |
| `ll`, `lt`, `gs`, `gl`, `dc`, `dps` | file list, tree, git status, git log, docker compose, docker ps |

New terminals show one status line (RAM, disk, uptime, running apps with links)
and a tip. Tips about new features show once, marked `new:`.

Personal shell changes go in `~/.zshrc.local` and `~/.tmux.conf.local`.
Updates never touch those two files.

## Tools installed

Node (LTS) with pnpm and bun, Python 3.13 with uv, Go, Rust, Docker with
Compose and Buildx, just, gitleaks, golangci-lint, git, glab, gh, Claude Code,
lazygit, lazydocker, ripgrep, fd, fzf, jq, btop and tmux. Language versions
come from mise; a project can pin its own in `mise.toml`.

## Keeping it healthy

| Command | |
|---|---|
| `ds doctor` | checks everything (tools, files, disk, swap, Docker, Tailscale, logins, background jobs) and says how to fix each problem; `--fix` reapplies the devbox files |
| `ds update` | installs the latest devbox improvements and ADLC's latest rules, skills and templates (your own changes in `~/.devbox/adlc` are kept). New terminals show a notice when one is ready |
| `ds rollback` | undoes the last update |
| `ds status` | version, updates and health in a few lines |
| `ds config` | the machine settings |
| `ds diff` | how the devbox-managed files differ from the shipped versions |

Running in the background:

- **daily update check:** a notice only; nothing installs on its own;
- **security updates** from Ubuntu, every day;
- **nightly disk snapshots;**
- **project restore** after a reboot;
- **memory guard:** when memory runs out, earlyoom stops the biggest dev server
  or compiler instead of letting the machine freeze; `ds doctor` reports it;
- **the project-link services:** `devbox-web` (Caddy) and `devbox-dns`;
- **Docker,** with container logs capped so they can't fill the disk.

## Where things live

| Path | |
|---|---|
| `~/projects` | projects |
| `~/.devbox` | everything that runs the devbox: `ds`, the ADLC copy, state, logs, backups. **Don't delete it.** |
| `~/.devbox/backups` | copies of any file an update replaced |
| `~/.devbox/templates` | personal project templates |
| `~/.devbox/inbox` | screenshots from the laptop |
| `~/.devbox/artifacts` | artifacts from `ds artifact submit` |
| `/etc/devbox/devbox.env` | machine settings (`ds config` shows them) |
| `/etc/devbox/features.env` | the features the devbox was made with (`ds setup` reads it) |
| `~/.devbox/secrets/caves.env` | model keys for caves from `ds setup caves`; only you can read it |
