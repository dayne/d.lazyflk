package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
)

// Sprint 17: the other host (flk 0.24.0's context --all --peers), to
// look at. The fixtures have the reference host's one peer, nexus, with
// one app.

const peerApp = "spaceengineers-flk"

func peerModel(t *testing.T, w, h int) *Model {
	t.Helper()
	m := newDemoPeers(fixtures.FS)
	send(m, tea.WindowSizeMsg{Width: w, Height: h})
	send(m, runCmd(m.Init())...)
	goTo(m, kindApp)
	settle(m) // flk's command table says it has --peers; then the peers
	if len(m.peers) == 0 {
		t.Fatalf("no peers loaded:\n%s", screen(m))
	}
	return m
}

// settle lets what the screen shows load (sync runs on any message).
func settle(m *Model) { send(m, struct{}{}) }

// goToPeer selects a line of the peer's part of the tree: the host's
// own, or its app's first of a kind.
func goToPeer(t *testing.T, m *Model, kind nodeKind) node {
	t.Helper()
	for i, n := range m.nodes {
		if n.kind == kind && (kind == kindPeer || m.apps[n.app].Peer != "") {
			m.cursor = i
			settle(m)
			return n
		}
	}
	t.Fatalf("no such line on the peer:\n%s", screen(m))
	return node{}
}

