package providers

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/actions"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func demo() (Host, Env) {
	f := &Fake{FS: fixtures.FS, Files: DemoFiles}
	var hc flk.HostContext
	b, _ := fixtures.FS.ReadFile("context-all.json")
	json.Unmarshal(b, &hc)
	return f.For, Env{StateDir: hc.Flk.StateDir, MountDirs: hc.MountDirs}
}

func joined(it Item) string { return strings.Join(it.Lines, "\n") }

func TestStorage(t *testing.T) {
	h, env := demo()
	items, err := Storage{}.Load(context.Background(), h, env)
	if err != nil || len(items) < 2 {
		t.Fatalf("%d items, %v", len(items), err)
	}
	var mc Item // by name: the host's disks change with its apps
	for _, it := range items {
		if strings.HasPrefix(it.Label, "/data/minecraft ") {
			mc = it
		}
	}
	if !strings.HasSuffix(mc.Label, "%") || mc.State != OK || !strings.Contains(joined(mc), "holds     /data/minecraft/flk") {
		t.Errorf("minecraft disk: %+v", mc)
	}
	// the LVM chain, and room left in the volume group
	if s := joined(mc); !strings.Contains(s, "lvm") || !strings.Contains(s, "WD_BLACK") || !strings.Contains(s, "isn't in any logical volume yet") {
		t.Errorf("devices:\n%s", s)
	}
	if len(mc.Actions) != 1 || mc.Actions[0].View != actions.ViewCopy || !strings.HasPrefix(mc.Actions[0].Copy, "sudo lvextend -r -L +10G /dev/mapper/") {
		t.Errorf("grow: %+v", mc.Actions)
	}
}

// An LVM snapshot shows under its origin (lsblk-snapshot.json: the
// reference host on 2026-10-13 with one).
func TestStorageSnapshot(t *testing.T) {
	files := map[string]string{}
	for k, v := range DemoFiles {
		if v == "lsblk.json" {
			v = "lsblk-snapshot.json"
		}
		files[k] = v
	}
	_, env := demo()
	items, err := Storage{}.Load(context.Background(), (&Fake{FS: fixtures.FS, Files: files}).For, env)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, it := range items {
		all = append(all, joined(it))
	}
	if s := strings.Join(all, "\n"); !strings.Contains(s, "snapshot /dev/mapper/ubuntu--vg-mc--data--pre--edit--2159--20261012 (30G copy-on-write space)") {
		t.Errorf("no snapshot:\n%s", s)
	}
}

func TestPodman(t *testing.T) {
	h, env := demo()
	items, err := Podman{}.Load(context.Background(), h, env)
	if err != nil {
		t.Fatal(err)
	}
	// the fixture's leftover build container (podman-ps.json, State storage)
	var cs []podmanContainer
	raw, _ := fixtures.FS.ReadFile("podman-ps.json")
	json.Unmarshal(raw, &cs)
	var bc *podmanContainer
	for i := range cs {
		if cs[i].State == "storage" {
			bc = &cs[i]
		}
	}
	if bc != nil && time.Since(time.Unix(bc.Created, 0)) > time.Hour { // an old one is flagged
		var b Item
		for _, it := range items {
			if it.Key == "podman/c/"+bc.ID {
				b = it
			}
		}
		if b.Label != "▢ "+bc.Names[0]+" (build)" || b.State != Warn || len(b.Problems) != 1 || b.Fix == nil ||
			b.Fix.Command(nil).Line() != "buildah rm "+bc.ID[:12] || b.Fix.Confirm != actions.Type || b.Fix.TypeName != bc.Names[0] {
			t.Errorf("build container: %+v", b)
		}
	}
	var names []string
	for _, it := range items {
		names = append(names, it.Label)
	}
	all := strings.Join(names, "\n")
	if strings.Contains(all, "flk.local") || !strings.Contains(all, "flk images: host Images tab") || !regexp.MustCompile(`(?m)^◇ [a-z0-9./-]+:\S+ [0-9.]+[KMG]$`).MatchString(all) { // a base image by its short name, whichever the host has
		t.Errorf("images:\n%s", all)
	}
	if shortRef("docker.io/library/alpine:3.20") != "alpine:3.20" || shortRef("localhost/x:1") != "localhost/x:1" {
		t.Error("shortRef")
	}
}

