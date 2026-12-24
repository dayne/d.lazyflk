package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// Other hosts (flk 0.24.0): `flk context --all --peers --json` asks every
// peer this host knows (flk peers) for its own context, over ssh, in one
// call. lazyflk shows each under this host's tree, to look at: its apps
// take the same tabs, their commands sent there with -H (flk.Route), and
// nothing that changes anything runs on another host (peerGuard).
//
// The call has its own clock: ssh to a host that is slow or gone must
// not hold up this host's view.

// peersTTL is how often the peers are asked.
const peersTTL = 30 * time.Second

// peer is another host as the tree shows it. ctx is its newest answer;
// when it couldn't be asked, the answer before stays, with since.
type peer struct {
	name      string
	reachable bool
	why       string
	ctx       *flk.HostContext
	seen      time.Time // when ctx was its answer
}

// canPeers reports a flk that asks its peers (context --peers).
func (m *Model) canPeers() bool {
	h, ok := m.flkHelp()
	return ok && h.HasOption([]string{"context"}, "--peers")
}

// peersSource is the call, nil with a flk that hasn't got it.
func (m *Model) peersSource() *source {
	if !m.canPeers() {
		return nil
	}
	c := m.opt.Client
	ttl := peersTTL
	if m.peersAsked && len(m.peers) == 0 {
		ttl = noPeersTTL // a host that knows no other: asked now and then, should one be added
	}
	return flkSource(flk.PeersArgs, ttl, c.Peers)
}

// noPeersTTL is how often a host with no peers is asked for them again.
const noPeersTTL = 10 * time.Minute

// gotPeers takes the call's answer: the tree again, the selection kept.
func (m *Model) gotPeers(list []flk.PeerContext) {
	m.peersAsked = true
	old := map[string]peer{}
	for _, p := range m.peers {
		old[p.name] = p
	}
	m.peers = nil
	for _, pc := range list {
		p := peer{name: pc.Name, reachable: pc.Reachable && pc.Context != nil, why: pc.Why, ctx: pc.Context, seen: m.now()}
		if !p.reachable {
			p.ctx, p.seen = old[pc.Name].ctx, old[pc.Name].seen // what it last said
			if p.why == "" {
				p.why = "no answer"
			}
		}
		if p.ctx != nil {
			c := *p.ctx
			c.NextSteps = attentionSteps(c)
			p.ctx = &c
		}
		m.peers = append(m.peers, p)
	}
	if m.hc == nil {
		return
	}
	key := ""
	if m.cursor >= 0 && m.cursor < len(m.nodes) {
		key = m.nodes[m.cursor].key(m.apps)
	}
	m.mergeApps()
	m.rebuild(key)
}

// mergeApps is the tree's apps: this host's, then each peer's, named
// APP@HOST (flk.Route sends their commands there).
func (m *Model) mergeApps() {
	apps := sortApps(m.hc.Apps, problemSteps(*m.hc))
	m.local = len(apps)
	for _, p := range m.peers {
		if p.ctx == nil {
			continue
		}
		for _, a := range sortApps(p.ctx.Apps, problemSteps(*p.ctx)) {
			a.Name, a.Peer = a.Name+"@"+p.name, p.name
			apps = append(apps, a)
		}
	}
	m.apps = apps
}

// peerStep is one of a peer's next steps as this tree names things: an
// app's ("APP: ...") by its name here, the host's own led by its name.
func peerStep(p peer, s string) string {
	for _, a := range p.ctx.Apps {
		if rest, ok := strings.CutPrefix(s, a.Name+": "); ok {
			return a.Name + "@" + p.name + ": " + rest
		}
	}
	return p.name + ": " + s
}

// steps is what says something is wrong, on this host and the others:
// an app's problems are found in it by its name.
func (m *Model) steps() []string {
	out := problemSteps(*m.hc)
	for _, p := range m.peers {
		if p.ctx == nil {
			continue
		}
		for _, s := range problemSteps(*p.ctx) {
			out = append(out, peerStep(p, s))
		}
	}
	return out
}

// peerAttention is the peers' part of Needs attention: one that can't be
// asked, then what each says needs doing. No fixes: lazyflk only looks
// at another host.
func (m *Model) peerAttention() []attnItem {
	var items []attnItem
	for _, p := range m.peers {
		if !p.reachable {
			items = append(items, attnItem{icon: styleBad.Render("✘"), text: p.name + ": can't be asked: " + firstLine(p.why)})
		}
		if p.ctx == nil {
			continue
		}
		kind := map[string]string{}
		for _, d := range p.ctx.NextStepsDetail {
			kind[d.Text] = d.Kind
		}
		for _, s := range p.ctx.NextSteps {
			it := attnItem{icon: styleWarn.Render("!"), text: peerStep(p, s)}
			switch kind[s] {
			case "setup":
				it.icon = styleKey.Render("→")
			case "info":
				it.icon = styleDim.Render("·")
			}
			items = append(items, it)
		}
	}
	return items
}

