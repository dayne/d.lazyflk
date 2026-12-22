package ui

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func hostStartEvents(t *testing.T) []flk.Event {
	t.Helper()
	raw, err := fixtures.FS.ReadFile("events-host-start.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []flk.Event
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var e flk.Event
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatal(err)
		}
		e.Raw = l
		out = append(out, e)
	}
	return out
}

// The reference host's reboot of 2026-12-11: five machines started cold.
func TestLastHostStart(t *testing.T) {
	m := demoModel(t, 160, 48)
	evs := hostStartEvents(t)
	hs := lastHostStart(evs, m.apps)
	if hs == nil {
		t.Fatal("no host start found")
	}
	if got := strings.Join(hs.cold, " "); got != "enshrouded-flk minecraft-flk mqtt-flk redditp vintagestory-flk" {
		t.Errorf("started cold: %s", got)
	}
	if len(hs.resumed)+len(hs.failed)+len(hs.missing) != 0 || hs.at.Format(time.RFC3339) != "2026-12-11T01:26:53Z" {
		t.Errorf("%+v", hs)
	}

	// one went on from its snapshot, one's snapshot failed and it never came up
	var mine, vint flk.Event
	var rest []flk.Event
	for _, e := range evs {
		switch {
		case e.App == "minecraft-flk" && e.Type == "machine.started":
			mine = e
		case e.App == "vintagestory-flk" && e.Type == "machine.started":
			vint = e
		default:
			rest = append(rest, e)
		}
	}
	mine.Type, mine.From = "machine.resumed", "snapshot"
	vint.Type, vint.At = "machine.resume_failed", "2026-12-11T01:26:40.000Z"
	apps := append([]flk.App(nil), m.apps...)
	for i, a := range apps {
		if a.Name == "vintagestory-flk" {
			a.Machines = append([]flk.Machine(nil), a.Machines...)
			a.Machines[0].State, a.Machines[0].DesiredState = "stopped", "started"
			apps[i] = a
		}
	}
	hs = lastHostStart(append(rest, mine, vint), apps)
	if strings.Join(hs.resumed, " ") != "minecraft-flk" || strings.Join(hs.failed, " ") != "vintagestory-flk" ||
		strings.Join(hs.missing, " ") != "vintagestory-flk" || len(hs.cold) != 3 {
		t.Errorf("resumed %v failed %v missing %v cold %v", hs.resumed, hs.failed, hs.missing, hs.cold)
	}
	// events of apps that are gone (flk's own tests) are no host start
	if hs := lastHostStart(evs, nil); hs != nil {
		t.Errorf("no apps, no start: %+v", hs)
	}
	// a stop for a backup is none either
	if hs := lastHostStart([]flk.Event{{At: "2026-12-11T01:26:53.083Z", App: "mqtt-flk", Machine: "3b94db4908c652", Type: "machine.started", Reason: "backup"}}, m.apps); hs != nil {
		t.Errorf("a backup's start: %+v", hs)
	}
}

// The Health tab says it for a day, then no more.
func TestHostStartOnHealth(t *testing.T) {
	m := demoModel(t, 160, 48)
	send(m, runCmd(m.startEvents())...)
	goTo(m, kindHost)
	press(m, "1")
	send(m)
	if s := screen(m); strings.Contains(s, "Brought up by flk's services") {
		t.Fatalf("nothing of the kind in the demo's last day:\n%s", s)
	}
	src := m.eventsSinceSource(hostStartSpan)
	at := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return at }
	m.cache[src.cmd] = &fetched{val: eventsSince(hostStartEvents(t)), at: at}
	s := screen(m)
	for _, want := range []string{"Brought up by flk's services", "2026-12-11 01:26Z", "a boot of the host, or a restart of flk's units", "started cold", "5  enshrouded-flk, minecraft-flk, mqtt-flk, redditp, vintagestory-flk"} {
		if !strings.Contains(s, want) {
			t.Errorf("the Health tab lacks %q:\n%s", want, s)
		}
	}
	at = at.Add(30 * time.Hour)
	m.cache[src.cmd].at = at
	if s := screen(m); strings.Contains(s, "Brought up by flk's services") {
		t.Errorf("a day later it is gone:\n%s", s)
	}
}

