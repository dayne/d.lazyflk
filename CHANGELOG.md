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

Nothing yet.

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

## 0.1.0 (2026-11-11, commit 637fd25)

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
