package ui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
)

// A cursor on a tab's rows. A tab is lines that scroll; the Events tabs
// and the host's Backups tab are also lists, and `i` puts a cursor on
// their rows (esc takes it off): up and down then move it, not the
// tree's, and each tab says what its rows take.

// tabRow is one row of the tab being shown, as its builder recorded it.
type tabRow struct {
	id    string       // what keeps the cursor on it across redraws
	line  int          // its first line in the tab's body
	event *flk.Event   // an Events row
	app   string       // a Backups row: the volume's app
	vol   string       // and the volume's name
	cfg   *cfgKey      // a Config row: a key the app's file sets
	rel   *flk.Release // a Releases row
	bak   *flk.Backup  // a row of a volume's Backups
}

// hasRows reports whether a tab has rows for the cursor.
func hasRows(k nodeKind, tab string) bool {
	return tab == "Events" || (k == kindHost && tab == "Backups") || (k == kindApp && (tab == "Config" || tab == "Releases")) ||
		(k == kindVolume && tab == "Backups")
}

// rowLine is a line of the detail pane (counted from its top) that a
// row is drawn on.
type rowLine struct{ y, row int }

// clickRow is a click on a row: the cursor goes there (and comes on);
// on the row it is already on, the click is enter.
func (m *Model) clickRow(i int) tea.Cmd {
	if i >= len(m.tabRows) {
		return nil
	}
	if m.rowsOn && m.rowCur == i {
		cmd, _ := m.rowsKey("enter")
		return cmd
	}
	m.attn = false
	m.rowsOn, m.rowTop, m.rowCur, m.rowID = true, i == 0, i, m.tabRows[i].id
	return nil
}

// rowMark starts a row's first line while the cursor is on the rows.
func (m *Model) rowMark(i int) string {
	switch {
	case !m.rowsOn:
		return ""
	case i == m.rowCur:
		return styleKey.Render("›") + " "
	}
	return "  "
}

// addRow records a row that begins at the body's next line, and settles
// where the cursor is: on the row it was on, wherever that row is now.
// A cursor on the first row stays first (the newest event, as they come).
func (m *Model) addRow(r tabRow, bodyLines int) {
	r.line = bodyLines
	if m.rowsOn && !m.rowTop && r.id == m.rowID {
		m.rowCur = len(m.tabRows)
	}
	m.tabRows = append(m.tabRows, r)
}

// settleRows runs once the tab's rows are known: the cursor is kept in
// range and its row's id remembered.
func (m *Model) settleRows() {
	if !m.rowsOn || len(m.tabRows) == 0 {
		return
	}
	if m.rowTop {
		m.rowCur = 0
	}
	m.rowCur = max(min(m.rowCur, len(m.tabRows)-1), 0)
	m.rowID = m.tabRows[m.rowCur].id
}

// wrapRows soft-wraps a tab's body like softWrap does, and moves each
// row's line to where it is after the wrapping.
func (m *Model) wrapRows(body []string, w int) []string {
	var out []string
	next := 0
	for i, l := range body {
		for next < len(m.tabRows) && m.tabRows[next].line == i {
			m.tabRows[next].line = len(out)
			next++
		}
		out = append(out, softWrap([]string{l}, w)...)
	}
	return out
}

// followRow scrolls the tab so the cursor's row is in view; room is the
// lines the body has.
func (m *Model) followRow(total, room int) {
	if !m.rowsOn || len(m.tabRows) == 0 || room < 3 {
		return
	}
	first := m.tabRows[m.rowCur].line
	last := total
	if m.rowCur+1 < len(m.tabRows) {
		last = m.tabRows[m.rowCur+1].line
	}
	if m.rowCur == 0 {
		first = 0 // with the tab's heading
	}
	if first <= m.detailTop && m.detailTop > 0 {
		m.detailTop = max(first-1, 0) // a line for "… above"
	}
	if last > m.detailTop+room-1 {
		m.detailTop = min(last-(room-1), max(first-1, 0))
	}
}