func TestPeersInTree(t *testing.T) {
	m := peerModel(t, 160, 60)
	s := screen(m)
	for _, want := range []string{"nexus", peerApp, "sedata 5GB", "udp/27016", "! nexus: optional: backups go to"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	if strings.Contains(s, peerApp+"@nexus") && !strings.Contains(s, "Needs attention") {
		t.Errorf("under its host an app goes by its own name:\n%s", s)
	}
	var a flk.App
	for i, x := range m.apps {
		if x.Peer != "" {
			a = x
			if i < m.local {
				t.Error("a peer's app among this host's")
			}
		}
	}
	if a.Name != peerApp+"@nexus" || a.Plain() != peerApp || a.Peer != "nexus" {
		t.Fatalf("the peer's app: %q %q %q", a.Name, a.Plain(), a.Peer)
	}
	if strings.Contains(s, "read-only") {
		t.Error("a peer doesn't make the run read-only")
	}
	snap(t, m, "peers")

	// this host's part is as it was: the same apps, the same order
	one := demoModel(t, 160, 60)
	for i := range one.apps {
		if one.apps[i].Name != m.apps[i].Name {
			t.Errorf("app %d: %s, with a peer %s", i, one.apps[i].Name, m.apps[i].Name)
		}
	}
	if strings.Contains(screen(one), "nexus") {
		t.Error("a host that knows no other shows none")
	}

	// the filter finds an app by its host
	press(m, "/")
	typeText(m, "nexus")
	press(m, "enter")
	if n, _ := m.selected(); n.kind != kindApp || m.apps[n.app].Name != a.Name {
		t.Errorf("filtered to the peer's app, the cursor is on it:\n%s", screen(m))
	}
}

func TestPeerAppTabs(t *testing.T) {
	m := peerModel(t, 160, 60)
	goToPeer(t, m, kindApp)
	if s := screen(m); !strings.Contains(s, peerApp+"@nexus ─") || !strings.Contains(s, "release v") {
		t.Fatalf("overview:\n%s", s)
	}
	for tab, want := range map[string]string{
		"Logs":     "$ flk -H nexus -a " + peerApp + " logs -n 200 --no-tail",
		"Events":   "$ flk -H nexus events --all --json --since 7d",
		"Volumes":  "$ flk -H nexus -a " + peerApp + " volumes backups --json",
		"Releases": "$ flk -H nexus -a " + peerApp + " releases --json",
		"Secrets":  "$ flk -H nexus -a " + peerApp + " secrets list --json",
		"Config":   "$ flk -H nexus -a " + peerApp + " config show --json",
	} {
		m.setTabNamed(tab)
		settle(m)
		s := screen(m)
		if !strings.Contains(s, want) || strings.Contains(s, "demo mode has no captured output") {
			t.Errorf("%s: no %q in\n%s", tab, want, s)
		}
		if tab == "Events" && (!strings.Contains(s, "deploy.succeeded") || strings.Contains(s, "--follow")) {
			t.Errorf("its events, read there:\n%s", s)
		}
		if tab == "Config" && strings.Contains(s, "E edits flk.toml") {
			t.Errorf("no editing of a file on another host:\n%s", s)
		}
		if tab == "Releases" {
			snap(t, m, "peer-releases")
		}
	}
	m.setTabNamed("Ports")
	if s := screen(m); !strings.Contains(s, "from nexus itself") || strings.Contains(s, "from this host") {
		t.Errorf("ports:\n%s", s)
	}
	// the fake was given the name as lazyflk has it; flk gets -H (flk.Route)
	found := false
	for _, c := range fake(m).Calls() {
		if len(c) > 2 && c[0] == "-a" && c[1] == peerApp+"@nexus" && c[2] == "releases" {
			found = true
		}
	}
	if !found {
		t.Errorf("calls: %v", fake(m).Calls())
	}
}

func TestPeerOnlyLooks(t *testing.T) {
	m := peerModel(t, 160, 60)
	goToPeer(t, m, kindApp)
	press(m, "enter")
	acts, _ := m.menuActions()
	if len(acts) == 0 {
		t.Fatalf("the menu keeps what looks:\n%s", screen(m))
	}
	for _, a := range acts {
		if !looks(a) {
			t.Errorf("%q is offered on another host", a.Label)
		}
	}
	press(m, "esc")
	before := len(actionCalls(m))
	press(m, "d") // deploy
	if m.form != nil || m.confirm != nil || len(actionCalls(m)) != before {
		t.Errorf("deploy on another host:\n%s", screen(m))
	}
	// where things run: nothing but a look goes to another host
	stop := actions.Command{Args: []string{"-a", peerApp + "@nexus", "stop"}}
	if why := m.readGuard(stop); !strings.Contains(why, "only looks at another host") || !strings.Contains(why, "ssh -t nexus lazyflk") {
		t.Errorf("guard: %q", why)
	}
	if why := m.readGuard(actions.Command{Args: []string{"-a", peerApp + "@nexus", "check"}, Read: true}); why != "" {
		t.Errorf("a look runs there: %q", why)
	}
	if why := m.readGuard(actions.Command{Args: []string{"-a", "minecraft-flk", "stop"}}); why != "" {
		t.Errorf("this host's apps are as before: %q", why)
	}
	// the volume's files are read there; nothing is written
	goToPeer(t, m, kindVolume)
	press(m, "enter", "f")
	if m.files == nil || !strings.HasSuffix(m.files.app, "@nexus") {
		t.Fatalf("files:\n%s", screen(m))
	}
	if s := screen(m); strings.Contains(s, "p copy in") {
		t.Errorf("no write keys on another host:\n%s", s)
	}
	press(m, "d")
	if m.confirm != nil || !strings.Contains(screen(m), "only looks at another host") {
		t.Errorf("delete on another host:\n%s", screen(m))
	}
}

func TestPeerHealth(t *testing.T) {
	m := peerModel(t, 160, 60)
	n := goToPeer(t, m, kindPeer)
	s := screen(m)
	settle(m) // its doctor
	s = screen(m)
	for _, want := range []string{"nexus ─  Health  Events  Services  Ports  Disk  Backups  Images", "$ flk context --all --peers --json", "flk ", "address", "10.47.11.85", "booted",
		"backups go to /mnt/backups/flk", "$ flk -H nexus doctor --json", "memory", "only looks at another host"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	snap(t, m, "peer-health")
	press(m, "enter")
	if m.menu != nil || !strings.Contains(screen(m), "ssh -t nexus lazyflk") {
		t.Errorf("no menu on another host's line:\n%s", screen(m))
	}
	m.setTabNamed("Events")
	settle(m)
	if s := screen(m); !strings.Contains(s, peerApp) || !strings.Contains(s, "$ flk -H nexus events") {
		t.Errorf("its events:\n%s", s)
	}

	// it stops answering: what it last said stays, and says so
	m.gotPeers([]flk.PeerContext{{Name: "nexus", Reachable: false, Why: "ssh: connect to host nexus port 22: No route to host"}})
	if k := m.nodes[m.cursor].key(m.apps); k != n.key(m.apps) {
		t.Errorf("the selection stays: %s", k)
	}
	m.setTabNamed("Health")
	s = screen(m)
	for _, want := range []string{"✘ can't be asked", "No route to host", "what it said", "nexus: can't be asked", peerApp} {
		if !strings.Contains(s, want) {
			t.Errorf("unreachable: no %q in\n%s", want, s)
		}
	}
	// never seen: its name and why, no apps
	m.gotPeers([]flk.PeerContext{{Name: "far", Reachable: false, Why: "no ssh"}})
	if s := screen(m); !strings.Contains(s, "far") || strings.Contains(s, peerApp) || len(m.apps) != m.local {
		t.Errorf("a peer never reached:\n%s", s)
	}
}

// An older flk has no context --peers: nothing is asked.
func TestPeersNeedFlk(t *testing.T) {
	m := peerModel(t, 120, 40)
	f := m.cache[m.helpSource().cmd]
	h := f.val.(flk.Help)
	cmds := append([]flk.Command(nil), h.Commands...)
	for i, c := range cmds {
		if c.Name == "context" {
			var opts []flk.Option
			for _, o := range c.Options {
				if !strings.Contains(strings.Join(o.Switches, " "), "--peers") {
					opts = append(opts, o)
				}
			}
			c.Options = opts
			cmds[i] = c
		}
	}
	h.Commands = cmds
	f.val = h
	if m.peersSource() != nil {
		t.Error("asked of a flk without --peers")
	}
}

// Sprint 18: the other host's own tabs, drawn as that host by the code
// that draws this host's, each from the same command with -H.
func TestPeerHostTabs(t *testing.T) {
	m := peerModel(t, 160, 60)
	goToPeer(t, m, kindPeer)
	for _, c := range []struct{ tab, cmd, want string }{
		{"Services", "$ flk -H nexus doctor --json", "flk-machines.service"},
		{"Ports", "$ flk -H nexus ports list --json", "udp/27016 → 10.47.11.85:27016"},
		{"Disk", "$ flk -H nexus disk --json", peerApp},
		{"Backups", "$ flk -H nexus volumes backups --all --json", peerApp + " / sedata"},
		{"Images", "$ flk -H nexus images --json", peerApp},
	} {
		m.setTabNamed(c.tab)
		settle(m)
		settle(m)
		s := screen(m)
		for _, want := range []string{c.cmd, c.want} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: no %q in\n%s", c.tab, want, s)
			}
		}
		for _, not := range []string{"demo mode has no captured output", "minecraft-flk /", "mqtt-flk /", "$ df "} {
			if strings.Contains(s, not) {
				t.Errorf("%s: %q, which is this host's, in\n%s", c.tab, not, s)
			}
		}
		snap(t, m, "peer-"+strings.ToLower(c.tab))
	}
	// what was swapped for the drawing is back
	if viewHost != "" || m.local == len(m.apps) || m.hc.Host.Address == "10.47.11.85" {
		t.Errorf("the view is this host's again: %q %d of %d, %s", viewHost, m.local, len(m.apps), m.hc.Host.Address)
	}
	// this host's Backups tab has this host's volumes only
	goTo(m, kindHost)
	m.setTabNamed("Backups")
	settle(m)
	settle(m)
	if s := screen(m); strings.Contains(s, peerApp+" / sedata") || !strings.Contains(s, "minecraft-flk / world") {
		t.Errorf("this host's backups:\n%s", s)
	}
	one := demoModel(t, 160, 60)
	goTo(one, kindHost)
	one.setTabNamed("Backups")
	settle(one)
	settle(one)
	head := func(m *Model) string {
		for _, l := range strings.Split(screen(m), "\n") {
			if strings.Contains(l, " volumes: ") {
				return strings.TrimSpace(strings.Trim(l[strings.Index(l, "│")+3:], "│ "))
			}
		}
		return ""
	}
	if a, b := head(m), head(one); a == "" || !strings.HasSuffix(a, b[strings.Index(b, "volumes:"):]) {
		t.Errorf("with a peer %q, without %q", a, b)
	}
}

