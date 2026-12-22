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

// Events (G7, flk c0a98f4): one `flk events --all --json --follow` for
// the whole session. A live event reloads the main view at once, so
// polling drops to a slow backstop while the stream is up; the Events
// tabs show the history.
const (
	eventKeep     = 500              // events kept for the tabs
	eventHistory  = 200              // asked for when the stream starts
	eventBackstop = 30 * time.Second // full reload while events flow
	eventRetry    = 5 * time.Second  // reconnect after the stream ends
)

type eventFeed struct {
	gen     int
	stream  *flk.Stream
	alive   bool
	off     string // why there are no events (flk too old), "" if there are
	list    []flk.Event
	last    string          // the newest event's time, for --since
	atLast  map[string]bool // lines at that time, to drop repeats
	started time.Time
	err     string
}

type eventStartMsg struct {
	gen    int
	stream *flk.Stream
	err    error
}

type eventChunkMsg struct {
	gen   int
	lines []flk.Line
	done  bool
}

type eventRetryMsg struct{ gen int }

// eventArgs is the stream's command: history first, or everything since
// the last event seen after a reconnect.
func (f *eventFeed) eventArgs() []string {
	args := []string{"events", "--all", "--json", "--follow"}
	if f.last != "" {
		return append(args, "--since", f.last)
	}
	return append(args, "-n", fmt.Sprint(eventHistory))
}

func (m *Model) startEvents() tea.Cmd {
	if m.ev == nil {
		m.ev = &eventFeed{atLast: map[string]bool{}}
	}
	f := m.ev
	f.gen++
	f.started = m.now()
	c, args, gen := m.opt.Client, f.eventArgs(), f.gen
	return func() tea.Msg {
		s, err := c.Stream(context.Background(), args...)
		return eventStartMsg{gen, s, err}
	}
}

func (m *Model) stopEvents() {
	if m.ev != nil && m.ev.stream != nil {
		m.ev.stream.Stop()
		m.ev.stream, m.ev.alive = nil, false
	}
}

func (m *Model) eventStart(msg eventStartMsg) tea.Cmd {
	f := m.ev
	if f == nil || msg.gen != f.gen {
		if msg.stream != nil {
			msg.stream.Stop()
		}
		return nil
	}
	if msg.err != nil {
		f.err = msg.err.Error()
		return m.retryEvents()
	}
	f.stream, f.alive, f.err = msg.stream, true, ""
	return readLines(msg.stream, func(lines []flk.Line, done bool) tea.Msg { return eventChunkMsg{msg.gen, lines, done} })
}

func (m *Model) eventChunk(msg eventChunkMsg) tea.Cmd {
	f := m.ev
	if f == nil || msg.gen != f.gen || f.stream == nil {
		return nil
	}
	apps := map[string]bool{}
	host := false
	for _, l := range msg.lines {
		var e flk.Event
		if json.Unmarshal([]byte(l.Text), &e) != nil || e.Type == "" {
			continue // flk's stderr, or a line it may add later
		}
		if strings.HasPrefix(e.Type, "follow.") {
			continue // no event: flk's mark between the history and live (follow.live, flk 0.10.0)
		}
		if e.At == f.last && f.atLast[l.Text] {
			continue // seen before a reconnect (--since is >=)
		}
		if e.At != f.last {
			f.last, f.atLast = e.At, map[string]bool{}
		}
		f.atLast[l.Text] = true
		e.Raw = l.Text
		f.list = append(f.list, e)
		if t, err := time.Parse(time.RFC3339, e.At); err == nil && !t.Before(f.started.Add(-2*time.Second)) {
			// live, not history. An open Logs view hears of its app's
			// machines. A host event is about no app: it is the
			// host's health that changed
			if m.logs != nil {
				m.logs.machineEvent(e)
				if m.opt.Refresh <= 0 {
					m.logs.renewAt = time.Time{} // no tick to come back on: don't wait for flk
				}
			}
			if e.Host() {
				host = true
			} else {
				apps[e.App] = true
			}
		}
	}
	if drop := len(f.list) - eventKeep; drop > 0 {
		f.list = append([]flk.Event(nil), f.list[drop:]...)
	}
	var cmds []tea.Cmd
	if host {
		// flk's timer found a host check changed: ask the doctor again now,
		// not at its next half minute
		// (the report shown stays until the new one is in)
		if f := m.cache[m.doctorSource().cmd]; f != nil && !f.at.IsZero() {
			f.at = m.now().Add(-time.Hour)
		}
		cmds = append(cmds, m.want(m.doctorSource()))
	}
	if len(apps) > 0 || host {
		cmds = append(cmds, m.eventsChanged(apps))
	}
	if msg.done {
		err := f.stream.Err()
		f.stream, f.alive = nil, false
		if err != nil && len(f.list) == 0 && strings.Contains(err.Error(), "events") {
			f.off = "this flk has no events (" + firstLine(err.Error()) + "): polling every " + m.opt.Refresh.String()
			return tea.Batch(cmds...)
		}
		if err != nil {
			f.err = firstLine(err.Error())
		}
		return tea.Batch(append(cmds, m.retryEvents())...)
	}
	return tea.Batch(append(cmds, readLines(f.stream, func(lines []flk.Line, done bool) tea.Msg {
		return eventChunkMsg{msg.gen, lines, done}
	}))...)
}

