package ui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// The Config tab's keys: what the app's flk.toml sets, each with what
// flk says of it. The file is flk's own parse of it (config show --json,
// "parsed"), the meaning flk's own table (help --all --json,
// "config_keys"): lazyflk reads no flk.toml and knows no key itself.

// cfgKey is one key the file sets.
type cfgKey struct {
	path  string         // as written: vm.cpus, checks.port.interval, vm[2].cpus
	value any            // its value as flk parsed it
	key   *flk.ConfigKey // flk's row for it; nil when flk's table has none
}

// keyTable indexes flk's keys by their path ("checks.NAME.interval").
type keyTable struct {
	byKey map[string]int
	keys  []flk.ConfigKey
}

func newKeyTable(keys []flk.ConfigKey) keyTable {
	t := keyTable{byKey: map[string]int{}, keys: keys}
	for i, k := range keys {
		t.byKey[k.Key] = i
	}
	return t
}

// find is flk's row for a path of the file: the path itself, or with
// NAME standing for one part (env.TZ is env.NAME, checks.port.type is
// checks.NAME.type).
func (t keyTable) find(parts []string) (int, bool) {
	if i, ok := t.byKey[strings.Join(parts, ".")]; ok {
		return i, true
	}
	for n := range parts {
		with := append(append(append([]string(nil), parts[:n]...), "NAME"), parts[n+1:]...)
		if i, ok := t.byKey[strings.Join(with, ".")]; ok {
			return i, true
		}
	}
	return 0, false
}

// below reports whether flk's table has keys under a path, so a table
// (or a list of tables) there is gone into, not shown as one value.
func (t keyTable) below(parts []string) bool {
	try := func(p []string) bool {
		prefix := strings.Join(p, ".") + "."
		for _, k := range t.keys {
			if strings.HasPrefix(k.Key, prefix) {
				return true
			}
		}
		return false
	}
	if try(parts) {
		return true
	}
	for n := range parts {
		with := append(append(append([]string(nil), parts[:n]...), "NAME"), parts[n+1:]...)
		if try(with) {
			return true
		}
	}
	return false
}

// fileKeys lists the keys a parsed flk.toml sets, in the order of flk's
// table; those flk's table doesn't have come last, by name.
func fileKeys(parsed map[string]any, t keyTable) []cfgKey {
	type found struct {
		cfgKey
		order int
	}
	var all []found
	var walk func(v any, shown string, parts []string)
	walk = func(v any, shown string, parts []string) {
		i, known := t.find(parts)
		switch x := v.(type) {
		case map[string]any:
			if len(parts) == 0 || t.below(parts) || !known {
				names := make([]string, 0, len(x))
				for k := range x {
					names = append(names, k)
				}
				sort.Strings(names)
				for _, k := range names {
					walk(x[k], strings.TrimPrefix(shown+"."+k, "."), append(append([]string(nil), parts...), k))
				}
				if len(x) > 0 || len(parts) == 0 {
					return
				}
			}
		case []any:
			tables := len(x) > 0
			for _, e := range x {
				_, isMap := e.(map[string]any)
				tables = tables && isMap
			}
			if tables && t.below(parts) { // [[vm]], [[mounts]]: each entry's keys
				for n, e := range x {
					at := shown
					if len(x) > 1 {
						at = fmt.Sprintf("%s[%d]", shown, n+1)
					}
					walk(e, at, parts)
				}
				return
			}
		}
		f := found{cfgKey{path: shown, value: v}, len(t.keys)}
		if known {
			f.key, f.order = &t.keys[i], i
		}
		all = append(all, f)
	}
	walk(parsed, "", nil)
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].order != all[j].order {
			return all[i].order < all[j].order
		}
		return all[i].order == len(t.keys) && all[i].path < all[j].path
	})
	out := make([]cfgKey, len(all))
	for i, f := range all {
		out[i] = f.cfgKey
	}
	return out
}

// tomlValue is a value the way flk.toml would have it, on one line.
func tomlValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "(none)"
	case string:
		return fmt.Sprintf("%q", x)
	case float64:
		if x == float64(int64(x)) {
			return fmt.Sprintf("%d", int64(x))
		}
		return fmt.Sprintf("%v", x)
	case bool:
		return fmt.Sprintf("%v", x)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// keyNote is what flk's table says against a key of the file, "" for an
// ordinary one.
func keyNote(k cfgKey) string {
	switch {
	case k.key == nil:
		return "not a key flk knows: a typo, or a newer flk's"
	case k.key.Read != nil && !*k.key.Read:
		return "fly's: accepted, not used"
	case k.key.Default != nil && tomlValue(k.key.Default) == tomlValue(k.value):
		return "the default anyway"
	}
	return ""
}

