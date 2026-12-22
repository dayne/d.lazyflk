package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// What came back the last time flk's services brought the machines up:
// a boot of the host, or a restart of flk's units. flk 0.15.0 says which
// with a host.started event before the machines' (boot: true or false);
// from an older flk the machines' reason "host" is both, and this says
// what it knows.

const (
	hostStartSpan  = "1d"             // how far back it looks, and how long it stays
	hostStartBurst = 10 * time.Minute // one start: the events this close before its newest
)

type hostStart struct {
	at      time.Time // the host.started event, else the newest machine brought up
	boot    *bool     // host.started's: a boot of the host, or only flk's units; nil when flk didn't say
	set     *int      // how many machines flk set out to start, when it said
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
	const stamp = "2006-01-02T15:04:05.000Z"
	newest := ""
	var started *flk.Event // the newest host.started (flk 0.15.0)
	for i, e := range evs {
		if e.Reason == "host" && up(e) && machines[e.App+" "+e.Machine] != nil && e.At > newest {
			newest = e.At
		}
		if e.Type == "host.started" && e.App == "" && (started == nil || e.At > started.At) {
			started = &evs[i]
		}
	}
	at, err := time.Parse(time.RFC3339, newest)
	if err != nil && started == nil {
		return nil
	}
	from, to := at.Add(-hostStartBurst).UTC().Format(stamp), newest
	hs := &hostStart{at: at}
	// flk's own event marks the start when it is the newest one: machines
	// come up after it for as long as they take, and went down since the
	// host.stopping before it (else within the burst before it)
	if started != nil {
		if sat, serr := time.Parse(time.RFC3339, started.At); serr == nil && (err != nil || !sat.Before(at.Add(-hostStartBurst))) {
			hs.at, hs.boot, hs.set = sat, started.Boot, started.Machines
			from, to = sat.Add(-hostStartBurst).UTC().Format(stamp), "9"
			stopping := ""
			for _, e := range evs {
				if e.Type == "host.stopping" && e.App == "" && e.At < started.At && e.At > stopping {
					stopping = e.At
				}
			}
			if t, terr := time.Parse(time.RFC3339, stopping); terr == nil && stopping < from && sat.Sub(t) < time.Hour {
				from = stopping // a slow reboot: the machines went down longer ago than the burst
			}
		} else if err != nil {
			return nil
		}
	}
	for _, e := range evs {
		mc := machines[e.App+" "+e.Machine]
		if mc == nil || e.At < from || e.At > to {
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

// hostMarkWords says what a host.started or host.stopping event (flk
// 0.15.0) was: a boot or a shutdown of the host, or only flk's units.
// "" for any other event.
func hostMarkWords(e flk.Event) string {
	switch {
	case e.Type == "host.started" && e.Boot != nil && *e.Boot:
		return "the host booted"
	case e.Type == "host.started" && e.Boot != nil:
		return "flk's units were restarted"
	case e.Type == "host.started":
		return "flk's services started the machines"
	case e.Type == "host.stopping" && e.Shutdown != nil && *e.Shutdown:
		return "the host is going down"
	case e.Type == "host.stopping" && e.Shutdown != nil:
		return "flk's units are stopping"
	case e.Type == "host.stopping":
		return "flk's services are stopping the machines"
	}
	return ""
}

// hostMarkSpan is how long after a host.started or host.stopping a
// machine event with reason "host" is taken to belong to it.
const hostMarkSpan = 30 * time.Minute

// hostMarks are the host.started and host.stopping events of a list,
// oldest first.
func hostMarks(evs []flk.Event) []flk.Event {
	var out []flk.Event
	for _, e := range evs {
		if e.App == "" && (e.Type == "host.started" || e.Type == "host.stopping") {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// hostReason says which it was for a machine event with reason "host":
// the newest mark of its side (started for a machine coming up, stopping
// for one going down) not long before it. "" when flk sent none.
func hostReason(e flk.Event, marks []flk.Event) string {
	if e.Reason != "host" || !strings.HasPrefix(e.Type, "machine.") {
		return ""
	}
	want := "host.started"
	if strings.HasSuffix(e.Type, ".stopped") || strings.HasSuffix(e.Type, ".suspended") {
		want = "host.stopping"
	}
	at, err := time.Parse(time.RFC3339, e.At)
	if err != nil {
		return ""
	}
	for i := len(marks) - 1; i >= 0; i-- {
		mk := marks[i]
		if mk.Type != want || mk.At > e.At {
			continue
		}
		if t, err := time.Parse(time.RFC3339, mk.At); err != nil || at.Sub(t) > hostMarkSpan {
			return ""
		}
		switch {
		case want == "host.started" && mk.Boot != nil && *mk.Boot:
			return "the host booted"
		case want == "host.started" && mk.Boot != nil:
			return "flk's units were restarted"
		case want == "host.stopping" && mk.Shutdown != nil && *mk.Shutdown:
			return "the host was going down"
		case want == "host.stopping" && mk.Shutdown != nil:
			return "flk's units were being stopped"
		}
		return ""
	}
	return ""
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
	title, what := "Brought up by flk's services", ": a boot of the host, or a restart of flk's units"
	switch {
	case hs.boot != nil && *hs.boot:
		title, what = "The host booted", ""
	case hs.boot != nil:
		title, what = "flk's units were restarted", ": the host itself stayed up"
	}
	out := []string{styleTitle.Render(title) + styleDim.Render(fmt.Sprintf("  %s (%s)%s", when(hs.at.Format(time.RFC3339)), span(m.now().Sub(hs.at))+" ago", what))}
	if hs.set != nil {
		out = append(out, styleDim.Render(fmt.Sprintf("  flk set out to start %s", plural(*hs.set, "machine"))))
	}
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
