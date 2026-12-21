package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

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
