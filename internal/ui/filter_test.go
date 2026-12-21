package ui

import (
	"strings"
	"testing"
)

func shownApps(m *Model) []string {
	var out []string
	for _, n := range m.nodes {
		if n.kind == kindApp {
			out = append(out, m.apps[n.app].Name)
		}
	}
	return out
}

func TestTreeFilter(t *testing.T) {
	m := demoModel(t, 160, 48)
	all := len(shownApps(m))
	press(m, "/")
	typeText(m, "mine")
	if s := screen(m); !strings.Contains(s, "/mine█") || !strings.Contains(s, "enter keep") {
		t.Fatalf("the footer should show what is typed:\n%s", s)
	}
	if got := shownApps(m); len(got) != 1 || got[0] != "minecraft-flk" {
		t.Fatalf("typing narrows as it goes: %v", got)
	}
	press(m, "enter")
	s := screen(m)
	if m.filterEdit || m.filter != "mine" || !strings.Contains(s, "Apps /mine") || !strings.Contains(s, "esc all apps") {
		t.Fatalf("enter keeps it, shown on the tree: edit %v filter %q\n%s", m.filterEdit, m.filter, s)
	}
	// the host is still there, and the app's own lines
	kinds := map[nodeKind]int{}
	for _, n := range m.nodes {
		kinds[n.kind]++
	}
	if kinds[kindHost] != 1 || kinds[kindMachine] == 0 || kinds[kindVolume] == 0 {
		t.Errorf("a matching app shows all of its lines, and the host stays: %v", kinds)
	}
	// q, typed into the filter, is a letter and not quit
	press(m, "/", "q")
	if m.filterInput != "mineq" || len(shownApps(m)) != 0 || !strings.Contains(screen(m), "nothing matches") {
		t.Errorf("q is typed: %q, apps %v", m.filterInput, shownApps(m))
	}
	press(m, "esc")
	if m.filter != "" || m.filterEdit || len(shownApps(m)) != all {
		t.Errorf("esc while typing drops the filter: %q, %d of %d apps", m.filter, len(shownApps(m)), all)
	}
	// a state: every stopped app, unfolded, and none that runs
	press(m, "/")
	typeText(m, "stopped")
	press(m, "enter")
	got := strings.Join(shownApps(m), " ")
	if !strings.Contains(got, "valheim-flk") || strings.Contains(got, "minecraft-flk") {
		t.Errorf("stopped: %s", got)
	}
	for _, n := range m.nodes {
		if n.kind == kindApp && n.folded {
			t.Errorf("%s is folded under a filter", m.apps[n.app].Name)
		}
	}
	press(m, "esc")
	if m.filter != "" || len(shownApps(m)) != all {
		t.Errorf("esc clears a kept filter: %q", m.filter)
	}
	// a machine's id: its app, with that machine and not the rest
	mc := m.apps[0].Machines[0]
	for _, a := range m.apps {
		if a.Name == testApp {
			mc = a.Machines[0]
		}
	}
	press(m, "/")
	typeText(m, mc.ID[:6])
	press(m, "enter")
	if got := shownApps(m); len(got) != 1 || got[0] != testApp {
		t.Fatalf("by a machine's id: %v", got)
	}
	for _, n := range m.nodes {
		if n.kind == kindVolume || n.kind == kindPorts {
			t.Errorf("only the matching machine is shown under its app: %+v", n)
		}
	}
	// the cursor is on a shown line, and a fold changes nothing
	if n, ok := m.selected(); !ok || !n.selectable() {
		t.Errorf("the cursor should be on a shown line: %+v", n)
	}
	goTo(m, kindApp)
	press(m, "left")
	if len(m.folds) != 0 || !strings.Contains(m.note, "filter") {
		t.Errorf("no fold under a filter: %v %q", m.folds, m.note)
	}
}

// The filter hides lines and nothing else: an action is aimed at the
// line under the cursor, and its confirm names it.
func TestFilterActionTarget(t *testing.T) {
	m := demoModel(t, 160, 48)
	m.opt.TestApps = ""
	press(m, "/")
	typeText(m, "vintage")
	press(m, "enter")
	for i, n := range m.nodes {
		if n.kind == kindMachine {
			m.cursor = i
		}
	}
	n, _ := m.selected()
	if m.apps[n.app].Name != "vintagestory-flk" {
		t.Fatalf("on %s", m.apps[n.app].Name)
	}
	press(m, "enter", "r")
	if m.confirm == nil || !strings.HasPrefix(m.confirm.cmd.Line(), "flk -a vintagestory-flk machine restart ") {
		t.Fatalf("restart of the shown machine: %+v\n%s", m.confirm, screen(m))
	}
	press(m, "n")
}
