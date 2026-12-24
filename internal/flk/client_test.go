package flk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dayne/d.lazyflk/fixtures"
)

func fakeClient() (*Client, *Fake) {
	f := NewFake(fixtures.FS)
	return New(f), f
}

// Every JSON fixture decodes into its type, with the values flk printed.
func TestDecodeFixtures(t *testing.T) {
	c, _ := fakeClient()
	ctx := context.Background()
	const app, id = "minecraft-flk", "225d58f615e7e6"

	hc, err := c.HostContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The fixtures are the reference host on the day they were captured:
	// which apps it has, their order and what's stopped all change, so the
	// checks go by the test app's name and by what must agree, not by counts.
	if hc.Flk.Version == "" || !hc.Host.OK || hc.Host.LanIP == "" || !hc.Host.BootService {
		t.Errorf("host context: %+v", hc)
	}
	var a App
	startedApps := 0
	for _, x := range hc.Apps {
		if x.Name == app {
			a = x
		}
		for _, m := range x.Machines {
			if m.Started() {
				startedApps++
				break
			}
		}
	}
	if len(hc.Apps) < 3 || hc.Schema != Schema || a.Name != app || a.Release == nil || a.Release.Version != a.Machines[0].Release || a.Scale != nil || a.ConfigPath != "/home/dayne/minecraft.flk/flk.toml" {
		t.Fatalf("apps: %+v", hc.Apps)
	}
	if m := a.Machines[0]; m.ID != id || !m.Started() || m.ShouldRun() || m.Parked() || m.MemoryMB != 11264 || len(m.Ports) < 2 ||
		m.Restart == nil || m.Restart.Policy != "on-failure" || m.Restarts != nil || m.PID == nil || *m.PID == 0 {
		t.Errorf("machine: %+v", m)
	}
	if len(a.Ports.Active) < 2 || !strings.HasSuffix(a.Ports.Active[1].Address, ":19132") || len(hc.MountDirs) == 0 || hc.MountDirs[0] != hc.Flk.StateDir {
		t.Errorf("ports %+v, mount dirs %v", a.Ports, hc.MountDirs)
	}

	ac, err := c.AppContext(ctx, app)
	if err != nil || ac.App == nil || ac.App.Name != app || len(ac.NextSteps) == 0 {
		t.Errorf("app context: %+v, %v", ac, err)
	}
	if s := hc.Host.Services; len(s) < 2 || s[0].Unit != "flk-net.service" || !s[1].Installed || s[1].Active != "active" || s[1].Sub != "exited" {
		t.Errorf("host services: %+v", s)
	}
	doc, err := c.Doctor(ctx)
	if err != nil || !doc.OK || len(doc.Checks) < 15 || doc.Checks[0].Status != "pass" || doc.Schema != 1 || len(doc.Services) != len(hc.Host.Services) {
		t.Errorf("doctor: %+v, %v", doc, err)
	}

	// G5: no host checks, same apps
	quick, err := c.QuickContext(ctx)
	if err != nil || quick.Host.LanIP != hc.Host.LanIP || quick.Host.OK || quick.Host.Services != nil || len(quick.Apps) != len(hc.Apps) {
		t.Errorf("quick context: %+v, %v", quick.Host, err)
	}
	// G4, G8, G10
	stats, err := c.Stats(ctx)
	var mcStats MachineStats
	for _, x := range stats {
		if x.ID == id {
			mcStats = x
		}
	}
	if err != nil || len(stats) == 0 || mcStats.CPUPercent == nil || mcStats.RSSMB == nil || mcStats.UptimeS == nil || mcStats.MemoryMB != 11264 {
		t.Errorf("stats: %+v, %v", stats, err)
	}
	du, err := c.DiskUse(ctx)
	var mcDisk AppDisk
	for _, x := range du.Apps {
		if x.App == app {
			mcDisk = x
		}
	}
	if err != nil || du.StateDir.Path == "" || du.StateDir.Bytes == 0 || len(du.Apps) != len(hc.Apps) || mcDisk.Images.Bytes == 0 ||
		mcDisk.ExternalVolumes.Apparent == 0 || du.Backups == nil || du.Backups.Apps[app].Bytes == 0 {
		t.Errorf("disk: %+v, %v", du, err)
	}
	imgs, err := c.Images(ctx)
	running, unused := 0, 0
	for _, im := range imgs {
		if im.Running {
			running++
		}
		if !im.InUse {
			unused++
		}
	}
	// a started app's image runs (one built elsewhere, [build] image, isn't
	// flk's to list); older releases' images are kept
	if err != nil || len(imgs) == 0 || imgs[0].SizeBytes == 0 || running == 0 || running > startedApps || unused == 0 {
		t.Errorf("images: %+v, %v", imgs, err)
	}
	apps, err := c.Apps(ctx)
	if err != nil || len(apps) != len(hc.Apps) || apps[0].ConfigPath == "" {
		t.Errorf("apps: %+v, %v", apps, err)
	}
	pl, err := c.Ports(ctx)
	if err != nil || !pl.HelperInstalled || pl.MinPort != 1024 || len(pl.Active) < 4 {
		t.Errorf("ports: %+v, %v", pl, err)
	}
	st, err := c.Status(ctx, app)
	if err != nil || st.App.Name != app || st.App.ConfigPath == "" || len(st.Machines) != 1 {
		t.Errorf("status: %+v, %v", st, err)
	}
	rels, err := c.Releases(ctx, app)
	if err != nil || len(rels) == 0 || rels[len(rels)-1].Version != a.Release.Version ||
		rels[len(rels)-1].Tag != fmt.Sprintf("flk.local/minecraft-flk:v%d", a.Release.Version) {
		t.Errorf("releases: %+v, %v", rels, err)
	}
	vols, err := c.Volumes(ctx, app)
	if err != nil || len(vols) != 1 || vols[0].SizeGB != 40 || vols[0].AttachedMachine != id {
		t.Errorf("volumes: %+v, %v", vols, err)
	}
	secs, err := c.Secrets(ctx, app)
	if err != nil || len(secs) != 0 {
		t.Errorf("secrets: %+v, %v", secs, err)
	}
	rec, err := c.MachineStatus(ctx, app, "225d")
	if err != nil || rec.ID != id || rec.Config.Env["MC_HEAP"] != "8G" || rec.Config.KillTimeout != 120 || rec.Config.Restart.Retries != 1 {
		t.Errorf("machine status: %+v, %v", rec, err)
	}
	help, err := c.Help(ctx)
	if err != nil || len(help.Commands) == 0 || len(help.Topics) < 9 || help.Schema != 1 {
		t.Fatalf("help: %v", err)
	}
	var console *Command
	for i := range help.Commands {
		if help.Commands[i].Name == "console" {
			console = &help.Commands[i]
		}
	}
	if console == nil || console.Blocks == "" || len(console.Options) != 3 || console.Options[0].Switches[0] != "--send TEXT" {
		t.Errorf("console command: %+v", console)
	}
	logs, err := c.Logs(ctx, app, "", 40)
	if err != nil || strings.Count(logs, "\n") != 40 || strings.TrimSpace(logs) == "" { // any 40 lines: the capture may be all one stack trace
		t.Errorf("logs: %q, %v", logs, err)
	}
}

