package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
)

// hostEvents is the demo model on the host's Events tab, the stream read.
func hostEvents(t *testing.T) *Model {
	t.Helper()
	m := demoModel(t, 160, 48)
	send(m, runCmd(m.startEvents())...)
	goTo(m, kindHost)
	press(m, "2")
	send(m)
	return m
}

// rowOf moves the cursor down to the first event row that fits.
func rowOf(t *testing.T, m *Model, fits func(flk.Event) bool) flk.Event {
	t.Helper()
	screen(m)                             // draw: the rows are known after it
	for i := 0; i < len(m.tabRows); i++ { // from the top
		press(m, "up")
	}
	screen(m)
	for i := 0; i < len(m.tabRows); i++ {
		if r, ok := m.row(); ok && r.event != nil && fits(*r.event) {
			return *r.event
		}
		press(m, "down")
		screen(m)
	}
	t.Fatalf("no such event among %d rows", len(m.tabRows))
	return flk.Event{}
}

// i puts a cursor on the Events rows: it moves with up and down, the
// tree's selection stays, the view follows it, and esc takes it off.
func TestRowsCursor(t *testing.T) {
	m := hostEvents(t)
	tree := m.cursor
	press(m, "i")
	s := screen(m)
	if !m.rowsOn || len(m.tabRows) < 20 || !strings.Contains(s, "› ") || !strings.Contains(s, "enter the event whole") {
		t.Fatalf("no cursor on the rows (%d rows):\n%s", len(m.tabRows), s)
	}
	first := m.tabRows[0].id
	for i := 0; i < len(m.tabRows)+3; i++ { // past the end: it stops on the last
		press(m, "down")
	}
	s = screen(m)
	last := m.tabRows[len(m.tabRows)-1]
	if m.cursor != tree || m.rowCur != len(m.tabRows)-1 || m.detailTop == 0 {
		t.Fatalf("tree %d (was %d), row %d of %d, top %d", m.cursor, tree, m.rowCur, len(m.tabRows), m.detailTop)
	}
	if !strings.Contains(s, "› ") { // the cursor's row is on the screen
		t.Errorf("the view didn't follow the cursor:\n%s", s)
	}
	// a new event comes: the cursor stays on its event, not on its place
	m.ev.list = append(m.ev.list, flk.Event{At: "2027-01-01T00:00:00.000Z", Type: "machine.started", App: "minecraft-flk"})
	screen(m)
	if r, _ := m.row(); r.id != last.id || m.rowCur != len(m.tabRows)-1 {
		t.Errorf("the cursor left its event: %q, want %q", r.id, last.id)
	}
	// on the first row it rides the newest
	for i := 0; i < len(m.tabRows)+3; i++ {
		press(m, "up")
	}
	screen(m)
	m.ev.list = append(m.ev.list, flk.Event{At: "2027-01-01T00:00:01.000Z", Type: "machine.stopped", App: "minecraft-flk"})
	screen(m)
	if r, _ := m.row(); m.rowCur != 0 || r.id == first || r.event.Type != "machine.stopped" {
		t.Errorf("on the first row the cursor should ride the newest: row %d %q", m.rowCur, r.id)
	}
	press(m, "esc")
	if s = screen(m); m.rowsOn || strings.Contains(s, "› ") {
		t.Errorf("esc should take the cursor off:\n%s", s)
	}
	// a tab without rows says so, and leaving a tab takes the cursor off
	press(m, "1", "i")
	if m.rowsOn || !strings.Contains(m.note, "no rows") {
		t.Errorf("Health has no rows: on %v, note %q", m.rowsOn, m.note)
	}
	press(m, "2", "i", "1")
	if m.rowsOn {
		t.Error("the cursor stayed on after leaving the tab")
	}
}

