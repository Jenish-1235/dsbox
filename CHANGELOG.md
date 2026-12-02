# Changelog

## Unreleased

- Stopping or restarting caves (`caves-serve`) lets caves serve stop its
  agents and remove their sandboxes first; what is left after 60 seconds is
  killed.
- `devbox-caves prune`, daily from the `caves-prune` timer: removes unused
  caves sandbox images, dangling images, the build cache and the sandboxes'
  cache volume beyond 10GB, and stale test folders in `/tmp`; `--dry-run`
  lists what it would remove.
- `ds update` also fast-forwards ADLC (`~/.devbox/adlc`), which only
  provisioning updated before; it keeps local commits and changes, and says
  when it can't.
- `devbox-caves install` also builds caves' React web app (`make web`, which
  needs Node on PATH) when the caves being installed has one.
- First public release of dsbox, under the MIT licence.
- Artifact hub at `https://artifacts.devbox`: `ds artifact submit <file.html>
  --title "…"` keeps a self-contained HTML artifact (design doc, report,
  dashboard) from any project, and `ds artifact ls`, `url` and `rm` manage
  them. The page lists them newest first with project and text filters, and
  shows each in a sandbox. Claude Code is told to submit finished artifacts and
  reply with the link.
- `infra/`: OpenTofu for one devbox per workspace, with per-devbox values and
  state in a private ops folder (`$DEVBOX_OPS`, default `.ops/`).
- `just state-backup <env>` (also run by `just infra-apply`): copies the state
  to a private, versioned S3 bucket in the devbox's account, as Glacier
  Instant Retrieval.
- `ds publish --gitlab` (DEVBOX_FORGE=github): keeps a copy of a GitHub
  project on GitLab, updated by every `git push` (a second push URL on
  origin). Developers logged in to GitLab are asked; `ds mirrors`, the daily
  check and `ds doctor` cover copies too.
- `dsbox-setup` agent skill for Claude Code: guides creating, provisioning and
  connecting a devbox from this repository.
- `provision/`: idempotent machine setup with `--check`; `--user` names the
  developer's account on a fresh machine.
- `ds`: projects from templates with stable ports and `<project>.devbox` links
  (HTTP and HTTPS), a Docker view (`ds d`), publishing to GitHub or GitLab
  (`DEVBOX_FORGE`, per developer in `~/.devbox/config.env`), update, rollback,
  doctor, status, config and cheatsheet.
- Restore of dev servers after a reboot, a memory guard (earlyoom), a daily
  update check that only prints a notice, and nightly data disk snapshots.
- Claude Code support: terminal bell and ntfy phone pushes when it finishes or
  waits, and screenshot paste helpers for Windows and macOS.
- Documentation: user, laptop, operator and internals guides.
- Project commands (`ds ls`, `up`, `logs`, …) reject flags they don't take
  instead of ignoring them.
- `ds ls --json`: every project as JSON (name, running, url), for programs
  such as caves.
- caves on the devbox (`caves-serve` component): `devbox-caves install` builds
  caves and its sandbox image from one commit and runs them as a user service
  on 127.0.0.1:7421, with the projects, ADLC and a memory limit set for the
  machine; `ds doctor` checks it.
- `ds notify --title <title> <message>`: a push by hand with a title of its own,
  for programs such as caves that send from elsewhere than a project folder.
- `ds route add <name> <target>`: a `<name>.devbox` link (http and https) to
  any port or `host:port`, such as a Docker container, not only a project;
  `ds route rm` and `ds route ls [--json]`. Routes survive reboots; caves uses
  them for agents' previews.
- `ds d` groups caves agents' containers by cave (`caves: <cave>`), each named
  by the agent's title and owner; older caves agents are under `caves`.
- `agent_cloud` (off by default): agents on the devbox get AWS through two
  roles from ADLC's policies (read-only; create and change, never delete) and a
  VPC of their own in the same account. The instance role may assume only them.
- caves on a machine with `agent_cloud`: `devbox-caves serve` passes the agent
  roles and region, so each agent's sandbox gets AWS credentials of its own.
- `agent_cloud` lets caves show operators what each agent did and cost in AWS:
  the read-only role may list resources by tag (`tag:GetResources`), and the
  instance role may read Cost Explorer (`ce:GetCostAndUsage`,
  `ce:ListCostAllocationTags`). Spend splits by agent once the account's owner
  activates `caves:agent` as a cost-allocation tag in the Billing console.
