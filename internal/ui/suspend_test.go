package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

const suspApp, suspMachine = "flkt-lazyflk-s6", "c4d243d79db045"

// withSuspendedApp adds the test app whose machine was suspended when the
// fixtures were captured (fixtures/README.md), with flk's step about it
// as flk context --all words it.
func withSuspendedApp(t *testing.T, m *Model) {
	t.Helper()
	var ac flk.AppContext
	raw, err := fixtures.FS.ReadFile("context-" + suspApp + ".json")
	if err == nil {
		err = json.Unmarshal(raw, &ac)
	}
	if err != nil || ac.App == nil || len(ac.NextSteps) != 1 {
		t.Fatalf("context fixture: %v", err)
	}
	hc := *m.hc
	hc.Apps = append(append([]flk.App(nil), hc.Apps...), *ac.App)
	step := suspApp + ": " + ac.NextSteps[0]
	hc.NextSteps = append(append([]string(nil), hc.NextSteps...), step)
	hc.NextStepsDetail = append(append([]flk.StepDetail(nil), hc.NextStepsDetail...),
		flk.StepDetail{Text: step, App: suspApp, Machine: suspMachine, Kind: "stopped"})
	m.setContext(hc)
	m.now = func() time.Time { return time.Date(2026, 12, 10, 4, 39, 32, 0, time.UTC) } // five minutes after the suspend
}

// A suspended machine (flk 0.11.0) has its own mark, is down on purpose
// (no problem), and its Overview says what start goes on from.
func TestSuspendedMachineShows(t *testing.T) {
	m := demoModel(t, 160, 48)
	withSuspendedApp(t, m)
	for _, it := range m.attnItems() {
		if strings.Contains(it.text, suspApp) {
			t.Errorf("a machine suspended on purpose needs no attention: %q", it.text)
		}
	}
	// its app is down on purpose: with the stopped ones, folded, by its word
	if s := screen(m); !strings.Contains(s, suspApp+"  suspended") || !strings.Contains(s, suspApp+" (suspended)") {
		t.Errorf("tree and summary:\n%s", s)
	}
	goToKey(t, m, "app/"+suspApp)
	press(m, "right")
	goToKey(t, m, "machine/"+suspApp+"/"+suspMachine)
	send(m)
	s := screen(m)
	for _, want := range []string{"◐ sunny-meadow-3041", "state     ◐ suspended", "snapshot  43M on disk (of 128M memory) · suspended 5m ago · s goes on from it", "s resume"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	mc := m.apps[m.nodes[m.cursor].app].Machines[0]
	lost := mc
	lost.Snapshot = &flk.Snapshot{At: mc.Snapshot.At, Bytes: 1 << 20, ApparentBytes: 128 << 20, Why: "flk setup replaced Firecracker"}
	if got := ansi.Strip(strings.Join(m.snapshotLines(lost), "\n")); !strings.Contains(got, "can't be loaded: flk setup replaced Firecracker. Only a cold start is left") ||
		ansi.Strip(machineIcon(lost)) != "◐" || machineIcon(lost) == machineIcon(mc) {
		t.Errorf("a snapshot that can't be loaded: %q", got)
	}
	run := mc
	run.State, run.DesiredState, run.Snapshot, run.ResumedAt = "started", "started", nil, "2026-12-10T04:34:50Z"
	if got := ansi.Strip(strings.Join(m.snapshotLines(run), "\n")); got != "resumed   2026-12-10 04:34Z from a snapshot, without a boot" {
		t.Errorf("resumed: %q", got)
	}
}

// Start on a suspended machine goes on from its snapshot, or boots cold;
// stop says flk resumes it first; a running machine can be suspended.
func TestSuspendAndResumeActions(t *testing.T) {
	m := demoModel(t, 160, 48)
	withSuspendedApp(t, m)
	goToKey(t, m, "app/"+suspApp)
	press(m, "right")
	goToKey(t, m, "machine/"+suspApp+"/"+suspMachine)
	press(m, "s") // the main view's key
	send(m)
	if m.form == nil || len(m.form.act.Fields) != 1 || m.form.act.Fields[0].Choices[0] != "from its snapshot" {
		t.Fatalf("start's form:\n%s", screen(m))
	}
	press(m, "enter")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a "+suspApp+" machine start "+suspMachine || !strings.Contains(m.confirm.cmd.Warn, "goes on from its snapshot") {
		t.Fatalf("resume: %+v", m.confirm)
	}
	press(m, "esc", "s", "right", "enter")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a "+suspApp+" machine start "+suspMachine+" --cold" || !strings.Contains(m.confirm.cmd.Warn, "what was only in its memory is lost") {
		t.Fatalf("cold: %+v", m.confirm)
	}
	press(m, "esc", "enter")
	send(m)
	s := screen(m)
	for _, want := range []string{"z  suspend", "S  stop"} {
		if !strings.Contains(s, want) {
			t.Fatalf("no %q in the menu:\n%s", want, s)
		}
	}
	press(m, "z")
	if m.confirm != nil || len(actionCalls(m)) != 0 {
		t.Error("suspended twice")
	}
	press(m, "S")
	if m.confirm == nil || !strings.Contains(m.confirm.cmd.Warn, "is suspended: flk goes on from its snapshot first, then stops it gracefully") {
		t.Fatalf("stop: %+v\n%s", m.confirm, screen(m))
	}
	press(m, "esc", "esc")

	// its app's deploy says the suspended machine is resumed first
	goToKey(t, m, "app/"+suspApp)
	press(m, "d")
	send(m)
	press(m, "enter")
	if m.confirm == nil || !strings.Contains(m.confirm.cmd.Warn, "1 suspended machine: flk goes on from the snapshot first") {
		t.Errorf("deploy: %+v", m.confirm)
	}
	press(m, "esc")
	// flk setup refuses while a machine is suspended
	goTo(m, kindHost)
	press(m, "enter")
	send(m)
	press(m, "f")
	if m.confirm != nil || !strings.Contains(m.note+screen(m), "is suspended: flk setup refuses") {
		t.Errorf("fix setup with a suspended machine: note %q", m.note)
	}
	press(m, "esc")

	// a running machine: z suspends it
	goTo(m, kindMachine)
	press(m, "enter")
	send(m)
	press(m, "z")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a minecraft-flk machine suspend 225d58f615e7e6" || !strings.Contains(m.confirm.cmd.Warn, "its memory (up to 11264MB) written to disk") {
		t.Fatalf("suspend: %+v\n%s", m.confirm, screen(m))
	}
}

