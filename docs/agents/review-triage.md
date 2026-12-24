# Review triage

How a pull request leaves review. Written after PR #437 (`hh exec`): 100 commits and four Copilot rounds, where each round of fixes added code (signal handling, drains, timeouts) that the next round then reviewed. Copilot always finds something, so "no more findings" is not a stop condition.

## Budget

- At most **2 Copilot review rounds** per pull request. After round 2 the owner merges; whatever is left becomes an issue or is declined.
- A third round happens only if a round-2 fix changed more than about 50 lines of non-test code.
- Copilot reviews on request only. "Review new pushes" stays off in the repository ruleset.
- The agent runs `/code-review` once, at the default level, before the pull request opens. Not again afterwards.

## Sort each finding before touching it

1. **Fix now.** It has a realistic trigger in normal use (see the threat model in `.github/copilot-instructions.md`) and a failing test can show it. Commit the red test, then the fix.
2. **Issue.** It is real but outside this pull request's scope. File it with `gh issue create`; reply with the number.
3. **Decline.** It is hypothetical, style, a refactor, or needs a hostile invoker. Reply with one line saying why. Push no commit.

A fix that cannot be shown by a failing test is a decline or an issue, not a fix.

## Replying

Answer every finding in its thread, so a later round or a reader sees the decision: `Fixed in <sha>`, `Issue #N`, or `Declined: <reason>`. Do not re-fix a finding already declined.

## Size

Aim for pull requests of about 400 changed lines or fewer. Slice a large feature into stacked branches or sub-issues of the spec. A smaller diff gets a smaller, steadier set of findings. This is a guideline, not a CI gate.

## Not recorded here

The repository ruleset (review on push, required checks) lives in the GitHub UI and is not versioned.
