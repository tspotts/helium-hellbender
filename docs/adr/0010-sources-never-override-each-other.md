# Sources never override each other, so there is no `source_priority`

Status: Accepted; narrows #13 story 69 (a configurable Source priority). [ADR 0008](0008-source-order-decides-precedence.md) covers the two things Source order still decides. [ADR 0016](0016-software-inventory-rides-the-gcp-source.md) keeps this ADR as it is.

#13 story 69 wanted scalar conflicts (environment, OS, ssh user, port) resolved by a configurable Source priority, default inventory, then Chef, then GCP, with every value kept. It was removed: the `source_priority`, `environment_var`, `os_var`, `environment_labels` and `os_label` keys are gone, and a config that still sets one fails to load as an unknown key.

## Decision

Each Source's Observation shows its own values, as that Source's `tile` Template rendered them. They are stored with the Observation that carried them and are never merged into one value for the Host.

- **The Host takes only three things from its Observations:** its display name, its aliases and its Addresses. Those follow Source order (ADR 0008).
- **There is no Host-level environment, OS, user or port.** `environment`, `os`, `ssh_user` and `ssh_port` are tile rows only if the user writes them in a `tile` Template. Connect leaves the user and port to the ssh config.
- **No key ranks Sources against each other.** A user who wants one Source's name preferred moves its `[[source]]` entry up.

## Considered options

- **A `source_priority` list.** Rejected: the conflicts it resolved existed only because `hh` invented a merged `environment` and `os` for every Host. Once a Source's rows stay with its tile, two Sources that disagree are two tiles, which is the honest picture, and a Filter term finds either.
- **Keep the merged scalars with a built-in order.** Rejected: it hides which Source said what, and the order would have been one the user could not change.

## Consequences

A Filter term such as `environment:prod` matches a Host if any one Source's row says so, so the same Host can match through one tile and look different in another. A user who wants one answer writes the same row label in each Source's `tile`. The Cache layout changed when this landed (ADR 0011).
