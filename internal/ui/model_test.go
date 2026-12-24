package ui

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
	"github.com/dayne/d.lazyflk/internal/host"
	"github.com/dayne/d.lazyflk/internal/providers"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden")

func fixtureDisk(_ context.Context, paths []string) ([]host.Disk, error) {
	out, err := fs.ReadFile(fixtures.FS, "df.txt")
	if err != nil {
		return nil, err
	}
	// df.txt has a row for each path capture.sh asked about, in order:
	// flk's mount_dirs, then the backup dir and the copies' dir
	lines := strings.SplitAfter(string(out), "\n")
	if len(lines) > len(paths)+1 {
		lines = lines[:len(paths)+1]
	}
	return host.ParseDF(strings.Join(lines, ""), paths)
}

// runCmd runs a command and everything it batches, returning the messages.
// Commands still blocked after a moment (a followed log waiting for more
// output) are abandoned.
func runCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		if b, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			for _, c := range b {
				out = append(out, runCmd(c)...)
			}
			return out
		}
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	case <-time.After(100 * time.Millisecond):
		return nil
	}
}

// send delivers msgs, then the results of every command they trigger,
// until the model settles.
func send(m *Model, msgs ...tea.Msg) {
	for len(msgs) > 0 {
		msg := msgs[0]
		msgs = msgs[1:]
		_, cmd := m.Update(msg)
		msgs = append(msgs, runCmd(cmd)...)
	}
}

func press(m *Model, keys ...string) {
	for _, k := range keys {
		send(m, key(k))
	}
}

func newDemo(fsys fs.FS) *Model {
	m := newDemoPeers(fsys)
	fake(m).NoPeers = true // one host; the peers' tests use newDemoPeers
	return m
}

func newDemoPeers(fsys fs.FS) *Model {
	m := New(Options{Client: flk.New(flk.NewFake(fsys)), Disk: fixtureDisk, Demo: true,
		Host:       (&providers.Fake{FS: fsys, Files: providers.DemoFiles}).For,
		AppActions: providers.DemoAppActions(fsys),
		Providers:  []providers.Provider{providers.Storage{}, providers.Podman{Now: demoNow}, providers.Services{}}})
	m.now = captureNow(fsys)
	return m
}

// captureNow is the model's clock for the tests: a minute after the
// newest check result in the fixtures' context, so "passing for 34m" and
// the like are the same on any day, and still right after a recapture.
func captureNow(fsys fs.FS) func() time.Time {
	var hc flk.HostContext
	raw, _ := fs.ReadFile(fsys, "context-all.json")
	json.Unmarshal(raw, &hc)
	newest := time.Date(2026, 10, 13, 7, 0, 0, 0, time.UTC)
	for _, a := range hc.Apps {
		for _, mc := range a.Machines {
			for _, c := range mc.Checks {
				if at, err := time.Parse(time.RFC3339, c.At); err == nil && at.After(newest) {
					newest = at
				}
			}
		}
	}
	return func() time.Time { return newest.Add(time.Minute) }
}

// demoNow is when the fixtures were captured, for anything showing ages.
func demoNow() time.Time { return time.Date(2026, 10, 13, 7, 0, 0, 0, time.UTC) }

// demoModel is the --demo model after its first load, sized w x h.
func demoModel(t *testing.T, w, h int) *Model {
	t.Helper()
	m := newDemo(fixtures.FS)
	send(m, tea.WindowSizeMsg{Width: w, Height: h})
	send(m, runCmd(m.Init())...) // no refresh: Init is just the load
	goTo(m, kindApp)             // the test app, wherever it sorts
	send(m)                      // let sync load what it shows
	return m
}

