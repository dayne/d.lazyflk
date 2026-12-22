package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func readFixture[T any](t *testing.T, name string) T {
	t.Helper()
	var v T
	raw, err := fixtures.FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func flat(lines []string) string {
	return strings.Join(strings.Fields(ansi.Strip(strings.Join(lines, "\n"))), " ")
}

// flk 0.14.0: the Disk tab says what the engine's store holds and what a
// prune frees of it, where flk's directories live, and what restores
// kept aside (disk-leftovers.json: a test app after one restore).
func TestDiskStoreFilesystemsLeftovers(t *testing.T) {
	m := demoModel(t, 160, 48)
	du := readFixture[flk.DiskUse](t, "disk-leftovers.json")
	if du.EngineStore == nil || len(du.Filesystems) != 3 {
		t.Fatalf("the fixture has an engine store and three filesystems: %+v %+v", du.EngineStore, du.Filesystems)
	}
	s := flat(m.diskUseLines(du, 140))
	for _, want := range []string{
		"in podman's store, ", "of podman's store: ", " flk doesn't keep", "host menu: F, free space (flk images prune)",
		"1 image kept aside by restores of flkt-lazyflk-s12's volumes", "flk -a flkt-lazyflk-s12 volumes restore NAME --discard-previous",
		"Where it lives", "state /home/dayne/.local/share/flk ext4 on /dev/mapper/", "backups /data/flk-backups ext4 on ", "copies /data/backup/flk ext4 on ",
		"ext4 can't reflink",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the Disk tab lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "same filesystem") {
		t.Errorf("three devices, nothing shared:\n%s", s)
	}
	// with the engine's store there, flk's dry run isn't read for counts
	if !m.hasEngineStore() {
		t.Error("the demo's flk has the engine store")
	}

	// the copies on the backups' filesystem, a remote one, an upper bound
	fs := du.Filesystems["backup_copy_to"]
	fs.Device = du.Filesystems["backup_dir"].Device
	du.Filesystems["backup_copy_to"] = fs
	du.EngineStore.Estimate = "sizes"
	if s = flat(m.diskUseLines(du, 140)); !strings.Contains(s, "The copies are on the same filesystem as the backups") || !strings.Contains(s, "at most ") {
		t.Errorf("shared with the backups:\n%s", s)
	}
	du.Filesystems["backup_copy_to"] = flk.Filesystem{Path: "nas:/flk", Remote: true}
	if s = flat(m.diskUseLines(du, 140)); !strings.Contains(s, "copies nas:/flk on another host") || strings.Contains(s, "same filesystem") {
		t.Errorf("a remote copy destination:\n%s", s)
	}

	// an older flk: none of it, and the dry run's counts as before
	old := readFixture[flk.DiskUse](t, "disk-suspended.json")
	if s = flat(m.diskUseLines(old, 140)); strings.Contains(s, "Where it lives") || strings.Contains(s, "store") {
		t.Errorf("flk before 0.14.0 has neither:\n%s", s)
	}
}

// A volume says what its restores kept aside, and its menu deletes it
// (volumes-flkt-lazyflk-s12.json: flk volumes list after a restore).
func TestVolumeRestoreLeftovers(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindVolume)
	send(m)
	n, _ := m.selected()
	app, vol := m.apps[n.app], m.apps[n.app].Volumes[n.volume]
	if s := screen(m); strings.Contains(s, "kept ") || strings.Contains(s, "delete kept images") {
		t.Fatalf("nothing kept aside in the demo:\n%s", s)
	}
	vols := readFixture[[]flk.Volume](t, "volumes-flkt-lazyflk-s12.json")
	if len(vols) != 1 || len(vols[0].RestoreLeftovers) != 1 || vols[0].LeftoverBytes() != 34549760 {
		t.Fatalf("the fixture has one leftover: %+v", vols)
	}
	vols[0].ID = vol.ID
	src := m.volumesSource(app.Name)
	m.cache[src.cmd] = &fetched{val: vols, at: m.now()}
	at, _ := time.Parse(time.RFC3339, vols[0].RestoreLeftovers[0].At)
	m.now = func() time.Time { return at.Add(time.Hour) }
	m.cache[src.cmd].at = m.now()
	s := screen(m)
	for _, want := range []string{"kept      33M from before a restore of 2026-12-22 20:51Z", "ext4.before-restore-20261222T205134Z", "delete once the restore proved right (menu: d)"} {
		if !strings.Contains(s, want) {
			t.Errorf("the volume's overview lacks %q:\n%s", want, s)
		}
	}
	press(m, "enter")
	if s = screen(m); !strings.Contains(s, "delete kept images") {
		t.Fatalf("the menu lacks the action:\n%s", s)
	}
	press(m, "d")
	if m.confirm == nil || !strings.Contains(screen(m), "$ flk -a "+app.Name+" volumes restore "+vol.Name+" --discard-previous") ||
		!strings.Contains(screen(m), "Type "+vol.Name+" to confirm") {
		t.Fatalf("d asks, by the volume's name:\n%s", screen(m))
	}
	press(m, "esc")
	// a time ahead of now is left out
	m.now = func() time.Time { return at.Add(-time.Hour) }
	m.cache[src.cmd].at = m.now()
	if s = screen(m); !strings.Contains(s, "33M from before a restore  vol_") {
		t.Errorf("no time when flk's is ahead of now:\n%s", s)
	}
}

