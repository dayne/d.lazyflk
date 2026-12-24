package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
	"github.com/dayne/d.lazyflk/internal/host"
)

// Detail tabs per selection (SPEC 5.1). Services and Images on the host
// wait for data flk doesn't give yet (SPEC 9, 10).
func tabNames(k nodeKind) []string {
	switch k {
	case kindApp:
		return []string{"Overview", "Logs", "Events", "Ports", "Volumes", "Releases", "Secrets", "Config"}
	case kindMachine:
		return []string{"Overview", "Logs", "Events", "Record"}
	case kindHost:
		return []string{"Health", "Events", "Services", "Ports", "Disk", "Backups", "Images"}
	case kindVolume:
		return []string{"Overview", "Backups"}
	case kindPeer:
		return []string{"Health", "Events", "Services", "Ports", "Disk", "Backups", "Images"}
	}
	return []string{"Overview"}
}

const logPreview = 200 // lines the Logs tab asks for

// source is a command whose output a tab shows, cached by its command line.
type source struct {
	cmd  string // as shown to the admin, and the cache key
	ttl  time.Duration
	load func(context.Context) (any, error)
}

// fetched is a source's latest result; val stays from the last success.
type fetched struct {
	val     any
	err     error
	at      time.Time
	loading bool
}

type fetchedMsg struct {
	key string
	val any
	err error
}

func flkSource[T any](args []string, ttl time.Duration, load func(context.Context) (T, error)) *source {
	return &source{cmd: flk.CommandLine(flk.OnHost(viewHost, args)...), ttl: ttl,
		load: func(ctx context.Context) (any, error) { return load(ctx) }}
}

// textSource shows a command's output as is.
func (m *Model) textSource(args []string, ttl time.Duration) *source {
	c := m.client()
	return flkSource(args, ttl, func(ctx context.Context) (string, error) {
		out, err := c.Run(ctx, args...)
		return string(out), err
	})
}

func logArgs(app, id string) []string {
	args := []string{"-a", app, "logs"}
	if id != "" {
		args = append(args, "-i", id)
	}
	return append(args, "-n", fmt.Sprint(logPreview), "--no-tail")
}

// tabSource is what feeds a tab, or nil when the context data is enough.
func (m *Model) tabSource(n node, tab string) *source {
	c := m.client()
	switch n.kind {
	case kindApp:
		app := m.apps[n.app].Name
		switch tab {
		case "Logs":
			return m.textSource(logArgs(app, ""), 5*time.Second)
		case "Releases":
			return m.releasesSource(app)
		case "Secrets":
			return flkSource([]string{"-a", app, "secrets", "list", "--json"}, 15*time.Second,
				func(ctx context.Context) ([]flk.Secret, error) { return c.Secrets(ctx, app) })
		case "Config":
			return m.configSource(app)
		case "Volumes":
			if len(m.apps[n.app].Volumes) > 0 {
				return m.backupSource(app)
			}
		}
	case kindVolume:
		if tab == "Backups" {
			return m.backupSource(m.apps[n.app].Name)
		}
	case kindMachine:
		a := m.apps[n.app]
		id := a.Machines[n.machine].ID
		switch tab {
		case "Logs":
			return m.textSource(logArgs(a.Name, id), 5*time.Second)
		case "Record":
			return m.textSource([]string{"-a", a.Name, "machine", "status", id}, 5*time.Second)
		}
	case kindHost:
		switch tab {
		case "Health", "Services":
			return m.doctorSource()
		case "Images":
			return m.imagesSource()
		case "Ports":
			return flkSource([]string{"ports", "list", "--json"}, 5*time.Second, c.Ports)
		case "Disk":
			return m.diskSource()
		}
	}
	return nil
}

// releasesSource lists an app's releases: the Releases tab, and the
// versions roll back offers.
func (m *Model) releasesSource(app string) *source {
	c := m.client()
	return flkSource([]string{"-a", app, "releases", "--json"}, 15*time.Second,
		func(ctx context.Context) ([]flk.Release, error) { return c.Releases(ctx, app) })
}

// hostConfigSource is host.toml's settings, for the host menu's form.
func (m *Model) hostConfigSource() *source {
	return flkSource([]string{"config", "show", "--host"}, 5*time.Second, m.client().HostConfig)
}

// releases is an app's releases if loaded, else nil.
// configSource is an app's config as flk reads it (flk config show).
func (m *Model) configSource(app string) *source {
	return m.textSource([]string{"-a", app, "config", "show", "--json"}, 15*time.Second)
}

// localHooks are the app's [deploy] local_before / local_after, from its
// config show; nil while that isn't in (or couldn't be read).
func (m *Model) localHooks(app string) *actions.LocalHooks {
	f := m.cache[m.configSource(app).cmd]
	if f == nil {
		return nil
	}
	text, _ := f.val.(string)
	var cs flk.ConfigShow
	if text == "" || json.Unmarshal([]byte(text), &cs) != nil {
		return nil
	}
	return &actions.LocalHooks{Before: commandText(cs.LocalBefore), After: commandText(cs.LocalAfter)}
}