// flk 0.15.0 says which it was: a host.started event before the
// machines' (shaped as `flk help --all` gives it; the reference host has
// had no boot under that flk yet, so there is no captured one).
func TestHostStartSaysBootOrUnits(t *testing.T) {
	m := demoModel(t, 160, 48)
	evs := hostStartEvents(t)
	ev := func(line string) flk.Event {
		var e flk.Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		e.Raw = line
		return e
	}
	stopping := ev(`{"at":"2026-12-11T01:26:05.100Z","app":null,"machine":null,"type":"host.stopping","detail":"the host is shutting down","shutdown":true,"machines":5}`)
	boot := ev(`{"at":"2026-12-11T01:26:40.000Z","app":null,"machine":null,"type":"host.started","detail":"the host booted","boot":true,"booted_at":"2026-12-11T01:26:26Z","machines":5}`)
	hs := lastHostStart(append([]flk.Event{stopping, boot}, evs...), m.apps)
	if hs == nil || hs.boot == nil || !*hs.boot || hs.set == nil || *hs.set != 5 || len(hs.cold) != 5 || len(hs.missing) != 0 ||
		hs.at.Format(time.RFC3339) != "2026-12-11T01:26:40Z" {
		t.Fatalf("a boot: %+v", hs)
	}
	// the units only, and one machine that went down and isn't back
	units := ev(`{"at":"2026-12-11T01:26:40.000Z","app":null,"machine":null,"type":"host.started","detail":"flk's units were restarted","boot":false,"booted_at":"2026-12-01T00:00:00Z","machines":5}`)
	var rest []flk.Event
	for _, e := range evs {
		if !(e.App == "vintagestory-flk" && e.Type == "machine.started") {
			rest = append(rest, e)
		}
	}
	apps := append([]flk.App(nil), m.apps...)
	for i, a := range apps {
		if a.Name == "vintagestory-flk" {
			a.Machines = append([]flk.Machine(nil), a.Machines...)
			a.Machines[0].State, a.Machines[0].DesiredState = "stopped", "started"
			apps[i] = a
		}
	}
	hs = lastHostStart(append(rest, units), apps)
	if hs == nil || hs.boot == nil || *hs.boot || strings.Join(hs.missing, " ") != "vintagestory-flk" || len(hs.cold) != 4 {
		t.Fatalf("the units: %+v", hs)
	}
	// the first start under a flk that has the event: no boot key
	first := ev(`{"at":"2026-12-11T01:26:40.000Z","app":null,"machine":null,"type":"host.started","detail":"flk's units started","booted_at":"2026-12-11T01:26:26Z","machines":5}`)
	if hs = lastHostStart(append(evs, first), m.apps); hs == nil || hs.boot != nil || len(hs.cold) != 5 {
		t.Fatalf("flk couldn't tell: %+v", hs)
	}
	// a start with nothing to bring up is still a start
	if hs = lastHostStart([]flk.Event{boot}, m.apps); hs == nil || hs.boot == nil || len(hs.cold) != 0 {
		t.Fatalf("a boot with no machines: %+v", hs)
	}
	// an old host.started doesn't name a newer start that has none
	old := ev(`{"at":"2026-12-10T01:00:00.000Z","app":null,"machine":null,"type":"host.started","boot":true,"machines":0}`)
	if hs = lastHostStart(append(evs, old), m.apps); hs == nil || hs.boot != nil || len(hs.cold) != 5 {
		t.Fatalf("an older host.started: %+v", hs)
	}

	// on the Health tab
	send(m, runCmd(m.startEvents())...)
	goTo(m, kindHost)
	press(m, "1")
	send(m)
	src := m.eventsSinceSource(hostStartSpan)
	at := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return at }
	for _, c := range []struct {
		e    flk.Event
		want string
	}{{boot, "The host booted  2026-12-11 01:26Z"}, {units, "flk's units were restarted  2026-12-11 01:26Z"}, {first, "Brought up by flk's services"}} {
		m.cache[src.cmd] = &fetched{val: eventsSince(append(append([]flk.Event(nil), evs...), c.e)), at: at}
		if s := screen(m); !strings.Contains(s, c.want) || !strings.Contains(s, "flk set out to start 5 machines") {
			t.Errorf("the Health tab lacks %q:\n%s", c.want, s)
		}
	}
	// under Events, they are with the machines, not the checks
	if !eventOfKind("machines", boot) || !eventOfKind("machines", stopping) || eventOfKind("checks", boot) ||
		!eventOfKind("checks", flk.Event{Type: "host.problem"}) {
		t.Error("host.started and host.stopping belong to the machines kind")
	}
}

