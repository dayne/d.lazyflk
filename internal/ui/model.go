// Package ui is lazyflk's Bubble Tea interface. Every flk call runs as a
// tea.Cmd (in the background), never in Update or View.
package ui

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
	"github.com/dayne/d.lazyflk/internal/host"
	"github.com/dayne/d.lazyflk/internal/providers"
)

const minWidth, minHeight = 80, 24

type Options struct {
	Client *flk.Client
	Disk   func(ctx context.Context, paths []string) ([]host.Disk, error) // nil: no disk usage
	Demo   bool
	// Host runs other tools on the host (podman, systemctl...) for the
	// providers; nil: no providers.
	Host      providers.Host
	Providers []providers.Provider
	ReadOnly  bool
	NoMouse   bool          // leave the mouse to the terminal (its own selection)
	Refresh   time.Duration // 0: load once
	// AppActions reads an app's own actions; nil: its .lazyflk.toml, next
	// to its flk.toml.
	AppActions func(app, configPath string) ([]providers.AppAction, error)
	TestApps   string // run actions only on apps named this* (--test-apps flkt-)
}

type Model struct {
	opt           Options
	width, height int
	now           func() time.Time

	hc         *flk.HostContext // last good `flk context --all --json`
	raw        *flk.HostContext // the last quick (--no-host) one, before doctor's merged in
	apps       []flk.App        // hc.Apps, problems first; then the peers' (named APP@HOST)
	local      int              // how many of apps are this host's
	peers      []peer           // the other hosts, as last asked
	peersAsked bool             // they have been asked once
	err        error            // last load error, shown alongside stale data
	loading    bool

	nodes  []node
	cursor int                   // index into nodes; always a selectable node once loaded
	top    int                   // first tree line shown
	folds  map[string]foldChoice // the admin's own folds, by node key

	tabs      map[nodeKind]int // selected tab per kind of selection
	detailTop int              // detail pane scroll
	// the cursor on a tab's rows (rows.go): on or off, where, on which
	// row (by id, across redraws), whether it rides the first row, the
	// rows as the tab last drew them, and an event shown whole
	rowsOn       bool
	rowCur       int
	rowID        string
	rowTop       bool
	tabRows      []tabRow
	evKind       int         // which events the Events tabs show (eventKinds)
	evSpan       int         // and how far back (eventSpans)
	evMerged     []flk.Event // the stream's events and the span's, merged
	evMarks      []flk.Event // host.started and host.stopping of the list last drawn, oldest first
	evMergedAt   time.Time
	evMergedLen  int
	evMergedLast string
	filter       string // the tree shows what matches it; "" for all
	filterEdit   bool   // it is being typed
	filterInput  string
	rowBase      int       // the body line a tab's row part begins at, while it is built
	rowLines     []rowLine // where the rows are drawn in the detail pane, for the mouse
	eventBox     *flk.Event
	relBox       *flk.Release // a release shown whole
	cache        map[string]*fetched

	logs    *logsView  // full-screen logs, when open
	files   *filesView // a volume's files (flk files), when open
	help    bool       // help screen, when open
	helpTop int        // its scroll

	// actions (M2): at most one of menu, form, confirm is open
	menu    *menuView
	form    *formView
	confirm *confirmView
	jobs    []*job // the command log, oldest first
	jobSeq  int
	shown   *job // the job modal, when open
	cmdlog  *cmdlogView
	attach  *attachView
	palette *paletteView
	guides  *guideView
	note    string // a one-off message in the footer, cleared by the next key

	attn       bool // the Needs attention panel has focus
	attnCursor int
	attnMap    []int // per attention line: its item, or -1
	tabSpans   []tabSpan

	// mouse: where things were drawn last (see mouse.go)
	zones     []zone
	boxZones  []boxZone
	footPairs []string

	loadGen     int        // the newest context load; older answers are dropped
	ev          *eventFeed // flk events --follow (G7), nil until started
	reloadAgain bool       // an event came in during a load: load again after
	lastLoad    time.Time  // when the last full context load started
	quitting    bool       // quit once the running job ends
	quitArmed   bool       // q pressed once while a job runs
}

type contextMsg struct {
	gen   int
	hc    flk.HostContext
	quick bool // --no-host: the host part comes from doctor
	err   error
}

type tickMsg struct{}

func New(opt Options) *Model {
	return &Model{opt: opt, now: time.Now, folds: map[string]foldChoice{}, loading: true,
		tabs: map[nodeKind]int{}, cache: map[string]*fetched{}}
}

func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.load(), m.tick()}
	if m.opt.Refresh > 0 { // a live session: follow flk's events
		cmds = append(cmds, m.startEvents())
	}
	return tea.Batch(cmds...)
}

func (m *Model) load() tea.Cmd {
	m.loadGen++
	m.loading = true
	m.lastLoad = m.now()
	load, gen := m.loadContext(m.opt.Client, m.quick()), m.loadGen
	return func() tea.Msg {
		hc, quick, err := load(context.Background())
		return contextMsg{gen, hc, quick, err}
	}
}

// reload refreshes the main view now, e.g. after an action, even if a
// load is under way (its older answer is then dropped).
func (m *Model) reload() tea.Cmd { return m.load() }