// enter shows an event whole: every field flk sent, the detail uncut.
func TestEventWhole(t *testing.T) {
	m := hostEvents(t)
	press(m, "i")
	e := rowOf(t, m, func(e flk.Event) bool { return e.Type == "backup.skipped" })
	press(m, "enter")
	s := screen(m)
	if m.eventBox == nil {
		t.Fatalf("no event box:\n%s", s)
	}
	for _, want := range []string{"┌ event", "backup.skipped", "app", e.App, "volume", "why", "esc close"} {
		if !strings.Contains(s, want) {
			t.Errorf("the event whole lacks %q:\n%s", want, s)
		}
	}
	press(m, "esc")
	if m.eventBox != nil || !m.rowsOn {
		t.Errorf("esc closes the box and leaves the cursor: box %v, rows %v", m.eventBox, m.rowsOn)
	}
	// a stop says why, in words, on its row and in its box
	e = rowOf(t, m, func(e flk.Event) bool { return e.Type == "machine.stopped" && e.Reason == "backup" })
	if l := m.eventLine(e, true); !strings.Contains(l, "(for a backup)") {
		t.Errorf("row: %s", l)
	}
	press(m, "enter")
	if s = screen(m); !strings.Contains(s, "for a backup") || !strings.Contains(s, "reason") {
		t.Errorf("box:\n%s", s)
	}
}

func TestReasonWords(t *testing.T) {
	for _, c := range []struct{ typ, reason, want string }{
		{"machine.stopped", "host", "the host went down, or flk's services were restarted"},
		{"machine.started", "host", "the host came up, or flk's services were restarted"},
		{"machine.stopped", "stop-all", "flk stop-all, by hand"},
		{"machine.suspended", "host", "the host went down, or flk's services were restarted"},
		{"machine.paused", "backup", "for a backup"},
		{"machine.resumed", "backup", "after a backup"},
		{"machine.stopped", "something-new", "reason: something-new"},
		{"machine.stopped", "", ""},
		{"deploy.failed", "stop", ""},
	} {
		if got := reasonWords(flk.Event{Type: c.typ, Reason: c.reason}); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.typ, c.reason, got, c.want)
		}
	}
}

// l on a deploy's event opens that release's build log; a failed build's
// event names its log file. g goes to the event's app.
func TestEventBuildLogAndJump(t *testing.T) {
	m := hostEvents(t)
	press(m, "i")
	e := rowOf(t, m, func(e flk.Event) bool { return e.Type == "deploy.succeeded" && e.Release > 0 })
	press(m, "l")
	if m.logs == nil {
		t.Fatalf("no log viewer: %q\n%s", m.note, screen(m))
	}
	if s := screen(m); !strings.Contains(s, "$ flk -a "+e.App+" releases log v") {
		t.Errorf("build log of the release:\n%s", s)
	}
	press(m, "q")
	if cmd := m.eventBuildLog(flk.Event{Type: "deploy.failed", App: "minecraft-flk", Log: "build-20261221.log"}); cmd == nil || m.logs == nil {
		t.Fatal("a failed build's log didn't open")
	}
	if s := screen(m); !strings.Contains(s, "releases log build-20261221.log") {
		t.Errorf("by its file:\n%s", s)
	}
	press(m, "q")
	if m.eventBuildLog(flk.Event{Type: "machine.started", App: "minecraft-flk"}); !strings.Contains(m.note, "a deploy's") {
		t.Errorf("not a deploy: %q", m.note)
	}

	// g: to the event's machine, or its app when the machine is gone
	m.goToEvent(flk.Event{Type: "machine.started", App: "minecraft-flk", Machine: "gone"})
	if n, _ := m.selected(); n.kind != kindApp || m.apps[n.app].Name != "minecraft-flk" || m.rowsOn {
		t.Errorf("g should select minecraft-flk: %+v, rows %v, note %q", n, m.rowsOn, m.note)
	}
	mc := m.apps[m.nodes[m.cursor].app].Machines[0]
	m.goToEvent(flk.Event{Type: "machine.started", App: "minecraft-flk", Machine: mc.ID})
	if n, _ := m.selected(); n.kind != kindMachine {
		t.Errorf("g should select the machine: %+v", n)
	}
	m.goToEvent(flk.Event{Type: "machine.started", App: "flkt-gone"})
	if !strings.Contains(m.note, "isn't on this host any more") {
		t.Errorf("an app that is gone: %q", m.note)
	}
}