// Every fixture file is reachable through some command.
func TestEveryFixtureServed(t *testing.T) {
	c, f := fakeClient()
	ctx := context.Background()
	help, _ := c.Help(ctx)
	hc, _ := c.HostContext(ctx)
	for _, a := range hc.Apps { // the host's Backups tab reads every app's
		if len(a.Volumes) > 0 {
			if _, err := c.Backups(ctx, a.Name); err != nil {
				t.Errorf("backups of %s: %v", a.Name, err)
			}
		}
	}
	c.Run(ctx, "images", "prune", "--dry-run")                                          // the Disk tab's "can be freed"
	c.Run(ctx, "stop-all", "--check", "--json")                                         // the host menu's "safe to reboot?"
	if all, err := c.AllBackups(ctx); err != nil || len(all) == 0 || all[0].App == "" { // the host's Backups tab, in one call
		t.Errorf("every app's backups in one call: %d, %v", len(all), err)
	}
	evs, err := c.BackupEvents(ctx, "14d")
	skipped := false
	for _, e := range evs {
		if !strings.HasPrefix(e.Type, "backup.") || e.App == "" || e.Volume == "" {
			t.Errorf("backup event without its app or volume: %+v", e)
		}
		skipped = skipped || e.Type == "backup.skipped"
	}
	if err != nil || len(evs) == 0 || !skipped {
		t.Errorf("backup events: %d, a skipped one %v, %v", len(evs), skipped, err)
	}
	c.Run(ctx, "context", "--all")
	c.Run(ctx, "context")
	c.AppContext(ctx, "minecraft-flk")
	c.Doctor(ctx)
	c.Apps(ctx)
	c.Ports(ctx)
	c.Status(ctx, "minecraft-flk")
	c.Releases(ctx, "minecraft-flk")
	c.Volumes(ctx, "minecraft-flk")
	c.Secrets(ctx, "minecraft-flk")
	c.MachineStatus(ctx, "minecraft-flk", "mellow-aurora-7882")
	c.Help(ctx)
	c.Logs(ctx, "minecraft-flk", "", 40)
	if cs, err := c.ConfigShow(ctx, "minecraft-flk"); err != nil || cs.Warnings == nil || len(cs.Warnings) != 0 ||
		len(cs.MachineConfig.Checks) < 2 || cs.MachineConfig.Checks[0].Type != "log" || cs.MachineConfig.Checks[1].Port != 25565 {
		t.Errorf("config show: %+v %v", cs, err)
	}
	if rs, err := c.Releases(ctx, "minecraft-flk"); err != nil || !rs[len(rs)-1].Current || !rs[len(rs)-1].Image || rs[len(rs)-1].Machines != 1 || rs[0].Image {
		t.Errorf("releases: %+v %v", rs, err)
	}
	for topic := range help.Topics { // every guide this flk has
		if out, err := c.Run(ctx, "help", topic); err != nil || len(out) == 0 {
			t.Errorf("help %s: %v", topic, err)
		}
	}
	b, err := c.Backups(ctx, "minecraft-flk")
	if err != nil || len(b) == 0 || b[0].File == "" || b[0].Mode != "live" {
		t.Errorf("backups: %v %v", b, err)
	}
	for _, x := range b {
		if !strings.Contains(" clean repaired errors unchecked ", " "+x.Check+" ") || x.CreatedAt > b[0].CreatedAt {
			t.Errorf("backup %s: check %q, newest first", x.File, x.Check)
		}
	}
	for _, dir := range []string{"/", "/world", "/world/region", "/logs"} {
		if es, err := c.FilesLs(ctx, "minecraft-flk", "world", dir, ""); err != nil || len(es) == 0 {
			t.Errorf("files ls %s: %v", dir, err)
		}
	}
	if es, _ := c.FilesLs(ctx, "minecraft-flk", "world", "/", "latest"); len(es) != 5 || es[4].Name != "world" || es[4].Type != "dir" || es[4].UID != 1000 || es[3].Mode != "0644" {
		t.Errorf("files ls: %+v", es)
	}
	for _, p := range []string{"/server.properties", "/logs/latest.log"} {
		if out, err := c.Run(ctx, FilesArgs("minecraft-flk", "cat", "world", p, "")...); err != nil || len(out) == 0 {
			t.Errorf("files cat %s: %v", p, err)
		}
	}
	if out, err := c.Run(ctx, "events", "--all", "--json", "-n", "200"); err != nil || !strings.Contains(string(out), `"type":"deploy.succeeded"`) || !strings.Contains(string(out), `"app":null,"machine":null,"type":"host.problem"`) {
		t.Errorf("events: %v", err)
	}
	if hcfg, err := c.HostConfig(ctx); err != nil || !strings.HasSuffix(hcfg.File, "/host.toml") || hcfg.Value("backup_keep") != "7" ||
		hcfg.Value("bind") != "10.47.11.3" || hcfg.Count("bind") != 1 || hcfg.Value("nope") != "" {
		t.Errorf("host config: %+v, %v", hcfg, err)
	}
	if out, err := c.Run(ctx, "-a", "minecraft-flk", "releases", "log"); err != nil || !strings.HasPrefix(string(out), "# flk: build of ") {
		t.Errorf("releases log: %q, %v", out, err)
	}
	c.Run(ctx, "check", "--host", "--json")
	c.Run(ctx, "ssh", "mounts", "--json")
	c.Run(ctx, "-a", "minecraft-flk", "check", "--json")
	c.Run(ctx, "-a", "minecraft-flk", "logs", "-i", "225d", "--boot", "--no-tail")
	// the other host (flk 0.24.0): every host's context in one call, and
	// an app there by the name lazyflk gives it, APP@HOST
	peers, err := c.Peers(ctx)
	if err != nil || len(peers) == 0 || !peers[0].Reachable || peers[0].Context == nil || len(peers[0].Context.Apps) == 0 {
		t.Fatalf("peers: %+v, %v", peers, err)
	}
	papp := peers[0].Context.Apps[0].Name + "@" + peers[0].Name
	if r, err := c.Releases(ctx, papp); err != nil || len(r) == 0 {
		t.Errorf("a peer app's releases: %v", err)
	}
	if v, err := c.Volumes(ctx, papp); err != nil || len(v) == 0 {
		t.Errorf("a peer app's volumes: %v", err)
	}
	c.Secrets(ctx, papp)
	c.ConfigShow(ctx, papp)
	c.Backups(ctx, papp)
	c.Run(ctx, "-H", peers[0].Name, "events", "--all", "--json", "--since", "7d")
	if got := f.Calls()[len(f.Calls())-2]; got[0] != "-a" || got[1] != papp {
		t.Errorf("the fake is given the name as lazyflk has it: %v", got)
	}
	// its host's own reads: the client for that host sends each with -H
	on := c.On(peers[0].Name)
	if d, err := on.Doctor(ctx); err != nil || len(d.Checks) == 0 {
		t.Errorf("a peer's doctor: %v", err)
	}
	if du, err := on.DiskUse(ctx); err != nil || len(du.Apps) == 0 {
		t.Errorf("a peer's disk: %v", err)
	}
	on.Images(ctx)
	on.Stats(ctx)
	on.AllBackups(ctx)
	on.Ports(ctx)
	on.HostConfig(ctx)
	if h, err := on.Help(ctx); err != nil || len(h.Commands) == 0 {
		t.Errorf("a peer's command table: %v", err)
	}
	if got := f.Calls()[len(f.Calls())-1]; got[0] != "-H" || got[1] != peers[0].Name || got[2] != "help" {
		t.Errorf("sent with -H: %v", got)
	}
	if got := OnHost("nexus", []string{"-a", papp, "status"}); got[0] != "-H" || got[2] != "-a" || len(got) != 5 {
		t.Errorf("an app that names its host isn't sent twice: %v", got)
	}
	if got := CommandLine("-a", papp, "volumes", "backups", "--json"); got != "flk -H "+peers[0].Name+" -a "+peers[0].Context.Apps[0].Name+" volumes backups --json" {
		t.Errorf("shown as typed: %s", got)
	}
	if Routed([]string{"-a", papp, "stop"}) != peers[0].Name || Routed([]string{"-a", "minecraft-flk", "stop"}) != "" ||
		Routed([]string{"exec", "--", "-a", papp}) != "" {
		t.Error("Routed")
	}
	c.QuickContext(ctx)
	c.Stats(ctx)
	c.DiskUse(ctx)
	c.Images(ctx)

	served := map[string]bool{}
	for _, args := range f.Calls() {
		name, ok := fixtureFor(args)
		if !ok {
			t.Errorf("no fixture for %v", args)
		}
		served[name] = true
	}
	files, _ := fs.Glob(fixtures.FS, "*.*")
	for _, name := range files {
		// df.txt is host.DF's and the providers'; backups-sample.json is
		// decoded below; the host tools' fixtures are the providers' (their
		// tests check those), and so are the apps' own actions (lazyflk-APP.toml)
		// the others are a state one test app had: decoded by the tests below
		decodedBelow := map[string]bool{"df.txt": true, "events-host.txt": true, "events-test-app.txt": true, "backups-sample.json": true,
			"backups-verified.json": true, "backups-pruned.json": true, "releases-warnings.json": true, "config-warnings.json": true,
			"backups-skipped.json": true, "volumes-restored-from-app.json": true, "check-passing.json": true, "check-stopped.json": true,
			"status-flkt-lazyflk-s1.json": true, "context-flkt-lazyflk-s1.json": true, "config-flkt-lazyflk-s1.json": true, "releases-flkt-lazyflk-s1.json": true,
			"config-flkt-lazyflk-s5.json": true, "status-flkt-lazyflk-s6.json": true, "status-flkt-lazyflk-s6-resumed.json": true,
			"context-flkt-lazyflk-s6.json": true, "backups-kept-as.json": true, "backups-window.json": true, "backups-trimmed.json": true,
			"context-flkt-lazyflk-s8.json": true, "context-flkt-lazyflk-s9b.json": true, "events-host-start.txt": true, "config-flkt-lazyflk-s8.json": true, "check-suspended.json": true, "disk-suspended.json": true, "disk-leftovers.json": true, "volumes-flkt-lazyflk-s12.json": true, "stop-check-flkt.json": true, "status-flkt-lazyflk-s15-restarted.json": true, "status-flkt-lazyflk-s15-gave-up.json": true, "context-flkt-lazyflk-s15.json": true, "events-check-restart.txt": true, "check-gave-up.json": true, "volumes-flkt-lazyflk-s14.json": true, "context-flkt-lazyflk-s14.json": true, "config-flkt-lazyflk-s13a.json": true,
			"events-suspend.txt": true, "events-follow-live.txt": true}
		hostTool := strings.HasPrefix(name, "lazyflk-") || strings.HasPrefix(name, "podman-") || strings.HasPrefix(name, "journal-") ||
			strings.HasPrefix(name, "lsblk") || name == "systemctl-show.txt" || name == "systemctl-show-sockets.txt" || name == "id-groups.txt" || name == "buildah-version.txt"
		if !served[name] && !decodedBelow[name] && !hostTool {
			t.Errorf("fixture %s is never served", name)
		}
	}
}

