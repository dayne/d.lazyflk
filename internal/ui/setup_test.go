package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
)

// Health says whose a fix is when it is root's (lazyflk never runs it),
// and shows the record root's setup-host.sh left of its own checks.
func TestHealthRootFixesAndSetupRecord(t *testing.T) {
	d := fixtureJSON[flk.Doctor](t, "doctor.json")
	s := ansi.Strip(strings.Join(doctorLines(d, 120), "\n"))
	// when, and with which flk, is the day's
	if !regexp.MustCompile(`Host setup  set up for dayne by root's setup-host.sh, 20\d\d-\d\d-\d\d \d\d:\d\dZ \(flk [0-9.]+\)`).MatchString(s) {
		t.Errorf("no setup line in:\n%s", s)
	}
	for _, want := range []string{"– docker: no DOCKER-USER chain", "– firewalld: firewalld is not running",
		"✔ sudoers: dayne may run /usr/local/libexec/flk-ports without a password", "✔ ufw: ufw is installed but not active"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "root's") && !strings.Contains(s, "by root's setup-host.sh") {
		t.Errorf("a host with nothing to fix names no root fix:\n%s", s)
	}

	bad := flk.Doctor{Checks: []flk.DoctorCheck{
		{ID: "bridge", Label: "bridge flkbr0 missing", Status: "fail", Hint: "sudo /home/dayne/flk/setup-host.sh --user dayne", NeedsRoot: true},
		{ID: "port_helper", Label: "port helper missing", Status: "warn", Hint: "ask an admin to run: sudo /opt/flk/setup-host.sh --user kim", NeedsRoot: true},
		{ID: "short_names", Label: "podman can't resolve short image names", Status: "warn", Hint: "mkdir -p ~/.config/containers"},
		{ID: "kvm", Label: "/dev/kvm read/write", Status: "pass", NeedsRoot: true},
	}}
	s = ansi.Strip(strings.Join(doctorLines(bad, 120), "\n"))
	if strings.Count(s, "root's") != 2 || !strings.Contains(s, "→ sudo /home/dayne/flk/setup-host.sh --user dayne\n  root's: lazyflk doesn't run it; enter on the host copies it") ||
		!strings.Contains(s, "root's, and you have no sudo: enter on the host copies it, for an admin") || strings.Contains(s, "Host setup") {
		t.Errorf("root fixes:\n%s", s)
	}
}

// flk setup --fix (the fixes that need no root) is in the host menu, and
// is the fix of a host step it repairs; a root step is only ever copied.
func TestSetupFix(t *testing.T) {
	m := demoModel(t, 160, 48)
	hc := *m.hc
	hc.Host.OK = true
	hc.Host.Problems = []flk.DoctorCheck{
		{ID: "short_names", Label: "podman can't resolve short image names like FROM ruby:3.3 (full names work)", Status: "warn", Hint: "mkdir -p ~/.config/containers/registries.conf.d && echo x > y"},
		{ID: "port_helper", Label: "port helper missing", Status: "warn", Hint: "ask an admin to run: sudo /opt/flk/setup-host.sh --user kim", NeedsRoot: true},
	}
	hc.NextSteps = append([]string{"optional: " + hc.Host.Problems[0].Label + " -> " + hc.Host.Problems[0].Hint,
		"optional: " + hc.Host.Problems[1].Label + " -> " + hc.Host.Problems[1].Hint}, hc.NextSteps...)
	m.setContext(hc)
	items := m.attnItems()
	if items[0].fix == nil || items[0].fix.Label != "fix: flk setup --fix" || items[0].fix.Command(nil).Line() != "flk setup --fix" || items[0].fix.Confirm != actions.Ask {
		t.Fatalf("short names: %+v", items[0].fix)
	}
	if f := items[1].fix; f == nil || f.View != actions.ViewCopy || f.Copy != "sudo /opt/flk/setup-host.sh --user kim" || !strings.Contains(f.Help, "you have no sudo") {
		t.Fatalf("a root step: %+v", f)
	}

	goTo(m, kindHost)
	press(m, "enter")
	s := screen(m)
	if !strings.Contains(s, "f  fix setup") || !strings.Contains(s, "1  copy: sudo /opt/flk/setup-host.sh") {
		t.Fatalf("host menu:\n%s", s)
	}
	press(m, "f")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk setup --fix" || !strings.Contains(m.confirm.cmd.Warn, "No root") {
		t.Fatalf("fix setup: %+v", m.confirm)
	}
	press(m, "y")
	if got := strings.Join(lastCall(m), " "); got != "setup --fix" {
		t.Errorf("ran %q", got)
	}

	old := flk.Help{Commands: []flk.Command{{Name: "setup"}}}
	if _, ok := actions.SetupFix(&old); ok {
		t.Error("a flk without setup --fix isn't offered it")
	}
	if _, ok := actions.SetupFix(nil); ok {
		t.Error("not before flk's command table is in")
	}
}