func (m *Model) retryEvents() tea.Cmd {
	if m.opt.Refresh <= 0 { // load once (tests): no reconnects
		return nil
	}
	gen := m.ev.gen
	return tea.Tick(eventRetry, func(time.Time) tea.Msg { return eventRetryMsg{gen} })
}

// eventsChanged reloads what live events touched: the main view now, and
// the apps' cached tab data (releases, backups, logs…) when next shown.
func (m *Model) eventsChanged(apps map[string]bool) tea.Cmd {
	for key := range m.cache {
		for app := range apps {
			if strings.Contains(key, " -a "+app+" ") || strings.HasPrefix(key, "flk -a "+app+" ") {
				if strings.HasSuffix(key, " config show --json") {
					// kept, to be read again when next asked for: a deploy's
					// confirm names the app's local hooks from it, and an
					// app's events come in while its deploy form is open
					m.cache[key].at = time.Time{}
					continue
				}
				delete(m.cache, key)
			}
		}
	}
	if src := m.diskUseSource(); src != nil {
		delete(m.cache, src.cmd)
	}
	if m.loading {
		m.reloadAgain = true
		return nil
	}
	return m.reload()
}

// eventsLive reports whether events are flowing, so polling can slow down.
func (m *Model) eventsLive() bool { return m.ev != nil && m.ev.alive }

// eventLines lists events newest first: all of them, an app's, or a
// machine's.
func (m *Model) eventLines(app, machine string, w int) []string {
	f := m.ev
	var out []string
	switch {
	case f == nil:
		return []string{styleDim.Render("starting flk events…")}
	case f.off != "":
		return wrap(f.off, w)
	case f.alive:
		out = append(out, styleDim.Render("$ "+flk.CommandLine("events", "--all", "--json", "--follow")+"  (live)"))
	default:
		out = append(out, styleWarn.Render("events stream down"+or(": "+f.err, "")+"; reconnecting, polling meanwhile"))
	}
	out = append(out, "", "")
	list, why := m.eventList()
	kind := m.eventKind()
	m.evMarks = hostMarks(list)
	n, older := 0, 0
	for i := len(list) - 1; i >= 0; i-- {
		e := list[i]
		// a boot or a shutdown (flk 0.15.0) is part of every app's and
		// machine's history: it says why theirs stopped and started
		if mark := hostMarkWords(e) != ""; mark && !eventOfKind(kind, e) {
			continue
		} else if !mark && ((app != "" && (e.App != app || e.Host())) || (machine != "" && e.Machine != machine) || !eventOfKind(kind, e)) {
			continue
		}
		if n >= eventShownMax {
			older++
			continue
		}
		ev := e
		m.addRow(tabRow{id: e.At + " " + e.Type + " " + e.App + " " + e.Machine, event: &ev}, len(out))
		out = append(out, m.eventLine(e, app == ""))
		n++
	}
	m.settleRows()
	if m.rowsOn { // the cursor's mark, now that it is settled
		for i, r := range m.tabRows {
			out[r.line] = m.rowMark(i) + out[r.line]
		}
	}
	out[2] = styleDim.Render(m.eventsHead(n, older))
	if why != "" {
		out[2] += styleWarn.Render("  (" + why + ")")
	}
	switch {
	case n == 0 && (kind != "all" || m.evSpan > 0):
		out = append(out, styleDim.Render("no such events in "+eventSpans[m.evSpan%len(eventSpans)].words))
	case n == 0:
		out = append(out, styleDim.Render("no events yet"))
	case m.rowsOn:
		hint := "enter the event whole · g go to its app or machine · l a deploy's build log · f a host problem's fix · esc back"
		if m.opt.ReadOnly {
			hint = "enter the event whole · g go to its app or machine · l a deploy's build log · esc back"
		}
		out[1] = styleDim.Render(hint)
	default:
		out[1] = styleDim.Render("i: go through them (the event whole, its build log, its app)")
	}
	return out
}

