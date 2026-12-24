# Changelog

What changed in lazyflk, by version, for someone who runs it. Newest
first. Open work and the plan are in `TODO.md`; scope and principles in
`SPEC.md`.

How versions work:

- `lazyflk --version` prints the version and the commit it was built
  from. A build at a tag says `v0.2.0`; one after it says so
  (`v0.2.1-0.DATE-COMMIT`, `+dirty` with uncommitted changes).
- The number is `0.MINOR.PATCH`. A release that adds a screen, a key or
  an action raises MINOR; one with only fixes raises PATCH. Each release
  is the tag `vX.Y.Z`.
- lazyflk works with an older flk: what a newer flk added is offered
  only where that flk's own command table lists it, and elsewhere
  lazyflk says which flk brings it ("needs flk 0.6.0 or later"). Each
  entry below names the flk version its feature needs; flk's own
  `CHANGELOG.md` says what each flk version added.
- Work on main since the last release is under "Unreleased".

## Unreleased

## 0.18.0 (2026-12-23)

The other host, in full view. Still only looked at. TODO.md, sprint 18.

### Added

- **Another host's own tabs:** Services, Ports, Disk, Backups and
  Images beside Health and Events, drawn by the code that draws this
  host's, each from the same command sent there (`flk -H nexus doctor
  --json`, `ports list`, `disk`, `volumes backups --all`, `images`).
  Each is read while its tab is open.
- **Its Health tab reads its own doctor:** every check with flk's
  hint, the memory line, root's setup record.
- **Live numbers for its machines** (cpu, memory, uptime) on an app's
  and a machine's Overview there, from that host's `machine stats`.
- **The row cursor on its Events** (`i`): the event whole, a deploy's
  build log, `g` to its app or machine there.
- **What is offered on another host goes by that host's flk**: its own
  command table is read (`flk -H HOST help --all --json`), so two
  hosts on different flk versions each show what theirs can do.

### Fixed

- **This host's Backups and Disk tabs counted another host's
  volumes** (0.17.0): with a peer in the tree, its volumes showed
  under this host as "never backed up". They are this host's only
  again; the peer's are on the peer's own Backups tab.

### Not shown for another host

- How full its filesystems are (the Disk tab's bars come from `df` on
  the host lazyflk runs on), and the Storage, Podman and Services
  sections, which read this machine directly. `ssh -t HOST lazyflk`
  shows them.

## 0.17.0 (2026-12-23)

The other host, to look at. TODO.md, sprint 17.

### Added

- **Other flk hosts in the tree (flk 0.24.0).** When this host knows
  other flk hosts (`flk peers`), each comes last in the tree: its
  name, a line for the host (health, how many warnings, its flk
  version when it isn't this host's), then its apps with their
  machines, volumes and ports. They are asked together, over ssh,
  every 30s (`flk context --all --peers --json`), apart from this
  host's own refresh: a slow or dead ssh holds nothing up. A host
  that can't be asked says why and keeps what it last said, with its
  age. With no peers, or a flk before 0.24.0, nothing changes.
- **An app on another host has the same tabs**, read there: the
  command shown is the one you would type (`flk -H nexus -a APP
  releases --json`). Overview comes from that host's context; Logs
  (and following them), Ports, Volumes, Releases, Secrets and Config
  as on this host; Events are read every 30s (`flk -H HOST events
  --all --json --since 7d`), not followed.
- **The other host's own tabs:** Health (flk version, address, boot,
  its checks' problems with flk's hints, flk's services) and Events.
- **Needs attention** lists what another host's flk says needs doing,
  led by the host's name, and a host that can't be asked.
- **`/` finds an app by its host** (`/nexus`).

### Changed

- **lazyflk only looks at another host.** Its apps' menus keep what
  looks (logs, build log, check now); every key that would change
  something answers "on nexus: lazyflk only looks at another host; to
  act there: ssh -t nexus lazyflk", and a command for another host is
  refused where commands run unless it only looks. The file browser
  reads a volume there and writes nothing.
- README: other hosts, and `FLK_SSH` for one shared ssh connection.

## 0.16.0 (2026-12-23)

The file browser writes. TODO.md, sprint 16.

### Added

- **Copy in, new directory, delete in the file browser.** On a
  volume's live files (volume menu, `f`), with its machine stopped:
  `p` copies a file or directory of this host into the directory shown
  (`flk files cp LOCAL VOL:DIR`, with an optional `--owner`; a leading
  `~/` in the path is your home), `n` makes a directory (`flk files
  mkdir`, optional owner) and `d` deletes the entry under the cursor
  (`flk files rm`, `--recursive` for a directory), confirmed by typing
  its name. The listing reloads when the command ends.
- Where nothing is written, the key says why: a running machine
  ("stop it first"), a backup (only read), `--read-only`, an app that
  isn't a test app under `--test-apps`, a flk without these commands.

### Changed

- The browser's footer names the new keys; on a narrow terminal it
  leaves out moving and refresh (`r`), which still work.
- Fixtures recaptured at flk 0.25.1.

## 0.15.0 (2026-12-23)

Checks that act, and waiting for a quiet moment. TODO.md, sprint 15.

### Added

- **A check that restarts its machine (flk 0.22.0).** On a machine's
  Overview, a check with `on_failure = "restart"` has a second line:
  "restarts the machine after 3 failed runs in a row", how many failed
  so far, "restarted it twice", and once flk stopped trying "gave up
  after 3 restarts: left as it is until the check passes". On the
  Events tabs a stop for it says "its check kept failing: flk restarts
  it".
- **A machine that keeps falling over (flk 0.25.0).** Its Overview
  says "keeps falling over: brought back 3 times within 1h". flk's own
  step for it shows under Needs attention as every step does.
- **Safe to reboot? can wait (host menu, R; flk 0.21.0).** "wait until
  nothing objects" asks the apps again every 15s, for a time you give
  (10m), and still stops nothing: `flk stop-all --check --wait-hooks
  TIME`. What flk said while it waited stays under the answers.
- **Test notify (host menu, N; flk 0.22.0).** Runs the host's notify
  command with a sample event (`flk check --test-notify`). Offered
  once host.toml has a `notify` command; not under `--read-only`,
  since whoever the command tells is told.

### Fixed

- Safe to reboot? drew flk's JSON raw when flk also printed to stderr
  (it does while waiting).

## 0.14.0 (2026-12-23)

What flk 0.18 to 0.23 brought to backups, and a few words for 0.22's
checks that restart. TODO.md, sprint 14.

### Added

- **Restore a file (a volume's menu, i and I; needs flk 0.20.0).** An
  ext4 image from anywhere (a copy at `backup_copy_to`, a backup made
  on another host) restores over the volume (i: its machine stopped,
  the volume's name typed, the current image kept aside) or into a new
  volume (I: nothing stops). `flk volumes restore NAME --from FILE`.
- **Volumes meant to have no backup (needs flk 0.23.0).** A volume the
  app's flk.toml names in `[flk.backup] none` says "none, on purpose"
  on its Overview and its Backups tab, and comes last on the host's
  Backups tab ("1 meant to have none"), apart from the ones nobody
  backed up yet.
- **Memory kept for the host (flk 0.18.0).** With `memory_reserve_mb`
  set, the memory line on the host's panel and Health says so ("4.0G
  kept for the host"), and warns when the machines and it pass what
  the host has. The settings form explains `memory_reserve_mb`,
  `notify` and `notify_events`.
- **A machine restarted by its check (flk 0.22.0).** `check.restart`
  and `check.gave_up` are problems on the Events tabs, and a stop or
  start with reason `check` says "restarted by its check, which kept
  failing".

### Changed

- The host's Backups and Disk tabs read every app's backups in one
  call (`flk volumes backups --all --json`, flk 0.19.0) where they
  made one per app. An older flk is asked app by app as before.
- Fixtures recaptured at flk 0.25.0.

## 0.13.0 (2026-12-22)

"Safe to reboot?": ask the apps before a planned stop of the host.
TODO.md, sprint 13.

### Added

- **Safe to reboot? (host menu, R; needs flk 0.17.0).** Runs `flk
  stop-all --check --json`, which stops nothing: flk runs the `[flk]
  before_host_stop` command of every app with a running machine and
  lazyflk shows what each said. The verdict comes first ("1 app objects
  to a stop of the host now."), then the apps that object with their
  reason and the command that was asked, the ones that agree, and the
  ones not asked because they have no such key. When no app has the
  key it says so: nothing objecting is then no answer. It asks before
  it runs, since the apps' commands run on the host.
- The check only looks, so it is on the host's menu and runs under
  `--test-apps` and `--read-only` too.
- **Config tab:** an app's `[flk] before_host_stop` is on the summary
  ("reboot?"), and the key is explained with the others (i, K) from
  flk's own table.

### Changed

- Fixtures recaptured at flk 0.17.0, with the host's own answer to the
  check (`stop-check.json`) and one from three test apps
  (`stop-check-flkt.json`: one objects, one agrees, one isn't asked).

## 0.12.0 (2026-12-22)

Logs that keep up through flk, a reboot you can read in the history,
and looking allowed everywhere. TODO.md, sprint 12.

### Added

- On the Events tabs, a boot and a shutdown are lines across the
  history: "the host booted", "flk's units were restarted", "the host
  is going down", with how many machines flk set out to start or stop
  (flk 0.15.0). They show in every app's and machine's Events too.
- A machine event with the reason `host` says which it was ("the host
  booted", "the host was going down", "flk's units were restarted"),
  on its row and in its box, when flk sent the line before it. From an
  older flk it says "the host came up, or flk's services were
  restarted" as before.
- Under `--test-apps` and `--read-only`, the host menu's prune images
  and free space stay on the menu: their "look first" (a dry run) runs,
  and the removal in the same form is refused with the reason.

### Changed

- An app's log follows a new machine through flk (flk 0.16.0): `flk
  logs -f` goes on to it by itself, under a line with the machine's
  name, and the view no longer starts over and loses what it showed.
  With an older flk, lazyflk waits 3 seconds for that line and then
  follows again as before.
- A log that flk ends because the app, or the one machine followed, was
  destroyed says "ended: it is gone", not "ended with an error" (flk
  0.16.0).
- Under `--read-only`, the footers and hint lines of the Releases,
  Backups and Events rows name only the keys that work there (no `r
  roll back`, `t restore`, `f fix`).
## 0.11.0 (2026-12-22)

What flk 0.14.0 and 0.15.0 brought: a boot told from a restart of
flk's units, a Disk tab with sizes for what can be freed, the images a
restore keeps aside. TODO.md, sprint 11. All of it shows only where
the flk in use has it.

### Added

- The host's Health tab says which it was the last time flk's services
  brought the machines up: "The host booted" or "flk's units were
  restarted", and how many machines flk set out to start (flk 0.15.0,
  its `host.started` event). With an older flk, or the one time flk
  can't tell, it says "a boot of the host, or a restart of flk's
  units" as before.
- The host's Health tab has "up since": when the host booted (flk
  0.15.0).
- On an Events tab, `host.started` and `host.stopping` are under the
  kind "machines" (`t`), with the machines they brought up or down.
- The host's Disk tab (flk 0.14.0): what the container engine's image
  store holds, and under "Can be freed" how much `flk images prune`
  would free of it ("about" when flk counted layers, "at most" when it
  could only add whole image sizes). Before, lazyflk had flk's counts
  and no sizes.
- "Where it lives" on the Disk tab (flk 0.14.0): the filesystem and
  device under flk's state, the backups and their copies, a warning
  when two of them share one filesystem, and a note when the state's
  filesystem can't reflink (a backup then holds its machine for the
  whole copy).
- The images a restore keeps aside (flk 0.14.0): a volume's Overview
  lists them, the Disk tab counts them under "Can be freed", and the
  volume's menu has `d`, delete kept images (`flk volumes restore NAME
  --discard-previous`), confirmed by typing the volume's name.
- Host menu, prune images (`P`): look first is the default (`flk apps
  prune --dry-run`, flk 0.14.0), also with the backups `B` would
  delete.
- `c` in a release's box copies the command that rolls back to it
  (`flk -a APP releases rollback vN`), also under `--read-only`.

### Changed

- With flk 0.14.0 the Disk tab no longer runs `flk images prune
  --dry-run` for its counts: `flk disk --json` has the figure.
- History rewritten on 2026-12-21 to mask a player's name, an account
  id and outside addresses in old versions of the minecraft log
  fixture and its snapshots. Every commit and tag has a new hash;
  no file at any release changed otherwise.

## 0.10.0 (2026-12-21)

"What happened here?": the Events tabs narrowed and widened, what
came back after a host start, copy with `c`. TODO.md, sprint 10.

### Added

- On an Events tab, `t` goes through the kinds of event shown: all,
  problems (what failed, exited, was rolled back or dropped), deploys,
  backups, machines, checks. The cursor (`i`) and its keys work on
  what is shown, and stay on their event when it still is. A type a
  newer flk adds is always under "all".
- `b` reads further back than the newest events flk sends: the last
  day, 7 days, 30 days (`flk events --since`). New events keep
  arriving at the top. Both choices hold on every Events tab until
  changed, and the tab's third line says them. A tab draws its newest
  1500 events and counts the rest.
- The host's Health tab says what came back the last time flk's
  services brought the machines up, for a day: which started cold,
  which went on from a snapshot (flk 0.11.0), whose snapshot couldn't
  be used, and which were taken down and aren't running. flk's events
  don't tell a boot of the host from a restart of flk's units, so
  lazyflk says "a boot of the host, or a restart of flk's units"
  (asked of flk).
- `c` copies to the clipboard (OSC 52, so it works over ssh): the flk
  command in a confirm box, where the box stays open, and the event
  as flk sent it in an event's box. Secret values are never part of
  a shown command.
- The Config tab's summary says `[flk] on_host_stop` (flk 0.11.0):
  whether the app's machines stop or are suspended when the host goes
  down.

### Changed

- Copying the command in a command's output and in the command log is
  `c`, no longer `y`: `y` is "yes" and nothing else.
- "set secret" and "unset secret" say what happens to a suspended
  machine: flk wakes it from its snapshot, stops it and boots it
  again, so what was in memory is gone; staged, it stays suspended.

## 0.9.0 (2026-12-21)

The cursor on the rest of the lists, a Config tab that explains its
keys, and a filter on the tree. TODO.md, sprint 9.

### Added

- The Config tab lists the keys the app's flk.toml sets, each with its
  value, above flk's own output. `i` puts the cursor on them: the key
  under it shows flk's description, its type and its default, and
  whether the file only repeats the default. A key flk doesn't know (a
  typo, or a newer flk's) is marked, and so is a fly.toml key flk
  accepts and doesn't use. `enter` finds the key among all of flk's;
  `K` opens that whole table, by section, with the app's own values
  marked, and `/` searches it. All of it is flk's own (`config show
  --json`, `help --all --json`): with a flk that has neither, the tab
  is as before. Nothing here changes the file; `E` edits it.
- `i` on an app's Releases tab: `enter` shows a release whole (image,
  rootfs, machines on it, kernel, the backups its deploy took, its
  build log's file, why it failed, flk's warnings about its image),
  `l` opens its build log, `r` starts a roll back to it.
- `i` on a volume's Backups tab: `t` restore, `a` restore as new, `v`
  verify and `c` copy start from the backup under the cursor, and `f`
  browses that backup's files.
- These are the menu's own actions: the same form, with the row
  already chosen, and the same confirm box with its flk command.
  `--test-apps` and `--read-only` hold for them as they do in the
  menu. A row an action can't take (a release whose image is gone,
  the current one) says so and opens nothing.
- A click on a row puts the cursor there, and turns it on; a click on
  the row it is on is `enter`.
- `/` filters the tree: part of an app's, machine's or volume's name,
  a machine's id, or a state (`problem`, `stopped`, `suspended`,
  `running`). The tree narrows as you type; `enter` keeps the filter
  (shown beside "Apps"), `esc` shows every app again. Apps it shows
  are unfolded. It only hides lines: an action still takes the line
  under the cursor, and its confirm box still names it.

### Fixed

- A step flk marks as only informing (a host port another machine
  holds, which this one gets when that stops) made its app look like
  one with a problem: `!` in the tree, sorted first, `!` on its
  Overview. Now it shows with a dot there, as it did in Needs
  attention, and the app sorts and folds as a healthy one.

## 0.8.0 (2026-12-21)

A cursor on the lists, and flk 0.13.0's trim. TODO.md, sprint 8.

### Added

- `i` puts a cursor on a tab's rows, on the Events tabs and the host's
  Backups tab: up and down move it (not the tree's selection), the tab
  scrolls with it, esc takes it off. On the Events tabs it stays on
  its event while new ones arrive; on the first row it rides the
  newest.
- On an event: `enter` shows it whole (the detail unshortened, the
  time, every field flk sent, also those a newer flk adds); `g` goes
  to its machine in the tree, or its app when the machine is gone; `l`
  on a deploy's event opens that release's build log, or a failed
  build's own log; `f` on a `host.problem` offers its fix while the
  problem is still open.
- On a row of the host's Backups tab, `enter` goes to that volume, on
  its Backups tab, where its actions are.
- Events say why a machine stopped, started, paused or was suspended,
  in words: "for a backup", "the host went down, or flk's services
  were restarted", "flk stop-all, by hand", "its restart policy" (flk
  0.11.1 has the reason right on every machine). A reason lazyflk
  doesn't know is shown as flk sent it.
- Volume menu `T` trim (`flk volumes trim`, flk 0.13.0): the running
  machine gives the blocks of deleted files back to the host. flk
  refuses, and says how to turn it on, when the mount has no
  `discard = true`. A volume's Overview says when its mount has it.
- The Disk tab's free-space view also shows the disks the backups and
  their copies are on (`backup_dir`, and `backup_copy_to` when it is a
  local dir), and a nearly full one is in Needs attention like the
  others.

### Fixed

- An app's Logs view stayed on a destroyed machine's console and never
  showed the app's new machine (`flk logs -f` lists the consoles
  once). It now follows again when a machine it doesn't know boots,
  and says so. A single machine's own view says when its machine is
  gone. A deploy that updates a machine in place was always fine.

### For developers

- New fixtures from a test app (flk 0.13.0): its context before the
  first deploy (two `setup` steps), its config with `discard` on a
  mount, a backup's row with `trimmed_bytes`. `df.txt` has the backup
  disks' rows after flk's `mount_dirs`.

## 0.7.0 (2026-12-21)

Backup health and where the disk went (flk 0.12.0 and 0.13.0).
TODO.md, sprint 7.

### Added

- Host tab **Backups**: every volume on the host in one list, the ones
  to look at first. Each row says how old the newest backup is, its
  check and verify, whether it was copied, how many backups there are
  and their size beside what the newest holds, and has a strip of the
  last 14 days: backed up, nothing new (`backup --if-changed` skipped
  it), failed, nothing. A volume with a failed backup or check comes
  first, then one older than `backup_warn_days` with no skip since,
  then one whose copy is late or failed. Volumes never backed up are
  last and dim: flk can't say whether that is meant. Read-only; the
  actions stay on each volume. (The Images tab is key 7 now.)
- Host Disk tab: "Can be freed" leads what flk uses: what `flk images
  prune` would remove (its dry run, so counts, not sizes), images of
  apps that are gone, backups no keep rule holds, each with where the
  action is. Apps and backups are listed largest first, the apps with
  a total, the backups with their share of the backup dir and what
  each volume's newest backup holds. flk doctor's line on the backup
  dir (now, at the keep counts, free) closes the list.
- A backup says how long the machine waited, where flk measured it
  (flk 0.12.0): "machine down 3.4s of 3.5s", "machine paused 0.0s of
  5.0s", "copied live 0.0s of 5.0s". The back up confirm says how long
  it was last time.
- A backup of a volume mounted with `discard` says what the machine
  gave back to the host first (flk 0.13.0, `trimmed_bytes`).

### Changed

- Needs attention reads flk's kind of each step: "all good" (kind ok)
  is no entry; what a new app still needs (setup, `→`) and what only
  informs (info, `·`) come after the problems. A kind lazyflk doesn't
  know stays a problem.

### For developers

- Fixtures recaptured at flk 0.13.0 (deccc68). `capture.sh` now takes
  every app's `volumes backups --json`, the backup events of the last
  14 days without test apps' (`events-backups.txt`) and
  `images prune --dry-run`. `backups-window.json` is a test app's
  stop, pause and live backups with `window_seconds`.

## 0.6.0 (2026-12-09)

Machine snapshots (flk 0.11.0) and backups kept by day and week (flk
0.10.0). TODO.md, sprint 6.

### Added

- A suspended machine has its own mark (`◐`) in the tree, counts as down
  on purpose like a stopped one (no entry in Needs attention; an app
  with every machine suspended folds as "suspended"), and its Overview
  says what start goes on from: the snapshot's size, since when, and a
  warning when it can't be loaded any more. A running machine that came
  back from a snapshot says so.
- Machine menu `z` suspend (`flk machine suspend`). Start (`s`) on a
  suspended machine asks: from its snapshot, or cold (`--cold`, the
  snapshot dropped), and the confirm says which. Stop, deploy and
  destroy app say that flk resumes a suspended machine first.
- Host menu fix setup is off while a machine is suspended, with the
  machine named: flk setup refuses then.
- Backups say why each one stays (`kept as last, daily`), or that it
  goes at the next backup. Back up's form has "keep by day" and "keep
  by week" for one run (`--keep-daily`, `--keep-weekly`); the host
  settings form has help for the four new `backup_keep_*` keys.
- Storage: a snapshot column in what flk uses, while there is one.

### Fixed

- flk 0.10.0's mark between history and live in the events it follows
  (`follow.live`) showed as an odd event at every start. It is skipped.
- A menu longer than the screen (a machine with many actions of its own,
  at 80x24) ran off the bottom, footer included. It shows the part
  around the selection and counts what's above and below.

## 0.5.0 (2026-12-05)

Two things flk added after 0.8.0 (TODO.md, sprint 5).

### Added

- A deploy from lazyflk runs the app's `[deploy] local_before` and
  `local_after` commands on the host lazyflk runs on, as you. The
  deploy's confirm names them before you press y, Config shows them
  beside `preflight` and `before_roll`, and the deploy form has "local
  hooks: skip them" (`--no-local-hooks`). An app without them gets
  neither the field nor the words.

### Changed

- The host settings form goes by flk's own list of host.toml keys
  (`host_keys` in `flk help --all --json`): which are numbers, lists or
  tables, and a number's limits, said in the field's help and checked
  before flk is asked (disk_warn_percent: 1 to 100). A key a newer flk
  adds gets the right kind of field by itself. With a flk before the
  list, the form is as it was.

## 0.4.1 (2026-12-05)

### Changed

- `--read-only` keeps what only looks. Enter opens a menu of those
  actions alone: check now (`flk check`), logs, the build log, a
  machine's record, health. Before, the menus were off altogether. In
  Needs attention, "check again" and copying a root step work too.
  Nothing that changes anything is listed, and a command that would is
  refused where it runs as well.

## 0.4.0 (2026-12-05)

Whose a host fix is, and what root's setup left on record (TODO.md,
sprint 4; flk after 0.8.0).

### Added

- Health: a failing host check whose fix is root's says so under its
  hint: lazyflk doesn't run it, enter on the host copies it. Where flk
  found this user has no sudo, it is worded for sending to an admin; the
  host menu's copy entries and Needs attention say the same.
- Health ends with "Host setup": who root's `setup-host.sh` set flk up
  for, when, with which flk, and what it found where this user can't
  look (ufw, firewalld, Docker's rules, the sudo rule).
- Host menu `f` fix setup (`flk setup --fix`): the fixes that need no
  root. It is also the fix Needs attention offers for a host step it
  repairs (podman's short image names, a missing firecracker or guest
  kernel).

## 0.3.0 (2026-12-05)

What flk 0.4.0 to 0.8.0 know about a machine, a release and a backup,
and the actions that came with them (TODO.md, sprint 3).

### Added

- Logs: `b` reads one machine's log from its latest boot on (`flk logs
  --boot`, flk 0.6.0), opened at the boot's first line; `b` again is the
  last lines. A boot longer than the viewer keeps shows how it began and
  its newest lines, with a line saying what's left out.
- Machine Overview: the root disk's size, and the kernel its latest boot
  ran. A running machine says when the host has another kernel since:
  it boots that one at its next start (flk 0.7.0).
- Machine menu `g` extend root disk (`flk machine extend`, flk 0.4.0):
  for a / that filled up. A running machine is restarted for it, and
  the confirm says so.
- Directories of a machine mounted on the host (`flk ssh mount`, flk
  0.5.0) show on the app's and the machine's Overview, with a warning
  when the machine is stopped or gone; app menu `M` unmounts one, or all.
  Mounting stays on the command line.
- App and volume menu `F` restore from another app (`flk volumes restore
  NAME --from-app APP`, flk after 0.8.0): that app's backup as a new
  volume of this one, for a restore drill. A volume made that way says
  whose backup it was.
- Releases: where another host sent a release from (flk 0.8.0), and its
  guest kernel, on the current release and where an older one differs.
- Config: each check says its kind (exec, disk and udp were shown as a
  port) and its interval; the deploy's `preflight` and `before_roll`
  commands; `[flk] log_max_mb`.
- Deploy's form: "before_roll: skip it" (`--no-before-roll`, flk after
  0.8.0).
- Backups: one a later `backup --if-changed` found nothing new since
  says "current as of" then, and why.
- App menu `B` build log asks which build when flk has several logs: the
  newest, or a release's. After a failed deploy, `l` in its output opens
  the build's log.

## 0.2.0 (2026-12-05)

Health while running, for flk 0.6.0 and later (TODO.md, sprints 1 and 2).

### Added

- A machine's tree line says how its checks are: `✘ NAME` when one is
  failing (its app gets the `!` and sorts first, and Needs attention has
  flk's step, once), `✔` when flk keeps checking and all is well.
  Nothing when nothing is known: no checks, only checks a deploy runs,
  or none run since the boot (needs flk 0.6.0).
- Machine Overview lists every check: passing or failing and for how
  long, the failing one's detail, its type, and how often flk tries it.
  The app's Overview names a failing check on its machine's line.
- `C` check now, on a machine, an app and the host (`flk check [-i ID]`,
  `flk check --host`; flk 0.6.0, the host's 0.7.0): runs the checks and
  shows flk's table. It only looks, so `--test-apps` lets it run on any
  app, and `flk check` in the palette (`:`) too. When a check fails the
  job says "a check is failing", not that the command failed. On an
  older flk the menu says which flk has it.
- Needs attention: a failing check's fix is "check again", run at once.
- Health leads with the host's memory: available, total, and what the
  machines are set to use (a warning when that is more than the host
  has; flk after 0.8.0).

- Events about the host (`host.problem`, `host.recovered`; flk 0.7.0)
  show on the host's Events tab as the host's, and a live one makes
  lazyflk ask `flk doctor` again at once, so Health and Needs attention
  follow within a second instead of half a minute.
- Events: `host.problem` is a warning, `*.recovered` is good news, and a
  stop or start with no other detail says why (`(deploy)`, `(backup)`,
  `(host)`...; flk after 0.8.0).
- Host settings (host menu `c`): `backup_warn_days`, `disk_warn_percent`
  (flk 0.7.0) and `name` (flk 0.8.0) have their descriptions, and
  `disk_warn_percent` takes a whole number.
- The guides (`H`) list flk's `remote` guide (flk 0.8.0).

### Fixed

- Host settings offered `[peers]` as a text field (flk 0.8.0 lists it
  among its keys). It is a table, which `flk config set` can't write, so
  the form leaves it to the file and says so.
- "Boot service installed" goes by the doctor check's id (flk 0.7.0),
  not by the wording of its label.

### Inside

- Fixtures recaptured at flk 0.8.0 plus (commit 7a0b563), with new ones
  from a test app for checks while running, an ssh mount, a skipped
  backup, a restore from another app and a boot's log.
- lazyflk reads flk's new fields (checks, kernel, root disk, ssh mounts,
  host memory, the setup record, a release's origin); the screens that
  show them come in the next releases.

## 0.1.0 (2026-11-11, commit e3bdb98)

Everything up to here, named afterwards (on 2026-12-05): v1 of the SPEC
and what followed it. For flk 0.4.0; it works with older ones.

- The main view: apps, machines, volumes and ports in a tree, with
  Needs attention and its fixes; healthy and stopped apps fold.
- Tabs for an app (releases, config, volumes, secrets, ports, events),
  a machine (logs, events, record), a volume (backups) and the host
  (health, events, services, ports, disk, images).
- Logs that follow, the serial console, a shell and one-off commands in
  a machine.
- Actions with a confirm that shows the flk command: deploy, roll back,
  start, stop, restart, scale, secrets, back up, verify, copy, restore,
  move, browse files, destroy; host settings and freeing space.
- The command palette (`:`) from flk's own command table, flk's guides
  (`H`), an app's own actions (`.lazyflk.toml`), the mouse.
- `--demo` (captured output, nothing runs), `--read-only`,
  `--test-apps PREFIX`.
