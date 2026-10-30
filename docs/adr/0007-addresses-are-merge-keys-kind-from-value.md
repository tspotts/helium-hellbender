# A Host's Addresses are its Merge keys, and an Address's kind comes from its value

Status: Accepted; the Address tie-break is amended by [ADR 0008](0008-source-order-decides-precedence.md).

#233 removed the address role: a Source no longer declares aliases or addresses, and what identifies a Host across Sources is a list of Merge key templates. #309 decided where the addresses that Connect and the `addr` Built-in key need come from instead.

Decisions that are hard to reverse and surprising without context:

- **An Address is a Merge key that is an IP address or a dotted name.** There is no `addresses` template beside `keys`. Any other Merge key, such as an opaque instance ID, links Observations but is never an Address, so Connect and `addr` cannot pick it. The test is on the rendered value.
- **A kind is derived from the value, never declared.** A private, loopback or link-local IP is `internal`, any other IP is `external` and a dotted name is `name`, the rule `merge.ipKind` already applies to an unlabeled address. `ansible_host` stops being a kind: `address_preference` and `--addr` accept `internal`, `external` and `name`, and a config naming `ansible_host` is a load-time error. With `address_preference` unset, a Host's FQDN comes first (Connect goes to the display name when it is dotted, #309), then the order is `internal`, `external`, `name`. With several Addresses of one kind, Connect takes the one from the earliest Source in Source order (ADR 0008, which replaced tile order here), so an inventory `ansible_host` that is a private IP still beats a GCP internal IP.
- **A tile draws a row for each Address its Observation contributed.** This is the one exception to "a Merge key is never drawn as a Tile row", kept because the Host detail is the only place a user sees a Host's IPs.
- **Host `unaddressed` means no IP or dotted name among the Merge keys.** The Chef `unaddressed` Attribute and its Filter term are removed. A Chef node with an FQDN but no IP is now addressed, where the Host flag was set for it before.
- **The built-in merge guards stay as they are:** two GCP Observations from different projects never merge on a shared private IP, and Observations with different short names never merge. Neither is configurable.

Decided elsewhere: the Merge key templates and the `qualified` template function they need (a short name must render empty, or `web1` would link every host called `web1`) are the Example config (#235, ADR 0006) and the Template function set in `docs/templates.md` (#306).

## Considered options

- **A separate `addresses` template per Source.** Cleaner in principle, because a Merge key says "the same machine" and an Address says "somewhere I can ssh to", and the two can differ. Rejected: it adds a second template for what the default configurations always render as the same IPs and names, and the unreachable keys it would keep out of Connect are already excluded by the value test.
- **A `kind` on each key (a table with `value` and `kind`).** Would keep `ansible_host` exactly and keep today's Chef `ipaddress` as `internal`. Rejected: it breaks the array of strings that #306 settled for `keys`, and a declared kind can disagree with the value.

## Consequences

Two deliberate exceptions to "no config means identical to today" follow, each with a deliberately updated fixture: Chef `unaddressed` (#233, and the Host flag above) and Connect's address choice. An `ansible_host` that is a hostname or a public IP no longer outranks an internal IP. A Chef `ipaddress` that is public becomes `external` instead of `internal`. Configs and scripts that use `ansible_host` as an `address_preference` entry or `--addr` value must change.
