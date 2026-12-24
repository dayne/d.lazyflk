package ui

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// The Events tabs, narrowed and widened: t cycles the kind of event
// shown, b how far back. Both hold for every Events tab until changed.

// eventKinds are what t goes through. A kind is told by the type's first
// part, problems by how the type went: a type a newer flk adds is always
// under "all".
var eventKinds = []string{"all", "problems", "deploys", "backups", "machines", "checks"}

// eventSpans are what b goes through: flk's own tail first, then
// `events --since`. (Not 14d: that is the Backups tab's own read.)
var eventSpans = []struct{ since, words string }{
	{"", "the newest flk sends"}, {"1d", "the last day"}, {"7d", "the last 7 days"}, {"30d", "the last 30 days"},
}

// eventShownMax is how many events a tab draws; older ones are counted.
const eventShownMax = 1500

// eventLevel is how a type went: 2 failed, 1 a warning, 0 neither. Every
// boot is one of created, started, updated, restarted or rolled_back;
// the last two follow a failure, so they're a warning.
func eventLevel(t string) int {
	switch {
	case strings.HasSuffix(t, "failed"), t == "machine.gave_up", t == "check.gave_up":
		return 2
	case t == "check.restart", // flk 0.22.0: a check restarted its machine
		t == "machine.exited", t == "machine.rolled_back", t == "machine.restarted", t == "port.dropped", t == "host.problem":
		return 1
	}
	return 0
}

// eventOfKind reports whether an event is shown under a kind.
func eventOfKind(kind string, e flk.Event) bool {
	group, _, _ := strings.Cut(e.Type, ".")
	switch kind {
	case "problems":
		return eventLevel(e.Type) > 0
	case "deploys":
		return group == "deploy"
	case "backups":
		return group == "backup" || e.Type == "volume.restored"
	case "machines": // and what brought them up or down together (flk 0.15.0)
		return group == "machine" || e.Type == "host.started" || e.Type == "host.stopping"
	case "checks":
		return group == "check" || e.Type == "host.problem" || e.Type == "host.recovered"
	}
	return true
}

func (m *Model) eventKind() string { return eventKinds[m.evKind%len(eventKinds)] }

// eventsSinceSource is every event since a duration back, oldest first.
func (m *Model) eventsSinceSource(since string) *source {
	c := m.opt.Client
	return flkSource([]string{"events", "--all", "--json", "--since", since}, 5*time.Minute,
		func(ctx context.Context) (eventsSince, error) {
			out, err := c.Run(ctx, "events", "--all", "--json", "--since", since)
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

// eventsSince is that source's value (a type of its own in the cache).
type eventsSince []flk.Event

// eventSpanSource is the read behind the span b chose, nil for flk's tail.
func (m *Model) eventSpanSource() *source {
	if sp := eventSpans[m.evSpan%len(eventSpans)]; sp.since != "" {
		return m.eventsSinceSource(sp.since)
	}
	return nil
}

// sinceEvents is a span's events once read; why says what is missing.
func (m *Model) sinceEvents(since string) (evs eventsSince, why string) {
	f := m.cache[m.eventsSinceSource(since).cmd]
	switch {
	case f == nil || (f.val == nil && f.err == nil):
		return nil, "reading…"
	case f.val == nil:
		return nil, firstLine(f.err.Error())
	}
	evs, _ = f.val.(eventsSince)
	return evs, ""
}

// eventList is the events the tabs show, oldest first: the stream's, and
// with a span those flk has since then, each once. Events that arrive
// keep coming in at the end.
func (m *Model) eventList() (list []flk.Event, why string) {
	if m.ev == nil {
		return nil, ""
	}
	sp := eventSpans[m.evSpan%len(eventSpans)]
	if sp.since == "" {
		return m.ev.list, ""
	}
	old, why := m.sinceEvents(sp.since)
	if old == nil {
		return m.ev.list, why
	}
	f := m.cache[m.eventsSinceSource(sp.since).cmd]
	if m.evMerged != nil && m.evMergedAt == f.at && m.evMergedLen == len(m.ev.list) && m.evMergedLast == m.ev.last {
		return m.evMerged, ""
	}
	seen := make(map[string]bool, len(old)+len(m.ev.list))
	merged := make([]flk.Event, 0, len(old)+len(m.ev.list))
	for _, part := range [][]flk.Event{old, m.ev.list} {
		for _, e := range part {
			if e.Raw != "" && seen[e.Raw] {
				continue
			}
			seen[e.Raw] = true
			merged = append(merged, e)
		}
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].At < merged[j].At })
	m.evMerged, m.evMergedAt, m.evMergedLen, m.evMergedLast = merged, f.at, len(m.ev.list), m.ev.last
	return merged, ""
}

// eventsKey is t or b on an Events tab; it reports whether it was one.
func (m *Model) eventsKey(k string) bool {
	n, ok := m.selected()
	if !ok || m.tabName(n) != "Events" || (k != "t" && k != "b") {
		return false
	}
	if k == "t" {
		m.evKind = (m.evKind + 1) % len(eventKinds)
	} else {
		m.evSpan = (m.evSpan + 1) % len(eventSpans)
	}
	m.detailTop = 0
	return true
}

// eventsHead says what the tab shows and how to change it.
func (m *Model) eventsHead(shown, older int) string {
	s := "t: " + m.eventKind() + " · b: " + eventSpans[m.evSpan%len(eventSpans)].words
	if older > 0 {
		s += " · " + plural(older, "older event") + " not drawn (narrow with t)"
	}
	return s
}
