# OpsForge: rules of work

OpsForge is a local-first engine that lets an AI system propose infrastructure
and file changes. Nothing runs until a person approves it in their own terminal.
The engine holds no AI.

Read `BUILD.md` first: it has the state of each step and what to do next. The
plan is `opsforge-roadmap.md`. It is the only plan.

## Rules

- Propose a plan for each substantial change, then wait for approval. The
  approved roadmap covers the steps and design written in it.
- No commit, push or merge without the owner's authorization. Push, publish and
  GitHub changes always ask.
- Every change starts from an issue and updates `docs/` in the same pull request.
- Small, testable steps. Simple solutions. A new dependency needs a written
  reason in `docs/decisions/`.
- Never claim a feature works unless it has been tested. Report what was not
  tested.
- Official documentation for tool behaviour; record versions; invent no options.
- Root causes, not patches. Fail closed.
- Review each change for concurrency, injection, secrets and resource leaks.
- Tests never use real cloud credentials.
- Each report: what changed, files, why, tests and results, limits, remaining
  work, next step.
- Write all code new. Do not open, copy or modify the old OpsForge repositories.
- Do not install system software, use sudo or touch real cloud accounts without
  asking. Never ask for a password or secret.

## Check

    sh scripts/verify.sh

## Boundaries that tests enforce

- `internal/mcp`, `internal/console`, `sdk` and `internal/intake` never import
  `internal/approver`, `internal/execution` or `internal/signing`.
- No flag, variable or tool approves (S1).
