package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// What came back the last time flk's services brought the machines up:
// a boot of the host, or a restart of flk's units. flk's events don't
// tell the two apart (reason "host" is both, and there is no event for
// the boot itself: asked of flk, 2026-12-21), so this says what it knows.

const (
	hostStartSpan  = "1d"             // how far back it looks, and how long it stays
	hostStartBurst = 10 * time.Minute // one start: the events this close before its newest
)

type hostStart struct {
	at      time.Time // the newest machine brought up
	cold    []string  // started from nothing
	resumed []string  // went on from a snapshot
	failed  []string  // a snapshot that couldn't be used (then started cold, or not at all)
	missing []string  // taken down then, should run, and isn't running
}

// lastHostStart reads the newest such start out of events (any order),
// for the machines the apps have now. nil when there is none.
func lastHostStart(evs []flk.Event, apps []flk.App) *hostStart {
	type mach struct {
		name    string
		m       flk.Machine
		downAt  string
		upAt    string
		resumed bool
		failed  bool
	}
	machines := map[string]*mach{}
	for _, a := range apps {
		for _, mc := range a.Machines {
			name := a.Name
			if len(a.Machines) > 1 {
				name += " / " + or(mc.Name, mc.ID)
			}
			machines[a.Name+" "+mc.ID] = &mach{name: name, m: mc}
		}
	}
	up := func(e flk.Event) bool {
		return e.Type == "machine.started" || e.Type == "machine.resumed" || e.Type == "machine.created" || e.Type == "machine.updated"
	}
	newest := ""
	for _, e := range evs {
		if e.Reason == "host" && up(e) && machines[e.App+" "+e.Machine] != nil && e.At > newest {
			newest = e.At
		}
	}
	at, err := time.Parse(time.RFC3339, newest)
	if err != nil {
		return nil
	}
	from := at.Add(-hostStartBurst).UTC().Format("2006-01-02T15:04:05.000Z")
	for _, e := range evs {
		mc := machines[e.App+" "+e.Machine]
		if mc == nil || e.At < from || e.At > newest {
			continue
		}
		switch {
		case e.Reason == "host" && up(e):
			mc.upAt = max(mc.upAt, e.At)
			mc.resumed = mc.resumed || (e.Type == "machine.resumed" && e.From == "snapshot")
		case e.Type == "machine.resume_failed":
			mc.failed = true
		case e.Reason == "host" && (e.Type == "machine.stopped" || e.Type == "machine.suspended"):
			mc.downAt = max(mc.downAt, e.At)
		}
	}
	hs := &hostStart{at: at}
	for _, mc := range machines {
		switch {
		case mc.upAt != "" && mc.resumed:
			hs.resumed = append(hs.resumed, mc.name)
		case mc.upAt != "":
			hs.cold = append(hs.cold, mc.name)
		case mc.downAt != "" && mc.m.ShouldRun():
			hs.missing = append(hs.missing, mc.name)
		}
		if mc.failed {
			hs.failed = append(hs.failed, mc.name)
		}
	}
	for _, l := range []*[]string{&hs.cold, &hs.resumed, &hs.failed, &hs.missing} {
		sort.Strings(*l)
	}
	return hs
}

// hostStartLines is that start on the host's Health tab, while it is
// within the span; nil when there was none.
func (m *Model) hostStartLines(w int) []string {
	evs, _ := m.sinceEvents(hostStartSpan)
	all := append([]flk.Event(nil), evs...)
	if m.ev != nil {
		all = append(all, m.ev.list...)
	}
	hs := lastHostStart(all, m.apps)
	if hs == nil || m.now().Sub(hs.at) > 24*time.Hour {
		return nil
	}
	out := []string{styleTitle.Render("Brought up by flk's services") + styleDim.Render(fmt.Sprintf("  %s (%s): a boot of the host, or a restart of flk's units", when(hs.at.Format(time.RFC3339)), span(m.now().Sub(hs.at))+" ago"))}
	row := func(label string, names []string, style func(...string) string) {
		if len(names) == 0 {
			return
		}
		head := fmt.Sprintf("  %-22s %d  ", label, len(names))
		for i, l := range wrap(strings.Join(names, ", "), max(w-len(head), 20)) {
			if i > 0 {
				head = strings.Repeat(" ", len(head))
			}
			out = append(out, style(head)+l)
		}
	}
	plain := func(s ...string) string { return strings.Join(s, "") }
	row("did not come back", hs.missing, styleBad.Render)
	row("snapshot not usable", hs.failed, styleWarn.Render)
	row("went on from a snapshot", hs.resumed, plain)
	row("started cold", hs.cold, plain)
	return append(out, "")
}
