package ui

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/dayne/d.lazyflk/fixtures"
	"github.com/dayne/d.lazyflk/internal/flk"
)

func fixtureKeys(t *testing.T) keyTable {
	t.Helper()
	return newKeyTable(fixtureJSON[flk.Help](t, "help-all.json").ConfigKeys)
}

// Every key of every captured flk.toml has its row in flk's own table:
// the check sprint 9 asked for. A key flk reads and doesn't list would be
// flk's to fix, and would show here as unknown.
func TestFileKeysAllKnown(t *testing.T) {
	table := fixtureKeys(t)
	names, _ := fs.Glob(fixtures.FS, "config-*.json")
	checked := 0
	for _, name := range names {
		cs := fixtureJSON[flk.ConfigShow](t, name)
		if cs.Parsed == nil {
			continue // config-host.json: host.toml, not an app's
		}
		checked++
		for _, k := range fileKeys(cs.Parsed, table) {
			if k.key == nil {
				t.Errorf("%s: flk's table has no row for %s", name, k.path)
			}
		}
	}
	if checked < 4 {
		t.Errorf("only %d app configs among the fixtures", checked)
	}
}

func TestFileKeys(t *testing.T) {
	table := fixtureKeys(t)
	var parsed map[string]any
	json.Unmarshal([]byte(`{"app": "x", "primary_region": "ams", "kill_timout": 5,
	  "env": {"TZ": "UTC"}, "build": {"dockerfile": "Dockerfile", "target": "prod"},
	  "vm": [{"cpus": 2}, {"cpus": 4, "memory": "1gb"}],
	  "mounts": [{"source": "data", "destination": "/data", "discard": true}],
	  "checks": {"web": {"type": "http", "port": 8080}},
	  "flk": {"backup": {"mode": "live", "pre": [{"console": "save-off"}]}}}`), &parsed)
	got := map[string]cfgKey{}
	var order []string
	for _, k := range fileKeys(parsed, table) {
		got[k.path] = k
		order = append(order, k.path)
	}
	for path, key := range map[string]string{
		"app": "app", "env.TZ": "env.NAME", "build.dockerfile": "build.dockerfile",
		"vm[1].cpus": "vm.cpus", "vm[2].cpus": "vm.cpus", "vm[2].memory": "vm.memory",
		"mounts.discard": "mounts.discard", "checks.web.type": "checks.NAME.type",
		"flk.backup.mode": "flk.backup.mode", "flk.backup.pre": "flk.backup.pre", // a list flk's table has no keys under: one value
	} {
		if k, ok := got[path]; !ok || k.key == nil || k.key.Key != key {
			t.Errorf("%s: %+v, want flk's %s (have %v)", path, k, key, order)
		}
	}
	if k := got["kill_timout"]; k.key != nil || !strings.Contains(keyNote(k), "not a key flk knows") {
		t.Errorf("a typo should be unknown: %+v", k)
	}
	if k, ok := got["build.target"]; !ok || k.key != nil {
		t.Errorf("an unknown key inside a table: %+v %v", k, ok)
	}
	if k := got["primary_region"]; k.key == nil || !strings.Contains(keyNote(k), "fly's") {
		t.Errorf("a fly.toml key flk doesn't use: %+v", k)
	}
	if note := keyNote(got["build.dockerfile"]); note != "the default anyway" {
		t.Errorf("dockerfile = Dockerfile is the default: %q", note)
	}
	// flk's order, then the unknown ones by name
	if order[0] != "app" || order[len(order)-1] != "kill_timout" || order[len(order)-2] != "build.target" {
		t.Errorf("order: %v", order)
	}
}

// The Config tab lists what the file sets; i goes through the keys with
// flk's word on each; enter and K open every key flk knows.
func TestConfigKeysTab(t *testing.T) {
	m := demoModel(t, 160, 48)
	for i, n := range tabNames(kindApp) {
		if n == "Config" {
			press(m, string(rune('1'+i)))
		}
	}
	send(m)
	s := screen(m)
	for _, want := range []string{"flk.toml sets", "kill_timeout", "= 120", "i: what each means", `build.dockerfile`, "(the default anyway)"} {
		if !strings.Contains(s, want) {
			t.Fatalf("the Config tab lacks %q:\n%s", want, s)
		}
	}
	press(m, "i", "down")
	s = screen(m)
	r, ok := m.row()
	if !ok || r.cfg == nil || r.cfg.path != "kill_timeout" || !strings.Contains(s, "› kill_timeout") {
		t.Fatalf("the cursor should be on kill_timeout: %+v\n%s", r, s)
	}
	if !strings.Contains(s, "Seconds between the stop signal and a hard kill") || !strings.Contains(s, "type duration · default 10") {
		t.Errorf("flk's word on the key isn't shown:\n%s", s)
	}
	press(m, "enter")
	s = screen(m)
	if m.guides == nil || !strings.Contains(s, "flk.toml keys ─ minecraft-flk") || !strings.Contains(s, "kill_timeout = 120") {
		t.Fatalf("enter should open flk's table at the key:\n%s", s)
	}
	press(m, "esc")
	if m.guides != nil || !m.rowsOn {
		t.Errorf("esc closes the table and leaves the cursor: guides %v rows %v", m.guides, m.rowsOn)
	}
	press(m, "esc", "K")
	s = screen(m)
	if m.guides == nil || !strings.Contains(s, "Every flk.toml key this flk knows") || !strings.Contains(s, "[build]") {
		t.Errorf("K should open every key:\n%s", s)
	}
	text := strings.Join(m.guides.fixed, "\n")
	for _, want := range []string{"[[mounts]]", "discard", "[flk.backup]", "keep_daily", "● "} {
		if !strings.Contains(text, want) {
			t.Errorf("the table lacks %q", want)
		}
	}
	press(m, "/")
	typeText(m, "keep_weekly")
	press(m, "enter")
	if m.guides.match < 0 {
		t.Errorf("the table should be searchable: %+v", m.guides)
	}
}

// A flk without the key table or the parsed file: the tab is as it was.
func TestConfigTabOlderFlk(t *testing.T) {
	m := demoModel(t, 160, 48)
	raw, _ := fixtures.FS.ReadFile("config-minecraft-flk.json")
	var v map[string]any
	json.Unmarshal(raw, &v)
	delete(v, "parsed")
	old, _ := json.Marshal(v)
	lines := m.configTab(string(old), 100, 0)
	if s := strings.Join(lines, "\n"); strings.Contains(s, "flk.toml sets") || len(m.tabRows) != 0 {
		t.Errorf("no parsed file, no key list:\n%s", s)
	}
}
