package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func eventLine(at time.Time, app, typ string) flk.Line {
	return flk.Line{Text: fmt.Sprintf(`{"at":%q,"app":%q,"machine":"225d58f615e7e6","type":%q,"release":9}`,
		at.UTC().Format("2006-01-02T15:04:05.000Z"), app, typ)}
}

// History fills the Events tabs without reloading anything; a live event
// reloads the main view and drops the app's cached tab data.
func TestEventsFeed(t *testing.T) {
	m := demoModel(t, 160, 48)
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	send(m, runCmd(m.startEvents())...)
	f := m.ev
	if f == nil || len(f.list) < 60 || !f.alive || f.last == "" {
		t.Fatalf("history: %+v", f)
	}
	if calls := fmt.Sprint(m.opt.Client.Runner.(*flk.Fake).Calls()); !strings.Contains(calls, "[events --all --json --follow -n 200]") {
		t.Errorf("calls %s", calls)
	}
	goTo(m, kindHost)
	press(m, "2")
	s := screen(m)
	if !strings.Contains(s, "flk events --all --json --follow  (live)") || !strings.Contains(strings.Join(m.eventLines("", "", 150), "\n"), "deploy.succeeded") {
		t.Errorf("host events:\n%s", s)
	}

	gen := m.loadGen
	m.cache["flk -a minecraft-flk releases --json"] = &fetched{val: []flk.Release{}, at: now}
	m.cache["flk -a vintagestory-flk releases --json"] = &fetched{val: []flk.Release{}, at: now}
	send(m, eventChunkMsg{gen: f.gen, lines: []flk.Line{eventLine(now, "minecraft-flk", "machine.exited")}})
	if m.loadGen == gen {
		t.Error("a live event reloads")
	}
	if m.cache["flk -a minecraft-flk releases --json"] != nil || m.cache["flk -a vintagestory-flk releases --json"] == nil {
		t.Error("only the event's app is refetched")
	}
	if s := screen(m); !strings.Contains(s, "machine.exited v9  minecraft-flk / mellow-aurora-7882") {
		t.Errorf("newest first, with the machine's name:\n%s", s)
	}

	// while events flow, polling only backs them up
	m.opt.Refresh = 5 * time.Second
	m.loading, m.lastLoad = false, now
	gen = m.loadGen
	send(m, tickMsg{})
	if m.loadGen != gen {
		t.Error("no poll right after a load while events are live")
	}
	now = now.Add(eventBackstop)
	send(m, tickMsg{})
	if m.loadGen == gen {
		t.Error("the backstop reload")
	}
}

// After a reconnect --since repeats the newest time's events; they're
// dropped. A flk without events says so and polling carries on.
func TestEventsReconnect(t *testing.T) {
	m := demoModel(t, 120, 40)
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m.ev = &eventFeed{atLast: map[string]bool{}, gen: 1, alive: true, stream: flk.TextStream(t.Context(), "", true)}
	l := eventLine(now, "minecraft-flk", "backup.succeeded")
	send(m, eventChunkMsg{gen: 1, lines: []flk.Line{l}})
	send(m, eventChunkMsg{gen: 1, lines: []flk.Line{l, eventLine(now, "minecraft-flk", "backup.copied")}})
	if len(m.ev.list) != 2 {
		t.Errorf("%d events: %+v", len(m.ev.list), m.ev.list)
	}
	if args := strings.Join(m.ev.eventArgs(), " "); args != "events --all --json --follow --since "+m.ev.last {
		t.Error(args)
	}

	old := demoModel(t, 120, 40)
	old.ev = &eventFeed{atLast: map[string]bool{}, gen: 1, alive: true,
		stream: flk.EndedStream(errors.New("Error: unknown command 'events' (see: flk help)"))}
	send(old, eventChunkMsg{gen: 1, done: true})
	if old.ev.off == "" || old.eventsLive() {
		t.Errorf("old flk: %+v", old.ev)
	}
	if got := strings.Join(old.eventLines("", "", 100), "\n"); !strings.Contains(got, "this flk has no events") {
		t.Error(got)
	}
}

