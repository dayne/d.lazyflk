package ui

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
)

const checkApp, checkMachine = "flkt-lazyflk-s1", "9f9dbafde59289"

// withCheckApp adds the test app the fixtures were captured from (see
// fixtures/README.md) to the demo host: one machine, four checks, the
// exec check "well" failing, and flk's next step about it, worded as
// `flk context --all` does (with the app's name first).
func withCheckApp(t *testing.T, m *Model) {
	t.Helper()
	var ac flk.AppContext
	raw, err := fixtures.FS.ReadFile("context-" + checkApp + ".json")
	if err == nil {
		err = json.Unmarshal(raw, &ac)
	}
	if err != nil || ac.App == nil || len(ac.NextSteps) != 1 {
		t.Fatalf("context fixture: %v", err)
	}
	hc := *m.hc
	hc.Apps = append(append([]flk.App(nil), hc.Apps...), *ac.App)
	step := checkApp + ": " + ac.NextSteps[0]
	hc.NextSteps = append(append([]string(nil), hc.NextSteps...), step)
	hc.NextStepsDetail = append(append([]flk.StepDetail(nil), hc.NextStepsDetail...),
		flk.StepDetail{Text: step, App: checkApp, Machine: checkMachine, Kind: "problem"})
	m.setContext(hc)
	// a minute after the capture
	m.now = func() time.Time { return time.Date(2026, 12, 6, 5, 3, 6, 0, time.UTC) }
}

func b(v bool) *bool          { return &v }
func secs(v float64) *float64 { return &v }