// openRows puts the cursor on the tab's rows.
func (m *Model) openRows() {
	n, ok := m.selected()
	if !ok || !hasRows(n.kind, m.tabName(n)) {
		m.note = "this tab has no rows to go through (Events, an app's Releases and Config, a volume's and the host's Backups have)"
		return
	}
	m.rowsOn, m.rowCur, m.rowID, m.rowTop = true, 0, "", true
}

func (m *Model) closeRows() { m.rowsOn, m.eventBox, m.relBox = false, nil, nil }

// row is the row under the cursor, if the tab has drawn any.
func (m *Model) row() (tabRow, bool) {
	if !m.rowsOn || m.rowCur < 0 || m.rowCur >= len(m.tabRows) {
		return tabRow{}, false
	}
	return m.tabRows[m.rowCur], true
}

// rowsKey handles a key while the cursor is on a tab's rows. Keys it
// doesn't take go on to the main view's (tabs, help, the palette…).
func (m *Model) rowsKey(k string) (tea.Cmd, bool) {
	step := func(d int) {
		m.rowCur = max(min(m.rowCur+d, len(m.tabRows)-1), 0)
		m.rowTop = m.rowCur == 0
		if r, ok := m.row(); ok {
			m.rowID = r.id
		}
	}
	page := max(m.treeHeight()/3, 3)
	switch k {
	case "esc", "i", "q":
		m.closeRows()
	case "up", "k":
		step(-1)
	case "down", "j":
		step(1)
	case "pgup", "ctrl+u":
		step(-page)
	case "pgdown", "ctrl+d":
		step(page)
	case "enter", "l", "g", "f", "r", "t", "a", "v", "c":
		r, ok := m.row()
		if !ok {
			return nil, true
		}
		switch {
		case r.rel != nil:
			if k == "enter" || k == "l" || k == "r" {
				return m.releaseKey(*r.rel, k), true
			}
			return nil, false
		case r.bak != nil:
			if k == "enter" || k == "t" || k == "a" || k == "v" || k == "c" || k == "f" {
				return m.backupKey(*r.bak, k), true
			}
			return nil, false
		case k == "r" || k == "t" || k == "a" || k == "v" || k == "c":
			return nil, false // not this kind of row's: the main view's key
		}
		if r.event != nil {
			return m.eventKey(*r.event, k), true
		}
		if r.cfg != nil {
			if n, ok := m.selected(); ok && k == "enter" && r.cfg.key != nil {
				m.openKeyTable(m.apps[n.app].Name, r.cfg.key.Key)
			} else if k == "enter" {
				m.note = "flk's table has no key " + r.cfg.path
			}
			return nil, true
		}
		if k == "enter" || k == "g" {
			m.goToVolume(r.app, r.vol)
		}
	default:
		return nil, false
	}
	return nil, true
}

// goToNode moves the tree's selection to key, opening the app that
// holds it. It reports whether the node is there.
func (m *Model) goToNode(key string) bool {
	if holder := m.holderKey(key); strings.HasPrefix(holder, "app/") {
		for _, a := range m.apps {
			if "app/"+a.Name == holder {
				m.folds[holder] = foldChoice{folded: false, healthy: m.appRuns(a)}
			}
		}
	}
	m.rebuild(key)
	return m.cursor >= 0 && m.nodes[m.cursor].key(m.apps) == key
}

// goToVolume selects a volume in the tree, on its Backups tab, where its
// actions are.
func (m *Model) goToVolume(app, vol string) {
	for _, a := range m.apps {
		for _, v := range a.Volumes {
			if a.Name == app && v.Name == vol && m.goToNode("volume/"+a.Name+"/"+v.ID) {
				m.closeRows()
				for i, t := range tabNames(kindVolume) {
					if t == "Backups" {
						m.tabs[kindVolume] = i
					}
				}
				m.detailTop = 0
				return
			}
		}
	}
	m.note = app + "/" + vol + " isn't in the tree any more"
}