func TestFakeRecordsCallsAndFailsLikeFlk(t *testing.T) {
	c, f := fakeClient()
	ctx := context.Background()
	c.Status(ctx, "minecraft-flk")
	_, err := c.Status(ctx, "flkt-nope")
	if err == nil || !strings.HasPrefix(err.Error(), "Error: demo mode has no captured output for: flk -a flkt-nope status --json") {
		t.Errorf("unknown app: %v", err)
	}
	if _, err := c.MachineStatus(ctx, "minecraft-flk", "ffff"); err == nil {
		t.Error("machine status for an unknown ID should fail")
	}
	if _, err := c.Run(ctx, "logs", "-f"); err == nil {
		t.Error("follow has no fixture")
	}
	want := [][]string{
		{"-a", "minecraft-flk", "status", "--json"},
		{"-a", "flkt-nope", "status", "--json"},
		{"-a", "minecraft-flk", "machine", "status", "ffff"},
		{"logs", "-f"},
	}
	if got := f.Calls(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls:\n got %v\nwant %v", got, want)
	}
}

func TestCommandLine(t *testing.T) {
	got := CommandLine("-a", "minecraft-flk", "secrets", "set", "MOTD=it's on", "")
	want := `flk -a minecraft-flk secrets set 'MOTD=it'\''s on' ''`
	if got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

// A stand-in flk script: prints its argv and NO_COLOR, fails on "fail",
// hangs on "hang".
func TestExec(t *testing.T) {
	script := filepath.Join(t.TempDir(), "flk")
	os.WriteFile(script, []byte(`#!/bin/sh
case "$1" in
  fail) echo "Error: no such app 'x' (see: flk apps list)" >&2; exit 1 ;;
  hang) exec sleep 10 ;;
esac
echo "$* NO_COLOR=$NO_COLOR"
`), 0o755)
	c := New(Exec{Path: script})
	ctx := context.Background()

	out, err := c.Run(ctx, "apps", "list", "--json")
	if err != nil || string(out) != "apps list --json NO_COLOR=1\n" {
		t.Errorf("run: %q, %v", out, err)
	}
	_, err = c.Run(ctx, "fail")
	var fe *Error
	if !errors.As(err, &fe) || err.Error() != "Error: no such app 'x' (see: flk apps list)" {
		t.Errorf("fail: %v", err)
	}
	c.Timeout = 100 * time.Millisecond
	start := time.Now()
	if _, err = c.Run(ctx, "hang"); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("hang: %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("timeout didn't stop flk")
	}
}

func TestFindFlk(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "flk")
	os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755)
	t.Setenv("LAZYFLK_FLK", "")
	t.Setenv("PATH", dir)
	if p, err := FindFlk(""); err != nil || p != script {
		t.Errorf("PATH: %s, %v", p, err)
	}
	t.Setenv("LAZYFLK_FLK", "/nonexistent/flk")
	if _, err := FindFlk(""); err == nil {
		t.Error("LAZYFLK_FLK should win over PATH")
	}
	if p, err := FindFlk(script); err != nil || p != script {
		t.Errorf("--flk: %s, %v", p, err)
	}
}

