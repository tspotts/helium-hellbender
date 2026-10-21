# helium-hellbender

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
- `sshf sync` reports the number dropped: `chef: ok (3 scopes, 120 hosts, 4 excluded)`.
- Editing the list makes that Source's Scopes Stale, so the next background Sync (or `sshf sync`) applies it.
- This is separate from a `gcp` Source's `exclude`, which takes globs on project IDs.

## License

[MIT](LICENSE)
