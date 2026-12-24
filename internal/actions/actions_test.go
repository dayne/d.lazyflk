package actions

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func hostContext(t *testing.T) flk.HostContext {
	t.Helper()
	b, err := fixtures.FS.ReadFile("context-all.json")
	if err != nil {
		t.Fatal(err)
	}
	var hc flk.HostContext
	if err := json.Unmarshal(b, &hc); err != nil {
		t.Fatal(err)
	}
	return hc
}

// testApp is the app these tests act on, by name: the fixtures hold every
// app of the reference host, in whatever order it had that day.
const testApp = "minecraft-flk"

func mc(t *testing.T, hc flk.HostContext) flk.App {
	t.Helper()
	for _, a := range hc.Apps {
		if a.Name == testApp {
			return a
		}
	}
	t.Fatalf("no %s in the fixtures", testApp)
	return flk.App{}
}

func find(t *testing.T, acts []Action, label string) Action {
	t.Helper()
	for _, a := range acts {
		if a.Label == label {
			return a
		}
	}
	t.Fatalf("no action %q", label)
	return Action{}
}

func TestMachineActions(t *testing.T) {
	a := mc(t, hostContext(t))
	m := a.Machines[0] // running
	acts := For(Target{Kind: Machine, App: a, Machine: m})
	if d := find(t, acts, "start").Disabled; d != "already running" {
		t.Errorf("start: %q", d)
	}
	stop := find(t, acts, "stop")
	if got := stop.Command(nil).Line(); got != "flk -a minecraft-flk machine stop "+m.ID || stop.Confirm != Ask {
		t.Errorf("stop: %s", got)
	}

	m.State = "stopped" // should run but doesn't
	acts = For(Target{Kind: Machine, App: a, Machine: m})
	if find(t, acts, "start").Disabled != "" || find(t, acts, "restart").Disabled == "" ||
		!strings.Contains(find(t, acts, "stop").Help, "records it as stopped") {
		t.Error("stopped machine that should run")
	}
	m.DesiredState = "stopped"
	if find(t, For(Target{Kind: Machine, App: a, Machine: m}), "stop").Disabled != "already stopped" {
		t.Error("stopped machine")
	}
}

func TestAppActions(t *testing.T) {
	a := mc(t, hostContext(t))
	acts := For(Target{Kind: App, App: a, StateDir: "/home/u/.local/share/flk"})
	keys := map[string]bool{}
	for _, x := range acts {
		if keys[x.Key] {
			t.Errorf("key %s used twice", x.Key)
		}
		keys[x.Key] = true
	}
	d := find(t, acts, "deploy")
	if d.Disabled != "" || d.Command(nil).Line() != "flk -a minecraft-flk deploy" ||
		d.Command(map[string]string{"image": "ghcr.io/x/y:1"}).Line() != "flk -a minecraft-flk deploy --image ghcr.io/x/y:1" {
		t.Errorf("deploy: %q %s", d.Disabled, d.Command(nil).Line())
	}
	a.ConfigPath = ""
	if find(t, For(Target{Kind: App, App: a}), "deploy").Disabled == "" {
		t.Error("deploy needs config_path")
	}

	// secret values travel on stdin only
	set := find(t, acts, "set secret")
	c := set.Command(map[string]string{"name": "RCON_PASSWORD", "value": "hunter2"})
	if c.Line() != "flk -a minecraft-flk secrets set RCON_PASSWORD=-" || c.Stdin != "hunter2\n" ||
		strings.Contains(c.Line()+c.Warn, "hunter2") {
		t.Errorf("set: %s stdin %q warn %q", c.Line(), c.Stdin, c.Warn)
	}
	c = set.Command(map[string]string{"name": "X", "value": "v", "stage": "later"})
	if c.Line() != "flk -a minecraft-flk secrets set X=- --stage" {
		t.Errorf("staged: %s", c.Line())
	}
	if set.Check(map[string]string{"value": "v"}) != "name is required" {
		t.Error("name is required")
	}

	if got := find(t, acts, "scale").Command(map[string]string{"count": "0"}); got.Line() != "flk -a minecraft-flk scale count 0" ||
		!strings.Contains(got.Warn, "destroyed") {
		t.Errorf("scale: %s %q", got.Line(), got.Warn)
	}
	if find(t, acts, "scale").Check(map[string]string{"count": "two"}) == "" {
		t.Error("scale wants a number")
	}
	if find(t, acts, "resume").Disabled != "nothing to resume" {
		t.Error("resume with everything running")
	}
	des := find(t, acts, "destroy app")
	if des.Confirm != Type || des.TypeName != "minecraft-flk" ||
		des.Command(nil).Line() != "flk apps destroy minecraft-flk --yes" ||
		!strings.Contains(des.Command(nil).Warn, "External volume files are kept") {
		t.Errorf("destroy: %+v %s", des, des.Command(nil).Warn)
	}
	nv := find(t, acts, "new volume").Command(map[string]string{"name": "data", "size": "5", "path": "/big/data.ext4", "from": "/srv/old data"})
	if nv.Line() != "flk -a minecraft-flk volumes create data --size 5 --path /big/data.ext4 --from-dir '/srv/old data'" {
		t.Errorf("create: %s", nv.Line())
	}
}

// Roll back offers kept, healthy, older releases, and passes --no-rollback.
func TestRollback(t *testing.T) {
	a := mc(t, hostContext(t))
	var rels []flk.Release
	b, _ := fixtures.FS.ReadFile("releases-minecraft-flk.json")
	json.Unmarshal(b, &rels)
	cur := a.Release.Version
	r := find(t, For(Target{Kind: App, App: a}), "roll back") // releases not loaded yet
	if r.Disabled != "" || r.Fields[0].Choices != nil || strings.Join(r.Command(nil).Args, " ") != "-a minecraft-flk releases rollback" {
		t.Errorf("unloaded: %+v %v", r, r.Command(nil).Args)
	}
	// a failed release is never offered
	rels = append(rels, flk.Release{Version: cur + 1, Image: true, Status: "failed", Failure: "check port: nothing on :25565"})
	r = find(t, For(Target{Kind: App, App: a, Releases: rels}), "roll back")
	var want []string
	for i := len(rels) - 1; i >= 0; i-- {
		if rels[i].Image && !rels[i].Failed() && rels[i].Version != cur {
			want = append(want, "v"+strconv.Itoa(rels[i].Version))
		}
	}
	if len(want) == 0 || strings.Join(r.Fields[0].Choices, " ") != strings.Join(want, " ") || r.Confirm != Ask || !r.Long {
		t.Errorf("choices %v, want %v", r.Fields[0].Choices, want)
	}
	c := r.Command(map[string]string{"checks": "leave it"})
	if strings.Join(c.Args, " ") != "-a minecraft-flk releases rollback "+want[0]+" --no-rollback" ||
		!strings.Contains(c.Warn, "Volumes stay as they are") || !strings.Contains(c.Warn, "--no-rollback") {
		t.Errorf("%v / %s", c.Args, c.Warn)
	}
	// stranded on the failed release: current comes first
	stuck := a
	stuck.Machines = append([]flk.Machine(nil), a.Machines...)
	stuck.Machines[0].Release = cur + 1
	r = find(t, For(Target{Kind: App, App: stuck, Releases: rels}), "roll back")
	if r.Fields[0].Choices[0] != "v"+strconv.Itoa(cur) || len(r.Fields[0].Choices) != len(want)+1 {
		t.Errorf("stranded: %v", r.Fields[0].Choices)
	}
	var none []flk.Release
	for _, x := range rels {
		x.Image = x.Version == cur
		none = append(none, x)
	}
	if d := find(t, For(Target{Kind: App, App: a, Releases: none}), "roll back").Disabled; !strings.Contains(d, "keep_releases") {
		t.Errorf("nothing kept: %q", d)
	}
	d := find(t, For(Target{Kind: App, App: a}), "deploy")
	if got := strings.Join(d.Command(map[string]string{"checks": "leave it"}).Args, " "); got != "-a minecraft-flk deploy --no-rollback" {
		t.Errorf("deploy: %s", got)
	}
	if got := strings.Join(d.Command(nil).Args, " "); got != "-a minecraft-flk deploy" {
		t.Errorf("deploy default: %s", got)
	}
}