func (m *Model) eventLine(e flk.Event, withApp bool) string {
	at := e.At
	if t, err := time.Parse(time.RFC3339, e.At); err == nil {
		at = t.Local().Format("01-02 15:04:05")
		if m.now().Sub(t) < 20*time.Hour {
			at = t.Local().Format("15:04:05")
		}
	}
	if words := hostMarkWords(e); words != "" { // a line across the history
		s := fmt.Sprintf("%-8s  ", at) + styleTitle.Render("── "+words+" ──")
		if e.Machines != nil {
			verb := "to start"
			if e.Type == "host.stopping" {
				verb = "to stop"
			}
			s += styleDim.Render(fmt.Sprintf("  %s %s", plural(*e.Machines, "machine"), verb))
		}
		return s
	}
	who := ""
	if withApp {
		who = e.App
	}
	if e.Host() {
		who = "host"
	}
	if e.Machine != "" {
		name := e.Machine
		for _, a := range m.apps {
			for _, mc := range a.Machines {
				if a.Name == e.App && mc.ID == e.Machine && mc.Name != "" {
					name = mc.Name
				}
			}
		}
		who = strings.TrimPrefix(who+" / "+name, " / ")
	}
	s := fmt.Sprintf("%-8s  %s", at, eventStyle(e.Type))
	if e.Release > 0 {
		s += fmt.Sprintf(" v%d", e.Release)
	}
	if who != "" {
		s += "  " + styleDim.Render(who)
	}
	if d := oneLine(e.Detail); d != "" {
		s += "  " + d
	}
	if why := or(hostReason(e, m.evMarks), reasonWords(e)); why != "" {
		s += "  " + styleDim.Render("("+why+")") // a stop says why (flk after 0.8.0)
	}
	if e.Log != "" {
		s += styleDim.Render("  build log: " + e.Log)
	}
	return s
}

// oneLine keeps a free-text field on one entry: a detail can carry a
// tool's lines (rsync's errors after flk's), and a newline or control
// code inside a row breaks the layout.
func oneLine(s string) string {
	var parts []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(cleanLog(l)); l != "" {
			parts = append(parts, l)
		}
	}
	return strings.Join(parts, " · ")
}

// eventStyle colours a type by how it went. Every boot is one of
// created, started, updated, restarted or rolled_back; the last two
// follow a failure, so they're a warning.
func eventStyle(t string) string {
	switch {
	case eventLevel(t) == 2:
		return styleBad.Render(t)
	case eventLevel(t) == 1:
		return styleWarn.Render(t)
	case strings.HasSuffix(t, "succeeded"), strings.HasSuffix(t, "passed"), strings.HasSuffix(t, "recovered"),
		t == "machine.started", t == "machine.created", t == "machine.updated", t == "machine.resumed":
		return styleOK.Render(t)
	}
	return t
}