// eventKey is a key on an event: on its row, or in its box.
func (m *Model) eventKey(e flk.Event, k string) tea.Cmd {
	switch k {
	case "enter":
		m.eventBox = &e
	case "l":
		return m.eventBuildLog(e)
	case "g":
		m.goToEvent(e)
	case "f":
		return m.eventFix(e)
	}
	return nil
}

// eventBuildLog opens the build log a deploy's event leads to: the file
// a failed build names (log), or its release's.
func (m *Model) eventBuildLog(e flk.Event) tea.Cmd {
	switch {
	case !strings.HasPrefix(e.Type, "deploy.") || e.App == "":
		m.note = "a build log is a deploy's: this is " + e.Type
		return nil
	case !m.canBuildLog():
		m.note = "this flk has no releases log (flk 0.6.0 or later)"
		return nil
	}
	args := []string{"-a", e.App, "releases", "log"}
	what := "newest build"
	switch {
	case e.Log != "":
		args, what = append(args, e.Log), e.Log
	case e.Release > 0:
		args, what = append(args, fmt.Sprintf("v%d", e.Release)), fmt.Sprintf("v%d", e.Release)
	}
	m.eventBox = nil
	return m.openCommandLogs(actions.Command{Args: args}, "build log ─ "+e.App+" "+what)
}

// goToEvent selects the event's machine in the tree, or its app when the
// machine is gone; a host event's place is the host.
func (m *Model) goToEvent(e flk.Event) {
	keys := []string{"host"}
	if e.App != "" {
		keys = []string{"app/" + e.App}
		if e.Machine != "" {
			keys = []string{"machine/" + e.App + "/" + e.Machine, "app/" + e.App}
		}
	}
	back := ""
	if n, ok := m.selected(); ok {
		back = n.key(m.apps)
	}
	for _, key := range keys {
		if m.goToNode(key) {
			if key != back {
				m.closeRows()
				m.detailTop = 0
			} else {
				m.eventBox = nil
				m.note = "that is the one selected"
			}
			return
		}
	}
	m.rebuild(back)
	m.note = or(e.App, "it") + " isn't on this host any more"
}

// eventFix offers the fix of a host.problem's step while that step is
// still open (the same as on Needs attention).
func (m *Model) eventFix(e flk.Event) tea.Cmd {
	if e.Type != "host.problem" {
		m.note = "a fix is a host.problem's: this is " + e.Type
		return nil
	}
	// detail: "ID: STATUS: label -> fix"; the step has the label
	label := e.Detail
	if parts := strings.SplitN(e.Detail, ": ", 3); len(parts) == 3 {
		label = parts[2]
	}
	label, _, _ = strings.Cut(label, " -> ")
	for _, it := range m.attnItems() {
		if label == "" || !strings.Contains(it.text, label) {
			continue
		}
		if it.fix == nil {
			m.note = "no fix lazyflk can run for this one: see the step"
			return nil
		}
		m.eventBox = nil
		if it.setting != "" {
			return m.openSettings(it.setting)
		}
		return m.choose("needs attention", *it.fix)
	}
	m.note = "that problem isn't open any more"
	return nil
}

// eventBoxKey handles a key while an event is shown whole.
func (m *Model) eventBoxKey(k string) tea.Cmd {
	e := *m.eventBox
	switch k {
	case "esc", "enter", "q":
		m.eventBox = nil
	case "c": // the event as flk sent it, or its detail when that is all there is
		return m.copy(or(e.Raw, e.Detail))
	case "l", "g", "f":
		return m.eventKey(e, k)
	}
	return nil
}