func (m *Model) releases(app string) []flk.Release {
	if f := m.cache[m.releasesSource(app).cmd]; f != nil {
		r, _ := f.val.([]flk.Release)
		return r
	}
	return nil
}

// backupSource lists an app's volume backups (flk volumes backups).
func (m *Model) backupSource(app string) *source {
	c := m.client()
	return flkSource([]string{"-a", app, "volumes", "backups", "--json"}, 30*time.Second,
		func(ctx context.Context) ([]flk.Backup, error) { return c.Backups(ctx, app) })
}

// allBackupsSource lists every app's backups in one call (flk volumes
// backups --all, flk 0.19.0): what the host's tabs read.
func (m *Model) allBackupsSource() *source {
	c := m.client()
	return flkSource([]string{"volumes", "backups", "--all", "--json"}, 30*time.Second,
		func(ctx context.Context) ([]flk.Backup, error) { return c.AllBackups(ctx) })
}

// hasAllBackups reports a flk with volumes backups --all.
func (m *Model) hasAllBackups() bool {
	h, ok := m.flkHelp()
	return ok && h.HasOption([]string{"volumes", "backups"}, "--all")
}

// hostBackupSources is the backups of every app, for the host's tabs:
// one call where flk has it, else one per app with volumes.
func (m *Model) hostBackupSources() []*source {
	if m.hasAllBackups() {
		return []*source{m.allBackupsSource()}
	}
	var out []*source
	for _, a := range m.apps[:m.local] {
		if len(a.Volumes) > 0 {
			out = append(out, m.backupSource(a.Name))
		}
	}
	return out
}

// hostBackups is backups for the host's tabs: an app's rows of the one
// call (never nil once it is loaded: an app without backups has no row).
func (m *Model) hostBackups(app string) ([]flk.Backup, string) {
	if !m.hasAllBackups() {
		return m.backups(app)
	}
	f := m.cache[m.allBackupsSource().cmd]
	if f == nil {
		return nil, ""
	}
	if all, ok := f.val.([]flk.Backup); ok && all != nil {
		mine := []flk.Backup{}
		for _, b := range all {
			if b.App == app {
				mine = append(mine, b)
			}
		}
		return mine, ""
	}
	if f.err != nil {
		return nil, "can't list backups: " + firstLine(f.err.Error())
	}
	return nil, ""
}

// volumesSource is an app's volumes as `flk volumes list` gives them:
// with what the context leaves out, the images restores kept aside (flk
// 0.14.0).
func (m *Model) volumesSource(app string) *source {
	c := m.client()
	return flkSource([]string{"-a", app, "volumes", "list", "--json"}, 30*time.Second,
		func(ctx context.Context) ([]flk.Volume, error) { return c.Volumes(ctx, app) })
}

// canDiscardLeftovers reports whether this flk lists and deletes what
// restores kept aside (flk 0.14.0).
func (m *Model) canDiscardLeftovers() bool {
	h, ok := m.flkHelp()
	return ok && h.HasOption([]string{"volumes", "restore"}, "--discard-previous")
}

// leftovers are the images restores of an app's volume kept aside, nil
// when there are none or the list isn't loaded.
func (m *Model) leftovers(app, volID string) []flk.RestoreLeftover {
	if f := m.cache[m.volumesSource(app).cmd]; f != nil {
		vols, _ := f.val.([]flk.Volume)
		for _, v := range vols {
			if v.ID == volID {
				return v.RestoreLeftovers
			}
		}
	}
	return nil
}

// backups is an app's backups if loaded (nil if not), or why they can't be.
func (m *Model) backups(app string) ([]flk.Backup, string) {
	f := m.cache[m.backupSource(app).cmd]
	if f == nil {
		return nil, ""
	}
	if b, ok := f.val.([]flk.Backup); ok && b != nil {
		return b, ""
	}
	if f.err != nil {
		return nil, "can't list backups: " + firstLine(f.err.Error())
	}
	return nil, ""
}

// diskSource is df over flk's state dir and every volume's directory.
func (m *Model) diskSource() *source {
	if viewHost != "" { // df runs on this host: another's Disk tab is flk's own sizes
		return m.diskUseSource()
	}
	if m.opt.Disk == nil || m.hc == nil {
		return nil
	}
	paths := m.hc.MountDirs
	if len(paths) == 0 && m.hc.Flk.StateDir != "" {
		paths = []string{m.hc.Flk.StateDir}
	}
	if len(paths) == 0 {
		return nil
	}
	// and where the backups and their copies go (host.toml), once the
	// Disk tab has read it: they fill a disk of their own
	if f := m.cache[m.hostConfigSource().cmd]; f != nil {
		if hc, ok := f.val.(flk.HostConfig); ok {
			paths = append([]string(nil), paths...)
			for _, key := range []string{"backup_dir", "backup_copy_to"} {
				dir := hc.Value(key)
				if !strings.HasPrefix(dir, "/") { // unset, or a copy on another host (HOST:DIR)
					continue
				}
				known := false
				for _, p := range paths {
					known = known || p == dir
				}
				if !known {
					paths = append(paths, dir)
				}
			}
		}
	}
	disk := m.opt.Disk
	return &source{cmd: strings.Join(host.DFArgs(paths), " "), ttl: 30 * time.Second,
		load: func(ctx context.Context) (any, error) {
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			return disk(ctx, paths)
		}}
}