// Real backups (from a test app): newest first, every field decoded.
func TestBackupsSample(t *testing.T) {
	b, _ := fixtures.FS.ReadFile("backups-sample.json")
	var got []Backup
	if err := json.Unmarshal(b, &got); err != nil || len(got) != 2 {
		t.Fatalf("%v %d", err, len(got))
	}
	s, o := got[0], got[1]
	if s.Mode != "stop" || s.Check != "clean" || s.Release != 1 || s.Machine == "" || s.BytesUsed == 0 ||
		s.Seconds == 0 || s.VolumeID == "" || s.Volume != "world" || s.File == "" || s.CreatedAt <= o.CreatedAt {
		t.Errorf("stop-mode backup: %+v", s)
	}
	if o.Mode != "offline" {
		t.Errorf("offline backup: %+v", o)
	}
}

// owner_from_image (flk a6c6975) decodes; absent means false.
func TestVolumeOwnerFromImage(t *testing.T) {
	var v Volume
	if err := json.Unmarshal([]byte(`{"name":"data","owner_from_image":true}`), &v); err != nil || !v.OwnerFromImage {
		t.Errorf("%+v %v", v, err)
	}
}

// internal_names (flk 0227eac): [] when off, missing from an older flk.
func TestInternalNames(t *testing.T) {
	var on, off, old Machine
	json.Unmarshal([]byte(`{"internal_names":["a.internal","x.vm.a.internal"]}`), &on)
	json.Unmarshal([]byte(`{"internal_names":[]}`), &off)
	json.Unmarshal([]byte(`{}`), &old)
	if len(on.InternalNames) != 2 || off.InternalNames == nil || len(off.InternalNames) != 0 || old.InternalNames != nil {
		t.Errorf("on %v, off %#v, old %#v", on.InternalNames, off.InternalNames, old.InternalNames)
	}
	c, _ := fakeClient()
	hc, _ := c.HostContext(context.Background())
	if n := hc.Apps[0].Machines[0].InternalNames; n == nil || len(n) != 0 {
		t.Errorf("the fixture's flk has the field, off: %#v", n)
	}
}

