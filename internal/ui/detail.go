package ui

import (
	"encoding/json"
	"fmt"
	"github.com/dayne/d.lazyflk/internal/actions"
	"path/filepath"
	"strings"
	"time"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// detail returns the right pane's title and Overview lines for a node.
func (m *Model) detail(n node) (string, []string) {
	switch n.kind {
	case kindProvider:
		return m.providerDetail(n, 1<<20)
	case kindSection:
		return m.sectionDetail(n, 1<<20)
	case kindApp:
		a := m.apps[n.app]
		return a.Name, m.appOverview(a)
	case kindMachine:
		a := m.apps[n.app]
		mc := a.Machines[n.machine]
		return a.Name + " / " + or(mc.Name, mc.ID), m.machineOverview(a, mc)
	case kindVolume:
		a := m.apps[n.app]
		v := a.Volumes[n.volume]
		return a.Name + " / volume " + v.Name, m.volumeOverview(a, v)
	case kindPorts:
		a := m.apps[n.app]
		return a.Name + " / ports", portLines(a.Ports, "")
	case kindHost:
		return "Host", m.hostOverview()
	case kindPeer:
		return n.text, nil // its tabs are drawn by tabBody, which knows the width
	}
	return "", nil
}

func (m *Model) appOverview(a flk.App) []string {
	var out []string
	if !a.Registered {
		out = append(out, styleBad.Render("not registered")+" (flk launch --no-deploy)")
	}
	if r := a.Release; r != nil {
		out = append(out, fmt.Sprintf("%s v%d (of %d) · %s", styleLabel.Render("release"),
			r.Version, a.Releases, when(r.CreatedAt)))
	} else {
		out = append(out, styleLabel.Render("release")+" none yet: flk deploy")
	}
	if a.Scale != nil {
		out = append(out, fmt.Sprintf("%s %d", styleLabel.Render("scale"), *a.Scale))
	}
	if n := internalAnswering(a); n > 0 {
		out = append(out, fmt.Sprintf("%s %s.internal %s", styleLabel.Render("internal"), a.Name,
			styleDim.Render("(other machines reach it so; answered by "+plural(n, "machine")+")")))
	}
	out = append(out, "")
	if len(a.Machines) == 0 {
		out = append(out, styleLabel.Render("machines")+" none")
	}
	for _, mc := range a.Machines {
		out = append(out,
			fmt.Sprintf("%s %s %s %s %s", styleLabel.Render("machine"), mc.ID, machineIcon(mc), stateText(mc), mc.IP)+checkMark(mc),
			fmt.Sprintf("  %s · %s · v%d", or(mc.Name, "-"), size(mc.CPUs, mc.MemoryMB), mc.Release))
		if live := m.liveShort(mc.ID); live != "" {
			out = append(out, styleDim.Render("  "+strings.TrimPrefix(live, " · ")))
		}
	}
	out = append(out, "")
	out = append(out, portLines(a.Ports, "ports  ")...)
	for _, v := range a.Volumes {
		out = append(out, fmt.Sprintf("%s %s %dGB%s", styleLabel.Render("volume"),
			v.Name, v.SizeGB, externalNote(v, m.hc.Flk.StateDir)), "  "+v.Path)
	}
	if len(a.Secrets) > 0 {
		out = append(out, styleLabel.Render("secrets")+" "+strings.Join(a.Secrets, " "))
	}
	for _, mt := range m.mounts(a.Name, "") {
		out = append(out, styleLabel.Render("mounted")+" "+mountText(mt))
	}
	probs, infos := appProblems(a, m.steps()), infoSteps(a, *m.hc)
	if len(probs)+len(infos) > 0 {
		out = append(out, "")
	}
	for _, p := range probs {
		out = append(out, styleBad.Render("! ")+p)
	}
	for _, p := range infos {
		out = append(out, styleDim.Render("· ")+p)
	}
	return out
}

// internalAnswering counts the machines whose names (flk's list) include
// APP.internal: the running ones, with [flk] internal_hosts.
func internalAnswering(a flk.App) int {
	n := 0
	for _, mc := range a.Machines {
		for _, name := range mc.InternalNames {
			if name == a.Name+".internal" {
				n++
				break
			}
		}
	}
	return n
}

func (m *Model) machineOverview(a flk.App, mc flk.Machine) []string {
	out := []string{
		field("id", mc.ID),
		field("name", or(mc.Name, "-")),
		field("state", machineIcon(mc)+" "+stateText(mc)),
		field("release", fmt.Sprintf("v%d", mc.Release)),
		field("ip", mc.IP+portSuffix(mc.InternalPort)),
		field("size", size(mc.CPUs, mc.MemoryMB)+hugePages(mc.HugePages)),
	}
	if mc.RootDiskMB != nil {
		out = append(out, field("root disk", fmt.Sprintf("%dMB", *mc.RootDiskMB)+styleDim.Render(" (g in its menu grows it, until the next deploy)")))
	}
	if k := m.kernelText(mc); k != "" {
		out = append(out, field("kernel", k))
	}
	out = append(out, m.snapshotLines(mc)...)
	out = append(out, m.liveLines(mc)...)
	if r := mc.Restart; r != nil {
		out = append(out, field("restart", restartText(*r, mc.Restarts)))
	}
	if l := mc.RestartLoop; l != nil { // flk 0.25.0
		out = append(out, field("", styleBad.Render(fmt.Sprintf("keeps falling over: brought back %s within %s", times(l.Restarts), span(time.Duration(l.WindowSecs)*time.Second)))+
			styleDim.Render(" (since "+when(l.At)+"; its log says why: l)")))
	}
	out = append(out, m.checkLines(mc)...)
	for i, p := range mc.Ports {
		label := ""
		if i == 0 {
			label = "ports"
		}
		out = append(out, field(label, fmt.Sprintf("%s/%d → %s", p.Proto, p.Port, forwardedTo(a.Ports, mc, p))))
	}
	switch names := mc.InternalNames; {
	case names == nil: // an older flk
	case len(names) == 0:
		out = append(out, field("names", styleDim.Render("none: [flk] internal_hosts = true gives "+a.Name+".internal and per-machine names")))
	default:
		for i, n := range names {
			label := ""
			if i == 0 {
				label = "names"
			}
			out = append(out, field(label, n))
		}
	}
	for i, mt := range mc.Volumes {
		label := ""
		if i == 0 {
			label = "volumes"
		}
		name := mt.Volume
		for _, v := range a.Volumes {
			if v.ID == mt.Volume {
				name = v.Name
			}
		}
		out = append(out, field(label, name+" → "+mt.Destination))
	}
	out = append(out, mountLines(m.mounts(a.Name, mc.ID))...)
	return append(out, field("created", when(mc.CreatedAt)), field("updated", when(mc.UpdatedAt)))
}

// hostKernel is the guest kernel machines boot from now on (flk 0.7.0):
// from flk's context, else from the doctor.
func (m *Model) hostKernel() *flk.Kernel {
	if k := m.hc.Flk.Kernel; k != nil {
		return k
	}
	if d, ok := m.doctor(); ok {
		return d.Kernel
	}
	return nil
}

// kernelText is the kernel a machine's latest boot ran, and, for a
// running one, whether the host has another since: it boots that one at
// its next start. "" from a flk that doesn't record kernels.
func (m *Model) kernelText(mc flk.Machine) string {
	if mc.Kernel == nil || mc.Kernel.Version == "" {
		return ""
	}
	s := mc.Kernel.Version
	if host := m.hostKernel(); host != nil && host.SHA256 != "" && mc.Kernel.SHA256 != "" && host.SHA256 != mc.Kernel.SHA256 {
		next := "the host has " + or(host.Version, "another") + " now"
		if host.Version == mc.Kernel.Version {
			next = "the host has another build of it now"
		}
		if mc.Started() {
			return s + styleDim.Render(" · "+next+": it boots that at its next start")
		}
		return s + styleDim.Render(" at its last boot · "+next)
	}
	return s
}

// hugePages notes guest memory backed by huge pages ([[vm]] huge_pages).
func hugePages(hp string) string {
	if hp == "" {
		return ""
	}
	return styleDim.Render(" · " + hp + " huge pages")
}

// forwardedTo says where a machine port is reachable from outside: every
// address it's forwarded on (one per bind).
func forwardedTo(t flk.PortTable, mc flk.Machine, p flk.MachinePort) string {
	key := fmt.Sprintf("%s/%d", p.Proto, p.Port)
	var addrs []string
	for _, x := range t.Active {
		if x.Key == key && x.Machine == mc.ID {
			addrs = append(addrs, x.Address)
		}
	}
	if len(addrs) > 0 {
		return strings.Join(addrs, ", ")
	}
	for _, x := range t.Blocked {
		if x.Key == key && x.Machine == mc.ID {
			return styleBad.Render("blocked: " + x.Blocked)
		}
	}
	for _, x := range t.Waiting {
		if x.Key == key && x.Machine == mc.ID {
			return styleWarn.Render("waiting: another machine has it")
		}
	}
	if !mc.Started() {
		return styleDim.Render("not forwarded (stopped)")
	}
	return styleDim.Render("not forwarded")
}

func (m *Model) volumeOverview(a flk.App, v flk.Volume) []string {
	attached := styleDim.Render("unattached")
	if v.AttachedMachine != "" {
		attached = v.AttachedMachine
		for _, mc := range a.Machines {
			if mc.ID == v.AttachedMachine {
				attached = or(mc.Name, mc.ID) + " (" + mc.ID + ")"
			}
		}
	}
	out := []string{
		field("name", v.Name),
		field("id", v.ID),
		field("size", fmt.Sprintf("%dGB", v.SizeGB)),
		field("path", v.Path),
	}
	if actions.External(v, m.hc.Flk.StateDir) {
		out = append(out, field("", styleDim.Render("external: outside flk's state dir")))
	}
	out = append(out, field("attached", attached), field("created", when(v.CreatedAt)))
	if v.NoBackup { // flk 0.23.0
		out = append(out, field("backups", "none, on purpose"+styleDim.Render(" ([flk.backup] none in the app's flk.toml: flk volumes backup and doctor pass it by)")))
	}
	switch {
	case v.RestoredFrom != "" && v.RestoredFromApp != "":
		out = append(out, field("restored", "from "+v.RestoredFrom+" of "+v.RestoredFromApp+styleDim.Render(" (another app's backup)")))
	case v.RestoredFrom != "":
		out = append(out, field("restored", "from "+v.RestoredFrom))
	}
	if v.RestoreLeftovers == nil {
		v.RestoreLeftovers = m.leftovers(a.Name, v.ID)
	}
	for i, l := range v.RestoreLeftovers { // flk 0.14.0
		label := ""
		if i == 0 {
			label = "kept"
		}
		what := human(l.Bytes) + " from before a restore"
		// a time ahead of now isn't one (flk 0.15.0 reads the file's UTC stamp as local time)
		if t, err := time.Parse(time.RFC3339, l.At); err == nil && !t.After(m.now()) {
			what += " of " + when(l.At)
		}
		out = append(out, field(label, what+styleDim.Render("  "+filepath.Base(l.Path))))
	}
	if len(v.RestoreLeftovers) > 0 {
		out = append(out, field("", styleDim.Render(fmt.Sprintf("%s kept aside beside the volume: delete once the restore proved right (menu: d)", human(v.LeftoverBytes())))))
	}
	if v.OwnerFromImage {
		out = append(out, field("owner", styleDim.Render("not set yet: its root takes the image's owner of the mount point when a machine first uses it")))
	}
	// [[mounts]] discard in flk.toml (flk 0.13.0), when the app's config is read
	if f := m.cache[m.configSource(a.Name).cmd]; f != nil {
		text, _ := f.val.(string)
		var cs flk.ConfigShow
		if text != "" && json.Unmarshal([]byte(text), &cs) == nil {
			for _, mt := range cs.MachineConfig.MountSpecs {
				if mt.Source == v.Name && mt.Discard {
					out = append(out, field("discard", "on in flk.toml: trim (menu: T) gives deleted files' blocks back to the host; a backup trims first"))
				}
			}
		}
	}
	return out
}

func (m *Model) hostOverview() []string {
	h := m.hc.Host
	health := styleOK.Render("✔ ready")
	if !h.OK {
		health = styleBad.Render("✘ not ready")
	}
	boot := styleOK.Render("installed")
	if !h.BootService {
		boot = styleWarn.Render("missing") + " (machines won't come back after a reboot)"
	}
	out := []string{
		field("flk", or(m.hc.Flk.Version, "?")),
		field("state", m.hc.Flk.StateDir),
		field("source", m.hc.Flk.Source),
		field("LAN IP", or(h.LanIP, "?")),
		field("address", or(h.Address, or(h.LanIP, "?"))+styleDim.Render(" (advertised; host.toml address)")),
		field("boot", boot),
		field("health", health),
	}
	if t, err := time.Parse(time.RFC3339, h.BootedAt); err == nil { // flk 0.15.0
		out = append(out, field("up since", when(h.BootedAt)+styleDim.Render(" ("+span(m.now().Sub(t))+" ago: the host's boot)")))
	}
	if d, ok := m.doctor(); ok {
		if mem := memoryLine(d.Memory); mem != "" {
			out = append(out, field("memory", mem))
		}
	}
	for i, d := range m.hc.MountDirs {
		label := ""
		if i == 0 {
			label = "data dirs"
		}
		out = append(out, field(label, d))
	}
	return out
}

// portLines lists an app's ports: active, then waiting and blocked.
func portLines(t flk.PortTable, label string) []string {
	var out []string
	add := func(s string) {
		l := strings.Repeat(" ", len(label))
		if len(out) == 0 {
			l = styleLabel.Render(label)
		}
		out = append(out, l+s)
	}
	for _, p := range t.Active {
		add(activePort(p))
	}
	for _, p := range t.Waiting {
		add(fmt.Sprintf("%s %s (machine %s; another machine has it)", p.Shown(), styleWarn.Render("waiting"), p.Machine))
	}
	for _, p := range t.Blocked {
		add(fmt.Sprintf("%s %s: %s", p.Shown(), styleBad.Render("blocked"), p.Blocked))
	}
	if len(out) == 0 {
		add(styleDim.Render("none forwarded"))
	}
	return out
}

// activePort is a forwarded port; its address already names the bind.
func activePort(p flk.Port) string {
	if p.Address == "" {
		return p.Shown()
	}
	return p.Key + " → " + p.Address
}

func field(label, value string) string {
	return styleLabel.Render(fmt.Sprintf("%-9s", label)) + " " + value
}

// snapshotLines say what a suspended machine goes on from (flk 0.11.0):
// its memory on disk, since when, and whether it can still be loaded; and
// for a running one, that its latest start was from a snapshot, not a boot.
func (m *Model) snapshotLines(mc flk.Machine) []string {
	switch s := mc.Snapshot; {
	case s != nil && mc.Suspended():
		text := fmt.Sprintf("%s on disk (of %s memory) · suspended %s", human(s.Bytes), human(s.ApparentBytes), m.ago(s.At))
		if !s.Fits {
			return []string{field("snapshot", text),
				field("", styleWarn.Render("can't be loaded: "+or(s.Why, "flk doesn't say why")+". Only a cold start is left (s): what was in memory is lost"))}
		}
		return []string{field("snapshot", text+styleDim.Render(" · s goes on from it, in under a second"))}
	case mc.Started() && mc.ResumedAt != "":
		return []string{field("resumed", when(mc.ResumedAt)+styleDim.Render(" from a snapshot, without a boot"))}
	}
	return nil
}

// ago is "5m ago" for a time flk gave, or the time itself.
func (m *Model) ago(ts string) string {
	if d := m.since(ts); d != "" {
		return d + " ago"
	}
	return when(ts)
}

func stateText(mc flk.Machine) string {
	if mc.ShouldRun() {
		return styleBad.Render(mc.State + ", should be " + mc.DesiredState)
	}
	return mc.State
}

func size(cpus, memMB int) string {
	return fmt.Sprintf("%d cpus · %dMB", cpus, memMB)
}

func restartText(r flk.Restart, n *flk.Restarts) string {
	s := r.Policy
	if r.Policy != "never" && r.Policy != "no" {
		s += " · " + plural(r.Retries, "retry")
	}
	switch {
	case n == nil:
	case n.GaveUpAt != "":
		s += " · " + styleBad.Render("gave up "+when(n.GaveUpAt)) + " after " + plural(n.Count, "restart")
	case n.Count > 0:
		s += fmt.Sprintf(" · restarted %d× (last %s)", n.Count, when(n.LastAt))
	}
	return s
}

func portSuffix(p int) string {
	if p == 0 {
		return ""
	}
	return fmt.Sprintf(":%d", p)
}

func externalNote(v flk.Volume, stateDir string) string {
	if actions.External(v, stateDir) {
		return styleDim.Render(" (external)")
	}
	return ""
}

// when shows a flk timestamp in UTC, or as given if it doesn't parse.
func when(ts string) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return or(ts, "-")
	}
	return t.UTC().Format("2006-01-02 15:04Z")
}