// eventBoxLines is an event whole: when, what, about whom, its detail
// unshortened, and every other field flk sent with it.
func (m *Model) eventBoxLines() []string {
	e := *m.eventBox
	w := min(m.width-4, 100)
	inner := w - 4
	var body []string
	add := func(label, value string) {
		for i, l := range wrap(value, inner-12) {
			if i > 0 {
				label = ""
			}
			body = append(body, field(label, l))
		}
	}
	at := e.At
	if t, err := time.Parse(time.RFC3339, e.At); err == nil {
		at = t.Local().Format("2006-01-02 15:04:05.000") + styleDim.Render("  ("+span(m.now().Sub(t))+" ago; "+t.UTC().Format("15:04:05Z")+")")
	}
	body = append(body, field("at", at), field("type", eventStyle(e.Type)))
	if words := or(hostMarkWords(e), or(hostReason(e, m.evMarks), reasonWords(e))); words != "" {
		add("", words)
	}
	if e.Host() {
		add("about", "the host")
	}
	if e.App != "" {
		add("app", e.App)
	}
	if e.Machine != "" {
		add("machine", strings.TrimSpace(e.Machine+" "+m.machineName(e.App, e.Machine)))
	}
	if e.Release > 0 {
		add("release", fmt.Sprintf("v%d", e.Release))
	}
	shown := map[string]bool{"at": true, "type": true, "app": true, "machine": true, "release": true, "detail": true}
	var rest map[string]any
	if json.Unmarshal([]byte(e.Raw), &rest) == nil {
		var keys []string
		for k, v := range rest {
			if !shown[k] && v != nil {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(k, eventValue(k, rest[k]))
		}
	}
	if e.Detail != "" {
		body = append(body, "")
		for _, l := range strings.Split(e.Detail, "\n") {
			if l = strings.TrimRight(cleanLog(l), " "); l != "" {
				body = append(body, wrap(l, inner)...)
			}
		}
	}
	keys := []string{"esc", "close", "c", "copy it", "g", "go to it"}
	if strings.HasPrefix(e.Type, "deploy.") && m.canBuildLog() {
		keys = append(keys, "l", "build log")
	}
	if e.Type == "host.problem" && !m.opt.ReadOnly {
		keys = append(keys, "f", "fix")
	}
	m.footPairs = keys
	return box("event", body, hints(keys), w)
}

// hints renders key/label pairs as a footer.
func hints(pairs []string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, styleKey.Render(pairs[i])+" "+pairs[i+1])
	}
	return strings.Join(parts, "  ")
}