// The tree marks a machine a check fails on with the check's name, and
// one flk keeps checking and finds well with a tick. A check only deploys
// run says nothing about now: no mark.
func TestCheckMark(t *testing.T) {
	run := flk.Machine{State: "started", DesiredState: "started"}
	with := func(mc flk.Machine, cs map[string]flk.CheckResult) flk.Machine { mc.Checks = cs; return mc }
	for _, c := range []struct {
		name string
		mc   flk.Machine
		want string
	}{
		{"an older flk", run, ""},
		{"no checks", with(run, map[string]flk.CheckResult{}), ""},
		{"deploy-only, passed then", with(run, map[string]flk.CheckResult{"port": {OK: b(true)}}), ""},
		{"not run since the boot", with(run, map[string]flk.CheckResult{"up": {Interval: secs(60)}}), ""},
		{"watched and well", with(run, map[string]flk.CheckResult{"up": {Interval: secs(60), OK: b(true)}, "port": {}}), " ✔"},
		{"one failing", with(run, map[string]flk.CheckResult{"up": {Interval: secs(60), OK: b(true)}, "well": {Interval: secs(300), OK: b(false)}}), " ✘ well"},
		{"a deploy-only one failing by hand", with(run, map[string]flk.CheckResult{"once": {OK: b(false)}}), " ✘ once"},
		{"two failing", with(run, map[string]flk.CheckResult{"b": {OK: b(false)}, "a": {OK: b(false)}, "c": {OK: b(true)}}), " ✘ a +1"},
		{"stopped", with(flk.Machine{State: "stopped", DesiredState: "stopped"}, map[string]flk.CheckResult{"up": {Interval: secs(60), OK: b(true)}}), ""},
	} {
		if got := ansi.Strip(checkMark(c.mc)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A failing check shows where the admin looks: on the machine's line,
// the app's, in Needs attention (once), and in full on the Overview.
func TestFailingCheckShows(t *testing.T) {
	m := demoModel(t, 160, 48)
	withCheckApp(t, m)
	if m.apps[0].Name != checkApp {
		t.Fatalf("an app with a failing check sorts first: %s", m.apps[0].Name)
	}
	s := screen(m)
	for _, want := range []string{"▾ " + checkApp + "  1/1 ● !", "● lively-spruce-4507 ✘ well",
		"! " + checkApp + ": machine " + checkMachine + " [lively-spruce-4507]: check well has been failing"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	if n := strings.Count(s, "check well has been failing"); n != 1 {
		t.Errorf("the failing check is in Needs attention %d times", n)
	}
	// minecraft-flk's checks are deploy-only and not run since its boot
	if strings.Contains(s, "mellow-aurora-7882 ✔") || strings.Contains(s, "mellow-aurora-7882 ✘") {
		t.Errorf("a machine nothing is known about has a mark:\n%s", s)
	}

	goToKey(t, m, "machine/"+checkApp+"/"+checkMachine)
	s = screen(m)
	for _, want := range []string{
		"checks    ✔ once  passed 1m ago · log · at deploys and check now (C)",
		"✔ room  passing for 1m · disk · every 5m, last 1m ago",
		"✔ up    passing for 1m · log · every 1m, last 1m ago",
		"✘ well  failing for 1m: exit 1 · exec · every 5m, last 1m ago",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	goToKey(t, m, "app/"+checkApp)
	if s := screen(m); !strings.Contains(s, "● started 172.30.0.18 ✘ well") {
		t.Errorf("the app's Overview names it too:\n%s", s)
	}

	// the fix is to look again: a read, so it runs without asking
	var fix *actions.Action
	for _, it := range m.attnItems() {
		if strings.Contains(it.text, "check well") {
			fix = it.fix
		}
	}
	if fix == nil || fix.Label != "check again: flk -a "+checkApp+" check" || !fix.Read || fix.Confirm != actions.NoConfirm {
		t.Fatalf("fix: %+v", fix)
	}
	if c := fix.Command(nil); !c.Read || c.Exits[2] == "" || strings.Join(c.Args, " ") != "-a "+checkApp+" check" {
		t.Errorf("fix command: %+v", c)
	}
}

// Check now only looks, so --test-apps lets it run on a real app; flk
// check's exit status 2 means a check is failing, not that it broke.
func TestCheckNow(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.TestApps = "flkt-"
	two := exec.Command("sh", "-c", "exit 2").Run()
	fake(m).Fail = func(args []string) error {
		if strings.Contains(strings.Join(args, " "), " check") {
			return &flk.Error{Args: args, Err: two}
		}
		return nil
	}
	goTo(m, kindMachine)
	press(m, "enter")
	if s := screen(m); !strings.Contains(s, "C  check now") || strings.Contains(s, "check now      --test-apps") {
		t.Fatalf("machine menu:\n%s", s)
	}
	press(m, "S") // an action: not on a real app
	if m.confirm != nil || !strings.Contains(m.note, "isn't a test app") {
		t.Fatalf("stop on a real app under --test-apps: %q", m.note)
	}
	press(m, "C")
	if got := strings.Join(lastCall(m), " "); got != "-a minecraft-flk check -i 225d58f615e7e6" {
		t.Fatalf("ran %q (note %q)", got, m.note)
	}
	if m.shown == nil || m.confirm != nil {
		t.Fatal("check now runs at once, in the job view")
	}
	if st := ansi.Strip(m.shown.status(m.now())); !strings.HasPrefix(st, "! a check is failing (done in ") || ansi.Strip(m.shown.icon()) != "!" {
		t.Errorf("exit 2: %q", st)
	}
	press(m, "esc")

	goTo(m, kindApp)
	press(m, "enter", "C")
	if got := strings.Join(lastCall(m), " "); got != "-a minecraft-flk check" {
		t.Errorf("app: ran %q (note %q)", got, m.note)
	}
	press(m, "esc")
	goTo(m, kindHost)
	press(m, "enter", "C")
	if got := strings.Join(lastCall(m), " "); got != "check --host" {
		t.Errorf("host: ran %q (note %q)", got, m.note)
	}
	// any other failure is still a failure
	j := &job{err: exec.Command("sh", "-c", "exit 1").Run(), exits: actions.CheckExits, started: m.now(), ended: m.now()}
	if st := ansi.Strip(j.status(m.now())); !strings.HasPrefix(st, "✘ failed (exit 1)") {
		t.Errorf("exit 1: %q", st)
	}
}

// Health leads with the host's memory; machines set to use more than the
// host has is a warning.
func TestHostMemory(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindHost)
	send(m)
	if s := screen(m); !strings.Contains(s, "memory    9.4G available of 30.6G · machines are set to use 23.2G") {
		t.Errorf("health:\n%s", s)
	}
	if got := ansi.Strip(memoryLine(&flk.HostMemory{TotalMB: 8192, AvailableMB: 1024, MachinesMB: 12288, RunningMB: 4096})); got != "1.0G available of 8.0G · machines are set to use 12.0G (the running ones 4.0G): more than the host has" {
		t.Error(got)
	}
	if memoryLine(nil) != "" {
		t.Error("an older flk has no memory line")
	}
}

func TestSpan(t *testing.T) {
	for d, want := range map[time.Duration]string{2 * time.Second: "2s", 90 * time.Second: "1m", 3 * time.Hour: "3h",
		3*time.Hour + 2*time.Minute: "3h 2m", 50 * time.Hour: "2d 2h", -time.Second: "0s"} {
		if got := span(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}
