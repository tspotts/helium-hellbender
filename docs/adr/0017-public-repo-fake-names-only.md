# 0017: The public repository holds fake names only

Status: Accepted

The repository became public and its test data turned out to carry real internal hostnames, GCP project names, dataset names and a Chef server and organisation: in recordings, goldens, inline fixtures, docs and a live smoke script. We removed them from the current tree and rewrote the whole history once, so no commit, tag or release carries them. Every fixture, golden, doc and example now uses fake names.

## Decisions

- **History was rewritten, not just the tip.** One throwaway mapping replaced each real name with a fake one of the same length that keeps relative sort order, so goldens and the one-edit search tests stayed meaningful. It applied to file contents and commit messages. Commit authors were left alone. The mapping held the real names, so it lived outside the repository and was deleted afterwards.
- **No sanitizer tool is committed.** The cleanup happened once, and a tool that maps real names to fake ones would have to contain the real names.
- **The live smoke wrapper for one organisation's environment left the repository.** `scripts/smoke-live.sh` stays; it takes everything from the environment.
- **`just check` runs `scripts/check-no-internal-names.sh`.** It looks for generic shapes only (an internal FQDN under a project that is not a fake one, internal domains, a lowercase organisation name). It is a safety net, not a guarantee.
- **Old releases and tags were deleted** and one new release was cut from the rewritten history, because the old archives embedded the example config with the old names.

## Considered options

- **Scrub the tip only.** Rejected: every name stayed readable in history, in tags and in the old release archives.
- **Delete and recreate the repository.** Rejected: it loses issues, pull requests and links, and their text needed scanning anyway.
- **A committed sanitizer with a mapping file kept outside the repository.** Rejected: this was a one-time cleanup, and the standard rule and the guard cover new fixtures.

## Consequences

Anyone with an old clone must re-clone, and old commit SHAs no longer exist here. The host may keep cached commits, pull-request refs and LFS objects until its support team purges them. New recordings must be sanitized before they are committed.
