package ui

import (
	"fmt"
	"github.com/dayne/d.lazyflk/internal/actions"
	"sort"
	"strings"

	"github.com/dayne/d.lazyflk/internal/flk"
)

type nodeKind int

const (
	kindHeading nodeKind = iota // "Apps", "Host": not selectable
	kindInfo                    // a hint line: not selectable
	kindApp
	kindMachine
	kindVolume
	kindPorts
	kindHost
	kindProvider // an item of a provider's section (Storage, Podman, Services)
	kindSection  // a provider's heading: folds, and says how it is when folded
	kindPeer     // another flk host (flk peers): its own line, above its apps
)

// node is one line of the left tree. app, machine and volume index into
// the model's sorted apps.
type node struct {
	kind    nodeKind
	text    string
	app     int
	machine int
	volume  int
	prov    int // kindProvider: the provider, and its item
	item    int
	pkey    string // kindProvider: the item's stable key
	peer    int    // kindPeer: index into the model's peers (text is its name)
	folded  bool   // kindApp, kindSection: its lines are hidden
}

func (n node) selectable() bool { return n.kind >= kindApp }

// key identifies a node across refreshes so the selection stays put.
func (n node) key(apps []flk.App) string {
	switch n.kind {
	case kindApp:
		return "app/" + apps[n.app].Name
	case kindMachine:
		return "machine/" + apps[n.app].Name + "/" + apps[n.app].Machines[n.machine].ID
	case kindVolume:
		return "volume/" + apps[n.app].Name + "/" + apps[n.app].Volumes[n.volume].ID
	case kindPorts:
		return "ports/" + apps[n.app].Name
	case kindHost:
		return "host"
	case kindProvider:
		return "prov/" + n.pkey
	case kindSection:
		return "section/" + n.text
	case kindPeer:
		return "peer/" + n.text
	}
	return ""
}

// appProblems lists what's wrong with an app, from its own state and the
// next_steps flk reports for it ("APP: ...").
func appProblems(a flk.App, steps []string) []string {
	var out []string
	for _, m := range a.Machines {
		if m.ShouldRun() {
			out = append(out, fmt.Sprintf("machine %s should be running but is %s", m.ID, m.State))
		}
	}
	for _, p := range a.Ports.Blocked {
		out = append(out, fmt.Sprintf("port %s blocked: %s", p.Shown(), p.Blocked))
	}
	for _, s := range steps {
		if rest, ok := strings.CutPrefix(s, a.Name+": "); ok {
			out = append(out, rest)
		}
	}
	return out
}

// problemSteps is the steps that say something is wrong: all but the
// ones flk marks as only informing (kind info: a host port another
// machine holds, this one's when that stops). Those show, with a dot,
// and don't make their app one with a problem.
func problemSteps(hc flk.HostContext) []string {
	info := map[string]bool{}
	for _, d := range hc.NextStepsDetail {
		info[d.Text] = d.Kind == "info"
	}
	var out []string
	for _, s := range hc.NextSteps {
		if !info[s] {
			out = append(out, s)
		}
	}
	return out
}

// infoSteps is an app's steps of kind info, without their "APP: ".
func infoSteps(a flk.App, hc flk.HostContext) []string {
	var out []string
	for _, d := range hc.NextStepsDetail {
		if rest, ok := strings.CutPrefix(d.Text, a.Name+": "); ok && d.Kind == "info" {
			out = append(out, rest)
		}
	}
	return out
}

// attentionSteps is flk's next steps without the ones that only say a
// machine the admin stopped is stopped: flk lists those, here they aren't
// problems (the panel counts them in one line). flk says which they are
// (next_steps_detail, kind stopped); an older flk is told by its wording.
// Kind ok ("all good") is no step either. Every other kind stays, one
// flk adds later too: a newer flk must not go quiet here.
func attentionSteps(hc flk.HostContext) []string {
	kind := map[string]string{}
	for _, d := range hc.NextStepsDetail {
		kind[d.Text] = d.Kind
	}
	var out []string
	for _, s := range hc.NextSteps {
		k, known := kind[s]
		if k == "stopped" || k == "ok" || (!known && isParkedStep(hc.Apps, s)) {
			continue // ok: flk's "all good", no step at all
		}
		out = append(out, s)
	}
	return out
}

