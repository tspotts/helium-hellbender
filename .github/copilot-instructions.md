# Code review instructions

Review only what the pull request changes. Never comment on a line the diff did not touch.

## Do not flag

- Style, naming, comment wording, or anything the Google Go Style Guide lists under Best Practices.
- Refactors, simplifications, or "could be extracted".
- Anything `just check` already enforces: gofmt, go vet, golangci-lint, tests.
- Races, signal timings, or resource limits that need a hostile invoker, a hostile ssh config, or a process that leaves its process group on purpose.
- Edge cases with no realistic trigger in normal use. Ask: could a person running `hh` on their own hosts hit this? If not, stay silent.
- Missing tests for code that already has a test of its behaviour.
- A finding you or an earlier review already raised on this pull request.

## Threat model

`hh` is a single-user command-line tool. The person who runs it is trusted: their config, their ssh config, their shell, their arguments. There is no setuid, no shared service, no network listener. Output from remote hosts is untrusted only for terminal escape sequences and for memory use.

## Flag only

1. A bug that gives a wrong result in ordinary use: wrong hosts matched, wrong exit code, lost or garbled output.
2. A command that runs on hosts the user did not select, or runs when it should have refused (for example, an empty query).
3. A leak of a secret, or of a real internal name into this public repository (ADR 0017).
4. A breaking change to a documented flag, exit code, config key or output format that the pull request does not mention.

Say which of the four it is, and give the input that triggers it.

## Output

If nothing fits the four items above, reply `LGTM` and nothing else. One review, then stop: do not look for more on the same code.