func key(s string) tea.KeyPressMsg {
	codes := map[string]tea.Key{
		"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
		"tab": {Code: tea.KeyTab}, "shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
		"pgdown": {Code: tea.KeyPgDown}, "pgup": {Code: tea.KeyPgUp},
		"esc": {Code: tea.KeyEscape}, "enter": {Code: tea.KeyEnter}, "backspace": {Code: tea.KeyBackspace},
		"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
	}
	if k, ok := codes[s]; ok {
		return tea.KeyPressMsg(k)
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

// golden compares a rendered screen (styles stripped) with testdata/NAME.golden.
func golden(t *testing.T, name, screen string) {
	t.Helper()
	got := ansi.Strip(screen) + "\n"
	path := filepath.Join("testdata", name+".golden")
	if *update {
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(path, []byte(got), 0o644)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/ui -update)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from %s:\n%s", name, path, got)
	}
}

// Every line is exactly as wide as the terminal, and there are as many as it is tall.
func checkSize(t *testing.T, screen string, w, h int) {
	t.Helper()
	lines := strings.Split(screen, "\n")
	if len(lines) != h {
		t.Errorf("%d lines, want %d", len(lines), h)
	}
	for i, l := range lines {
		if n := ansi.StringWidth(l); n != w {
			t.Errorf("line %d is %d wide, want %d: %q", i, n, w, ansi.Strip(l))
		}
	}
}

// snap checks the screen's size and compares it with its golden file.
func snap(t *testing.T, m *Model, name string) {
	t.Helper()
	s := m.Render()
	checkSize(t, s, m.width, m.height)
	golden(t, fmt.Sprintf("%s-%dx%d", name, m.width, m.height), s)
}

// Every tab of every kind of selection, at both reference sizes.
func TestTabSnapshots(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {160, 48}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m := demoModel(t, sz[0], sz[1])
			kinds := map[string]nodeKind{"app": kindApp, "machine": kindMachine, "volume": kindVolume, "ports": kindPorts, "host": kindHost}
			for _, sel := range []string{"app", "machine", "volume", "ports", "host"} {
				goTo(m, kinds[sel])
				names := tabNames(m.nodes[m.cursor].kind)
				for i, tab := range names {
					press(m, fmt.Sprint(i+1))
					snap(t, m, "tab-"+sel+"-"+strings.ToLower(tab))
				}
				press(m, "1", "down")
			}
		})
	}
}

func TestLogsSnapshots(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {160, 48}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			m := demoModel(t, sz[0], sz[1])
			press(m, "down", "l") // the machine
			snap(t, m, "logs-follow")
			press(m, "/", "R", "C", "O", "N", "enter")
			snap(t, m, "logs-search")
			press(m, "?")
			snap(t, m, "help-logs")
			press(m, "x", "esc")
			press(m, "?")
			snap(t, m, "help-main")
		})
	}
}

func TestNavigation(t *testing.T) {
	m := demoModel(t, 80, 24)
	sel := func() string { return m.nodes[m.cursor].key(m.apps) }
	first, last := m.apps[0], m.apps[len(m.apps)-1]
	if sel() != "app/"+testApp {
		t.Fatalf("demoModel starts on %s", sel())
	}
	for range 50 {
		press(m, "up")
	}
	if sel() != "app/"+first.Name {
		t.Errorf("the top is %s", sel())
	}
	press(m, "up")
	if sel() != "app/"+first.Name {
		t.Errorf("up from the top moved to %s", sel())
	}
	for i := 0; sel() != "host"; i++ {
		if i > 40 {
			t.Fatalf("never reached host; on %s", sel())
		}
		press(m, "j")
	}
	for range 50 {
		press(m, "j")
	}
	if sel() != "section/Services" {
		t.Errorf("bottom is %s (the last section, folded)", sel())
	}
	foldedApps := func() (n int) {
		for _, nd := range m.nodes {
			if nd.kind == kindApp && nd.folded {
				n++
			}
		}
		return n
	}
	goTo(m, kindHost)
	press(m, "k")
	if sel() != "app/"+last.Name || !m.nodes[m.cursor].folded {
		t.Errorf("above host is %s (the last app, folded: to fit 24 rows, or stopped)", sel())
	}
	before := foldedApps()
	press(m, "right", "down") // opening it (another healthy app folds if that's needed to fit)
	if sel() != "machine/"+last.Name+"/"+last.Machines[0].ID || foldedApps() < before-1 {
		t.Errorf("expanded: on %s, %d folded (was %d)\n%s", sel(), foldedApps(), before, screen(m))
	}
	press(m, "left") // collapse from a child selects the app; the other one fits again
	if sel() != "app/"+last.Name || !m.nodes[m.cursor].folded || foldedApps() != before {
		t.Errorf("collapsed: on %s\n%s", sel(), screen(m))
	}
	press(m, "right", "down")
	if sel() != "machine/"+last.Name+"/"+last.Machines[0].ID {
		t.Errorf("expanded: on %s", sel())
	}
	// a refresh keeps the selection
	hc, _ := m.opt.Client.HostContext(context.Background())
	send(m, contextMsg{gen: m.loadGen, hc: hc})
	if sel() != "machine/"+last.Name+"/"+last.Machines[0].ID {
		t.Errorf("after refresh: on %s", sel())
	}
	if _, cmd := m.Update(key("q")); cmd == nil {
		t.Error("q should quit")
	}
}

