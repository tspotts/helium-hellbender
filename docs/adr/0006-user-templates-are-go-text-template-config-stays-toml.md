# User-facing Templates are Go text/template; the config stays TOML

Status: Accepted, amended 2026-10-27 (#235, #312) and 2026-10-28 (#344); see the Amended sections below.

The map for configurable Source mappings (#230) first aimed at TOML dotted paths, then briefly at YAML with Jinja2, so that a user could derive a Host's name, its Merge keys and its Tile rows from each Source's response. It settled on Go's `text/template` with the config left as TOML.

## Decision

A Template (see `GLOSSARY.md`) is a Go `text/template` string in `config.toml`. The config format does not change, so there is no migration and `config.SetSettings` keeps working. Multi-line Templates use TOML literal strings (`'''`).

Templates run in a sandbox of our own making: the data (`.`) is the Source's raw response for one host, the functions are a small hand-written set (data last, so they pipe), and nothing reaches files, the environment or the network. Sprig is not used, because it includes `env` and `expandenv`.

A single-value Template takes the first non-empty line of its output; a list-valued one prints one value per line, trimmed, empty lines dropped, duplicates removed. A missing key or a JSON null renders as empty, not as `<no value>`, so empty drives the name fallback, the dropped key lines and the "matched nothing" warning.

## Considered

- **YAML with Jinja2.** Familiar from Ansible, which `hh` already reads inventories of. The Go ports are not equal to it: gonja (v2.9.1, MIT, active) has no loop, output or time bound, uses an unrestricted file loader by default, and cannot return a list, only text; gojja2 (v0.1.0, one author, 25 days old) fits better, with list expressions, limits and no filesystem by default, but is too young to depend on. Its adoption would also have meant migrating the config to YAML and a comment-preserving writer for the Theme modal. The research note is on `research/go-jinja2-engines` (#305); everything in it about running the libraries is UNVERIFIED.
- **TOML dotted paths only.** The earlier design. It cannot express Chef's fqdn-else-name fallback or GCP's composed name, so each would stay a hardcoded rule.

## Verified by

A spike (Go 1.27) of `text/template` over GCP and Chef sample responses showed: name fallback with `or`, a list of internal and NAT IPs by `range`, `{{template "/etc/passwd"}}` failing as not defined, and errors that carry the template name, line and column. It also showed the costs below.

## Consequences

- Users lose Jinja2's syntax: a piped value goes last, so `{{ .zone | basename }}` and not `{{ index (split "/" .zone) 3 }}`, and there are no filters beyond the functions we supply.
- A missing key or a null prints `<no value>` by default; the executor must turn it into an empty string.
- `range` over a number is allowed by the standard library, so a Template can loop a fixed count, though never beyond a literal or the data. No timeout wrapper is needed.
- The function set is part of the user-facing surface: adding one is cheap, removing one breaks configs.

## Amended 2026-10-27 (#235)

A prototype of the four default configurations (branch `prototype/config-defaults-235`) changed these points:

- **No `partition` Template.** A GCP response that names unreachable zones or carries a warning fails the whole Scope, and the Cache keeps the Scope's old Observations. There is no Partition term.
- **No `scope` or `source` functions.** Nothing hidden is injected into the data. A GCP instance has no project field, so a Template reads the project from its `.zone` URL with `project_of`.
- **A `fields` key on the Chef and GCP Sources** says what to ask the API for (see Request fields in `GLOSSARY.md`). Chef builds its partial-search body from it; GCP wraps it in the paging it needs.
- **The function set** began as `host_name` (the rendered name), `qualified`, `basename`, `project_of`, `lower`, `pluck`, `sort` and `uniq`, and has grown to about 29 functions; `docs/templates.md` is the list. Every function accepts a missing value and returns empty, so one path left out of `fields` blanks one tile row and does not fail the render.
- **Validation at load:** `host_name` is required and not blank; `keys` is required but may be empty (`keys = []`).

## Amended 2026-10-27 (#312)

There are no built-in default Templates. The user writes every Template, and `hh example-config` only suggests a configuration (the Example config in `GLOSSARY.md`). This replaces the "ships default Templates" and "a user's Template replaces the default" wording above.

- **A missing required Template is a config error at load.** The error names the entry and the key and says to run `hh example-config`. `host_name` is required and not blank; `keys` and `tile` are required but may be empty (`keys = []`, `tile = ""`; the `rows` this first named became `tile` in #344, below); `fields` is required for Chef. A config written before this change must gain Templates before it loads.
- **`hh` never reconciles a config with a newer Example config.** A release that changes the suggested entries says so in its notes. A Template that calls an unknown function is a load error naming the entry and the function.
- **The Example config must pass `hh config check`** against the recorded fixtures, so the suggestion reproduces today's linking and tiles.

## Amended 2026-10-28 (#344)

The Source tile is one multi-line `tile` Template, not a list of `[[source.row]]` entries. `[[source.row]]` and its `label`, `value`, `group` and `optional` keys are gone, with no migration, because they never reached `main`.

- **The text is parsed back into rows.** Each trimmed, non-blank line splits at its first `=` into a label and a value; a line with no `=`, an empty label or an empty value is dropped. Parsing keeps the stored form (label, values, group), so search, Highlight, Choices, Overflow and the golden frames are unchanged. Storing the rendered text as one piece was rejected: a Filter term could no longer match a row by its label.
- **Repeated labels merge** into one row, values in order of first occurrence. A list-valued field is `{{ range }}` writing the label on each line, and a label-less expansion (inventory vars, GCP labels) is a `range` over a map writing `key=value`.
- **A heading line** `[text]` with no `=` opens a Row group for the rows after it, until the next heading.
- **`optional` is removed.** Sync warns once per Scope only when `tile` yields no row for every Host. `hh config check` lists each label empty for every sampled Host as a hint that does not fail the run.
- `tile` is required but may be empty. `host_name` and `keys` are unchanged.