// keyAbout is flk's word on a key: its doc, then type and default.
func keyAbout(k flk.ConfigKey, w int) []string {
	out := wrap(or(k.Doc, "(flk has no description for it)"), w)
	var facts []string
	if k.Type != "" {
		facts = append(facts, "type "+k.Type)
	}
	if k.Default != nil {
		facts = append(facts, "default "+tomlValue(k.Default))
	} else if k.Type != "" && k.Type != "table" {
		facts = append(facts, "no default")
	}
	if k.FlkOnly {
		facts = append(facts, "flk only (fly.toml has no such key)")
	}
	if len(facts) > 0 {
		out = append(out, strings.Join(facts, " · "))
	}
	return out
}

// configKeyLines is the Config tab's list of what the file sets; nil
// when this flk gives no parsed file or no key table.
func (m *Model) configKeyLines(cs flk.ConfigShow, w int, base int) []string {
	h, ok := m.flkHelp()
	if !ok || len(h.ConfigKeys) == 0 || len(cs.Parsed) == 0 {
		return nil
	}
	keys := fileKeys(cs.Parsed, newKeyTable(h.ConfigKeys))
	hint := "i: what each means · K: every key flk knows"
	if m.rowsOn {
		hint = "enter: in flk's table · K: every key"
	}
	out := []string{styleTitle.Render("flk.toml sets") + styleDim.Render(fmt.Sprintf("  %d keys  ·  %s", len(keys), hint))}
	nameW := 0
	for _, k := range keys {
		nameW = max(nameW, len(k.path))
	}
	nameW = min(nameW, max(w/2, 16))
	var starts []int
	for i := range keys {
		k := keys[i]
		m.addRow(tabRow{id: "key " + k.path, cfg: &keys[i]}, base+len(out))
		starts = append(starts, len(out))
		line := fmt.Sprintf("%-*s = %s", nameW, k.path, oneLine(tomlValue(k.value)))
		if note := keyNote(k); note != "" {
			style := styleDim
			if k.key == nil {
				style = styleWarn
			}
			line += "  " + style.Render("("+note+")")
		}
		out = append(out, line)
	}
	m.settleRows()
	if m.rowsOn { // the cursor's mark, and flk's word on the key it is on
		var marked []string
		for i, s := range starts {
			end := len(out)
			if i+1 < len(starts) {
				end = starts[i+1]
			}
			if i == 0 {
				marked = append(marked, out[:s]...)
			}
			m.tabRows[len(m.tabRows)-len(keys)+i].line = base + len(marked)
			marked = append(marked, m.rowMark(i)+out[s])
			marked = append(marked, out[s+1:end]...)
			if i == m.rowCur && keys[i].key != nil {
				for _, l := range keyAbout(*keys[i].key, w-6) {
					marked = append(marked, "      "+styleDim.Render(l))
				}
			}
		}
		out = marked
	}
	return append(out, "")
}

// keyTableLines is every flk.toml key flk knows, by table, the app's own
// values beside those its file sets. at is the line of the key asked for.
func keyTableLines(keys []flk.ConfigKey, set []cfgKey, want string, w int) (lines []string, at int) {
	mine := map[string][]cfgKey{}
	for _, k := range set {
		if k.key != nil {
			mine[k.key.Key] = append(mine[k.key.Key], k)
		}
	}
	lines = []string{styleDim.Render("Every flk.toml key this flk knows (flk help --all --json). ● is set in this app's file. / searches."), ""}
	table := "\x00"
	for _, k := range keys {
		if k.Table != table {
			if table != "\x00" {
				lines = append(lines, "")
			}
			table = k.Table
			lines = append(lines, styleTitle.Render(or(table, "(top of the file)")))
		}
		if k.Type == "table" && k.Table == "" {
			continue // a table's own row: its keys follow under their heading
		}
		mark := "  "
		if len(mine[k.Key]) > 0 {
			mark = styleOK.Render("●") + " "
		}
		if want != "" && want == k.Key {
			at = len(lines)
		}
		lines = append(lines, mark+k.Name)
		for _, s := range mine[k.Key] {
			lines = append(lines, "      "+styleOK.Render(s.path+" = "+oneLine(tomlValue(s.value))))
		}
		for _, l := range keyAbout(k, w-8) {
			lines = append(lines, "      "+styleDim.Render(l))
		}
	}
	return lines, at
}

// openKeyTable shows every key flk knows, at the key want ("" for the
// top), in the guides' viewer (it scrolls and searches).
func (m *Model) openKeyTable(app, want string) {
	h, ok := m.flkHelp()
	if !ok || len(h.ConfigKeys) == 0 {
		m.note = "this flk doesn't list its flk.toml keys (flk help --all --json, config_keys)"
		return
	}
	var set []cfgKey
	if f := m.cache[m.configSource(app).cmd]; f != nil {
		text, _ := f.val.(string)
		var cs flk.ConfigShow
		if json.Unmarshal([]byte(text), &cs) == nil {
			set = fileKeys(cs.Parsed, newKeyTable(h.ConfigKeys))
		}
	}
	lines, at := keyTableLines(h.ConfigKeys, set, want, m.width-4)
	m.guides = &guideView{match: -1, fixed: lines, fixedTitle: "flk.toml keys ─ " + app, top: max(at-2, 0)}
	if want != "" {
		m.guides.match = at
	}
}
