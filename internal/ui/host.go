package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dayne/d.lazyflk/internal/flk"
	"github.com/dayne/d.lazyflk/internal/host"
)

// M4: host extras from flk's G4–G10. Each degrades on an older flk: the
// data is missing, and the tab says which flk change brings it.

func (m *Model) doctorSource() *source {
	return flkSource([]string{"doctor", "--json"}, 30*time.Second, m.client().Doctor)
}

// mountsSource lists the ssh mounts of every app (flk 0.5.0); nil on a
// flk without them, or before its command table is in.
func (m *Model) mountsSource() *source {
	if h, ok := m.flkHelp(); !ok || !h.Has(flk.FeatSSHMount) || viewHost != "" { // flk ssh isn't sent to another host
		return nil
	}
	return flkSource([]string{"ssh", "mounts", "--json"}, 15*time.Second, m.client().SSHMounts)
}

// mounts are an app's ssh mounts (one machine's when id isn't ""), if
// loaded.
func (m *Model) mounts(app, id string) []flk.SSHMount {
	src := m.mountsSource()
	if src == nil || m.cache[src.cmd] == nil {
		return nil
	}
	all, _ := m.cache[src.cmd].val.([]flk.SSHMount)
	var out []flk.SSHMount
	for _, mt := range all {
		if mt.App == app && (id == "" || mt.Machine == id) {
			out = append(out, mt)
		}
	}
	return out
}

// mountLines are the ssh mounts for an Overview: what is mounted where,
// as whom, and whether it still works.
func mountLines(mounts []flk.SSHMount) []string {
	var out []string
	for i, mt := range mounts {
		label := ""
		if i == 0 {
			label = "mounted"
		}
		out = append(out, field(label, mountText(mt)))
	}
	if len(out) > 0 {
		out = append(out, field("", styleDim.Render("on this host with sshfs (flk ssh mount); M in the app's menu unmounts")))
	}
	return out
}

// mountText is one ssh mount: the machine's directory, where it is on the
// host, as whom, and what's wrong with it if anything.
func mountText(mt flk.SSHMount) string {
	s := mt.Path + " → " + mt.Dir
	how := "as " + or(mt.User, "root")
	if mt.ReadOnly {
		how += ", read-only"
	}
	s += styleDim.Render(" (" + how + ")")
	switch mt.State {
	case "", "ok":
	case "machine gone":
		s += " " + styleWarn.Render("machine gone: unmount it (M)")
	default:
		s += " " + styleWarn.Render(mt.State+": files there fail until it runs again")
	}
	return s
}

func (m *Model) statsSource() *source {
	return flkSource([]string{"machine", "stats", "--all", "--json"}, 5*time.Second, m.client().Stats)
}

func (m *Model) diskUseSource() *source {
	return flkSource([]string{"disk", "--json"}, 30*time.Second, m.client().DiskUse)
}

func (m *Model) imagesSource() *source {
	return flkSource([]string{"images", "--json"}, 30*time.Second, m.client().Images)
}

// quick reports whether polling can skip the host checks (G5): flk said
// it has a schema, which came with --no-host.
func (m *Model) quick() bool { return m.hc != nil && m.hc.Schema >= 1 }

// loadContext is the poll: the full context first, then (on a flk with
// G5) the quick one, with host health from doctor every 30s.
func (m *Model) loadContext(c *flk.Client, quick bool) func(context.Context) (flk.HostContext, bool, error) {
	return func(ctx context.Context) (flk.HostContext, bool, error) {
		if quick {
			hc, err := c.QuickContext(ctx)
			return hc, true, err
		}
		hc, err := c.HostContext(ctx)
		return hc, false, err
	}
}

