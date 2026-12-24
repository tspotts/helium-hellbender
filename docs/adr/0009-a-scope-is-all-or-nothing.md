# A Scope is all or nothing: a partial result counts as failed

Status: Accepted; reverses story 30 of the sshf v1 spec (#13); narrowed for one case by [ADR 0016](0016-software-inventory-rides-the-gcp-source.md).

#13 story 30 had a partial GCP project result replace the zones that answered and retain the Observations of the zones that did not. The shipped code does not keep that rule: a fetch that fails, or returns only part of its Scope, fails the whole Scope. Until now the rule lived in one bullet of ADR 0006 (the removed `partition` Template) and in the glossary's Scope entry.

## Decision

A Scope is the unit a Sync replaces or retains, and it is replaced whole or not at all.

- **A partial result is a failed fetch.** A GCP response that names `unreachables` zones fails the Scope. (A Template-coverage warning does not: it comes back on a successful result.) So does a Chef page that fails, a Relbase answer whose `status` is not `success`, and any error or timeout.
- **A failed Scope keeps every Observation it had.** The Cache is not touched for that Scope, so the Hosts from the last good Sync stay, and the Scope is Stale until a Sync succeeds. `hh sync` exits 5 and `hh sources` shows the cause.
- **A successful fetch is authoritative.** A Host that left the Source is gone at the next Sync, and an empty answer empties the Scope. This is only safe because a partial answer never counts as success.

## Considered options

- **Replace the zones that answered, retain the rest (story 30).** Rejected. A zone that answers with fewer instances looks the same as one that lost them, and an old Observation kept beside new ones cannot be told from a live one. A Host the user deleted would survive for as long as its zone stayed unreachable, with nothing on screen to say so.
- **Track a per-zone status.** Rejected: a zone is GCP's slice of a project, not a unit the user configures or sees. The Scope is.

## Consequences

One unreachable zone makes its whole project Stale, and the Stale warning names it. The Scope keeps showing its old Hosts, labelled Stale, which is the visible failure story 30 wanted to avoid hiding. The fetch fingerprint, retry backoff and `retry_after` all work per Scope on this basis.