// Healthy sections fold to a summary line; enter or → opens one, ← on an
// item folds it back onto its heading.
func TestSections(t *testing.T) {
	m := demoModel(t, 160, 48)
	sel := func() string { return m.nodes[m.cursor].key(m.apps) }
	s := screen(m)
	for _, want := range []string{"▸ Storage  fullest ", "▸ Podman  ", " images", "▸ Services  " + m.sectionSummary(2)} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q\n%s", want, s)
		}
	}
	if strings.Contains(s, "/data/minecraft ") {
		t.Error("a healthy section's items should be folded")
	}
	goToKey(t, m, "section/Storage")
	if title, _ := m.detail(m.nodes[m.cursor]); title != "Storage" || !strings.Contains(screen(m), "/data/minecraft ") {
		t.Errorf("section detail %q\n%s", title, screen(m))
	}
	press(m, "enter")
	if !strings.Contains(screen(m), "▾ Storage") || m.menu != nil {
		t.Errorf("enter should open the section\n%s", screen(m))
	}
	press(m, "down", "left")
	if sel() != "section/Storage" || !m.nodes[m.cursor].folded {
		t.Errorf("left from an item: on %s", sel())
	}
	// the admin's choice holds across refreshes while the health is the same
	press(m, "right")
	hc, _ := m.opt.Client.HostContext(context.Background())
	send(m, contextMsg{gen: m.loadGen, hc: hc})
	if !strings.Contains(screen(m), "▾ Storage") {
		t.Error("an opened section should stay open")
	}
}

// A fold made while healthy gives way when something goes wrong, and
// the other way round.
func TestFoldChoice(t *testing.T) {
	m := demoModel(t, 80, 24)
	m.folds["section/X"] = foldChoice{folded: true, healthy: true}
	if !m.isFolded("section/X", true, false) {
		t.Error("the admin's fold holds while healthy")
	}
	if m.isFolded("section/X", false, false) {
		t.Error("a problem should open it")
	}
	if _, ok := m.folds["section/X"]; ok {
		t.Error("the stale choice should be dropped")
	}
	m.folds["app/Y"] = foldChoice{folded: false, healthy: false}
	if !m.isFolded("app/Y", true, true) {
		t.Error("opened while broken, healthy again: back to auto")
	}
}

func TestTabs(t *testing.T) {
	m := demoModel(t, 80, 24)
	tab := func() string { return m.tabName(m.nodes[m.cursor]) }
	press(m, "tab", "tab", "tab")
	if tab() != "Ports" {
		t.Errorf("tab tab tab: %s", tab())
	}
	press(m, "shift+tab")
	if tab() != "Events" {
		t.Errorf("shift+tab: %s", tab())
	}
	press(m, "shift+tab", "shift+tab", "shift+tab")
	if tab() != "Config" {
		t.Errorf("wraps around: %s", tab())
	}
	press(m, "9") // no 9th tab: stays
	if tab() != "Config" {
		t.Errorf("9: %s", tab())
	}
	// each kind of selection remembers its own tab
	goTo(m, kindMachine)
	if tab() != "Overview" {
		t.Errorf("machine: %s", tab())
	}
	press(m, "3")
	goTo(m, kindApp)
	if tab() != "Config" {
		t.Errorf("back on the app: %s", tab())
	}
	// long tabs scroll, and the scroll resets with the selection
	press(m, "pgdown")
	if m.detailTop == 0 || !strings.Contains(ansi.Strip(m.Render()), "above (pgup)") {
		t.Errorf("pgdown: top %d", m.detailTop)
	}
	press(m, "down", "up")
	if m.detailTop != 0 {
		t.Errorf("scroll kept after moving: %d", m.detailTop)
	}
}

