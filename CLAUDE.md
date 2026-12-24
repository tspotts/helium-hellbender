## Agent skills

- Issues: GitHub Issues (`tspotts/helium-hellbender`) via `gh`. See `docs/agents/issue-tracker.md`.
- Triage labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.
- Domain docs: one `GLOSSARY.md` and `docs/adr/` at the root. See `docs/agents/domain.md`.

## Communication

Respond in ISO 24495-1:2023 plain language in chat replies. Keep all technical detail; cut padding.

## Rules

- Run `just check` before pushing (`just --list` shows the other recipes). `just smoke` uses live credentials: only on request.
- Coding rules: `CODING_STANDARDS.md`.
- Recording demos is slow: name them (`just demos "melt drip"`). Never run bare `just demos` or `just demos-all` for a new or changed demo. Afterwards run `git status` and `git restore` any image you did not mean to change.
