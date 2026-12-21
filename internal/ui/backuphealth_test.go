package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/dayne/d.lazyflk/internal/flk"
)

// healthOf's order: a failure, then age, then the copy, then verify.
func TestHealthOf(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	day := 24 * time.Hour
	ok := flk.BackupCopy{To: "/copy", OK: true}
	b := func(age time.Duration, f func(*flk.Backup)) flk.Backup {
		x := flk.Backup{CreatedAt: ago(age), Check: "clean", Verify: "clean", Copies: []flk.BackupCopy{ok}}
		if f != nil {
			f(&x)
		}
		return x
	}
	var none time.Time
	for _, c := range []struct {
		name             string
		bs               []flk.Backup
		lastSkip, failed time.Time
		rank             int
		state            string
	}{
		{"fresh", []flk.Backup{b(time.Hour, nil)}, none, none, rankOK, ""},
		{"old", []flk.Backup{b(5*day, nil)}, none, none, rankStale, "no backup for 5d 0h"},
		{"old, but a skip since says nothing was new", []flk.Backup{b(5*day, nil)}, now.Add(-time.Hour), none, rankOK, ""},
		{"old, checked_at on the row", []flk.Backup{b(5*day, func(x *flk.Backup) { x.CheckedAt = ago(time.Hour) })}, none, none, rankOK, ""},
		{"a failure after the newest backup", []flk.Backup{b(day, nil)}, none, now.Add(-time.Hour), rankBad, "the last backup failed (1h ago)"},
		{"a failure before it", []flk.Backup{b(time.Hour, nil)}, none, now.Add(-day), rankOK, ""},
		{"check errors", []flk.Backup{b(time.Hour, func(x *flk.Backup) { x.Check = "errors" })}, none, none, rankBad, "the newest backup's check found errors"},
		{"verify failed", []flk.Backup{b(time.Hour, func(x *flk.Backup) { x.Verify = "hook_failed" })}, none, none, rankBad, "the newest backup failed its verify"},
		{"copy failed", []flk.Backup{b(time.Hour, func(x *flk.Backup) { x.Copies = []flk.BackupCopy{{To: "/copy", Error: "no route"}} })}, none, none, rankCopy, "the newest backup's copy failed"},
		{"never copied", []flk.Backup{b(time.Hour, func(x *flk.Backup) { x.Copies = nil })}, none, none, rankCopy, "no copy in /copy"},
		{"copy still being made", []flk.Backup{b(time.Hour, func(x *flk.Backup) { x.Copies = nil }), b(day, nil)}, none, none, rankOK, ""},
		{"copies stopped days ago", []flk.Backup{b(time.Hour, func(x *flk.Backup) { x.Copies = nil }), b(3*day, nil)}, none, none, rankCopy, "newest copy is 3d 0h old"},
		{"not verified", []flk.Backup{b(time.Hour, func(x *flk.Backup) { x.Verify = "" })}, none, none, rankUnverified, ""},
	} {
		rank, state := healthOf(c.bs, now, c.lastSkip, c.failed, 3, 2, "/copy")
		if rank != c.rank || state != c.state {
			t.Errorf("%s: rank %d %q, want %d %q", c.name, rank, state, c.rank, c.state)
		}
	}
	// no backup_warn_days, no backup_copy_to: age and copies aren't judged
	if rank, state := healthOf([]flk.Backup{b(40*day, func(x *flk.Backup) { x.Copies = nil })}, now, none, none, 0, 0, ""); rank != rankOK {
		t.Errorf("nothing set: rank %d %q", rank, state)
	}
}

// The tab on the fixtures: every volume of the host once, the ones never
// backed up last, minecraft's quiet days read as nothing new.
func TestBackupsTab(t *testing.T) {
	m := demoModel(t, 160, 48)
	goTo(m, kindHost)
	i := 0
	for j, n := range tabNames(kindHost) {
		if n == "Backups" {
			i = j
		}
	}
	press(m, string(rune('1'+i)))
	send(m)
	rows := m.backupHealth()
	vols := 0
	for _, a := range m.apps {
		vols += len(a.Volumes)
	}
	if len(rows) != vols || vols < 5 {
		t.Fatalf("%d rows for %d volumes", len(rows), vols)
	}
	seenNever := false
	for _, r := range rows {
		if r.rank == rankLoading || strings.Contains(r.state, "can't list") {
			t.Errorf("%s/%s isn't loaded: %q", r.app, r.vol, r.state)
		}
		if seenNever && r.rank != rankNever {
			t.Errorf("%s/%s comes after a volume never backed up", r.app, r.vol)
		}
		seenNever = seenNever || r.rank == rankNever
		if r.app == "minecraft-flk" && r.vol == "world" {
			marks := map[byte]int{}
			for _, d := range r.days {
				marks[d]++
			}
			if marks[dayBackup] == 0 || marks[daySkipped] == 0 || r.rank > rankOK {
				t.Errorf("minecraft's world: rank %d %q, days %v", r.rank, r.state, r.days)
			}
		}
	}
	if !seenNever {
		t.Error("the fixtures have volumes without a backup; none is shown as never backed up")
	}
	text := ansi.Strip(strings.Join(m.backupHealthLines(100), "\n"))
	for _, want := range []string{"minecraft-flk / world", "never backed up", "holds", "nothing new"} {
		if !strings.Contains(text, want) {
			t.Errorf("the tab lacks %q:\n%s", want, text)
		}
	}
}

