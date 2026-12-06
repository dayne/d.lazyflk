package ui

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func fixtureJSON[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	raw, err := fixtures.FS.ReadFile(name)
	if err == nil {
		err = json.Unmarshal(raw, &v)
	}
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return v
}

// The log viewer's b reads one machine's log from its latest boot on (flk
// logs --boot), opened at the boot's first line; b again is the last
// lines.
func TestLogsThisBoot(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindMachine)
	press(m, "l")
	send(m)
	if m.logs == nil || m.logs.boot || !strings.Contains(screen(m), "b this boot") {
		t.Fatalf("logs:\n%s", screen(m))
	}
	press(m, "b")
	send(m)
	s := screen(m)
	for _, want := range []string{"$ flk -a minecraft-flk logs -i 225d58f615e7e6 --boot -f", "since its boot · paused", "flk: booting 9f9dbafde59289 (release v1)", "b last lines"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	if m.logs.follow || m.logs.firstShown(100, 30) != 0 {
		t.Error("a boot opens at its first line")
	}
	press(m, "b")
	send(m)
	if m.logs.boot || !m.logs.follow || !strings.Contains(screen(m), "logs -i 225d58f615e7e6 -n 1000 -f") {
		t.Errorf("back to the last lines:\n%s", screen(m))
	}

	// a boot longer than the viewer keeps: its start and its newest lines stay
	v := m.logs
	v.boot, v.cut, v.lines, v.follow, v.top = true, 0, nil, false, 0
	var lines []flk.Line
	for i := 0; i < logMax+500; i++ {
		lines = append(lines, flk.Line{Text: fmt.Sprintf("line %d", i)})
	}
	v.handleChunk(logChunkMsg{v: v, gen: v.gen, lines: lines})
	if len(v.lines) != logMax || v.lines[0].text != "line 0" || v.lines[bootHead-1].text != fmt.Sprintf("line %d", bootHead-1) ||
		!strings.Contains(v.lines[bootHead].text, "501 lines not kept here") || v.lines[len(v.lines)-1].text != fmt.Sprintf("line %d", logMax+499) {
		t.Errorf("%d lines, at the cut %q, last %q", len(v.lines), v.lines[bootHead].text, v.lines[len(v.lines)-1].text)
	}

	// an older flk says what it needs; all machines of several: pick one
	v.bootWhy, v.boot = "needs flk 0.6.0 or later (this is 0.4.0)", false
	press(m, "b")
	if v.boot || !strings.Contains(v.note, "needs flk 0.6.0") {
		t.Errorf("old flk: %q", v.note)
	}
}

// What flk 0.4.0 to 0.8.0 record about a machine shows on its Overview:
// the root disk, the kernel it booted (and that the host has a newer one
// for its next start), its mounted directories.
func TestMachineFacts(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindMachine)
	send(m)
	s := screen(m)
	for _, want := range []string{"root disk 954MB (g in its menu grows it, until the next deploy)", "kernel    " + m.hostKernel().Version} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	mc := m.apps[m.nodes[m.cursor].app].Machines[0]
	same := mc
	same.Kernel = &flk.Kernel{Version: "6.18.62+", SHA256: m.hostKernel().SHA256}
	if got := ansi.Strip(m.kernelText(same)); got != "6.18.62+" {
		t.Errorf("the host's own kernel: %q", got)
	}
	// a machine still on the kernel from before the host got a newer one
	older := mc
	older.Kernel = &flk.Kernel{Version: "6.18.56+", SHA256: "before"}
	if got := ansi.Strip(m.kernelText(older)); got != "6.18.56+ · the host has "+m.hostKernel().Version+" now: it boots that at its next start" {
		t.Errorf("an older kernel: %q", got)
	}
	mc.Kernel = nil
	if m.kernelText(mc) != "" {
		t.Error("a flk without kernels on record says nothing")
	}

	// extend root disk: running, so flk restarts it for this
	press(m, "enter", "g")
	if m.form == nil || m.form.vals["size"] != "2" {
		t.Fatalf("extend form:\n%s", screen(m))
	}
	press(m, "backspace")
	typeText(m, "0")
	press(m, "enter")
	if m.form == nil || !strings.Contains(m.form.err, "it is 954MB now: grow only") {
		t.Fatalf("0GB is no growth: %+v", m.form)
	}
	press(m, "backspace")
	typeText(m, "3")
	press(m, "enter")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a minecraft-flk machine extend 225d58f615e7e6 --size 3 --restart" ||
		!strings.Contains(m.confirm.cmd.Warn, "from 954MB to 3GB") || !strings.Contains(m.confirm.cmd.Warn, "starts it again (--restart)") {
		t.Errorf("extend: %+v", m.confirm)
	}
}