func fixture[T any](t *testing.T, name string) T {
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

// What flk 0.5.0 to 0.8.0 and after added, as a test app had it (see
// fixtures/README.md): checks while running, ssh mounts, the kernel on
// record, the root disk, the host's memory and setup record.
func TestFieldsSinceFlk05(t *testing.T) {
	st := fixture[Status](t, "status-flkt-lazyflk-s1.json")
	m := st.Machines[0]
	well, once := m.Checks["well"], m.Checks["once"]
	if len(m.Checks) != 4 || !well.Failing() || well.Type != "exec" || well.Detail != "exit 1" || well.Since == "" || well.Interval == nil || *well.Interval != 300 ||
		once.Failing() || once.OK == nil || !*once.OK || once.Interval != nil {
		t.Errorf("checks: %+v", m.Checks)
	}
	if m.Kernel == nil || m.Kernel.Version == "" || len(m.Kernel.SHA256) != 64 || m.RootDiskMB == nil || *m.RootDiskMB == 0 {
		t.Errorf("kernel %+v, root disk %v", m.Kernel, m.RootDiskMB)
	}
	if len(st.SSHMounts) != 1 || st.SSHMounts[0].Path != "/home/dev" || st.SSHMounts[0].User != "dev" || st.SSHMounts[0].State != "ok" || st.SSHMounts[0].ReadOnly || st.SSHMounts[0].Dir == "" {
		t.Errorf("ssh mounts: %+v", st.SSHMounts)
	}
	if all := fixture[[]SSHMount](t, "ssh-mounts.json"); len(all) != 1 || all[0] != st.SSHMounts[0] {
		t.Errorf("flk ssh mounts: %+v", all)
	}
	// a real machine, healthy on the day: whatever its checks, none failing
	for name, c := range fixture[Status](t, "status-minecraft-flk.json").Machines[0].Checks {
		if c.Failing() {
			t.Errorf("minecraft-flk check %s: %+v", name, c)
		}
	}

	failing := fixture[[]CheckRun](t, "check-failing.json")
	if r := failing[1]; len(failing) != 4 || r.Name != "well" || r.OK == nil || *r.OK || r.Changed != "failed" || r.What == "" || r.Machine != m.ID {
		t.Errorf("flk check: %+v", failing)
	}
	if r := fixture[[]CheckRun](t, "check-passing.json")[1]; r.OK == nil || !*r.OK || r.Changed != "" {
		t.Errorf("flk check, passing: %+v", r)
	}
	if r := fixture[[]CheckRun](t, "check-stopped.json")[0]; r.OK != nil || r.Skipped != "the machine is stopped" {
		t.Errorf("flk check, stopped: %+v", r)
	}
	host := fixture[[]CheckRun](t, "check-host.json")
	if r := host[0]; len(host) < 10 || r.Type != "host" || r.App != "" || r.Machine != "" || r.Name != "kvm" || r.Status != "pass" || r.Since == "" {
		t.Errorf("flk check --host: %+v", host[0])
	}
	// the app's context names the failing check as a problem of that machine
	var hc HostContext
	raw, _ := fixtures.FS.ReadFile("context-flkt-lazyflk-s1.json")
	if json.Unmarshal(raw, &hc); len(hc.NextStepsDetail) != 1 || hc.NextStepsDetail[0].Kind != "problem" || hc.NextStepsDetail[0].Machine != m.ID || !strings.Contains(hc.NextStepsDetail[0].Text, "check well has been failing") {
		t.Errorf("context: %+v", hc.NextStepsDetail)
	}

	d := fixture[Doctor](t, "doctor.json")
	ids := map[string]bool{}
	for _, c := range d.Checks {
		if c.ID == "" || ids[c.ID] || c.Key() != c.ID {
			t.Errorf("doctor check without its own id: %+v", c)
		}
		ids[c.ID] = true
	}
	if !ids["boot_service"] || !ids["memory"] || (DoctorCheck{Label: "old flk"}).Key() != "old flk" {
		t.Errorf("doctor ids: %v", ids)
	}
	if d.Memory == nil || d.Memory.TotalMB == 0 || d.Memory.AvailableMB == 0 || d.Kernel == nil || d.Kernel.Path == "" ||
		d.Setup == nil || d.Setup.User == "" || d.Setup.Checks["sudoers"].Status != "pass" {
		t.Errorf("doctor: memory %+v kernel %+v setup %+v", d.Memory, d.Kernel, d.Setup)
	}
	if hc := fixture[HostContext](t, "context-all.json"); hc.Flk.Kernel == nil || hc.Flk.Kernel.SHA256 != d.Kernel.SHA256 {
		t.Errorf("context's kernel: %+v", hc.Flk.Kernel)
	}

	if b := fixture[[]Backup](t, "backups-skipped.json"); len(b) != 1 || b[0].CheckedAt == "" || !strings.Contains(b[0].CheckedDetail, "wasn't written since") {
		t.Errorf("a backup a later --if-changed run found current: %+v", b)
	}
	if v := fixture[[]Volume](t, "volumes-restored-from-app.json"); len(v) != 1 || v[0].RestoredFromApp != "flkt-lazyflk-s1" || v[0].RestoredFrom == "" {
		t.Errorf("restore --from-app: %+v", v)
	}
	// flk 14d3109: the deploy's commands of the host it is typed at
	if h := fixture[ConfigShow](t, "config-flkt-lazyflk-s5.json"); h.LocalBefore != "echo before $FLK_APP >> hooks.log" ||
		h.LocalAfter != "echo after $FLK_DEPLOY_RESULT >> hooks.log" || h.Preflight != "true" || h.BeforeRoll != nil {
		t.Errorf("local hooks: %+v", h)
	}
	// flk 5e9745d: host.toml's keys with their types
	hk := fixture[Help](t, "help-all.json")
	keys := map[string]HostKey{}
	for _, k := range hk.HostKeys {
		keys[k.Name] = k
	}
	if p, d := keys["peers"], keys["disk_warn_percent"]; p.Type != "table" || p.Settable || d.Type != "number" || !d.Settable ||
		d.Min == nil || *d.Min != 1 || d.Max == nil || *d.Max != 100 || keys["bind"].Type != "list" || !hk.Has(FeatNoLocalHooks) {
		t.Errorf("host keys: %+v", hk.HostKeys)
	}
	cs := fixture[ConfigShow](t, "config-flkt-lazyflk-s1.json")
	if ck := cs.MachineConfig.Checks; len(ck) != 4 || ck[1].Type != "exec" || ck[1].Interval == nil || *ck[1].Interval != 300 || ck[1].Command == nil ||
		ck[2].Type != "disk" || ck[2].Path != "/data" || ck[2].MaxPercent != 90 || ck[3].Interval != nil {
		t.Errorf("config checks: %+v", ck)
	}
	if r := fixture[[]Release](t, "releases-flkt-lazyflk-s1.json"); r[0].Kernel == nil || r[0].Kernel.SHA256 != m.Kernel.SHA256 || r[0].Origin != nil {
		t.Errorf("release: %+v", r[0])
	}

	raw, _ = fixtures.FS.ReadFile("events-test-app.txt")
	types := map[string]Event{}
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var e Event
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatalf("event %s: %v", l, err)
		}
		types[e.Type] = e
	}
	if types["machine.stopped"].Reason != "stop" || types["machine.created"].Kernel == "" || types["check.failed"].Machine != m.ID || types["backup.skipped"].Detail == "" {
		t.Errorf("events: %+v", types)
	}
	raw, _ = fixtures.FS.ReadFile("events-host.txt")
	var e Event
	if json.Unmarshal([]byte(strings.SplitN(string(raw), "\n", 2)[0]), &e); !e.Host() || e.App != "" || !strings.Contains(e.Detail, ": warn: ") {
		t.Errorf("host event: %+v", e)
	}
	if (Event{Type: "machine.stopped", App: "x"}).Host() {
		t.Error("an app's event isn't the host's")
	}

	c, _ := fakeClient()
	help, _ := c.Help(context.Background())
	if len(help.ConfigKeys) < 100 || !help.HasOption([]string{"logs"}, "--boot") || !help.HasCommand("check") || !help.HasCommand("ssh", "mount") || !help.HasCommand("machine", "extend") {
		t.Errorf("help: %d config keys", len(help.ConfigKeys))
	}
}