- `just new-devbox`: asks about a new devbox (its name, the developer's user
  name, the AWS profile and region, the alert email, the size, a budget and
  the features), checks the profile with `aws sts get-caller-identity`, writes
  `$DEVBOX_OPS/envs/<name>.tfvars` (an existing one only after a yes), plans,
  and applies only after a yes (No is the default). No keys are asked or
  written. `--no-input` takes the answers from flags, for scripts, and never
  applies.
- `features` in the tfvars (`caves`, `adlc` and `pushes` by default; also
  `gitlab`, and `deploy-previews`, which needs `agent_cloud`): written to
  `/etc/devbox/features.env` on first boot, for the devbox's own setup.
- `agent_vpc_cidr` refuses ranges AWS can't take: IPv4, `/16` to `/24`,
  written from its network address.
- The memory guard (earlyoom) no longer stops caves: its server and each agent's
  loop are avoided like the machine's own services.
- `ds setup [step]`: the devbox half of the interactive setup. At first login
  (suggested once in a new terminal) and any time after, it signs in to
  GitHub, and for the features in `/etc/devbox/features.env` only: GitLab,
  caves (`devbox-caves install`, and a model API key typed hidden into
  `~/.devbox/secrets/caves.env`, 0600, which `devbox-caves serve` passes to
  caves), phone pushes (`ds notify setup`) and ADLC; it reports on agent cloud
  access and deploy previews. Each step can be left for later; it ends with a
  summary. `ds setup <step>` does one, also for a feature the devbox wasn't
  made with. Without the features file it asks which to set up.
- `ds doctor` leaves caves unchecked on a devbox without the caves feature
  (`feature:` in a component's `component.yaml`).
- `devbox-caves aws-flags`: the AWS flags `devbox-caves serve` passes, nothing
  when the agent roles can't be assumed.
- `ds doctor` checks that caves' sandboxes reach neither the instance's AWS
  credentials, the tailnet nor the machine's own services
  (`devbox-caves sandbox-network`, also run alone), and shows the line a
  component check prints.
- Provision step `sandboxnet`: a firewall on `caves0`, the bridge of caves'
  Docker network `caves-sandbox`, keeps its sandboxes from this machine, the
  tailnet, the VPC and other private networks; they reach the internet and
  the VPC's DNS. Loaded at boot before Docker starts (`devbox-sandbox-firewall`,
  an nftables table of its own). `devbox-caves sandbox-network` checks
  `caves-sandbox` once it exists, and names the network it checked.
- Deploy previews (`deploy-previews` in `features`, with `agent_cloud`):
  `infra/previews.tf` makes what every preview shares, none of it billed by
  the hour: an ECS cluster, an image repository (replaced images expire after
  a day, at most 30 kept), a log group kept three days, the role a preview's
  task pulls and logs with, ECS's service-linked role, and
  `<hostname>-<owner>-agent-preview-teardown`, the role the devbox removes
  previews with (ADLC's `preview-teardown.json`: only services and security
  groups tagged with this devbox and a `caves:preview`, in the agents' VPC).
  `devbox-caves aws-flags` passes it to caves with ADLC's `fargate-preview`
  module; the toolchain has OpenTofu (`tofu`), which caves applies previews
  with. A running preview costs about $0.018 an hour in ap-south-1 (Fargate,
  a quarter vCPU and half a GB, and its public IPv4 address).
- caves installs itself on a devbox made with it: `ds apply` (from
  `install.sh`) starts the new `caves-install` user service, which runs
  `devbox-caves install` in the background and then starts caves, once
  caves' private repository can be cloned; on a new devbox that is right
  after `ds setup`'s GitHub sign-in, whose caves step now starts the install
  instead of asking. `ds status`, `ds doctor` and `ds setup` say while it
  runs or how it failed; the build's output is kept in
  `~/.devbox/logs/caves-build.log`. `devbox-caves install` runs one at a
  time, clones with `git` when `gh` is signed out, and never prompts for a
  password.
- caves on the tailnet: `devbox-caves serve` starts caves with `--tailscale`
  (and `--tailscale-owner`, where caves takes it) once Tailscale is up, so
  its web app is at `http://devbox:7421` from the laptop and the phone, where
  each person is their Tailscale login and the devbox's own Tailscale
  account is its developer. Linked at the top of `http://devbox` and under
  the projects in `ds`; `ds doctor` checks it answers there.
  `DEVBOX_CAVES_TAILSCALE=off` keeps it on the machine only.
- `ds notify --click <link>`: tapping the push opens the link; caves' pushes
  open the cave they are about.
