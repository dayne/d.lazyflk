package ui

import (
	"strings"
	"testing"
)

func openTab(m *Model, kind nodeKind, tab string) {
	goTo(m, kind)
	for i, n := range tabNames(kind) {
		if n == tab {
			press(m, string(rune('1'+i)))
		}
	}
	send(m)
	send(m)
}

// rowTo moves the cursor down to the first row ok says yes to.
func rowTo(t *testing.T, m *Model, ok func(tabRow) bool) tabRow {
	t.Helper()
	screen(m)
	for range m.tabRows {
		if r, has := m.row(); has && ok(r) {
			return r
		}
		press(m, "down")
		screen(m)
	}
	t.Fatalf("no such row among %d:\n%s", len(m.tabRows), screen(m))
	return tabRow{}
}

// The cursor on Releases: a release whole, its build log, and a roll
// back that starts from the row, through the menu's own form and confirm.
func TestReleaseRows(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.TestApps = ""
	openTab(m, kindApp, "Releases")
	press(m, "i")
	s := screen(m)
	if r, ok := m.row(); !ok || r.rel == nil || r.rel.Version != 14 || !strings.Contains(s, "› v14") {
		t.Fatalf("the cursor should start on the newest release: %+v\n%s", r, s)
	}
	press(m, "r") // the current release: said, no form
	if m.form != nil || !strings.Contains(m.note, "can't be rolled back to") {
		t.Fatalf("v14 is current: form %v note %q", m.form, m.note)
	}
	rowTo(t, m, func(r tabRow) bool { return r.rel.Version == 12 })
	press(m, "enter")
	s = screen(m)
	if m.relBox == nil || !strings.Contains(s, "release v12") || !strings.Contains(s, "kept: can be rolled back to") || !strings.Contains(s, "builds/v12.log") {
		t.Fatalf("enter should show v12 whole:\n%s", s)
	}
	press(m, "r")
	if m.relBox != nil || m.form == nil || m.form.vals["to"] != "v12" {
		t.Fatalf("r should open the roll back form at v12: %+v note %q", m.form, m.note)
	}
	if !strings.Contains(m.form.title, "roll back") || !strings.Contains(m.form.title, "minecraft-flk") {
		t.Errorf("the form's title: %q", m.form.title)
	}
	press(m, "esc")
	if !m.rowsOn {
		t.Fatalf("leaving the form should leave the cursor on")
	}
	press(m, "l")
	if m.logs == nil || !strings.Contains(screen(m), "$ flk -a minecraft-flk releases log v12") {
		t.Fatalf("l should open v12's build log: note %q\n%s", m.note, screen(m))
	}
	press(m, "q")
	// a pruned release: no log kept, no roll back; both say why
	rowTo(t, m, func(r tabRow) bool { return r.rel.Version == 3 })
	press(m, "l")
	if m.logs != nil || !strings.Contains(m.note, "no build log of v3") {
		t.Errorf("v3 has no build log: note %q", m.note)
	}
	press(m, "r")
	if m.form != nil || !strings.Contains(m.note, "v3 can't be rolled back to") {
		t.Errorf("v3's image is gone: form %v note %q", m.form, m.note)
	}
}

// With --test-apps, a roll back from a row of another app is refused as
// from the menu.
func TestReleaseRowsTestApps(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.TestApps = "flkt-"
	openTab(m, kindApp, "Releases")
	press(m, "i")
	rowTo(t, m, func(r tabRow) bool { return r.rel.Version == 12 })
	press(m, "r")
	if m.form != nil {
		press(m, "enter")
		for i := 0; i < 6 && m.form != nil; i++ {
			press(m, "enter")
		}
	}
	if m.confirm != nil || m.runningJob() != nil {
		t.Fatalf("minecraft-flk isn't a test app: confirm %+v", m.confirm)
	}
	if !strings.Contains(m.note, "test app") {
		t.Errorf("it should say why: %q", m.note)
	}
}