// parkedStep is, for a flk without next_steps_detail, whether one of an
// app's next steps (without its "APP: ") only says that a machine the
// admin stopped is stopped ("machine ID [NAME] is stopped; start it:
// ..."). Any other wording stays a problem.
func parkedStep(a flk.App, rest string) bool {
	if !strings.Contains(rest, " is stopped;") {
		return false
	}
	for _, m := range a.Machines {
		if m.Parked() && strings.HasPrefix(rest, "machine "+m.ID+" ") {
			return true
		}
	}
	return false
}

// isParkedStep is parkedStep for a step as flk lists it ("APP: ...").
func isParkedStep(apps []flk.App, step string) bool {
	for _, a := range apps {
		if rest, ok := strings.CutPrefix(step, a.Name+": "); ok && parkedStep(a, rest) {
			return true
		}
	}
	return false
}

// appParked is an app stopped on purpose: it has machines, and the admin
// stopped every one.
func appParked(a flk.App) bool {
	for _, m := range a.Machines {
		if !m.Parked() {
			return false
		}
	}
	return len(a.Machines) > 0
}

// parkedWord is how an app stopped on purpose is down: "suspended" when
// every machine's memory is on disk (flk 0.11.0), else "stopped".
func parkedWord(a flk.App) string {
	for _, m := range a.Machines {
		if !m.Suspended() {
			return "stopped"
		}
	}
	return "suspended"
}

// stoppedSummary is one line for everything stopped on purpose: "3 apps
// stopped: a, b, c", and machines stopped in apps that still run. Empty
// when nothing is.
func stoppedSummary(apps []flk.App) string {
	var names []string
	machines := 0
	for _, a := range apps {
		if appParked(a) {
			name := a.Name
			if parkedWord(a) == "suspended" {
				name += " (suspended)"
			}
			names = append(names, name)
			continue
		}
		for _, m := range a.Machines {
			if m.Parked() {
				machines++
			}
		}
	}
	var parts []string
	switch len(names) {
	case 0:
	case 1:
		parts = append(parts, "1 app stopped: "+names[0])
	default:
		parts = append(parts, fmt.Sprintf("%d apps stopped: %s", len(names), strings.Join(names, ", ")))
	}
	switch {
	case machines == 1:
		parts = append(parts, "1 machine stopped in a running app")
	case machines > 1:
		parts = append(parts, fmt.Sprintf("%d machines stopped in running apps", machines))
	}
	return strings.Join(parts, " · ")
}