// peerNodes are the tree's lines for the other hosts: each its name, a
// line for the host itself, then its apps.
func (m *Model) peerNodes(folded func(a flk.App) bool) []node {
	var nodes []node
	for i, p := range m.peers {
		nodes = append(nodes, node{kind: kindInfo}, node{kind: kindHeading, text: p.name}, node{kind: kindPeer, text: p.name, peer: i})
		for j, a := range m.apps {
			if a.Peer == p.name {
				nodes = append(nodes, appNodes(j, a, folded(a))...)
			}
		}
	}
	return nodes
}

// peerOf is the other host a node is about, nil for this one's.
func (m *Model) peerOf(n node) *peer {
	name := ""
	switch {
	case n.kind == kindPeer:
		name = n.text
	case n.kind >= kindApp && n.kind <= kindPorts && n.app < len(m.apps):
		name = m.apps[n.app].Peer
	}
	for i := range m.peers {
		if name != "" && m.peers[i].name == name {
			return &m.peers[i]
		}
	}
	return nil
}

// onPeer reports the selection is on another host.
func (m *Model) onPeer() bool {
	n, ok := m.selected()
	return ok && m.peerOf(n) != nil
}

// looking reports that only what looks is offered: started with
// --read-only, or the selection is on another host.
func (m *Model) looking() bool { return m.opt.ReadOnly || m.onPeer() }

// lookWhy says which, for a key that would have changed something.
func (m *Model) lookWhy() string {
	if n, ok := m.selected(); ok && !m.opt.ReadOnly {
		if p := m.peerOf(n); p != nil {
			return "on " + p.name + ": lazyflk only looks at another host; to act there: ssh -t " + p.name + " lazyflk"
		}
	}
	return "started with --read-only"
}

// peerGuard is why a command may not run on another host, or "".
func (m *Model) peerGuard(args []string, read bool) string {
	if h := flk.Routed(args); h != "" && !read {
		return "on " + h + ": lazyflk only looks at another host; to act there: ssh -t " + h + " lazyflk"
	}
	return ""
}

func (m *Model) peerLine(p peer) string {
	switch {
	case !p.reachable:
		return "  " + styleBad.Render("✘ can't be asked")
	case p.ctx.Host.OK && len(p.ctx.Host.Problems) == 0:
		return "  health " + styleOK.Render("✔") + m.peerVersion(p)
	case p.ctx.Host.OK:
		return "  health " + styleOK.Render("✔") + styleWarn.Render(fmt.Sprintf(" %d!", len(p.ctx.Host.Problems))) + m.peerVersion(p)
	}
	return "  health " + styleBad.Render(fmt.Sprintf("✘ %d", len(p.ctx.Host.Problems))) + m.peerVersion(p)
}

// peerVersion names a peer's flk when it isn't this host's.
func (m *Model) peerVersion(p peer) string {
	if v := p.ctx.Flk.Version; v != "" && v != m.hc.Flk.Version {
		return styleWarn.Render(" flk " + v)
	}
	return ""
}