// f on a host.problem offers its step's fix while the step is open.
func TestEventFix(t *testing.T) {
	m := hostEvents(t)
	withState(t, m, func(hc *flk.HostContext) {
		hc.NextSteps = []string{"optional: no backup_dir set -> flk config set backup_dir=/path/to/backups"}
	})
	e := flk.Event{Type: "host.problem", Detail: "backup_dir: warn: no backup_dir set -> flk config set backup_dir=/path/to/backups"}
	m.eventFix(e)
	send(m)
	m.eventFix(e) // the settings load at the first ask
	if m.form == nil || m.form.act.Fields[0].Name != "backup_dir" {
		t.Errorf("the fix should be the settings form: note %q\n%s", m.note, screen(m))
	}
	m.form = nil
	m.eventFix(flk.Event{Type: "host.problem", Detail: "kvm: fail: /dev/kvm read/write -> add yourself to kvm"})
	if !strings.Contains(m.note, "isn't open any more") {
		t.Errorf("a problem that is over: %q", m.note)
	}
}

// enter on a row of the host's Backups tab goes to that volume, on its
// Backups tab.
func TestBackupsRowGoesToVolume(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindHost)
	for i, n := range tabNames(kindHost) {
		if n == "Backups" {
			press(m, string(rune('1'+i)))
		}
	}
	send(m)
	press(m, "i")
	screen(m)
	want := ""
	for i := 0; i < len(m.tabRows); i++ {
		if r, _ := m.row(); r.app == "valheim-flk" { // folded in the tree: stopped
			want = r.vol
			break
		}
		press(m, "down")
		screen(m)
	}
	if want == "" {
		t.Fatalf("no row for valheim-flk among %d", len(m.tabRows))
	}
	if s := screen(m); !strings.Contains(s, "› ") {
		t.Fatalf("no cursor:\n%s", s)
	}
	press(m, "enter")
	n, _ := m.selected()
	if n.kind != kindVolume || m.apps[n.app].Name != "valheim-flk" || m.apps[n.app].Volumes[n.volume].Name != want || m.tabName(n) != "Backups" || m.rowsOn {
		t.Errorf("selected %+v tab %s rows %v note %q\n%s", n, m.tabName(n), m.rowsOn, m.note, screen(m))
	}
}

func TestRowsSnapshots(t *testing.T) {
	was := time.Local // events show local time: the same on any machine
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = was })
	for _, sz := range [][2]int{{80, 24}, {160, 48}} {
		m := demoModel(t, sz[0], sz[1])
		send(m, runCmd(m.startEvents())...)
		goTo(m, kindHost)
		press(m, "2", "i", "down", "down")
		send(m)
		snap(t, m, "rows-events")
		rowOf(t, m, func(e flk.Event) bool { return e.Type == "backup.skipped" })
		press(m, "enter")
		snap(t, m, "rows-event-whole")
		press(m, "esc", "esc", "t", "b")
		send(m)
		snap(t, m, "events-problems-last-day")

		// the host's Health tab after the reference host's reboot of 2026-12-11
		m = demoModel(t, sz[0], sz[1])
		send(m, runCmd(m.startEvents())...)
		goTo(m, kindHost)
		press(m, "1")
		send(m)
		at := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)
		m.now = func() time.Time { return at }
		m.cache[m.eventsSinceSource(hostStartSpan).cmd] = &fetched{val: eventsSince(hostStartEvents(t)), at: at}
		snap(t, m, "health-host-start")
	}
}

// The Disk tab's df view also shows where the backups and their copies
// go (host.toml's backup_dir and a local backup_copy_to).
func TestDiskShowsBackupDisks(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindHost)
	for i, n := range tabNames(kindHost) {
		if n == "Disk" {
			press(m, string(rune('1'+i)))
		}
	}
	send(m)
	send(m) // the host's settings are in: df again, with their dirs
	src := m.diskSource()
	if !strings.Contains(src.cmd, "/data/flk-backups") || !strings.Contains(src.cmd, "/data/backup/flk") {
		t.Fatalf("df doesn't ask about the backup dirs: %s", src.cmd)
	}
	s := screen(m)
	for _, want := range []string{"/data/flk-backups", "holds /data/backup/flk"} {
		if !strings.Contains(s, want) {
			t.Errorf("the df view lacks %q:\n%s", want, s)
		}
	}
}