// Verify and restore as new work while the machine runs (flk 4ff9e9b).
func TestVerifyAndRestoreAs(t *testing.T) {
	hc := hostContext(t)
	a := mc(t, hc)
	v := a.Volumes[0] // attached to the running machine
	b := []flk.Backup{{File: v.Name + "-20261013T111353Z.ext4", Volume: v.Name, VolumeID: v.ID}, {File: v.Name + "-20261013T100001Z.ext4", Volume: v.Name, VolumeID: v.ID}}
	acts := For(Target{Kind: Volume, App: a, Volume: v, Backups: b, StateDir: hc.Flk.StateDir})
	if find(t, acts, "restore").Disabled == "" {
		t.Error("restore in place needs the machine stopped")
	}
	as := find(t, acts, "restore as new")
	if as.Disabled != "" || as.Confirm != Ask {
		t.Fatalf("%+v", as)
	}
	if got := strings.Join(as.Command(nil).Args, " "); got != "-a minecraft-flk volumes restore world "+b[0].File+" --as world_restored" {
		t.Errorf("%s", got)
	}
	for _, bad := range []string{"world", "world-copy", "World", strings.Repeat("x", 31)} {
		if as.Check(map[string]string{"as": bad}) == "" {
			t.Errorf("%q accepted", bad)
		}
	}
	if restoredName(strings.Repeat("v", 30)) != strings.Repeat("v", 21)+"_restored" {
		t.Error("long names")
	}
	ver := find(t, acts, "verify")
	if got := strings.Join(ver.Command(nil).Args, " "); got != "-a minecraft-flk volumes verify world --backup "+b[0].File {
		t.Errorf("verify default: %s", got)
	}
	for val, want := range map[string]string{"all": "--all", b[1].File: "--backup " + b[1].File} {
		if got := strings.Join(ver.Command(map[string]string{"backup": val}).Args, " "); got != "-a minecraft-flk volumes verify world "+want {
			t.Errorf("verify %q: %s", val, got)
		}
	}
	cp := find(t, acts, "copy")
	if got := strings.Join(cp.Command(map[string]string{"dest": "nas:/b"}).Args, " "); got != "-a minecraft-flk volumes copy world --backup "+b[0].File+" --dest nas:/b" ||
		cp.Confirm != Ask || !strings.Contains(cp.Command(nil).Warn, "backup_copy_to/minecraft-flk/world/") {
		t.Errorf("copy: %s / %s", got, cp.Command(nil).Warn)
	}
	if ver.Confirm != NoConfirm || find(t, For(Target{Kind: Volume, App: a, Volume: v}), "verify").Disabled == "" {
		t.Error("verify only reads; it waits for the backups list")
	}
}

// Backups of destroyed apps: kept unless asked (flk 1bdb910).
func TestDestroyBackups(t *testing.T) {
	hc := hostContext(t)
	d := find(t, For(Target{Kind: App, App: mc(t, hc)}), "destroy app")
	if c := d.Command(nil); strings.Join(c.Args, " ") != "apps destroy minecraft-flk --yes" || !strings.Contains(c.Warn, "backups are kept") {
		t.Errorf("%v %s", c.Args, c.Warn)
	}
	if c := d.Command(map[string]string{"backups": "delete"}); strings.Join(c.Args, " ") != "apps destroy minecraft-flk --yes --with-backups" {
		t.Errorf("%v", c.Args)
	}
	p := find(t, For(Target{Kind: Host, Apps: hc.Apps}), "prune backups")
	if p.Confirm != Type || strings.Join(p.Command(nil).Args, " ") != "apps prune --backups" {
		t.Errorf("%+v", p)
	}
}

// Roll back with volumes needs a before-deploy backup of every attached
// volume from the target release (flk 3f618a4).
func TestRollbackWithVolumes(t *testing.T) {
	a := mc(t, hostContext(t))
	v := a.Volumes[0]
	cur := a.Release.Version
	rels := []flk.Release{{Version: cur - 1, Image: true}, {Version: cur, Image: true, Current: true}}
	pre := []flk.Backup{{File: "w.ext4", VolumeID: v.ID, Volume: v.Name, Reason: "before_deploy", Release: cur - 1, ForRelease: cur}}
	to := fmt.Sprintf("v%d", cur-1)
	r := find(t, For(Target{Kind: App, App: a, Releases: rels, Backups: pre}), "roll back")
	vals := map[string]string{"to": to, "volumes": "back to then"}
	if why := r.Check(vals); why != "" {
		t.Fatal(why)
	}
	c := r.Command(vals)
	if strings.Join(c.Args, " ") != "-a minecraft-flk releases rollback "+to+" --with-volumes" || !strings.Contains(c.Warn, "backed up first") {
		t.Errorf("%v / %s", c.Args, c.Warn)
	}
	if strings.Contains(strings.Join(r.Command(nil).Args, " "), "--with-volumes") {
		t.Error("volumes stay as they are by default")
	}
	r = find(t, For(Target{Kind: App, App: a, Releases: rels, Backups: []flk.Backup{{VolumeID: v.ID, Release: cur - 1}}}), "roll back")
	if why := r.Check(vals); !strings.Contains(why, "no before-deploy backup from "+to+" of world") {
		t.Errorf("an ordinary backup doesn't count: %q", why)
	}
	noVols := a
	noVols.Volumes = nil
	for _, f := range find(t, For(Target{Kind: App, App: noVols, Releases: rels}), "roll back").Fields {
		if f.Name == "volumes" {
			t.Error("no volumes, no choice")
		}
	}
}

// Move needs the machine stopped, and a dir or a file (flk 63db57f).
func TestVolumeMove(t *testing.T) {
	hc := hostContext(t)
	a := mc(t, hc)
	v := a.Volumes[0]
	if find(t, For(Target{Kind: Volume, App: a, Volume: v, StateDir: hc.Flk.StateDir}), "move").Disabled == "" {
		t.Error("its machine is running")
	}
	a.Machines = nil
	mv := find(t, For(Target{Kind: Volume, App: a, Volume: v, StateDir: hc.Flk.StateDir}), "move")
	if mv.Disabled != "" || mv.Check(nil) == "" || mv.Check(map[string]string{"dir": "/x", "path": "/y"}) == "" {
		t.Errorf("%+v", mv)
	}
	c := mv.Command(map[string]string{"dir": "/data/big"})
	if strings.Join(c.Args, " ") != "-a minecraft-flk volumes move world --dir /data/big" || !strings.Contains(c.Warn, "is kept for you to delete") {
		t.Errorf("%v / %s", c.Args, c.Warn)
	}
	if got := strings.Join(mv.Command(map[string]string{"path": "/data/w.ext4"}).Args, " "); got != "-a minecraft-flk volumes move world --path /data/w.ext4" {
		t.Error(got)
	}
}