// An app's ssh mounts (flk ssh mounts) show on its Overview and its
// machine's, and M in the app's menu unmounts one.
func TestSSHMounts(t *testing.T) {
	m := demoModel(t, 160, 48)
	withCheckApp(t, m) // the app the mount fixture is from
	goToKey(t, m, "app/"+checkApp)
	send(m)
	dir := fixtureJSON[[]flk.SSHMount](t, "ssh-mounts.json")[0].Dir
	if s := screen(m); !strings.Contains(s, "mounted /home/dev → "+dir+" (as dev)") {
		t.Fatalf("app overview:\n%s", s)
	}
	press(m, "enter", "M")
	if m.form == nil || m.form.vals["dir"] != dir {
		t.Fatalf("unmount form:\n%s", screen(m))
	}
	press(m, "enter")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a "+checkApp+" ssh unmount "+dir {
		t.Fatalf("unmount: %+v", m.confirm)
	}
	press(m, "esc")
	goToKey(t, m, "machine/"+checkApp+"/"+checkMachine)
	send(m)
	if s := screen(m); !strings.Contains(s, "mounted   /home/dev → ") {
		t.Errorf("machine overview:\n%s", s)
	}
	// an app without mounts has no unmount
	goTo(m, kindApp)
	press(m, "enter")
	if strings.Contains(screen(m), "M  unmount") {
		t.Errorf("minecraft-flk has nothing mounted:\n%s", screen(m))
	}
	if got := ansi.Strip(mountText(flk.SSHMount{Path: "/srv", Dir: "/mnt/x", ReadOnly: true, State: "machine stopped"})); got != "/srv → /mnt/x (as root, read-only) machine stopped: files there fail until it runs again" {
		t.Error(got)
	}
}