// What flk 0.12.0 and 0.13.0 add to a backup's row, and to the confirm.
func TestBackupWaitAndTrim(t *testing.T) {
	w, trimmed := 0.1, int64(1500<<20)
	v := flk.Volume{ID: "vol_1", Name: "data"}
	bs := []flk.Backup{{File: "data-1.ext4", VolumeID: "vol_1", Volume: "data", Mode: "pause", Seconds: 7, WindowSeconds: &w, TrimmedBytes: &trimmed, CreatedAt: "2026-12-21T10:00:00Z"}}
	text := ansi.Strip(strings.Join(backupLines(v, bs), "\n"))
	for _, want := range []string{"machine paused 0.1s of 7.0s", "gave 1.5G back to the host first"} {
		if !strings.Contains(text, want) {
			t.Errorf("backup lines lack %q:\n%s", want, text)
		}
	}
	// real rows (flk 0.13.0): a stop, a pause and a live backup of a test app
	real := fixtureJSON[[]flk.Backup](t, "backups-window.json")
	text = ansi.Strip(strings.Join(backupLines(flk.Volume{ID: real[0].VolumeID, Name: real[0].Volume}, real), "\n"))
	for _, want := range []string{"mode live · release v1 · copied live 0.0s of 5.0s", "machine paused 0.0s of 5.0s", "machine down 3.4s of 3.5s"} {
		if !strings.Contains(text, want) {
			t.Errorf("the fixture's rows lack %q:\n%s", want, text)
		}
	}
	// a real row of a volume mounted with discard: trimmed before the copy
	tr := fixtureJSON[[]flk.Backup](t, "backups-trimmed.json")
	text = ansi.Strip(strings.Join(backupLines(flk.Volume{ID: tr[0].VolumeID, Name: tr[0].Volume}, tr), "\n"))
	if tr[0].TrimmedBytes == nil || !strings.Contains(text, "back to the host first") || !strings.Contains(text, "machine paused") {
		t.Errorf("the trimmed fixture's row:\n%s", text)
	}
	bs[0].WindowSeconds, bs[0].TrimmedBytes = nil, nil // an older flk
	text = ansi.Strip(strings.Join(backupLines(v, bs), "\n"))
	if !strings.Contains(text, "took 7s") || strings.Contains(text, "back to the host") {
		t.Errorf("without the new fields:\n%s", text)
	}
}

// flk 0.12.0's warning that backups have no copy elsewhere: its fix is
// the host settings form on backup_copy_to (flk's wording, lib/flk/cli/setup.rb).
func TestNoBackupCopyOpensSettings(t *testing.T) {
	m := demoModel(t, 160, 48)
	withState(t, m, func(hc *flk.HostContext) {
		hc.NextSteps = []string{"optional: backups are only in /data/flk-backups: no copy on another disk or host (backup_copy_to isn't set) -> " +
			"flk config set backup_copy_to=/another/disk/flk (or HOST:DIR over ssh), then flk -a APP volumes copy; flk help operate"}
	})
	press(m, "a")
	if !strings.Contains(screen(m), "→ enter: settings: set backup_copy_to in host.toml") {
		t.Fatalf("hint:\n%s", screen(m))
	}
	press(m, "enter")
	if m.form == nil || len(m.form.act.Fields) == 0 || m.form.act.Fields[0].Name != "backup_copy_to" {
		t.Fatalf("form:\n%s", screen(m))
	}
}

