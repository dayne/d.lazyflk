package ui

import (
	"strings"
	"testing"

	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
)

// Sprint 16: the file browser writes (flk files cp in, mkdir, rm) on
// the live volume of a stopped machine.

// goToVolume selects the first volume that is (or isn't) in use.
func goToVolume(t *testing.T, m *Model, inUse bool) {
	t.Helper()
	for i, n := range m.nodes {
		if n.kind != kindApp {
			continue
		}
		a := m.apps[n.app]
		if len(a.Volumes) == 0 || (actions.VolumeInUse(a, a.Volumes[0]) != "") != inUse {
			continue
		}
		m.cursor = i
		if n.folded {
			m.fold(false)
		}
		for j, v := range m.nodes {
			if v.kind == kindVolume && v.app == n.app {
				m.cursor = j
				return
			}
		}
	}
	t.Fatalf("no volume with inUse=%v in the fixtures", inUse)
}

func line(m *Model) string {
	if m.confirm != nil {
		return m.confirm.cmd.Line()
	}
	if m.form != nil {
		return m.form.act.Command(m.form.vals).Line()
	}
	return ""
}

func TestFilesWrite(t *testing.T) {
	m := demoModel(t, 120, 40)
	goToVolume(t, m, false)
	n := m.nodes[m.cursor]
	a := m.apps[n.app]
	app, vol := a.Name, a.Volumes[n.volume].Name
	press(m, "enter", "f")
	if m.files == nil {
		t.Fatalf("not open:\n%s", screen(m))
	}
	s := screen(m)
	for _, want := range []string{"p copy in", "n new dir", "d delete"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, "in use by") {
		t.Errorf("a stopped machine's volume is not in use:\n%s", s)
	}
	snap(t, m, "files-write")

	// d: the entry under the cursor, a directory, by typing its name
	press(m, "down", "d") // logs
	s = screen(m)
	if m.confirm == nil || line(m) != "flk -a "+app+" files rm "+vol+":/logs --recursive" ||
		!strings.Contains(s, "everything in it") || !strings.Contains(s, "logs") {
		t.Fatalf("delete a directory: %q\n%s", line(m), s)
	}
	press(m, "y") // y is not its name
	if len(actionCalls(m)) != 0 {
		t.Fatal("a delete runs only once its name is typed")
	}
	press(m, "esc")
	if m.files == nil || m.confirm != nil {
		t.Fatalf("esc goes back to the listing:\n%s", screen(m))
	}

	// a file: no --recursive
	for i, e := range mustEntries(t, m) {
		if e.Name == "server.properties" {
			m.files.cursor = i
		}
	}
	press(m, "d")
	if line(m) != "flk -a "+app+" files rm "+vol+":/server.properties" {
		t.Errorf("delete a file: %q", line(m))
	}
	press(m, "esc")

	// n: a name, in the listed directory
	press(m, "n")
	if m.form == nil {
		t.Fatalf("new directory:\n%s", screen(m))
	}
	typeText(m, "a/b")
	press(m, "enter", "enter")
	if m.confirm != nil || !strings.Contains(screen(m), "no /") {
		t.Errorf("a name with / is refused:\n%s", screen(m))
	}
	press(m, "esc")
	press(m, "n")
	typeText(m, "mods")
	if line(m) != "flk -a "+app+" files mkdir "+vol+":/mods" {
		t.Errorf("mkdir: %q", line(m))
	}
	press(m, "esc")

	// p: into the directory listed, with an owner
	m.files.cursor = 1
	press(m, "enter") // into logs
	if m.files.dir != "/logs" {
		t.Fatalf("into logs: %q", m.files.dir)
	}
	press(m, "p")
	typeText(m, "/tmp/ops.json")
	press(m, "tab")
	typeText(m, "1000:1000")
	if line(m) != "flk -a "+app+" files cp /tmp/ops.json "+vol+":/logs --owner 1000:1000" {
		t.Errorf("copy in: %q\n%s", line(m), screen(m))
	}
	press(m, "esc")
}

func mustEntries(t *testing.T, m *Model) []flk.FileEntry {
	t.Helper()
	es, why := m.entries()
	if es == nil {
		t.Fatalf("no listing: %s", why)
	}
	return es
}

// Where nothing is written: a running machine's volume, a backup,
// --read-only, a real app under --test-apps.
func TestFilesWriteRefused(t *testing.T) {
	m := demoModel(t, 120, 40)
	goToVolume(t, m, true)
	press(m, "enter", "f", "p")
	if m.form != nil || !strings.Contains(screen(m), "is using it: stop it first") {
		t.Errorf("in use:\n%s", screen(m))
	}
	press(m, "b") // a backup
	if m.files.backup == "" {
		t.Fatal("no backup to read in the fixtures")
	}
	if s := screen(m); strings.Contains(s, "p copy in") {
		t.Errorf("a backup shows no write keys:\n%s", s)
	}
	for _, k := range []string{"p", "n", "d"} {
		press(m, k)
		if m.form != nil || m.confirm != nil || !strings.Contains(screen(m), "a backup is only read") {
			t.Errorf("%s on a backup:\n%s", k, screen(m))
		}
	}

	m = demoModel(t, 120, 40)
	m.opt.ReadOnly = true
	goToVolume(t, m, false)
	press(m, "enter", "f")
	if s := screen(m); m.files == nil || strings.Contains(s, "p copy in") {
		t.Fatalf("read-only shows no write keys:\n%s", s)
	}
	press(m, "d")
	if m.confirm != nil || !strings.Contains(screen(m), "read-only") {
		t.Errorf("read-only:\n%s", screen(m))
	}

	m = demoModel(t, 120, 40)
	m.opt.TestApps = "flkt-"
	goToVolume(t, m, false)
	press(m, "enter", "f", "n")
	if m.form != nil || m.confirm != nil || !strings.Contains(screen(m), "flkt-") {
		t.Errorf("a real app under --test-apps:\n%s", screen(m))
	}
}
