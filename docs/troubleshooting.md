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

## `hh exec`

[`hh exec`](usage.md#exec) runs each ssh without a terminal: stdin is `/dev/null` and ssh gets `-o BatchMode=yes -o ConnectTimeout=10 -o RequestTTY=no -o RemoteCommand=none`, so nothing can ask a question and your ssh config cannot give the command a terminal or a command of its own. Most of what goes wrong follows from that. A Host's own error is in its output (a line of ssh's on stderr), and the summary at the end of the run names every Host that did not succeed.

| Symptom | Fix |
| --- | --- |
| A Host prints `Host key verification failed.` and is `unreachable` | You have never connected to it, so its key is not in `known_hosts`, and with `BatchMode=yes` ssh cannot ask. Run `hh <host>` once and answer the question, or pass `-o StrictHostKeyChecking=accept-new` for the run: it records the key of a Host it has not seen and still refuses a key that changed. |
| Every Host prints `Warning: Permanently added '...' to the list of known hosts.` | ssh says so each time it records a key, which `-o StrictHostKeyChecking=accept-new` makes it do on a Host's first run. Add `-q` to leave ssh's warnings out. It hides ssh's error text too, so a Host that fails shows only `unreachable`: drop `-q` to see why. |
| `hh exec` ran on Hosts you did not expect | A Term of four or more characters tolerates a typo when no Host matches exactly, and a `!` Term widens a Query. Nothing asks before `exec` runs, so look first: `--dry-run` shows the ssh line for each Host without running anything, and `hh search --long <terms>` shows what the Query matches. Anchor a name with `$` (`name:web-01$`). |
| A Host with `ConnectTimeout` of 30 in `~/.ssh/config` is reported unreachable after 10 seconds | `exec` passes `-o ConnectTimeout=10` on the command line, and a command-line option beats `~/.ssh/config`. Pass your own: `-o ConnectTimeout=30`. |
| A Host is `unreachable`, but its Remote command ran | ssh exits 255 when it fails itself, and a Remote command that exits 255 looks the same, so `hh` reports both as unreachable. Read the Host's output to see which: ssh's own failures are lines on stderr such as `ssh: connect to host ...`, `Permission denied (publickey).` and `Host key verification failed.`. To tell them apart for good, make the Remote command exit with another status. |
| A Host never finishes, and the run waits after all the output is printed | A remote background job (`cmd &`) keeps the session's output open, so ssh does not end and the Host keeps its slot until `--timeout`. Redirect the job's output so ssh can end: `nohup cmd >/dev/null 2>&1 &`. Use `--timeout 1m` to bound every Host in any case. |
| Many Hosts behind one jump host fail at once with a closed or reset connection (for example `kex_exchange_identification: Connection closed by remote host`) | sshd limits connections that have not logged in yet (`MaxStartups`, default `10:30:100`: it starts refusing some at 10 and all at 100). `-m` defaults to 100, which can reach it. Lower it: `-m 8`. |
| Hosts are `unreachable`, and `hh` says they were reached by name without probing the ssh config | A `Match host <patterns> exec <command>` line of your ssh config covers them, so `hh` assumed its block applies and connected by name. If the command fails for a Host (a check that the Host exists, for example), ssh would not apply the block, and the probe would have used the Host's Address. Run again with `--probe`, which probes every name. `hh` leaves out of this message a Host whose ssh said `Connection timed out during banner exchange`, `Connection closed by` or `Connection reset by`: the server or the path was overloaded, and its Address would have been as busy. `hh` retries them up to 3 times by default; run them again if they still fail. |
| A Remote command that uses `sudo` fails | ssh is given no terminal and the Remote command's stdin is `/dev/null`, so a password cannot be typed. Allow that Remote command without a password in sudoers, and write `sudo -n ...` so that it fails at once if it would still ask. |
| A pipe or `;` in the Remote command runs on your machine, or the quotes are gone | ssh joins the words with spaces and the Host's shell parses them. See [Quoting](usage.md#syntax) and check the line with `--dry-run`. |
| `hh exec ... \| less` (or another slow reader) seems stuck while the Hosts are done | `hh` waits for whatever reads its stdout, and drops nothing: while the reader is not reading, each Host's ssh blocks writing and `hh` holds no more than a buffer of the output, so every line arrives once it reads again. Keep paging, or quit the pager: a closed stdout stops the run and exits 1. To keep the output, write it to a file (`> out.txt`). |

**Ctrl-C.** `hh` starts no more Hosts, sends SIGTERM to every running ssh's process group (SIGKILL after about 3 seconds), prints what finished, lists the rest as `interrupted` and exits 130. A second Ctrl-C kills them at once. Nothing is left running on your machine, but a command already running on a Host is not promised to stop there. Ctrl-Z is not handled: the ssh children keep running while `hh` is suspended, so `fg` it or end it. See [Interrupting](usage.md#interrupting).

## Known issues and limitations

- **No Windows support.** `hh` replaces itself with ssh and uses file locks that are Unix only.
- **No packaged install.** There is no Homebrew tap or install script, and no release has been tagged.
- **Only four Source types:** `gcp`, `chef`, `inventory` (Ansible INI files) and `relbase` (Etsy's MySQL/Vitess host registry: its `/mysqld` endpoint only, with no credentials).
- **Chef `fqdn:` queries can match nothing** on nodes that report no `fqdn` attribute, such as policyfile nodes. Use `name:`.
- **Some test fixtures are guesses.** Chef's empty result, GCP 403 bodies and Relbase's error bodies are marked `UNVERIFIED` in the e2e tests until they are replaced by recordings.

Found something else? [Open an issue](https://github.com/tspotts/helium-hellbender/issues).