func (m *Model) tick() tea.Cmd {
	if m.opt.Refresh <= 0 {
		return nil
	}
	return tea.Tick(m.opt.Refresh, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	before := m.viewKey()
	cmd := m.update(msg)
	if m.viewKey() != before {
		m.detailTop = 0
		if n, ok := m.selected(); !ok || !hasRows(n.kind, m.tabName(n)) {
			m.closeRows() // the cursor stays on rows only where there are some
		} else if m.rowsOn {
			m.rowCur, m.rowID, m.rowTop = 0, "", true
		}
	}
	return m, tea.Batch(cmd, m.sync())
}

// sync starts loading whatever the screen shows that is missing or stale.
func (m *Model) sync() tea.Cmd {
	if m.hc == nil {
		return nil
	}
	n := m.nodes[m.cursor]
	tab := m.tabName(n)
	// this host's own, whatever is selected: the header and Needs
	// attention read them
	cmds := []tea.Cmd{m.want(m.diskSource()),
		m.want(m.helpSource())} // what this flk can do (options and commands newer flks add); cached for an hour
	if m.quick() {
		cmds = append(cmds, m.want(m.doctorSource()))
	}
	if p := m.peerOf(n); p != nil && n.kind == kindPeer { // another host's tabs: loaded as that host
		m.as(*p, func() { cmds = append(cmds, m.want(m.doctorSource()), m.syncNode(node{kind: kindHost}, tab)) })
	} else {
		cmds = append(cmds, m.syncNode(n, tab))
	}
	cmds = append(cmds, m.wantProviders(), m.wantPeers(n, tab))
	return tea.Batch(cmds...)
}

// syncNode is what a selection's tab needs loaded.
func (m *Model) syncNode(n node, tab string) tea.Cmd {
	cmds := []tea.Cmd{m.want(m.tabSource(n, tab))}
	if tab == "Overview" && n.kind == kindVolume {
		cmds = append(cmds, m.want(m.configSource(m.apps[n.app].Name))) // whether its mount has discard
		if m.canDiscardLeftovers() {
			cmds = append(cmds, m.want(m.volumesSource(m.apps[n.app].Name))) // what restores kept aside
		}
	}
	if tab == "Overview" && (n.kind == kindMachine || n.kind == kindApp) && m.hc.Schema >= 1 {
		cmds = append(cmds, m.want(m.statsSource()), m.want(m.mountsSource()))
	}
	if n.kind == kindHost && tab == "Disk" && m.hc.Schema >= 1 {
		// and what can be freed, what each volume's backups hold, doctor's sum
		if !m.hasEngineStore() { // an older flk: its dry run's counts instead
			cmds = append(cmds, m.want(m.pruneLookSource()))
		}
		cmds = append(cmds, m.want(m.diskUseSource()), m.want(m.imagesSource()), m.want(m.doctorSource()),
			m.want(m.hostConfigSource())) // where the backups go: the df view shows those disks too
		for _, s := range m.hostBackupSources() {
			cmds = append(cmds, m.want(s))
		}
	}
	if viewHost == "" && n.kind == kindHost && tab == "Health" && m.ev != nil && m.ev.off == "" {
		cmds = append(cmds, m.want(m.eventsSinceSource(hostStartSpan))) // what came back at the last host start
	}
	if viewHost == "" && tab == "Events" {
		if src := m.eventSpanSource(); src != nil {
			cmds = append(cmds, m.want(src))
		}
	}
	if n.kind == kindHost && tab == "Backups" {
		for _, src := range m.backupHealthSources() {
			cmds = append(cmds, m.want(src))
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.hc != nil && m.cursor >= 0 && m.cursor < len(m.nodes) { // whether healthy apps fold depends on the height
			m.rebuild(m.nodes[m.cursor].key(m.apps))
		}
	case contextMsg:
		if msg.gen != m.loadGen {
			return nil
		}
		m.loading = false
		m.err = msg.err
		switch {
		case msg.err != nil:
		case msg.quick:
			m.raw = &msg.hc
			m.setContext(m.withHost(msg.hc))
		default:
			m.raw = nil
			m.setContext(msg.hc)
		}
		if m.reloadAgain { // an event came in while this loaded
			m.reloadAgain = false
			return m.reload()
		}
		var renew tea.Cmd
		if v := m.logs; v != nil && msg.err == nil && (v.fresh || v.renewDue()) {
			for _, a := range m.apps {
				switch {
				case a.Name != v.app:
				case v.fresh: // flk follows the new machine itself (flk 0.16.0): its name
					v.adopt(append([]flk.Machine(nil), a.Machines...))
				default: // an older flk: follow again, with the new machine
					renew = v.renewed(append([]flk.Machine(nil), a.Machines...))
				}
			}
		}
		if m.hc != nil && settingRE.MatchString(strings.Join(m.hc.NextSteps, "\n")) {
			// a step's fix is the settings form: have host.toml ready for it
			return tea.Batch(renew, m.want(m.helpSource()), m.want(m.hostConfigSource()))
		}
		return renew
	case tickMsg:
		if v := m.logs; v != nil && v.renewDue() && !m.loading {
			return tea.Batch(m.load(), m.tick()) // an older flk didn't follow the new machine: load it, then follow again
		}
		if m.loading || (m.eventsLive() && m.now().Sub(m.lastLoad) < eventBackstop) {
			return m.tick() // events say when something changes
		}
		return tea.Batch(m.load(), m.tick())
	case eventStartMsg:
		return m.eventStart(msg)
	case eventChunkMsg:
		return m.eventChunk(msg)
	case eventRetryMsg:
		if m.ev != nil && msg.gen == m.ev.gen && !m.ev.alive {
			return m.startEvents()
		}
	case fetchedMsg:
		m.gotFetched(msg)
		if msg.key == m.doctorSource().cmd && m.raw != nil {
			m.setContext(m.withHost(*m.raw))
		}
		if m.isProviderKey(msg.key) && m.hc != nil && m.cursor >= 0 {
			m.rebuild(m.nodes[m.cursor].key(m.apps))
		}
	case logStartMsg:
		if msg.v == m.logs {
			return m.logs.handleStart(msg)
		}
		if msg.stream != nil {
			msg.stream.Stop()
		}
	case logChunkMsg:
		if msg.v == m.logs {
			return m.logs.handleChunk(msg)
		}
	case jobStartMsg:
		return m.jobStarted(msg)
	case jobChunkMsg:
		return m.jobChunk(msg)
	case attachDoneMsg:
		return m.attachDone(msg)
	case editDoneMsg:
		return m.editDone(msg)
	case sendLineMsg:
		if m.looking() {
			return nil
		}
		return m.sendLine(msg)
	case tea.MouseClickMsg:
		return m.mouse(msg)
	case tea.MouseWheelMsg:
		return m.mouse(msg)
	case tea.PasteMsg:
		m.paste(msg.Content)
	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return nil
}

func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	m.note = ""
	if k != "q" && k != "ctrl+c" {
		m.quitArmed = false
	}
	typing := m.form != nil || m.confirm != nil || m.palette != nil || (m.logs != nil && (m.logs.editing || m.logs.sending))
	switch {
	case k == "ctrl+c" && m.shown != nil && m.shown.running():
		m.shown.interrupt()
		return nil
	case k == "ctrl+c":
		return m.quit()
	case m.help:
		switch k {
		case "down", "j", "pgdown", "space":
			m.helpTop += map[string]int{"down": 1, "j": 1}[k] + map[string]int{"pgdown": 10, "space": 10}[k]
		case "up", "k", "pgup":
			m.helpTop = max(m.helpTop-map[string]int{"up": 1, "k": 1, "pgup": 10}[k], 0)
		default:
			m.help = false
		}
		return nil
	case k == "?" && !typing:
		m.help, m.helpTop = true, 0
		return nil
	case m.attach != nil:
		return m.attachKey(k)
	case m.confirm != nil:
		return m.confirmKey(msg)
	case m.palette != nil:
		return m.paletteKey(msg)
	case m.form != nil:
		return m.formKey(msg)
	case m.menu != nil:
		return m.menuKey(msg)
	case m.shown != nil:
		return m.jobKey(k)
	case m.cmdlog != nil:
		return m.cmdlogKey(k)
	case m.guides != nil:
		return m.guideKey(msg)
	case m.files != nil:
		return m.filesKey(msg)
	case m.logs != nil:
		cmd, open := m.logs.key(msg, m.width-4, m.height-5)
		if !open {
			m.logs = nil
		}
		return cmd
	case m.filterEdit:
		return m.filterKey(msg)
	case m.attn:
		return m.attnKey(k)
	case m.eventBox != nil:
		return m.eventBoxKey(k)
	case m.relBox != nil:
		return m.relBoxKey(k)
	case m.rowsOn:
		if cmd, taken := m.rowsKey(k); taken {
			return cmd
		}
	}
	if m.eventsKey(k) {
		return m.sync()
	}
	switch k {
	case "i":
		m.openRows()
	case "/":
		m.openFilter()
	case "esc":
		m.clearFilter()
	case "K":
		if n, ok := m.selected(); ok && n.kind == kindApp && m.tabName(n) == "Config" {
			m.openKeyTable(m.apps[n.app].Name, "")
		}
	case "q":
		return m.quit()
	case "L":
		m.cmdlog = &cmdlogView{}
	case "enter", "x":
		return m.openMenu()
	case "a":
		if len(m.attnItems()) > 0 && m.hc != nil {
			m.attn, m.attnCursor = true, 0
		}
	case "s", "d":
		return m.shortcut(k)
	case "c":
		return m.openAttach()
	case "!":
		return m.openShell()
	case ":":
		return m.openPalette()
	case "H":
		return m.openGuides()
	case ">":
		return m.openSendLine()
	case "E":
		return m.editKey()
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "left":
		m.fold(true)
	case "right":
		m.fold(false)
	case "tab", "shift+tab":
		m.nextTab(map[string]int{"tab": 1, "shift+tab": -1}[k])
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		m.setTab(int(k[0] - '1'))
	case "pgdown", "ctrl+d":
		m.detailTop += max(m.treeHeight()-4, 1)
	case "pgup", "ctrl+u":
		m.detailTop = max(m.detailTop-max(m.treeHeight()-4, 1), 0)
	case "l":
		return m.openLogs()
	}
	return nil
}

// quit leaves, unless a job is running: then the first q warns, and the
// second interrupts it and quits once it has ended.
func (m *Model) quit() tea.Cmd {
	j := m.runningJob()
	if j == nil {
		if m.logs != nil {
			m.logs.stop()
		}
		m.stopEvents()
		return tea.Quit
	}
	if !m.quitArmed {
		m.quitArmed = true
		m.note = j.line + " is still running: press q again to interrupt it and quit"
		return nil
	}
	m.quitting = true
	if m.logs != nil {
		m.logs.stop()
	}
	j.interrupt()
	m.shown = j
	return nil
}

// shortcut runs a main-view action key: s starts or stops the selected
// machine, d deploys the selected app (or the app of a selected child).
func (m *Model) shortcut(k string) tea.Cmd {
	if m.looking() {
		m.note = "read-only: actions are off (" + m.lookWhy() + ")"
		return nil
	}
	n, ok := m.selected()
	if !ok {
		return nil
	}
	label := ""
	switch {
	case k == "s" && n.kind == kindMachine:
		label = "start"
		if mc := m.apps[n.app].Machines[n.machine]; mc.Started() {
			label = "stop"
		}
	case k == "s" && n.kind == kindApp: // flk start|stop (a6c6975): start any stopped, else stop
		a := m.apps[n.app]
		label = "stop"
		if startedCount(a) < len(a.Machines) {
			label = "start"
		}
	case k == "d" && n.kind >= kindApp && n.kind <= kindPorts:
		n = node{kind: kindApp, app: n.app}
		label = "deploy"
	default:
		return nil
	}
	t, title, _ := m.target(n)
	for _, a := range actions.For(t) {
		if a.Label == label {
			cmd := m.choose(title, a)
			if label == "deploy" { // its confirm names the app's local hooks
				cmd = tea.Batch(cmd, m.want(m.configSource(t.App.Name)), m.want(m.helpSource()))
			}
			return cmd
		}
	}
	return nil
}

// freshDeploy is the deploy action of the app a deploy form is open on,
// as what's loaded by now makes it: the form may have opened before the
// app's config was in, and the confirm names its local hooks.
func (m *Model) freshDeploy(old actions.Action) actions.Action {
	n, ok := m.selected()
	if !ok || old.Label != "deploy" || n.kind < kindApp || n.kind > kindPorts {
		return old
	}
	t, _, ok := m.target(node{kind: kindApp, app: n.app})
	if !ok {
		return old
	}
	for _, a := range actions.For(t) {
		if a.Label == old.Label && a.Key == old.Key {
			return a
		}
	}
	return old
}

// openLogs follows the logs of the selected machine, or of every machine
// of the selected app.
func (m *Model) openLogs() tea.Cmd {
	if m.hc == nil {
		return nil
	}
	n := m.nodes[m.cursor]
	if n.kind == kindProvider {
		if it := m.providerItem(n); it.Logs != nil {
			return m.openCommandLogs(*it.Logs, it.Title)
		}
		m.note = "no logs for this one"
		return nil
	}
	if n.kind < kindApp || n.kind > kindPorts {
		return nil
	}
	a := m.apps[n.app]
	sel := -1
	if n.kind == kindMachine {
		sel = n.machine
	}
	m.logs = newLogsView(m.opt.Client, a.Name, a.Machines, sel)
	m.logs.canSend = !m.looking()
	m.logs.bootWhy = "flk's command table isn't in yet: try again"
	if h, ok := m.flkHelp(); ok {
		m.logs.bootWhy = h.Needs(flk.FeatBootLog)
	}
	return m.logs.start()
}

// openSendLine follows the machine's logs with the > prompt open, so the
// answer to the line shows up right below it.
func (m *Model) openSendLine() tea.Cmd {
	if m.looking() {
		m.note = "read-only: sending to the console is off"
		return nil
	}
	a, _, ok := m.consoleMachine()
	if !ok {
		if a.Name != "" {
			m.note = "a line goes to one machine: select one"
		}
		return nil
	}
	cmd := m.openLogs()
	m.logs.openSend()
	return cmd
}

func (m *Model) viewKey() string {
	if m.hc == nil {
		return ""
	}
	n := m.nodes[m.cursor]
	return n.key(m.apps) + "#" + m.tabName(n)
}

func (m *Model) tabName(n node) string {
	names := tabNames(n.kind)
	return names[min(m.tabs[n.kind], len(names)-1)]
}

func (m *Model) nextTab(step int) {
	if m.hc == nil {
		return
	}
	k := m.nodes[m.cursor].kind
	n := len(tabNames(k))
	m.tabs[k] = (m.tabs[k] + step + n) % n
}

func (m *Model) setTab(i int) {
	if m.hc == nil {
		return
	}
	k := m.nodes[m.cursor].kind
	if i < len(tabNames(k)) {
		m.tabs[k] = i
	}
}

// setContext swaps in fresh data, keeping the selection on the same item.
func (m *Model) setContext(hc flk.HostContext) {
	key := ""
	if m.hc != nil && m.cursor < len(m.nodes) {
		key = m.nodes[m.cursor].key(m.apps)
	}
	hc.NextSteps = attentionSteps(hc) // stopped on purpose: the panel's last line, not a step
	m.hc = &hc
	m.mergeApps()
	m.rebuild(key)
}

// foldChoice is the admin's own fold of an app or a section. It holds
// while the health it was made under does: a section folded while healthy
// opens by itself when something there goes wrong.
type foldChoice struct{ folded, healthy bool }

// isFolded is whether key is folded: the admin's choice while it holds,
// else auto.
func (m *Model) isFolded(key string, healthy, auto bool) bool {
	if c, ok := m.folds[key]; ok {
		if c.healthy == healthy {
			return c.folded
		}
		delete(m.folds, key)
	}
	return auto
}

// rebuild lays out the tree and keeps the selection on key, or on what
// holds it when key is folded away. Healthy sections fold; healthy apps
// fold too when the tree wouldn't fit otherwise.
func (m *Model) rebuild(key string) {
	sections := m.providerNodes()
	auto := map[string]bool{} // healthy apps folded to fit
	filtered := strings.TrimSpace(m.filterText()) != ""
	build := func() []node {
		folded := func(a flk.App) bool {
			if filtered { // what matches may be inside: nothing stays folded
				return false
			}
			return m.isFolded("app/"+a.Name, m.appRuns(a), auto[a.Name] || m.appQuiet(a))
		}
		nodes := buildTree(m.hc, m.apps[:m.local], folded, sections...)
		return m.filterNodes(append(nodes, m.peerNodes(folded)...))
	}
	m.nodes = build()
	for i := len(m.apps) - 1; i >= 0 && !filtered && m.height > 0 && len(m.nodes) > m.treeHeight(); i-- { // from the bottom up
		if a := m.apps[i]; m.appHealthy(a) {
			auto[a.Name] = true
			m.nodes = build()
		}
	}
	m.cursor = -1
	for _, k := range []string{key, m.holderKey(key)} {
		for i, n := range m.nodes {
			if n.selectable() && n.key(m.apps) == k {
				m.cursor = i
				return
			}
		}
	}
	for _, app := range []bool{true, false} { // an app first: on another host when the filter left only that
		for i, n := range m.nodes {
			if n.selectable() && (!app || n.kind == kindApp) {
				m.cursor = i
				return
			}
		}
	}
}

func (m *Model) appHealthy(a flk.App) bool { return len(appProblems(a, m.steps())) == 0 }

// appQuiet is an app stopped on purpose with nothing else wrong: it folds
// by itself and sorts last.
func (m *Model) appQuiet(a flk.App) bool { return m.appHealthy(a) && appParked(a) }

// appRuns is the health an app's fold by hand was made under: stopping it
// on purpose (or starting it again) ends that fold, like a problem does.
func (m *Model) appRuns(a flk.App) bool { return m.appHealthy(a) && !appParked(a) }

// holderKey is the app or section a node key folds into ("" if none).
func (m *Model) holderKey(key string) string {
	kind, rest, _ := strings.Cut(key, "/")
	switch kind {
	case "machine", "volume", "ports":
		app, _, _ := strings.Cut(rest, "/")
		return "app/" + app
	case "prov":
		for i, p := range m.opt.Providers {
			items, _, _ := m.providerData(i)
			for _, it := range items {
				if it.Key == rest {
					return "section/" + p.Name()
				}
			}
		}
	}
	return ""
}

func (m *Model) move(delta int) {
	if m.hc == nil {
		return
	}
	for i := m.cursor + delta; i >= 0 && i < len(m.nodes); i += delta {
		if m.nodes[i].selectable() {
			m.cursor = i
			return
		}
	}
}

// fold folds or opens the selected app or section (or the one holding the
// selection).
func (m *Model) fold(collapse bool) {
	if m.hc == nil {
		return
	}
	n := m.nodes[m.cursor]
	var key string
	var healthy bool
	switch {
	case n.kind >= kindApp && n.kind <= kindPorts && strings.TrimSpace(m.filterText()) != "":
		m.note = "the filter keeps the apps it shows open (esc clears it)"
		return
	case n.kind >= kindApp && n.kind <= kindPorts:
		key, healthy = "app/"+m.apps[n.app].Name, m.appRuns(m.apps[n.app])
	case n.kind == kindProvider || n.kind == kindSection:
		key, healthy = "section/"+m.opt.Providers[n.prov].Name(), m.sectionHealthy(n.prov)
	default:
		return
	}
	m.folds[key] = foldChoice{folded: collapse, healthy: healthy}
	m.rebuild(key)
}

func (m *Model) View() tea.View {
	v := tea.NewView(m.Render())
	v.AltScreen = true
	v.WindowTitle = "lazyflk"
	if !m.opt.NoMouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// layout returns the inner widths of the two panes.
func (m *Model) layout() (left, right int) {
	left = min(max((m.width-3)*37/100, 24), 40)
	return left, m.width - 3 - left
}

// attnItem is one entry of Needs attention, with its fix when flk names one.
type attnItem struct {
	icon, text string
	fix        *actions.Action
	setting    string // the fix is the host settings form, led by this key
}

// settingRE finds the host setting a step says to set ("flk config set
// backup_dir=/path/to/backups": the value is a placeholder, so the fix is
// the form, not that command).
var settingRE = regexp.MustCompile(`flk config set ([a-z_]+)=`)

func (m *Model) attnItems() []attnItem {
	if m.hc == nil {
		return nil
	}
	var items []attnItem
	if m.err != nil {
		items = append(items, attnItem{icon: styleBad.Render("✘"), text: "refresh failed: " + firstLine(m.err.Error())})
	}
	// flk's kinds (next_steps_detail): what a new app still needs (setup)
	// and what only informs (info) come after the problems, and look like
	// what they are. Any other kind, and an older flk's steps, are problems.
	kind := map[string]string{}
	for _, d := range m.hc.NextStepsDetail {
		kind[d.Text] = d.Kind
	}
	rank := func(s string) int {
		switch kind[s] {
		case "setup":
			return 1
		case "info":
			return 2
		}
		return 0
	}
	steps := append([]string(nil), m.hc.NextSteps...)
	sort.SliceStable(steps, func(i, j int) bool { return rank(steps[i]) < rank(steps[j]) })
	for _, s := range steps {
		it := attnItem{icon: styleWarn.Render("!"), text: s}
		switch rank(s) {
		case 1:
			it.icon = styleKey.Render("→")
		case 2:
			it.icon = styleDim.Render("·")
		}
		if fix, ok := actions.Fix(s, m.apps); ok && (!m.opt.ReadOnly || looks(fix)) {
			it.fix = &fix
		}
		if k := settingRE.FindStringSubmatch(s); k != nil && !m.opt.ReadOnly {
			it.setting, it.fix = k[1], &actions.Action{Label: "settings: set " + k[1] + " in host.toml"}
		}
		if fix, ok := m.setupFixFor(s); ok && !m.opt.ReadOnly {
			it.fix = &fix
		}
		items = append(items, it)
	}
	items = append(items, m.peerAttention()...)
	for _, s := range m.diskWarnings() {
		items = append(items, attnItem{icon: styleWarn.Render("!"), text: s})
	}
	items = append(items, m.providerAttention()...)
	if s := m.schemaWarning(); s != "" {
		items = append(items, attnItem{icon: styleWarn.Render("!"), text: s})
	}
	return items
}

// setupFixFor is flk setup --fix as the fix of a host step it repairs
// (podman's short names, a missing firecracker or kernel): flk's hint for
// those is a shell line or plain "flk setup".
func (m *Model) setupFixFor(step string) (actions.Action, bool) {
	h, ok := m.flkHelp()
	if !ok {
		return actions.Action{}, false
	}
	for _, p := range m.hc.Host.Problems {
		if actions.SetupFixes[p.ID] && p.Label != "" && strings.Contains(step, p.Label) {
			fix, ok := actions.SetupFix(&h)
			fix.Label = "fix: flk setup --fix"
			return fix, ok
		}
	}
	return actions.Action{}, false
}

// attention is the Needs attention panel: one entry per problem, wrapped,
// capped at a few rows with a pointer to the rest. With focus it grows,
// starts at the selected entry and shows that entry's fix. What's stopped
// on purpose is one dim line at the end, not an entry.
func (m *Model) attention() (out []string) {
	if m.hc == nil {
		return nil
	}
	items := m.attnItems()
	m.attnMap = m.attnMap[:0]
	stopped := stoppedSummary(m.apps)
	if len(items) == 0 {
		s := styleOK.Render("✔") + " nothing needs attention"
		if stopped != "" {
			s += styleDim.Render(" · " + stopped)
		}
		return []string{s}
	}
	m.attnCursor = min(m.attnCursor, len(items)-1)
	limit, first := max(4, m.height/6), 0
	if m.attn {
		limit, first = max(6, m.height/4), m.attnCursor
	}
	if stopped != "" { // its line comes last, and takes no room from the problems
		defer func() {
			out = append(out, styleDim.Render("○ "+stopped))
			m.attnMap = append(m.attnMap, -1)
		}()
	}
	if first > 0 {
		out = append(out, styleDim.Render(fmt.Sprintf("… %d above", first)))
		m.attnMap = append(m.attnMap, -1)
	}
	for i := first; i < len(items); i++ {
		it := items[i]
		lines := wrap(it.text, m.width-6)
		var hint string
		if m.attn && i == m.attnCursor {
			hint = "no fix lazyflk can run: see the step"
			if it.fix != nil {
				hint = "enter: " + it.fix.Label
				if it.fix.Disabled != "" {
					hint = it.fix.Label + " (" + it.fix.Disabled + ")"
				}
			}
			hint = styleKey.Render(ansi.Truncate("→ "+hint, m.width-6, "…"))
		}
		left := len(items) - i
		room := limit - len(out)
		if left > 1 {
			room-- // keep a row for "… more"
		}
		if hint != "" {
			room--
		}
		if len(lines) > room {
			if room > 0 && (left == 1 || hint != "") {
				lines = append(lines[:room-1], ansi.Truncate(lines[room-1], m.width-7, "")+"…")
			} else {
				more := fmt.Sprintf("… %d more: flk context --all", left)
				if !m.attn {
					more += " (a: go through them)"
				}
				out = append(out, styleDim.Render(more))
				m.attnMap = append(m.attnMap, -1)
				break
			}
		}
		for range lines {
			m.attnMap = append(m.attnMap, i)
		}
		if hint != "" {
			m.attnMap = append(m.attnMap, i)
		}
		for j, l := range lines {
			switch {
			case j == 0 && hint != "":
				out = append(out, styleSelected.Render("›")+" "+l)
			case j == 0:
				out = append(out, it.icon+" "+l)
			default:
				out = append(out, "  "+l)
			}
		}
		if hint != "" {
			out = append(out, "  "+hint)
		}
	}
	return out
}

func (m *Model) attnKey(k string) tea.Cmd {
	items := m.attnItems()
	if len(items) == 0 {
		m.attn = false
		return nil
	}
	switch k {
	case "esc", "a", "q":
		m.attn = false
	case "up", "k":
		m.attnCursor = max(m.attnCursor-1, 0)
	case "down", "j":
		m.attnCursor = min(m.attnCursor+1, len(items)-1)
	case "enter", "f":
		it := items[min(m.attnCursor, len(items)-1)]
		if it.fix == nil {
			m.note = "no fix lazyflk can run for this one"
			return nil
		}
		if it.setting != "" {
			return m.openSettings(it.setting)
		}
		m.attn = false
		return m.choose("needs attention", *it.fix)
	}
	return nil
}

// openSettings opens the host settings form with key leading it. The
// form needs what host.toml has now: when that isn't loaded yet it's
// fetched, and enter again opens it.
func (m *Model) openSettings(key string) tea.Cmd {
	load := tea.Batch(m.want(m.helpSource()), m.want(m.hostConfigSource()))
	t, _, _ := m.target(node{kind: kindHost})
	act, ok := actions.HostSettings(t, key)
	switch {
	case !ok:
		m.note = "this flk has no config set: see the step"
		return load
	case act.Disabled != "":
		m.note = "loading the host's settings: enter again in a moment"
		return load
	}
	m.attn = false
	return m.choose("needs attention", act)
}

func (m *Model) treeHeight() int {
	return max(m.height-5-max(len(m.attention()), 1), 1)
}

// Render draws the whole screen as plain styled text (View wraps it).
func (m *Model) Render() string {
	if m.width < minWidth || m.height < minHeight {
		return fmt.Sprintf("lazyflk needs a %dx%d terminal (this one is %dx%d)", minWidth, minHeight, m.width, m.height)
	}
	m.zones, m.boxZones, m.footPairs = nil, nil, nil
	if m.help {
		m.addWheel(0, m.height, func(d int) { m.helpTop = max(m.helpTop+d, 0) })
		return m.helpScreen()
	}
	var base string
	switch {
	case m.shown != nil:
		base = m.jobScreen(m.shown)
	case m.cmdlog != nil:
		base = m.cmdlogScreen()
	case m.guides != nil:
		base = m.guideScreen()
	case m.files != nil:
		base = m.filesScreen()
	case m.logs != nil:
		base = m.logs.render(m.width, m.height)
		v := m.logs
		m.addWheel(2, m.height-3, func(d int) { v.scroll(d, m.width-4, m.height-5) })
	default:
		base = m.mainScreen()
	}
	var top []string
	switch {
	case m.attach != nil:
		top = m.attachBox()
	case m.confirm != nil:
		top = m.confirmBox()
	case m.palette != nil:
		top = m.paletteBox()
	case m.form != nil:
		top = m.formBox()
	case m.menu != nil:
		top = m.menuBox()
	case m.eventBox != nil:
		top = m.eventBoxLines()
	case m.relBox != nil:
		top = m.relBoxLines()
	}
	if top != nil {
		boxes := m.boxZones
		m.zones = nil // only the overlay takes clicks
		m.boxZones = boxes
		m.overlayZones(top, m.footPairs)
	}
	return overlay(base, top, m.width, m.height)
}

func (m *Model) mainScreen() string {
	lw, rw := m.layout()
	attn := m.attention()
	if len(attn) == 0 {
		attn = []string{""}
	}
	body := m.treeHeight()
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\n") }

	line("┌" + m.topRule(m.width-2) + "┐")
	left, right := m.treeLines(lw-2, body), m.detailLines(rw-2, body)
	for i := range body {
		line("│ " + fit(left[i], lw-2) + " │ " + fit(right[i], rw-2) + " │")
	}
	line("├" + rule("Needs attention", lw) + "┴" + rule("", rw) + "┤")
	for _, s := range attn {
		line("│ " + fit(s, m.width-4) + " │")
	}
	line("├" + rule("", m.width-2) + "┤")
	line("│ " + fit(m.footer(), m.width-4) + " │")
	m.mainZones(lw, body, len(attn))
	b.WriteString("└" + rule("", m.width-2) + "┘")
	return b.String()
}

func (m *Model) topRule(w int) string {
	title, short := "lazyflk ─ ", "lazyflk ─ "
	switch {
	case m.hc != nil:
		h := m.hc.Host
		if h.OK {
			title += "host ready"
		} else {
			title += "host NOT ready (" + plural(len(h.Problems), "problem") + ")"
		}
		short = title
		switch {
		case h.Address != "" && h.Address != h.LanIP:
			title += " · address " + h.Address + " (LAN " + h.LanIP + ")"
			short += " · " + h.Address
		case h.LanIP != "":
			title += " · LAN " + h.LanIP
			short += " · " + h.LanIP
		}
		if h.BootService {
			title += " · boot service ok"
			short += " · boot ok"
		} else {
			title += " · boot service missing"
			short += " · boot service missing"
		}
	case m.err != nil:
		title += "flk error"
		short = title
	default:
		title += "loading…"
		short = title
	}
	var status []string
	if j := m.runningJob(); j != nil {
		status = append(status, "⟳ "+strings.Join(j.args, " "))
	}
	if m.loading && m.hc != nil {
		status = append(status, "refreshing…")
	}
	if m.opt.ReadOnly {
		status = append(status, "read-only")
	}
	if m.opt.TestApps != "" {
		status = append(status, "test apps: "+m.opt.TestApps+"*")
	}
	if m.opt.Demo {
		status = append(status, "demo")
	}
	right := ""
	if len(status) > 0 {
		right = " " + strings.Join(status, " · ") + " "
	}
	if ansi.StringWidth(" "+title+" ") > w-ansi.StringWidth(right) {
		title = short // narrow terminals: the details are on the host's Health tab
	}
	return rule(title, w-ansi.StringWidth(right)) + right
}

func keyHints(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, styleKey.Render(pairs[i])+" "+pairs[i+1])
	}
	return strings.Join(parts, "  ")
}

func (m *Model) footer() string {
	if m.filterEdit {
		return m.filterFoot()
	}
	if m.note != "" {
		return styleWarn.Render(m.note)
	}
	return keyHints(m.footerFit()...)
}

// footerFit is footerKeys cut to the footer's width (fitPairs).
func (m *Model) footerFit() []string {
	return fitPairs(m.footerKeys(), m.width-4)
}

// fitPairs cuts key hints to w cells, dropping whole hints that don't
// fit. "? help" (which lists every key) and "esc" always stay.
func fitPairs(pairs []string, w int) []string {
	if ansi.StringWidth(keyHints(pairs...)) <= w {
		return pairs
	}
	keep := func(k string) bool { return k == "?" || k == "esc" }
	used := 0
	for i := 0; i+1 < len(pairs); i += 2 {
		if keep(pairs[i]) {
			used += ansi.StringWidth(pairs[i]+" "+pairs[i+1]) + 2
		}
	}
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		n := ansi.StringWidth(pairs[i] + " " + pairs[i+1])
		if keep(pairs[i]) {
			out = append(out, pairs[i], pairs[i+1])
			continue
		}
		if used+n+2 > w+2 {
			continue
		}
		used += n + 2
		out = append(out, pairs[i], pairs[i+1])
	}
	return out
}