// eventValue is one of an event's extra fields as text: seconds and
// bytes in units, the rest as flk sent it.
func eventValue(key string, v any) string {
	n, isNum := v.(float64)
	switch {
	case isNum && (strings.HasSuffix(key, "secs") || strings.HasSuffix(key, "seconds")):
		return actions.Secs(n)
	case isNum && strings.HasSuffix(key, "bytes"):
		return fmt.Sprintf("%s (%.0f)", human(int64(n)), n)
	case isNum:
		return fmt.Sprintf("%v", n)
	}
	if s, ok := v.(string); ok {
		return ansi.Strip(cleanLog(s))
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (m *Model) machineName(app, id string) string {
	for _, a := range m.apps {
		for _, mc := range a.Machines {
			if a.Name == app && mc.ID == id {
				return mc.Name
			}
		}
	}
	return ""
}

// reasonWords says why a machine stopped, started or the like, from the
// event's reason (flk after 0.8.0; right on every machine since 0.11.1).
// "" when it has none; a reason lazyflk doesn't know is shown as flk
// sent it.
func reasonWords(e flk.Event) string {
	if e.Reason == "" || !strings.HasPrefix(e.Type, "machine.") {
		return ""
	}
	down := strings.HasSuffix(e.Type, ".stopped") || strings.HasSuffix(e.Type, ".suspended") || strings.HasSuffix(e.Type, ".paused")
	switch e.Reason {
	case "stop":
		return "someone asked: flk machine stop"
	case "start":
		return "someone asked: flk machine start"
	case "restart":
		return "flk machine restart"
	case "deploy":
		return "a deploy's roll"
	case "rollback":
		return "going back to a release"
	case "backup":
		if down {
			return "for a backup"
		}
		return "after a backup"
	case "stop-all":
		return "flk stop-all, by hand"
	case "resume":
		return "flk resume"
	case "host":
		if down {
			return "the host went down, or flk's services were restarted"
		}
		return "the host came up, or flk's services were restarted"
	case "policy":
		return "its restart policy"
	case "check": // flk 0.22.0: a check with on_failure = "restart"
		if !down { // flk's own detail says it: "restarted (check NAME kept failing)"
			if strings.Contains(e.Detail, "kept failing") {
				return ""
			}
			return "after its check restarted it"
		}
		return "its check kept failing: flk restarts it"
	case "secrets":
		return "flk secrets set"
	case "extend":
		return "flk machine extend --restart"
	case "destroy":
		return "it is being deleted"
	case "suspend":
		return "someone asked: flk machine suspend"
	}
	return "reason: " + e.Reason
}

// markRows puts the cursor's mark on each row's first line, in a tab
// part that begins at line base of the body and recorded count rows
// last; other lines move right with them.
func (m *Model) markRows(lines []string, base, count int) []string {
	m.settleRows()
	if !m.rowsOn || count == 0 {
		return lines
	}
	rows := m.tabRows[len(m.tabRows)-count:]
	first := map[int]int{}
	for i, r := range rows {
		first[r.line-base] = len(m.tabRows) - count + i
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if n, ok := first[i]; ok {
			out[i] = m.rowMark(n) + l
		} else if i >= rows[0].line-base && l != "" {
			out[i] = "  " + l
		} else {
			out[i] = l
		}
	}
	return out
}

// rowAction opens an action of the selection's menu, by its key there,
// with its form started from the row under the cursor: preset names
// fields and the value each starts with. A field that doesn't offer its
// value means the action can't take this row, and why says so.
func (m *Model) rowAction(key string, preset map[string]string, why string) tea.Cmd {
	n, ok := m.selected()
	if !ok {
		return nil
	}
	m.menu = &menuView{key: n.key(m.apps)}
	acts, title := m.menuActions()
	m.menu = nil
	for _, a := range acts {
		if a.Key != key {
			continue
		}
		for _, f := range a.Fields {
			v, has := preset[f.Name]
			offered := len(f.Choices) == 0
			for _, c := range f.Choices {
				offered = offered || c == v
			}
			if has && !offered && a.Disabled == "" {
				m.note = a.Label + ": " + why
				return nil
			}
		}
		cmd := m.choose(title, a)
		if m.form != nil {
			for name, v := range preset {
				if _, has := m.form.vals[name]; has {
					m.form.vals[name] = v
				}
			}
		}
		return cmd
	}
	m.note = "that isn't on this menu here (read-only, or not for this selection)"
	return nil
}

// releaseKey is a key on a release: on its row, or in its box.
func (m *Model) releaseKey(r flk.Release, k string) tea.Cmd {
	n, ok := m.selected()
	if !ok || n.kind != kindApp {
		return nil
	}
	app := m.apps[n.app].Name
	v := fmt.Sprintf("v%d", r.Version)
	switch k {
	case "enter":
		m.relBox = &r
	case "l":
		switch {
		case !m.canBuildLog():
			m.note = "this flk has no releases log (flk 0.6.0 or later)"
		case r.BuildLog == "":
			m.note = "flk has no build log of " + v + " (any more)"
		default:
			m.relBox = nil
			return m.openCommandLogs(actions.Command{Args: []string{"-a", app, "releases", "log", v}}, "build log ─ "+app+" "+v)
		}
	case "r":
		m.relBox = nil
		return m.rowAction("r", map[string]string{"to": v}, v+" can't be rolled back to: its image is gone, it failed, or it is the current release")
	}
	return nil
}

func (m *Model) relBoxKey(k string) tea.Cmd {
	r := *m.relBox
	switch k {
	case "esc", "enter", "q":
		m.relBox = nil
	case "l", "r":
		return m.releaseKey(r, k)
	case "c": // the command that goes back to it, for a ticket or another shell
		if line := m.rollbackLine(r); line != "" {
			return m.copy(line)
		}
		m.note = fmt.Sprintf("v%d can't be rolled back to: its image is gone, it failed, or it is the current release", r.Version)
	}
	return nil
}

// rollbackLine is the flk command that rolls the selected app back to a
// release, "" when flk wouldn't (no image kept, failed, or current).
func (m *Model) rollbackLine(r flk.Release) string {
	n, ok := m.selected()
	if !ok || n.kind != kindApp || !r.Image || r.Failed() || r.Current {
		return ""
	}
	return flk.CommandLine("-a", m.apps[n.app].Name, "releases", "rollback", fmt.Sprintf("v%d", r.Version))
}

// relBoxLines is a release whole.
func (m *Model) relBoxLines() []string {
	r := *m.relBox
	w := min(m.width-4, 100)
	inner := w - 4
	var body []string
	add := func(label, value string) {
		for i, l := range wrap(value, inner-12) {
			if i > 0 {
				label = ""
			}
			body = append(body, field(label, l))
		}
	}
	state := "pruned: its image is gone"
	switch {
	case r.Failed():
		state = styleBad.Render("failed")
		if r.FailedAt != "" {
			state += " " + when(r.FailedAt)
		}
	case r.Current:
		state = styleOK.Render("current")
	case r.Image:
		state = "kept: can be rolled back to"
	}
	add("release", fmt.Sprintf("v%d", r.Version))
	add("made", when(r.CreatedAt))
	add("by", or(r.Source, "?"))
	body = append(body, field("state", state))
	if r.RollbackOf > 0 {
		add("copies", fmt.Sprintf("v%d (a rollback)", r.RollbackOf))
	}
	if r.Tag != "" {
		add("image", r.Tag)
	}
	if r.Path != "" {
		add("rootfs", r.Path)
	}
	add("machines", fmt.Sprintf("%d on it now", r.Machines))
	if k := r.Kernel; k != nil && k.Version != "" {
		add("kernel", k.Version)
	}
	if o := r.Origin; o != nil {
		add("sent from", o.Host+":"+o.Path)
	}
	for _, b := range r.Backups {
		add("backed up", b.Volume+": "+b.File+" (before this deploy)")
	}
	add("build log", or(r.BuildLog, "none kept"))
	if r.Failure != "" {
		body = append(body, "")
		for _, l := range wrap(r.Failure, inner) {
			body = append(body, styleBad.Render(l))
		}
	}
	if len(r.Warnings) > 0 {
		body = append(body, "")
		body = append(body, imageWarningLines(r.Warnings, inner, "")...)
	}
	keys := []string{"esc", "close"}
	if r.BuildLog != "" && m.canBuildLog() {
		keys = append(keys, "l", "build log")
	}
	if !m.opt.ReadOnly && r.Image && !r.Failed() && !r.Current {
		keys = append(keys, "r", "roll back to it")
	}
	if m.rollbackLine(r) != "" { // also read-only: copying runs nothing
		keys = append(keys, "c", "copy the rollback command")
	}
	m.footPairs = keys
	return box(fmt.Sprintf("release v%d", r.Version), body, hints(keys), w)
}

// backupKey is a key on a backup's row: the volume menu's action of that
// key, its form started from this backup.
func (m *Model) backupKey(b flk.Backup, k string) tea.Cmd {
	switch k {
	case "enter":
		if m.opt.ReadOnly {
			m.note = "f its files: in " + b.File
			return nil
		}
		m.note = "t restore · a restore as new · v verify · c copy · f its files: each starts from " + b.File
		return nil
	case "f": // the files in this backup, not in the volume as it is now
		cmd := m.openFiles()
		if m.files == nil {
			return cmd
		}
		m.files.backup = b.File
		return tea.Batch(cmd, m.want(m.lsSource()))
	}
	return m.rowAction(k, map[string]string{"backup": b.File}, b.File+" isn't one it can take")
}