// c in a release's box copies the command that rolls back to it.
func TestReleaseBoxCopiesRollback(t *testing.T) {
	m := demoModel(t, 160, 48)
	openTab(m, kindApp, "Releases")
	press(m, "i")
	rowTo(t, m, func(r tabRow) bool { return r.rel.Version == 12 })
	press(m, "enter")
	if s := screen(m); !strings.Contains(s, "c copy the rollback command") {
		t.Fatalf("v12's box offers the copy:\n%s", s)
	}
	press(m, "c")
	if !strings.Contains(m.note, "copied (if your terminal allows OSC 52): flk -a minecraft-flk releases rollback v12") || m.relBox == nil {
		t.Errorf("c copies, the box stays: note %q", m.note)
	}
	press(m, "esc")
	// a pruned release has no such command
	rowTo(t, m, func(r tabRow) bool { return r.rel.Version == 3 })
	press(m, "enter")
	if s := screen(m); strings.Contains(s, "copy the rollback command") {
		t.Errorf("v3's image is gone:\n%s", s)
	}
	press(m, "c")
	if !strings.Contains(m.note, "v3 can't be rolled back to") {
		t.Errorf("c on v3: note %q", m.note)
	}
	// read-only: copying runs nothing, so it stays
	press(m, "esc")
	m.opt.ReadOnly = true
	for _, r := range m.releases("minecraft-flk") {
		if r.Version == 12 {
			r := r
			m.relBox = &r
		}
	}
	if m.relBox == nil {
		t.Fatal("no v12 among the releases")
	}
	if s := screen(m); !strings.Contains(s, "l build log  c copy the rollback command") {
		t.Errorf("read-only: the copy, not the roll back:\n%s", s)
	}
	press(m, "c")
	if !strings.Contains(m.note, "releases rollback v12") {
		t.Errorf("read-only still copies: note %q", m.note)
	}
}

// flk 0.15.0: the host says since when it is up.
func TestHostUpSince(t *testing.T) {
	m := demoModel(t, 160, 48)
	if m.hc.Host.BootedAt == "" {
		t.Fatal("the demo's context has host.booted_at")
	}
	goTo(m, kindHost)
	press(m, "1")
	send(m)
	if s := screen(m); !strings.Contains(s, "up since  "+when(m.hc.Host.BootedAt)) {
		t.Errorf("the Health tab lacks the boot:\n%s", s)
	}
	// a quick refresh (context --no-host) and doctor keep it
	hc := m.withHost(flk.HostContext{Host: flk.Host{LanIP: "10.0.0.1"}})
	if hc.Host.BootedAt != m.hc.Host.BootedAt {
		t.Errorf("booted_at lost: %q", hc.Host.BootedAt)
	}
}