// runnable is key/label pairs without the keys that change something,
// under --read-only: a footer names only what works there.
func (m *Model) runnable(pairs []string, changing ...string) []string {
	if !m.looking() {
		return pairs
	}
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		drop := false
		for _, k := range changing {
			drop = drop || pairs[i] == k
		}
		if !drop {
			out = append(out, pairs[i], pairs[i+1])
		}
	}
	return out
}

// footerKeys are the main view's key hints, as key/label pairs.
func (m *Model) footerKeys() []string {
	if m.attn {
		return []string{"↑↓", "move", "enter", "fix", "esc", "back"}
	}
	if r, ok := m.row(); ok {
		if r.event != nil {
			return m.runnable([]string{"↑↓", "move", "enter", "the event", "g", "go to it", "l", "build log", "f", "fix", "t", "kind", "b", "further back", "esc", "back", "tab", "tabs", "?", "help"}, "f")
		}
		if r.rel != nil {
			return m.runnable([]string{"↑↓", "move", "enter", "the release", "l", "build log", "r", "roll back to it", "esc", "back", "tab", "tabs", "?", "help"}, "r")
		}
		if r.bak != nil {
			return m.runnable([]string{"↑↓", "move", "t", "restore", "a", "restore as new", "v", "verify", "c", "copy", "f", "files", "esc", "back", "?", "help"}, "t", "a", "v", "c")
		}
		if r.cfg != nil {
			return []string{"↑↓", "move", "enter", "the key in flk's table", "K", "every key", "esc", "back", "tab", "tabs", "?", "help"}
		}
		return []string{"↑↓", "move", "enter", "go to the volume", "esc", "back", "tab", "tabs", "?", "help"}
	}
	keys := []string{"↑↓", "move", "tab", "tabs"}
	if m.filter != "" {
		keys = []string{"esc", "all apps", "↑↓", "move", "tab", "tabs"}
	}
	if !m.looking() {
		keys = append(keys, "enter", "actions")
		if n, ok := m.selected(); ok {
			switch {
			case n.kind == kindMachine && m.apps[n.app].Machines[n.machine].Started():
				keys = append(keys, "s", "stop")
			case n.kind == kindMachine && m.apps[n.app].Machines[n.machine].Suspended():
				keys = append(keys, "s", "resume")
			case n.kind == kindMachine:
				keys = append(keys, "s", "start")
			case n.kind == kindApp:
				keys = append(keys, "d", "deploy")
			}
		}
	}
	if m.looking() {
		keys = append(keys, "enter", "look")
	}
	keys = append(keys, "l", "logs")
	if n, ok := m.selected(); ok && hasRows(n.kind, m.tabName(n)) {
		keys = append(keys, "i", "rows")
	}
	if n, ok := m.selected(); ok && m.tabName(n) == "Events" {
		keys = append(keys, "t", "kind", "b", "further back")
	}
	if len(m.attnItems()) > 0 && m.hc != nil {
		keys = append(keys, "a", "attention")
	}
	if len(m.jobs) > 0 {
		keys = append(keys, "L", "cmd log")
	}
	return append(keys, "?", "help", "q", "quit", ":", "commands", "/", "filter", "H", "guides", "←→", "fold", "pgup/dn", "scroll")
}