// peerHealth is a peer's Health tab, from its context.
func (m *Model) peerHealth(p peer, w int) []string {
	out := []string{styleDim.Render("$ " + flk.CommandLine(flk.PeersArgs...) + "  (asked every " + peersTTL.String() + ")"), ""}
	if !p.reachable {
		for _, l := range wrap("can't be asked: "+p.why, w) {
			out = append(out, styleBad.Render(l))
		}
		if p.ctx == nil {
			return append(out, "", styleDim.Render("flk peers says what this host knows of it; flk help remote, what a peer needs"))
		}
		out = append(out, styleWarn.Render("below: what it said "+span(m.now().Sub(p.seen))+" ago"), "")
	}
	c := p.ctx
	ver := c.Flk.Version
	if ver != m.hc.Flk.Version {
		ver += styleWarn.Render("  (this host has " + m.hc.Flk.Version + ": flk wants the same on both)")
	}
	out = append(out, styleLabel.Render("flk      ")+" "+ver,
		styleLabel.Render("address  ")+" "+or(c.Host.Address, c.Host.LanIP))
	if c.Host.BootedAt != "" {
		out = append(out, styleLabel.Render("booted   ")+" "+when(c.Host.BootedAt))
	}
	apps, machines, started := len(c.Apps), 0, 0
	for _, a := range c.Apps {
		machines += len(a.Machines)
		started += startedCount(a)
	}
	out = append(out, styleLabel.Render("apps     ")+fmt.Sprintf(" %d · %d of %s started", apps, started, plural(machines, "machine")), "")
	if len(c.Host.Problems) == 0 {
		out = append(out, styleOK.Render("✔")+" its checks pass")
	}
	for _, pr := range c.Host.Problems {
		icon := styleWarn.Render("!")
		if pr.Status == "fail" {
			icon = styleBad.Render("✘")
		}
		for i, l := range wrap(pr.Label, w-2) {
			if i == 0 {
				out = append(out, icon+" "+l)
			} else {
				out = append(out, "  "+l)
			}
		}
		for _, l := range wrap(pr.Hint, w-4) {
			out = append(out, styleDim.Render("    "+l))
		}
	}
	if len(c.Host.Services) > 0 {
		out = append(out, "", styleLabel.Render("services"))
	}
	for _, s := range c.Host.Services {
		state := s.Active + " (" + s.Sub + ")"
		if !s.Installed {
			state = "not installed"
		}
		out = append(out, fmt.Sprintf("  %-22s %s", s.Unit, state))
	}
	out = append(out, "")
	for _, l := range wrap("lazyflk only looks at another host: its apps' tabs read there (flk -H "+p.name+" ...), and nothing is started, stopped or changed from here. "+
		"Its disk, images and backups as a host, and acting on it: ssh -t "+p.name+" lazyflk.", w) {
		out = append(out, styleDim.Render(l))
	}
	return out
}

// peerEventsSince is how far back a peer's Events tabs read.
const peerEventsSince = "7d"

// peerEventsSource is a peer's events, oldest first: read now and then,
// not followed (one more ssh held open per host otherwise).
func (m *Model) peerEventsSource(host string) *source {
	c := m.opt.Client
	args := []string{"-H", host, "events", "--all", "--json", "--since", peerEventsSince}
	return flkSource(args, peersTTL, func(ctx context.Context) (eventsSince, error) {
		out, err := c.Run(ctx, args...)
		if err != nil {
			return nil, err
		}
		var evs eventsSince
		for _, l := range strings.Split(string(out), "\n") {
			var e flk.Event
			if json.Unmarshal([]byte(l), &e) != nil || e.Type == "" || strings.HasPrefix(e.Type, "follow.") {
				continue
			}
			e.Raw = l
			evs = append(evs, e)
		}
		return evs, nil
	})
}

// peerEventLines is the Events tab of a peer, or of an app or machine
// there (app is its name on that host), newest first.
func (m *Model) peerEventLines(p peer, app, machine string, w int) []string {
	src := m.peerEventsSource(p.name)
	out := []string{styleDim.Render("$ " + src.cmd + "  (read every " + peersTTL.String() + ", not followed)"), ""}
	f := m.cache[src.cmd]
	switch {
	case f == nil || (f.val == nil && f.err == nil):
		return append(out, styleDim.Render("reading…"))
	case f.err != nil:
		for _, l := range wrap(f.err.Error(), w) {
			out = append(out, styleBad.Render(l))
		}
		if f.val == nil {
			return out
		}
		out = append(out, styleDim.Render("(showing the last good result)"), "")
	}
	evs, _ := f.val.(eventsSince)
	kind := m.eventKind()
	n, older := 0, 0
	for i := len(evs) - 1; i >= 0; i-- {
		e := evs[i]
		if mark := hostMarkWords(e) != ""; mark && !eventOfKind(kind, e) {
			continue
		} else if !mark && ((app != "" && (e.App != app || e.Host())) || (machine != "" && e.Machine != machine) || !eventOfKind(kind, e)) {
			continue
		}
		if n >= eventShownMax {
			older++
			continue
		}
		out = append(out, m.eventLine(e, app == ""))
		n++
	}
	head := fmt.Sprintf("%s in the last %s · showing %s (t)", plural(n, "event"), peerEventsSince, kind)
	if older > 0 {
		head += fmt.Sprintf(" · %d older not shown", older)
	}
	out[1] = styleDim.Render(head)
	if n == 0 {
		out = append(out, styleDim.Render("no such events"))
	}
	return out
}

// wantPeers is what the peers need loaded now: the call itself, and the
// events of the one whose Events tab is open.
func (m *Model) wantPeers(n node, tab string) tea.Cmd {
	cmds := []tea.Cmd{m.want(m.peersSource())}
	if p := m.peerOf(n); p != nil && tab == "Events" {
		cmds = append(cmds, m.want(m.peerEventsSource(p.name)))
	}
	return tea.Batch(cmds...)
}
