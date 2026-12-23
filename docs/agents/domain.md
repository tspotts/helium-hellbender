# Domain Docs

How the engineering skills should consume this repo's domain documentation when exploring the codebase.

## Before exploring, read these

- **`GLOSSARY.md`** at the repo root: the project's terms (Host, Source, Scope, Sync, Cache, Stale, Observation, Template and the Picker UI parts). This is a single-context repo, so there is no `GLOSSARY-MAP.md`.
- **`docs/adr/`**: read the ADRs that touch the area you are about to work in. Each starts with a `Status:` line. They are:

| ADR | Decision |
| --- | --- |
| [0001](../adr/0001-hand-written-shell-completion.md) | Hand-written shell completion, no CLI framework |
| [0002](../adr/0002-native-chef-source-no-knife.md) | The Chef Source queries the Chef Server directly, no `knife` |
| [0003](../adr/0003-native-gcp-credentials-no-gcloud.md) | The GCP Source reads Application Default Credentials itself, no `gcloud` |
| [0004](../adr/0004-picker-stays-on-bubbletea-tview-rejected.md) | The Picker stays on bubbletea; a tview rewrite was abandoned |
| [0005](../adr/0005-picker-draws-its-own-frames.md) | The Picker draws its own frames; bubbletea only reads keys |
| [0006](../adr/0006-user-templates-are-go-text-template-config-stays-toml.md) | User Templates are Go `text/template`; the config stays TOML |
| [0007](../adr/0007-addresses-are-merge-keys-kind-from-value.md) | Addresses are Merge keys, and their kind comes from the value |
| [0008](../adr/0008-source-order-decides-precedence.md) | Source order decides which name and Address wins |
| [0009](../adr/0009-a-scope-is-all-or-nothing.md) | A Scope is all or nothing; a partial result counts as failed |
| [0010](../adr/0010-sources-never-override-each-other.md) | Sources never override each other; no `source_priority` |
| [0011](../adr/0011-the-cache-is-disposable.md) | The Cache is disposable, with no back-compat |
| [0012](../adr/0012-homebrew-via-private-tap.md) | Homebrew install through a private tap, as a cask |
| [0013](../adr/0013-json-goes-through-encoding-json-v2.md) | JSON goes through `encoding/json/v2`, behind `internal/jsonx` |
| [0014](../adr/0014-just-replaces-make.md) | `just` replaces `make` as the task runner |
| [0015](../adr/0015-tuiffects-plays-the-terminal-text-effects-highlights.md) | Five Highlights play Terminal Text Effects through tuiffects, behind a cache |
| [0016](../adr/0016-software-inventory-rides-the-gcp-source.md) | The Software inventory rides the GCP Source |
| [0017](../adr/0017-public-repo-fake-names-only.md) | The public repository holds fake names only |
| [0018](../adr/0018-search-prints-names-the-table-is-long.md) | `hh search` prints names; the table is `--long` |
| [0019](../adr/0019-f3-hands-the-query-to-the-shell.md) | F3 hands the Query to the shell through a wrapper function |
| [0020](../adr/0020-exec-runs-the-system-ssh-and-asks-first.md) | `hh exec` runs the system ssh on every matching Host, and asks first |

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