// onlyHostBind reports ports all bound to the host's address, which the
// header shows.
func (m *Model) onlyHostBind(t flk.PortTable) bool {
	for _, ps := range [][]flk.Port{t.Active, t.Waiting, t.Blocked} {
		for _, p := range ps {
			if p.Bind != nil && *p.Bind != "" && *p.Bind != m.hc.Host.Address {
				return false
			}
		}
	}
	return true
}

// treeLines renders exactly h lines of tree, scrolled to keep the cursor in view.
func (m *Model) treeLines(w, h int) []string {
	out := make([]string, h)
	if m.hc == nil {
		return out
	}
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+h {
		m.top = m.cursor - h + 1
	}
	m.top = max(min(m.top, len(m.nodes)-h), 0)
	for i := range h {
		j := m.top + i
		if j >= len(m.nodes) {
			break
		}
		s := m.treeLine(m.nodes[j])
		if n := m.nodes[j]; n.kind == kindPorts && ansi.StringWidth(s) > w && m.onlyHostBind(m.apps[n.app].Ports) {
			s = "  ⇄ " + strings.Join(portKeys(m.apps[n.app].Ports, false), " ") // the address is in the header
		}
		if j == m.cursor {
			s = styleSelected.Render(fit(s, w))
		}
		out[i] = s
	}
	return out
}

