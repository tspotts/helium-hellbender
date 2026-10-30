# The Cache is disposable, with no back-compat

Status: Accepted.

The Cache is SQLite under the XDG cache directory. It holds nothing the Sources cannot give again, so `hh` treats it as something it may empty rather than something it must carry forward.

## Decision

- **A layout change empties the Cache.** `internal/cache` stamps the layout in `meta` (`layout`, currently `v4`). A Cache with another stamp, or none, is emptied on open, so every Scope is Due and the next Sync refetches everything. Bump the layout whenever what the Cache stores changes in a way that cannot be read as before; do not write a migration.
- **A changed fetch fingerprint refetches one Scope.** A fingerprint recorded by an older build never matches, on purpose: the Scope goes Stale and is fetched once.
- **Removed config keys become unknown-key errors, with no migration.** A removed key is not read and ignored. The config fails to load and names it, as `source_priority` and the `[[source.row]]` tables do. A release that changes the Example config says so in its notes, and `hh` never rewrites a user's config.
- **`hh clear-cache` is the user's own reset.** It removes everything, and Samples (`hh sample`) are not part of the Cache, so it leaves them.

## Considered options

- **Migrate the Cache between layouts.** Rejected: a migration is code that must be tested against every old layout, to save one Sync that the user can run in seconds to minutes. The Observations it would carry were rendered by Templates that may since have changed.
- **Ignore removed config keys with a warning.** Rejected: a key that does nothing is a config that no longer means what it says.

## Consequences

The first Sync after an upgrade may refetch every Source, and a Cache read before it finishes is empty. The one exception is `addDurationColumn`, an additive column (`last_duration_ms`) added in place because losing nothing was free; it is not a precedent for migrations that change meaning. A change that affects the Cache and the config together (as removing `source_priority` did) bumps the layout and removes the keys in one release.
