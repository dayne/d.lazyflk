package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func called(m *Model, line string) int {
	n := 0
	for _, c := range fake(m).Calls() {
		if strings.Join(c, " ") == line {
			n++
		}
	}
	return n
}

// The host's Backups and Disk tabs read every app's backups in one call
// (flk 0.19.0), and say so; a flk without --all is asked app by app.
func TestHostBackupsInOneCall(t *testing.T) {
	m := demoModel(t, 160, 48)
	openTab(m, kindHost, "Backups")
	s := screen(m)
	if !strings.Contains(s, "$ flk volumes backups --all --json, flk events --all --json --since 14d") {
		t.Errorf("the tab names the one call:\n%s", s)
	}
	if called(m, "volumes backups --all --json") == 0 || called(m, "-a vintagestory-flk volumes backups --json") != 0 {
		t.Errorf("one call, none per app: %v", fake(m).Calls())
	}
	if !strings.Contains(s, "minecraft-flk / world") || strings.Contains(s, "loading…") {
		t.Errorf("the rows are filled from it:\n%s", s)
	}
	per, _ := m.backups("minecraft-flk")
	all, _ := m.hostBackups("minecraft-flk")
	if len(all) == 0 || (per != nil && len(per) != len(all)) {
		t.Errorf("an app's rows of the one call: %d, by itself %d", len(all), len(per))
	}
	if none, why := m.hostBackups("no-such-app"); none == nil || len(none) != 0 || why != "" {
		t.Errorf("an app without rows is loaded and empty: %v %q", none, why)
	}
}

// A volume its flk.toml names in [flk.backup] none (flk 0.23.0) is meant
// to have no backups: said on its Overview, its Backups tab and the
// host's Backups tab, where it comes last.
func TestVolumeMeantToHaveNoBackup(t *testing.T) {
	raw, err := fixtures.FS.ReadFile("volumes-flkt-lazyflk-s14.json")
	if err != nil {
		t.Fatal(err)
	}
	var vols []flk.Volume
	if err := json.Unmarshal(raw, &vols); err != nil {
		t.Fatal(err)
	}
	var data flk.Volume
	for _, v := range vols {
		if v.Name == "data" {
			data = v
		}
	}
	if !data.NoBackup || len(data.RestoreLeftovers) != 1 {
		t.Fatalf("the fixture's data volume: %+v", data)
	}
	if l := ansi.Strip(strings.Join(backupLines(data, []flk.Backup{}), "\n")); !strings.Contains(l, "no backups of data, on purpose") {
		t.Errorf("its Backups tab: %s", l)
	}

	m := demoModel(t, 160, 48)
	openTab(m, kindHost, "Backups")
	app := -1
	for i, a := range m.apps {
		if a.Name == "minecraft-flk" {
			app = i
		}
	}
	m.apps[app].Volumes[0].NoBackup = true
	name := m.apps[app].Volumes[0].Name
	s := screen(m)
	if !strings.Contains(s, "1 meant to have none") || !strings.Contains(s, "minecraft-flk / "+name) || !strings.Contains(s, "no backups, on purpose ([flk.backup] none) · ") || !strings.Contains(s, " backups kept,") {
		t.Errorf("the host's Backups tab:\n%s", s)
	}
	rows := m.backupHealth()
	if last := rows[len(rows)-1]; last.rank != rankNone || last.vol != name {
		t.Errorf("it comes last: %+v", last)
	}
	goTo(m, kindVolume)
	if s := screen(m); !strings.Contains(s, "backups   none, on purpose") {
		t.Errorf("the volume's Overview:\n%s", s)
	}
}

// Memory kept for the host (memory_reserve_mb, flk 0.18.0) is on the
// memory line, and a warning when the machines and it pass what there is.
func TestMemoryReserve(t *testing.T) {
	r := 4096
	mem := &flk.HostMemory{TotalMB: 32000, AvailableMB: 12000, MachinesMB: 24000, RunningMB: 24000}
	if s := ansi.Strip(memoryLine(mem)); strings.Contains(s, "kept for the host") {
		t.Errorf("unset: %s", s)
	}
	mem.ReserveMB = &r
	if s := ansi.Strip(memoryLine(mem)); !strings.HasSuffix(s, "machines are set to use 23.4G · 4.0G kept for the host") {
		t.Errorf("set: %s", s)
	}
	mem.MachinesMB = 30000
	if s := ansi.Strip(memoryLine(mem)); !strings.Contains(s, "4.0G kept for the host: more than the host has") {
		t.Errorf("over: %s", s)
	}
}

// flk 0.22.0: a check that restarts its machine. Its events are problems
// under "checks", and the machine's stop and start say why.
func TestCheckRestartEvents(t *testing.T) {
	restart, gaveUp := flk.Event{Type: "check.restart"}, flk.Event{Type: "check.gave_up"}
	if eventLevel(restart.Type) != 1 || eventLevel(gaveUp.Type) != 2 || !eventOfKind("checks", restart) || !eventOfKind("problems", gaveUp) {
		t.Error("check.restart warns, check.gave_up is bad, both are checks")
	}
	if w := reasonWords(flk.Event{Type: "machine.stopped", Reason: "check"}); w != "its check kept failing: flk restarts it" {
		t.Errorf("stopped: %q", w)
	}
	if w := reasonWords(flk.Event{Type: "machine.started", Reason: "check", Detail: "restarted (check alive kept failing)"}); w != "" {
		t.Errorf("started, flk's detail says it already: %q", w)
	}
}

// The host's settings form takes its keys from flk's table, so what flk
// 0.18.0 and 0.22.0 added is in it with flk's own words.
func TestSettingsHaveNewHostKeys(t *testing.T) {
	m := demoModel(t, 160, 60)
	goTo(m, kindHost)
	press(m, "enter", "c")
	if m.form == nil {
		t.Fatalf("no settings form: %q", m.note)
	}
	have := map[string]bool{}
	for _, f := range m.form.act.Fields {
		have[f.Name] = f.Help != ""
	}
	for _, k := range []string{"memory_reserve_mb", "notify", "notify_events"} {
		if !have[k] {
			t.Errorf("%s isn't in the form with its help: %v", k, have)
		}
	}
}