// On the Events tabs a boot and a shutdown are lines across the history,
// also in an app's, and a machine's "host" reason says which it was.
func TestHostMarksInEvents(t *testing.T) {
	m := demoModel(t, 160, 48)
	send(m, runCmd(m.startEvents())...)
	ev := func(line string) flk.Event {
		var e flk.Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		e.Raw = line
		return e
	}
	evs := hostStartEvents(t)
	evs = append(evs,
		ev(`{"at":"2026-12-11T01:26:05.100Z","app":null,"machine":null,"type":"host.stopping","detail":"the host is shutting down","shutdown":true,"machines":5}`),
		ev(`{"at":"2026-12-11T01:26:30.000Z","app":null,"machine":null,"type":"host.started","detail":"the host booted","boot":true,"booted_at":"2026-12-11T01:26:26Z","machines":5}`))
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].At < evs[j].At })
	at := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return at }
	m.ev.list = evs

	openTab(m, kindApp, "Events") // minecraft-flk's
	s := screen(m)
	for _, want := range []string{"── the host is going down ──  5 machines to stop", "── the host booted ──  5 machines to start"} {
		if !strings.Contains(s, want) {
			t.Errorf("minecraft-flk's Events lack %q:\n%s", want, s)
		}
	}
	for _, r := range m.tabRows {
		if r.event == nil || (r.event.App != "minecraft-flk" && hostMarkWords(*r.event) == "") {
			t.Errorf("other apps stay out of an app's Events: %+v", r.event)
		}
	}
	// a machine's "host" reason says which it was, on its row and in its box
	var down, up flk.Event
	for _, e := range evs {
		switch {
		case e.App == "mqtt-flk" && e.Type == "machine.stopped" && e.Reason == "host":
			down = e
		case e.App == "mqtt-flk" && e.Type == "machine.started" && e.Reason == "host":
			up = e
		}
	}
	if l := ansi.Strip(m.eventLine(down, true)); !strings.Contains(l, "(the host was going down)") {
		t.Errorf("mqtt-flk's stop: %s", l)
	}
	if l := ansi.Strip(m.eventLine(up, true)); !strings.Contains(l, "(the host booted)") {
		t.Errorf("mqtt-flk's start: %s", l)
	}
	m.eventBox = &up
	if s = screen(m); !strings.Contains(s, "the host booted") || strings.Contains(s, "or flk's services were restarted") {
		t.Errorf("the event's box:\n%s", s)
	}
	m.eventBox = nil

	// without flk's marks (flk before 0.15.0), as before
	m.ev.list = hostStartEvents(t)
	if s = screen(m); strings.Contains(s, "──  5 machines") {
		t.Errorf("an older flk's history has no such lines:\n%s", s)
	}
	if l := ansi.Strip(m.eventLine(up, true)); !strings.Contains(l, "(the host came up, or flk's services were restarted)") {
		t.Errorf("an older flk's start: %s", l)
	}
	// a mark long before doesn't explain a later machine event
	old := ev(`{"at":"2026-12-10T20:00:00.000Z","app":null,"machine":null,"type":"host.started","boot":true,"machines":5}`)
	if got := hostReason(up, hostMarks([]flk.Event{old})); got != "" {
		t.Errorf("hours apart: %q", got)
	}
	if got := hostReason(flk.Event{At: up.At, Type: "machine.started", Reason: "deploy"}, hostMarks(evs)); got != "" {
		t.Errorf("another reason: %q", got)
	}
}