// A long-running test container gets flagged, with stop as its fix.
func TestPodmanTestContainer(t *testing.T) {
	now := time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)
	it := containerItem(podmanContainer{ID: "0123456789abcdef", Names: []string{"mc-run-test"}, Image: "docker.io/itzg/minecraft-server",
		State: "running", Status: "Up 3 days", StartedAt: now.Add(-72 * time.Hour).Unix()}, now, false)
	if it.State != Warn || len(it.Problems) != 1 || it.Fix == nil || it.Fix.Command(nil).Line() != "podman stop mc-run-test" || it.Logs == nil {
		t.Errorf("%+v", it)
	}
	it = containerItem(podmanContainer{ID: "0123456789abcdef", Names: []string{"web"}, State: "exited"}, now, false)
	// with buildah, a build container goes the owner's way
	b := containerItem(podmanContainer{ID: "f7cd17e4bfbcde38", Names: []string{"ruby-working-container"}, State: "storage",
		Created: now.Add(-2 * time.Hour).Unix()}, now, true)
	if b.Fix == nil || b.Fix.Command(nil).Line() != "buildah rm f7cd17e4bfbc" {
		t.Errorf("buildah: %+v", b.Fix)
	}
	// a build that's running now has one too: not a problem
	b = containerItem(podmanContainer{ID: "f7cd17e4bfbcde38", Names: []string{"ruby-working-container"}, State: "storage",
		Created: now.Add(-5 * time.Minute).Unix()}, now, true)
	if b.State != Off || len(b.Problems) != 0 || b.Fix != nil || b.Label != "▢ ruby-working-container (building)" {
		t.Errorf("fresh build container: %+v", b)
	}
	if it.State != Off || it.Actions[0].Label != "remove" || it.Actions[0].TypeName != "web" {
		t.Errorf("exited: %+v", it)
	}
}

func TestServices(t *testing.T) {
	h, env := demo()
	items, err := Services{}.Load(context.Background(), h, env)
	if err != nil || len(items) < 3 {
		t.Fatalf("%d items, %v", len(items), err)
	}
	if items[0].Label != "● flk-net" || !strings.Contains(joined(items[0]), "one of flk's units") {
		t.Errorf("flk-net: %+v", items[0])
	}
	ssh := serviceItem(t, items, "ssh.service")
	// running or idle on its socket, as captured: never off on the reference host
	if (ssh.Label != "● ssh" && ssh.Label != "◌ ssh (listening)") || ssh.State != OK || ssh.Logs == nil || ssh.Logs.Line() != "journalctl -u ssh.service -f -n 200 --no-pager -o short-iso" {
		t.Errorf("ssh: %+v", ssh)
	}
	items[2] = ssh
	for _, a := range items[2].Actions[1:] {
		if a.View != actions.ViewCopy || !strings.HasPrefix(a.Copy, "sudo systemctl ") {
			t.Errorf("root steps are copied: %+v", a)
		}
	}
	if strings.Contains(joined(items[2]), "systemd-journal") {
		t.Error("the fixture's user is in adm: no journal note")
	}

	failed := unitItem("x.service", map[string]string{"Id": "x.service", "LoadState": "loaded", "ActiveState": "failed", "SubState": "failed", "Result": "exit-code"}, false, "", "")
	if failed.State != Bad || len(failed.Problems) != 1 {
		t.Errorf("failed: %+v", failed)
	}
	if canReadJournal("dayne sudo") || !canReadJournal("dayne adm") {
		t.Error("journal groups")
	}

	pins := filepath.Join(t.TempDir(), "pins")
	os.WriteFile(pins, []byte("# mine\nnginx\ncron.service\n"), 0o644)
	if got, ok := (Services{PinsFile: pins}).pins(); !ok || strings.Join(got, " ") != "nginx.service cron.service" {
		t.Errorf("pins %v", got)
	}
}

