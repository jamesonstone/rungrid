```text
██████╗ ██╗   ██╗███╗   ██╗ ██████╗ ██████╗ ██╗██████╗
██╔══██╗██║   ██║████╗  ██║██╔════╝ ██╔══██╗██║██╔══██╗
██████╔╝██║   ██║██╔██╗ ██║██║  ███╗██████╔╝██║██║  ██║
██╔══██╗██║   ██║██║╚██╗██║██║   ██║██╔══██╗██║██║  ██║
██║  ██║╚██████╔╝██║ ╚████║╚██████╔╝██║  ██║██║██████╔╝
╚═╝  ╚═╝ ╚═════╝ ╚═╝  ╚═══╝ ╚═════╝ ╚═╝  ╚═╝╚═╝╚═════╝

                         one workspace. truthful lifecycle.
```

Rungrid turns a multi-service development workspace into one observable,
controllable system. A portable `.rungrid.yaml` is compiled into a detached
Process Compose runtime and, on macOS, an ordered Warp workspace:

1. Overview — read-only Process Compose TUI and selectable logs.
2. Versions — live process, listener, branch, commit, and worktree state.
3. Service tabs — one exclusive lifecycle owner per tab-owned application.

<!-- BEGIN KIT-MANAGED README BADGES -->
[![Last commit](https://img.shields.io/github/last-commit/jamesonstone/rungrid)](https://github.com/jamesonstone/rungrid/commits) [![Open issues](https://img.shields.io/github/issues/jamesonstone/rungrid)](https://github.com/jamesonstone/rungrid/issues) [![Pull requests](https://img.shields.io/github/issues-pr/jamesonstone/rungrid)](https://github.com/jamesonstone/rungrid/pulls) [![CI](https://github.com/jamesonstone/rungrid/actions/workflows/ci.yml/badge.svg)](https://github.com/jamesonstone/rungrid/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/jamesonstone/rungrid)](https://github.com/jamesonstone/rungrid/releases)
<!-- END KIT-MANAGED README BADGES -->

## Requirements

- macOS with Warp and zsh for the graphical workspace;
- macOS or Linux for headless use; and
- Process Compose `>=1.120.0,<2.0.0`.

Repository maintenance additionally uses authenticated GitHub CLI metadata and
`lsof` for pull-request and process proof. Stale dirty-primary recovery through
`rungrid reconcile` also requires `gitleaks` before it can create a WIP commit.

Native and Compose services may add their own executable requirements. Run
`rungrid doctor` for a redacted, project-specific report.

## Quick start

Create a manifest with the guided onboarding flow:

```sh
rungrid init
rungrid plan
rungrid doctor
rungrid up
```

To hand workspace wiring to a coding agent, generate a self-contained brief
before or after initialization:

```sh
rungrid instructions . ../api ../web
# Exact alias:
rungrid agent-start . ../api ../web
```

The brief tells the agent how to inspect each repository, preserve its rules,
choose a portable common workspace root, model shared infrastructure and
tab-owned applications, validate the result, and keep `.rungrid.yaml` as the
single service inventory. Supplied paths are printed as data and are never
executed. The command does not require a manifest or mutate workspace state.

If Warp restarts and the workspace windows disappear, restore them without a
fresh start. Resume reuses the live runtime, restarts workspace services that
stopped without `rungrid stop`, and reopens only the missing windows:

```sh
rungrid resume
```

Headless operation uses the same lifecycle:

```sh
rungrid up --headless --no-open
rungrid status
rungrid session api
rungrid down
```

Keep every configured repository's local default branch current without
switching or rewriting active feature worktrees:

```sh
rungrid sync --dry-run
rungrid sync
```

Bring a running workspace up to date in place after pull requests merge,
without `rungrid down` and `rungrid up`. `update` fast-forwards each default
branch with the `sync` contract, then runs `go mod download`, `npm ci` (or the
pnpm/yarn equivalent), and each service's declared `refresh.steps` only when
their inputs changed since the last successful run. It restarts only the
running services those changes affect and leaves hot-reloading development
servers running unless their dependencies changed. Tab-owned services restart
through their live session, or through Process Compose when their session has
ended. Dirty, ahead, or diverged
checkouts are skipped with a reason. A second run with nothing new runs nothing
and restarts nothing:

```sh
rungrid update --dry-run
rungrid update
rungrid update --baseline   # adopt the current checkout as up to date
```

Preview and then reclaim clean linked worktrees whose pull requests merged and
whose remote branches were deleted:

```sh
rungrid worktrees prune --dry-run
rungrid worktrees prune
```

Select an existing linked worktree for one service, then start that service
from the selected checkout. Creating the worktree remains `git worktree add`
or Kit. The binding is project-local state, so two services in the same Git
repository can run from different registered checkouts. On a TTY, omit the
subcommand or arguments to pick from a numbered list:

```sh
rungrid worktrees
rungrid worktrees use
rungrid worktrees use api GH-12
rungrid worktrees use api --clear
```

To test an in-flight fix while the workspace runs, point a repository's
services at the worktree that holds it. Every managed service of that
repository switches together. Running workspace services restart through
`rungrid start` with the resource guard, logs, and `resume` intact, and nothing
else is touched. Revert with one command:

```sh
rungrid api GH-12                 # same as: rungrid override set api GH-12
rungrid api                       # TTY: action menu, then a worktree picker (newest first)
rungrid override list
rungrid override clear api
rungrid up --override api=~/worktrees/acme/api/GH-12
```

Overrides are runtime state. `resume` keeps them and `down` ends them. A
service's optional `worktree: GH-12` field in `.rungrid.yaml` or
`.rungrid.local.yaml` declares one: a fresh `up` applies it, and
`rungrid override sync` applies edited declarations to a running workspace
without changing its generation. Relative argv paths that leave the repository,
such as `../platform/tooling/run.sh`, are re-anchored to their original
location and reported, so the same helper script still runs.

Rungrid never copies or writes environment files for an override. Services that
run `direnv exec . …` pick up the override checkout's own `.env`/`.envrc`. The
calling workspace prepares that file (for example with its own `make env`) and
installs dependencies in the worktree. An operator who has enabled Kit's
`direnv-trust.json` policy gets checksum verification before startup hooks,
active override changes, and service starts or maintenance pauses that use
the override. Enrolled checkouts must be registered linked
worktrees on a branch. See [Kit's worktree direnv setup](https://github.com/jamesonstone/kit#trust-a-worktree-direnv-loader).
With Air or another file watcher as the service command, edits in the worktree
then hot-reload under Rungrid supervision.

Bring selected feature worktrees up to date, and optionally the default
branches too. On a TTY, `update` previews and confirms unless `--yes`:

```sh
rungrid worktrees update
rungrid worktrees update --dry-run
rungrid worktrees update --sync --yes
```

The prune command confirms removals interactively; automation must pass
`--yes`. Dirty, active, non-canonical, or unverifiable worktrees are preserved
with an exact reason. When Process Compose is active, authorized maintenance
appears in the Overview under the `maintenance` namespace with the same
lifecycle and logs.

Reconcile one physical clone, or recursively discover and reconcile every
clone beneath a directory, without changing manifest-scoped `rungrid sync`:

```sh
rungrid reconcile ~/src --dry-run --json
rungrid reconcile ~/src
```

The command discovers `origin`'s symbolic default branch, preserves recent or
process-active primary work, and applies the same native worktree cleanup proof.
Use `--include-submodules` to include submodule clones. High-trust agent mode is
available as `--agent`, `--agent=select`, `--agent=claude`, `--agent=warp`, or
`--agent=codex`; it delegates orchestration while requiring the native JSON dry
run and native apply command to remain the only mutation primitives.

Inside a Warp service tab, Ctrl-C stops that tab's service and returns to the
same managed zsh. Running the configured exact trigger, such as `make dev`,
restarts it. Other invocations of that executable pass through unchanged.

## Manifest

```yaml
api_version: rungrid/v1
kind: Workspace
project:
  name: Example Workspace
  slug: example-workspace
  id: example-workspace-k7m4q2
workspace:
  root: ..
repositories:
  api:
    path: api
    remote: origin
terminal:
  mode: warp
lifecycle:
  before_up:
    - name: prepare-database
      working_directory: control
      timeout: 2m
      run:
        argv: [docker, compose, up, --detach, --wait, database]
  after_down:
    - name: remove-infrastructure
      working_directory: control
      timeout: 2m
      run:
        argv: [docker, compose, down, --remove-orphans]
services:
  - name: database
    source: external
    activation: workspace
    external:
      command:
        argv: [database-ready, --quiet]
  - name: api
    repository: api
    source: native
    activation: tab
    working_directory: .
    run:
      argv: [go, run, ./cmd/server]
    terminal:
      trigger_argv: [make, dev]
    depends_on:
      database: running
    refresh:
      restart: changed
      watch: [cmd, internal, go.mod, go.sum]
      steps:
        - name: migrate
          run:
            argv: [make, migrate]
          watch: [migrations]
```

`workspace.root` is relative to the manifest directory and may include sibling
repositories. Optional logical `repositories` keep each service's working
directory, Compose files, and environment providers inside its owning source
root; services without `repository` retain the implicit `workspace` behavior.
One-shot lifecycle commands run in order around the supervised workspace and
remain recoverable after a failed startup or cleanup. Workspace-owned services
start during `up`; tab-owned services remain disabled in Process Compose until
an exclusive `rungrid session` owns them. External services are readiness
dependencies only and are never directly started or stopped by service
commands.

The optional per-service `refresh` block tunes `rungrid update`. `restart` is
`changed` (restart when a watched path, dependency, or step changed),
`dependencies` (restart only when dependencies were reinstalled, for
hot-reloading servers), or `never`. When omitted, Rungrid detects common
hot-reloading servers such as Expo, Metro, Vite, `next dev`, nodemon, and air
from `run.argv` and the `package.json` script it invokes. `watch` lists
service-relative paths or globs (`**` spans directories) and defaults to the
working directory, or to the Compose file for a Compose service.
`dependencies: none` disables Go and JavaScript install detection. Each step
runs with the service environment only when one of its watched paths changed.
Input fingerprints live in project state at `update/inputs.json`.

The complete product and safety contract is [CLI_SPEC.md](CLI_SPEC.md). Durable
implementation rationale lives in
[docs/specs/rungrid-v1/SPEC.md](docs/specs/rungrid-v1/SPEC.md), with repository
maintenance decisions in
[docs/specs/repository-maintenance/SPEC.md](docs/specs/repository-maintenance/SPEC.md),
filesystem reconciliation in
[docs/specs/repository-reconcile/SPEC.md](docs/specs/repository-reconcile/SPEC.md),
in-place workspace updates in
[docs/specs/0002-workspace-update/SPEC.md](docs/specs/0002-workspace-update/SPEC.md),
and repository overrides in
[docs/specs/worktree-overrides/SPEC.md](docs/specs/worktree-overrides/SPEC.md).

## Commands

Rungrid v1 provides `init`, `doctor`, `plan`, `generate`, `up`, `open`,
`attach`, `versions`, `status`, `logs`, `sync`, `update`, `reconcile`, `worktrees`,
`resume`, `session`, `start`, `stop`, `override` (and the `rungrid <service>
[worktree]` shortcut), `down`, `uninstall`, `config`, `instructions`
(alias `agent-start`), `completion`, and `version`. Every JSON-capable command
uses a `rungrid/output/v1` envelope.

`rungrid --help` and `rungrid help` present the workspace lifecycle, service
ownership model, and commands grouped by workflow. Interactive terminals use
the Rungrid color palette; redirected output is stable plain text. Use
`--no-color` or set `NO_COLOR` to suppress ANSI styling explicitly.

Generated files, runtime identity, locks, logs, and terminal ownership live in
project-scoped XDG state. Rungrid verifies ownership hashes, PID start identity,
and Unix-socket identity before lifecycle mutation. `uninstall` removes only
verified project-owned state and Warp Tab Configs.

A generation-scoped resource guard protects managed native and Compose process
trees from runaway CPU, memory, process, and thread growth. Its authority
requires the exact project, effective-manifest generation, Process Compose
runtime/socket identity, and process ancestry; names, paths, ports, manual
processes, and external services never grant termination authority. `rungrid
status` reports learned limits, incidents, restarts, and circuits, and
`rungrid start <service> --reset-resource-circuit` is the explicit recovery
action after a circuit opens.

## Development

```sh
make build
make run ARGS="version"
make install
make check
make release-snapshot
```

`make build` writes `./bin/rungrid` and links it as
`/usr/local/bin/rungrid`, matching the local command convention. Override
`PREFIX` to use another prefix, for example `make build PREFIX="$HOME/.local"`.
The link step requests administrator privileges only when the destination is
not writable, refuses to replace a regular file, and fails unless the final
symlink targets the just-built repository binary. `make run ARGS="..."`
executes the repository binary, and `make install` installs it with the active
Go toolchain. `make check` checks formatting, vets, runs unit/race and
dependency-license tests, verifies the specification sanitization contract,
and builds macOS/Linux targets without changing the global link.

## Maintainers

Maintained with 🪖 and ❤️ by [Jameson](https://github.com/jamesonstone)
(`jamesonstone`).
