# Scheduled background sync

Back to the [README](../README.md).

`hh search` and the picker read only the Cache, so a scheduled `hh sync` keeps results fresh without you waiting on one. `auto_sync = true` does something similar whenever you run `hh`; a scheduler is for a refresh on a fixed schedule, even on days you don't run `hh`. Use either or both: they share a lock, so overlapping runs are safe.

Pick the scheduler for your system: [cron](#cron) (anywhere), [launchd](#macos-launchd) (macOS) or a [systemd timer](#linux-systemd-timer) (Linux). All of them run `hh sync`.

## cron

1. Find the absolute path of the binary: `command -v hh`.
2. Nothing else needs to be on `PATH`: no Source runs a tool. Cron starts with a minimal `PATH`, so use absolute paths.
3. Edit your crontab with `crontab -e`:

   ```cron
   PATH=/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin
   15 * * * * /home/you/bin/hh --config /home/you/.config/hh/config.toml sync > /home/you/.local/state/hh/cron-sync.log 2>&1
   ```

   This runs `hh sync` at 15 minutes past every hour. Adjust `PATH` to include the directories from step 2, and use absolute paths: cron does not expand `~`. Create the log's directory first (`mkdir -p ~/.local/state/hh`). `>` overwrites the log each run, so it never grows.

4. Test the exact command by hand first. Run it with an empty environment to mimic cron: `env -i HOME="$HOME" PATH=/usr/bin:/bin /home/you/bin/hh sync`.

## macOS launchd

Save this as `~/Library/LaunchAgents/com.github.tspotts.hh-sync.plist`, with your own paths. launchd does not expand `~` or `$HOME`, and starts jobs with a minimal `PATH`.

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.github.tspotts.hh-sync</string>
  <key>ProgramArguments</key>
  <array>
    <string>/Users/you/bin/hh</string>
    <string>--config</string>
    <string>/Users/you/.config/hh/config.toml</string>
    <string>sync</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin</string>
  </dict>
  <key>StartInterval</key>
  <integer>3600</integer>
  <key>RunAtLoad</key>
  <true/>
  <key>StandardOutPath</key>
  <string>/Users/you/Library/Logs/hh-sync.log</string>
  <key>StandardErrorPath</key>
  <string>/Users/you/Library/Logs/hh-sync.log</string>
</dict>
</plist>
```

Load it, and run it once to check it works:

```sh
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.github.tspotts.hh-sync.plist
launchctl kickstart -k gui/$(id -u)/com.github.tspotts.hh-sync
cat ~/Library/Logs/hh-sync.log
```

To stop it, run `launchctl bootout gui/$(id -u)/com.github.tspotts.hh-sync`. After editing the plist, `bootout` and `bootstrap` again. `RunAtLoad` syncs once at login; drop it if you don't want that. launchd appends to the log, so rotate or delete it now and then.

## Linux systemd timer

Create two user units. Put this in `~/.config/systemd/user/hh-sync.service`:

```ini
[Unit]
Description=hh sync

[Service]
Type=oneshot
Environment=PATH=%h/bin:/usr/local/bin:/usr/bin:/bin
ExecStart=%h/bin/hh sync
```

and this in `~/.config/systemd/user/hh-sync.timer`:

```ini
[Unit]
Description=Run hh sync hourly

[Timer]
OnCalendar=hourly
Persistent=true
RandomizedDelaySec=5m

[Install]
WantedBy=timers.target
```

`%h` is your home directory. Without `--config`, `hh` reads `~/.config/hh/config.toml`. Then enable it:

```sh
systemctl --user daemon-reload
systemctl --user enable --now hh-sync.timer
systemctl --user start hh-sync.service      # run once now to check it works
journalctl --user -u hh-sync.service        # the sync report and any errors
systemctl --user list-timers hh-sync.timer  # when it last and next runs
```

`Persistent=true` runs a missed sync when the machine next boots or wakes. A Scope that fails or is partial makes `hh sync` exit 5, so the unit shows as failed in `systemctl --user status hh-sync.service`. To keep timers running when you are logged out, run `loginctl enable-linger $USER`.

## Notes for every scheduler

- `hh sync` refetches every Source (or only those you name: `hh sync chef`), whether or not they are Stale. `stale_after` and `retry_after` only control the warning and `auto_sync`.
- The log holds one line per Source, such as `chef: ok (3 scopes, 120 hosts, 4 excluded)`. Failures appear there too.
- `hh sync` exits 5 if any Scope failed or was partial, which cron ignores (systemd marks the unit failed). To be told, wrap the command in a small script that checks the exit code and alerts you.
- If another sync is running, `hh sync` waits for it, then exits 0 without syncing again.
- GCP Sources need your Application Default Credentials (`gcloud auth application-default login`) to be valid when the job runs, and readable by it: `HOME` (or `CLOUDSDK_CONFIG`, or `GOOGLE_APPLICATION_CREDENTIALS`) must point at the right place. `hh` reads the file and never runs `gcloud`. Chef Sources need their client key file readable by the job (and, in profile mode, `~/.chef/credentials`, so `HOME` or `CHEF_HOME` must point at the right place); no tool is involved. Relbase Sources need only network access to the Relbase server: no tool and no credentials.
- The job runs as you, so it uses your config, your Cache and your credentials. A different user would build a separate Cache.