func TestAppActions(t *testing.T) {
	list, err := ParseAppActions(`
# Minecraft's own commands
[flk]
ignored = "x"

[actions]
save = "flk -a {app} console {machine} --send save-all --wait-log 'Saved the game'"  # trailing comment

[actions.say]
run  = 'flk -a {app} console {machine} --send "say {input}"'
help = "broadcast a message"
`)
	if err != nil || len(list) != 2 || list[1].Help != "broadcast a message" || !strings.HasSuffix(list[0].Run, "'Saved the game'") {
		t.Fatalf("%+v %v", list, err)
	}
	a := flk.App{Name: "minecraft-flk", Machines: []flk.Machine{{ID: "225d58f615e7e6", Name: "mellow"}},
		Volumes: []flk.Volume{{Name: "world", Path: "/data/minecraft/flk/world.ext4"}}}
	acts := AppActionItems(list, a, nil, "/home/u/minecraft.flk")
	c := acts[0].Command(nil)
	if c.Program != "sh" || c.Args[1] != "cd '/home/u/minecraft.flk' && flk -a minecraft-flk console 225d58f615e7e6 --send save-all --wait-log 'Saved the game'" {
		t.Errorf("save: %q", c.Args)
	}
	say := acts[1]
	if len(say.Fields) != 1 || say.Key != "2" {
		t.Errorf("say: %+v", say)
	}
	if why := say.Check(map[string]string{"input": "two\nlines"}); why == "" {
		t.Error("input is one line")
	}
	if c := say.Command(map[string]string{"input": "don't $(reboot)"}); !strings.HasSuffix(c.Args[1], `--send "say ${1}"`) ||
		len(c.Args) != 4 || c.Args[2] != "lazyflk-input" || c.Args[3] != "don't $(reboot)" {
		t.Errorf("say: %q", c.Args)
	}
	if line, why := Expand("cp {volume.world} /b/ && {nope}", a, nil, "/d", ""); why == "" || !strings.Contains(line, "/data/minecraft/flk/world.ext4") {
		t.Errorf("%s / %s", line, why)
	}
	if _, why := Expand("x {app}", flk.App{Name: "a b"}, nil, "/d", ""); why == "" {
		t.Error("unsafe names are refused")
	}
	// root steps are copied, never run
	root := AppActionItems([]AppAction{{Name: "snap", Run: "sudo bin/mc-snap status"}, {Name: "x", Run: "true && sudo rm {input}"}},
		a, nil, "/home/u/mc")
	if root[0].View != actions.ViewCopy || root[0].Copy != "cd /home/u/mc && sudo bin/mc-snap status" || root[1].Disabled == "" {
		t.Errorf("sudo: %+v", root)
	}
	if _, err := ParseAppActions("[actions]\nbad\n"); err == nil {
		t.Error("bad line")
	}
}

// Typed input reaches the command as text, whatever it holds and wherever
// {input} stands: unquoted, in '...' or in "...".
func TestInputIsData(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "show"), []byte("#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done\n"), 0o755)
	a := flk.App{Name: "x", Machines: []flk.Machine{{ID: "m1"}}}
	for _, input := range []string{"don't", `say "hi" $HOME $(touch pwned) ` + "`id`" + ` ; rm -rf / & | < > \\ (x) {input}`, "  two  spaces "} {
		for run, want := range map[string]string{
			"./show say {input}":         "[say][" + input + "]",
			"./show 'say {input}!'":      "[say " + input + "!]",
			`./show "say {input} \"q\""`: "[say " + input + ` "q"]`,
			`./show "it's" '{input}'`:    "[it's][" + input + "]",
		} {
			acts := AppActionItems([]AppAction{{Name: "t", Run: run}}, a, nil, dir)
			if why := acts[0].Check(map[string]string{"input": input}); why != "" {
				t.Fatalf("%s: %s", run, why)
			}
			c := acts[0].Command(map[string]string{"input": input})
			out, err := exec.Command(c.Program, c.Args...).CombinedOutput()
			if err != nil || string(out) != want {
				t.Errorf("%s with %q: got %q (%v), want %q\n  line: %s", run, input, out, err, want, c.Line())
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
		t.Error("input ran as code")
	}
}

// Every host tool's fixture is used by some provider.
func TestDemoFilesExist(t *testing.T) {
	for cmd, name := range DemoFiles {
		if _, err := fixtures.FS.ReadFile(name); err != nil {
			t.Errorf("%s: %s missing", cmd, name)
		}
	}
	h, _ := demo()
	if out, err := h("journalctl").Run(context.Background(), "-u", "chrony.service", "-n", "40"); err != nil || len(out) == 0 {
		t.Errorf("journal: %v", err)
	}
	s, _ := h("podman").Stream(context.Background(), "", "rm", "x")
	if l := <-s.Lines; !strings.Contains(l.Text, "demo mode: podman was not run") {
		t.Errorf("demo action: %q", l.Text)
	}
}

// --demo serves each app's actions from fixtures, never the host's files.
func TestDemoAppActions(t *testing.T) {
	read := DemoAppActions(fixtures.FS)
	acts, err := read("minecraft-flk", "/nowhere/flk.toml")
	if err != nil || len(acts) == 0 || acts[0].Name != "who" {
		t.Errorf("minecraft-flk: %+v, %v", acts, err)
	}
	if acts, err := read("opencode-sandbox", "/nowhere/flk.toml"); acts != nil || err != nil {
		t.Errorf("an app without one: %+v, %v", acts, err)
	}
}

// Pins: a default this host doesn't have is left out; a pinned one that's
// missing shows, with where the pins are and how to change them (P).
func TestPinsHints(t *testing.T) {
	h, env := demo()
	file := filepath.Join(t.TempDir(), "lazyflk", "pins")
	s := Services{PinsFile: file}
	items, err := s.Load(context.Background(), h, env)
	if err != nil {
		t.Fatal(err)
	}
	var p actions.Action
	for _, a := range items[2].Actions {
		if a.Key == "P" {
			p = a
		}
	}
	if p.View != actions.ViewEdit || p.File != file || !strings.Contains(p.Seed, "# lazyflk pins") || !strings.Contains(p.Seed, "\nssh.service\n") {
		t.Errorf("edit pins: %+v", p)
	}
	if !strings.Contains(joined(items[2]), "there's no "+file+" yet. P (on a service) creates it") {
		t.Errorf("default note:\n%s", joined(items[2]))
	}
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte("# mine\nssh\nnope-not-here\n"), 0o644)
	if got := s.Hint(); got != "pinned in "+file+"; P (on a service) edits the list" {
		t.Errorf("hint: %s", got)
	}
}