// flk 0.13.0: trim on a volume's menu (its machine must be running), and
// the volume's Overview says when its mount has discard.
func TestVolumeTrim(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.TestApps = ""
	goTo(m, kindVolume) // minecraft's world: its machine runs
	press(m, "enter")
	if s := screen(m); !strings.Contains(s, "trim") {
		t.Fatalf("no trim on the volume's menu:\n%s", s)
	}
	press(m, "T")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a minecraft-flk volumes trim world" {
		t.Fatalf("trim: %+v\n%s", m.confirm, screen(m))
	}
	press(m, "n")
	// no machine running on it: said, not offered
	a := m.apps[m.nodes[m.cursor].app]
	a.Machines = nil
	h, _ := m.flkHelp()
	for _, act := range actions.For(actions.Target{Kind: actions.Volume, App: a, Volume: a.Volumes[0], Help: &h}) {
		if act.Label == "trim" && !strings.Contains(act.Disabled, "no machine is running") {
			t.Errorf("trim without a machine: %q", act.Disabled)
		}
	}
	// discard in flk.toml shows on the Overview once the config is read
	src := m.configSource("minecraft-flk")
	raw, err := fixtures.FS.ReadFile("config-flkt-lazyflk-s8.json") // a test app's, its mount "world" with discard = true
	if err != nil {
		t.Fatal(err)
	}
	m.cache[src.cmd] = &fetched{val: string(raw), at: m.now()}
	press(m, "1")
	if s := screen(m); !strings.Contains(s, "discard") || !strings.Contains(s, "on in flk.toml") {
		t.Errorf("the Overview doesn't say discard:\n%s", s)
	}
}

// A followed app log goes on to the app's new machine. A flk before
// 0.16.0 lists the consoles once (seen live: the view stayed on a
// destroyed machine's console), so a live machine.started of a machine
// the view doesn't know starts the stream again once the app's machines
// are loaded, when flk hasn't followed it by itself within the grace.
func TestLogsFollowNewMachine(t *testing.T) {
	m := demoModel(t, 160, 48)
	press(m, "l") // the app's logs
	if m.logs == nil || m.logs.sel >= 0 && len(m.logs.machines) != 1 {
		t.Fatalf("no app log view: %+v", m.logs)
	}
	v := m.logs
	v.sel = -1 // all of the app's machines
	gen := v.gen
	clock := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	v.now = func() time.Time { return clock }
	// a machine it knows starting again (a deploy's update) changes nothing
	v.machineEvent(flk.Event{Type: "machine.started", App: v.app, Machine: v.machines[0].ID})
	if v.renew {
		t.Fatal("a known machine shouldn't renew the stream")
	}
	v.machineEvent(flk.Event{Type: "machine.started", App: "another-app", Machine: "ffff"})
	if v.renew {
		t.Fatal("another app's machine shouldn't renew the stream")
	}
	v.machineEvent(flk.Event{Type: "machine.created", App: v.app, Machine: "eb1bb25e189941"}) // a new machine's first boot
	if !v.renew || v.renewDue() {
		t.Fatal("a new machine of the app should renew the stream, after the grace")
	}
	withState(t, m, func(*flk.HostContext) {}) // a reload within the grace: flk may still follow it itself
	if !v.renew || v.gen != gen {
		t.Fatalf("within the grace nothing restarts: renew %v, gen %d (was %d)", v.renew, v.gen, gen)
	}
	clock = clock.Add(logRenewGrace)
	withState(t, m, func(hc *flk.HostContext) { // the reload that has the new machine
		for i := range hc.Apps {
			if hc.Apps[i].Name == v.app {
				hc.Apps[i].Machines = append(hc.Apps[i].Machines, flk.Machine{ID: "eb1bb25e189941", Name: "lucky-tundra-1763", State: "started"})
			}
		}
	})
	if v.renew || v.gen == gen || len(v.machines) != 2 || !strings.Contains(v.note, "new machine") {
		t.Errorf("renew %v, gen %d (was %d), %d machines, note %q", v.renew, v.gen, gen, len(v.machines), v.note)
	}
	// one machine's own view: told that it is gone, and stays
	v.sel = 0
	v.machineEvent(flk.Event{Type: "machine.destroyed", App: v.app, Machine: v.machines[0].ID})
	if !strings.Contains(v.note, "gone") || v.renew {
		t.Errorf("a destroyed machine's view: note %q, renew %v", v.note, v.renew)
	}
}