// A feature is offered where flk's own table lists it; elsewhere the
// reason names the flk version that brings it.
func TestFeatures(t *testing.T) {
	c, _ := fakeClient()
	help, _ := c.Help(context.Background())
	for name := range features {
		if !help.Has(name) || help.Needs(name) != "" {
			t.Errorf("the captured flk has %s: %q", name, help.Needs(name))
		}
	}
	old := Help{Version: "0.4.0", Commands: []Command{{Name: "logs"}, {Name: "volumes", Subcommands: []Command{{Name: "restore"}}}}}
	if got := old.Needs(FeatBootLog); got != "needs flk 0.6.0 or later (this is 0.4.0)" {
		t.Error(got)
	}
	if got := old.Needs(FeatRestoreFromApp); got != "needs flk 0.9.0 or later (this is 0.4.0)" {
		t.Error(got)
	}
	if got := (Help{}).Needs(FeatCheck); got != "needs flk 0.6.0 or later" || (Help{}).Has("no such feature") {
		t.Error(got)
	}
}

// flk 0.10.0 and 0.11.0: a suspended machine and its snapshot, why a
// backup is kept, snapshots in flk disk, the mark between history and
// live in a followed events stream.
func TestFieldsSinceFlk010(t *testing.T) {
	m := fixture[Status](t, "status-flkt-lazyflk-s6.json").Machines[0]
	if !m.Suspended() || m.Started() || !m.Parked() || m.ShouldRun() || m.DesiredState != "suspended" ||
		m.Snapshot == nil || !m.Snapshot.Fits || m.Snapshot.Bytes <= 0 || m.Snapshot.ApparentBytes != 128<<20 || m.Snapshot.At == "" || m.ResumedAt != "" {
		t.Errorf("suspended: %+v %+v", m, m.Snapshot)
	}
	if r := fixture[Status](t, "status-flkt-lazyflk-s6-resumed.json").Machines[0]; !r.Started() || r.Suspended() || r.Snapshot != nil || r.ResumedAt == "" {
		t.Errorf("resumed: %+v", r)
	}
	var ac AppContext
	raw, _ := fixtures.FS.ReadFile("context-flkt-lazyflk-s6.json")
	if err := json.Unmarshal(raw, &ac); err != nil || len(ac.NextSteps) != 1 || !strings.Contains(ac.NextSteps[0], "is suspended; go on from its snapshot") || !ac.App.Machines[0].Suspended() {
		t.Errorf("context: %+v %v", ac.NextSteps, err)
	}
	bs := fixture[[]Backup](t, "backups-kept-as.json")
	if len(bs) != 2 || strings.Join(bs[0].KeptAs, ",") != "last,daily" || strings.Join(bs[1].KeptAs, ",") != "last" || bs[1].Mode != "suspended" {
		t.Errorf("backups: %+v", bs)
	}
	if old := fixture[[]Backup](t, "backups-sample.json"); old[0].KeptAs != nil {
		t.Error("a flk before 0.10.0 has no kept_as")
	}
	du := fixture[DiskUse](t, "disk-suspended.json")
	mine := Size{}
	for _, a := range du.Apps {
		if a.App == "flkt-lazyflk-s6" {
			mine = a.Snapshots
		}
	}
	if mine.Bytes <= 0 || du.Totals.Snapshots.Bytes < mine.Bytes {
		t.Errorf("snapshots on disk: %+v of %+v", mine, du.Totals.Snapshots)
	}
	if rows := fixture[[]CheckRun](t, "check-suspended.json"); len(rows) != 1 || rows[0].Skipped != "the machine is suspended" || rows[0].OK != nil {
		t.Errorf("check: %+v", rows)
	}
	types := map[string]Event{}
	raw, _ = fixtures.FS.ReadFile("events-suspend.txt")
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var e Event
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatal(err)
		}
		types[e.Type] = e
	}
	if s, r := types["machine.suspended"], types["machine.resumed"]; s.Reason != "suspend" || s.Machine == "" || r.Detail != "from its snapshot, suspended for 19s" {
		t.Errorf("events: %+v %+v", s, r)
	}
	var live Event
	raw, _ = fixtures.FS.ReadFile("events-follow-live.txt")
	if err := json.Unmarshal(raw, &live); err != nil || live.Type != "follow.live" || live.App != "" || live.At == "" {
		t.Errorf("follow.live: %+v %v", live, err)
	}
	help := fixture[Help](t, "help-all.json")
	for _, f := range []string{FeatSuspend, FeatColdStart, FeatKeepDaily} {
		if !help.Has(f) {
			t.Errorf("the captured flk has %s", f)
		}
	}
}
