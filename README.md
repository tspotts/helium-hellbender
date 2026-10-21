# helium-hellbender

`hh` (Host Finder) searches hosts from GCP, Chef and Ansible inventories in a local cache and starts ssh to the one you pick. Build it with `make build`; config lives at `~/.config/hh/config.toml` (override with `--config` or `HH_CONFIG`). See [docs/ui.md](docs/ui.md) for the picker layout.

## Name clashes

HSTR (the shell-history tool) suggests `alias hh=hstr`, which would shadow this binary. If you use HSTR, run `unalias hh` or call this binary by path.

## Upgrading from `sshf`

The binary was called `sshf`. Move your config once: `mv ~/.config/sshf ~/.config/hh`. The environment variables are now `HH_CONFIG` and `HH_GCP_ENDPOINT` (test builds only). The cache moved from `~/.cache/sshf` to `~/.cache/hh`; it is rebuilt by `hh sync`, so there is nothing to move.

## Excluding hosts

Any `[[source]]` may set `exclude_hosts`, a list of regexes. During Sync, an Observation whose name matches one is dropped and never reaches the Cache.

```toml
[[source]]
name = "chef"
type = "chef"
exclude_hosts = ["^test-", '\.sandbox\.']
```

- Patterns are [RE2](https://github.com/google/re2/wiki/Syntax), unanchored and case-insensitive: `foo` matches anywhere in the name; add `^` or `$` to anchor. An invalid pattern is a config error.
- The pattern is matched against the name that Source reports for the host, not the merged Host's FQDN. An inventory file may list short names.
- The list applies to its own Source only. A host excluded from Chef still appears if another Source reports it; to hide it everywhere, add the pattern to each Source.
- `hh sync` reports the number dropped: `chef: ok (3 scopes, 120 hosts, 4 excluded)`.
- Editing the list, or a Chef Source's `query`, makes that Source's Scopes Stale, so the next background Sync (or `hh sync`) applies it.
- This is separate from a `gcp` Source's `exclude`, which takes globs on project IDs.

## Narrowing a Chef Source

`exclude_hosts` drops nodes after `knife` has fetched them all. To fetch fewer, set `query` on a Chef Source: a [Chef search](https://docs.chef.io/infra_language/search/) query, default `*:*`, passed to `knife search node`. The Chef server evaluates it, so a narrow query also makes Sync faster.

```toml
[[source]]
name = "chef"
type = "chef"
query = "name:*.etsy-mysql-* OR name:*.etsy-redis-*"
```

- Chef search is Lucene syntax, not regex: `*` and `?` wildcards (a leading `*` is allowed), `AND`, `OR`, `NOT`, and parentheses.
- Match on `name:`, the node name, which is the FQDN on GCP nodes. `fqdn:` can match nothing on nodes that report no `fqdn` attribute (seen on policyfile nodes).
- Other useful fields: `chef_environment:prod`, `role:web`.
- Surrounding whitespace is ignored, so a TOML multi-line string (`query = """` ... `"""`) works. Chef itself rejects it, so `hh` trims it.
- Test a query before syncing: `knife search node '<query>' -i` prints how many nodes match.
- `query` and `exclude_hosts` combine: the query picks what is fetched, then `exclude_hosts` drops from that.

## License

[MIT](LICENSE)