// Releases say their kernel and where another host sent them from; Config
// says each check's kind and interval, and the deploy's hooks; a backup a
// later --if-changed run found current says so.
func TestReleaseConfigBackupFacts(t *testing.T) {
	m := demoModel(t, 160, 48)
	rels := []flk.Release{
		{Version: 3, Current: true, Image: true, Source: "Dockerfile", Kernel: &flk.Kernel{Version: "6.18.62+", SHA256: "b"},
			Origin: &flk.Origin{Host: "mud", Path: "/home/dayne/spaceengineers.flk", Commit: "0123456789abcdef", Dirty: true}},
		{Version: 2, Image: true, Source: "Dockerfile", Kernel: &flk.Kernel{Version: "6.18.62+", SHA256: "b"}},
		{Version: 1, Image: true, Source: "Dockerfile", Kernel: &flk.Kernel{Version: "6.18.56+", SHA256: "a"}},
	}
	s := ansi.Strip(strings.Join(m.releaseLines(flk.App{Release: &flk.Release{Version: 3}}, rels, 120), "\n"))
	if !strings.Contains(s, "sent from mud:/home/dayne/spaceengineers.flk at 0123456789, with uncommitted changes") ||
		strings.Count(s, "kernel 6.18.62+") != 1 || !strings.Contains(s, "kernel 6.18.56+") {
		t.Errorf("releases:\n%s", s)
	}

	raw, _ := fixtures.FS.ReadFile("config-" + checkApp + ".json")
	s = ansi.Strip(strings.Join(configLines(string(raw), 120), "\n"))
	for _, want := range []string{"checks    up: log line \"^up$\" within 60s, then every 1m",
		"well: exec test ! -e /tmp/sick within 60s, then every 5m", "room: disk /data under 90% within 60s, then every 5m", "once: log line \"^up$\" within 60s\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	s = ansi.Strip(strings.Join(configLines(`{"machine_config": {"log_max_mb": 50}, "preflight": "bin/pre", "before_roll": ["bin/players", "--none"]}`, 120), "\n"))
	for _, want := range []string{"deploy    preflight: bin/pre (before anything changes; a failure stops the deploy)",
		"deploy    before_roll: bin/players --none (after the build, before the first machine", "log       console.log up to 50MB"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}

	bs := fixtureJSON[[]flk.Backup](t, "backups-skipped.json")
	s = ansi.Strip(strings.Join(backupLines(flk.Volume{ID: bs[0].VolumeID, Name: "data"}, bs), "\n"))
	if !strings.Contains(s, "current as of 2026-12-06 05:02Z: no machine running, and the volume wasn't written since") {
		t.Errorf("backups:\n%s", s)
	}
	v := fixtureJSON[[]flk.Volume](t, "volumes-restored-from-app.json")[0]
	if s := ansi.Strip(strings.Join(m.volumeOverview(flk.App{}, v), "\n")); !strings.Contains(s, "restored  from data-20261206T050227Z.ext4 of flkt-lazyflk-s1 (another app's backup)") {
		t.Errorf("volume:\n%s", s)
	}
}

// Volume menu F: another app's backup into a new volume of this app.
func TestRestoreFromApp(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindVolume)
	press(m, "enter", "F")
	if m.form == nil || m.form.vals["volume"] != "world" {
		t.Fatalf("form:\n%s", screen(m))
	}
	typeText(m, "minecraft-flk")
	press(m, "enter")
	if !strings.Contains(m.form.err, "that is this app") {
		t.Fatalf("its own app: %q", m.form.err)
	}
	press(m, "ctrl+u")
	for range "minecraft-flk" {
		press(m, "backspace")
	}
	typeText(m, "vintagestory-flk")
	press(m, "tab")
	for range "world" {
		press(m, "backspace")
	}
	typeText(m, "vsdata")
	press(m, "tab", "tab")
	typeText(m, "world")
	press(m, "enter")
	if !strings.Contains(m.form.err, "already has a volume world") {
		t.Fatalf("a name it has: %q", m.form.err)
	}
	typeText(m, "_vs")
	press(m, "enter")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a minecraft-flk volumes restore vsdata --from-app vintagestory-flk --as world_vs" {
		t.Fatalf("restore: %+v, form %+v", m.confirm, m.form)
	}
}

// After a deploy fails, l in its output opens the build's log.
func TestFailedDeployBuildLog(t *testing.T) {
	m := demoModel(t, 160, 48)
	fail := exec.Command("sh", "-c", "exit 1").Run()
	j := &job{title: "deploy ─ minecraft-flk", args: []string{"-a", "minecraft-flk", "deploy"}, line: "flk -a minecraft-flk deploy",
		started: m.now(), ended: m.now(), err: fail}
	m.addJob(j)
	m.shown = j
	if !strings.Contains(screen(m), "l build log") {
		t.Fatalf("no hint:\n%s", screen(m))
	}
	press(m, "l")
	send(m)
	if m.shown != nil || m.logs == nil || !strings.Contains(screen(m), "$ flk -a minecraft-flk releases log") {
		t.Errorf("build log:\n%s", screen(m))
	}
	ok := &job{args: []string{"-a", "minecraft-flk", "deploy"}, started: m.now(), ended: m.now()}
	stop := &job{args: []string{"-a", "minecraft-flk", "machine", "stop", "x"}, started: m.now(), ended: m.now(), err: fail}
	if ok.failedDeploy() != "" || stop.failedDeploy() != "" {
		t.Error("only a failed deploy has a build log to open")
	}
}