// withHost fills a quick context's host part: from doctor if it has
// loaded, else from the last full one. flk's own rule for the host's
// next_steps is "fix:"/"optional:" LABEL -> HINT, first.
func (m *Model) withHost(hc flk.HostContext) flk.HostContext {
	lan, addr, booted := hc.Host.LanIP, hc.Host.Address, hc.Host.BootedAt
	if m.hc != nil {
		hc.Host = m.hc.Host
	}
	hc.Host.LanIP, hc.Host.Address, hc.Host.BootedAt = lan, addr, or(booted, hc.Host.BootedAt)
	var hostSteps []string
	if f := m.cache[m.doctorSource().cmd]; f != nil {
		if d, ok := f.val.(flk.Doctor); ok {
			booted = hc.Host.BootedAt
			hc.Host = hostFromDoctor(d, lan)
			hc.Host.Address, hc.Host.BootedAt = addr, booted
		}
	}
	for _, p := range hc.Host.Problems {
		kind := "optional"
		if p.Status == "fail" {
			kind = "fix"
		}
		hostSteps = append(hostSteps, fmt.Sprintf("%s: %s -> %s", kind, p.Label, p.Hint))
	}
	hc.NextSteps = append(hostSteps, hc.NextSteps...)
	return hc
}

func hostFromDoctor(d flk.Doctor, lan string) flk.Host {
	h := flk.Host{OK: true, LanIP: lan, Services: d.Services}
	for _, c := range d.Checks {
		if c.Status == "fail" {
			h.OK = false
		}
		if c.Status != "pass" {
			h.Problems = append(h.Problems, c)
		}
		// flk's own rule: the boot_service check passes (ids: flk 0.7.0;
		// before them the passing check's label said it)
		if (c.ID == "boot_service" && c.Status == "pass") || (c.ID == "" && strings.HasPrefix(c.Label, "boot service (")) {
			h.BootService = true
		}
	}
	return h
}

// schemaWarning is an attention line when flk's JSON is newer than what
// this lazyflk understands (G6).
func (m *Model) schemaWarning() string {
	if m.hc == nil || m.hc.Schema <= flk.Schema {
		return ""
	}
	return fmt.Sprintf("flk's JSON is schema %d, this lazyflk knows %d: some fields may be missing or wrong; update lazyflk",
		m.hc.Schema, flk.Schema)
}

// stats is the live numbers of a machine, if loaded (G4).
func (m *Model) stats(id string) (flk.MachineStats, bool) {
	keys := []string{m.statsSource().cmd}
	for _, p := range m.peers { // a machine on another host: that host's numbers
		keys = append(keys, m.onKey(p.name, m.statsSource))
	}
	for _, k := range keys {
		if f := m.cache[k]; f != nil {
			all, _ := f.val.([]flk.MachineStats)
			for _, s := range all {
				if s.ID == id {
					return s, true
				}
			}
		}
	}
	return flk.MachineStats{}, false
}