func TestVolumeActions(t *testing.T) {
	a := mc(t, hostContext(t))
	v := a.Volumes[0] // external, attached to the running machine
	acts := For(Target{Kind: Volume, App: a, Volume: v, StateDir: "/home/u/.local/share/flk"})
	if b := find(t, acts, "back up").Command(nil).Line(); b != "flk -a minecraft-flk volumes backup world" {
		t.Errorf("backup: %s", b)
	}
	if d := find(t, acts, "extend").Disabled; !strings.HasPrefix(d, "machine "+a.Machines[0].ID) {
		t.Errorf("extend while running: %q", d)
	}
	if find(t, acts, "unregister").Disabled == "" || find(t, acts, "destroy with data").Disabled == "" {
		t.Error("attached volumes can't be destroyed")
	}

	a.Machines[0].State = "stopped"
	backups := []flk.Backup{{File: "world-2.ext4", VolumeID: v.ID}, {File: "other.ext4", VolumeID: "vol_x"}, {File: "world-1.ext4", VolumeID: v.ID}}
	acts = For(Target{Kind: Volume, App: a, Volume: v, Backups: backups, StateDir: "/home/u/.local/share/flk"})
	r := find(t, acts, "restore")
	if r.Disabled != "" || strings.Join(r.Fields[0].Choices, " ") != "world-2.ext4 world-1.ext4" || r.Confirm != Type {
		t.Errorf("restore: %+v", r)
	}
	if got := r.Command(nil).Line(); got != "flk -a minecraft-flk volumes restore world world-2.ext4" {
		t.Errorf("restore defaults to the newest: %s", got)
	}
	if got := find(t, acts, "extend").Command(map[string]string{"size": "50"}).Line(); got != "flk -a minecraft-flk volumes extend world --size 50" {
		t.Errorf("extend: %s", got)
	}
	if find(t, For(Target{Kind: Volume, App: a, Volume: v}), "restore").Disabled == "" {
		t.Error("restore before backups load")
	}

	a.Volumes[0].AttachedMachine = ""
	a.Volumes[0].Path = "/home/u/.local/share/flk/apps/minecraft-flk/volumes/world.ext4"
	acts = For(Target{Kind: Volume, App: a, Volume: a.Volumes[0], StateDir: "/home/u/.local/share/flk"})
	if d := find(t, acts, "destroy"); d.Disabled != "" || d.Command(nil).Line() != "flk -a minecraft-flk volumes destroy "+v.ID {
		t.Errorf("destroy: %+v", d)
	}
}

func TestHostActions(t *testing.T) {
	hc := hostContext(t)
	probs := []flk.DoctorCheck{{Label: "port helper", Status: "warn", Hint: "sudo /home/u/flk/setup-host.sh"}}
	acts := For(Target{Kind: Host, Apps: hc.Apps, Problems: probs})
	if find(t, acts, "stop all").Command(nil).Line() != "flk stop-all" || find(t, acts, "resume all").Disabled == "" {
		t.Error("host lifecycle")
	}
	for _, a := range acts { // a flk before 0.17.0 has no stop-all --check
		if a.Label == "safe to reboot?" {
			t.Error("safe to reboot? without flk's --check")
		}
	}
	var h flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	ask := find(t, For(Target{Kind: Host, Apps: hc.Apps, Help: &h}), "safe to reboot?")
	if c := ask.Command(nil); c.Line() != "flk stop-all --check --json" || !c.Read || !ask.Read || c.Exits[2] == "" || c.Shape != ShapeStopCheck || ask.Confirm != Ask {
		t.Errorf("safe to reboot?: %+v", ask)
	}
	c := find(t, acts, "copy: sudo /home/u/flk/setup-host.sh")
	if c.View != ViewCopy || c.Copy != "sudo /home/u/flk/setup-host.sh" {
		t.Errorf("root step: %+v", c)
	}
}

func TestFix(t *testing.T) {
	hc := hostContext(t)
	id := mc(t, hc).Machines[0].ID
	for _, c := range []struct{ step, label, line string }{
		{"minecraft-flk: machine " + id + " [mellow] should be running but isn't (it exited, or the host restarted); " +
			"see why: flk logs -i " + id + " --no-tail; bring it back: flk resume",
			"fix: flk -a minecraft-flk resume", "flk -a minecraft-flk resume"},
		{"minecraft-flk: machine " + id + " [m] kept failing; its restart policy gave up after 5 restarts: flk logs -i " +
			id + " --no-tail, fix, then flk machine start " + id,
			"fix: flk -a minecraft-flk machine start " + id, "flk -a minecraft-flk machine start " + id},
		{"minecraft-flk: [[mounts]] source 'world' needs 2 more volumes: flk volumes create world --size 1 (run 2 times)",
			"fix: flk -a minecraft-flk volumes create world --size 1", "flk -a minecraft-flk volumes create world --size 1"},
		{"minecraft-flk: deploy the first release: flk deploy", "fix: flk -a minecraft-flk deploy", "flk -a minecraft-flk deploy"},
		{"minecraft-flk: no machines; flk deploy (or flk scale count 1)", "fix: flk -a minecraft-flk deploy", "flk -a minecraft-flk deploy"},
		{"minecraft-flk: flk doesn't know where minecraft-flk's flk.toml is: run flk launch --no-deploy (or flk deploy) once in its directory",
			"copy: flk launch --no-deploy", ""},
		{"optional: 1 destroyed app still have container images -> flk apps prune", "fix: flk apps prune", "flk apps prune"},
		{"optional: port helper (forwarding [[services.ports]]) -> sudo /home/u/flk/setup-host.sh",
			"copy: sudo /home/u/flk/setup-host.sh", ""},
	} {
		act, ok := Fix(c.step, hc.Apps)
		if !ok || act.Label != c.label {
			t.Errorf("%s\n  got %q %v", c.step, act.Label, ok)
			continue
		}
		if c.line != "" && act.Command(nil).Line() != c.line {
			t.Errorf("%s\n  runs %s", c.step, act.Command(nil).Line())
		}
		if c.line == "" && act.View != ViewCopy {
			t.Errorf("%s: should be copy only", c.step)
		}
	}
	if _, ok := Fix("minecraft-flk: host port tcp/25565 is held by another machine; this one gets it when that stops", hc.Apps); ok {
		t.Error("no command, no fix")
	}
	// a hostile-looking command is never run
	if act, _ := Fix("x: flk machine start $(reboot)", hc.Apps); act.View != ViewCopy {
		t.Errorf("ran %+v", act)
	}
}