// flk 0.16.0 follows an app's new machine by itself, under a "==> FILE
// <==" line (as seen live on a test app): the view doesn't restart, and
// the line gets the machine's name once the app's machines are loaded.
// A follow that flk ends because the app is gone is no failure.
func TestLogsFlkFollowsNewMachine(t *testing.T) {
	m := demoModel(t, 160, 48)
	press(m, "l")
	v := m.logs
	if v == nil {
		t.Fatal("no app log view")
	}
	v.sel = -1
	clock := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	v.now = func() time.Time { return clock }
	v.stream = &flk.Stream{}
	gen := v.gen
	v.machineEvent(flk.Event{Type: "machine.created", App: v.app, Machine: "f86e4b46eb2244"})
	v.handleChunk(logChunkMsg{v, v.gen, []flk.Line{{Text: ""},
		{Text: "==> /home/dayne/.local/share/flk/apps/" + v.app + "/machines/f86e4b46eb2244/console.log <=="}, {Text: ""},
		{Text: "--- flk: booting f86e4b46eb2244 (release v2) at 2026-12-22T20:46:28Z ---"}}, false})
	if v.renew || !v.fresh || !strings.Contains(v.note, "flk follows it") {
		t.Fatalf("flk's own line: renew %v fresh %v note %q", v.renew, v.fresh, v.note)
	}
	clock = clock.Add(time.Minute)
	withState(t, m, func(hc *flk.HostContext) {
		for i := range hc.Apps {
			if hc.Apps[i].Name == v.app {
				hc.Apps[i].Machines = []flk.Machine{{ID: "f86e4b46eb2244", Name: "quiet-canyon-4963", State: "started"}}
			}
		}
	})
	var header string
	for _, l := range v.lines {
		if l.kind == logHeader {
			header = l.text
		}
	}
	if v.gen != gen || v.fresh || header != "── quiet-canyon-4963 (f86e4b46eb2244) ──" {
		t.Errorf("no restart, and the name: gen %d (was %d), fresh %v, header %q", v.gen, gen, v.fresh, header)
	}
	// a header of a machine the view knows (several machines at the start) is nothing new
	v.note = ""
	v.handleChunk(logChunkMsg{v, v.gen, []flk.Line{{Text: "==> /s/apps/a/machines/f86e4b46eb2244/console.log <=="}}, false})
	if v.fresh || v.note != "" {
		t.Errorf("a known machine's header: fresh %v note %q", v.fresh, v.note)
	}
}

func TestLogsEndWhenGone(t *testing.T) {
	m := demoModel(t, 160, 48)
	press(m, "l")
	v := m.logs
	v.stream = &flk.Stream{}
	v.handleChunk(logChunkMsg{v, v.gen, []flk.Line{{Text: "Error: app " + v.app + " is gone: nothing left to follow", Stderr: true}}, false})
	v.finish(errors.New("exit status 1"))
	if !v.ended || !v.gone || v.err != nil {
		t.Fatalf("gone is an ending, no failure: ended %v gone %v err %v", v.ended, v.gone, v.err)
	}
	if out := stripANSI(v.render(120, 30)); !strings.Contains(out, "ended: it is gone") || strings.Contains(out, "ended with an error") {
		t.Errorf("%s", out)
	}
}

func stripANSI(s string) string { return ansi.Strip(s) }