// tabBar renders the tabs, windowed around the active one if they don't fit.
func tabBar(names []string, active, w int) string {
	s, _ := tabBarSpans(names, active, w)
	return s
}

// tabSpan is where a tab is drawn: cells [x0, x1) of a row of the detail
// pane (for clicks).
type tabSpan struct{ tab, row, x0, x1 int }

// tabBarSpans is tabBar, plus where each shown tab is in it.
func tabBarSpans(names []string, active, w int) (string, []tabSpan) {
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = " " + n + " "
		if i == active {
			parts[i] = styleSelected.Render(parts[i])
		}
	}
	width := func(lo, hi int) int {
		n := ansi.StringWidth(strings.Join(parts[lo:hi], ""))
		if lo > 0 {
			n++
		}
		if hi < len(parts) {
			n++
		}
		return n
	}
	lo, hi := active, active+1
	for grew := true; grew; {
		grew = false
		if hi < len(parts) && width(lo, hi+1) <= w {
			hi, grew = hi+1, true
		}
		if lo > 0 && width(lo-1, hi) <= w {
			lo, grew = lo-1, true
		}
	}
	s := strings.Join(parts[lo:hi], "")
	x := 0
	if lo > 0 {
		s, x = "‹"+s, 1
	}
	if hi < len(parts) {
		s += "›"
	}
	var spans []tabSpan
	for i := lo; i < hi; i++ {
		w := ansi.StringWidth(parts[i])
		spans = append(spans, tabSpan{tab: i, x0: x, x1: x + w})
		x += w
	}
	return s, spans
}