// flk 821f84b: a machine left on a failed release; roll back is the fix.
func TestFixFailedRelease(t *testing.T) {
	apps := hostContext(t).Apps
	step := testApp + ": machine 225d58f615e7e6 [mellow-aurora-7882] is on v10, which failed its health checks (left by --no-rollback): " +
		"see flk logs -i 225d58f615e7e6 --no-tail; then flk releases rollback, or fix and flk deploy"
	f, ok := Fix(step, apps)
	if !ok || f.Label != "fix: flk -a minecraft-flk releases rollback" || f.Confirm != Ask || !f.Long {
		t.Errorf("%+v", f)
	}
	if f, ok := Fix(strings.Replace(step, "flk releases rollback,", "flk releases rollback v2,", 1), apps); !ok || f.Label != "fix: flk -a minecraft-flk releases rollback v2" {
		t.Errorf("with a version: %+v", f)
	}
	if _, ok := Fix(testApp+": optional: flk.toml: unknown key kill_timout (did you mean kill_timeout?); flk ignores it", apps); ok {
		t.Error("a config warning has no command to run")
	}
}

func TestArgTokens(t *testing.T) {
	for in, want := range map[string]string{
		"ID...":               "ID...",
		"LOCAL[:REMOTE] [ID]": "LOCAL[:REMOTE]|[ID]",
		"ID|NAME [BACKUP]":    "ID|NAME|[BACKUP]",
		"[ID|NAME...]":        "[ID|NAME...]",
		"":                    "",
	} {
		if got := strings.Join(argTokens(in), "|"); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if f, m := optionSwitch([]string{"-i", "--instance ID"}); f != "--instance" || m != "ID" {
		t.Errorf("%s %s", f, m)
	}
}

// The palette covers flk's whole command table and builds argv from forms.
func TestPalette(t *testing.T) {
	b, _ := fixtures.FS.ReadFile("help-all.json")
	var h flk.Help
	json.Unmarshal(b, &h)
	entries := Palette(h, "minecraft-flk", false)
	byName := map[string]Entry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	for _, n := range []string{"machine start", "volumes backup", "volumes restore", "logs", "proxy", "ssh console", "apps destroy"} {
		if _, ok := byName[n]; !ok {
			t.Errorf("no %s", n)
		}
	}
	if _, ok := byName["machine"]; ok {
		t.Error("parents with subcommands aren't entries")
	}
	run := func(name string, vals map[string]string) string { return byName[name].Action.Command(vals).Line() }
	if got := run("logs", map[string]string{"--instance": "225d", "--lines": "5", "--no-tail": "yes"}); got != "flk -a minecraft-flk logs --instance 225d --lines 5 --no-tail" {
		t.Errorf("logs: %s", got)
	}
	if got := run("machine start", map[string]string{"arg0": "a b"}); got != "flk -a minecraft-flk machine start a b" {
		t.Errorf("variadic: %s", got)
	}
	if got := run("volumes restore", map[string]string{"arg0": "world"}); got != "flk -a minecraft-flk volumes restore world" {
		t.Errorf("restore: %s", got)
	}
	if c := byName["volumes restore"].Action.Command(map[string]string{"arg0": "world"}); c.TypeName != "world" {
		t.Errorf("restore confirm: %+v", c)
	}
	if got := run("doctor", nil); got != "flk doctor" || byName["doctor"].Action.Confirm != NoConfirm {
		t.Errorf("doctor: %s", got)
	}
	if got := run("resume", nil); got != "flk resume" {
		t.Errorf("resume scopes to every app by default: %s", got)
	}
	if c := byName["console"].Action.Command(map[string]string{"--send": "save-all"}); c.Interactive || c.Line() != "flk -a minecraft-flk console --send save-all" {
		t.Errorf("console --send: %+v", c)
	}
	if !byName["console"].Action.Command(nil).Interactive {
		t.Error("console attaches")
	}
	if byName["launch"].Action.Disabled == "" || byName["secrets set"].Action.Disabled == "" {
		t.Error("launch and secrets set don't run from lazyflk")
	}
	if Palette(h, "", true)[0].Action.Disabled != "" { // context: read-only is fine
		t.Error("read-only commands stay available")
	}
}

// flk exec and the shell (flk 25b23ad): run one command, or hand over a
// shell; both need the machine running.
func TestExecActions(t *testing.T) {
	a := mc(t, hostContext(t))
	m := a.Machines[0]
	acts := For(Target{Kind: Machine, App: a, Machine: m})
	run := find(t, acts, "run a command")
	c := run.Command(map[string]string{"cmd": "ls -la /data | head", "user": "minecraft"})
	if strings.Join(c.Args, "\x00") != strings.Join([]string{"-a", "minecraft-flk", "exec", "-i", m.ID, "--user", "minecraft", "--", "sh", "-c", "ls -la /data | head"}, "\x00") ||
		run.Confirm != Ask || !strings.Contains(c.Warn, "as minecraft") {
		t.Errorf("%q / %s", c.Args, c.Warn)
	}
	if run.Check(nil) == "" {
		t.Error("a command is required")
	}
	if got := strings.Join(run.Command(map[string]string{"cmd": "/app/server --version", "how": "as is"}).Args, " "); got != "-a minecraft-flk exec -i "+m.ID+" -- /app/server --version" {
		t.Errorf("no shell: %s", got)
	}
	shell := find(t, acts, "shell")
	if c := shell.Command(nil); !c.Interactive || strings.Join(c.Args, " ") != "-a minecraft-flk ssh console "+m.ID {
		t.Errorf("shell as root: %q", c.Args)
	}
	if c := shell.Command(map[string]string{"user": " minecraft "}); strings.Join(c.Args, " ") != "-a minecraft-flk ssh console "+m.ID+" --user minecraft" {
		t.Errorf("shell as a user: %q", c.Args)
	}
	m.State = "stopped"
	for _, act := range For(Target{Kind: Machine, App: a, Machine: m}) {
		if (act.Label == "shell" || act.Label == "run a command") && act.Disabled != "not running" {
			t.Errorf("%s: %q", act.Label, act.Disabled)
		}
	}
}

// The palette puts exec's command after "--", flk's options before it;
// a shell or exec --tty gets the terminal, ssh console -C doesn't.
func TestPaletteExec(t *testing.T) {
	h := flk.Help{Commands: []flk.Command{
		{Name: "exec", Args: "CMD...", Blocks: "", Options: []flk.Option{{Switches: []string{"-i", "--instance ID"}}, {Switches: []string{"--user USER"}}, {Switches: []string{"-t", "--tty"}}}},
		{Name: "ssh", Subcommands: []flk.Command{{Name: "console", Args: "[ID]", Blocks: "an interactive shell needs a terminal",
			Options: []flk.Option{{Switches: []string{"-C", "--command CMD"}}, {Switches: []string{"--send TEXT"}}}}}},
	}}
	var exec, ssh Entry
	for _, e := range Palette(h, "minecraft-flk", false) {
		switch e.Name {
		case "exec":
			exec = e
		case "ssh console":
			ssh = e
		}
	}
	vals := map[string]string{"-a": "minecraft-flk", "--user": "mc"}
	for _, f := range exec.Action.Fields {
		if f.Label == "CMD..." {
			vals[f.Name] = "ls -la /server"
		}
	}
	c := exec.Action.Command(vals)
	if got := strings.Join(c.Args, " "); got != "-a minecraft-flk exec --user mc -- ls -la /server" || c.Interactive {
		t.Errorf("exec: %s", got)
	}
	vals["--tty"] = "yes"
	if !exec.Action.Command(vals).Interactive {
		t.Error("exec --tty needs the terminal")
	}
	if !ssh.Action.Command(map[string]string{"-a": "minecraft-flk"}).Interactive ||
		ssh.Action.Command(map[string]string{"-a": "minecraft-flk", "--command": "uptime"}).Interactive {
		t.Error("ssh console: a shell, unless -C")
	}
}

// volumes create --owner (flk a6c6975) is offered only by a flk that lists
// it; an older flk gets the form without it.
func TestVolumeCreateOwner(t *testing.T) {
	a := mc(t, hostContext(t))
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	if err := json.Unmarshal(b, &help); err != nil {
		t.Fatal(err)
	}
	if !help.HasOption([]string{"volumes", "create"}, "--owner") || help.HasOption([]string{"volumes", "create"}, "--own") ||
		help.HasOption([]string{"volumes", "nope"}, "--owner") || !help.HasOption([]string{"volumes", "create"}, "--size") {
		t.Error("HasOption")
	}
	create := find(t, For(Target{Kind: App, App: a, Help: &help}), "new volume")
	c := create.Command(map[string]string{"name": "data", "owner": " 1000:1000 "})
	if got := strings.Join(c.Args, " "); got != "-a "+a.Name+" volumes create data --size 1 --owner 1000:1000" {
		t.Errorf("with --owner: %s", got)
	}
	for _, f := range find(t, For(Target{Kind: App, App: a}), "new volume").Fields {
		if f.Name == "owner" {
			t.Error("a flk without --owner (or its help not loaded yet) shouldn't get the field")
		}
	}
}

// flk start|stop|restart (a6c6975) for all of an app's machines, offered
// by a flk that has them; stop all moves to p.
func TestAppLifecycle(t *testing.T) {
	a := mc(t, hostContext(t)) // one machine, running
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	json.Unmarshal(b, &help)
	if !help.HasCommand("start") || !help.HasCommand("volumes", "create") || help.HasCommand("nope") || help.HasCommand() {
		t.Error("HasCommand")
	}
	acts := For(Target{Kind: App, App: a, Help: &help})
	start, stop, restart := find(t, acts, "start"), find(t, acts, "stop"), find(t, acts, "restart")
	if start.Key != "s" || start.Disabled != "all running" || stop.Key != "S" || stop.Confirm != Ask || restart.Key != "R" {
		t.Errorf("start %+v\nstop %+v\nrestart %+v", start, stop, restart)
	}
	if got := stop.Command(nil); got.Line() != "flk -a "+a.Name+" stop" || !strings.Contains(got.Warn, "also after a reboot") {
		t.Errorf("stop: %s / %s", got.Line(), got.Warn)
	}
	if got := restart.Command(nil).Line(); got != "flk -a "+a.Name+" restart" {
		t.Errorf("restart: %s", got)
	}
	if find(t, acts, "stop all").Key != "p" {
		t.Error("stop all moved to p")
	}
	keys := map[string]string{}
	for _, act := range acts {
		if act.Key == "" {
			continue
		}
		if other, dup := keys[act.Key]; dup {
			t.Errorf("key %s: %s and %s", act.Key, other, act.Label)
		}
		keys[act.Key] = act.Label
	}
	for _, act := range For(Target{Kind: App, App: a}) {
		if act.Label == "start" || act.Label == "restart" {
			t.Errorf("an older flk (or help not loaded) has no app-level %s", act.Label)
		}
	}
}

func TestTargetApp(t *testing.T) {
	for _, c := range []struct {
		cmd  Command
		want string
	}{
		{Command{Args: []string{"-a", "flkt-x", "machine", "stop", "id"}}, "flkt-x"},
		{Command{Args: []string{"--app", "minecraft-flk", "deploy"}}, "minecraft-flk"},
		{Command{Args: []string{"--app=flkt-y", "stop"}}, "flkt-y"},
		{Command{Args: []string{"apps", "destroy", "mqtt-flk", "--yes"}}, "mqtt-flk"},
		{Command{Args: []string{"stop-all"}}, ""},
		{Command{Args: []string{"exec", "--", "-a", "flkt-x"}}, ""}, // after --: the machine's, not flk's
		{Command{Program: "podman", Args: []string{"-a", "flkt-x"}}, ""},
	} {
		if got := TargetApp(c.cmd); got != c.want {
			t.Errorf("%v: %q, want %q", c.cmd.Args, got, c.want)
		}
	}
}

// flk R1: deploy can skip its before-deploy backup, and the host can free
// podman's store; both only where this flk lists them.
func TestNoBackupAndFreeSpace(t *testing.T) {
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	if err := json.Unmarshal(b, &help); err != nil {
		t.Fatal(err)
	}
	a := mc(t, hostContext(t))
	d := find(t, For(Target{Kind: App, App: a, Help: &help}), "deploy")
	if got := d.Command(map[string]string{"backup": "skip it"}); got.Line() != "flk -a minecraft-flk deploy --no-backup" ||
		!strings.Contains(got.Warn, "No before-deploy backup") {
		t.Errorf("skip: %s / %s", got.Line(), got.Warn)
	}
	if got := d.Command(nil).Line(); got != "flk -a minecraft-flk deploy" {
		t.Errorf("default: %s", got)
	}
	for _, f := range find(t, For(Target{Kind: App, App: a}), "deploy").Fields {
		if f.Name == "backup" {
			t.Error("an older flk has no --no-backup")
		}
	}

	free := find(t, For(Target{Kind: Host, Help: &help}), "free space")
	if got := free.Command(nil).Line(); got != "flk images prune --dry-run" {
		t.Errorf("default looks first: %s", got)
	}
	if got := free.Command(map[string]string{"how": "remove them"}).Line(); got != "flk images prune" || free.Confirm != Ask {
		t.Errorf("remove: %s", got)
	}
	for _, x := range For(Target{Kind: Host}) {
		if x.Label == "free space" || x.Label == "settings" {
			t.Errorf("an older flk has no %s", x.Label)
		}
	}
	keys := map[string]bool{}
	for _, x := range For(Target{Kind: Host, Help: &help, HostConfig: &flk.HostConfig{File: "/h.toml"}}) {
		if keys[x.Key] {
			t.Errorf("host key %s used twice", x.Key)
		}
		keys[x.Key] = true
	}
}

// Volume menu o: flk files chown on the volume's root, machine stopped.
func TestVolumeOwner(t *testing.T) {
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	json.Unmarshal(b, &help)
	hc := hostContext(t)
	a := mc(t, hc)
	v := a.Volumes[0]
	tg := Target{Kind: Volume, App: a, Volume: v, StateDir: hc.Flk.StateDir, Help: &help}
	if find(t, For(tg), "owner").Disabled == "" {
		t.Error("its machine is running")
	}
	tg.App.Machines = nil
	o := find(t, For(tg), "owner")
	if o.Disabled != "" || o.Check(nil) == "" || o.Check(map[string]string{"owner": "mc:mc"}) == "" || o.Check(map[string]string{"owner": "1000"}) != "" {
		t.Errorf("%+v", o)
	}
	if got := o.Command(map[string]string{"owner": "1000:1000"}).Line(); got != "flk -a minecraft-flk files chown 1000:1000 world:/" {
		t.Error(got)
	}
	if got := o.Command(map[string]string{"owner": "1000", "what": "everything in it"}).Line(); got != "flk -a minecraft-flk files chown 1000 world:/ --recursive" {
		t.Error(got)
	}
	keys := map[string]bool{}
	for _, x := range For(tg) {
		if keys[x.Key] {
			t.Errorf("volume key %s used twice", x.Key)
		}
		keys[x.Key] = true
	}
	tg.Help = nil
	for _, x := range For(tg) {
		if x.Label == "owner" {
			t.Error("an older flk has no files chown")
		}
	}
}

// flk 1cb50a2: the settings form sets a list (bind=A,B) and unsets a key
// the admin emptied; an older flk gets neither.
func TestHostSettingsListsAndUnset(t *testing.T) {
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	json.Unmarshal(b, &help)
	cfg := &flk.HostConfig{File: "/h/host.toml", Settings: map[string]any{
		"backup_dir": "/b", "backup_keep": float64(7), "bind": []any{"10.0.0.1", "10.0.0.2"}}}
	set, ok := HostSettings(Target{Kind: Host, Help: &help, HostConfig: cfg}, "")
	if !ok || set.Disabled != "" {
		t.Fatalf("%+v", set)
	}
	shown := map[string]string{} // as the form holds them: every field, prefilled
	number := map[string]bool{}
	for _, f := range set.Fields {
		shown[f.Name] = f.Default
		number[f.Name] = f.Number
	}
	// flk 0.7.0's keys come from its help; [peers] is a table, which config
	// set can't write: left to the file, with a note
	if _, ok := shown["peers"]; ok || !number["disk_warn_percent"] || !number["backup_warn_days"] || number["name"] ||
		!strings.Contains(strings.Join(set.Notes, "\n"), "[peers] is a table: edit /h/host.toml") {
		t.Errorf("fields %v, notes %q", shown, set.Notes)
	}
	if shown["bind"] != "10.0.0.1, 10.0.0.2" || set.Check(shown) != "nothing changed" {
		t.Errorf("unchanged: %v / %q", shown, set.Check(shown))
	}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range shown {
			m[a] = b
		}
		m[k] = v
		return m
	}
	if got := set.Command(with("bind", "10.0.0.1, 10.0.0.3")).Line(); got != "flk config set bind=10.0.0.1,10.0.0.3" {
		t.Error(got)
	}
	c := set.Command(with("backup_dir", ""))
	if c.Line() != "flk config unset backup_dir" || !strings.Contains(c.Warn, "Removes backup_dir from /h/host.toml") {
		t.Errorf("%s / %s", c.Line(), c.Warn)
	}
	if got := set.Command(with("address", "")).Line(); got != "flk config set" || set.Check(with("address", "")) != "nothing changed" {
		t.Errorf("a key that isn't set can't be unset: %s", got)
	}
	both := with("backup_dir", "")
	both["backup_keep"] = "9"
	if why := set.Check(both); !strings.Contains(why, "one at a time") {
		t.Errorf("set and unset: %q", why)
	}

	// an older flk: one value per key, no unset
	var old flk.Help
	json.Unmarshal(b, &old)
	for i := range old.Commands {
		if old.Commands[i].Name == "config" {
			var subs []flk.Command
			for _, sc := range old.Commands[i].Subcommands {
				if sc.Name != "unset" {
					subs = append(subs, sc)
				}
			}
			old.Commands[i].Subcommands = subs
		}
	}
	set, _ = HostSettings(Target{Kind: Host, Help: &old, HostConfig: cfg}, "")
	for _, f := range set.Fields {
		if f.Name == "bind" {
			t.Error("an older flk's config set would drop the second bind")
		}
	}
	if got := set.Check(map[string]string{"backup_dir": "", "backup_keep": "7"}); got != "nothing changed" {
		t.Errorf("an older flk can't unset: %q", got)
	}
}

