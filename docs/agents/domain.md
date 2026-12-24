# Domain Docs

How the engineering skills should consume this repo's domain documentation when exploring the codebase.

## Before exploring, read these

- **`GLOSSARY.md`** at the repo root: the project's terms (Host, Source, Scope, Sync, Cache, Stale, Observation, Template and the Picker UI parts). This is a single-context repo, so there is no `GLOSSARY-MAP.md`.
- **`docs/adr/`**: read the ADRs that touch the area you are about to work in. File names are the titles; each starts with a `Status:` line.

If a file you expect is missing, proceed silently. The `/domain-modeling` skill creates glossary entries and ADRs lazily, when a term or decision is actually resolved.

## File structure

```
/
├── GLOSSARY.md
├── CODING_STANDARDS.md
├── docs/
│   ├── adr/                 ← numbered decisions: NNNN-short-title.md
│   └── agents/              ← how the skills use this repo (this file, issue-tracker.md, triage-labels.md)
├── cmd/hh/                  ← the binary's main
├── internal/                ← one package per concern (cli, config, syncer, cache, merge, search, picker, ...)
├── e2e/                     ← end-to-end tests that build and run the binary
├── scripts/                 ← smoke, demo and hook scripts
└── perf/                    ← the Performance Baseline
```

A new ADR takes the next number, starts with a title and a `Status:` line, and links the ADRs it amends or supersedes both ways.

## Use the glossary's vocabulary

When your output names a domain concept (in an issue title, a refactor proposal, a hypothesis, a test name), use the term as defined in `GLOSSARY.md`. Don't drift to synonyms the glossary explicitly avoids. `CODING_STANDARDS.md` lists the few places the code sanctions a collision with an Avoid term.

If the concept you need isn't in the glossary yet, that's a signal: either you're inventing language the project doesn't use (reconsider) or there's a real gap (note it for `/domain-modeling`).

## Flag ADR conflicts

If your output contradicts an existing ADR, surface it explicitly rather than silently overriding:

> _Contradicts ADR 0008 (Source order decides precedence), but worth reopening because…_
