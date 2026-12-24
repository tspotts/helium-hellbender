# The order of the `[[source]]` entries decides which Source's name and Address wins

Status: Accepted; amends the Address tie-break of [ADR 0007](0007-addresses-are-merge-keys-kind-from-value.md); narrowed in part by [ADR 0010](0010-sources-never-override-each-other.md), which says what Source order does not decide.

#233 gave each Source one required `host_name` template that replaces the built-in rule, so a Source's name is no longer something it "derives itself", and the glossary's old rule that a Chef, inventory or Relbase name outranks GCP's internal DNS name no longer describes anything the user controls. #317 decided how a Host's display name is chosen among its Observations' rendered names.

Decisions that are hard to reverse and surprising without context:

- **Precedence is the Source order: the order of the `[[source]]` entries in `config.toml`, earlier first.** There is no outranking by Source type and no `priority` key. A user who wants GCP's name preferred moves its entry up.
- **The display name is a dotted name from the earliest entry.** A dotted name beats a short name, whatever its Source. Among dotted names the earliest entry wins, however many dots the names have. Two Observations from the same entry (two Scopes) fall back to alphabetical order. If no Observation has a dotted name, the earliest entry's non-IP name wins, and an IP-only name comes last. The dot-count and length tie-breaks of today's `merge.build` go.
- **The Address tie-break uses the same order.** When a Host has several Addresses of one kind, Connect takes the one from the earliest entry, not the earliest Source in tile order (ADR 0007). Tile order stays a display order only, fixed by Source type.
- **Connect still goes to the display name** when it is dotted and no `address_preference` is set (#309). It never falls back to another of the Host's names. The losing names stay as aliases, so Search finds them, and as Addresses of kind `name`, so `--addr name` reaches them.
- **A name that renders empty takes no part in naming.** The Observation keeps contributing its Merge keys and its tile. A Host in which no Observation has a name is dropped at Sync with a warning naming the Source and Scope. This replaces the map's "an empty value falls back to the built-in rule and warns": #312 removed the built-in rule.
- **Names that disagree are not a warning.** A Chef FQDN beside GCP's internal name is the normal case.

## Considered options

- **Keep outranking by Source type.** Rejected: a user's `host_name` template for GCP can render a real FQDN, and a type rule would still rank it last.
- **An explicit `priority` integer on each `[[source]]`.** Rejected: a second way to say the order, with the possibility that it disagrees with the file. The order of the entries is already visible and editable.
- **Keep most-dots-wins, with Source order as the tie-break.** Rejected: ranking a name by how it is spelled would be surprising beside an order the user controls.

## Consequences

Three deliberate differences from today, each with its own named test and golden (#313): the display name when two non-GCP Sources have dotted names with different dot counts, the Address tie-break between relbase and gcp (the Example config lists `inventory`, `chef`, `relbase`, `gcp`, so relbase now precedes gcp), and a Host with no named Observation, which is dropped instead of taking the Observation's address. Entries must be listed in the intended order, so `hh example-config` writes them in the order above.
