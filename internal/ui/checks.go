package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// Health while running (flk 0.6.0): flk tries a machine's [checks] again
// at each one's interval and keeps the last result per machine. The tree
// marks a machine a check fails on, and one known to be well; the
// machine's Overview lists every check.

// checkMark is a machine's tree mark: the failing check's name, a tick
// when flk keeps checking and all is well, or nothing when nothing is
// known (no checks, none with an interval, not run since the boot).
func checkMark(mc flk.Machine) string {
	switch failing := mc.FailingChecks(); {
	case len(failing) == 1:
		return " " + styleBad.Render("✘ "+failing[0])
	case len(failing) > 1:
		return " " + styleBad.Render(fmt.Sprintf("✘ %s +%d", failing[0], len(failing)-1))
	case mc.ChecksPass():
		return " " + styleOK.Render("✔")
	}
	return ""
}

// span is a length of time in a word or two: 40s, 5m, 3h 2m, 4d 1h.
func span(d time.Duration) string {
	switch {
	case d < 0:
		return "0s"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		if m := int(d.Minutes()) % 60; m > 0 {
			return fmt.Sprintf("%dh %dm", int(d.Hours()), m)
		}
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
}

// since is how long ago a flk timestamp was, or "" if it has none.
func (m *Model) since(ts string) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return ""
	}
	return span(m.now().Sub(t))
}

// checkLines is the machine Overview's list of checks: each one's result,
// since when, and how often flk tries it. Nothing from a flk that doesn't
// report them.
func (m *Model) checkLines(mc flk.Machine) []string {
	if mc.Checks == nil {
		return nil
	}
	if len(mc.Checks) == 0 {
		return []string{field("checks", styleDim.Render("none: [checks.NAME] in flk.toml; with an interval flk keeps trying it while the machine runs"))}
	}
	names := mc.CheckNames()
	nameW := 0
	for _, n := range names {
		nameW = max(nameW, len(n))
	}
	var out []string
	for i, n := range names {
		c := mc.Checks[n]
		label := ""
		if i == 0 {
			label = "checks"
		}
		icon, said := styleDim.Render("–"), "not run since this boot"
		switch {
		case !mc.Started():
			said = "not run: the machine isn't running"
		case c.Failing():
			icon, said = styleBad.Render("✘"), "failing"
			if s := m.since(c.Since); s != "" {
				said += " for " + s
			}
			if c.Detail != "" {
				said += ": " + oneLine(c.Detail)
			}
			said = styleBad.Render(said)
		case c.OK != nil && c.Watched():
			icon, said = styleOK.Render("✔"), "passing"
			if s := m.since(c.Since); s != "" {
				said += " for " + s
			}
		case c.OK != nil: // how it was when last tried: at the deploy, or a check by hand
			icon, said = styleOK.Render("✔"), "passed"
			if s := m.since(c.At); s != "" {
				said += " " + s + " ago"
			}
		}
		how := "at deploys and check now (C)"
		if c.Watched() {
			how = "every " + span(time.Duration(*c.Interval*float64(time.Second)))
			if s := m.since(c.At); s != "" && c.OK != nil && mc.Started() {
				how += ", last " + s + " ago"
			}
		}
		out = append(out, field(label, fmt.Sprintf("%s %-*s  %s · %s", icon, nameW, n, said,
			styleDim.Render(strings.TrimSpace(c.Type+" · "+how)))))
		if act := checkActs(c); act != "" {
			out = append(out, field("", strings.Repeat(" ", nameW+4)+act))
		}
	}
	return out
}

// checkActs is what a check does about failing (on_failure = "restart",
// flk 0.22.0) and how far that has come; "" for one that only reports.
func checkActs(c flk.CheckResult) string {
	if c.OnFailure == "" {
		return ""
	}
	if c.OnFailure != "restart" {
		return styleDim.Render("on failure: " + c.OnFailure)
	}
	s := "restarts the machine after " + plural(max(c.Failures, 1), "failed run") + " in a row"
	if c.GaveUp {
		return styleBad.Render("gave up after "+plural(c.Restarts, "restart")) +
			styleDim.Render(": left as it is until the check passes")
	}
	if c.Failing() && c.FailedRuns > 0 {
		s += fmt.Sprintf(" · %d failed so far", c.FailedRuns)
	}
	if c.Restarts > 0 {
		return styleDim.Render(s+" · ") + styleWarn.Render("restarted it "+times(c.Restarts))
	}
	return styleDim.Render(s)
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// doctor is flk doctor's last report, if it has loaded.
func (m *Model) doctor() (flk.Doctor, bool) {
	if f := m.cache[m.doctorSource().cmd]; f != nil {
		d, ok := f.val.(flk.Doctor)
		return d, ok
	}
	return flk.Doctor{}, false
}

func gb(mb int) string { return fmt.Sprintf("%.1fG", float64(mb)/1024) }

// memoryLine is the host's memory for its Health tab (flk after 0.8.0):
// what's free, and how much the machines are set to use. More than the
// host has is a warning: they can't all fill their memory at once.
func memoryLine(mem *flk.HostMemory) string {
	if mem == nil || mem.TotalMB == 0 {
		return ""
	}
	s := fmt.Sprintf("%s available of %s", gb(mem.AvailableMB), gb(mem.TotalMB))
	set := fmt.Sprintf("machines are set to use %s", gb(mem.MachinesMB))
	if mem.RunningMB != mem.MachinesMB {
		set += fmt.Sprintf(" (the running ones %s)", gb(mem.RunningMB))
	}
	if mem.MachinesMB > mem.TotalMB {
		return s + " · " + styleWarn.Render(set+": more than the host has")
	}
	if r := mem.ReserveMB; r != nil && *r > 0 { // flk 0.18.0: memory_reserve_mb
		kept := fmt.Sprintf("%s kept for the host", gb(*r))
		if mem.MachinesMB+*r > mem.TotalMB {
			return s + " · " + styleWarn.Render(set+", "+kept+": more than the host has")
		}
		return s + styleDim.Render(" · "+set+" · "+kept)
	}
	return s + styleDim.Render(" · "+set)
}
