# lazyflk TODO

lazyflk's own backlog. What lazyflk needs from flk is in flk's `TODO.md`
("For lazyflk", github.com/dayne/d.flk) and SPEC section 9; G1–G11 are done.

## Open (gathered 2026-12-05)

Everything below this section is done or is history, unless it is
listed here.

- [x] `fixtures/logs-minecraft-flk.txt` is the real server log:
  capture.sh masks it since 2026-12-05 (`mask_log`: player names, chat,
  commands, UUIDs, outside addresses). Names are learned from the lines
  that introduce a player, so read the diff after a recapture. The
  commits before this one still have the unmasked captures.
- [ ] flk.toml keys from `flk help --all --json` (`config_keys`): could
  drive hints in a config view. An idea, not designed.
- [ ] Maybe: `/` filters the tree, if a host outgrows folding.
- [ ] A build log from an event: `l` works on a failed deploy's output
  and `B` picks any build, but the Events tabs are lists without a
  cursor.
- [ ] `next_steps_detail` kinds `setup`, `info` and `ok` aren't used
  (only `stopped` and `problem` are).

Parked, by Dayne's decision:
- Other hosts (`-H`, `flk peers`, `[flk] host`): nothing built. `ssh -t
  HOST lazyflk` is the way once lazyflk is installed there.
- flkforge ("New app…"): on hold until Dayne says.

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
- [x] Tag `v0.1.0` (commit 637fd25, local: not pushed) and `CHANGELOG.md`.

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

- Other hosts (`-H`, `flk peers`, `[flk] host`): nothing built. `ssh -t
  HOST lazyflk` is the way once lazyflk is installed there; a README
  line when it is.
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
