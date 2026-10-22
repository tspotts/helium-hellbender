# Troubleshooting and known issues

Back to the [README](../README.md). Start with `hh sources`: it shows per-Scope errors.

## Fixes

| Symptom | Fix |
| --- | --- |
| `hh` prints a path and an example config, then exits | Create the config file it names. |
| `hh` runs a different program | Run `type hh`. An alias, or another `hh` earlier on your `PATH`, is shadowing it. Remove the alias or call the binary by its path. |
| `ssh not found in PATH` | Install OpenSSH, or fix your `PATH`. |
| GCP Sync fails with an authentication error | Run `gcloud auth application-default login`. |
| Chef Sync fails or finds nothing | Run the same `knife search node '<query>' -i` yourself. `profile`, `config` and credentials are knife's. Use `name:` rather than `fqdn:` in queries. |
| `unknown config keys: ...` | A key is misspelled, or belongs to a different Source `type`. |
| A host is missing | Run `hh sources` to see per-Scope errors. Check `exclude_hosts`, Chef `query` and GCP `include`/`exclude`. |
| `hh sync` exits 5 | At least one Scope failed or was partial. `hh sources` shows which, and why. |
| The stale warning keeps appearing | Run `hh sync`, set `auto_sync = true`, or raise `stale_after`. Turn the warning off with `warn_stale = false`. |
| Background Sync seems to do nothing | For `auto_sync`, read `~/.local/state/hh/sync.log`; it is overwritten on each run. For a scheduled job, read the log you redirected to (or `journalctl --user -u hh-sync.service`). |
| The scheduled job fails but the same command works in your shell | Cron, launchd and systemd all start with a minimal `PATH`. Set `PATH` in the crontab, plist or unit so it includes `gcloud` and `knife`, and use absolute paths. |
| `several matches` and exit 4 | There is no terminal for the picker. Refine the query or pipe `hh search --json`. |
| Results look wrong or corrupt | Run `hh clear-cache`, then `hh sync`. |

## Known issues and limitations

- **No shell completion yet.** It is designed (see [ADR 0001](docs/adr/0001-hand-written-shell-completion.md)) and tracked in [#100](https://github.com/tspotts/helium-hellbender/issues/100).
- **No Windows support.** `hh` replaces itself with ssh and uses file locks that are Unix only.
- **No packaged install.** There is no Homebrew tap or install script, and no release has been tagged.
- **Only three Source types:** `gcp`, `chef` and `inventory` (Ansible INI files).
- **Chef `fqdn:` queries can match nothing** on nodes that report no `fqdn` attribute, such as policyfile nodes. Use `name:`.
- **Some test fixtures are guesses.** Chef's empty result and GCP 403 bodies are marked `UNVERIFIED` in the e2e tests until they are replaced by recordings.

Found something else? [Open an issue](https://github.com/tspotts/helium-hellbender/issues).