// sortApps orders apps with problems first, then the others by name, then
// the ones stopped on purpose (by name too).
func sortApps(apps []flk.App, steps []string) []flk.App {
	out := append([]flk.App(nil), apps...)
	rank := func(a flk.App) int {
		switch {
		case len(appProblems(a, steps)) > 0:
			return 0
		case appParked(a):
			return 2
		}
		return 1
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ri, rj := rank(out[i]), rank(out[j]); ri != rj {
			return ri < rj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// portKeys is an app's ports for its tree line, grouped by the address
// they're bound to: "tcp/25565 udp/19132", or "10.47.11.3: tcp/25565
// udp/19132". Waiting ones end in ?, blocked ones in !.
func portKeys(t flk.PortTable, binds bool) []string {
	var order []string
	byBind := map[string][]string{}
	add := func(p flk.Port, mark string) {
		b := ""
		if p.Bind != nil {
			b = *p.Bind
		}
		if _, ok := byBind[b]; !ok {
			order = append(order, b)
		}
		byBind[b] = append(byBind[b], p.Key+mark)
	}
	for _, p := range t.Active {
		add(p, "")
	}
	for _, p := range t.Waiting {
		add(p, "?")
	}
	for _, p := range t.Blocked {
		add(p, "!")
	}
	var out []string
	for _, b := range order {
		keys := byBind[b]
		if b != "" && binds {
			keys[0] = b + ": " + keys[0]
		}
		out = append(out, keys...)
	}
	return out
}

func startedCount(a flk.App) int {
	n := 0
	for _, m := range a.Machines {
		if m.Started() {
			n++
		}
	}
	return n
}

// buildTree lays out apps (each expanded unless folded says otherwise) and
// the host.
func buildTree(hc *flk.HostContext, apps []flk.App, folded func(a flk.App) bool, extra ...node) []node {
	nodes := []node{{kind: kindHeading, text: "Apps"}}
	if len(apps) == 0 {
		nodes = append(nodes, node{kind: kindInfo, text: "no apps: flk help first-app"})
	}
	for i, a := range apps {
		nodes = append(nodes, appNodes(i, a, folded(a))...)
	}
	nodes = append(nodes, node{kind: kindInfo}, node{kind: kindHeading, text: "Host"}, node{kind: kindHost})
	return append(nodes, extra...)
}

// appNodes is an app's line and, unless folded, what it has.
func appNodes(i int, a flk.App, f bool) []node {
	nodes := []node{{kind: kindApp, app: i, folded: f}}
	if f {
		return nodes
	}
	for j := range a.Machines {
		nodes = append(nodes, node{kind: kindMachine, app: i, machine: j})
	}
	for j := range a.Volumes {
		nodes = append(nodes, node{kind: kindVolume, app: i, volume: j})
	}
	if len(portKeys(a.Ports, true)) > 0 {
		nodes = append(nodes, node{kind: kindPorts, app: i})
	}
	return nodes
}

// treeLine renders one node, without the selection highlight.
func (m *Model) treeLine(n node) string {
	switch n.kind {
	case kindHeading:
		if f := strings.TrimSpace(m.filterText()); f != "" && n.text == "Apps" {
			return styleTitle.Render(n.text) + " " + styleWarn.Render("/"+f)
		}
		return styleTitle.Render(n.text)
	case kindInfo:
		return styleDim.Render("  " + n.text)
	case kindProvider:
		return m.providerLine(n)
	case kindSection:
		return m.sectionLine(n)
	case kindHost:
		if m.hc.Host.OK {
			return "  health " + styleOK.Render("✔")
		}
		return "  health " + styleBad.Render(fmt.Sprintf("✘ %d", len(m.hc.Host.Problems)))
	case kindPeer:
		if n.peer < len(m.peers) {
			return m.peerLine(m.peers[n.peer])
		}
		return ""
	}
	a := m.apps[n.app]
	switch n.kind {
	case kindApp:
		arrow := foldArrow(n.folded)
		started := startedCount(a)
		icon := styleOK.Render("●")
		if started < len(a.Machines) || len(a.Machines) == 0 {
			icon = styleDim.Render("○")
		}
		s := fmt.Sprintf("%s %s  %d/%d %s", arrow, a.Plain(), started, len(a.Machines), icon)
		switch {
		case len(appProblems(a, m.steps())) > 0:
			s += " " + styleBad.Render("!")
		case appParked(a):
			s = styleDim.Render(fmt.Sprintf("%s %s  %s", arrow, a.Plain(), parkedWord(a)))
		}
		return s
	case kindMachine:
		mc := a.Machines[n.machine]
		return "  " + machineIcon(mc) + " " + or(mc.Name, mc.ID) + checkMark(mc)
	case kindVolume:
		v := a.Volumes[n.volume]
		s := fmt.Sprintf("  ▢ %s %dGB", v.Name, v.SizeGB)
		if actions.External(v, m.hc.Flk.StateDir) {
			s += styleDim.Render(" (external)")
		}
		return s
	case kindPorts:
		return "  ⇄ " + strings.Join(portKeys(a.Ports, true), " ")
	}
	return ""
}

func foldArrow(folded bool) string {
	if folded {
		return "▸"
	}
	return "▾"
}

func machineIcon(mc flk.Machine) string {
	switch {
	case mc.ShouldRun():
		return styleBad.Render("!")
	case mc.Started():
		return styleOK.Render("●")
	case mc.Suspended() && mc.Snapshot != nil && !mc.Snapshot.Fits:
		return styleWarn.Render("◐") // its snapshot can't be loaded: only a cold start is left
	case mc.Suspended():
		return styleDim.Render("◐") // memory on disk: start goes on from there
	}
	return styleDim.Render("○")
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
