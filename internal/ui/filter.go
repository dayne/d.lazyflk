package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// The tree's filter: / narrows the apps to those that match, by name, a
// machine's name or id, a volume's name, or a state (problem, stopped,
// suspended, running). It only hides lines: an action still takes the
// line under the cursor, and its confirm box still names it.

// filterWords are the states a filter can ask for, shown as a hint.
const filterWords = "problem · stopped · suspended · running"

func hasWords(hay string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// machineWords is what a machine answers to.
func machineWords(mc flk.Machine) string {
	s := mc.Name + " " + mc.ID + " " + mc.State
	if mc.Started() {
		s += " running"
	}
	return strings.ToLower(s)
}

// appWords is what an app answers to by itself: its name, and how it is.
func appWords(a flk.App, problems int) string {
	s := a.Name
	if problems > 0 {
		s += " problem"
	}
	if startedCount(a) > 0 {
		s += " running"
	} else {
		s += " stopped"
	}
	return strings.ToLower(s)
}

// filterNodes keeps the tree's lines that match the filter: an app that
// matches with all of its lines, else an app with the machines and
// volumes of it that match. The host and the sections stay.
func (m *Model) filterNodes(nodes []node) []node {
	words := strings.Fields(strings.ToLower(m.filterText()))
	if len(words) == 0 {
		return nodes
	}
	whole := map[int]bool{} // apps that match by themselves
	some := map[int]bool{}  // apps with a machine or volume that matches
	for i, a := range m.apps {
		whole[i] = hasWords(appWords(a, len(appProblems(a, problemSteps(*m.hc)))), words)
		for _, mc := range a.Machines {
			some[i] = some[i] || hasWords(machineWords(mc), words)
		}
		for _, v := range a.Volumes {
			some[i] = some[i] || hasWords(strings.ToLower(v.Name), words)
		}
	}
	var out []node
	shown := 0
	for _, n := range nodes {
		keep := true
		switch n.kind {
		case kindApp:
			keep = whole[n.app] || some[n.app]
			if keep {
				shown++
			}
		case kindMachine:
			keep = whole[n.app] || hasWords(machineWords(m.apps[n.app].Machines[n.machine]), words)
		case kindVolume:
			keep = whole[n.app] || hasWords(strings.ToLower(m.apps[n.app].Volumes[n.volume].Name), words)
		case kindPorts:
			keep = whole[n.app]
		case kindInfo:
			keep = n.text == "" // "no apps": the filter's own line says it
		}
		if keep {
			out = append(out, n)
		}
	}
	if shown == 0 && len(out) > 0 {
		out = append(out[:1], append([]node{{kind: kindInfo, text: "nothing matches (esc clears)"}}, out[1:]...)...)
	}
	return out
}

// filterText is the filter in effect: what is being typed, or what was kept.
func (m *Model) filterText() string {
	if m.filterEdit {
		return m.filterInput
	}
	return m.filter
}

func (m *Model) refilter() {
	key := ""
	if n, ok := m.selected(); ok {
		key = n.key(m.apps)
	}
	if m.hc != nil {
		m.rebuild(key)
	}
}

func (m *Model) openFilter() {
	m.filterEdit, m.filterInput = true, m.filter
	m.closeRows()
}

// clearFilter drops the filter; it reports whether there was one.
func (m *Model) clearFilter() bool {
	if m.filter == "" && !m.filterEdit {
		return false
	}
	m.filter, m.filterEdit, m.filterInput = "", false, ""
	m.refilter()
	return true
}

// filterKey is a key while the filter is typed: the tree narrows as it is.
func (m *Model) filterKey(msg tea.KeyPressMsg) tea.Cmd {
	switch k := msg.String(); k {
	case "enter":
		m.filter, m.filterEdit = strings.TrimSpace(m.filterInput), false
	case "esc":
		m.clearFilter()
		return nil
	case "up", "down":
		m.filter, m.filterEdit = strings.TrimSpace(m.filterInput), false
		m.refilter()
		m.move(map[string]int{"up": -1, "down": 1}[k])
		return nil
	case "backspace":
		if r := []rune(m.filterInput); len(r) > 0 {
			m.filterInput = string(r[:len(r)-1])
		}
	case "space":
		m.filterInput += " "
	default:
		m.filterInput += msg.Text
	}
	m.refilter()
	return nil
}

// filterFoot is the footer while the filter is typed.
func (m *Model) filterFoot() string {
	return "/" + m.filterInput + "█" + styleDim.Render("   enter keep · esc clear · a name, a machine's id, or: "+filterWords)
}
