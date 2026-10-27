# Coding standards

Rules `/code-review` checks the Standards axis against. Domain words come from `GLOSSARY.md`; test strategy comes from the Testing Decisions in the hh v1 spec (#13).

## Language

- Use GLOSSARY terms in identifiers, messages, comments and test names (Host, Source, Scope, Sync, Cache, Stale, Observation). Never use a term from a glossary entry's _Avoid_ list for that concept: write "background sync", not "background refresh".

## External tools and APIs

- A fixture of an external tool's or API's output is either a sanitized recording of the real thing, or it carries a `// UNVERIFIED: guessed shape` comment saying so. A guess presented as a recording is a defect.
- Tests of a command we run (`ssh`, `gcloud`) assert the argv we build, not just the output we parse. A past bug shipped because only the output side of a command was tested. The same applies to the HTTP requests we build (the Chef search request is asserted in full).
- Anything in the spec's "Unverified facts" list is settled by a recording spike before the tickets that depend on it are built.

## Tests

- Test external behaviour: Sources in, Hosts out, the `ssh` command line out, exit codes, stdout and stderr. Internals stay free to change.
- Fake at the outermost edge: a fake HTTP server for GCP, for Relbase and for Chef (`internal/chef/fakechef`, a TLS server that verifies request signatures), a fake `ssh` and `gcloud` on `PATH`, real INI fixture files.
- Build behaviour red-green, one slice at a time. Commit the failing test before the implementation so the order is visible in history.
- Always run tests with `-count=1`. The e2e tests build the binary, and Go's test cache cannot see source changes, so a cached pass can be stale.
- A test must be able to fail. If removing the behaviour would leave it green, it is a defect.
- Golden files live in `testdata/golden/` beside the package, one text file per case, ESC written as `␛` so diffs are reviewable. Each starts with a header saying it is generated from our own code, not a recording of an external tool, so the `UNVERIFIED` rule does not apply. Regenerate with the test's `-update` flag (`go test ./internal/picker -run Golden -update`) and review the diff. A change that claims to leave output alone must not touch them. The Picker's goldens are in `internal/picker/golden_test.go`.

## Go style

<!-- Adapted from https://bitfieldconsulting.com/posts/crisp-code -->
<!-- Google Go Style Guide: https://google.github.io/styleguide/go/ (CC BY 3.0), linked, not copied -->

- Follow the [Google Go Style Guide](https://google.github.io/styleguide/go/): the Style Guide and Style Decisions bind, Best Practices is advisory and a review must not flag it. Where it conflicts with a rule in this file, this file wins. It applies to new and changed code; do not rewrite existing code to match it. `make lint` checks `gofmt` and the linters in `.golangci.yml` (`revive`, `staticcheck`, `errorlint`, `nakedret`); a finding is a defect to fix, not to suppress without a reason in a comment.
- Overrides and exceptions:
  - Extract a helper at the third caller, not earlier (see below).
  - `internal/model` keeps its name, though the guide lists `model` as a package name to avoid.
- Tests report a mismatch with `t.Error`, so one run shows every failure. Use `t.Fatal` for an unexpected condition after which the rest of the test would be meaningless, and in table-driven subtests instead of `t.Error` plus `continue`.
- Use the names Go readers expect: `err` for every error variable (never `e` or `er`), `ctx` for a context, short receiver names. Do not shadow `err` to carry a different meaning.
- Do not carry patterns over from other languages (getters/setters, class-style hierarchies, exceptions via `panic`). Work with Go's structures: small interfaces, plain structs, returned errors.
- Code does what it looks like it does. No hidden side effects in a function whose name or signature does not suggest them.
- A function is as long as it needs to be. Do not split one only to make it shorter.
- Duplication is cheaper than the wrong abstraction. Extract a helper at the third caller, not the second. The Source-type dispatch under Structure is the exception: extend it from the first.

## Structure

- Adding a Source type touches one place per concern. Do not grow a second `switch` on `src.Type`; extend the shared dispatch.
- Keep shell scripts under `scripts/` clean under `shellcheck` and make them refuse to run without their opt-in variable.
- Do not ship test hooks in the production binary. Environment variables that only tests use belong behind a build tag.