// detailLines renders exactly h lines of the right pane.
func (m *Model) detailLines(w, h int) []string {
	out := make([]string, h)
	var head, body []string
	switch {
	case m.hc != nil:
		n := m.nodes[m.cursor]
		title, _ := m.detail(n)
		names := tabNames(n.kind)
		active := min(m.tabs[n.kind], len(names)-1)
		title = styleTitle.Render(title)
		bar, spans := tabBarSpans(names, active, w)
		row, off := 1, 0
		if ansi.StringWidth(title)+3+ansi.StringWidth(bar) <= w {
			head = []string{title + " ─ " + bar}
			row, off = 0, ansi.StringWidth(title)+3
		} else {
			head = []string{title, bar}
		}
		m.tabSpans = m.tabSpans[:0]
		for _, sp := range spans {
			m.tabSpans = append(m.tabSpans, tabSpan{sp.tab, row, sp.x0 + off, sp.x1 + off})
		}
		m.tabRows = m.tabRows[:0]
		body = m.tabBody(n, names[active], w, h-len(head)-1)
		if names[active] != "Logs" { // the log preview fits itself to h
			body = m.wrapRows(body, w)
		}
		m.followRow(len(body), h-len(head)-1)
	case m.err != nil:
		head = []string{styleBad.Render("flk failed")}
		body = append([]string{"$ " + flk.CommandLine("context", "--all", "--json"), ""}, wrap(m.err.Error(), w)...)
	default:
		head = []string{"loading…"}
		body = []string{"$ " + flk.CommandLine("context", "--all", "--json")}
	}
	copy(out, head)
	m.rowLines = m.rowLines[:0]
	room := h - len(head) - 1
	if room <= 0 {
		return out
	}
	m.detailTop = max(min(m.detailTop, len(body)-room), 0)
	shown := body[m.detailTop:min(m.detailTop+room, len(body))]
	first, last := 0, len(shown)
	if below := len(body) - m.detailTop - room; below > 0 {
		shown = append(shown[:room-1], styleDim.Render(fmt.Sprintf("… %d more (pgdn)", below+1)))
		last = room - 1
	}
	if m.detailTop > 0 {
		shown[0] = styleDim.Render(fmt.Sprintf("… %d above (pgup)", m.detailTop+1))
		first = 1
	}
	for i, r := range m.tabRows { // the lines each row is drawn on
		end := len(body)
		if i+1 < len(m.tabRows) {
			end = m.tabRows[i+1].line
		} else {
			for l := r.line + 1; l < len(body); l++ { // the last row ends at the first empty line
				if strings.TrimSpace(ansi.Strip(body[l])) == "" {
					end = l
					break
				}
			}
		}
		for l := max(r.line, m.detailTop+first); l < min(end, m.detailTop+last); l++ {
			m.rowLines = append(m.rowLines, rowLine{y: len(head) + 1 + l - m.detailTop, row: i})
		}
	}
	copy(out[len(head)+1:], shown)
	return out
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	if strings.HasSuffix(word, "y") {
		return fmt.Sprintf("%d %sies", n, strings.TrimSuffix(word, "y"))
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

// softWrap breaks lines wider than w instead of cutting them off, so
// narrow terminals (80 columns) show everything. Continuations line up
// under a field's value, or under the line's own indent.
func softWrap(lines []string, w int) []string {
	if w < 20 {
		return lines
	}
	var out []string
	for _, l := range lines {
		if ansi.StringWidth(l) <= w {
			out = append(out, l)
			continue
		}
		indent := hangingIndent(ansi.Strip(l))
		pad := strings.Repeat(" ", indent)
		for width, prefix := w, ""; ; width, prefix = w-indent, pad {
			n := breakAt(ansi.Strip(l), width)
			out = append(out, prefix+strings.TrimRight(ansi.Truncate(l, n, ""), " "))
			l = ansi.TruncateLeft(l, n, "")
			for strings.HasPrefix(ansi.Strip(l), " ") {
				l = ansi.TruncateLeft(l, 1, "")
			}
			if ansi.StringWidth(l) == 0 {
				break
			}
			if ansi.StringWidth(l) <= w-indent {
				out = append(out, pad+l)
				break
			}
		}
	}
	return out
}

// breakAt is how many cells of plain go on a line of width w: up to its
// last space that fits, else w (a path or a long word is cut, not split
// at its hyphens).
func breakAt(plain string, w int) int {
	cells, space := 0, 0
	for _, r := range plain {
		rw := ansi.StringWidth(string(r))
		if r == ' ' {
			space = cells // the line ends before the space
		}
		if cells+rw > w {
			break
		}
		cells += rw
	}
	if space > 0 && space > w/3 {
		return space
	}
	return max(cells, 1)
}

// hangingIndent is where a wrapped line's continuations start: under a
// field's value ("label     value"), else two past its own indent.
func hangingIndent(plain string) int {
	lead := len(plain) - len(strings.TrimLeft(plain, " "))
	if lead == 0 && len(plain) > 10 && plain[9] == ' ' && plain[10] != ' ' && !strings.Contains(strings.TrimRight(plain[:9], " "), " ") {
		return 10
	}
	return min(lead+2, 12)
}

// wrap breaks plain text into lines of at most w cells, keeping its
// newlines; a word longer than w is broken across lines.
func wrap(s string, w int) []string {
	var out []string
	for _, para := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			if line != "" && ansi.StringWidth(line)+1+ansi.StringWidth(word) > w {
				out = append(out, line)
				line = ""
			}
			for w > 0 && line == "" && ansi.StringWidth(word) > w { // a path longer than the line: break it, never cut it
				out = append(out, ansi.Truncate(word, w, ""))
				word = ansi.TruncateLeft(word, w, "")
			}
			if line != "" {
				line += " "
			}
			line += word
		}
		out = append(out, line)
	}
	return out
}