// flk c4afa65: the app menu opens the newest build's log in the viewer.
func TestBuildLogAction(t *testing.T) {
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	json.Unmarshal(b, &help)
	a := mc(t, hostContext(t))
	acts := For(Target{Kind: App, App: a, Help: &help})
	bl := find(t, acts, "build log")
	if bl.View != ViewLogs || bl.Logs == nil || bl.Logs.Line() != "flk -a minecraft-flk releases log" {
		t.Errorf("%+v", bl)
	}
	keys := map[string]bool{}
	for _, x := range acts {
		if keys[x.Key] {
			t.Errorf("app key %s used twice", x.Key)
		}
		keys[x.Key] = true
	}
	for _, x := range For(Target{Kind: App, App: a}) {
		if x.Label == "build log" {
			t.Error("an older flk has no releases log")
		}
	}
}

// flk 2ca82f0: app menu K builds and reports without deploying.
func TestCheckBuild(t *testing.T) {
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	json.Unmarshal(b, &help)
	a := mc(t, hostContext(t))
	acts := For(Target{Kind: App, App: a, Help: &help})
	k := find(t, acts, "check build")
	if c := k.Command(nil); c.Line() != "flk -a minecraft-flk build" || k.Confirm != Ask || !k.Long || !strings.Contains(c.Warn, "Nothing is deployed") {
		t.Errorf("%+v", k)
	}
	keys := map[string]bool{}
	for _, x := range acts {
		if keys[x.Key] {
			t.Errorf("app key %s used twice (%s)", x.Key, x.Label)
		}
		if strings.Contains("qxkj", x.Key) { // the menu's own keys: close, up, down
			t.Errorf("%s has the menu's own key %s", x.Label, x.Key)
		}
		keys[x.Key] = true
	}
	a.ConfigPath = ""
	if find(t, For(Target{Kind: App, App: a, Help: &help}), "check build").Disabled == "" {
		t.Error("no flk.toml known: nothing to build from")
	}
	for _, x := range For(Target{Kind: App, App: a}) {
		if x.Label == "check build" {
			t.Error("an older flk has no build")
		}
	}
}

