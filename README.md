# lazyflk

A terminal UI for hosts running [flk](https://github.com/dayne/d.flk)
(local Firecracker microVMs with the fly.io workflow). See `SPEC.md` for
scope and design, `TODO.md` for what's open, and `AGENTS.md` if you're an
agent working on it.

    make                    # what you can do: build, install, update, demo, test...
    make install            # once: build, and link ~/.local/bin/lazyflk to it
    make update             # later: git pull and build (the link follows)
    lazyflk --demo          # fixtures/, no flk calls
    lazyflk                 # flk from --flk, $LAZYFLK_FLK or PATH

Without make: `go build -o lazyflk ./cmd/lazyflk`, or
`go install github.com/dayne/d.lazyflk/cmd/lazyflk@latest`.

Flags: `--demo` (actions say what they'd run, and run nothing),
`--read-only` (only look: logs, health and check now stay), `--no-mouse` (leave the mouse to the
terminal), `--refresh 5s` (0 loads once), `--flk PATH`, `--version`,
`--test-apps flkt-` (actions only on apps named `flkt-*`; everything else
stays readable: for trying things out next to real apps).

Other hosts: when this host knows other flk hosts (`flk peers`; flk
0.24.0 or later), each shows under the tree with its health and its
apps, asked over ssh every 30s (`flk context --all --peers --json`). The
host and an app there have the same tabs as here, read with `flk -H
HOST` while open (not the filesystems' fill, nor the Storage, Podman
and Services sections, which read this machine). lazyflk only looks
at another host: nothing is started, stopped, deployed or changed there
from here; for that, `ssh -t HOST lazyflk`. Each read logs in again
unless ssh shares a connection; flk takes your ssh command from
`FLK_SSH` (see `flk help remote`), for example:

    export FLK_SSH="ssh -o ControlMaster=auto -o ControlPersist=120 -o ControlPath=$XDG_RUNTIME_DIR/flk-ssh/%C"

Mouse: click a tree row, a tab, a menu or palette entry, a Needs attention
entry (again to run its fix) or a footer key; the wheel scrolls what's
under it. Clicking the selected app or section folds it. With the mouse on, select
text with Shift held (Option on macOS), or start with `--no-mouse`.

Keys: `↑↓` move, `←→` fold, `tab`/`1`…`9` tabs, `pgup`/`pgdn` scroll a tab,
`l` follow logs (then `f` follow, `/` search, `n`/`N`, `w` wrap, `[ ]`
machine, `esc` back), `i` a cursor on a tab's rows (events, releases,
backups, the keys of flk.toml; on Events `t` picks the kind and `b`
goes further back), `c` copies a shown flk command, `/` filter the tree by name or state
(`esc` shows every app again), `?` help for the current view, `q` quit.

Actions: `enter` or `x` opens the selection's actions; `s` starts or stops
a machine (or all of an app's: `flk start`/`flk stop`), `d` deploys an app, `E` edits its flk.toml in `$VISUAL` or
`$EDITOR` (else vi; then the Config tab shows how flk reads it, and `d`
deploys it), `a` goes through Needs attention (`enter` runs the fix flk
names). The app menu's `A` edits its `.lazyflk.toml`. Each action shows its flk command first, asks
before anything disruptive, and wants the name typed before destroying
data. Output streams into a full-screen view (`ctrl+c` interrupts, `esc`
hides it while it runs); `L` is the log of everything run. Secret values go
to flk on stdin (`secrets set NAME=-`), so they never appear on screen or
in the log. Root steps (`sudo ...`) are only ever copied (OSC 52), never run.

Console: `c` attaches to a machine's console in your terminal (detach with
`Ctrl-b d`, or `Ctrl-b Ctrl-b d` inside tmux) and comes back; `>` types one
line into it (`flk console ID --send`) and shows the answer in the followed
log. `:` is every flk command from `flk help --all --json`, with a form
built from its args and options. `H` browses flk's guides (`flk help
TOPIC`).

Host: the Health, Services (flk-net / flk-machines units), Ports, Disk
(`df` plus `flk disk`: what flk uses per app, and backups) and Images
(`flk images`) tabs. Machines show live CPU, memory and uptime (`flk
machine stats`). With a flk that has them (schema 1), polling uses `flk
context --all --json --no-host` and takes host health from `flk doctor
--json` every 30s; an older flk still works, with the full context each
time and those tabs saying what's missing.

Beyond flk (SPEC 10), sections below Host. A healthy section folds to one
line (`▸ Podman  7 images`) and opens by itself when something there needs
attention; `→`/`enter` opens one, `←` folds it. When the tree doesn't fit,
healthy apps fold too, from the bottom, so the ones with problems stay
open. Folding by hand holds until that app's or section's health changes.
- **Storage**: each filesystem holding flk's data and backups, its devices
  (`lsblk`: disk, partition, LVM volume), LVM snapshots, and room left in
  the volume group (growing is a `sudo lvextend` to copy).
- **Podman**: containers (including build containers an interrupted build
  left behind, with `podman rm --storage` behind a typed confirm),
  long-running test containers, and images that aren't flk's.
- **Services**: flk's units, then pinned ones from `~/.config/lazyflk/pins`
  (one unit per line). Without that file, the defaults (`ssh`,
  `snap.mosquitto.mosquitto`, `chrony`) that this host has. `P` on a
  service opens the pins in your editor, creating the file first with
  what's shown and a note on the format. `l` follows
  `journalctl -u UNIT -f`; restart/stop/start are `sudo systemctl ...` to
  copy.

App actions: a `.lazyflk.toml` next to an app's `flk.toml` adds the app's
own commands to its menu (and its machines'):

    [actions]
    save = "flk -a {app} console {machine} --send save-all --wait-log 'Saved the game'"

    [actions.say]
    run  = "flk -a {app} console {machine} --send 'say {input}'"
    help = "broadcast a message to the players"

Placeholders: `{app}`, `{machine}`, `{machine.name}`, `{volume.NAME}` (its
file), `{dir}`, `{input}` (asked for: one line of any text). It runs with
`sh -c` in the app's directory, after showing the expanded command and
asking. The typed text is passed to sh as `$1` and `{input}` becomes
`"$1"` (quoted to fit where it stands), so quotes, `$` and the like
arrive as text and never run.

Tests: `go test ./...`. Main view snapshots are in
`internal/ui/testdata/`; after an intended change to the screen, rewrite
them with `go test ./internal/ui -update` and review the diff.

Layout: `cmd/lazyflk/` (flags), `internal/flk/` (client, types, streams,
and the `Fake` runner that serves `fixtures/`), `internal/actions/` (the
action table: selection → flk command, and fixes for `next_steps`),
`internal/host/` (`df`), `internal/providers/` (storage, podman,
services, app actions), `internal/ui/` (Bubble Tea views), `fixtures/`
(real output, embedded for `--demo`; `fixtures/capture.sh` recaptures).
