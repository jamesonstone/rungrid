---
kit_metadata_version: 1
artifact: "spec"
workflow_version: 3
phase: "validate"
feature:
  id: "0003"
  slug: "worktree-environment-preflight"
  dir: "0003-worktree-environment-preflight"
---
# SPEC

## PURPOSE

Flag a changed worktree direnv loader before starting workspace infrastructure
or replacing a running override.

## CONTEXT

Local workspace startup can run setup hooks before a service reaches direnv.
Rungrid already resolves overrides to repository and checkout paths. Kit owns
checksum enrollment and native direnv approval.

## REQUIREMENTS

For a user enrolled in Kit's worktree trust policy, check the resolved overrides
before lifecycle hooks or restart. Fail early on changed or missing loaders.
Existing workspaces without this policy keep their existing setup.

## ACCEPTED PLAN

Invoke Kit once for the resolved repository/checkout pairs before applying
startup or override changes. Recheck the selected checkout when a service
launches. On reuse, project the explicit flags onto the recorded override set
instead of checking declarations that only apply to a fresh runtime. Check
affected overrides before maintenance pauses their services.

## DECISIONS

Do not put approval checksums in manifests or give Rungrid a second trust
implementation. The optional Kit user-local policy enables the handoff. Key
the pair on the Git primary even when the manifest's original checkout is a
linked worktree.

## DISCOVERIES

A failed preflight belongs before lifecycle reconciliation that could clean up
an older runtime and before applying an override that could stop a service.

## VALIDATION

Lifecycle tests verify that a failed Kit check does not run `before_up`,
record an override, retire a stale runtime, stop affected services for
maintenance, clear an operator stop, acquire a tab session, or execute health
or service commands. Reuse tests cover a retained override alongside a new
flag and exclude explicitly cleared overrides from the preflight.

An isolated workspace using real Kit and direnv binaries rejected changed
bytes before its startup hook. Restoring the trusted loader
started the fixture service with its activated environment. The fixture then
shut down through Rungrid.

## OUTCOME

Rungrid now checks opted-in repository overrides at startup, override change,
start, maintenance pause, and actual service execution. The trust policy remains
user-local and optional.

## REPOSITORY MEMORY

The CLI specification and README describe when the preflight runs and how it
depends on Kit.
