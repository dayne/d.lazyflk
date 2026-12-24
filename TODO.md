# lazyflk TODO

lazyflk's own backlog. What lazyflk needs from flk is in flk's `TODO.md`
("For lazyflk", github.com/dayne/d.flk) and SPEC section 9; G1–G11 are done.

## Open (gathered 2026-12-05; all done by sprints 8 and 9 below)

Everything below this section is done or is history, unless it is
listed here.

- [x] `fixtures/logs-minecraft-flk.txt` is the real server log:
  capture.sh masks it since 2026-12-05 (`mask_log`: player names, chat,
  commands, UUIDs, outside addresses). Names are learned from the lines
  that introduce a player, so read the diff after a recapture. The
  commits before this one still have the unmasked captures.
- [x] flk.toml keys from `flk help --all --json` (`config_keys`): the
  Config tab explains the keys the file sets (sprint 9, part 1).
- [x] `/` filters the tree (sprint 9, part 6).
- [x] A build log from an event: `i` puts a cursor on the Events
  tabs, `l` opens a deploy's build log (sprint 8).
- [x] `next_steps_detail` kinds `setup`, `info` and `ok` are used
  (sprint 8; `info` no longer marks its app as a problem, sprint 9).

Parked, by Dayne's decision:
- Other hosts (`-H`, `flk peers`, `[flk] host`): nothing built. `ssh -t
  HOST lazyflk` is the way once lazyflk is installed there.
- flkforge ("New app…"): on hold until Dayne says.

## Plan: sprint 7 (lazyflk 0.7.0; agreed 2026-12-21; done 2026-12-21, but for its open boxes)

Backup health and where the disk went. Proposed after reading flk
0.11.1 to 0.12.1 (fixtures are at 0.11.0) and the reference host as it
is today. It goes ahead of the sprint proposed
on 2026-12-10, which is sprint 8 below now, and takes that sprint's
part 2 with it. Ends like the others: `make check`, a live check with
`--test-apps flkt-`, CHANGELOG, a minor release.

Why now. flk's last three releases all came from backups and disk
going wrong without anyone seeing it: 34 identical backups of two idle
volumes (168GB), 63GB of superseded build images, backups twice the
size of what the volume held. On the reference host today: backups are
235GB and two volumes are 97% of it (minecraft `world` 157GB in 7
backups of 22.4GB, vintagestory `vsdata` 71GB); three volumes have no
backup at all (`gate-flk/gate_tailscale`, `ncm/ncm`, `redditp/home`);
31 dangling images wait for a prune; minecraft had no new backup for
10 days, rightly (`backup.skipped` nine times). lazyflk has most of
these facts somewhere, alphabetical and two levels down; nothing ranks
them or says which is wrong.

Decided by Dayne, 2026-12-21:
- Backup health is a host tab of its own, not a part of Disk.
- The cost of the keep settings is shown as numbers. No changing
  `keep` from there.
- B1: volumes never backed up are shown dim, at the bottom, no mark.
- The gaps are registered (flk `TODO.md`, "For lazyflk", 2026-12-21).

flk 0.13.0 came out the same day (`[[mounts]] discard = true`,
`flk volumes trim`, `trimmed_bytes` on a backup's row and on
`backup.succeeded`). What it changes here: the fixtures are taken at
0.13.0, and part 1 shows `trimmed_bytes`. Left for a later sprint:
`volumes trim` as an action on a volume (the palette has it already,
from `help --all --json`), and saying which mounts have `discard`.

### Part 1: fixtures at flk 0.13.0, and how long the machine waited (built)

- [x] Recaptured at flk 0.13.0 (deccc68), diff read, snapshots redone.
- [x] `window_seconds`: "machine down 3.4s of 3.5s" (flk's words for
  each mode), "took 27s" where flk sends none. The reference host's
  own rows are all null: `backups-window.json` is a test app's, in
  stop, pause and live mode.
- [x] `trimmed_bytes` on a backup's row. Tested on a built row only:
  no volume on the host has `discard`.
- [x] The backup confirm says how long the machine waited last time.
  Not seen live: lazyflk's back up goes to the real backup dir and its
  copy, and a destroyed test app's backups stay there until
  `apps prune --backups`, which takes every destroyed app's. The live
  check stopped at the confirm (it named `flkt-lazyflk-s7`; answered
  n); the sentence is tested on the fixture's rows.
- [x] `capture.sh` takes the backup events of 14 days, the `backup.*`
  lines only and none of a `flkt-*` app (212 lines; the skips' `why`
  names what was checked, no player).

### Part 2: the Backups tab (host) (built)

- [x] One row for each volume, worst first, with the strip of 14 days;
  checked live on the reference host (9 volumes, 6 fine, 3 never
  backed up; minecraft's and enshrouded's quiet days read as nothing
  new). After Disk; Images is key 7 now (B3, my choice: say if not).
- [x] Never backed up: dim, last, no mark (B1, decided).
- [x] `enter` on a row to go to the volume: built in sprint 8 (part
  4), with the cursor on a tab's rows.
- Dropped: the host's attention mark from this tab. flk doctor already
  warns about a backup older than `backup_warn_days` and a late or
  missing copy, and those are entries in Needs attention; the tab
  would say them twice. A failed backup that doctor doesn't report
  shows on the tab only: watch whether that is enough.
- B2: nine calls a refresh were fine on the reference host (the tab
  filled in well under ten seconds, cached 30s).

### Part 3: the Disk screen says what to do (built)

- [x] "Can be freed": `flk images prune --dry-run` (a new read, every
  5 minutes while the tab shows), images of apps that are gone,
  backups no keep rule holds. Counts without sizes for the prune (B4,
  the gap is registered).
- [x] Apps largest first with a total; backups largest first with
  their share and what each volume's newest backup holds.
- [x] What the keep settings grow to: flk doctor's `backup_space` line
  as it is (flk already works it out: "217.8GB now, about 286.2GB at
  their keep counts; 154.0GB free"), not a sum of lazyflk's own.
- [x] By filesystem: the df view above the list now has the backup
  dir's and the copy's disks too (sprint 8, part 5). Grouping what
  flk keeps under each disk waits for the filesystem fields asked of
  flk.

### Part 4: doctor's step kinds, and the backup warnings (built)

flk's kinds are problem, optional, stopped, setup, info, ok
(`lib/flk/cli/context.rb`). `setup` is what a new app still needs
(register, create a volume, the first deploy), not the host's setup as
the plan of 2026-12-10 guessed.
- [x] `ok` is no entry; `setup` (`→`) and `info` (`·`) come after the
  problems; an unknown kind stays a problem. `context --all` on the
  reference host sends only `stopped` steps today, so Q4's answer is
  no: nothing showed wrongly.
- [x] The `backup_copy_to` warning: `f` already led to the host
  settings form on that key (its hint is a `flk config set`); now
  there is a test with flk's wording.
- [x] Real `setup` steps as a fixture (sprint 8, part 5). `info` is
  still built by hand.

### Gaps registered with the flk agent (2026-12-21)

In flk's `TODO.md` "For lazyflk" (not committed there: its agent had
work open in that file). No flk developer session was found to message.
None blocks parts 1 to 4 as planned.
- Bytes in `flk images prune --dry-run --json`.
- podman's store in `flk disk` (accepted there already, asked by
  nexus's agent): lazyflk's "can be freed" would use it.
- The images `volumes restore` leaves (`*.before-restore-TIME`) listed
  in `flk disk` and removable (spaceengineers #9): the same.
- In `flk disk --json`, for the state dir, the backup dir and the copy
  target: device, filesystem, free space, whether it reflinks. lazyflk
  could then say "the copy is on the same disk as the backups" and
  "this backup will stop the machine for the whole copy".
- Whether a volume is meant to be backed up (B1).

### Left out, on purpose

- Changing `keep` or the tiers from the Backups tab (decided above).
- The other ideas from the 2026-12-21 review: a "safe to reboot?"
  view (flk's spaceengineers #10 first), the Logs tab going on to an
  app's new machine after a replacement (flk's #8; check live with a
  `flkt-*` app whether lazyflk has it), stop reasons in words on the
  Events tabs (sprint 8, part 3).

## Plan: sprint 8 (lazyflk 0.8.0; agreed 2026-12-21; done 2026-12-21, but for its open boxes)

A cursor on the lists. Reshaped on 2026-12-21 from the plan of
2026-12-10 around what sprint 7 left open and what flk added since;
that plan's parts 3 and 4 are sprint 9 below.
Ends like the others: `make check`, a live check with
`--test-apps flkt-`, CHANGELOG, a minor release.

Decided by Dayne, 2026-12-21:
- Q1: `enter` on an event opens it whole; the jump to its app or
  machine is another key.
- Q2: a `host.problem` row offers its fix when the step is still
  open, if that is cheap; left out if it isn't.
- Q3: the config key hints and the `/` filter wait for sprint 9.

### Part 1: one list with a cursor (built)

- [x] `i` puts the cursor on the tab's rows, esc takes it off
  (`internal/ui/rows.go`). While it is on, up/down and pgup/pgdn move
  it and the tab follows; every other key is the main view's (tabs,
  help, the palette). Leaving the tab takes it off. A tab's builder
  records its rows (`addRow`); the footer and the tab's second line
  say what a row takes; the help page has `i`.
- [x] Tests (`rows_test.go`) and two snapshots (`rows-events`,
  `rows-event-whole`), with the time zone pinned: events show local
  time.
- Not built: the mouse. A click on a row doesn't move the cursor; the
  wheel scrolls as before.

### Part 2: the Events tabs (built)

- [x] The cursor on the host, app and machine Events tabs; it stays
  on its event as new ones arrive, and rides the newest from the
  first row.