// A peer app's machines show their live numbers, from that host.
func TestPeerStats(t *testing.T) {
	m := peerModel(t, 160, 60)
	goToPeer(t, m, kindApp)
	settle(m)
	if s := screen(m); !strings.Contains(s, "cpu ") || !strings.Contains(s, " used · up ") {
		t.Errorf("no live numbers:\n%s", s)
	}
	found := false
	for _, c := range fake(m).Calls() {
		found = found || strings.Join(c, " ") == "-H nexus machine stats --all --json"
	}
	if !found {
		t.Errorf("calls: %v", fake(m).Calls())
	}
}

// The row cursor on a peer's events: the event whole, and to its app.
func TestPeerEventRows(t *testing.T) {
	m := peerModel(t, 160, 60)
	goToPeer(t, m, kindPeer)
	m.setTabNamed("Events")
	settle(m)
	screen(m) // the rows are laid out when drawn
	press(m, "i")
	screen(m)
	if !m.rowsOn || len(m.tabRows) == 0 {
		t.Fatalf("no rows:\n%s", screen(m))
	}
	press(m, "enter")
	if m.eventBox == nil || !strings.Contains(screen(m), peerApp) {
		t.Fatalf("the event whole:\n%s", screen(m))
	}
	press(m, "esc")
	for i := 0; i < 40 && m.tabRows[m.rowCur].event.App == ""; i++ {
		press(m, "down")
	}
	press(m, "g")
	if n, _ := m.selected(); n.kind < kindApp || n.kind > kindPorts || m.apps[n.app].Name != peerApp+"@nexus" {
		t.Errorf("g goes to its app on that host:\n%s", screen(m))
	}
}