// want starts loading a source unless it's fresh or already loading.
func (m *Model) want(src *source) tea.Cmd {
	if src == nil {
		return nil
	}
	f := m.cache[src.cmd]
	if f == nil {
		f = &fetched{}
		m.cache[src.cmd] = f
	}
	if f.loading || (!f.at.IsZero() && m.now().Sub(f.at) < src.ttl) {
		return nil
	}
	f.loading = true
	key, load := src.cmd, src.load
	return func() tea.Msg {
		v, err := load(context.Background())
		return fetchedMsg{key, v, err}
	}
}

func (m *Model) gotFetched(msg fetchedMsg) {
	f := m.cache[msg.key]
	if f == nil {
		return
	}
	f.loading, f.at, f.err = false, m.now(), msg.err
	if msg.err == nil {
		f.val = msg.val
		if list, ok := msg.val.([]flk.PeerContext); ok {
			m.gotPeers(list)
		}
	}
}

// tabBody renders a tab's lines, scrolled by the caller.
func (m *Model) tabBody(n node, tab string, w, h int) []string {
	if n.kind == kindProvider {
		_, lines := m.providerDetail(n, w)
		return lines
	}
	if n.kind == kindSection {
		_, lines := m.sectionDetail(n, w)
		return lines
	}
	if p := m.peerOf(n); p != nil { // another host: its context, and its events read there
		switch {
		case n.kind == kindPeer && tab == "Events":
			return m.peerEventLines(*p, "", "", w)
		case n.kind == kindPeer && tab == "Health":
			return m.peerHealth(*p, w)
		case n.kind == kindPeer: // the host's tabs, drawn as that host
			out := []string{styleBad.Render("can't be asked: " + firstLine(p.why))}
			m.as(*p, func() { out = m.tabBody(node{kind: kindHost}, tab, w, h) })
			return out
		case tab == "Events" && n.kind == kindMachine:
			a := m.apps[n.app]
			return m.peerEventLines(*p, a.Name, a.Machines[n.machine].ID, w)
		case tab == "Events":
			return m.peerEventLines(*p, m.apps[n.app].Name, "", w)
		}
	}
	if tab == "Events" { // from the events stream, not a command per tab
		switch n.kind {
		case kindApp:
			return m.eventLines(m.apps[n.app].Name, "", w)
		case kindMachine:
			a := m.apps[n.app]
			return m.eventLines(a.Name, a.Machines[n.machine].ID, w)
		}
		return m.eventLines("", "", w)
	}
	if n.kind == kindHost && tab == "Backups" { // from every app's backups, not one command
		return m.backupHealthLines(w)
	}
	src := m.tabSource(n, tab)
	if src == nil {
		if n.kind == kindHost && tab == "Disk" {
			return []string{styleDim.Render("disk usage needs flk's directories (loading…)")}
		}
		return m.contextTab(n, tab)
	}
	var out []string
	for _, l := range wrapIndent("$ "+src.cmd, w) {
		out = append(out, styleDim.Render(l))
	}
	f := m.cache[src.cmd]
	switch {
	case f == nil || (f.val == nil && f.err == nil):
		return append(out, "", styleDim.Render("loading…"))
	case f.err != nil:
		out = append(out, "")
		for _, l := range wrap(f.err.Error(), w) {
			out = append(out, styleBad.Render(l))
		}
		if f.val == nil {
			if tab == "Volumes" { // the volumes still show, without backups
				return append(append(out, ""), m.appVolumeLines(m.apps[n.app], nil)...)
			}
			return out
		}
		out = append(out, styleDim.Render("(showing the last good result)"))
	}
	out = append(out, "")
	switch v := f.val.(type) {
	case string:
		switch tab {
		case "Logs":
			return append(out, m.logPreview(v, h-len(out))...)
		case "Config":
			if !m.looking() {
				out = append(out, styleDim.Render("E edits flk.toml in your editor; d deploys it"), "")
			}
			return append(out, m.configTab(v, w, len(out))...)
		}
		return append(out, strings.Split(strings.TrimRight(cleanText(v), "\n"), "\n")...)
	case []flk.Release:
		m.rowBase = len(out)
		return append(out, m.releaseLines(m.apps[n.app], v, w)...)
	case []flk.Secret:
		return append(out, secretLines(v)...)
	case []flk.Backup:
		a := m.apps[n.app]
		if n.kind == kindVolume {
			base := len(out)
			lines := backupRows(a.Volumes[n.volume], v, func(b flk.Backup, line int) {
				m.addRow(tabRow{id: "backup " + b.File, bak: &b}, base+line)
			})
			lines = m.markRows(lines, base, len(volumeBackups(a.Volumes[n.volume], v)))
			if m.rowsOn && len(lines) > 0 && m.looking() {
				lines[len(lines)-1] = styleDim.Render("f its files: in the backup under the cursor · esc back")
			} else if m.rowsOn && len(lines) > 0 {
				lines[len(lines)-1] = styleDim.Render("t restore · a restore as new · v verify · c copy · f its files: from the backup under the cursor · esc back")
			}
			return append(out, lines...)
		}
		return append(out, m.appVolumeLines(a, v)...)
	case flk.Doctor:
		if tab == "Services" {
			return append(out, serviceLines(v.Services, w)...)
		}
		out = append(append(out, m.hostOverview()...), "")
		return append(append(out, m.hostStartLines(w)...), doctorLines(v, w)...)
	case []flk.Image:
		return append(out, imageLines(v)...)
	case flk.PortsList:
		return append(out, m.hostPortLines(v)...)
	case flk.DiskUse: // another host's Disk tab
		out = append(out, m.diskUseLines(v, w)...)
		out = append(out, "")
		for _, l := range wrap("How full its filesystems are isn't shown: df is read on the host lazyflk runs on. ssh -t "+viewHost+" lazyflk shows it.", w) {
			out = append(out, styleDim.Render(l))
		}
		return out
	case []host.Disk:
		out = append(out, diskLines(v)...)
		if f := m.cache[m.diskUseSource().cmd]; f != nil {
			out = append(out, "", styleDim.Render("$ "+m.diskUseSource().cmd))
			if du, ok := f.val.(flk.DiskUse); ok {
				out = append(out, m.diskUseLines(du, w)...)
			} else if f.err != nil {
				out = append(out, styleDim.Render("flk disk failed (needs flk with G8): "+firstLine(f.err.Error())))
			}
		}
		return out
	}
	return out
}