// flk's step kinds: ok is no step, setup and info come after the
// problems with marks of their own, and a kind lazyflk doesn't know
// stays a problem.
func TestStepKindsShown(t *testing.T) {
	m := demoModel(t, 160, 48)
	withState(t, m, func(hc *flk.HostContext) {
		hc.NextSteps = nil
		hc.NextStepsDetail = nil
		for _, s := range [][2]string{
			{"a: all good (logs: flk logs)", "ok"},
			{"b: host port 80 is held by another machine; this one gets it when that stops", "info"},
			{"c: deploy the first release: flk deploy", "setup"},
			{"d: something a newer flk says", "novel"},
			{"e: check web failing", "problem"},
		} {
			hc.NextSteps = append(hc.NextSteps, s[0])
			hc.NextStepsDetail = append(hc.NextStepsDetail, flk.StepDetail{Text: s[0], Kind: s[1]})
		}
	})
	var got []string
	for _, it := range m.attnItems() {
		if len(it.text) > 2 && it.text[1] == ':' {
			got = append(got, ansi.Strip(it.icon)+it.text[:1])
		}
	}
	if s := strings.Join(got, " "); s != "!d !e →c ·b" {
		t.Errorf("attention items: %s", s)
	}
	// real ones: a test app registered, before its volume and first deploy
	ac := fixtureJSON[flk.AppContext](t, "context-flkt-lazyflk-s8.json")
	withState(t, m, func(hc *flk.HostContext) {
		hc.NextSteps, hc.NextStepsDetail = nil, nil
		for _, d := range ac.NextStepsDetail {
			d.Text = "flkt-lazyflk-s8: " + d.Text // as context --all prefixes them
			hc.NextSteps = append(hc.NextSteps, d.Text)
			hc.NextStepsDetail = append(hc.NextStepsDetail, d)
		}
	})
	items := m.attnItems()
	if len(ac.NextStepsDetail) != 2 || len(items) < 2 || ansi.Strip(items[0].icon) != "→" || !strings.Contains(items[1].text, "deploy the first release") {
		t.Errorf("the fixture's setup steps: %d detailed, items %+v", len(ac.NextStepsDetail), items)
	}
	// and a real info step: a test app whose host port another one holds
	info := fixtureJSON[flk.AppContext](t, "context-flkt-lazyflk-s9b.json")
	if len(info.NextStepsDetail) != 1 || info.NextStepsDetail[0].Kind != "info" {
		t.Fatalf("the s9b fixture should have one info step: %+v", info.NextStepsDetail)
	}
	withState(t, m, func(hc *flk.HostContext) {
		hc.NextSteps, hc.NextStepsDetail = nil, nil
		for _, d := range append(append([]flk.StepDetail(nil), info.NextStepsDetail...), ac.NextStepsDetail...) {
			d.Text = d.App + ": " + d.Text
			hc.NextSteps = append(hc.NextSteps, d.Text)
			hc.NextStepsDetail = append(hc.NextStepsDetail, d)
		}
	})
	if items := m.attnItems(); len(items) != 3 || ansi.Strip(items[2].icon) != "·" || !strings.Contains(items[2].text, "held by another machine") {
		t.Errorf("the info step comes after the setup steps, with its dot: %+v", items)
	}
}

// A step that only informs (the s9b fixture's: its host port is held by
// another machine) doesn't make its app one with a problem: no ! in the
// tree, a dot on the Overview and in the panel.
func TestInfoStepIsNoProblem(t *testing.T) {
	m := demoModel(t, 160, 48)
	d := fixtureJSON[flk.AppContext](t, "context-flkt-lazyflk-s9b.json").NextStepsDetail[0]
	d.Text = testApp + ": " + d.Text // as context --all would have it for this app
	withState(t, m, func(hc *flk.HostContext) {
		hc.NextSteps = append(hc.NextSteps, d.Text)
		hc.NextStepsDetail = append(hc.NextStepsDetail, d)
	})
	goTo(m, kindApp)
	n, _ := m.selected()
	a := m.apps[n.app]
	if !m.appHealthy(a) || strings.Contains(ansi.Strip(m.treeLine(n)), "!") {
		t.Errorf("an info step isn't a problem: healthy %v, tree line %q", m.appHealthy(a), ansi.Strip(m.treeLine(n)))
	}
	press(m, "1")
	s := screen(m)
	if !strings.Contains(s, "· host port tcp/39209 is held by another machine") || strings.Contains(s, "! host port") {
		t.Errorf("the Overview shows it with a dot:\n%s", s)
	}
	if !strings.Contains(s, "· "+testApp+": host port tcp/39209") {
		t.Errorf("the panel shows it too:\n%s", s)
	}
}