func serviceItem(t *testing.T, items []Item, unit string) Item {
	t.Helper()
	for _, it := range items {
		if it.Key == "service/"+unit {
			return it
		}
	}
	t.Fatalf("no %s in %d items", unit, len(items))
	return Item{}
}

// editShow is the demo host with one unit's block of systemctl-show.txt
// replaced: a state the reference host wasn't in when captured.
func editShow(unit, block string) Host {
	show, _ := fixtures.FS.ReadFile("systemctl-show.txt")
	blocks := strings.Split(strings.TrimSpace(string(show)), "\n\n")
	found := false
	for i, b := range blocks {
		if strings.Contains(b, "Id="+unit+"\n") {
			blocks[i], found = block, true
		}
	}
	if !found { // a default pin the host no longer has comes back as not-found: keep the order
		blocks = append(blocks, block)
	}
	fsys := fstest.MapFS{}
	for _, file := range DemoFiles {
		b, _ := fixtures.FS.ReadFile(file)
		fsys[file] = &fstest.MapFile{Data: b}
	}
	fsys["systemctl-show.txt"] = &fstest.MapFile{Data: []byte(strings.Join(blocks, "\n\n") + "\n")}
	return (&Fake{FS: fsys, Files: DemoFiles}).For
}

// ssh idle between connections is socket-activated on the reference host:
// listening, not off (its socket unit is active: systemctl-show-sockets.txt).
func TestSocketListening(t *testing.T) {
	_, env := demo()
	h := editShow("ssh.service", "Id=ssh.service\nDescription=OpenBSD Secure Shell server\nLoadState=loaded\nActiveState=inactive\nSubState=dead\nUnitFileState=disabled")
	items, err := Services{}.Load(context.Background(), h, env)
	if err != nil {
		t.Fatal(err)
	}
	ssh := serviceItem(t, items, "ssh.service")
	if ssh.Label != "◌ ssh (listening)" || ssh.State != OK || !strings.Contains(joined(ssh), "ssh.socket is active") {
		t.Errorf("ssh: %+v", ssh)
	}
	if got := (Services{}).Summary(items); !strings.Contains(got, "1 listening") || strings.Contains(got, "off") {
		t.Errorf("summary: %s", got)
	}
}

// A default pin this host doesn't have (mosquitto, once the broker moved
// into flk) isn't shown; the same unit pinned by hand is, as "not here".
func TestMissingDefaultPin(t *testing.T) {
	_, env := demo()
	show, _ := fixtures.FS.ReadFile("systemctl-show.txt")
	blocks := strings.Split(strings.TrimSpace(string(show)), "\n\n")
	for i, b := range blocks {
		if strings.Contains(b, "Id=snap.mosquitto.mosquitto.service") {
			blocks[i] = "Id=snap.mosquitto.mosquitto.service\nLoadState=not-found\nActiveState=inactive\nSubState=dead"
		}
	}
	fsys := fstest.MapFS{}
	for _, file := range DemoFiles {
		b, _ := fixtures.FS.ReadFile(file)
		fsys[file] = &fstest.MapFile{Data: b}
	}
	fsys["systemctl-show.txt"] = &fstest.MapFile{Data: []byte(strings.Join(blocks, "\n\n") + "\n")}
	h := (&Fake{FS: fsys, Files: DemoFiles}).For
	items, err := Services{}.Load(context.Background(), h, env)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if strings.Contains(it.Key, "mosquitto") {
			t.Errorf("a missing default is shown: %+v", it)
		}
	}
	if len(items) != 4 {
		t.Errorf("%d items", len(items))
	}
	pins := filepath.Join(t.TempDir(), "pins")
	os.WriteFile(pins, []byte("ssh\nsnap.mosquitto.mosquitto\nchrony\n"), 0o644) // the fake serves this exact systemctl line
	items, err = Services{PinsFile: pins}.Load(context.Background(), h, env)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range items {
		if strings.Contains(it.Key, "mosquitto") && strings.HasSuffix(it.Label, "(not here)") && strings.Contains(joined(it), "pinned in "+pins) {
			found = true
		}
	}
	if !found {
		t.Errorf("a missing pin should show as not here: %+v", items)
	}
}