func cleanText(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = cleanLog(l)
	}
	return strings.Join(lines, "\n")
}

// logPreview is the last h lines of `flk logs`, styled like the log view.
func (m *Model) logPreview(out string, h int) []string {
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		lines = append(lines, classifyLog(flk.Line{Text: l}, func(id string) string { return id }).styled())
	}
	if len(lines) > h-1 {
		lines = lines[len(lines)-(h-1):]
	}
	return append(lines, styleDim.Render("l: follow, search, wrap (full screen)"))
}

// contextTab renders tabs fed by `flk context --all --json` alone.
func (m *Model) contextTab(n node, tab string) []string {
	switch {
	case n.kind == kindApp && tab == "Ports":
		return m.appPortLines(m.apps[n.app])
	case n.kind == kindApp && tab == "Volumes":
		return m.appVolumeLines(m.apps[n.app], nil)
	}
	_, lines := m.detail(n)
	return lines
}

func (m *Model) appPortLines(a flk.App) []string {
	var out []string
	for _, mc := range a.Machines {
		for _, p := range mc.Ports {
			out = append(out, fmt.Sprintf("%s/%d → %s", p.Proto, p.Port, forwardedTo(a.Ports, mc, p)),
				styleDim.Render(fmt.Sprintf("  %s %s:%d", or(mc.Name, mc.ID), mc.IP, p.InternalPort)))
		}
	}
	if len(out) == 0 {
		out = append(out, styleDim.Render("no [[services.ports]] in this app's config"))
	}
	ips := []string{}
	for _, mc := range a.Machines {
		if mc.IP != "" && mc.InternalPort != 0 {
			ips = append(ips, fmt.Sprintf("%s:%d", mc.IP, mc.InternalPort))
		}
	}
	if len(ips) > 0 {
		from := "from this host: "
		if a.Peer != "" {
			from = "from " + a.Peer + " itself: "
		}
		out = append(out, "", styleDim.Render(from+strings.Join(ips, " ")))
	}
	return out
}

// appVolumeLines lists an app's volumes, each with its latest backup
// when the backups are known.
func (m *Model) appVolumeLines(a flk.App, backups []flk.Backup) []string {
	if len(a.Volumes) == 0 {
		return []string{styleDim.Render("no volumes")}
	}
	var out []string
	for _, v := range a.Volumes {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, styleTitle.Render(v.Name)+fmt.Sprintf(" %dGB", v.SizeGB)+externalNote(v, m.hc.Flk.StateDir))
		for _, l := range m.volumeOverview(a, v)[1:] {
			out = append(out, "  "+l)
		}
		if backups != nil {
			mine := volumeBackups(v, backups)
			if len(mine) == 0 {
				out = append(out, "  "+field("backup", styleWarn.Render("none yet")))
			} else {
				out = append(out, "  "+field("backup", fmt.Sprintf("%s (%s, %d kept)", when(mine[0].CreatedAt), checkText(mine[0]), len(mine))))
				if vt := verifyText(mine[0]); vt != "" {
					out = append(out, "  "+field("", vt))
				}
			}
		}
	}
	if backups != nil {
		out = append(out, "", styleDim.Render("enter on a volume: back up, restore, extend"))
	}
	return out
}

func volumeBackups(v flk.Volume, all []flk.Backup) []flk.Backup {
	var out []flk.Backup
	for _, b := range all {
		if b.VolumeID == v.ID || (b.VolumeID == "" && b.Volume == v.Name) {
			out = append(out, b)
		}
	}
	return out
}