func uptime(s int) string {
	d := time.Duration(s) * time.Second
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
	case d >= time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

// liveLines are a machine's CPU, memory and uptime for its Overview.
func (m *Model) liveLines(mc flk.Machine) []string {
	s, ok := m.stats(mc.ID)
	switch {
	case !ok && m.cache[m.statsSource().cmd] != nil && m.cache[m.statsSource().cmd].err != nil:
		return []string{field("live", styleDim.Render("no numbers: flk machine stats failed (needs flk with G4)"))}
	case !ok:
		return nil
	case s.CPUPercent == nil:
		return []string{field("live", styleDim.Render("not running"))}
	}
	out := []string{field("cpu", fmt.Sprintf("%.0f%% %s", *s.CPUPercent,
		styleDim.Render(fmt.Sprintf("(100%% = one host CPU; it has %d)", s.CPUs))))}
	if s.RSSMB != nil {
		out = append(out, field("memory", fmt.Sprintf("%dMB used of %dMB", *s.RSSMB, s.MemoryMB)))
	}
	if s.UptimeS != nil {
		out = append(out, field("up", uptime(*s.UptimeS)))
	}
	if s.PID != nil {
		out = append(out, field("pid", fmt.Sprint(*s.PID)+styleDim.Render(" (firecracker)")))
	}
	return out
}

// liveShort is the numbers on one line, for the app's Overview.
func (m *Model) liveShort(id string) string {
	s, ok := m.stats(id)
	if !ok || s.CPUPercent == nil {
		return ""
	}
	out := fmt.Sprintf(" · cpu %.0f%%", *s.CPUPercent)
	if s.RSSMB != nil {
		out += fmt.Sprintf(" · %dMB used", *s.RSSMB)
	}
	if s.UptimeS != nil {
		out += " · up " + uptime(*s.UptimeS)
	}
	return out
}

// unitAbout says what each of flk's units does.
var unitAbout = map[string]string{
	"flk-net.service":      "at boot: the bridge, NAT and port forwarding",
	"flk-machines.service": "at boot: flk resume; at shutdown: stops machines gracefully",
}

// serviceLines is the host Services tab (G9).
func serviceLines(svcs []flk.Service, w int) []string {
	if svcs == nil {
		return []string{styleDim.Render("this flk doesn't report its units (needs flk with G9);"),
			styleDim.Render("the boot service check is on the Health tab")}
	}
	var out []string
	for _, s := range svcs {
		icon, state := styleOK.Render("✔"), s.Active
		if s.Sub != "" {
			state += " (" + s.Sub + ")"
		}
		switch {
		case !s.Installed:
			icon, state = styleWarn.Render("!"), "not installed: sudo setup-host.sh --install-service"
		case s.Active == "failed":
			icon = styleBad.Render("✘")
		case s.Active != "active":
			icon = styleWarn.Render("!")
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, icon+" "+styleTitle.Render(s.Unit)+"  "+state)
		if s.Installed {
			enabled := "enabled"
			if s.Enabled != nil && !*s.Enabled {
				enabled = styleWarn.Render("disabled") + " (won't run at boot)"
			}
			detail := enabled
			if s.Since != "" {
				detail += " · since " + when(s.Since)
			}
			if s.Result != "" && s.Result != "success" {
				detail += " · result " + styleBad.Render(s.Result)
			}
			out = append(out, "  "+detail)
		}
		if a := unitAbout[s.Unit]; a != "" {
			out = append(out, styleDim.Render("  "+a))
		}
		if s.Active == "failed" {
			for _, l := range wrap("why: journalctl -u "+s.Unit+" -b; then sudo systemctl restart "+s.Unit, w-2) {
				out = append(out, "  "+styleWarn.Render(l))
			}
		}
	}
	return append(out, "", styleDim.Render("oneshot units: healthy is active (exited)"))
}

func human(b int64) string { return host.Human(b / 1024) }

// imageLines is the host Images tab (G10): by app, newest first; sizes
// summed once per image ID, since two tags can share one.
func imageLines(imgs []flk.Image) []string {
	if len(imgs) == 0 {
		return []string{styleDim.Render("no images")}
	}
	byApp := map[string][]flk.Image{}
	var apps []string
	seen := map[string]bool{}
	var total, orphan int64
	for _, im := range imgs {
		if _, ok := byApp[im.App]; !ok {
			apps = append(apps, im.App)
		}
		byApp[im.App] = append(byApp[im.App], im)
		if !seen[im.ID] {
			seen[im.ID] = true
			total += im.SizeBytes
			if im.Orphan {
				orphan += im.SizeBytes
			}
		}
	}
	sort.SliceStable(apps, func(i, j int) bool {
		oi, oj := byApp[apps[i]][0].Orphan, byApp[apps[j]][0].Orphan
		if oi != oj {
			return !oi
		}
		return apps[i] < apps[j]
	})
	var out []string
	for _, a := range apps {
		if len(out) > 0 {
			out = append(out, "")
		}
		head := styleTitle.Render(or(a, "?"))
		if byApp[a][0].Orphan {
			head += styleWarn.Render("  app gone")
		}
		out = append(out, head)
		firstTag := map[string]string{} // image ID → the first (newest) tag shown with it
		for _, im := range byApp[a] {
			if _, ok := firstTag[im.ID]; !ok {
				firstTag[im.ID] = im.Tag
			}
		}
		for _, im := range byApp[a] {
			var tags []string
			switch {
			case im.Running:
				tags = append(tags, styleOK.Render("running"))
			case im.InUse:
				tags = append(tags, "in use")
			}
			if im.Current {
				tags = append(tags, "current")
			}
			if t := firstTag[im.ID]; t != im.Tag {
				tags = append(tags, styleDim.Render("same image as "+t))
			} else if len(tags) == 0 && !im.Orphan {
				tags = append(tags, styleDim.Render("older release"))
			}
			out = append(out, fmt.Sprintf("  %-4s %6s  %s", im.Tag, human(im.SizeBytes), strings.Join(tags, " · ")),
				styleDim.Render("              built "+when(im.CreatedAt)+" · "+im.ID))
		}
	}
	out = append(out, "", fmt.Sprintf("%s in %s", human(total), plural(len(seen), "image")))
	if orphan > 0 {
		out = append(out, styleWarn.Render(fmt.Sprintf("%s belong to apps that are gone: prune them (host menu: P, flk apps prune)", human(orphan))))
	}
	return out
}

// pruneLookSource is what flk images prune would remove: its dry run,
// which only reads.
func (m *Model) pruneLookSource() *source {
	return m.textSource([]string{"images", "prune", "--dry-run"}, 5*time.Minute)
}

// freeable is one thing on the host that can go, and how.
type freeable struct {
	what, how string
}

// hasEngineStore reports whether flk disk --json has the engine's image
// store (flk 0.14.0). Until flk disk has loaded: whether this flk's
// images prune takes --json, which came with it.
func (m *Model) hasEngineStore() bool {
	if f := m.cache[m.diskUseSource().cmd]; f != nil {
		if du, ok := f.val.(flk.DiskUse); ok {
			return du.EngineStore != nil
		}
	}
	h, ok := m.flkHelp()
	return ok && h.HasOption([]string{"images", "prune"}, "--json")
}

// freeables lists what lazyflk knows can be freed: what a prune of the
// images would take (flk disk's figure for the engine's store since flk
// 0.14.0; before it flk's dry run, in its words: counts, no sizes),
// images of apps that are gone, what restores kept aside, and backups no
// keep rule holds.
// freeHint says where the command that frees is: this host's menu, or,
// for another host, there.
func freeHint(cmd string) string {
	if viewHost != "" {
		return "on " + viewHost + ": " + cmd
	}
	return "host menu: F, free space (" + cmd + ")"
}

func (m *Model) freeables(du flk.DiskUse) []freeable {
	var out []freeable
	if es := du.EngineStore; es != nil {
		if es.FreeableImages > 0 || es.FreeableBytes > 0 {
			about := "about " // layers: shared layers left out
			if es.Estimate == "sizes" {
				about = "at most " // whole image sizes: shared layers counted twice
			}
			out = append(out, freeable{fmt.Sprintf("%s%s of %s's store: %s flk doesn't keep", about, human(es.FreeableBytes), or(es.Engine, "the engine"), plural(es.FreeableImages, "image")),
				freeHint(or(es.Prune, "flk images prune"))})
		}
	} else if f := m.cache[m.pruneLookSource().cmd]; f != nil {
		text, _ := f.val.(string)
		for _, l := range strings.Split(text, "\n") {
			l = strings.TrimSuffix(strings.TrimSpace(l), ":")
			if rest, ok := strings.CutPrefix(l, "Would remove "); ok && !strings.HasPrefix(rest, "0 ") {
				out = append(out, freeable{rest, freeHint("flk images prune")})
			}
		}
	}
	if f := m.cache[m.imagesSource().cmd]; f != nil {
		imgs, _ := f.val.([]flk.Image)
		var orphan int64
		seen := map[string]bool{}
		for _, im := range imgs {
			if im.Orphan && !seen[im.ID] {
				seen[im.ID] = true
				orphan += im.SizeBytes
			}
		}
		if orphan > 0 {
			out = append(out, freeable{human(orphan) + " of images of apps that are gone", "host menu: P, prune images (flk apps prune)"})
		}
	}
	for _, a := range du.Apps { // flk 0.14.0
		if l := a.RestoreLeftovers; l.Count > 0 {
			out = append(out, freeable{fmt.Sprintf("%s: %s kept aside by restores of %s's volumes", human(l.Bytes), plural(l.Count, "image"), a.App),
				"once the restore proved right: its volume's menu, d (flk -a " + a.App + " volumes restore NAME --discard-previous)"})
		}
	}
	var n int
	var bytes int64
	for _, a := range m.apps[:m.local] {
		all, _ := m.hostBackups(a.Name)
		for _, b := range all {
			if b.KeptAs != nil && len(b.KeptAs) == 0 { // flk 0.10.0: no rule holds it
				n++
				bytes += b.BytesUsed
			}
		}
	}
	if n > 0 {
		out = append(out, freeable{fmt.Sprintf("%s in %s no keep rule holds", human(bytes), plural(n, "backup")), "they go at the volume's next backup"})
	}
	return out
}

// filesystemLines says where flk's state, its backups and their copies
// live (flk 0.14.0: flk disk --json's filesystems), and what follows
// from it: two of them on one filesystem, and a state dir that can't
// reflink.
func filesystemLines(du flk.DiskUse, w int) []string {
	if len(du.Filesystems) == 0 {
		return nil
	}
	names := []struct{ key, label string }{{"state_dir", "state"}, {"backup_dir", "backups"}, {"backup_copy_to", "copies"}}
	out := []string{"", styleTitle.Render("Where it lives")}
	for _, n := range names {
		fs, ok := du.Filesystems[n.key]
		if !ok || fs.Path == "" {
			continue
		}
		if fs.Device == "" { // a remote destination: flk gives its path only
			out = append(out, field(n.label, fs.Path+styleDim.Render("  on another host")))
			continue
		}
		out = append(out, field(n.label, fmt.Sprintf("%s  %s on %s, %s free", fs.Path, or(fs.FSType, "?"), fs.Device, human(fs.FreeBytes))))
	}
	note := func(render func(...string) string, s string) {
		for _, l := range wrap(s, w-2) {
			out = append(out, render(l))
		}
	}
	same := func(a, b string) bool {
		x, y := du.Filesystems[a], du.Filesystems[b]
		return x.Device != "" && x.Device == y.Device
	}
	switch {
	case same("backup_dir", "backup_copy_to"):
		note(styleWarn.Render, "The copies are on the same filesystem as the backups: losing it loses both. Point backup_copy_to at another disk or host (host menu: settings).")
	case same("state_dir", "backup_copy_to"):
		note(styleWarn.Render, "The copies are on the same filesystem as flk's state: losing it loses the volumes and the copies.")
	}
	if same("state_dir", "backup_dir") {
		note(styleWarn.Render, "The backups are on the same filesystem as flk's state: a full or lost disk takes the volumes and their backups together.")
	}
	if fs := du.Filesystems["state_dir"]; fs.Reflink != nil && !*fs.Reflink {
		note(styleDim.Render, fmt.Sprintf("%s can't reflink: a backup that stops or pauses its machine holds it for the whole copy of a volume kept there (on XFS or btrfs, only for an instant).", or(fs.FSType, "this filesystem")))
	}
	return out
}

// shareBar is part of whole as a bar of n cells and a percentage.
func shareBar(part, whole int64, n int) string {
	if whole <= 0 {
		return ""
	}
	fill := int((part*int64(n) + whole/2) / whole)
	return strings.Repeat("█", fill) + styleDim.Render(strings.Repeat("░", n-fill)) + fmt.Sprintf(" %2d%%", (part*100+whole/2)/whole)
}

// diskUseLines is what flk keeps where (G8), under the df view: what can
// be freed first, then the apps and the backups, largest first.
func (m *Model) diskUseLines(du flk.DiskUse, w int) []string {
	sz := func(s flk.Size) string {
		if s.Bytes == 0 && s.Apparent == 0 {
			return "-"
		}
		return human(s.Bytes)
	}
	nameW := 4
	for _, a := range du.Apps {
		nameW = max(nameW, len(a.App))
	}
	if du.Backups != nil {
		for n, ba := range du.Backups.Apps {
			nameW = max(nameW, len(n))
			for v := range ba.Volumes {
				nameW = max(nameW, len(v)+2)
			}
		}
	}
	row := func(name string, cells ...string) string {
		s := fmt.Sprintf("%-*s", nameW, name)
		for _, c := range cells {
			s += fmt.Sprintf(" %8s", c)
		}
		return s
	}
	out := []string{styleTitle.Render("What flk uses") + styleDim.Render("  (allocated; sparse files count what's written)"),
		field("state", fmt.Sprintf("%s in %s", human(du.StateDir.Bytes), du.StateDir.Path)),
	}
	if es := du.EngineStore; es != nil { // flk 0.14.0
		out = append(out, field("images", fmt.Sprintf("%s in %s's store, %s", human(es.Bytes), or(es.Engine, "the engine"), plural(es.Images, "image"))+
			styleDim.Render("  measured "+when(es.At))))
	}
	out = append(out, "", styleTitle.Render("Can be freed"))
	if fr := m.freeables(du); len(fr) == 0 {
		out = append(out, styleDim.Render("  nothing flk knows of"))
	} else {
		for _, f := range fr {
			out = append(out, "  "+f.what, styleDim.Render("    "+f.how))
		}
	}
	out = append(out, "")
	t := du.Totals
	// suspended machines' memory (flk 0.11.0): a column while there is any
	cols := func(snap flk.Size, rest ...string) []string {
		if t.Snapshots.Bytes > 0 {
			return append(rest[:len(rest)-1:len(rest)-1], sz(snap), rest[len(rest)-1])
		}
		return rest
	}
	head := []string{"all", "images", "rootfs", "volumes", "logs", "external"}
	if t.Snapshots.Bytes > 0 {
		head = []string{"all", "images", "rootfs", "volumes", "logs", "snapshot", "external"}
	}
	sum := func(s ...flk.Size) (n int64) {
		for _, x := range s {
			n += x.Bytes
		}
		return n
	}
	appAll := func(a flk.AppDisk) int64 {
		return sum(a.Images, a.Rootfs, a.Volumes, a.Logs, a.Snapshots, a.ExternalVolumes)
	}
	apps := append([]flk.AppDisk(nil), du.Apps...)
	sort.SliceStable(apps, func(i, j int) bool { return appAll(apps[i]) > appAll(apps[j]) }) // the largest first
	out = append(out, styleDim.Render(row("app", head...)))
	for _, a := range apps {
		out = append(out, row(a.App, cols(a.Snapshots, human(appAll(a)), sz(a.Images), sz(a.Rootfs), sz(a.Volumes), sz(a.Logs), sz(a.ExternalVolumes))...))
	}
	all := sum(t.Images, t.Rootfs, t.Volumes, t.Logs, t.Snapshots, t.ExternalVolumes)
	out = append(out, styleDim.Render(row("all", cols(t.Snapshots, human(all), sz(t.Images), sz(t.Rootfs), sz(t.Volumes), sz(t.Logs), sz(t.ExternalVolumes))...)))
	if b := du.Backups; b != nil {
		out = append(out, "", field("backups", fmt.Sprintf("%s in %s", human(b.Bytes), b.Dir)))
		var names []string
		for n := range b.Apps {
			names = append(names, n)
		}
		sort.Slice(names, func(i, j int) bool { // the largest first
			if bi, bj := b.Apps[names[i]].Bytes, b.Apps[names[j]].Bytes; bi != bj {
				return bi > bj
			}
			return names[i] < names[j]
		})
		for _, n := range names {
			ba := b.Apps[n]
			if ba.Bytes == 0 {
				continue // an app whose backups are gone, or that never had one (the Backups tab lists those)
			}
			out = append(out, field("", fmt.Sprintf("%s %8s  %s", fit(n, nameW), human(ba.Bytes), shareBar(ba.Bytes, b.Bytes, 10))))
			var vols []string
			for v := range ba.Volumes {
				vols = append(vols, v)
			}
			sort.Strings(vols)
			for _, v := range vols {
				bv := ba.Volumes[v]
				s := fmt.Sprintf("  %s %s in %s", fit(v, nameW-2), human(bv.Bytes), plural(bv.Count, "backup"))
				if holds := m.newestBackupBytes(n, v); holds > 0 {
					s += ", the newest holds " + human(holds)
				}
				out = append(out, field("", styleDim.Render(s)))
			}
		}
		// flk doctor's own sum: now, at the keep counts, and what is free
		if f := m.cache[m.doctorSource().cmd]; f != nil {
			if d, ok := f.val.(flk.Doctor); ok {
				for _, c := range d.Checks {
					if c.ID != "backup_space" {
						continue
					}
					style := styleDim
					if c.Status != "pass" {
						style = styleWarn
					}
					out = append(out, "")
					for _, l := range wrap(c.Label, w-2) {
						out = append(out, style.Render(l))
					}
				}
			}
		}
	}
	out = append(out, "", styleDim.Render("images: release rootfs · rootfs: each machine's copy · external: volumes outside the state dir"))
	return append(out, filesystemLines(du, w)...)
}

// newestBackupBytes is what the newest backup of an app's volume holds,
// 0 when the app's backups aren't loaded.
func (m *Model) newestBackupBytes(app, vol string) int64 {
	all, _ := m.hostBackups(app)
	for _, b := range all { // newest first
		if b.Volume == vol {
			return b.BytesUsed
		}
	}
	return 0
}