// Check now is offered where flk has `check` (0.6.0), and for the host
// where it has `check --host` (0.7.0); an older flk is told what it needs.
func TestCheckNowNeedsFlk(t *testing.T) {
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	json.Unmarshal(b, &help)
	find := func(acts []Action) *Action {
		for i := range acts {
			if acts[i].Key == "C" {
				return &acts[i]
			}
		}
		return nil
	}
	run := flk.Machine{ID: "abc", State: "started", DesiredState: "started", Checks: map[string]flk.CheckResult{"up": {}}}
	a := flk.App{Name: "flkt-x", Machines: []flk.Machine{run}}
	if find(For(Target{Kind: Machine, App: a, Machine: run})) != nil {
		t.Error("not offered before flk's command table is in")
	}
	c := find(For(Target{Kind: Machine, App: a, Machine: run, Help: &help}))
	if c == nil || c.Disabled != "" || !c.Read || c.Command(nil).Line() != "flk -a flkt-x check -i abc" || c.Command(nil).Exits[2] == "" || !c.Command(nil).Read {
		t.Fatalf("machine: %+v", c)
	}
	none := run
	none.Checks = map[string]flk.CheckResult{}
	if c := find(For(Target{Kind: Machine, App: a, Machine: none, Help: &help})); c.Disabled != "no [checks] in its flk.toml" {
		t.Errorf("no checks: %q", c.Disabled)
	}
	stopped := run
	stopped.State, stopped.DesiredState = "stopped", "stopped"
	if c := find(For(Target{Kind: App, App: flk.App{Name: "flkt-x", Machines: []flk.Machine{stopped}}, Help: &help})); c.Disabled != "nothing running" {
		t.Errorf("stopped app: %q", c.Disabled)
	}
	if c := find(For(Target{Kind: Host, Help: &help})); c == nil || c.Disabled != "" || c.Command(nil).Line() != "flk check --host" {
		t.Errorf("host: %+v", c)
	}
	old := flk.Help{Version: "0.6.0", Commands: []flk.Command{{Name: "check"}}}
	if c := find(For(Target{Kind: Host, Help: &old})); c.Disabled != "needs flk 0.7.0 or later (this is 0.6.0)" {
		t.Errorf("host on flk 0.6.0: %q", c.Disabled)
	}
	older := flk.Help{Version: "0.4.0"}
	if c := find(For(Target{Kind: App, App: a, Help: &older})); c.Disabled != "needs flk 0.6.0 or later (this is 0.4.0)" {
		t.Errorf("app on flk 0.4.0: %q", c.Disabled)
	}
	// the palette's flk check is a read too
	for _, e := range Palette(help, "minecraft-flk", true) {
		if e.Name == "check" {
			cmd := e.Action.Command(map[string]string{"-a": "minecraft-flk"})
			if e.Action.Disabled != "" || e.Action.Confirm != NoConfirm || !cmd.Read || cmd.Exits[2] == "" {
				t.Errorf("palette check: %+v %+v", e.Action, cmd)
			}
			return
		}
	}
	t.Error("no check in the palette")
}