func checkText(b flk.Backup) string {
	switch b.Check {
	case "clean":
		if b.Journal {
			return styleOK.Render("checked clean") + " (journal replayed)"
		}
		return styleOK.Render("checked clean")
	case "repaired":
		return styleWarn.Render("repaired")
	case "errors":
		return styleBad.Render("has errors")
	}
	return or(b.Check, "unchecked")
}

// verifyText is a backup's last flk volumes verify, or "" if it has none.
func verifyText(b flk.Backup) string {
	var s string
	switch b.Verify {
	case "":
		return ""
	case "clean":
		s = styleOK.Render("verified clean")
	case "errors":
		s = styleBad.Render("verify found errors")
	case "hook_failed":
		s = styleBad.Render("verify hook failed")
	default:
		s = styleWarn.Render("verify: " + b.Verify)
	}
	s += " " + when(b.VerifiedAt)
	if b.VerifyDetail != "" && b.Verify != "clean" {
		s += ": " + b.VerifyDetail
	}
	return s
}

// copyText is a backup's copy at one destination.
func copyText(c flk.BackupCopy) string {
	if !c.OK {
		return styleBad.Render("copy to "+c.To+" failed") + " " + when(c.At) + ": " + or(c.Error, "?")
	}
	if c.PrunedAt != "" { // was there; isn't any more
		return styleDim.Render("no copy at " + c.To + " any more: pruned there " + when(c.PrunedAt))
	}
	return styleOK.Render("copied") + " to " + c.To + " " + when(c.At)
}

// backupLines lists one volume's backups, newest first.
// tookText is how long a backup took and, where flk measured it (0.12.0),
// how much of that the machine waited: stopped, paused, or copied live.
func tookText(b flk.Backup) string {
	if b.WindowSeconds == nil {
		return fmt.Sprintf("took %.0fs", b.Seconds)
	}
	return fmt.Sprintf("%s %s of %s", actions.WaitWord(b.Mode), actions.Secs(*b.WindowSeconds), actions.Secs(b.Seconds))
}

func backupLines(v flk.Volume, all []flk.Backup) []string { return backupRows(v, all, nil) }

// backupRows is backupLines; row hears of each backup and the line it
// begins at.
func backupRows(v flk.Volume, all []flk.Backup, row func(b flk.Backup, line int)) []string {
	mine := volumeBackups(v, all)
	if len(mine) == 0 && v.NoBackup { // flk 0.23.0
		return []string{styleDim.Render("no backups of " + v.Name + ", on purpose: the app's flk.toml names it in [flk.backup] none (enter: back it up anyway)")}
	}
	if len(mine) == 0 {
		return []string{styleDim.Render("no backups of " + v.Name + " yet (enter: back up)")}
	}
	var out []string
	for i, b := range mine {
		if i > 0 {
			out = append(out, "")
		}
		how := "mode " + or(b.Mode, "?")
		switch {
		case b.Reason == "before_deploy":
			how += fmt.Sprintf(" · before deploying v%d, from v%d", b.ForRelease, b.Release)
		case b.Release > 0:
			how += fmt.Sprintf(" · release v%d", b.Release)
		}
		if row != nil {
			row(b, len(out))
		}
		out = append(out, styleTitle.Render(b.File),
			fmt.Sprintf("  %s · %s used · %s", when(b.CreatedAt), host.Human(b.BytesUsed/1024), checkText(b)),
			styleDim.Render(fmt.Sprintf("  %s · %s", how, tookText(b))))
		if b.TrimmedBytes != nil && *b.TrimmedBytes > 0 { // flk 0.13.0, a volume mounted with discard
			out = append(out, styleDim.Render("  gave "+human(*b.TrimmedBytes)+" back to the host first (deleted files' blocks)"))
		}
		switch { // flk 0.10.0: why it stays
		case b.KeptAs == nil:
		case len(b.KeptAs) == 0:
			out = append(out, "  "+styleWarn.Render("not kept: it goes at the next backup")+styleDim.Render(" (beyond keep, and no day or week holds it)"))
		default:
			out = append(out, styleDim.Render("  kept as "+strings.Join(b.KeptAs, ", ")))
		}
		if b.CheckedAt != "" { // a later backup --if-changed found nothing new since
			s := "  " + styleOK.Render("current as of "+when(b.CheckedAt))
			if b.CheckedDetail != "" {
				s += styleDim.Render(": " + oneLine(b.CheckedDetail))
			}
			out = append(out, s)
		}
		if v := verifyText(b); v != "" {
			out = append(out, "  "+v)
		}
		for _, c := range b.Copies {
			out = append(out, "  "+copyText(c))
		}
	}
	out = append(out, "", styleDim.Render("enter: verify, copy, restore (machine stopped), or restore as a new volume (nothing stops) · i: pick the backup first"))
	return out
}