// flk's mark between the history and live (follow.live, flk 0.10.0) is no
// event; a suspend and a resume are.
func TestEventsSkipFollowMark(t *testing.T) {
	m := demoModel(t, 160, 48)
	send(m, runCmd(m.startEvents())...)
	types := map[string]int{}
	for _, e := range m.ev.list {
		types[e.Type]++
	}
	if types["follow.live"] != 0 || types["machine.suspended"] != 1 || types["machine.resumed"] != 1 {
		t.Errorf("events: %v", types)
	}
	if eventStyle("machine.resumed") != styleOK.Render("machine.resumed") {
		t.Error("a resume is good news")
	}
}

// Why a backup stays (kept_as, flk 0.10.0), the keep-by-day fields of
// back up, and snapshots in what flk uses.
func TestKeptAsAndSnapshotDisk(t *testing.T) {
	bs := fixtureJSON[[]flk.Backup](t, "backups-kept-as.json")
	s := ansi.Strip(strings.Join(backupLines(flk.Volume{ID: bs[0].VolumeID, Name: "data"}, bs), "\n"))
	if !strings.Contains(s, "kept as last, daily") || !strings.Contains(s, "kept as last\n") || !strings.Contains(s, "mode suspended") {
		t.Errorf("backups:\n%s", s)
	}
	bs[1].KeptAs = []string{}
	if s = ansi.Strip(strings.Join(backupLines(flk.Volume{ID: bs[0].VolumeID, Name: "data"}, bs), "\n")); !strings.Contains(s, "not kept: it goes at the next backup") {
		t.Errorf("a backup nothing holds:\n%s", s)
	}

	m := demoModel(t, 160, 48)
	goTo(m, kindVolume)
	press(m, "enter")
	send(m)
	press(m, "b")
	if m.form == nil || m.form.act.Fields[0].Label != "keep by day" {
		t.Fatalf("back up's form:\n%s", screen(m))
	}
	typeText(m, "7")
	press(m, "enter")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a minecraft-flk volumes backup world --keep-daily 7" {
		t.Fatalf("back up: %+v", m.confirm)
	}

	du := fixtureJSON[flk.DiskUse](t, "disk-suspended.json")
	s = ansi.Strip(strings.Join(m.diskUseLines(du, 120), "\n"))
	if !strings.Contains(s, "snapshot") || !strings.Contains(s, "43") {
		t.Errorf("disk with a snapshot:\n%s", s)
	}
	if s = ansi.Strip(strings.Join(m.diskUseLines(fixtureJSON[flk.DiskUse](t, "disk.json"), 120), "\n")); strings.Contains(s, "snapshot") {
		t.Errorf("no snapshots, no column:\n%s", s)
	}
}

// A menu longer than the screen shows the part around the selection, with
// what's above and below counted, and its footer stays on screen.
func TestLongMenuScrolls(t *testing.T) {
	m := demoModel(t, 80, 24)
	goTo(m, kindMachine)
	press(m, "enter")
	send(m)
	acts, _ := m.menuActions()
	if len(acts) < 18 {
		t.Skipf("the day's menu has %d actions: it fits", len(acts))
	}
	s := screen(m)
	if !strings.Contains(s, "s  start") || !strings.Contains(s, "more (their keys work too)") || !strings.Contains(s, "esc close") || strings.Contains(s, "↑ ") {
		t.Fatalf("at the top:\n%s", s)
	}
	for range acts {
		press(m, "down")
	}
	press(m, "up") // down past the end wraps or stops: end on the last one either way
	m.menu.cursor = len(acts) - 1
	s = screen(m)
	last := acts[len(acts)-1]
	if !strings.Contains(s, last.Key+"  "+last.Label) || !strings.Contains(s, "more\n") && !strings.Contains(s, "↑ ") || strings.Contains(s, "s  start") || !strings.Contains(s, "esc close") {
		t.Errorf("at the end:\n%s", s)
	}
	if n := strings.Count(s, "\n"); n > 24 {
		t.Errorf("%d lines on a 24-line screen", n)
	}
}