// The cursor on a volume's Backups: the menu's actions, from that backup.
func TestBackupRows(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.TestApps = ""
	openTab(m, kindVolume, "Backups")
	press(m, "i")
	s := screen(m)
	if r, ok := m.row(); !ok || r.bak == nil || !strings.Contains(s, "› "+r.bak.File) {
		t.Fatalf("no cursor on a backup: %+v\n%s", r, s)
	}
	const want = "world-20261211T110005Z.ext4"
	rowTo(t, m, func(r tabRow) bool { return r.bak.File == want })
	for key, label := range map[string]string{"a": "restore as new", "v": "verify", "c": "copy"} {
		press(m, key)
		if m.form == nil || m.form.vals["backup"] != want || !strings.Contains(m.form.title, label) {
			t.Fatalf("%s should open %s at %s: %+v note %q", key, label, want, m.form, m.note)
		}
		press(m, "esc")
	}
	press(m, "t") // its machine runs: the menu's own reason, no form
	if m.form != nil || !strings.Contains(m.note, "stop it first") {
		t.Errorf("restore with the machine running: form %v note %q", m.form, m.note)
	}
	press(m, "f")
	if m.files == nil || m.files.backup != want || m.files.vol != "world" {
		t.Fatalf("f should browse the backup's files: %+v", m.files)
	}
}

// A click on a row puts the cursor there and turns it on; a click on
// the row it is on is enter.
func TestClickRows(t *testing.T) {
	m := demoModel(t, 160, 48)
	openTab(m, kindApp, "Releases")
	screen(m)
	if m.rowsOn {
		t.Fatal("the cursor is on before any click")
	}
	click(t, m, "v12 ", 0)
	screen(m)
	if r, ok := m.row(); !m.rowsOn || !ok || r.rel == nil || r.rel.Version != 12 {
		t.Fatalf("a click on v12 should put the cursor there: on %v, row %+v\n%s", m.rowsOn, r, screen(m))
	}
	click(t, m, "backed up first", 1) // a line under v13: its row
	screen(m)
	if r, _ := m.row(); r.rel == nil || r.rel.Version != 13 {
		t.Fatalf("a click under v13 is on v13: %+v", r)
	}
	click(t, m, "v13 ", 0)
	if m.relBox == nil || m.relBox.Version != 13 {
		t.Fatalf("a click on the cursor's row is enter: %+v", m.relBox)
	}
	// the box is over the rows: a click on one behind it does nothing to them
	press(m, "esc")
	screen(m)
	// Config: the last key's row ends before flk's own output
	openTab(m, kindApp, "Config")
	screen(m)
	n := len(m.tabRows)
	if n == 0 {
		t.Fatal("no rows on Config")
	}
	for _, rl := range m.rowLines {
		if rl.row >= n {
			t.Errorf("a line of row %d of %d", rl.row, n)
		}
	}
	click(t, m, "kill_timeout", 0)
	screen(m)
	if r, _ := m.row(); !m.rowsOn || r.cfg == nil || r.cfg.path != "kill_timeout" {
		t.Errorf("a click on a Config key: on %v, %+v", m.rowsOn, r)
	}
}

func TestSprint9Snapshots(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {160, 48}} {
		m := demoModel(t, sz[0], sz[1])
		openTab(m, kindApp, "Config")
		press(m, "i")
		screen(m)
		press(m, "down")
		snap(t, m, "rows-config")
		press(m, "enter")
		snap(t, m, "config-key-table")
		press(m, "esc", "esc")

		openTab(m, kindApp, "Releases")
		press(m, "i")
		rowTo(t, m, func(r tabRow) bool { return r.rel.Version == 13 })
		snap(t, m, "rows-releases")
		press(m, "enter")
		snap(t, m, "rows-release-whole")
		press(m, "esc", "esc")

		openTab(m, kindVolume, "Backups")
		press(m, "i")
		screen(m)
		press(m, "down")
		snap(t, m, "rows-volume-backups")
		press(m, "esc")

		goTo(m, kindApp)
		press(m, "1", "/")
		typeText(m, "stopped")
		snap(t, m, "filter-typing")
		press(m, "enter")
		snap(t, m, "filter-kept")
	}
}