func (m *Model) releaseLines(a flk.App, rels []flk.Release, w int) []string {
	running := map[int][]string{}
	for _, mc := range a.Machines {
		running[mc.Release] = append(running[mc.Release], or(mc.Name, mc.ID))
	}
	current := 0
	if a.Release != nil {
		current = a.Release.Version
	}
	sorted := append([]flk.Release(nil), rels...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Version > sorted[j].Version })
	kept := 0
	currentKernel := ""
	for _, r := range sorted {
		if r.Version == current && r.Kernel != nil {
			currentKernel = r.Kernel.SHA256
		}
	}
	var out []string
	base := m.rowBase
	m.rowBase = 0
	for _, r := range sorted {
		rel := r
		m.addRow(tabRow{id: fmt.Sprintf("release %d", r.Version), rel: &rel}, base+len(out))
		s := fmt.Sprintf("v%-3d %s  %s", r.Version, when(r.CreatedAt), or(r.Source, "?"))
		switch {
		case r.Failed():
			s += styleBad.Render("  failed")
		case r.Version == current:
			s = styleTitle.Render(s) + styleOK.Render("  current")
		case r.Image:
			s += styleDim.Render("  kept")
			kept++
		default:
			s = styleDim.Render(s + "  pruned")
		}
		out = append(out, s)
		if r.Failed() {
			for _, l := range wrap(r.Failure, w-5) {
				out = append(out, "     "+styleBad.Render(l))
			}
		}
		switch {
		case len(r.Warnings) > 0 && r.Version == current:
			out = append(out, imageWarningLines(r.Warnings, w-5, "     ")...)
		case len(r.Warnings) > 0:
			out = append(out, styleDim.Render("     "+plural(len(r.Warnings), "image warning")))
		}
		if r.BuildLog != "" && (r.Failed() || r.Version == current) {
			out = append(out, styleDim.Render("     build log: "+r.BuildLog))
		}
		if o := r.Origin; o != nil { // sent from another host (flk 0.8.0)
			from := "     sent from " + o.Host + ":" + o.Path
			if o.Commit != "" {
				c := o.Commit
				if len(c) > 10 {
					c = c[:10]
				}
				from += " at " + c
				if o.Dirty {
					from += ", with uncommitted changes"
				}
			}
			out = append(out, styleDim.Render(from))
		}
		// its guest kernel (flk 0.7.0): on the current release, and where
		// an older one differs from it
		if k := r.Kernel; k != nil && k.Version != "" && (r.Version == current || currentKernel == "" || k.SHA256 != currentKernel) {
			out = append(out, styleDim.Render("     kernel "+k.Version))
		}
		if names := running[r.Version]; len(names) > 0 {
			out = append(out, styleDim.Render("     on "+strings.Join(names, ", ")))
		}
		if len(r.Backups) > 0 {
			var vols []string
			for _, b := range r.Backups {
				vols = append(vols, b.Volume)
			}
			out = append(out, styleDim.Render("     backed up first: "+strings.Join(vols, ", ")+" (before_deploy)"))
		}
	}
	if len(out) == 0 {
		return append(out, styleDim.Render("no releases yet: flk deploy"))
	}
	out = m.markRows(out, base, len(sorted))
	switch {
	case m.rowsOn:
		hint := "enter the release whole · l its build log · r roll back to it · esc back"
		if m.looking() {
			hint = "enter the release whole · l its build log · esc back"
		}
		out = append(out, "", styleDim.Render(hint))
	case kept > 0 && m.looking():
		out = append(out, "", styleDim.Render("kept: its image is there · pruned: its image is gone · i: go through them"))
	case kept > 0:
		out = append(out, "", styleDim.Render("kept: can be rolled back to (enter, r) · pruned: its image is gone · i: go through them"))
	default:
		out = append(out, "", styleDim.Render("i: go through them (a release whole, its build log)"))
	}
	return out
}

// imageWarningLines are flk's findings about an image (flk 8947c87), each
// with its fix under it, wrapped to w and indented.
func imageWarningLines(ws []flk.ImageWarning, w int, indent string) []string {
	var out []string
	for _, iw := range ws {
		for i, l := range wrap(iw.Message, w-2) {
			if i == 0 {
				out = append(out, indent+styleWarn.Render("⚠ ")+l)
			} else {
				out = append(out, indent+"  "+l)
			}
		}
		if iw.Fix != "" {
			for _, l := range wrap("fix: "+iw.Fix, w-2) {
				out = append(out, indent+"  "+styleDim.Render(l))
			}
		}
	}
	return out
}

// configLines is `flk config show --json`: its warnings and checks up
// top, then the JSON as flk printed it.
// configTab is the Config tab: what flk makes of the file (configLines'
// summary), the keys the file sets with flk's word on each, then flk's
// output as it printed it. base is the lines the tab has above it.
func (m *Model) configTab(text string, w, base int) []string {
	lines := configLines(text, w)
	var cs flk.ConfigShow
	if json.Unmarshal([]byte(text), &cs) != nil {
		return lines
	}
	// the summary ends at its blank line; the keys go between it and the JSON
	cut := 0
	raw := strings.Split(strings.TrimRight(cleanText(text), "\n"), "\n")
	if n := len(lines) - len(raw); n > 0 {
		cut = n
	}
	keys := m.configKeyLines(cs, w, base+cut)
	if keys == nil {
		return lines
	}
	out := append(append([]string(nil), lines[:cut]...), keys...)
	return append(append(out, styleDim.Render("as flk printed it:")), lines[cut:]...)
}

