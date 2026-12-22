package ui

import (
	"strings"
	"testing"
)

// The host menu's dry runs (prune images, free space: "look first") run
// under --test-apps and --read-only; the same action's removal is
// refused where it would run.
func TestLookFirstRunsEverywhere(t *testing.T) {
	for _, mode := range []string{"test-apps", "read-only"} {
		m := demoModel(t, 160, 48)
		if mode == "test-apps" {
			m.opt.TestApps = "flkt-"
		} else {
			m.opt.ReadOnly = true
		}
		goTo(m, kindHost)
		press(m, "enter")
		s := screen(m)
		if !strings.Contains(s, "P  prune images") || strings.Contains(s, "P  prune images     --test-apps") {
			t.Fatalf("%s: prune images is on the menu, not greyed:\n%s", mode, s)
		}
		if mode == "test-apps" && !strings.Contains(s, "S  stop all         --test-apps flkt-") {
			t.Errorf("%s: stop all stays greyed:\n%s", mode, s)
		}
		if mode == "read-only" && strings.Contains(s, "stop all") {
			t.Errorf("%s: stop all isn't on a read-only menu:\n%s", mode, s)
		}
		press(m, "P") // the form: look first is the default
		for i := 0; i < 4 && m.confirm == nil && m.form != nil; i++ {
			press(m, "enter")
		}
		if m.confirm == nil || !strings.Contains(screen(m), "$ flk apps prune --dry-run") {
			t.Fatalf("%s: look first asks to run the dry run: note %q\n%s", mode, m.note, screen(m))
		}
		press(m, "esc")

		// the removal: refused, with why
		press(m, "enter", "P")
		if m.form == nil {
			t.Fatalf("%s: no form", mode)
		}
		m.form.vals["how"] = "remove the images"
		for i := 0; i < 4 && m.confirm == nil && m.form != nil; i++ {
			press(m, "enter")
		}
		if m.confirm != nil || m.runningJob() != nil || !(strings.Contains(m.note, "--test-apps") || strings.Contains(m.note, "read-only")) {
			t.Errorf("%s: the removal is refused: confirm %v note %q", mode, m.confirm, m.note)
		}
	}
}

// Under --read-only a footer names only what works there.
func TestReadOnlyFootersNameWhatRuns(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.ReadOnly = true
	openTab(m, kindApp, "Releases")
	press(m, "i")
	s := screen(m)
	if strings.Contains(s, "roll back to it") || !strings.Contains(s, "enter the release whole · l its build log · esc back") {
		t.Errorf("read-only Releases:\n%s", s)
	}
	press(m, "esc")
	if s = screen(m); strings.Contains(s, "(enter, r)") {
		t.Errorf("read-only Releases, no cursor:\n%s", s)
	}
	m.opt.ReadOnly = false
	press(m, "i")
	if s = screen(m); !strings.Contains(s, "r roll back to it") {
		t.Errorf("without --read-only the key is named:\n%s", s)
	}
	pairs := []string{"↑↓", "move", "t", "restore", "f", "files"}
	if got := strings.Join(m.runnable(pairs, "t"), " "); got != strings.Join(pairs, " ") {
		t.Errorf("not read-only: %s", got)
	}
	m.opt.ReadOnly = true
	if got := strings.Join(m.runnable(pairs, "t"), " "); got != "↑↓ move f files" {
		t.Errorf("read-only: %s", got)
	}
}
