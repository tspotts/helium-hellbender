# User-facing Templates are Go text/template; the config stays TOML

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

- Users lose Jinja2's syntax: a piped value goes last, so `{{ .zone | split "/" | last }}` and not `{{ index (split "/" .zone) 3 }}`, and there are no filters beyond the functions we supply.
- A missing key or a null prints `<no value>` by default; the executor must turn it into an empty string.
- `range` over a number is allowed by the standard library, so a Template can loop a fixed count, though never beyond a literal or the data. No timeout wrapper is needed.
- The function set is part of the user-facing surface: adding one is cheap, removing one breaks configs.
