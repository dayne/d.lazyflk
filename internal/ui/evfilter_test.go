package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func shownEvents(m *Model) []flk.Event {
	screen(m)
	var out []flk.Event
	for _, r := range m.tabRows {
		if r.event != nil {
			out = append(out, *r.event)
		}
	}
	return out
}

func TestEventKinds(t *testing.T) {
	for _, c := range []struct {
		kind, typ string
		want      bool
	}{
		{"problems", "deploy.failed", true}, {"problems", "machine.exited", true}, {"problems", "host.problem", true},
		{"problems", "machine.resume_failed", true}, {"problems", "deploy.succeeded", false},
		{"deploys", "deploy.started", true}, {"deploys", "machine.updated", false},
		{"backups", "backup.skipped", true}, {"backups", "volume.restored", true},
		{"machines", "machine.suspended", true}, {"checks", "check.failed", true}, {"checks", "host.recovered", true},
		{"all", "something.new", true}, {"problems", "something.new", false},
	} {
		if got := eventOfKind(c.kind, flk.Event{Type: c.typ}); got != c.want {
			t.Errorf("%s under %s: %v", c.typ, c.kind, got)
		}
	}
}

// t narrows the Events tabs by kind, the cursor stays on its event; b
// reads further back and the stream's events stay in.
func TestEventsKindAndSpan(t *testing.T) {
	m := hostEvents(t)
	all := shownEvents(m)
	if s := screen(m); len(all) == 0 || !strings.Contains(s, "t: all · b: the newest flk sends") || !strings.Contains(s, "t kind") {
		t.Fatalf("%d events:\n%s", len(all), s)
	}
	press(m, "t")
	probs := shownEvents(m)
	if len(probs) == 0 || len(probs) >= len(all) || !strings.Contains(screen(m), "t: problems") {
		t.Fatalf("problems: %d of %d\n%s", len(probs), len(all), screen(m))
	}
	for _, e := range probs {
		if eventLevel(e.Type) == 0 {
			t.Errorf("%s isn't a problem", e.Type)
		}
	}
	// the cursor stays on its event when the kind changes and still shows it
	for m.eventKind() != "all" {
		press(m, "t")
	}
	press(m, "i")
	e := rowOf(t, m, func(e flk.Event) bool { return eventLevel(e.Type) > 0 })
	press(m, "t")
	screen(m)
	if r, ok := m.row(); !ok || r.event == nil || r.event.Raw != e.Raw || m.eventKind() != "problems" {
		t.Errorf("the cursor should stay on %s: %+v, kind %s", e.Type, r.event, m.eventKind())
	}
	for m.eventKind() != "backups" { // its event is hidden there: the cursor is on a shown one
		press(m, "t")
		screen(m)
	}
	if r, ok := m.row(); !ok || !eventOfKind("backups", *r.event) {
		t.Errorf("under backups the cursor is on a backup event: %+v", r.event)
	}
	press(m, "esc")
	for m.eventKind() != "all" {
		press(m, "t")
	}

	// further back: flk's events since then, merged with the stream's, each once
	press(m, "b")
	send(m)
	wide := shownEvents(m)
	if !strings.Contains(screen(m), "b: the last day") || len(wide) <= len(all) {
		t.Fatalf("the last day should add events: %d, were %d\n%s", len(wide), len(all), screen(m))
	}
	seen := map[string]bool{}
	for i, e := range wide {
		if seen[e.Raw] {
			t.Errorf("%s twice", e.Raw)
		}
		seen[e.Raw] = true
		if i > 0 && e.At > wide[i-1].At {
			t.Errorf("not newest first at %d: %s after %s", i, e.At, wide[i-1].At)
		}
	}
	for _, e := range all {
		if !seen[e.Raw] {
			t.Errorf("the stream's %s %s is gone", e.At, e.Type)
		}
	}
	// an app's Events tab keeps both choices
	press(m, "t")
	goTo(m, kindApp)
	for i, n := range tabNames(kindApp) {
		if n == "Events" {
			press(m, string(rune('1'+i)))
		}
	}
	send(m)
	for _, e := range shownEvents(m) {
		if e.App != testApp || eventLevel(e.Type) == 0 {
			t.Errorf("an app's problems only: %s %s", e.App, e.Type)
		}
	}
	if !strings.Contains(screen(m), "t: problems · b: the last day") {
		t.Errorf("the choices hold on the app's tab:\n%s", screen(m))
	}
	// t and b mean nothing elsewhere
	press(m, "1", "t", "b")
	if m.eventKind() != "problems" || m.evSpan != 1 {
		t.Errorf("t and b off the Events tab changed them: %s %d", m.eventKind(), m.evSpan)
	}
}