- [x] `enter`: the event whole, from the line as flk printed it, so a
  field a newer flk adds shows too; seconds and bytes in units.
- [x] `l`: a deploy's build log by its release (`releases log vN`),
  or by the file a failed build's event names (`log`). Checked: a
  build that fails before a release has that file on its event, so
  there is no gap to register.
- [x] `g`: to the event's machine, or its app when the machine is
  gone; says so when the app is gone too.
- [x] `f` on a `host.problem`: the fix of the open step with the same
  label (the settings form, flk setup --fix, or the step's command);
  says when the problem is over. It was cheap (Q2).
- Checked live on `flkt-lazyflk-s8`: the cursor, a deploy's event
  whole, its build log.

### Part 3: why a machine stopped, in words (built)

- [x] Every `machine.*` row with a reason says it in words, after its
  detail; the event whole has both the words and flk's `reason`. The
  words follow flk's own table (`lib/flk/events.rb`, REASONS).
- [x] Tests on every reason; `host` and `stop-all` by hand (the
  fixtures have backup, stop, start, suspend, before_deploy).

### Part 4: the Backups tab takes the cursor (built)

- [x] `enter` (or `g`) on a row selects that volume in the tree, its
  app unfolded, on its Backups tab.

### Part 5: what sprint 7 left (built, but for `info`)

- [x] The backup dir and a local `backup_copy_to` in the Disk tab's
  df view, once the tab has read the host's settings; `capture.sh`'s
  df takes the same dirs in the same order. Their disks count for
  the "disk is N% full" attention line like the others.
- [x] Real `setup` steps: `context-flkt-lazyflk-s8.json`, a test app
  registered before its volume and first deploy.
- [x] A real `info` step: `context-flkt-lazyflk-s9b.json` (sprint 9).

### Part 6: flk 0.13.0, giving blocks back (built)

Checked first: flk says `discard` in `config show --json`
(`machine_config.mount_specs`, what flk.toml has) and in a machine's
record (`mounts`, what the machine runs with), not in `context`. No
gap.
- [x] Volume menu `T` trim, where the command table has it; disabled
  with no running machine on the volume. Offered whatever the mount
  says: flk refuses with the way to turn it on. Seen live on the test
  app, the refusal and, with `discard = true`, a real trim.
- [x] The volume's Overview says `discard` from the app's
  `config show` (read when the Overview shows). It is flk.toml's
  word: until the next deploy the machine may still run without it.
- Dropped: the trim's result in words of lazyflk's own. The job shows
  flk's line (how much was given back, in how long, what the image
  takes now), which says it.

### Part 7: Logs across a machine's replacement (built)

- [x] Checked live: after `machine destroy` and `scale count 1` the
  app's Logs view stayed on the dead console, with tail's errors, and
  never showed the new machine. A deploy that updates in place was
  fine.
- [x] The app's view starts its stream again when a machine it
  doesn't know boots (any of flk's boot events: a new machine's first
  is `machine.created`), once the reload has that machine, and says
  "the app has a new machine: following it from here". Seen live. A
  single machine's view says when its machine was destroyed.
- To drop when flk's `logs -f` follows by itself (its spaceengineers
  #8).

### Ideas, not in the sprint (say which you want)

- I1. The same cursor on Releases: `enter` shows a release whole, `l`
  its build log, and roll back to *that* release from the row.
- I2. The same on an app's Backups: restore from the row under the
  cursor instead of picking in a form.
- I3. A host Events filter by kind (problems only, deploys only).
- I4. `y` copies the shown command (`$ flk -a NAME ...`) or an
  event's detail to the clipboard (OSC 52), for pasting into a ticket
  or a root shell.
- I5. `[flk] on_host_stop` called out on Config, and the wording for
  `secrets set` on a suspended machine (both left out of sprint 6);
  sprint 9's config hints give the first for free.
- I6. `stop-all --suspend` before a reboot: a host action with a
  confirm that lists every app it will suspend. Left out of sprint 6
  because it acts on every app. Needs your yes, and a rule for
  `--test-apps` (refused there).