func configLines(text string, w int) []string {
	var cs flk.ConfigShow
	var out []string
	if json.Unmarshal([]byte(text), &cs) == nil {
		for _, warn := range cs.Warnings {
			for i, l := range wrap(warn, w-2) {
				if i == 0 {
					out = append(out, styleWarn.Render("! ")+l)
				} else {
					out = append(out, "  "+l)
				}
			}
		}
		if len(cs.ImageWarnings) > 0 { // the current release's image
			out = append(out, imageWarningLines(cs.ImageWarnings, w, "")...)
		}
		for i, c := range cs.MachineConfig.Checks {
			label := ""
			if i == 0 {
				label = "checks"
			}
			out = append(out, field(label, checkLine(c)))
		}
		if len(cs.MachineConfig.Checks) == 0 {
			out = append(out, field("checks", styleDim.Render("none: deploy waits up to 30s for internal_port")))
		}
		for _, h := range []struct {
			name, when string
			cmd        any
		}{{"preflight", "before anything changes", cs.Preflight}, {"before_roll", "after the build, before the first machine", cs.BeforeRoll}} {
			if cmd := commandText(h.cmd); cmd != "" {
				out = append(out, field("deploy", h.name+": "+cmd+styleDim.Render(" ("+h.when+"; a failure stops the deploy)")))
			}
		}
		// the host flk deploy is typed at: for a deploy from lazyflk, this one
		if cmd := commandText(cs.LocalBefore); cmd != "" {
			out = append(out, field("deploy", "local_before: "+cmd+styleDim.Render(" (on the host flk deploy is typed at, first; a failure stops the deploy)")))
		}
		if cmd := commandText(cs.LocalAfter); cmd != "" {
			out = append(out, field("deploy", "local_after: "+cmd+styleDim.Render(" (on that host, once the deploy is over, however it ended)")))
		}
		if mb := cs.MachineConfig.LogMaxMB; mb != nil {
			out = append(out, field("log", fmt.Sprintf("console.log up to %.0fMB before it rotates ([flk] log_max_mb)", *mb)))
		}
		if ih := cs.MachineConfig.InternalHosts; ih != nil {
			v := styleDim.Render("off: [flk] internal_hosts = true for APP.internal names")
			if *ih {
				v = "on: machines reach each other as APP.internal (in /etc/hosts, after a deploy)"
			}
			out = append(out, field("internal", v))
		}
		if hs := cs.MachineConfig.OnHostStop; hs != nil {
			v := styleDim.Render("stop: when the host goes down its machines stop, and boot again after ([flk] on_host_stop = \"suspend\" keeps what is in memory)")
			if *hs == "suspend" {
				v = "suspend: when the host goes down their memory goes to disk, and they go on where they were after ([flk] on_host_stop)"
			} else if *hs != "stop" {
				v = *hs + " ([flk] on_host_stop)"
			}
			out = append(out, field("host stop", v))
		}
		if cmd := commandText(cs.BeforeHostStop); cmd != "" {
			out = append(out, field("reboot?", cmd+styleDim.Render(" (what safe to reboot? on the host's menu asks; it can object: [flk] before_host_stop)")))
		}
		out = append(out, "")
	}
	return append(out, strings.Split(strings.TrimRight(cleanText(text), "\n"), "\n")...)
}

// checkLine is one health check, as a deploy waits for it.
func checkLine(c flk.Check) string {
	what := ""
	switch c.Type {
	case "log":
		what = fmt.Sprintf("log line %q", c.Match)
	case "http":
		what = fmt.Sprintf("http :%d%s", c.Port, c.Path)
	case "exec":
		what = "exec " + commandText(c.Command)
	case "disk":
		what = fmt.Sprintf("disk %s under %d%%", c.Path, c.MaxPercent)
	default:
		what = fmt.Sprintf("%s :%d", c.Type, c.Port)
	}
	s := fmt.Sprintf("%s: %s within %ds", c.Name, what, c.GracePeriod)
	if c.Interval != nil { // flk 0.6.0: also while the machine runs
		s += ", then every " + span(time.Duration(*c.Interval*float64(time.Second)))
	}
	return s
}

// commandText is a command flk reports as a line or as its words
// (["sh", "-c", "test ..."]): the line an admin would type.
func commandText(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case []any:
		var words []string
		for _, w := range c {
			words = append(words, fmt.Sprint(w))
		}
		if len(words) == 3 && words[0] == "sh" && words[1] == "-c" {
			return words[2]
		}
		return strings.Join(words, " ")
	}
	return ""
}

func secretLines(secs []flk.Secret) []string {
	if len(secs) == 0 {
		return []string{styleDim.Render("no secrets (flk secrets set NAME=VALUE)")}
	}
	var out []string
	for _, s := range secs {
		out = append(out, fmt.Sprintf("%-24s %s", s.Name, styleDim.Render(s.Digest)))
	}
	return append(out, "", styleDim.Render("values are never shown; the digest changes when a value does"))
}