// Boots: created, started and updated are good news; restarted and
// rolled_back follow a failure.
func TestEventStyle(t *testing.T) {
	for typ, want := range map[string]string{
		"machine.created": styleOK.Render("machine.created"), "machine.updated": styleOK.Render("machine.updated"),
		"machine.started": styleOK.Render("machine.started"), "machine.restarted": styleWarn.Render("machine.restarted"),
		"machine.rolled_back": styleWarn.Render("machine.rolled_back"), "deploy.failed": styleBad.Render("deploy.failed"),
		"machine.paused": "machine.paused",
	} {
		if got := eventStyle(typ); got != want {
			t.Errorf("%s: %q", typ, got)
		}
	}
}

// A failed deploy's event and a release name the build's log file (flk R1).
func TestBuildLogShown(t *testing.T) {
	// a line of `flk events --all --json` at flk 39e07f4 (a test app of flk's own tests)
	const line = `{"at":"2026-11-12T01:43:34.825Z","app":"flkt-hello-05-buildlog-763a","machine":null,"type":"deploy.failed","detail":"build failed; machines unchanged (no machines yet): ERROR: pin is stale","log":"/s/apps/flkt-hello-05-buildlog-763a/builds/v1-failed-20261112T014334825Z.log"}`
	var e flk.Event
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		t.Fatal(err)
	}
	m := demoModel(t, 160, 48)
	if s := ansi.Strip(m.eventLine(e, true)); !strings.Contains(s, "ERROR: pin is stale  build log: /s/apps/flkt-hello-05-buildlog-763a/builds/v1-failed-20261112T014334825Z.log") {
		t.Errorf("event: %s", s)
	}
	a := m.apps[appIndex(m.apps)]
	rels := []flk.Release{
		{Version: a.Release.Version, BuildLog: "/s/builds/cur.log", Image: true},
		{Version: a.Release.Version - 1, BuildLog: "/s/builds/old.log", Image: true},
	}
	s := ansi.Strip(strings.Join(m.releaseLines(a, rels, 100), "\n"))
	if !strings.Contains(s, "build log: /s/builds/cur.log") || strings.Contains(s, "old.log") {
		t.Errorf("releases:\n%s", s)
	}
}

// A host event (flk 0.7.0: host.problem, host.recovered) is about no app:
// it shows on the host's Events tab as the host's, on no app's, and a live
// one asks flk doctor again at once.
func TestHostEvents(t *testing.T) {
	m := demoModel(t, 160, 48)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	send(m, runCmd(m.startEvents())...)
	goTo(m, kindHost)
	press(m, "2")
	if s := ansi.Strip(strings.Join(m.eventLines("", "", 150), "\n")); !strings.Contains(s, "host.problem  host  backup_age: warn: no backup in 3 days") || !strings.Contains(s, "host.recovered  host  boot_service: ") {
		t.Errorf("host events:\n%s", s)
	}
	if s := strings.Join(m.eventLines("minecraft-flk", "", 150), "\n"); strings.Contains(s, "host.") {
		t.Errorf("an app's events have the host's:\n%s", s)
	}

	doctor := m.doctorSource().cmd
	m.cache[doctor] = &fetched{val: flk.Doctor{OK: true}, at: now}
	calls := len(m.opt.Client.Runner.(*flk.Fake).Calls())
	line := flk.Line{Text: fmt.Sprintf(`{"at":%q,"app":null,"machine":null,"type":"host.problem","detail":"disk:/: warn: disk / is 93%% full -> flk images prune"}`,
		now.UTC().Format("2006-01-02T15:04:05.000Z"))}
	send(m, runCmd(m.eventChunk(eventChunkMsg{gen: m.ev.gen, lines: []flk.Line{line}}))...)
	asked := false
	for _, c := range m.opt.Client.Runner.(*flk.Fake).Calls()[calls:] {
		asked = asked || strings.Join(c, " ") == "doctor --json"
	}
	if !asked {
		t.Error("a live host event asks flk doctor again")
	}
	if _, ok := m.cache[doctor].val.(flk.Doctor); !ok {
		t.Error("the doctor report shown stays until the new one is in")
	}
}
