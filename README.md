<p align="center">
  <img src="docs/assets/mascot.svg" alt="Hank, the helium-hellbender mascot: a happy purple hellbender peeking out of a terminal, tethered to a glowing helium star" width="160">
</p>

# helium-hellbender

`hh` searches hosts from GCP, Chef, Ansible inventories and Relbase (Etsy's registry of MySQL/Vitess database hosts) in a local cache and starts ssh to the one you pick. Type a few letters of a name, an IP or an attribute, and `hh` finds the host without you needing to know its FQDN. `hh exec` runs one Remote command on every host a query matches instead.

![Typing "web prod" narrows the host list to three hosts, with a tile for each Source that knows the highlighted host; Enter connects.](docs/assets/demos/teaser.gif)

- [Prerequisites](#prerequisites)
- [Install](#install)
- [Quick start](#quick-start)
- [Everyday commands](#everyday-commands)
- [More documentation](#more-documentation)
- [License](#license)

## Prerequisites

`hh` runs on macOS and Linux (amd64 and arm64). Windows is not supported.

| You need | When |
| --- | --- |
| `ssh` on your `PATH` | Always. `hh` hands the connection to it, and `hh exec` runs it once for each Host. |
| `gcloud` | Only to log in once for `gcp` Sources (`gcloud auth application-default login`). `hh` reads the credentials file that writes, or `GOOGLE_APPLICATION_CREDENTIALS`, and never runs `gcloud`. It stores no credentials. |
| Network access to Relbase | Only for `relbase` Sources. No tool and no credentials: `hh` makes one anonymous HTTP GET of the configured `/mysqld` URL per Sync. |
| Go (version in `go.mod`) | Only to build from source. No C toolchain is needed. |

## Install

### Homebrew

```sh
brew tap tspotts/hh
brew install hh
```

This works on macOS and Linux. The repository is private, so Homebrew needs your GitHub access: run `gh auth login` first, or export `HOMEBREW_GITHUB_API_TOKEN`. Upgrade with `brew upgrade hh`. See [ADR 0012](docs/adr/0012-homebrew-via-private-tap.md).

### Build from source

```sh
git clone https://github.com/tspotts/helium-hellbender.git
cd helium-hellbender
just build        # writes ./hh; needs just (brew install just), or run: go build ./cmd/hh
```

Move `./hh` somewhere on your `PATH`, for example `mv hh ~/.local/bin/`.

### Prebuilt binaries

Tagging `v*` publishes tar.gz archives for darwin and linux (amd64 and arm64) to [GitHub Releases](https://github.com/tspotts/helium-hellbender/releases), named `hh_<version>_<os>_<arch>.tar.gz`. The repository is private, so the release page and its download links need repository access; fetch an archive with the `gh` CLI instead:

```sh
gh release download v1.0.0 -R tspotts/helium-hellbender -p 'hh_*_darwin_arm64.tar.gz' -p checksums.txt
shasum -a 256 -c --ignore-missing checksums.txt
tar xzf hh_*_darwin_arm64.tar.gz hh
```

## Quick start

1. Create `~/.config/hh/config.toml` with at least one Source. `hh example-config` prints a sample with every setting at its default and every Source key, commented out except one live `static` inventory Source that reads `~/inventory/*.ini`; the same file is [`internal/config/config.example.toml`](internal/config/config.example.toml).

   ```sh
   mkdir -p ~/.config/hh && hh example-config > ~/.config/hh/config.toml
   ```

   The Example config's comments are the reference for every key and Template. To add one Source type to an existing config, append its entry: `hh example-config gcp >> ~/.config/hh/config.toml` (types: `inventory`, `gcp`, `chef`, `relbase`).

   Templates have no built-in defaults: every Source writes its own, and the Example's are a working starting point. Check your edits before you rely on them:

   ```sh
   hh sample chef     # fetch a few Hosts live and save them (private, outside the Cache)
   hh config check    # render every Template against the Samples, offline; exit 1 on any problem
   ```

   You can skip this step: if there is no file at the default location, `hh` writes the Example config there, says so on stderr and carries on with it (edit its `static` Source to point at your hosts). A path you name with `--config` or `HH_CONFIG` is never created: `hh` prints it with the `hh example-config` command and exits 1.

2. For GCP Sources, authenticate once: `gcloud auth application-default login`.

3. Run `hh`. The first run has an empty Cache, so it syncs first (`hh: cache is empty, syncing...`) and then opens the picker.


## Everyday commands

```sh
hh                         # open the picker over every host
hh web prod                # search; connect straight away if one host matches
hh admin@web prod          # same, connecting as user "admin"
hh web -- -A -L 8080:localhost:80   # everything after -- goes to ssh untouched
hh connect web prod        # "connect" is optional

hh search web              # print the matching FQDNs, one to a line; never connects
hh search --long web       # a table with the address and Sources
hh search web | xargs -I{} ssh {} uptime   # the names pipe into other programs
hh search --json policy_group:prod  # machine-readable output
hh exec web -- uptime      # run a command on every matching host; lists them and asks first
hh exec web --dry-run -- uptime     # print one ssh line per host and run nothing
hh exec -j web --yes -- uname -r    # one report that groups the hosts that printed the same
hh sync                    # pull every Source into the Cache
hh sync chef               # pull only the named Source(s)
hh sources                 # show each Source and Scope: last sync, staleness, host count, errors
hh sample chef --count 3   # fetch a Source live, save a Sample of its first Hosts, print every path
hh clear-cache             # delete the Cache; the next sync refills it
hh completion zsh          # print a shell completion script (zsh or bash)
hh init zsh                # shell integration: F3 and F4 in the Picker put "hh search <query>" or "hh exec <query> -- " on your prompt
hh example-config          # print a sample config.toml with every setting
hh example-config gcp      # print one Source type's entry, to append to your config
hh config check            # check every Template against the Samples (run hh sample first)
hh --version               # one line: hh (helium-hellbender) <version> (<commit>, <date>)
hh version                 # the build facts: commit, date, Go version, platform, repo (and the Wordmark on a terminal)
```

## Performance Baseline

`perf/baseline.json` records what the Picker frame, Search, the merge and a Cache load cost on 600 Hosts, and the heap a loaded Cache holds.

```sh
just perf          # holds those to the Baseline; run before goreleaser release
just perf-update   # re-records the Baseline from this machine
```

Allocations and bytes may pass 10% over the Baseline; time may pass 100% over it, as a tripwire for gross regressions only. The time figures were recorded on the machine named in the file, so re-record on yours before trusting a time failure. A Picker frame's allocations are also checked by `just check`. A change that moves the Baseline on purpose commits the `just perf-update` diff and says why in the PR.

## Profiling the picker

For contributors measuring the picker's CPU use:

```sh
go test ./internal/picker -run '^$' -bench ViewFrame -benchmem   # cost of one frame
go build -tags hhprofile -o hh-profile ./cmd/hh                   # a profiling build
HH_CPUPROFILE=cpu.pprof ./hh-profile                              # needs a TTY; quit the picker to write the file
go tool pprof -top hh-profile cpu.pprof
```

`HH_CPUPROFILE` exists only in binaries built with `-tags hhprofile`. The shipped binary ignores it, so the environment can never make it write a file.

## More documentation

- [Usage](docs/usage.md): queries, JSON output, connecting, running a command on every match (`hh exec`), picker keys, exit codes and shell completion.
- [Configuration](docs/configuration.md): settings, Sources, excluding hosts, narrowing a Chef or Relbase Source and how syncing works.
- [Templates](docs/templates.md): the functions and syntax for `host_name`, `keys` and `tile` Templates, with examples.
- [Scheduled background sync](docs/scheduled-sync.md): keep the Cache fresh with cron, launchd or a systemd timer.
- [Picker UI](docs/ui.md): layouts, tile flow and highlight styles.
- [Troubleshooting and known issues](docs/troubleshooting.md), including [`hh exec`](docs/troubleshooting.md#hh-exec)
- [Contributing](CONTRIBUTING.md) and [design decisions](docs/adr/)

## License

[MIT](LICENSE)