// doctorLines lists the checks; a failing one's fix is wrapped in full.
func doctorLines(d flk.Doctor, w int) []string {
	var out []string
	for _, c := range d.Checks {
		icon := styleOK.Render("✔")
		switch c.Status {
		case "fail":
			icon = styleBad.Render("✘")
		case "warn":
			icon = styleWarn.Render("!")
		}
		out = append(out, icon+" "+c.Label)
		if c.Hint != "" {
			for _, l := range wrap("→ "+c.Hint, w-2) {
				out = append(out, "  "+l)
			}
		}
		if c.NeedsRoot && c.Status != "pass" { // flk after 0.8.0: the fix is root's
			who := "root's: lazyflk doesn't run it; enter on the host copies it"
			if strings.Contains(c.Hint, "ask an admin") {
				who = "root's, and you have no sudo: enter on the host copies it, for an admin"
			}
			out = append(out, "  "+styleDim.Render(who))
		}
	}
	return append(out, setupLines(d.Setup, w)...)
}

// setupLines is the record root's setup-host.sh left when it checked its
// own work (flk after 0.8.0): who it set flk up for, when, and what it
// found where this user can't look (the firewalls, the sudo rule).
func setupLines(s *flk.SetupRecord, w int) []string {
	if s == nil {
		return nil
	}
	head := "set up for " + or(s.User, "?") + " by root's setup-host.sh, " + when(s.At)
	if s.Version != "" {
		head += " (flk " + s.Version + ")"
	}
	out := []string{"", styleTitle.Render("Host setup") + "  " + styleDim.Render(head)}
	names := make([]string, 0, len(s.Checks))
	for n := range s.Checks {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		c := s.Checks[n]
		icon := styleOK.Render("✔")
		switch c.Status {
		case "fail":
			icon = styleBad.Render("✘")
		case "warn":
			icon = styleWarn.Render("!")
		case "skip":
			icon = styleDim.Render("–")
		}
		for i, l := range wrap(n+": "+c.Detail, w-2) {
			if i == 0 {
				out = append(out, icon+" "+l)
			} else {
				out = append(out, "  "+l)
			}
		}
	}
	return out
}

func (m *Model) hostPortLines(p flk.PortsList) []string {
	helper := styleOK.Render("installed")
	switch {
	case !p.HelperInstalled:
		helper = styleWarn.Render("missing") + " (ports aren't forwarded: sudo setup-host.sh)"
	case p.PerAddress != nil && !*p.PerAddress:
		helper += styleDim.Render(" (forwards on every address; bind needs a newer one: sudo setup-host.sh)")
	}
	out := []string{
		field("helper", helper),
		field("host", fmt.Sprintf("%s · ports from %d", or(p.HostAddress, "?"), p.MinPort)),
		"",
	}
	name := func(app, id string) string {
		for _, a := range m.apps {
			for _, mc := range a.Machines {
				if a.Name == app && mc.ID == id {
					return or(mc.Name, id)
				}
			}
		}
		return id
	}
	owner := func(x flk.Port) string {
		return styleDim.Render(fmt.Sprintf("  %s / %s %s:%d", x.App, name(x.App, x.Machine), x.IP, x.InternalPort))
	}
	for _, x := range p.Active {
		out = append(out, activePort(x), owner(x))
	}
	for _, x := range p.Waiting {
		out = append(out, x.Shown()+" "+styleWarn.Render("waiting: another machine has it"), owner(x))
	}
	for _, x := range p.Blocked {
		out = append(out, x.Shown()+" "+styleBad.Render("blocked: "+x.Blocked), owner(x))
	}
	if len(p.Active)+len(p.Waiting)+len(p.Blocked) == 0 {
		out = append(out, styleDim.Render("no ports forwarded"))
	}
	return out
}

func diskLines(disks []host.Disk) []string {
	var out []string
	for _, d := range disks {
		if len(out) > 0 {
			out = append(out, "")
		}
		pct := fmt.Sprintf("%3d%%", d.Percent)
		switch {
		case d.Percent >= host.AlarmPercent:
			pct = styleBad.Render(pct)
		case d.Percent >= host.WarnPercent:
			pct = styleWarn.Render(pct)
		}
		filled := min(max(d.Percent, 0), 100) / 10
		out = append(out,
			fmt.Sprintf("%s %s %s", pct, strings.Repeat("█", filled)+strings.Repeat("░", 10-filled), styleTitle.Render(d.Target)),
			fmt.Sprintf("     %s free of %s", host.Human(d.AvailKB), host.Human(d.SizeKB)))
		for _, p := range d.Paths {
			out = append(out, styleDim.Render("     holds "+p))
		}
	}
	return out
}

// diskWarnings are attention lines for disks past the warning threshold.
func (m *Model) diskWarnings() []string {
	src := m.diskSource()
	if src == nil || m.cache[src.cmd] == nil {
		return nil
	}
	disks, _ := m.cache[src.cmd].val.([]host.Disk)
	var out []string
	for _, d := range disks {
		if d.Percent >= host.WarnPercent {
			out = append(out, fmt.Sprintf("disk %s is %d%% full (%s free); it holds %s",
				d.Target, d.Percent, host.Human(d.AvailKB), strings.Join(d.Paths, ", ")))
		}
	}
	return out
}
