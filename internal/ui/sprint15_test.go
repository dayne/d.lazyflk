package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func statusMachine(t *testing.T, name string) flk.Machine {
	t.Helper()
	raw, err := fixtures.FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var st flk.Status
	if err := json.Unmarshal(raw, &st); err != nil || len(st.Machines) == 0 {
		t.Fatalf("%s: %v", name, err)
	}
	return st.Machines[0]
}

// A check that restarts its machine (flk 0.22.0), from a test app whose
// check was made to fail: the policy under the check, how often it
// acted, and that flk gave up. A memory check (0.25.0) reads as any other.
func TestCheckThatRestarts(t *testing.T) {
	m := demoModel(t, 160, 48)
	s := ansi.Strip(strings.Join(m.checkLines(statusMachine(t, "status-flkt-lazyflk-s15-restarted.json")), "\n"))
	if !strings.Contains(s, "restarts the machine after 1 failed run in a row · restarted it once") {
		t.Errorf("after one restart:\n%s", s)
	}
	s = ansi.Strip(strings.Join(m.checkLines(statusMachine(t, "status-flkt-lazyflk-s15-gave-up.json")), "\n"))
	if !strings.Contains(s, "✘ alive  failing") || !strings.Contains(s, "gave up after 3 restarts: left as it is until the check passes") {
		t.Errorf("gave up:\n%s", s)
	}
	if !strings.Contains(s, "✔ mem    passing") || !strings.Contains(s, "· memory · every 1m") || strings.Count(s, "restart") != 1 {
		t.Errorf("the memory check, which only reports:\n%s", s)
	}
	if checkActs(flk.CheckResult{}) != "" {
		t.Error("a check without on_failure has no second line")
	}
	no := false
	if s := ansi.Strip(checkActs(flk.CheckResult{OnFailure: "restart", Failures: 3, FailedRuns: 2, OK: &no})); s != "restarts the machine after 3 failed runs in a row · 2 failed so far" {
		t.Errorf("on its way: %q", s)
	}
}

// The real events of those restarts: a stop says the check did it, the
// start leaves that to flk's own words, both check events are problems.
func TestCheckRestartRealEvents(t *testing.T) {
	raw, err := fixtures.FS.ReadFile("events-check-restart.txt")
	if err != nil {
		t.Fatal(err)
	}
	var stops, starts, restarts, gaveUp int
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var e flk.Event
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatal(err)
		}
		switch {
		case e.Type == "machine.stopped" && e.Reason == "check":
			stops++
			if reasonWords(e) != "its check kept failing: flk restarts it" {
				t.Errorf("stop: %q", reasonWords(e))
			}
		case e.Type == "machine.started" && e.Reason == "check":
			starts++
			if reasonWords(e) != "" || !strings.Contains(e.Detail, "kept failing") {
				t.Errorf("start: %q, detail %q", reasonWords(e), e.Detail)
			}
		case e.Type == "check.restart":
			restarts++
		case e.Type == "check.gave_up":
			gaveUp++
			if !eventOfKind("problems", e) || !eventOfKind("checks", e) {
				t.Error("check.gave_up is a problem among the checks")
			}
		}
	}
	if stops != 3 || starts != 3 || restarts != 3 || gaveUp != 1 {
		t.Errorf("3 restarts and a give-up: %d stops, %d starts, %d check.restart, %d check.gave_up", stops, starts, restarts, gaveUp)
	}
}

// A machine that keeps falling over (restart_loop, flk 0.25.0) says so
// on its Overview.
func TestRestartLoopOnOverview(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindMachine)
	if strings.Contains(screen(m), "keeps falling over") {
		t.Fatal("no loop in the fixtures")
	}
	n := m.nodes[m.cursor]
	m.apps[n.app].Machines[n.machine].RestartLoop = &flk.RestartLoop{At: "2026-12-24T04:00:00Z", Restarts: 3, WindowSecs: 3600}
	if s := screen(m); !strings.Contains(s, "keeps falling over: brought back 3 times within 1h") {
		t.Errorf("the loop:\n%s", s)
	}
}

// Safe to reboot? can wait (stop-all --check --wait-hooks, flk 0.21.0),
// still only looking; test notify runs the admin's command, so it is no
// look, and needs a notify command.
func TestWaitAndTestNotify(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.ReadOnly = true
	goTo(m, kindHost)
	press(m, "enter")
	if s := screen(m); strings.Contains(s, "test notify") {
		t.Errorf("test notify isn't on a read-only menu:\n%s", s)
	}
	press(m, "R")
	if m.form == nil {
		t.Fatalf("no form: %q", m.note)
	}
	m.form.vals["how"] = "wait until nothing objects"
	m.form.vals["for"] = "soon"
	for i := 0; i < 4 && m.confirm == nil && m.form != nil; i++ {
		press(m, "enter")
	}
	if m.confirm != nil {
		t.Fatal("a time that isn't one is refused")
	}
	m.form.vals["for"] = "90s"
	for i := 0; i < 4 && m.confirm == nil && m.form != nil; i++ {
		press(m, "enter")
	}
	if m.confirm == nil || !strings.Contains(screen(m), "$ flk stop-all --check --wait-hooks 90s --json") {
		t.Fatalf("waiting asks first: note %q\n%s", m.note, screen(m))
	}
	press(m, "y")
	if j := m.shown; j == nil || j.shape == "" || m.note != "" {
		t.Errorf("it runs read-only: %+v note %q", j, m.note)
	}

	m = demoModel(t, 160, 48)
	goTo(m, kindHost)
	press(m, "enter")
	if s := screen(m); !strings.Contains(s, "N  test notify") || !strings.Contains(s, "no notify command yet") {
		t.Errorf("test notify without a command:\n%s", s)
	}
}