// c copies what a box shows; y is "yes" and nothing else.
func TestCopyKeys(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.TestApps = ""
	goTo(m, kindMachine)
	press(m, "enter", "r")
	if m.confirm == nil {
		t.Fatalf("no confirm:\n%s", screen(m))
	}
	line := m.confirm.cmd.Line()
	if !strings.Contains(screen(m), "c copy command") {
		t.Errorf("the confirm box doesn't offer the copy:\n%s", screen(m))
	}
	press(m, "c")
	if m.confirm == nil || !strings.Contains(m.note, "copied") || !strings.Contains(m.note, line) || len(m.jobs) != 0 {
		t.Fatalf("c copies the command and leaves the box: confirm %v, note %q, jobs %d", m.confirm != nil, m.note, len(m.jobs))
	}
	press(m, "n")

	// the job view and the command log: c, and y does nothing there
	j := &job{line: "flk -a x status", args: []string{"-a", "x", "status"}, started: m.now()}
	m.jobs, m.shown = append(m.jobs, j), j
	m.note = ""
	press(m, "y")
	if m.note != "" {
		t.Errorf("y in the job view: %q", m.note)
	}
	press(m, "c")
	if !strings.Contains(m.note, "copied") || !strings.Contains(m.note, "flk -a x status") {
		t.Errorf("c in the job view: %q", m.note)
	}
	press(m, "esc", "L")
	m.note = ""
	press(m, "y")
	if m.note != "" {
		t.Errorf("y in the command log: %q", m.note)
	}
	press(m, "c")
	if !strings.Contains(m.note, "flk -a x status") {
		t.Errorf("c in the command log: %q", m.note)
	}
	press(m, "esc")

	// an event whole: the line flk sent
	m = hostEvents(t)
	press(m, "i")
	e := rowOf(t, m, func(e flk.Event) bool { return e.Detail != "" })
	press(m, "enter")
	if !strings.Contains(screen(m), "c copy it") {
		t.Errorf("the event's box doesn't offer the copy:\n%s", screen(m))
	}
	press(m, "c")
	if m.eventBox == nil || !strings.Contains(m.note, "copied") || !strings.Contains(m.note, e.At) {
		t.Errorf("c in an event's box: %q", m.note)
	}
}

// [flk] on_host_stop is said on the Config summary, as flk reports it.
func TestConfigOnHostStop(t *testing.T) {
	raw, err := fixtures.FS.ReadFile("config-flkt-lazyflk-s8.json") // flk 0.13.0: "on_host_stop": "stop"
	if err != nil {
		t.Fatal(err)
	}
	s := ansi.Strip(strings.Join(configLines(string(raw), 200), "\n"))
	if !strings.Contains(s, "host stop stop: when the host goes down its machines stop") {
		t.Errorf("the default isn't said:\n%s", s[:min(len(s), 900)])
	}
	sus := strings.Replace(string(raw), `"on_host_stop": "stop"`, `"on_host_stop": "suspend"`, 1)
	if sus == string(raw) {
		t.Fatal("the fixture has no on_host_stop to change")
	}
	if s := ansi.Strip(strings.Join(configLines(sus, 200), "\n")); !strings.Contains(s, "host stop suspend: when the host goes down their memory goes to disk") {
		t.Errorf("suspend isn't said:\n%s", s[:min(len(s), 900)])
	}
}