// The settings form goes by flk's own list of host.toml keys (host_keys):
// which are numbers, lists or tables, and a number's limits. A flk without
// the list gets what lazyflk knew of flk 0.8.0's keys.
func TestHostSettingsFromHostKeys(t *testing.T) {
	one, hundred := 1.0, 100.0
	help := flk.Help{Commands: []flk.Command{{Name: "config", Subcommands: []flk.Command{{Name: "set"}, {Name: "unset"}}}},
		HostKeys: []flk.HostKey{{Name: "backup_dir", Type: "string", Settable: true}, {Name: "fill", Type: "number", Settable: true, Min: &one, Max: &hundred},
			{Name: "listen", Type: "list", Settable: true}, {Name: "routes", Type: "table"}, {Name: "frozen", Type: "string"}}}
	cfg := &flk.HostConfig{File: "/h/host.toml", Settings: map[string]any{"backup_dir": "/b", "fill": float64(80)}}
	set, ok := HostSettings(Target{Kind: Host, Help: &help, HostConfig: cfg}, "")
	if !ok {
		t.Fatal("no form")
	}
	fields := map[string]Field{}
	vals := map[string]string{}
	for _, f := range set.Fields {
		fields[f.Name] = f
		vals[f.Name] = f.Default
	}
	notes := strings.Join(set.Notes, "\n")
	if len(fields) != 3 || !fields["fill"].Number || fields["backup_dir"].Number || !strings.Contains(fields["fill"].Help, "1 to 100") ||
		!strings.Contains(fields["listen"].Help, "several: A,B") || !strings.Contains(notes, "[routes] is a table: edit /h/host.toml") ||
		!strings.Contains(notes, "[frozen] is a table") {
		t.Errorf("fields %+v, notes %q", fields, notes)
	}
	vals["fill"] = "101"
	if why := set.Check(vals); why != "fill: 1 to 100" {
		t.Errorf("over the limit: %q", why)
	}
	vals["fill"], vals["listen"] = "95", "10.0.0.1, 10.0.0.2"
	if why := set.Check(vals); why != "" {
		t.Fatal(why)
	}
	if got := set.Command(vals).Line(); got != "flk config set fill=95 listen=10.0.0.1,10.0.0.2" {
		t.Error(got)
	}
	if rangeText(flk.HostKey{Min: &one}) != "1 or more" || rangeText(flk.HostKey{Max: &hundred}) != "100 or less" {
		t.Error("limits in words")
	}
}

// A deploy runs the app's [deploy] local_before / local_after on the host
// lazyflk runs on: the confirm names them, and the form can skip them.
func TestDeployNamesLocalHooks(t *testing.T) {
	help := flk.Help{Commands: []flk.Command{{Name: "deploy", Options: []flk.Option{{Switches: []string{"--no-local-hooks"}}}}}}
	a := flk.App{Name: "web", ConfigPath: "/srv/web/flk.toml"}
	deploy := func(tg Target) Action {
		tg.Kind, tg.App = App, a
		for _, act := range For(tg) {
			if act.Label == "deploy" {
				return act
			}
		}
		t.Fatal("no deploy")
		return Action{}
	}
	has := func(act Action, name string) bool {
		for _, f := range act.Fields {
			if f.Name == name {
				return true
			}
		}
		return false
	}
	both := deploy(Target{Help: &help, Hooks: &LocalHooks{Before: "bin/tell start", After: "bin/tell done"}})
	c := both.Command(map[string]string{})
	if !has(both, "local_hooks") || c.Line() != "flk -a web deploy" ||
		!strings.Contains(c.Warn, "Runs on this host, as you: local_before: bin/tell start (first; if it fails, nothing is deployed). local_after: bin/tell done (once the deploy is over, however it ended).") {
		t.Errorf("both: %q", c.Warn)
	}
	c = both.Command(map[string]string{"local_hooks": "skip them"})
	if c.Line() != "flk -a web deploy --no-local-hooks" || !strings.Contains(c.Warn, "aren't run (--no-local-hooks)") || strings.Contains(c.Warn, "Runs on this host") {
		t.Errorf("skipped: %s: %q", c.Line(), c.Warn)
	}
	after := deploy(Target{Help: &help, Hooks: &LocalHooks{After: "bin/tell done"}}).Command(nil)
	if strings.Contains(after.Warn, "local_before") || !strings.Contains(after.Warn, "local_after: bin/tell done") {
		t.Errorf("after only: %q", after.Warn)
	}
	// none: nothing to say or skip; not loaded yet: say they may be there
	none := deploy(Target{Help: &help, Hooks: &LocalHooks{}})
	if has(none, "local_hooks") || strings.Contains(none.Command(nil).Warn, "local") {
		t.Errorf("none: %q", none.Command(nil).Warn)
	}
	unknown := deploy(Target{Help: &help})
	if !has(unknown, "local_hooks") || !strings.Contains(unknown.Command(nil).Warn, "If its flk.toml has [deploy] local_before or local_after, those commands run on this host") {
		t.Errorf("unknown: %q", unknown.Command(nil).Warn)
	}
	// a flk before local hooks: nothing about them
	old := deploy(Target{Help: &flk.Help{Commands: []flk.Command{{Name: "deploy"}}}})
	if has(old, "local_hooks") || strings.Contains(old.Command(nil).Warn, "local") {
		t.Errorf("old flk: %q", old.Command(nil).Warn)
	}
}