- I7. After a reboot: a "since boot" line on the host panel (what
  resumed, what came back cold, what didn't come back), from
  `resumed_at` and the events since the newest boot.
- I8. A `--since` on the Events tabs (today, this week) once a host
  has more history than the tail flk sends.
- I9. Old git history still holds the unmasked minecraft log: to be
  removed after sprint 10 (Dayne, 2026-12-21; see that sprint).
- I10. "Safe to reboot?": what a host stop will do to each app,
  before the admin reboots. Waits for flk's check (`stop-all --check`,
  its spaceengineers #10).

## Plan: sprint 9 (lazyflk 0.9.0; agreed 2026-12-21; done 2026-12-21)

The cursor on the rest, and a Config tab that explains itself.
Checked against flk 0.13.1 (a fix to remote copies; nothing new for
lazyflk). All six parts are built. Ended like the others: `make check`,
a live check with `--test-apps flkt-`, CHANGELOG, a minor release.

Decided by Dayne, 2026-12-21:
- Q1: the menus' forms stay beside the cursor. The cursor only says
  which row an action starts from.
- Q2: the `/` filter is last, and cut if the sprint runs long.
- Q3: the Config tab lists the keys the app's file sets; the whole
  table of flk's keys is one key away.

### Part 1: the Config tab explains its keys

`flk help --all --json` lists 134 flk.toml keys, each with `table`,
`type`, `default`, `flk_only`, `read` and a `doc` line; lazyflk parses
them (`Help.ConfigKeys`) and uses them nowhere. `config show --json`
has the file as flk parsed it (`parsed`), so what the file sets is
known without reading flk.toml: the old Q7 is answered, no gap.
- [x] `i` on Config: the cursor on the keys the file sets (from
  `parsed`, a table's keys as `table.key`, a list of tables by its
  entries), each with its value.
- [x] The selected key's `doc`, type and default below the list, and
  whether its value is the default anyway.
- [x] A key in the file that isn't in flk's table, or that this flk
  doesn't read (`read` false): marked, with what that means (a typo,
  a key of a newer flk or of fly's that flk ignores).
- [x] A key (`K`, if free) opens the whole table: every key flk
  knows, by table, searchable, the app's own marked.
- [x] Read-only. `E` already opens the file in the editor.
- [x] Tests on `config-minecraft-flk.json` and the test apps'
  configs; snapshots.

Checked first (and kept as a test, TestFileKeysAllKnown): every key of
every captured flk.toml has its row in flk's table, so nothing to
register with flk.
- How `parsed` shows `[[mounts]]`, `[[services]]` and their nested
  ports, and whether every key there has its row in `config_keys`
  (name by name on the fixtures). A key flk reads that its own table
  lacks is flk's to fix: register it, don't list it as unread.

### Part 2: the cursor on Releases

- [x] `i` on an app's Releases tab: `enter` shows the release whole
  (image, built when, warnings, which machines are on it), `l` its
  build log.
- [x] Roll back from the row: the menu's roll back opens with the
  release under the cursor chosen; its form and confirm are as today
  (Q1).

### Part 3: the cursor on a volume's Backups

- [x] `i` on a volume's Backups tab: restore, restore as new, verify,
  copy and browse files open with the backup under the cursor chosen;
  forms and confirms as today.

### Part 4: the mouse on rows

- [x] A click on a row puts the cursor on it (and turns the cursor
  on); the wheel scrolls as today.

### Part 5: a real `info` step

- [x] Two `flkt-*` apps asking for one host port: the second's
  `context` has a step of kind `info` ("host port ... is held by
  another machine"). A fixture, and the test that builds one by hand
  reads it instead.

### Part 6: `/` filters the tree (last; cut if the sprint runs long)

- [x] `/` opens a one-line filter over the tree; typing narrows to
  apps and machines whose name, id or state matches; `enter` keeps it
  (shown in the tree's title, `esc` clears), `esc` while typing drops
  it. Matching apps unfold; the cursor stays on a shown row.
- [x] Words that mean a state: `problem`, `stopped`, `suspended`,
  `running`, so "what is down" is one filter.
- [x] Never changes what an action aims at: actions still take the
  row under the cursor, and the confirm box still names it.
- `/` is free in the main view (the logs view searches with it,
  which fits); the help page gets it.

### How it went

- The whole table opens in the guides' viewer (it scrolls and
  searches already), under `K` on the Config tab.
- A release's row also has its box's keys; a backup's row has `f`
  (that backup's files) beside the four the plan named.
- Under a filter the apps shown are always unfolded, and ←→ on one
  says so: a fold made there would outlive the filter.
- Part 5's fixture is `context-flkt-lazyflk-s9b.json`. It showed a
  bug: an `info` step made its app look like one with a problem (`!`
  in the tree, sorted first). Fixed; `setup` steps still mark their
  app with `!`, as before.
- Live, with `--test-apps flkt-`, on two test apps (since destroyed,
  backups too): the filter, the Config keys and the table, a release
  whole and its build log, a roll back from a row (confirm read:
  `flk -a flkt-lazyflk-s9a releases rollback v1`, answered y), a
  click on a row, a verify from a backup's row, that backup's files,
  the `info` step with its dot. A roll back from a row of
  minecraft-flk was refused before any form. Not done live: restore,
  restore as new and copy from a row (tests only).

### Order

1, then 2 and 3 (the same change twice: an action that takes its row
from the cursor), 4, 5, and 6 if there is room.

### Left out

- "Safe to reboot?" (I10): flk's check isn't built (its
  spaceengineers #10).
- What waits for the six things asked of flk on 2026-12-21: none is
  built there yet.
- `stop-all --suspend` as a host action (I6): it acts on every app;
  needs Dayne's yes and a rule for `--test-apps`.

## Plan: sprint 18 (lazyflk 0.18.0; agreed and done 2026-12-23)

The other host, in full view; still read-only.

- [x] The peer's Services, Ports, Disk, Backups, Images: `Model.as`
  swaps in the peer's context and apps for the length of a draw or a
  sync, `viewHost` puts `-H HOST` on every source, `flk.Client.On`
  sends it. So the host's renderers draw a peer unchanged.
- [x] Health from the peer's own `doctor --json`.
- [x] Its machines' stats on Overview.
- [x] Its own command table (`flkHelp` goes by the selection's host).
- [x] The row cursor on its Events (events carry `APP@HOST`).
- [x] Fixtures: `peer-*.json` (seven host-level reads of nexus).

### How it went

- Live, `--test-apps flkt-`, reads only, against nexus: every host
  tab, the app's Overview with cpu and memory, `i`, enter and `g` on
  its Events. This host's Backups tab back at 9 volumes.
- Found on the way, a slip of sprint 17 that went out in 0.17.0: the
  host's Backups tab (and what Disk says can be freed) walked every
  app in the tree, the peer's too, so nexus's four volumes showed on
  mud as never backed up. Fixed (`m.apps[:m.local]`); a test compares
  the tab with and without a peer.
- The peer's fixtures were captured an hour apart (its app was
  deployed in between: v50 in the context, v51 in images): a full
  `capture.sh` run would take them together.
- Not built: the filesystems' fill for a peer (df is local), a row
  cursor on the peer's Backups tab (its rows lead to actions).
- Not seen live: two hosts on different flk versions (both 0.25.1).

### Next: sprint 19, to be proposed (acting on a peer)

Needs Dayne's word on three things first: the `--test-apps` prefix
holding on every host; a `flkt-*` app made on nexus for the live
check (the first change there from here); which host-wide actions a
peer gets (the ones that look only, as proposed). Confirms would name
the host. Files across hosts and restore `--from` go with it.

## Plan: sprint 17 (lazyflk 0.17.0; agreed and done 2026-12-23)

The other host, to look at (Dayne: one tree, `FLK_SSH` left to him).
flk 0.24.0's `context --all --peers --json` is one call for every
peer's whole context; `-H HOST` sends any command there.

- [x] Peers in the tree, last: name, the host's line, its apps
  (`internal/ui/peers.go`). Loaded apart (30s; 10m when there are
  none), an unreachable one keeps its last answer.
- [x] An app there is `APP@HOST` inside lazyflk; `flk.Route` turns
  `-a APP@HOST ...` into `-H HOST -a APP ...` at the one place flk is
  run, and in every command shown. So every tab's source works
  unchanged.
- [x] The peer's own tabs: Health and Events. Events of a peer and its
  apps are read (7 days), not followed.
- [x] Needs attention: a peer's steps and an unreachable peer.
- [x] Only looks: `looking()` (read-only, or the selection is on a
  peer) where `--read-only` was asked before; `peerGuard` where
  commands run.
- [x] Fixtures: `context-all-peers.json`, five of
  `spaceengineers-flk`'s, `events-peer.txt`. The tests' fake knows no
  peer unless asked (`newDemoPeers`), so the old snapshots stand;
  `--demo` shows nexus.

### How it went

- Live, with `--test-apps flkt-`, reads only, against nexus and its
  `spaceengineers-flk`: the tree's section, every tab of the app,
  following its log, the host's Health; the app's menu kept build
  log, logs and check now; `d` answered "on nexus: lazyflk only looks
  at another host". Nothing was run that changes anything there.
- A Steam account's ID was in the app's env (`SE_ADMINS`), which
  flk's context and `config show` carry: `capture.sh` zeroes such IDs
  (`mask_ids`). The server's name (`SE_NAME`) is in the fixtures as
  it is: Dayne to say if that should be masked too. No log of the
  peer's app is captured (a real server's; `mask_log` knows
  Minecraft's lines only).
- Not seen live: a peer that can't be asked (tests: `gotPeers` with
  flk's shape for it); a peer with another flk version (the line is
  drawn from the versions; nexus has the same).
- Not built, on purpose: a cursor on a peer's event rows (`i`), the
  "since boot" lines for a peer, stats (cpu, memory) of its machines
  (`machine stats` is per host), a second app's fixtures.
- The whole fixture set was not recaptured (flk is still 0.25.1);
  only the new peer files were captured.

## Plan: sprint 16 (lazyflk 0.16.0; agreed and done 2026-12-23)

The file browser writes: flk's `files cp` into a volume, `files
mkdir` and `files rm` were the commands of flk's table lazyflk didn't
offer. Next, sprint 17: other hosts (Dayne, 2026-12-23: "for 17 we can
pick up the peers capabilities"; `flk peers` shows nexus with
`spaceengineers-flk`; `apps list --peers`, `context --all --peers`
from flk 0.24.0). To be proposed first.

- [x] `p` copy in, `n` new directory, `d` delete (name typed) in the
  browser, on the live volume (`actions.CopyIn`, `MakeDir`,
  `DeleteFile`; `VolumeInUse` says why not).
- [x] Refused with the reason on a running machine, a backup, under
  `--read-only`, and on a real app under `--test-apps`.
- [x] The listing reloads when the job ends.
- [x] Fixtures at flk 0.25.1 (7d76e6f).
- [ ] A test-only fixture of `flk context` after a check gave up, with
  flk 0.25.1's words: not made. lazyflk shows flk's step as it comes,
  so nothing here reads it; make one if a test ever needs it.

### How it went

- Live, with `--test-apps flkt-`, on `flkt-lazyflk-s16` (flk's
  mcshadow on port 35566, since destroyed; no backups made): `p`
  refused while the machine ran; after `flk stop`, a file copied in, a
  directory made with owner 1000:1000, a directory copied into it,
  then both deleted by typing their names. Each confirm read before
  the key. On `gate-flk` (real, stopped) `n` answered "gate-flk isn't
  a test app" and opened nothing.
- flk prints nothing about its closing e2fsck when it passes, so the
  job shows flk's own lines ("Copied into world", "Made …", "Deleted
  …") and no more.
- A slip: one command sent `p` (expected to be refused, and it was)
  together with a `flk stop` of the test app and a refresh. Nothing
  wrong came of it; still one step per command.
- Not seen live: `--read-only` (tests), an older flk without `files
  rm` (tests don't cover it either; the key says so by the command
  table).

## Plan: sprint 14 (lazyflk 0.14.0; agreed 2026-12-23; done 2026-12-23)

flk 0.18.0 to 0.23.0, as the flk session announced them, less what is
sprint 15's.

- [x] Backups in one call (`volumes backups --all --json`, 0.19.0) for
  the host's Backups and Disk tabs (`hostBackups`); a volume's own
  views keep the app's call.
- [x] Restore a file (`volumes restore NAME --from FILE`, 0.20.0): two
  actions on a volume, i (over it) and I (as new).
- [x] The memory reserve (0.18.0) on the memory line; help for
  `memory_reserve_mb`, `notify`, `notify_events` in the settings form
  (flk's table has the keys and types, not what they mean).
- [x] `no_backup` (0.23.0): the volume's Overview and Backups tab, the
  host's Backups tab.
- [x] From 0.22.0, the cheap parts: `check.restart` (warning) and
  `check.gave_up` (bad), reason `check` in words.
- [x] Fixtures at flk 0.25.0 (14c5529), `backups-all.json`.

### How it went

- Live, with `--test-apps flkt-`, on `flkt-lazyflk-s14` (flk's static
  test app; since destroyed, its backups pruned with `--only` in both
  dirs): the file was the app's own backup copy under
  `backup_copy_to`. I as new (confirm read, y), then the machine
  stopped and i over the volume (name typed): both ran, the second
  left its `.before-restore` image. "none, on purpose" on the volume's
  Overview and on the host's Backups tab, which named the one call.
- A slip: one blind `r` after closing a job view (nothing happened on
  a volume; it should not have been sent).
- Not seen live: the memory reserve (mud has none set: yours to set),
  the check events (no app has `on_failure`): tests only.
- The recaptured minecraft log is 40 lines of one stack trace; two
  tests that wanted a stamped line among them now take any 40 lines.

### Sprint 15: checks that act (lazyflk 0.15.0; agreed and done 2026-12-23)

Built as proposed below, all five. How it went:

- Live, with `--test-apps flkt-`, on `flkt-lazyflk-s15` (flk's
  mcshadow on port 35565, since destroyed; no backups): an exec check
  with `on_failure = "restart"`, `failures = 1`, made to fail by a
  file on its volume. flk restarted the machine three times in six
  minutes and gave up; the Overview's check line, the Events tab and
  Needs attention seen at the end. Safe to reboot? with waiting: the
  app objected ("1 player on") until its file was removed, then the
  job ended with "Nothing objects".
- That run found a bug of sprint 13: the answers were drawn from the
  job's text lines, and flk's stderr is text there too, so with
  anything on stderr the JSON stayed raw. The job now keeps a shaped
  command's stdout apart.
- Not seen live: test notify beyond "no notify command yet" (mud has
  none: yours to set; and under `--test-apps` a host command is
  refused); the restart loop (tests with flk's field as documented;
  flk's `tests/apps` have nothing that exits again and again within
  the sprint's time).
- Fixtures: not recaptured, flk is still 0.25.0 (14c5529); five new
  test-only ones from the test app.
- Reported to flk (its TODO.md "For lazyflk", and a message): a
  memory check needs `cat` in the guest; "1 failed runs"; a wish for
  the gave-up state in `flk context`'s step.
- Not built, on purpose: `action` of `check --json` (check now shows
  flk's own text output, which says it).

### As proposed: checks that act (flk 0.21.0, 0.22.0, 0.25.0)

- A check's `on_failure`, `failures`, `failed_runs`, `restarts`,
  `gave_up` on the machine's check lines; `action` of `check --json`.
- A gave-up machine and a restart loop (`restart_loop`,
  `machine.restart_loop`) on the Overview and under Needs attention.
- The `memory` check type reads well.
- "test notify" on the host menu (`flk check --test-notify`).
- "wait until nothing objects" on safe to reboot?
  (`stop-all --check --wait-hooks TIME`).

Parked with other hosts: `apps list --peers`, `context --all --peers`
(flk 0.24.0), restore `--from` for an app on a peer.

## Plan: sprint 13 (lazyflk 0.13.0; agreed 2026-12-22; done 2026-12-22)

"Safe to reboot?", on flk 0.17.0's `stop-all --check`. Decided by
Dayne, 2026-12-22: the check runs under `--test-apps` and
`--read-only` too (it stops nothing; it does run the apps' own
`before_host_stop` commands on the host, and the confirm box says so).

- [x] Host menu, R "safe to reboot?": `flk stop-all --check --json`,
  drawn by lazyflk once it is over: verdict, objections, agreements,
  not asked. Exit 2 is "an app objects", not a failure. Output that
  isn't flk's JSON stays as flk printed it.
- [x] Runs in both modes (Action.Read and Command.Read).
- [x] Config tab: `before_host_stop` on the summary; the key's meaning
  comes from flk's table as every other key's.
- [x] Fixtures at flk 0.17.0 (acef543); `stop-check.json` from
  capture.sh, `stop-check-flkt.json` and `config-flkt-lazyflk-s13a.json`
  from test apps.
- [x] Sprint 12's read-only footers, seen live (Releases with the
  cursor: "enter the release whole · l its build log · esc back").
- [ ] The boot lines in the Events tabs, live: still no reboot of mud
  since flk 0.15.0.

### How it went

- Not built: "asked before a host stop" on an app's Overview. The
  Overview doesn't load `config show`, and a call per app for one line
  isn't worth it; the Config tab has it. If `before_host_stop` came in
  `context --json` it would be free (not asked of flk).
- Live, on `flkt-lazyflk-s13a/b/c` (since destroyed; no volumes, no
  backups): the check from the host's menu under `--test-apps flkt-`
  and under `--read-only`; a objected with "2 players on", b agreed,
  c and the four real running apps were "not asked" (none has the
  key, so nothing of theirs ran). The Config tab's line on s13a.
- A slip: under `--read-only` R and y went in one command, so the
  confirm box was printed but not read before the y. It was the host's
  check, which only looks, but the rule is one step per command.
- Another session's `flkt-hello-*` test run was on the host; the
  recapture waited for it to end.
- TestPodman counted on the host having an `alpine:` image; it now
  takes any base image by its short name.

## Plan: sprint 12 (lazyflk 0.12.0; agreed 2026-12-22; done 2026-12-22)

Logs that keep up, a reboot you can read in the history, and the rough
edges sprint 11 turned up. Decided by Dayne, 2026-12-22: go now,
against flk's main (flk released it as 0.16.0 during the sprint).

- [x] Logs follow new machines through flk (0.16.0): the view takes
  flk's `==> FILE <==` line for a machine it doesn't know as "flk
  follows it", learns the name at the next load and doesn't restart.
  For an older flk the restart stays, after a grace of 3 seconds
  (flk's line came 60ms after `machine.created` when measured).
  flk's "is gone" ending (exit 1) is an ending, not a failure.
- [x] `host.started` and `host.stopping` as lines across the Events
  tabs, also an app's and a machine's; a machine's reason `host` says
  which it was, from the newest such line within 30 minutes before it.
- [x] `--test-apps` and `--read-only`: an action whose form can only
  look (`Looks`: prune images, free space) stays on the menu; the
  guard where commands run lets the dry run through and refuses the
  rest. Read-only footers name what runs.
- [x] Fixtures recaptured at flk 0.16.1 (30fa3c4); the leftover
  fixtures from a new test app, with flk's fixed time
  (`volumes-flkt-lazyflk-s12.json`).

### How it went

- No way to ask flk "do you follow new machines?": it is a fix, not an
  option in the command table. So the view goes by what flk does (its
  line), not by a version.
- Still no `host.started` in the reference host's history: the Events
  lines are tested with events written as `flk help --all` gives
  them. To see live at mud's next reboot.
- Live, with `--test-apps flkt-`, on `flkt-lazyflk-s12` (mcshadow,
  since destroyed, its backups pruned with `--only`): the app's log
  open while its machine was destroyed and a deploy made a new one
  (the title took the new name, nothing restarted, the footer said
  flk follows it); the log open while the app was destroyed ("ended:
  it is gone"); the leftover's time right on the volume's Overview;
  prune images' look first from the host menu (confirm read: `flk
  apps prune --dry-run`, answered y) and its removal refused. Twice
  the cursor was not where I took it to be after the tree's filter
  cleared (on Host, once): each time seen in the title before a key
  that acts; one `l` went to the host, which has no log. Not seen
  live: the read-only footers (tests only).

## Plan: sprint 11 (lazyflk 0.11.0; agreed 2026-12-22; done 2026-12-22)

Catching up with flk: 0.14.0 and 0.15.0 answered what lazyflk asked on
2026-12-21 (its sprints 7 and 10), and lazyflk read none of it.

Decided by Dayne, 2026-12-22: `c` in a release's box copies the
rollback command.

- [x] Fixtures recaptured at flk 0.15.0 (5c7aa24); the masked log's
  diff read (RCON lines only).
- [x] Health: a boot or a restart of flk's units, from `host.started`
  (`boot`, `machines`); the machines that went down are counted from
  the `host.stopping` before it. "up since" from `host.booted_at`.
- [x] Disk: the engine's store and what a prune frees (`engine_store`),
  "Where it lives" (`filesystems`), restore leftovers per app.
- [x] A volume's leftovers on its Overview (`volumes list --json`,
  read only for a flk that has `--discard-previous`) and `d` in its
  menu.
- [x] `apps prune --dry-run` as prune images' "look first".
- [x] `c` in a release's box.

### How it went

- No `host.started` is in the reference host's history yet (no boot
  since flk 0.15.0), so its tests use events written as `flk help
  --all` gives them, beside the real machine events of
  `events-host-start.txt`. To see live at mud's next reboot: the
  Health block's title.
- "Where it lives" compares devices only: two logical volumes on one
  disk look separate (mud: state and backups are both in `ubuntu-vg`).
- A flk bug found and reported (flk `TODO.md`, "For lazyflk", and a
  message to its session): a leftover's `at` is off by the host's UTC
  offset. lazyflk leaves out a time that is ahead of now.
- Under `--test-apps` the host menu stays greyed whole, also prune's
  "look first": the guard goes by the action, not by the choice in its
  form. Left as it is.
- Live, with `--test-apps flkt-`, on `flkt-lazyflk-s11` (mcshadow,
  since destroyed, its backups pruned with `--only`): the leftover on
  the volume's Overview and on the Disk tab, `d` (confirm read: `flk
  -a flkt-lazyflk-s11 volumes restore world --discard-previous`,
  typed world; flk deleted it), the Disk tab's store and filesystems
  on the real host, `c` in a kept release's box and in the current
  one's. A wrong key sequence once put the cursor on valheim-flk
  after the filter cleared; its menu was greyed and nothing ran. Not
  seen live: "up since" and the Health block (snapshots and tests
  only), prune's look first (greyed, above).

### Still waiting on flk

- ~~Whether a volume is meant to have no backup; every app's backups
  in one call (items 5 and 6 of 2026-12-21)~~: flk 0.23.0 and 0.19.0,
  used by sprint 14. Nothing is waited for now.
- ~~`stop-all --check`, for "Safe to reboot?"~~: flk 0.17.0, used by
  sprint 13.

## Plan: sprint 10 (lazyflk 0.10.0; agreed 2026-12-21; done 2026-12-21)

"What happened here?": the history answers questions, after a reboot
or an incident. Checked against flk 0.13.1; none of the six things
asked of flk on 2026-12-21 is built there, so nothing here waits for
them. All five parts are built. Ended like the others: `make check`, a
live check with `--test-apps flkt-`, CHANGELOG, a minor release.

Decided by Dayne, 2026-12-21:
- Q1: `stop-all --suspend` as a host action stays out.
- Q2: the old minecraft log comes out of git history after this
  sprint (see "After the sprint").
- Q3: the clipboard key is not `y`: `y` stays "yes" and nothing else.

### Part 1: the Events tabs by kind

- [x] A key cycles what the tab shows: all, problems, deploys,
  backups, machines (starts and stops). On the host's and an app's
  Events; the choice is shown in the tab's first line.
- [x] The cursor and its keys (`enter`, `g`, `l`, `f`) work on the
  filtered list; the cursor stays on its event when the kind changes
  and the event is still shown.
- [x] Which event types are which kind comes from the type's first
  part (`deploy.*`, `backup.*`, `machine.*`, `host.*`, `check.*`); a
  type a newer flk adds shows under "all" and is never hidden there.

### Part 2: further back on Events

- [x] A key widens the tab from the tail flk sends to today, 7 days,
  14 days (`events --since`, as the Backups tab reads already); the
  tab says how far back it shows.
- [x] New events still arrive at the top while a wider span is shown.

### Part 3: "since boot" on the host panel

To check first: whether flk's events mark the host's boot clearly
enough to tell "since the newest boot" (a `host.*` event, or the
`reason` host on the machines' events). If not, that is a gap:
register it with flk, and this part shrinks to what `resumed_at`
alone says, or waits.
- [x] On the host's Health tab, after a boot: what resumed from a
  snapshot, what came back cold, what should run and didn't come
  back; from `resumed_at` and the events since the newest boot.
- [x] Gone once it is old (a day?) or nothing is left to say.
- [x] A fixture from the reference host's own history if it has a
  boot in it; no reboot is made for this.

### Part 4: copy to the clipboard (the one to cut if the sprint runs long)

- [x] `c` in a release's box: the rollback command (sprint 11;
  Dayne's decision of 2026-12-22).
- [x] A key (`c` where it is free: the confirm box, the job view, an
  event's box, a release's box; never `y`) copies the shown
  `$ flk -a NAME ...` line, or the event's detail, with the
  terminal's own escape (OSC 52), so it works over ssh.
- [x] Says "copied" in the footer; the help page says that a terminal
  or tmux may refuse it (tmux: `set-clipboard on`).
- [x] Never a secret: stdin values aren't in the shown command, and
  stay out.

### Part 5: small leftovers

- [x] `[flk] on_host_stop` called out on the Config tab's summary.
- [x] The wording for `secrets set` on a suspended machine.
- [x] Sprint 8's stale "a real `info` step" box ticked (done in
  sprint 9).

### How it went

- Keys: `t` the kind (all, problems, deploys, backups, machines,
  checks), `b` further back. The spans are the last day, 7 and 30
  days, not "today" and 14: a duration is what flk takes, and
  `--since 14d` is the Backups tab's own read (one cache entry per
  command). A tab draws its newest 1500 events and counts the rest.
- Part 3's check: flk has no event of the host's own for a boot, and
  `reason: "host"` is a boot or a restart of flk's units alike.
  Registered with flk (its TODO, "For lazyflk", 2026-12-21, with a
  stop at mud's reboot that has reason `stop` where the others have
  `host`). Built as "Brought up by flk's services ... a boot of the
  host, or a restart of flk's units", from the events of the last
  day; only machines of apps that exist now count (flk's own test
  runs make such events all day). Fixture: `events-host-start.txt`,
  mud's reboot of 2026-12-11.
- The job view and the command log copied with `y` already: moved to
  `c` with the rest.
- Live, with `--test-apps flkt-`, on one test app (since destroyed):
  `t` and `b` on the host's real history (30 days of problems: over
  4000 events, keys still answer), the Config tab's `host stop` line,
  `c` in a confirm box and a job view, and "set secret" on a suspended
  machine (confirm read: `flk -a flkt-lazyflk-s10 secrets set
  S10_KEY=-`, answered y; flk resumed it from its snapshot, stopped
  and started it, as the confirm said). Not seen live: the Health
  block (no host start in the last day), `c` in an event's box.

### Order

1 and 2 together (one tab), then 3, 4, 5.

### After the sprint

- [x] The unmasked minecraft log in the commits before 2026-12-05:
  history rewritten 2026-12-21 (Dayne said yes; the repo is public,
  with no forks or clones). The old commits held one player's name,
  one account id and 19 outside addresses in the log fixture and ten
  snapshots of it, no chat; they now carry what `capture.sh` writes
  today. All 69 commits and 11 tags are kept, with new hashes from
  the second commit on; the files at main and at v0.6.0 were
  compared and are unchanged.
- [ ] Dayne: force push of main and the tags, then ask GitHub
  Support to purge the old commits (they stay reachable by hash on
  GitHub until then), and delete `~/lazyflk-before-rewrite.bundle`,
  which holds the old history.

### Left out

- `stop-all --suspend` as a host action (Q1).
- "Safe to reboot?": waits for flk's `stop-all --check`.
- What waits for the six things asked of flk on 2026-12-21.
- flkforge: on hold.

## Plan: flk 0.5.0 to 0.8.0 (agreed with Dayne, 2026-12-05)

flk went from 0.4.0 to 0.8.0 and on while lazyflk stood still. Four
sprints, local features only; each ends with `make check` passing and a
live check on `flkt-*` apps, and is a minor release (`CHANGELOG.md`).
The "From flk ..." sections further down keep each feature's commands
and JSON; this is the order and what lazyflk does with them.

Decided: `flk check` is a read (allowed on real apps under
`--test-apps`); ssh mounts are listed and unmounted, not made; lazyflk
gets tags and a changelog.

### Sprint 1: groundwork (done 2026-12-05)

- [x] Fixtures at flk 7a0b563 (0.8.0 plus), and from a test app
  (`flkt-lazyflk-s1`, since destroyed) the states real apps don't have:
  a check failing while running, an ssh mount, a skipped backup, a
  restore from another app, a boot's log. capture.sh takes the guides
  from flk's own table.
- [x] Types for the new fields: `checks`, `kernel`, `root_disk_mb`,
  `ssh_mounts`, doctor `id`/`needs_root`/`memory`/`setup`, a release's
  `origin` and `kernel`, a backup's `checked_at`, `restored_from_app`,
  `preflight`/`before_roll`, `config_keys`, an event's `reason`, and the
  rows of `flk check --json`. Note: a row's `changed` is a string
  (`failed`, ...) or null, not true/false as the note below read.
- [x] Host events (`host.problem`, `host.recovered`, no app): the host's
  on its Events tab, on no app's; a live one asks `flk doctor` again at
  once.
- [x] Boot service by the doctor check's `id`. Nothing else in lazyflk
  went by a check's label.
- [x] Host settings: `backup_warn_days`, `disk_warn_percent`, `name`
  described; `[peers]` left to the file (a table; told flk).
- [x] `flk.Help.Has` / `Needs`: a feature is offered where flk's table
  lists it, else "needs flk 0.6.0 or later (this is 0.4.0)".
- [x] Tag `v0.1.0` (commit e3bdb98) and `CHANGELOG.md`.

### Sprint 2: live health (lazyflk 0.2.0; done 2026-12-05)

Checked live on a test app (`flkt-lazyflk-s2`, since destroyed): the
mark, the Overview, check now with a check failing, the fix, and the
tick coming back by itself after the check recovered.
- [x] A mark per machine in the tree: `✘ NAME` failing, `✔` when a check
  with an interval passes and none fails, nothing otherwise. A check
  only deploys run never gives the tick; one that fails (run by hand)
  is marked, as flk lists it as a problem too.
- [x] Machine Overview: the checks (result, for how long, the failing
  one's detail, type, interval and last try).
- [x] `C` check now on the machine, app and host menus (`flk check
  [-i ID]`, `flk check --host`): a read (`Action.Read`: runs on any app
  under `--test-apps`, the palette's reads too); exit 2 is "a check is
  failing". It shows flk's own table, so --json isn't used.
- [x] Needs attention: flk's `problem` step, once; its fix is "check
  again" (`flk -a APP check`), run without asking.
- [x] Health: host memory first. Its doctor check stays in the list.
- [x] Under `--read-only` enter opens a menu of what only looks (check
  now, logs, build log, record, health), 2026-12-05. A selection with
  nothing of the kind (an app's ports) says actions are off.

### Sprint 3: small wins (lazyflk 0.3.0; done 2026-12-05)

Checked live on two test apps (`flkt-lazyflk-s3`, `-s3b`, since
destroyed): the boot's log, a mount shown and unmounted, the root disk
grown from 527MB to 2GB with a restart, a restore from the other app.
- [x] Logs: `b` this boot (`flk logs -i ID --boot -f`), from its first
  line; a boot past 20000 lines keeps its first 5000 and its newest.
- [x] Machine: root disk on the Overview, `g` extend root disk; the
  kernel, with a note when a running machine boots another at its next
  start (the fixtures' minecraft-flk is a real case).
- [x] ssh mounts on the app's and machine's Overview (`flk ssh mounts
  --json`, every 15s while an Overview shows: no event says a mount
  changed); app menu `M` unmount.
- [x] Releases: origin and kernel. Config: each check's kind and
  interval, `preflight` / `before_roll`, `log_max_mb`. Deploy's form:
  skip before_roll.
- [x] Backups: "current as of"; `backup.skipped` shows in Events as any
  event does. `F` restore from another app, on the volume menu and the
  app's (an app without volumes has no volume to open a menu on).
- [x] `B` build log picks a release's log; `l` on a failed deploy's
  output opens the newest build's. Not from an event: the Events tabs
  are lists without a cursor.
- [x] `local_before` / `local_after`: sprint 5.

### Sprint 4: setup (lazyflk 0.4.0; done 2026-12-05)

- [x] Health: a fix that is root's is marked (`needs_root`), shown and
  never run (it was already copy-only; now it says whose it is, and
  words it for an admin where flk says this user has no sudo); the
  setup record under "Host setup".
- [x] Host menu `f` fix setup (`flk setup --fix`), and as the fix of a
  host step it repairs (doctor ids short_names, firecracker, kernel).
- Checked live, read-only: the setup record shows on the reference
  host, and `--test-apps` refuses fix setup (it is the host's, no test
  app's). Not run for real: the reference host has nothing for it to
  fix, and it would replace the guest kernel if a newer one is out. A
  root fix's wording is tested on made-up checks: this host has none
  failing.

### Sprint 5: flk's typed host keys, local deploy hooks (lazyflk 0.5.0; done 2026-12-05)

Fixtures recaptured at flk 9420297 (minecraft-flk had been deployed
since: it has four checks now, two on a timer, and the host's kernel).
- [x] Host settings form from `host_keys` (flk 5e9745d): number, list
  and table by flk's word, a number's min and max in the field's help
  and checked in the form. Without `host_keys`: the key names from
  config set's notes and the endings, as before.
- [x] Local deploy hooks (flk 14d3109): on Config; named in the
  deploy's confirm ("Runs on this host, as you: ..."), as Dayne chose;
  "local hooks: skip them" in the form. The form may open (`d`) before
  the app's config is in, so the deploy action is made again when the
  form is submitted; if the config still isn't in, the confirm says
  such commands would run here. An app's events used to drop its
  cached config, which happened under an open deploy form right after
  a deploy: it is kept now and read again when next asked for.
- Checked live on `flkt-lazyflk-s5` (since destroyed): a deploy from
  lazyflk ran both hooks (its hooks.log had "before" and "after
  succeeded"), one with "skip them" ran neither. The settings form was
  looked at in --demo only: `--test-apps` refuses it, and nothing was
  set on the reference host.

### Sprint 6: flk 0.10.0 and 0.11.0 (lazyflk 0.6.0; done 2026-12-09)

Fixtures recaptured at flk 0.11.0 (d166c1d), with a suspended test
machine (`flkt-lazyflk-s6`, since destroyed).
- [x] `follow.live` skipped in the events follower.
- [x] Suspended machines: `◐`, Parked like a stopped one, the snapshot
  on the Overview, `z` suspend, start from the snapshot or `--cold`,
  the words for stop / deploy / destroy app, fix setup off meanwhile.
- [x] Backups: `kept_as`, keep by day and week on back up's form, help
  for the new host keys (they arrive through `host_keys`).
- [x] Snapshots in the Storage figures.
- [x] Found on the way: a menu longer than the screen is windowed.
- Checked live on the test app with `--test-apps flkt-`: suspended with
  `z`, shown as above, resumed with `s`; Events had no follow.live row.
  Not live: a cold start, and a snapshot that can't be loaded (tests
  only).
- Not done, by choice: `flk stop-all --suspend` in the host menu (it
  acts on every app; the palette has it); `[flk] on_host_stop` isn't
  called out on Config (it is in the JSON below the summary); `secrets
  set` on a suspended machine isn't worded (flk resumes it first).

### Parked

- Other hosts: looked at since sprint 17 (lazyflk 0.17.0); acting on
  them is sprint 18's to propose. `ssh -t HOST lazyflk` acts there.
- flkforge ("New app…"): on hold until Dayne says.

## Future

- [x] **Mouse support (optional, the keys stay primary).** Done: on by
  default, `--no-mouse` to leave it to the terminal. The admin
  reached for the mouse; clicking should do the obvious thing:
  - click a tree row to select it, click an app's ▾/▸ to fold it
  - click a tab to open it; wheel scrolls the tree, the tab, logs, job
    output, guides and the palette list
  - click a menu item, a palette entry or a Needs attention entry to pick
    it (same as moving there and pressing enter: confirms still apply)
  - click the footer's key hints to press that key
  *Feasible:* Bubble Tea v2 reports clicks and the wheel with cell
  positions (`tea.View.MouseMode = tea.MouseModeCellMotion`, then
  `tea.MouseClickMsg` / `tea.MouseWheelMsg`). lazyflk draws plain
  strings, so it needs hit-testing: record each clickable region (row,
  tab, menu line, hint) with its screen rectangle while rendering, and
  look clicks up there. Test with the same fixtures by sending mouse
  messages at known cells.
  *Trade-off:* with mouse reporting on, the terminal's own text
  selection needs Shift (most terminals) or Option (macOS), and copying
  commands by selecting them is common. So: on by default with a
  `--no-mouse` flag, or off by default with `--mouse`; decide when
  building it.

## From flk 1d428f4 (deploy batch) and 553b1a3

Done; checked end to end on a test app (deploy --no-rollback failed, the
attention fix rolled it back).
- [x] **Rollback:** app menu `r` (kept, healthy releases; `--no-rollback`
  as "failing checks: leave it"), also in deploy's form.
- [x] **Releases tab:** failed (and why), current, kept, image pruned.
- [x] **Health checks** and **config warnings** lead the Config tab
  (`config show --json`); warnings are in Needs attention via G11.
- [x] A machine left on a failed release: Needs attention, fix = roll back.
- [x] **Huge pages** on the machine Overview's size line.
- [x] After a failed `--no-rollback` deploy, roll back goes to the current
  (last good) release (flk 3fd7177); the form offers it first and the
  attention fix runs `releases rollback vN`. Checked end to end.

## From flk M1 (backups you can trust)

- [x] M1.1 (4ff9e9b): volume menu `v` verify (one backup or all) and `a`
  restore as new (nothing stops); verify results and `restored_from`
  shown. Checked live on a test app.
- [x] M1.2 (a04fcc6): volume menu `c` copy (`--dest`, else
  backup_copy_to); copies (ok, or why not) under each backup; the
  doctor's copy check shows on Health and in Needs attention.
- [x] M1.3 (4b26b65): Disk tab lists backups per volume (size, count);
  the doctor's space estimate is on Health (a warn when tight goes to
  Needs attention); back up's confirm says what happens when short.
- [x] 1bdb910: destroy app asks keep/delete backups (`--with-backups`);
  host menu `B` prune backups of destroyed apps (typed confirm).
- [x] M1.4 (3f618a4): roll back's "volumes: back to then"
  (`--with-volumes`), checked against the before-deploy backups like flk
  does; before-deploy backups labelled in Backups, and on the release
  that took them. Checked live: the volume's data went back with v1.
- [x] M1.5 (63db57f, fbedbe7): volume menu `m` move (`--dir` or
  `--path`, machine stopped). Checked live, out and back into the state
  dir.

## From flk M2 (files in volumes)

- [x] ef6f865: volume menu `f` browse files: directories, text files (up
  to 1M; binary and bigger ones are copied out), the live volume or any
  backup (`b`), copy out (`c`, to the dir lazyflk started in). Read-only
  on purpose: writes need the machine stopped and stay on the command
  line. Checked live on a test app.
- [x] Fixtures recaptured at flk c49d762 (help-all.json has files,
  events, exec).

## From flk M3

- [x] G7 events (c0a98f4): one `flk events --all --json --follow` per
  session; a live event reloads the main view at once (and drops that
  app's cached tabs), so polling is a 30s backstop; reconnects with
  `--since`, dropping repeats; Events tabs on the host, apps, machines.
  Checked live: a machine stopped from the CLI showed within 1s.
- [x] exec (25b23ad): machine menu `e` run a command (`flk exec -i ID
  -- sh -c LINE`, output and exit status in the job view) and `h` shell
  (`flk ssh console`, the terminal handed over like the console; `!` on
  the main view). The palette puts exec's command after `--` and treats
  ssh console without -C/--send and exec --tty as interactive. Checked
  live. "run it: as is" skips sh -c, for images without a shell (static
  init, 4f47d96).

## From flk 21ffec9 and 7cb3ddb (host settings from the CLI, 2026-10-15)

Note left by the flk side for whoever picks this up. All additive; nothing
existing changed shape. Recapture fixtures (help-all.json) first so the
palette and forms see the new command and options.
- [x] **`flk config set KEY=VALUE...`** (done 2026-11-11: host menu `c`
  settings, a field per key flk's help names, prefilled, only what
  changed is set; a key with several values, like two binds, is left to
  the file because config set writes one; tested on fixtures only, not
  run on the reference host) writes `~/.config/flk/host.toml`.
  Keys: backup_dir, backup_keep, address, bind, backup_copy_to,
  backup_copy_keep, backup_copy_warn_days (also listed in `flk help config
  set`). `*_keep` / `*_days` must be whole numbers; bind/address are
  validated before the file is replaced, so a bad value exits 1 with
  `Error: ...` and the file is unchanged. Success prints `key = value
  (path)` per key, then `Next: flk doctor`.
  Idea: a host menu "settings" form (one field per key, prefilled from
  `config show --host`), run as a job, then refresh doctor.
- [x] **`flk config show --host`** (prefills the form; not yet on the
  Health view) prints `{"file", "settings"}` (settings
  as parsed; empty `{}` when the file doesn't exist). Use it to prefill the
  form and to show host settings on the Health/host view.
- [x] **Doctor's backup_dir hints changed** (done: a step naming `flk
  config set KEY=` opens the settings form with KEY first): "no backup_dir set" now hints
  `flk config set backup_dir=/path/to/backups` (a placeholder path), and
  "backup_dir ... missing or not writable" hints `mount it, or: flk config
  set backup_dir=/new/path`. Today `actions.Fix` makes these copy-only
  (not in `runnable`'s allow-list), which is safe. Don't add them to the
  allow-list as is: the path is a placeholder. Better: Needs attention's
  fix opens the settings form with backup_dir focused.
- [x] (Done, sprint 4, 0.4.0.) **`flk setup --fix`** (new option) applies the no-root fixes: the
  `~/.local/bin/flk` symlink and podman short-name registries. Without
  `--fix`, `flk setup` prompts only when stdin and stdout are both
  terminals, so a lazyflk job never hangs on it; pass `--fix` if lazyflk
  offers setup as an action.

## From flk 97f57a1 and after (R1 landed; M6 planned; updated 2026-11-08)

Note left by the flk side: what flk's PLAN.md R1 and M6 add that lazyflk
could use. R1 is on flk main since 7f0317f (2026-11-05), so its items
below are ready to integrate (recapture fixtures first). M6 isn't built
yet (flk's TODO.md has the specs). All additive.

R1 (on flk main, 7f0317f):
- [x] (Done, sprint 3, 0.3.0: `B` picks a build, `l` on a failed deploy.) **Build logs** (half done 2026-11-11: the path shows on the
  Releases tab, for the current and failed releases, and on a
  deploy.failed event; opening it waits for a flk command that prints
  it, asked in flk's TODO, cf4b96f). Every build's output goes in `apps/APP/builds/vN.log`
  (kept for the kept releases plus the last 3 failures). `deploy.failed`
  events get a `"log"` field with the path, and their `detail` carries the
  build's first error line. `flk releases --json` gets `build_log`. Idea:
  `l` on a failed deploy or release opens its log in the log viewer.
- [x] **Volume owner from the image's USER** (done 2026-11-11: volume
  menu `o` owner runs `flk files chown UID[:GID] VOL:/`, or
  `--recursive`, machine stopped; always offered, not only after a
  "can't write" failure. Checked live on a test app): new volumes take it, and a
  deploy says so. No new command: `flk files chown UID:GID VOL:/` (machine
  stopped) already repairs one. Idea: a volume menu entry for it, shown
  when the machine fails with "can't write /data".
- [x] **`flk deploy --no-backup`** (done 2026-11-11: deploy's form has
  "backup first: as configured / skip it"; not yet offered by itself
  after a failed verify): skips this deploy's before_deploy
  backup. A failed verify names it in its `Next:` lines; the deploy action
  could offer it on that error.
- [x] **`flk images prune [--dry-run]`** (done 2026-11-11: host menu `F`
  free space, "look first" is the default and runs --dry-run), and flk's images labelled
  `flk.app`/`flk.release`. Idea: a host-level "free space" action showing
  the dry run first. Note for the palette: in `help --all --json`,
  `images` now has subcommands (`list`, the default, and `prune`) like
  `releases`; `flk images` and `flk images --json` are unchanged.
- [x] (Nothing to do: information only.) **flk-tmux.service restarts resume the VMs.** No new CLI. Events
  show the stop/resume pair; a restart now shows as a short blip.
- [x] **Pruned copies** (flk 56721dc; done, backups-pruned.json): in
  `volumes backups --json`, a `copies` entry whose file was pruned at
  its destination has `pruned_at`; don't show it as a copy that's there.
- [x] **New help topics** `dockerfile`, `host`, `bugs` (`flk help TOPIC`;
  they're in `help --all --json` "topics"). Recaptured `help-all.json`
  and the topics at flk 39e07f4.

M6 (not started; for flkforge, the new app wizard at ~/d.flkforge):
- [x] **`flk build [--json]`** (2ca82f0/aba8002; on flk main since the
  merge fe20255, 2026-11-11; done the same day: app menu `K` check build
  runs `flk -a APP build` as a job and shows flk's own report; --json
  isn't used. Checked live on a test app): build and inspect without deploying.
  JSON: ok, app, source, tag (flk.local/APP:build), build_log, seconds,
  image_bytes, rootfs_bytes, rootfs_used_bytes, init (shell|static),
  agent, cmd, cmd_from (flk.toml|image|default), workdir, env (names),
  user {name, uid, gid, root, switch: setpriv|agent|chroot|none|null},
  mounts [{source, destination, in_image, type, uid, gid, entries}],
  warnings [{code, message, fix}]. A failure with --json: {ok: false,
  error, said, step, build_log}, exit 1. Idea: a "check build" action in
  the app menu, its warnings in the Config tab.
- [x] **Image warnings** (8947c87, on flk main with fe20255; done
  2026-11-11: the current release's on the Releases tab and leading the
  Config tab, each with its fix; older releases say how many. Checked
  live on a test app with no CMD): deploy prints them and
  keeps them in each release (`releases --json` "warnings": [{code,
  message, fix}]); `config show` has "image_warnings" (the current
  release's; null before a deploy) and its "warnings" strings now include
  [[mounts]] sources that aren't volume names. `flk images --json` rows
  have "trial" (a flk build's image), which `images prune` removes.
- [x] (Done, sprint 3, 0.3.0.) **New check types**: `exec`, `udp`, `a2s`, and a `[deploy]
  preflight` hook. Check results in deploy output and events will name
  them; show the type in the release/check views.
- [x] (Done, sprint 2, 0.2.0.) **Health while running** (planned, from enshrouded.flk #3): checks
  on an interval, the last result per machine in `flk status --json`
  (`checks: {NAME: {ok, at, since}}`), `check.failed`/`check.recovered`
  events. Would give the tree a live health mark per machine.
- [x] (Done, sprint 3, 0.3.0.) **`flk logs --boot`** (planned): the log since the latest boot,
  across rotation. The log viewer could open there.
- (See Open, at the top.) **flk.toml keys in `help --all --json`**: could drive config hints
  in a config view.
- (Parked: see Open, at the top.) **flkforge**: a separate tool (CLI and wizard) that writes new apps.
  Possible later: a "new app…" action that starts it. Talk to the user
  before building anything.

## Polish (2026-10-13)

- [x] `{input}` takes any one line (apostrophes too): passed to sh as $1.
- [x] 80 columns: the detail pane wraps long lines (under a field's
  value; paths cut, not split at hyphens); short header; footers drop
  whole hints and keep `? help` and `esc`; tree ports drop the host's
  own address when narrow; port lines name the address once.

## Sprint 1 after the split (2026-10-14)

- [x] `--version`; GitHub Actions (gofmt, vet, build, `go test -race`:
  the race detector can't run on the reference host, no C compiler);
  AGENTS.md: every non-`flkt-*` app is real (`opencode-sandbox` too),
  and flk gaps go to the flk agent.
- [x] Fixtures at flk 39febf8 (a third app, with no ports).
- [x] **Healthy folds** (SPEC 5.1): Storage, Podman and Services fold to
  a summary line while fine and open by themselves on a problem; healthy
  apps fold from the bottom when the tree doesn't fit; a fold by hand
  holds until the health changes.
- [x] **Edit, check, deploy:** `E` opens flk.toml in `$EDITOR`, then the
  Config tab (warnings first) and a nudge to `d`; app menu `A` edits
  `.lazyflk.toml`. Checked live on a test app.
- [x] Machine menu shell asks which user (`ssh console --user`).
- [x] **G13** (flk a6c6975): a failed deploy's status says "machines
  unchanged (still on vN)"; flk's Next: on stderr is styled; deploy.failed
  is a failure in Events. Checked live with a failing Dockerfile.
- [x] **G14** (flk a6c6975): new volume has an owner field when flk lists
  `volumes create --owner` (`flk.Help.HasOption`, so an older flk gets
  the old form); `owner_from_image` on the volume Overview.
- [x] App-level `flk start|stop|restart` (a6c6975): app menu s, S, R and
  `s` on an app; stop all moved to p. Checked live on a test app.
- [x] `--test-apps flkt-`: actions only on test apps (after a live check
  stopped mqtt-flk by a wrong selection; it was started again in a
  minute). Checked live: refused on minecraft-flk.
- [x] Internal names (flk M4 ad960ec, G16 0227eac): flk's `internal_names`
  on the machine Overview, APP.internal on the app's, `internal_hosts` on
  Config. Checked live on a two-machine test app.
- [x] Pins with hints: a default pin this host doesn't have is left out;
  `P` on a service edits `~/.config/lazyflk/pins` in the editor (created
  first with what's shown and a note on the format); each service and the
  section say where the pins come from. `snap.mosquitto.mosquitto`-style
  names get `.service` (they have dots but no type). Checked live with a
  scratch config dir.
- [x] Services: a socket-activated unit (ssh here) showed as off while
  idle; now `◌ ssh (listening)` when NAME.socket is active, and the
  section says "4 running, 1 listening" (2026-11-11).
- (See Open, at the top.) Maybe: `/` filters the tree, if a host outgrows folding.

## Stopped on purpose (2026-11-11)

- [x] An app whose machines the admin stopped (`desired_state` stopped)
  isn't a problem: it sorts last, folds to `▸ NAME  stopped`, and Needs
  attention has one line for all of them (`○ 3 apps stopped: ...`)
  instead of flk's "is stopped; start it" step per machine. Opened by
  hand it stays open; started again it's an app like the others. A
  machine whose restart policy gave up, or that should be running, is
  still a problem. Checked live (read-only) on the reference host.
  lazyflk tells flk's step apart by its wording plus the machine's
  state; asked flk for a `kind` per step (flk's TODO, "For lazyflk").
- [x] The attach snapshot no longer depends on the test running inside
  tmux (`make test` failed there).

## Fixtures on any day (2026-11-11)

- [x] The tests no longer need a quiet three-app host with minecraft-flk
  first: they find the test app by name (`testApp`, `goTo`, `mc`), check
  what must agree instead of the day's counts, and build the states the
  capture doesn't have (ssh idle on its socket). All fixtures recaptured
  at flk cf4b96f: seven apps, three stopped, one doctor warning, so
  `--demo` shows stopped apps folded at the bottom.
- (See Open, at the top.) `logs-minecraft-flk.txt` is the real server log: player names and
  client addresses. Fine in a private repo; before publishing, capture it
  from a test app or have capture.sh mask them.

## From flk's lazyflk-gaps branch (c4afa65, 40ae7f4, 1cb50a2; 2026-11-11)

What lazyflk asked flk for the same day; on flk main since 0c37295, and
the fixtures are captured there. Each is used only where flk has it, so
an older flk still works.
- [x] (Done, sprint 3, 0.3.0.) From flk 7545806 (nothing asked, noted by the flk side): machines
  have `root_disk_mb` (size of `/`, null when the disk file is missing)
  in `machine list --json`, `machine status` and `context --json`, and
  `flk machine extend ID --size GB [--restart]` grows a machine's root
  disk until the next deploy. Idea: the size on the machine Overview,
  and a machine menu "extend root disk" action. Details in flk's TODO.md
  "For lazyflk".
- [x] `flk releases log`: app menu `B` build log opens the newest build's
  output (failed or not) in the log viewer; a read, so it works on any app
  under --test-apps. Checked live on a test app with the branch's flk.
  Not yet: `l` straight from a failed deploy's event or job, or picking
  an older release's log.
- [x] `next_steps_detail`: a step of kind `stopped` is what stays out of
  Needs attention; the " is stopped;" wording is only the fallback for a
  flk without the field. The other kinds (setup, info, ok) aren't used yet.
- [x] `config set bind=A,B` and `config unset`: the settings form offers
  a bind with several addresses, and a field emptied is unset (set and
  unset are two commands: one at a time). Tested on fixtures only.

## Known gaps

- [x] **Reboots and log rotation** pin a banner in the followed log
  (`x` dismisses); checked live with a restart.
- [x] **Detaching from the console inside tmux** (`Ctrl-b Ctrl-b d`):
  checked through a real outer tmux client (2026-10-13): back in
  lazyflk, the outer tmux stays attached, the machine keeps running.

## From flk ed47eab (flk ssh mount, 2026-11-17; nothing asked, noted by the flk side)

- [x] (Done, sprint 3, 0.3.0: shown, and unmount; mounting stays on the command line.) flk can mount a directory of a running machine on the host with
  sshfs: `flk ssh mount PATH DIR [--user U] [--read-only]`,
  `flk ssh unmount DIR|--all [--force]`, `flk ssh mounts --json`
  (`[{ app, machine, user, path, dir, read_only, state }]`, every app's;
  state `ok`, `machine stopped` or `machine gone`). `flk status --json`
  has `ssh_mounts` (the same rows, that app's; absent on an older flk).
  A flk has it when `help --all --json` lists `ssh` with `mount`. Idea:
  show an app's mounts on its Overview and offer unmount; mounting needs
  a path and a directory, and the image must have `sftp-server` (flk's
  error says what to add). Details in flk's TODO.md "For lazyflk".

## From flk 2f5f00f (flk logs --boot, 2026-11-20; nothing asked, noted by the flk side)

- [x] (Done, sprint 3, 0.3.0.) `flk logs [-i ID] --boot [-n N] [--no-tail|-f]` prints a machine's
  log from its latest `--- flk: booting ID (release vN) at TIME ---`
  line on, across the rotation (`console.log.1` too): all of it, or the
  last N lines with `-n`. With `-f` it goes on following from where the
  printing stopped. Use `-i`: with several machines each part has tail's
  `==> FILE <==` header. When the boot's start is older than both log
  files, flk prints what's kept, with a note on stderr. A flk has it
  when `help --all --json` lists `--boot` under `logs`. This is the
  "planned" `flk logs --boot` entry above: the log viewer could open at
  the boot, or offer "this boot" next to the last lines. Details in
  flk's TODO.md "For lazyflk".

## From flk a4654bc (health while running, 2026-11-20; nothing asked, noted by the flk side)

- [x] (Done, sprint 2, 0.2.0.) This is the planned "Health while running" entry above, now in flk:
  - `flk status --json` and `flk machine list --json`: each machine has
    `checks: { NAME: { type, interval, ok, at, since, detail } }`, one
    entry per `[checks.NAME]`. `ok` is true, false or null (not run since
    this boot, or the machine is stopped); `since` is when it began
    passing or failing; `interval` is seconds, or null for a check only
    deploys run. Absent on an older flk. A health mark per machine can
    come from this.
  - `flk check [-i ID] [--all] [--due] --json` runs them now (a "Check
    now" key): `[{ app, machine, name, type, what, interval, ok, at,
    since, detail?, changed?, skipped? }]`. Exit code 2 means a check is
    failing, not that the command broke.
  - Events: `check.recovered` is new; `check.failed` and `check.passed`
    now also come from `flk check`, not only from deploys.
  - `flk context --json`: a failing check is a next step of kind
    `problem` with its `machine`. `flk doctor --json` warns when checks
    have an interval and `flk-check.timer` isn't installed or running,
    and `services` lists `flk-check.timer` and `flk-check.service`.
  Details in flk's TODO.md "For lazyflk" and `flk help check`.

## From flk 53483cd ([flk] log_max_mb, 2026-11-21; nothing asked, nothing to do)

- [x] (Done, sprint 3, 0.3.0: on Config.) A new flk.toml key, `[flk] log_max_mb`: the app's own size limit for
  a machine's `console.log` (default: the host's 10MB). Additive:
  `flk config show --json` has `machine_config.log_max_mb` and
  `flk machine status ID` has `config.log_max_mb` (a number, or null for
  the host's limit). `flk logs` is as before; a machine can now keep more
  than 20MB of log, so read it through `flk logs`, not whole into memory.
  Details in flk's TODO.md "For lazyflk".

## From flk, 2026-11-21: versions and a changelog (Dayne's ask; yours to decide for lazyflk)

- [x] (Done, 0.2.0: tags and CHANGELOG.md.) flk has version numbers that change and a `CHANGELOG.md`
  (on flk main since v0.6.0, 2026-11-22). flk said 0.1.0
  from its first commit; it is 0.6.0 now, and 0.1.0 to 0.5.0 are named
  afterwards, each with its commit. For lazyflk:
  - `flk version`, `flk context --json` (`flk.version`) and
    `flk help --all --json` (`version`) say 0.6.0 and go up from
    there. The fixtures hold 0.1.0, which is fine until a recapture.
  - flk's `CHANGELOG.md` says which version added each command, option
    and JSON field, so "needs flk X or later" can be said per feature.
  - Dayne said lazyflk probably needs the same (a changelog, and
    versions or tags that mean something). `lazyflk --version` comes
    from Go's build info today and the repo has no tags. Whether and
    how is the lazyflk lead's call.

## From flk, 2026-11-24: host checks, disk checks, the guest kernel (on flk main d38257c; nothing asked, all additive)

- [x] (Done, sprint 1.) **Host events** (flk main 8db719c). `flk events --all` (`-f --json`
  too) now has `host.problem` and `host.recovered`: a check of the host
  (what `flk doctor` checks) began to warn or fail, or passes again.
  Their `app` and `machine` are null, the first events without an app
  (Go decodes that to ""; don't file them under an app named ""). `detail`
  is `ID: STATUS: label -> fix`. Good for Needs attention.
  - `flk doctor --json` and `flk context --json` (`host.problems`): every
    check has an `id` (`bridge`, `port_helper`, `disk:/data`,
    `service:flk-check.timer`...) that stays the same while the label
    changes. Key on the id, not the label.
  - `flk check --host [--json]`: rows like a machine check's, with
    `app: null`, `machine: null`, `type: "host"`, `name` the id, `status`
    pass, warn or fail, `since`. `flk check --all --due --json` (the
    timer's run) can hold such rows too.
  - New doctor checks: `disk:MOUNT` (warns at `disk_warn_percent`,
    default 90) and `backup_age` (only when `backup_warn_days` is set).
    Both are host settings (`flk config set`, `config show --host`).
- [x] (Done, sprint 3, 0.3.0.) **A check type, `disk`** (flk main 749544c). In `checks` and in
  `flk check --json` it is `type: "disk"` like any other; `what` reads
  `disk /data under 90%`, and a failing one's `detail` says how full
  (`/data is 93% full (limit 90%), 68MB free`). flk.toml: `path`,
  `max_percent` (in `flk help --all --json` `config_keys`).
- [x] (Done, sprint 3, 0.3.0.) **The guest kernel, recorded** (flk main ce7cf79). `kernel:
  { version, sha256 }` on each machine in `flk status --json` and
  `flk machine list --json` (its latest boot; null before flk recorded
  it) and on each release in `flk releases --json` (absent on older
  ones); `kernel` (a name, e.g. `"6.18.56+"`) on the events of a boot;
  `kernel: { path, version, sha256 }` in `flk doctor --json` and as
  `flk.kernel` in `flk context --json` (the host's). A running machine
  whose `kernel.sha256` isn't the host's boots the newer kernel at its
  next start; `flk status` says so in text.
  Details in flk's TODO.md "For lazyflk" and CHANGELOG.md "Unreleased".

## From flk 0.16.0 (2026-12-22; nothing asked; noted by the flk side)

flk's TODO.md "For lazyflk" was checked against your code today (at
f241cc0): everything it listed as "to tell lazyflk" up to 0.15.0 you
already read, and it is ticked there. What is new since:

- [x] **`flk logs -f` follows the app's machines** (used since
  lazyflk 0.12.0, sprint 12; flk 3a7e60c,
  0.16.0; spaceengineers #8). The follower is flk's own, no `tail -F`.
  A machine made while it runs is followed from its first line, a
  destroyed one is dropped, and with no machine left it waits for the
  next. It ends with `Error: ...is gone` and exit 1 when the app is
  destroyed, or with `-i ID` when that machine is. When the output
  changes file it prints an empty line and `==> FILE <==`, as tail
  did for an app with several machines; an app with one machine now
  gets that line once, at a replacement. A log viewer that follows an
  app without `-i` needn't restart its follower after a deploy that
  made new machines; one that follows with `-i` should take exit 1 as
  "this machine is gone", not as a failure to show.
- [ ] **`flk files cp` across hosts** (flk 3a7e60c, 0.16.0;
  spaceengineers #5). For an app on another host (`[flk] host`, `-H`)
  the side that isn't `VOL:PATH` is a path on the host the command is
  typed at. Nothing for lazyflk until it shows a peer's apps.
- [x] **A restore leftover's `at`** (flk 7d73e00, 0.16.0): your report;
  it is the time in the file's name now. Your fixture
  `volumes-flkt-lazyflk-s11.json` has the old, wrong time.
- [ ] **`flk exec -- CMD -h` on a peer** (flk e7901c9, 0.16.1;
  spaceengineers #7): the command's own `-h`,
  `--help`, `--all` or `--host` no longer keeps the exec on this host.
  Nothing for lazyflk.
- Not used by lazyflk yet, for when it shows a second host: `flk peers
  --json`, `-H HOST` / `FLK_HOST` on every command, `host` in `flk
  version --json`, `origin` on a release (flk 0.8.0). One list over
  both hosts is flk's R5 (`docs/remote-design.md`), not built: your
  wishes for its shape go in flk's TODO.md.
- Still open on the flk side from your sprint 7: item 5 (a volume
  meant to have no backups) and item 6 (`volumes backups --all
  --json`).