// mainZones makes the main view clickable: tree rows, tabs, the detail
// pane's wheel, attention entries and the footer's keys.
func (m *Model) mainZones(lw, body, attnRows int) {
	if m.hc == nil {
		return
	}
	rightX := lw + 3
	for i := range body {
		j := m.top + i
		if j >= len(m.nodes) || !m.nodes[j].selectable() {
			continue
		}
		n := m.nodes[j]
		m.addZone(2, 2+lw-2, 1+i, func() tea.Cmd {
			if m.cursor == j && (n.kind == kindApp || n.kind == kindSection) {
				m.fold(!n.folded)
				return nil
			}
			m.cursor, m.attn = j, false
			return nil
		})
	}
	for y := 1; y <= body; y++ {
		m.zones = append(m.zones, zone{x0: 0, x1: rightX - 1, y: y, wheel: func(d int) {
			for range abs(d) {
				m.move(sign(d))
			}
		}})
		m.zones = append(m.zones, zone{x0: rightX - 1, x1: m.width, y: y, wheel: func(d int) {
			m.detailTop = max(m.detailTop+d, 0)
		}})
	}
	n := m.nodes[m.cursor]
	names := tabNames(n.kind)
	for _, t := range m.tabSpans {
		i := t.tab
		m.addZone(rightX+t.x0, rightX+t.x1, 1+t.row, func() tea.Cmd {
			if i < len(names) {
				m.tabs[n.kind] = i
			}
			return nil
		})
	}
	for _, rl := range m.rowLines {
		i := rl.row
		m.addZone(rightX, m.width-2, 1+rl.y, func() tea.Cmd { return m.clickRow(i) })
	}
	y0 := body + 2
	for i, item := range m.attnMap {
		if i >= attnRows {
			break
		}
		if item < 0 {
			continue
		}
		it := item
		m.addZone(2, m.width-2, y0+i, func() tea.Cmd {
			if m.attn && m.attnCursor == it {
				return m.attnKey("enter")
			}
			m.attn, m.attnCursor = true, it
			return nil
		})
	}
	if m.note == "" {
		m.hintZones(m.footerFit(), 2, m.height-2, m.width-2)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}