// A deploy from lazyflk runs the app's local hooks on this host: Config
// shows them, and the deploy's confirm names them, also when the form
// opened (d) before the app's config was in.
func TestDeployConfirmNamesLocalHooks(t *testing.T) {
	const app = "flkt-lazyflk-s5" // config-flkt-lazyflk-s5.json: a test app with both hooks
	m := demoModel(t, 160, 48)
	hc := *m.hc
	hc.Apps = append(append([]flk.App(nil), hc.Apps...), flk.App{Name: app, ConfigPath: "/x/flk.toml"})
	m.setContext(hc)
	goToKey(t, m, "app/"+app)
	if m.localHooks(app) != nil {
		t.Fatal("its config is in before anything asked for it")
	}
	press(m, "d") // the form opens at once; the config comes in behind it
	if m.form == nil {
		t.Fatalf("no deploy form:\n%s", screen(m))
	}
	send(m)
	press(m, "enter")
	if m.confirm == nil || m.confirm.cmd.Line() != "flk -a "+app+" deploy" {
		t.Fatalf("confirm: %+v\n%s", m.confirm, screen(m))
	}
	for _, want := range []string{"Runs on this host, as you:", "local_before: echo before $FLK_APP >> hooks.log", "local_after: echo after $FLK_DEPLOY_RESULT >> hooks.log"} {
		if !strings.Contains(m.confirm.cmd.Warn, want) {
			t.Errorf("no %q in %q", want, m.confirm.cmd.Warn)
		}
	}
	press(m, "esc")

	raw, _ := fixtures.FS.ReadFile("config-" + app + ".json")
	s := ansi.Strip(strings.Join(configLines(string(raw), 140), "\n"))
	for _, want := range []string{"deploy    preflight: true (before anything changes",
		"deploy    local_before: echo before $FLK_APP >> hooks.log (on the host flk deploy is typed at, first; a failure stops the deploy)",
		"deploy    local_after: echo after $FLK_DEPLOY_RESULT >> hooks.log (on that host, once the deploy is over, however it ended)"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}
	// minecraft-flk has none: its deploy says nothing of them
	goTo(m, kindApp)
	press(m, "enter")
	send(m)
	press(m, "d", "enter")
	if m.confirm == nil || strings.Contains(m.confirm.cmd.Warn, "local") {
		t.Errorf("an app without hooks: %+v", m.confirm)
	}
}

// An app's events drop its cached tab data, but not its config: the
// deploy form open on it still names the local hooks (it is read again
// when next asked for).
func TestEventsKeepConfigForDeploy(t *testing.T) {
	const app = "flkt-lazyflk-s5"
	m := demoModel(t, 160, 48)
	hc := *m.hc
	hc.Apps = append(append([]flk.App(nil), hc.Apps...), flk.App{Name: app, ConfigPath: "/x/flk.toml"})
	m.setContext(hc)
	goToKey(t, m, "app/"+app)
	press(m, "d")
	send(m)
	key := m.configSource(app).cmd
	m.cache[m.releasesSource(app).cmd] = &fetched{}
	m.eventsChanged(map[string]bool{app: true})
	if f := m.cache[key]; f == nil || !f.at.IsZero() || m.localHooks(app) == nil || m.cache[m.releasesSource(app).cmd] != nil {
		t.Fatalf("after an event: config %+v", m.cache[key])
	}
	press(m, "enter")
	if m.confirm == nil || !strings.Contains(m.confirm.cmd.Warn, "local_before: echo before") {
		t.Errorf("confirm: %+v", m.confirm)
	}
}