// Tab data loads once, then again only when stale.
func TestTabFetchCaching(t *testing.T) {
	fake := oneHost()
	m := New(Options{Client: flk.New(fake)})
	now := time.Date(2026, 10, 12, 8, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	send(m, runCmd(m.Init())...)
	goTo(m, kindApp)
	count := func() int {
		n := 0
		for _, c := range fake.Calls() {
			if strings.Join(c, " ") == "-a minecraft-flk releases --json" {
				n++
			}
		}
		return n
	}
	press(m, "6", "down", "up", "down", "up")
	if count() != 1 {
		t.Errorf("releases fetched %d times", count())
	}
	now = now.Add(time.Minute)
	press(m, "down", "up")
	if count() != 2 {
		t.Errorf("stale releases fetched %d times in all", count())
	}
	a := m.apps[appIndex(m.apps)]
	if s := ansi.Strip(m.Render()); !strings.Contains(s, fmt.Sprintf("v%-3d ", a.Release.Version)) || !strings.Contains(s, "  current") ||
		!strings.Contains(s, "     on "+a.Machines[0].Name) {
		t.Errorf("releases tab:\n%s", ansi.Strip(m.Render()))
	}
}

// A failing flk shows its error in place of the data, then alongside stale data.
func TestFlkErrors(t *testing.T) {
	m := newDemo(os.DirFS(t.TempDir()))
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	send(m, runCmd(m.Init())...)
	s := ansi.Strip(m.Render())
	checkSize(t, m.Render(), 80, 24)
	for _, want := range []string{"flk error", "flk failed", "$ flk context --all --json", "Error: demo mode has no captured"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}

	m = demoModel(t, 80, 24)
	send(m, contextMsg{gen: m.loadGen, err: fmt.Errorf("Error: timed out\nsecond line")})
	s = ansi.Strip(m.Render())
	if !strings.Contains(s, "✘ refresh failed: Error: timed out") || !strings.Contains(s, "mellow-aurora-7882") {
		t.Errorf("stale data with error:\n%s", s)
	}

	// a tab whose command fails shows flk's error under the command
	m.cache["flk -a minecraft-flk releases --json"] = &fetched{err: fmt.Errorf("Error: app is locked"), at: m.now()}
	press(m, "6")
	s = ansi.Strip(m.Render())
	if !strings.Contains(s, "$ flk -a minecraft-flk releases --json") || !strings.Contains(s, "Error: app is locked") {
		t.Errorf("tab error:\n%s", s)
	}
}

func TestTooSmall(t *testing.T) {
	m := demoModel(t, 79, 24)
	if got := m.Render(); got != "lazyflk needs a 80x24 terminal (this one is 79x24)" {
		t.Errorf("got %q", got)
	}
}

func TestRestartText(t *testing.T) {
	for _, c := range []struct {
		r    flk.Restart
		n    *flk.Restarts
		want string
	}{
		{flk.Restart{Policy: "on-failure", Retries: 1}, nil, "on-failure · 1 retry"},
		{flk.Restart{Policy: "never"}, nil, "never"},
		{flk.Restart{Policy: "always", Retries: 10}, &flk.Restarts{Count: 2, LastAt: "2026-10-12T07:00:00Z"},
			"always · 10 retries · restarted 2× (last 2026-10-12 07:00Z)"},
		{flk.Restart{Policy: "on-failure", Retries: 3}, &flk.Restarts{Count: 3, GaveUpAt: "2026-10-12T07:01:00Z"},
			"on-failure · 3 retries · gave up 2026-10-12 07:01Z after 3 restarts"},
	} {
		if got := ansi.Strip(restartText(c.r, c.n)); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

// A host with problems: the broken app sorts first and is flagged, and
// next_steps fill the attention panel, wrapped and capped.
func TestProblemsFirst(t *testing.T) {
	hc := flk.HostContext{
		Flk:  flk.FlkInfo{StateDir: "/s"},
		Host: flk.Host{OK: true, LanIP: "10.0.0.1", BootService: true},
		Apps: []flk.App{
			{Name: "alpha", Registered: true, Machines: []flk.Machine{{ID: "a1", State: "started", DesiredState: "started"}}},
			{Name: "zeta", Registered: true, Machines: []flk.Machine{{ID: "z1", Name: "z-one", State: "stopped", DesiredState: "started"}},
				Volumes: []flk.Volume{{ID: "v1", Name: "data", SizeGB: 1, Path: "/s/apps/zeta/volumes/data.ext4"}}},
		},
		NextSteps: []string{
			"zeta: machine z1 [z-one] is stopped; start it: flk machine start z1 (and this step is long enough to need a second line here)",
			"b", "c", "d", "e"},
	}
	m := New(Options{Client: flk.New(oneHost())})
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	send(m, contextMsg{gen: m.loadGen, hc: hc})
	if m.apps[0].Name != "zeta" {
		t.Errorf("order: %s first", m.apps[appIndex(m.apps)].Name)
	}
	s := ansi.Strip(m.Render())
	checkSize(t, m.Render(), 80, 24)
	for _, want := range []string{"▾ zeta  0/1 ○ !", "! z-one", "▢ data 1GB  ", "! zeta: machine z1 [z-one] is stopped",
		"   this step is long enough to need a second line here)", "! b", "… 3 more: flk context --all",
		"machine z1 ! stopped, should be started", "! machine z1 should be running but is stopped"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "(external)") {
		t.Errorf("volume under the state dir isn't external:\n%s", s)
	}
}

// Apps stopped on purpose aren't problems: they sort last, fold, and are
// one line of Needs attention however many there are.
func TestStoppedOnPurpose(t *testing.T) {
	stopped := func(app, id string) flk.App {
		return flk.App{Name: app, Registered: true,
			Machines: []flk.Machine{{ID: id, Name: id + "-name", State: "stopped", DesiredState: "stopped"}},
			Volumes:  []flk.Volume{{ID: "v" + id, Name: "data", SizeGB: 1}}}
	}
	step := func(app, id string) string {
		return app + ": machine " + id + " [" + id + "-name] is stopped; start it: flk machine start " + id
	}
	gaveUp := stopped("crashy", "c1")
	gaveUp.Machines[0].Restarts = &flk.Restarts{Count: 3, GaveUpAt: "2026-11-01T00:00:00Z"}
	hc := flk.HostContext{
		Flk:  flk.FlkInfo{StateDir: "/s"},
		Host: flk.Host{OK: true, LanIP: "10.0.0.1", BootService: true},
		Apps: []flk.App{
			stopped("aaa", "a1"), stopped("bbb", "b1"), gaveUp,
			{Name: "mixed", Registered: true, Machines: []flk.Machine{
				{ID: "m1", State: "started", DesiredState: "started"},
				{ID: "m2", State: "stopped", DesiredState: "stopped"}}},
			{Name: "zeta", Registered: true, Machines: []flk.Machine{{ID: "z1", State: "started", DesiredState: "started"}}},
		},
		NextSteps: []string{step("aaa", "a1"), step("bbb", "b1"), step("mixed", "m2"),
			"crashy: machine c1 [c1-name] kept failing; its restart policy gave up after 3 restarts: flk logs -i c1 --no-tail"},
	}
	m := New(Options{Client: flk.New(oneHost())})
	send(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	send(m, contextMsg{gen: m.loadGen, hc: hc})
	var order []string
	for _, a := range m.apps {
		order = append(order, a.Name)
	}
	if got := strings.Join(order, " "); got != "crashy mixed zeta aaa bbb" {
		t.Errorf("order: %s", got)
	}
	if items := m.attnItems(); len(items) != 1 || !strings.Contains(items[0].text, "kept failing") {
		t.Errorf("attention items: %+v", items)
	}
	s := ansi.Strip(m.Render())
	checkSize(t, m.Render(), 100, 30)
	for _, want := range []string{"▸ aaa  stopped", "▸ bbb  stopped", "▾ crashy  0/1 ○ !", "▾ mixed  1/2 ○  ",
		"! crashy: machine c1", "○ 2 apps stopped: aaa, bbb · 1 machine stopped in a running app"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "a1-name") || strings.Contains(s, "is stopped; start it") {
		t.Errorf("a stopped app should be folded and quiet:\n%s", s)
	}

	// Opened by hand it stays open; with nothing wrong the panel is one line.
	goTo(m, kindApp)
	for m.apps[m.nodes[m.cursor].app].Name != "aaa" {
		press(m, "down")
	}
	press(m, "right")
	hc.NextSteps = hc.NextSteps[:3]
	hc.Apps = append([]flk.App(nil), hc.Apps[:2]...)
	hc.Apps = append(hc.Apps, flk.App{Name: "zeta", Registered: true,
		Machines: []flk.Machine{{ID: "z1", State: "started", DesiredState: "started"}}})
	hc.NextSteps = hc.NextSteps[:2]
	send(m, contextMsg{gen: m.loadGen, hc: hc})
	s = ansi.Strip(m.Render())
	for _, want := range []string{"▾ aaa  stopped", "○ a1-name", "▸ bbb  stopped",
		"✔ nothing needs attention · 2 apps stopped: aaa, bbb"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}

	// Started again, it's an app like the others: open, in name order.
	hc.Apps[1].Machines[0].State, hc.Apps[1].Machines[0].DesiredState = "started", "started"
	hc.NextSteps = hc.NextSteps[:1]
	send(m, contextMsg{gen: m.loadGen, hc: hc})
	s = ansi.Strip(m.Render())
	for _, want := range []string{"▾ bbb  1/1 ●", "✔ nothing needs attention · 1 app stopped: aaa"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
}

func TestDiskWarnings(t *testing.T) {
	m := demoModel(t, 80, 24)
	if w := m.diskWarnings(); len(w) != 0 {
		t.Errorf("fixture disks are under 85%%: %v", w)
	}
	src := m.diskSource()
	m.cache[src.cmd].val = []host.Disk{{Target: "/", Percent: 96, AvailKB: 4 << 20, Paths: []string{"/home/dayne/.local/share/flk"}}}
	s := ansi.Strip(m.Render())
	if !strings.Contains(s, "! disk / is 96% full (4.0G free); it holds /home/dayne/.local/share/flk") {
		t.Errorf("no disk warning:\n%s", s)
	}
}

func TestTabBar(t *testing.T) {
	names := tabNames(kindApp)
	for _, c := range []struct {
		active, w int
		want      string
	}{
		{0, 80, " Overview  Logs  Events  Ports  Volumes  Releases  Secrets  Config "},
		{0, 30, " Overview  Logs  Events ›"},
		{7, 30, "‹ Releases  Secrets  Config "},
		{4, 30, "‹ Ports  Volumes  Releases ›"},
	} {
		if got := ansi.Strip(tabBar(names, c.active, c.w)); got != c.want {
			t.Errorf("active %d, w %d: %q, want %q", c.active, c.w, got, c.want)
		}
	}
}

// A failed release says why; kept and pruned ones say whether they can be
// rolled back to (flk 1d428f4).
func TestReleaseLines(t *testing.T) {
	m := newDemo(fixtures.FS)
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	send(m, runCmd(m.Init())...)
	a := m.apps[appIndex(m.apps)]
	rels := []flk.Release{
		{Version: 1, Source: "Dockerfile"},
		{Version: 2, Source: "Dockerfile", Image: true},
		{Version: 3, Source: "Dockerfile", Image: true, Status: "failed", Failure: "check port: nothing answered on :25565 within 300s"},
		{Version: a.Release.Version, Source: "rollback to v2", RollbackOf: 2, Image: true, Current: true},
	}
	s := ansi.Strip(strings.Join(m.releaseLines(a, rels, 60), "\n"))
	for _, want := range []string{"rollback to v2  current", "v3", "failed\n     check port: nothing answered on :25565 within",
		"Dockerfile  kept", "Dockerfile  pruned", "can be rolled back to (enter, r)"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
}

// The Config tab leads with flk's warnings and the deploy health checks.
func TestConfigLines(t *testing.T) {
	raw, _ := fixtures.FS.ReadFile("config-minecraft-flk.json")
	s := ansi.Strip(strings.Join(configLines(string(raw), 80), "\n"))
	// which log line the app waits for is the app's business, and changes
	if !regexp.MustCompile(`^checks    ready: log line ".+" within 300s\n          port: tcp :25565 within 300s[^\n]*\n(          [^\n]+\n)*(deploy    [^\n]+\n)*internal  off: \[flk\] internal_hosts = true for APP.internal names\n(host stop [^\n]+\n)?\n\{`).MatchString(s) {
		t.Errorf("fixture:\n%s", s)
	}
	s = ansi.Strip(strings.Join(configLines(`{"warnings": ["unknown key kill_timout; flk ignores it (did you mean kill_timeout?)"], "machine_config": {}}`, 80), "\n"))
	if !strings.HasPrefix(s, "! unknown key kill_timout") || !strings.Contains(s, "checks    none: deploy waits up to 30s") {
		t.Errorf("warnings:\n%s", s)
	}
	if s := strings.Join(configLines("not json", 80), "\n"); s != "not json" {
		t.Errorf("plain: %q", s)
	}
	if hugePages("") != "" || !strings.Contains(hugePages("2M"), "2M huge pages") {
		t.Error("huge pages")
	}
}

// Opening the app's menu loads its releases, so roll back can offer them.
func TestMenuLoadsReleases(t *testing.T) {
	fake := oneHost()
	m := New(Options{Client: flk.New(fake)})
	send(m, tea.WindowSizeMsg{Width: 160, Height: 48})
	send(m, runCmd(m.Init())...)
	goTo(m, kindApp)
	press(m, "enter")
	if m.releases(m.apps[appIndex(m.apps)].Name) == nil {
		t.Fatal("releases not loaded")
	}
	press(m, "r")
	if s := ansi.Strip(m.Render()); !strings.Contains(s, "roll back") || !regexp.MustCompile(`\bv[0-9]+\b`).MatchString(s) {
		t.Errorf("roll back form:\n%s", s)
	}
}

// Narrow panes wrap long lines instead of cutting them off: under a
// field's value, or past the line's own indent.
func TestSoftWrap(t *testing.T) {
	got := softWrap([]string{
		field("address", "10.47.11.3 (advertised; host.toml address)"),
		"  2026-10-13 11:14Z · 20G used · " + styleOK.Render("checked clean") + " (journal replayed)",
		"short",
	}, 30)
	want := []string{
		"address   10.47.11.3",
		"          (advertised;",
		"          host.toml address)",
		"  2026-10-13 11:14Z · 20G used",
		"    · checked clean (journal",
		"    replayed)",
		"short",
	}
	var plain []string
	for _, l := range got {
		plain = append(plain, ansi.Strip(l))
		if ansi.StringWidth(l) > 30 {
			t.Errorf("too wide: %q", ansi.Strip(l))
		}
	}
	if strings.Join(plain, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(plain, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(strings.Join(got, ""), styleOK.Render("checked clean")) {
		t.Error("styles are kept")
	}
}

// Key hints drop whole entries to fit, and keep help and esc.
func TestFitPairs(t *testing.T) {
	pairs := []string{"↑↓", "move", "tab", "tabs", ":", "commands", "esc", "back", "?", "help"}
	got := ansi.Strip(keyHints(fitPairs(pairs, 30)...))
	if ansi.StringWidth(got) > 30 || !strings.Contains(got, "? help") || !strings.Contains(got, "esc back") || strings.Contains(got, "…") {
		t.Errorf("%q", got)
	}
	if len(fitPairs(pairs, 200)) != len(pairs) {
		t.Error("everything fits")
	}
}

// At 80 columns the header keeps the essentials.
func TestNarrowHeader(t *testing.T) {
	m := newDemo(fixtures.FS)
	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	send(m, runCmd(m.Init())...)
	if top := ansi.Strip(strings.SplitN(m.Render(), "\n", 2)[0]); !strings.Contains(top, "host ready · 10.47.11.3 · boot ok") || strings.Contains(top, "…") {
		t.Errorf("%q", top)
	}
	send(m, tea.WindowSizeMsg{Width: 160, Height: 48})
	if top := ansi.Strip(strings.SplitN(m.Render(), "\n", 2)[0]); !strings.Contains(top, "address 10.47.11.3 (LAN "+m.hc.Host.LanIP+") · boot service ok") {
		t.Errorf("%q", top)
	}
}

// Paths are cut at the width, not at their hyphens.
func TestSoftWrapPath(t *testing.T) {
	got := softWrap([]string{"  /home/dayne/.local/share/flk/apps/flkt-mcshadow-25-14ea/volumes/vol_1.ext4"}, 40)
	if len(got) != 2 || ansi.Strip(got[0]) != "  /home/dayne/.local/share/flk/apps/flkt" || ansi.Strip(got[1]) != "    -mcshadow-25-14ea/volumes/vol_1.ext4" {
		t.Errorf("%q", got)
	}
}

// A backup's verify result and copies show under it (flk 4ff9e9b, a04fcc6).
func TestBackupVerifyAndCopies(t *testing.T) {
	var bs []flk.Backup
	raw, _ := fixtures.FS.ReadFile("backups-verified.json")
	if err := json.Unmarshal(raw, &bs); err != nil || len(bs) != 1 || len(bs[0].Copies) != 1 {
		t.Fatalf("%v %+v", err, bs)
	}
	v := flk.Volume{ID: bs[0].VolumeID, Name: bs[0].Volume}
	s := ansi.Strip(strings.Join(backupLines(v, bs), "\n"))
	if !strings.Contains(s, "verified clean "+when(bs[0].VerifiedAt)) || !strings.Contains(s, "copied to "+bs[0].Copies[0].To) {
		t.Errorf("%s", s)
	}
	bs[0].Verify, bs[0].VerifyDetail = "hook_failed", "level.dat missing"
	bs[0].Copies = append(bs[0].Copies, flk.BackupCopy{To: "nas:/backups", OK: false, Error: "ssh: connection refused"})
	s = ansi.Strip(strings.Join(backupLines(v, bs), "\n"))
	if !strings.Contains(s, "verify hook failed") || !strings.Contains(s, ": level.dat missing") ||
		!strings.Contains(s, "copy to nas:/backups failed") || !strings.Contains(s, "ssh: connection refused") {
		t.Errorf("%s", s)
	}
}

// Commands shown before running are never cut: long words break.
// A copy pruned at its destination isn't shown as a copy that's there.
func TestPrunedCopies(t *testing.T) {
	raw, _ := fixtures.FS.ReadFile("backups-pruned.json")
	var bs []flk.Backup
	if err := json.Unmarshal(raw, &bs); err != nil || len(bs) < 4 {
		t.Fatalf("%d backups, %v", len(bs), err)
	}
	newest, oldest := bs[0], bs[len(bs)-1]
	if len(newest.Copies) != 1 || newest.Copies[0].PrunedAt != "" || len(oldest.Copies) != 1 || oldest.Copies[0].PrunedAt == "" {
		t.Fatalf("copies: %+v, %+v", newest.Copies, oldest.Copies)
	}
	if s := ansi.Strip(copyText(newest.Copies[0])); !strings.HasPrefix(s, "copied to "+newest.Copies[0].To) {
		t.Errorf("there: %q", s)
	}
	s := ansi.Strip(copyText(oldest.Copies[0]))
	if strings.Contains(s, "copied") || !strings.Contains(s, "no copy at "+oldest.Copies[0].To+" any more: pruned there "+when(oldest.Copies[0].PrunedAt)) {
		t.Errorf("pruned: %q", s)
	}
}

func TestWrapLongWord(t *testing.T) {
	path := "/tmp/" + strings.Repeat("abcdefghij", 5)
	got := wrap("flk volumes copy --dest "+path+" done", 20)
	for _, l := range got {
		if ansi.StringWidth(l) > 20 {
			t.Errorf("too wide: %q", l)
		}
	}
	if !strings.Contains(strings.Join(got, ""), path) {
		t.Errorf("path lost: %q", got)
	}
}

// An indented wrap stays within its width, so a long path in a command
// is never cut.
func TestWrapIndentFits(t *testing.T) {
	path := "/tmp/" + strings.Repeat("abcdefghij", 8)
	got := wrapIndent("$ flk volumes move data --dir "+path, 40)
	joined := ""
	for i, l := range got {
		if ansi.StringWidth(l) > 40 {
			t.Errorf("too wide: %q", l)
		}
		if i > 0 {
			l = strings.TrimPrefix(l, "  ")
		}
		joined += l
	}
	if !strings.Contains(joined, path) {
		t.Errorf("path lost: %q", got)
	}
}

// flk says which steps are only a stopped machine (next_steps_detail, flk
// 40ae7f4); its wording is the fallback for an older flk, not the rule.
func TestStepKinds(t *testing.T) {
	app := flk.App{Name: "aaa", Machines: []flk.Machine{{ID: "a1", State: "stopped", DesiredState: "stopped"}}}
	hc := flk.HostContext{Apps: []flk.App{app}, NextSteps: []string{
		"aaa: machine a1 [x] is parked (new wording); start it: flk machine start a1",
		"aaa: machine a1 [x] is stopped; start it: flk machine start a1",
		"optional: something",
	}}
	if got := attentionSteps(hc); len(got) != 2 || got[1] != "optional: something" {
		t.Errorf("by wording: %v", got)
	}
	hc.NextStepsDetail = []flk.StepDetail{
		{Text: hc.NextSteps[0], App: "aaa", Machine: "a1", Kind: "stopped"},
		{Text: hc.NextSteps[1], App: "aaa", Machine: "a1", Kind: "problem"}, // flk's kind wins over the wording
		{Text: hc.NextSteps[2], Kind: "optional"},
	}
	if got := attentionSteps(hc); len(got) != 2 || got[0] != hc.NextSteps[1] {
		t.Errorf("by kind: %v", got)
	}

	// the fixtures' flk has the field: every stopped step is out of the panel
	m := demoModel(t, 160, 48)
	raw, _ := m.opt.Client.HostContext(context.Background())
	stopped := 0
	for _, d := range raw.NextStepsDetail {
		if d.Kind == "stopped" {
			stopped++
		}
	}
	if len(raw.NextStepsDetail) != len(raw.NextSteps) || len(m.hc.NextSteps) != len(raw.NextSteps)-stopped {
		t.Errorf("%d steps, %d detailed, %d stopped, %d shown", len(raw.NextSteps), len(raw.NextStepsDetail), stopped, len(m.hc.NextSteps))
	}
}

// flk 8947c87: what flk saw in an image shows on the release that has it
// and leads the Config tab, each with its fix.
func TestImageWarnings(t *testing.T) {
	var rels []flk.Release
	raw, _ := fixtures.FS.ReadFile("releases-warnings.json")
	if err := json.Unmarshal(raw, &rels); err != nil || len(rels) != 1 || len(rels[0].Warnings) != 1 || rels[0].Warnings[0].Code != "no-cmd" {
		t.Fatalf("%v %+v", err, rels)
	}
	m := demoModel(t, 160, 48)
	a := flk.App{Name: "x", Release: &flk.Release{Version: rels[0].Version}}
	s := ansi.Strip(strings.Join(m.releaseLines(a, rels, 100), "\n"))
	for _, want := range []string{"⚠ no CMD or ENTRYPOINT: the machine runs /bin/sh", "fix: add CMD to the Dockerfile", "build log: "} {
		if !strings.Contains(s, want) {
			t.Errorf("releases: missing %q in\n%s", want, s)
		}
	}
	a.Release.Version = 2 // an older release only says it has some
	s = ansi.Strip(strings.Join(m.releaseLines(a, rels, 100), "\n"))
	if !strings.Contains(s, "1 image warning") || strings.Contains(s, "fix:") {
		t.Errorf("older release:\n%s", s)
	}

	cfg, _ := fixtures.FS.ReadFile("config-warnings.json")
	lines := configLines(string(cfg), 60)
	if got := ansi.Strip(lines[0]); got != "⚠ no CMD or ENTRYPOINT: the machine runs /bin/sh" {
		t.Errorf("config leads with %q", got)
	}
	if got := ansi.Strip(lines[1]); !strings.HasPrefix(got, "  fix: add CMD") {
		t.Errorf("then its fix: %q", got)
	}
}

// oneHost is the fixtures' flk on a host that knows no other: what most
// tests are about. The peers' tests use newDemoPeers.
func oneHost() *flk.Fake {
	f := flk.NewFake(fixtures.FS)
	f.NoPeers = true
	return f
}
