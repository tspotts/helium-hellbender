# Troubleshooting and known issues

Back to the [README](../README.md). Start with `hh sources`: it shows per-Scope errors.

## Fixes

| Symptom | Fix |
| --- | --- |
| `hh` prints a path and `hh example-config`, then exits 1 | The file is missing at a path you named with `--config` or `HH_CONFIG`, which `hh` never creates. Create it: `hh example-config > <path>`. At the default location `hh` writes the Example config itself and carries on. |
| `hh` runs a different program | Run `type hh`. An alias, or another `hh` earlier on your `PATH`, is shadowing it. Remove the alias or call the binary by its path. |
| `ssh not found in PATH` | Install OpenSSH, or fix your `PATH`. |
| GCP Sync fails with an authentication error | Run `gcloud auth application-default login`. `hh sources` names the cause: no credentials found, credentials expired or revoked, a credentials type `hh` does not support (only `authorized_user` and `service_account` are), or a token the API rejected. |
| Chef Sync fails or finds nothing | `hh sources` shows the error line; see [Chef errors](configuration.md#chef-errors). Check the credentials (`~/.chef/credentials` profile, or `client_name`, `client_key` and `chef_server_url`), that the server certificate is trusted (`ssl_ca_file`), and the `query`. Use `name:` rather than `fqdn:` in queries. |
| Relbase Sync fails or finds nothing | `hh sources` shows the HTTP status, the `status` Relbase answered or the parse error; the cached Hosts stay until a Sync succeeds. Open `url` (with `?` and `query` appended) in a browser or with `curl`: it must answer `{"status": "success", "data": [...]}`. Relbase ignores a parameter name it does not know, and a `query` that matches nothing empties the Source without a warning. |
| `unknown config keys: ...` | A key is misspelled, or belongs to a different Source `type`. |
| A host is missing | Run `hh sources` to see per-Scope errors. Check `exclude_hosts`, Chef or Relbase `query` and GCP `include`/`exclude`. |
| `hh sync` exits 5 | At least one Scope failed. `hh sources` shows which, and why. |
| The stale warning keeps appearing | It names the Scope and the cause: "sync failed" means fix that cause, then run `hh sync`; "not synced since" means no Sync has failed but none has run (check the scheduler, or set `auto_sync = true`, or raise `stale_after`). See [when a scheduled sync fails](scheduled-sync.md#when-a-scheduled-sync-fails). Turn the warning off with `warn_stale = false`. |
| Background Sync seems to do nothing | For `auto_sync`, read `~/.local/state/hh/sync.log`; it is overwritten on each run. For a scheduled job, read the log you redirected to (or `journalctl --user -u hh-sync.service`). |
| The scheduled job fails but the same command works in your shell | Cron, launchd and systemd all start with a minimal `PATH`. Use absolute paths. Sync needs no tool on `PATH`, but GCP credentials are found through `HOME`, so check that the job's `HOME` is yours. |
| `several matches` and exit 4 | There is no terminal for the picker. Refine the query or pipe `hh search --json`. |
| Results look wrong or corrupt | Run `hh clear-cache`, then `hh sync`. |

## Known issues and limitations

- **No Windows support.** `hh` replaces itself with ssh and uses file locks that are Unix only.
- **No packaged install.** There is no Homebrew tap or install script, and no release has been tagged.
- **Only four Source types:** `gcp`, `chef`, `inventory` (Ansible INI files) and `relbase` (Etsy's MySQL/Vitess host registry: its `/mysqld` endpoint only, with no credentials).
- **Chef `fqdn:` queries can match nothing** on nodes that report no `fqdn` attribute, such as policyfile nodes. Use `name:`.
- **Some test fixtures are guesses.** Chef's empty result, GCP 403 bodies and Relbase's error bodies are marked `UNVERIFIED` in the e2e tests until they are replaced by recordings.

Found something else? [Open an issue](https://github.com/tspotts/helium-hellbender/issues).
