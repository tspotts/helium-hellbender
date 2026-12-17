# The Software inventory rides the GCP Source

Status: Accepted; narrows [ADR 0009](0009-a-scope-is-all-or-nothing.md) for one case, and keeps [ADR 0010](0010-sources-never-override-each-other.md) as it is.

We want to report the installed software versions of GCP instances. Chef does not hold them. GCP's OS Config API does: `inventories.list` returns every instance's inventory for one project and zone. There is no cross-zone call (a wildcard location answers `UNIMPLEMENTED`), and a result is keyed by project number and numeric instance ID, which is the Compute instance `id` the GCP Source already fetches.

## Decision

The GCP Source fetches the Software inventory with the instances, and it shows in that Source's tile.

- **No new Source type.** The Software inventory is data about a GCP instance, in the same Scope, with the same credentials, quota project and zones, and it joins on the instance `id` with no new Merge key. It is opt-in through one key on the GCP `[[source]]` entry, `inventory_packages`, a list of package-name globs. Without it nothing is fetched.
- **Only the named packages are kept.** The fetch asks for the full view, and Sync keeps the operating system fields and the packages that match a glob. A full package list is thousands of rows per instance, which the Cache never holds. The Templates read it as `.inventory`, with `.inventory.updated` saying when the agent last reported.
- **Absence is not failure.** An instance whose agent has not reported has no Software inventory and no rows. A 403 or 404 from OS Config for a project (the API is off, or the role is missing) leaves the Scope successful, without Software rows, and Sync warns once naming the project. Any other failure, including a 5xx or 429 after retries and a zone that fails, fails the whole Scope as ADR 0009 says.
- **Stale keeps its meaning.** A Scope is Stale when our Sync is old, not when an agent is. Editing `inventory_packages` makes the Scope Stale, as `fields` does.

## Considered options

- **A fifth Source type, `osconfig`.** Rejected. It would repeat the project list, the credentials and the zone discovery, and it would have to link to its Host by a Merge key built from the instance ID, which is not an Address. It would also give a second tile for one machine.
- **Store every package.** Rejected: the Cache and every Search would carry thousands of rows per Host that nobody filters on. A user who needs another package adds a glob and Syncs.
- **Keep ADR 0009 whole, so any OS Config error fails the Scope.** Rejected. The Compute data is complete and the inventory only adds to it. With the key set across many projects, one that lacks the OS Config API would leave its Hosts Stale for good.

## Consequences

ADR 0009 now has one exception: a project that denies or lacks OS Config degrades to a warning instead of failing the Scope. A transient failure still fails it, so a flaky call cannot silently drop the Software rows a Host had. The fetch costs one call per zone with instances, run serially within a project, beside the Compute call. `hh sample` saves the raw Software inventory, which is private, and `hh config check` applies the globs when it renders. Fixtures are recordings from a real project.