// The backup confirm says how long the machine waited last time, when
// flk measured it (window_seconds, flk 0.12.0).
func TestBackupConfirmLastWait(t *testing.T) {
	w1, w2 := 0.1, 12.0
	v := flk.Volume{ID: "vol_1", Name: "data"}
	bs := []flk.Backup{
		{VolumeID: "vol_1", Volume: "data", Mode: "pause", Seconds: 7, WindowSeconds: &w1},
		{VolumeID: "vol_2", Volume: "logs", Mode: "stop", Seconds: 30, WindowSeconds: &w2},
		{VolumeID: "vol_1", Volume: "data", Mode: "stop", Seconds: 60, WindowSeconds: &w2}, // older: not the last time
	}
	if got, want := lastWait(bs, &v), " Last time (data, mode pause): machine paused 0.1s of 7.0s."; got != want {
		t.Errorf("one volume: %q, want %q", got, want)
	}
	if got, want := lastWait(bs, nil), " Last time (logs, mode stop): machine down 12s of 30s."; got != want {
		t.Errorf("all volumes: %q, want %q", got, want)
	}
	bs[0].WindowSeconds = nil // the newest wasn't measured: say nothing
	if got := lastWait(bs, &v); got != "" {
		t.Errorf("unmeasured: %q", got)
	}
	cmd := backup(Target{App: flk.App{Name: "flkt-x", Volumes: []flk.Volume{v}}, Backups: bs[1:]}, nil).build(map[string]string{})
	if !strings.Contains(cmd.Warn, "Last time (logs, mode stop)") {
		t.Errorf("confirm: %s", cmd.Warn)
	}
}

// A changed secret restarts a suspended machine too (flk wakes it from
// its snapshot to stop it): the confirm says so.
func TestSecretOnSuspended(t *testing.T) {
	a := flk.App{Name: "flkt-x", Secrets: []string{"KEY"}, Machines: []flk.Machine{
		{ID: "m1", State: "started", DesiredState: "started"},
		{ID: "m2", State: "suspended", DesiredState: "suspended"},
	}}
	set := find(t, For(Target{Kind: App, App: a}), "set secret")
	c := set.Command(map[string]string{"name": "KEY", "value": "v", "stage": "now"})
	if !strings.Contains(c.Warn, "Restarts 1 running machine") || !strings.Contains(c.Warn, "Wakes 1 suspended machine from the snapshot") {
		t.Errorf("now: %q", c.Warn)
	}
	if strings.Contains(c.Line(), "v\n") || c.Stdin != "v\n" {
		t.Errorf("the value goes on stdin only: %q / %q", c.Line(), c.Stdin)
	}
	c = set.Command(map[string]string{"name": "KEY", "value": "v", "stage": "later"})
	if !strings.Contains(c.Warn, "suspended ones stay suspended") || c.Args[len(c.Args)-1] != "--stage" {
		t.Errorf("later: %q %v", c.Warn, c.Args)
	}
	var help string
	for _, f := range set.Fields {
		if f.Name == "stage" {
			help = f.Help
		}
	}
	if !strings.Contains(help, "wakes suspended ones") {
		t.Errorf("the field's help: %q", help)
	}
	// none suspended: as it was
	a.Machines = a.Machines[:1]
	c = find(t, For(Target{Kind: App, App: a}), "unset secret").Command(map[string]string{"name": "KEY", "stage": "now"})
	if c.Warn != "Restarts 1 running machine to pick it up." {
		t.Errorf("without a suspended machine: %q", c.Warn)
	}
}

// flk 0.14.0: prune images can look first, and a volume with images
// restores kept aside can delete them; both only where flk lists them.
func TestPruneLooksFirstAndDiscardPrevious(t *testing.T) {
	var help flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	if err := json.Unmarshal(b, &help); err != nil {
		t.Fatal(err)
	}
	p := find(t, For(Target{Kind: Host, Help: &help}), "prune images")
	if c := p.Command(nil); c.Line() != "flk apps prune --dry-run" || !c.Read {
		t.Errorf("default looks first: %s", c.Line())
	}
	if c := p.Command(map[string]string{"how": "look first, backups too"}); c.Line() != "flk apps prune --backups --dry-run" || !c.Read {
		t.Errorf("backups too: %s", c.Line())
	}
	if c := p.Command(map[string]string{"how": "remove the images"}); c.Line() != "flk apps prune" || c.Read || p.Confirm != Ask {
		t.Errorf("remove: %s", c.Line())
	}
	if old := find(t, For(Target{Kind: Host}), "prune images"); len(old.Fields) != 0 || old.Command(nil).Line() != "flk apps prune" {
		t.Errorf("an older flk has no dry run: %s", old.Command(nil).Line())
	}

	var vols []flk.Volume
	b, _ = fixtures.FS.ReadFile("volumes-flkt-lazyflk-s12.json")
	if err := json.Unmarshal(b, &vols); err != nil {
		t.Fatal(err)
	}
	a := flk.App{Name: "flkt-lazyflk-s12", Volumes: vols}
	d := find(t, For(Target{Kind: Volume, App: a, Volume: vols[0], Help: &help}), "delete kept images")
	c := d.Command(nil)
	if c.Line() != "flk -a flkt-lazyflk-s12 volumes restore world --discard-previous" || d.Confirm != Type || d.TypeName != "world" ||
		!strings.Contains(c.Warn, ".before-restore-20261222T205134Z") || !strings.Contains(d.Help, "1 image, 33M") {
		t.Errorf("%s / %s / %s", c.Line(), c.Warn, d.Help)
	}
	plain := vols[0]
	plain.RestoreLeftovers = nil
	for _, x := range append(For(Target{Kind: Volume, App: a, Volume: plain, Help: &help}), For(Target{Kind: Volume, App: a, Volume: vols[0]})...) {
		if x.Label == "delete kept images" {
			t.Error("offered only with leftovers, on a flk that deletes them")
		}
	}
}

// flk 0.20.0: an image file from anywhere restores over the volume (its
// machine stopped, the name typed) or into a new one.
func TestRestoreFromFile(t *testing.T) {
	a := mc(t, hostContext(t))
	var h flk.Help
	b, _ := fixtures.FS.ReadFile("help-all.json")
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	v := a.Volumes[0]
	for _, x := range For(Target{Kind: Volume, App: a, Volume: v}) { // an older flk
		if strings.HasPrefix(x.Label, "restore a file") {
			t.Errorf("%s without flk's --from", x.Label)
		}
	}
	acts := For(Target{Kind: Volume, App: a, Volume: v, Help: &h})
	over := find(t, acts, "restore a file")
	if over.Confirm != Type || over.TypeName != v.Name || over.Check(map[string]string{}) == "" {
		t.Errorf("over the volume: %+v", over)
	}
	if l := over.Command(map[string]string{"file": " /mnt/usb/world.ext4 "}).Line(); l != "flk -a "+a.Name+" volumes restore "+v.Name+" --from /mnt/usb/world.ext4" {
		t.Errorf("over the volume: %s", l)
	}
	asNew := find(t, acts, "restore a file as new")
	if asNew.Disabled != "" || asNew.Confirm != Ask || asNew.Check(map[string]string{"file": "/x.ext4", "as": v.Name}) == "" {
		t.Errorf("as new: %+v", asNew)
	}
	if l := asNew.Command(map[string]string{"file": "/x.ext4"}).Line(); l != "flk -a "+a.Name+" volumes restore "+v.Name+" --from /x.ext4 --as "+restoredName(v.Name) {
		t.Errorf("as new: %s", l)
	}
}
