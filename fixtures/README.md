# Fixtures

Real output from the reference host (flk 0.25.1, commit 7d76e6f, 2026-12-23:
nine apps, some of them stopped on purpose, no doctor warnings),
captured with the commands below by `./capture.sh` (read-only; run it
with no `flkt-*` test apps on the host and no test run going, anyone's:
their machines show in the lists and in doctor; then review the diff). The tests
find `minecraft-flk` by name and don't count on the host's other apps,
their order, what's stopped, the day's ports or the flk version, so a
recapture on any day should pass after `make snapshots`. Never edit them by hand. No secret values: `secrets list --json` has names and
digests only.

| File | Command |
|---|---|
| context-all.json / .txt | `flk context --all [--json]` |
| context-all-nohost.json | `flk context --all --json --no-host` |
| context-minecraft-flk.json | `flk -a minecraft-flk context --json` |
| context.txt | `flk context` (in ~, outside any app dir) |
| help-all.json | `flk help --all --json` |
| help-TOPIC.txt | `flk help TOPIC` for every topic help-all.json lists |
| doctor.json | `flk doctor --json` |
| apps-list.json | `flk apps list --json` |
| ports-list.json | `flk ports list --json` |
| status-minecraft-flk.json | `flk -a minecraft-flk status --json` |
| releases-minecraft-flk.json | `flk -a minecraft-flk releases --json` |
| volumes-minecraft-flk.json | `flk -a minecraft-flk volumes list --json` |
| secrets-minecraft-flk.json | `flk -a minecraft-flk secrets list --json` |
| machine-status.json | `flk -a minecraft-flk machine status ID` |
| logs-minecraft-flk.txt | `flk -a minecraft-flk logs -n 40 --no-tail`, through capture.sh's `mask_log`: a real server's log, so player names are player1, player2..., chat and commands are dropped, account UUIDs zeroed and outside addresses 203.0.113.1. The one fixture that isn't flk's output as it came |
| backups-APP.json | `flk -a APP volumes backups --json`, for every app with a volume (the host's Backups tab reads them all) |
| events-backups.txt | `flk events --all --json --since 14d`, the `backup.*` lines only and none of a `flkt-*` app: the Backups tab's history |
| backups-all.json | `flk volumes backups --all --json` (every app's in one call, flk 0.19.0: the host's Backups and Disk tabs) |
| volumes-flkt-lazyflk-s14.json / context-flkt-lazyflk-s14.json | `flk -a flkt-lazyflk-s14 volumes list --json` / `context --json`: a test app (flk's `tests/apps/static`, since destroyed) whose flk.toml has `[flk.backup] none = ["data"]` (`no_backup`), after a restore `--from` a file over `data` (a leftover) and one `--as data_restored`. Test-only |
| status-flkt-lazyflk-s15-restarted.json / -gave-up.json, context-flkt-lazyflk-s15.json, events-check-restart.txt, check-gave-up.json | `flk -a flkt-lazyflk-s15 status --json` (after the first restart, and after flk gave up), `context --json`, `events --json`, `check --json`: a test app (flk's `tests/apps/mcshadow`, since destroyed) with an exec check `on_failure = "restart"`, `failures = 1`, made to fail, and a `memory` check (flk 0.22.0, 0.25.0). Test-only |
| context-all-peers.json | `flk context --all --peers --json` (flk 0.24.0: this host and each peer's own context; a Steam account ID in an app's env is zeroed by `capture.sh`) |
| releases-, volumes-, secrets-, config-, backups-spaceengineers-flk.json | the same commands as minecraft-flk's, with `-H nexus`: an app on the peer (no log of it: the fake serves `logs-boot.txt`) |
| peer-doctor.json, peer-disk.json, peer-images.json, peer-machine-stats.json, peer-backups-all.json, peer-ports-list.json, peer-config-host.json | the host's own reads, on the peer: `flk -H nexus doctor --json` and so on, for its host tabs |
| events-peer.txt | `flk -H nexus events --all --json --since 7d`, the last 200 lines, no test apps |
| stop-check.json | `flk stop-all --check --json` (the host menu's "safe to reboot?"; stops nothing) |
| stop-check-flkt.json | the same with three test apps running (`flkt-lazyflk-s13a/b/c`, from flk's `tests/apps/static` without its mount, since destroyed): a's `[flk] before_host_stop` objects, b's agrees, c has none. Test-only |
| config-flkt-lazyflk-s13a.json | `flk -a flkt-lazyflk-s13a config show --json`: an app with `before_host_stop`. Test-only |
| images-prune-dry-run.txt | `flk images prune --dry-run` (the Disk tab's "can be freed") |
| config-minecraft-flk.json | `flk -a minecraft-flk config show --json` (same as without --json) |
| backups-sample.json | `flk -a flkt-lazyflk-m2 volumes backups --json` at flk 407ff4d: a test app (since destroyed) after one offline and one stop-mode backup |
| releases-warnings.json, config-warnings.json | `flk -a flkt-lazyflk-warn releases --json` and `config show --json` at flk fe20255: a test app (since destroyed) whose image has no CMD, so its release and config carry an image warning |
| releases-log.txt | `flk -a flkt-lazyflk-bl releases log`: the build log of a test app (tests/apps/hello, since destroyed), deployed for it. The fake serves it for any app |
| config-host.json | `flk config show --host`: host.toml as flk parses it, always JSON |
| backups-pruned.json | `flk -a enshrouded-flk volumes backups --json` at flk 39e07f4 (read-only, a real app): nightly backups whose older copies were pruned at backup_copy_to (`pruned_at`) |
| backups-verified.json | `flk -a flkt-lazyflk-bk volumes backups --json` at flk a04fcc6: a test app (since destroyed) after a backup, `volumes verify` and `volumes copy --dest` to a scratch dir |
| files-ls-PATH.json, files-cat-PATH.txt | `flk -a flkt-lazyflk-fs files ls data:/PATH --json` and `files cat data:/PATH` at flk ef6f865 (PATH's / as -, root for /): a test app (since destroyed) whose volume has a small tree. The fake serves them for any app and volume |
| events.txt | `flk events --all --json -n 60` at flk c0a98f4 (JSON lines; mostly the flk session's test apps). The fake serves it for any `events` command |
| events-host.txt | `flk events --all --json -n 100000 \| grep '"type":"host\.'` at flk 7a0b563: the host's own events (their `app` is null). The fake serves them after events.txt |
| status-, context-, config-, releases-flkt-lazyflk-s1.json, check-failing.json, ssh-mounts.json | `flk -a flkt-lazyflk-s1 status --json`, `context --json`, `config show --json`, `releases --json`, `check --json` (exit 2) and `flk ssh mounts --json` at flk 7a0b563: a test app (tests/apps/sftp with a volume and four checks, since destroyed) with its exec check failing (`flk exec -- touch /tmp/sick`) and /home/dev mounted. The fake serves check-failing.json for any app's `check --json` |
| config-flkt-lazyflk-s5.json | `flk -a flkt-lazyflk-s5 config show --json` at flk 9420297: a test app (tests/apps/hello, since destroyed) whose flk.toml has `[deploy] preflight`, `local_before` and `local_after`. The fake serves it for that name |
| status-flkt-lazyflk-s6.json, context-flkt-lazyflk-s6.json, check-suspended.json, disk-suspended.json | `flk -a flkt-lazyflk-s6 status --json`, `context --json`, `check --json` and `flk disk --json` at flk d166c1d while the machine of a test app (tests/apps/sftp with a volume; since destroyed) was suspended (`flk machine suspend`): state `suspended`, its `snapshot`, the check skipped, snapshots in the disk figures |
| status-flkt-lazyflk-s6-resumed.json | the same app's `status --json` after `flk machine start`: `resumed_at` |
| backups-window.json | `flk -a flkt-lazyflk-s7 volumes backups --to DIR --json` (flk 0.13.0; mcshadow from flk's tests without its port, a running machine) after three backups `--to DIR --no-copy`: mode stop, pause, live. `window_seconds` (3.4s down of 3.5s; 0.0s paused and live), `trimmed_bytes` null (no `discard` on the mount). Not recaptured |
| context-flkt-lazyflk-s8.json | `flk -a flkt-lazyflk-s8 context --json` (flk 0.13.0; mcshadow without its port) after `flk launch --no-deploy`, before its volume and its first deploy: two next steps of kind `setup`. Not recaptured |
| events-host-start.txt | `flk events --all --json --since 2026-12-11T01:20:00Z`, the lines before 01:35Z and none of a `flkt-*` app (flk 0.13.1): the reference host's reboot of 2026-12-11, its machines stopped and started again with reason `host`. Not recaptured (flk rotates its events) |
| context-flkt-lazyflk-s9b.json | `flk -a flkt-lazyflk-s9b context --json` (flk 0.13.1; mcshadow with host port 39209, since destroyed) while a second test app (flkt-lazyflk-s9a) held that port: a next step of kind `info` ("host port ... is held by another machine"). Not recaptured |
| config-flkt-lazyflk-s8.json | the same app's `config show --json` with `discard = true` on its mount (`machine_config.mount_specs`). Not recaptured |
| backups-trimmed.json | the same app's `volumes backups --to DIR --json` after a pause-mode backup `--to DIR --no-copy` with that mount: `trimmed_bytes` (4096). Not recaptured |
| backups-kept-as.json | the same app's `volumes backups --json` (`[flk.backup] keep = 2, keep_daily = 3`) after a backup while suspended and one after the resume, both `--no-copy`: `kept_as`, mode `suspended` |
| events-suspend.txt | `flk -a flkt-lazyflk-s6 events --json -n 100`: `machine.suspended`, `machine.resumed` from a snapshot. The fake serves them after events-test-app.txt |
| events-follow-live.txt | the `follow.live` line of `flk events --all --json --follow -n 2` (flk 0.10.0: its mark between history and live, no event). The fake serves it last |
| check-passing.json, check-stopped.json | the same app's `check --json` before the check failed, and with its machine stopped (every row skipped) |
| check-host.json | `flk check --host --json`: the host's checks as rows (it keeps what it finds, like the timer's run every 5 minutes, so capture.sh leaves it out) |
| logs-boot.txt | `flk -a flkt-lazyflk-s1 logs -i ID --boot --no-tail`: the machine's log from its boot line on. The fake serves it for any `logs --boot` |
| backups-skipped.json | `flk -a flkt-lazyflk-s1 volumes backups --json` after `volumes backup data --no-copy` and then `volumes backup data --if-changed --no-copy` (machine stopped): the backup has `checked_at` |
| volumes-restored-from-app.json | `flk -a flkt-lazyflk-s1b volumes list --json` after `volumes restore data --from-app flkt-lazyflk-s1`: a second test app (since destroyed) |
| events-test-app.txt | `flk -a flkt-lazyflk-s1 events --json -n 100`, then flkt-lazyflk-s1b's: checks, a stop with its reason, a skipped backup. The fake serves them last |
| lazyflk-APP.toml | each app's `.lazyflk.toml` (next to its flk.toml), copied as is: its own actions for lazyflk's menu. --demo and the tests read these, never the host's |
| df.txt | `df -k --output=target,size,used,avail,pcent MOUNT_DIRS...` (the `mount_dirs` of context-all.json, which start with the state dir) |
| machine-stats.json | `flk machine stats --all --json` |
| disk.json | `flk disk --json` |
| volumes-flkt-lazyflk-s12.json, disk-leftovers.json | `flk -a flkt-lazyflk-s12 volumes list --json` and `flk disk --json` (flk 0.16.0) after one `volumes restore world` on a test app (since destroyed): `restore_leftovers`. Not recaptured by capture.sh |
| images.json | `flk images --json` |

Host commands for the providers (SPEC 10), as run by lazyflk:

| File | Command |
|---|---|
| podman-ps.json | `podman ps -a --external --format json` (none at capture; the tests use a stub for leftovers) |
| podman-images.json | `podman images --format json` |
| lsblk.json | `lsblk -e7 -b --json -o NAME,PATH,TYPE,SIZE,FSTYPE,FSSIZE,FSAVAIL,MOUNTPOINTS,MODEL` |
| lsblk-snapshot.json | the same, at flk 6183c62, while an LVM snapshot of /data/minecraft existed (since removed); not recaptured |
| systemctl-show-sockets.txt | `systemctl show -p Id,LoadState,ActiveState ssh.socket`: ssh's socket unit, asked for when ssh.service is stopped (idle between connections); in this capture ssh was running, so the tests build the idle case |
| systemctl-show.txt | `systemctl show --timestamp=utc -p Id,Description,LoadState,ActiveState,SubState,UnitFileState,ActiveEnterTimestamp,StateChangeTimestamp,MainPID,Result,NRestarts` for flk's units and the default pins |
| id-groups.txt | `id -Gn` |
| buildah-version.txt | `buildah --version` (present: build containers are removed with buildah rm) |
| journal-chrony.txt | `journalctl -u chrony.service -n 40 --no-pager -o short-iso` |
