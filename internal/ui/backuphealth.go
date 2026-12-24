package ui

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// The host's Backups tab: every volume on the host in one list, the ones
// to look at first. It reads what lazyflk already asks flk for an app at
// a time (volumes backups --json), the host's settings, and the backup
// events of the last days. Read-only: the actions are on each volume.

const healthDays = 14 // the strip: one mark a day

// backupEventsSource is the backup.* events of the last healthDays days.
func (m *Model) backupEventsSource() *source {
	c := m.client()
	since := fmt.Sprintf("%dd", healthDays)
	return flkSource([]string{"events", "--all", "--json", "--since", since}, 5*time.Minute,
		func(ctx context.Context) (backupEvents, error) {
			ev, err := c.BackupEvents(ctx, since)
			return backupEvents(ev), err
		})
}

// backupEvents is that source's value (a type of its own in the cache).
type backupEvents []flk.Event

// backupHealthSources is everything the tab reads.
func (m *Model) backupHealthSources() []*source {
	return append([]*source{m.hostConfigSource(), m.backupEventsSource()}, m.hostBackupSources()...)
}

// Ranks, worst first. A volume never backed up is last and dim: the
// schedule is the admin's own timer. One its flk.toml names in
// [flk.backup] none (flk 0.23.0) is meant to have none, and comes after.
const (
	rankBad = iota
	rankStale
	rankCopy
	rankUnverified
	rankOK
	rankLoading
	rankNever
	rankNone
)

// volHealth is one volume's row.
type volHealth struct {
	app, vol string
	rank     int
	state    string // the first words of its second line
	backups  []flk.Backup
	bytes    int64 // all its backups
	days     [healthDays]byte
}

// Marks of a day on the strip, in the order one wins over another.
const (
	dayNone    = 0
	daySkipped = 1 // backup --if-changed found nothing new
	dayBackup  = 2
	dayFailed  = 3
)

// backupHealth builds the rows, worst first, then by app and volume.
func (m *Model) backupHealth() []volHealth {
	now := m.now().UTC()
	warnDays, copyDays, copyTo := 0.0, 0.0, ""
	if f := m.cache[m.hostConfigSource().cmd]; f != nil {
		if hc, ok := f.val.(flk.HostConfig); ok {
			warnDays, _ = strconv.ParseFloat(hc.Value("backup_warn_days"), 64)
			copyDays, _ = strconv.ParseFloat(hc.Value("backup_copy_warn_days"), 64)
			copyTo = hc.Value("backup_copy_to")
		}
	}
	var events backupEvents
	if f := m.cache[m.backupEventsSource().cmd]; f != nil {
		events, _ = f.val.(backupEvents)
	}
	day := func(ts string) (int, time.Time, bool) { // which column of the strip
		t, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			return 0, t, false
		}
		today := now.Truncate(24 * time.Hour)
		i := healthDays - 1 - int(today.Sub(t.UTC().Truncate(24*time.Hour)).Hours()/24)
		return i, t, i >= 0 && i < healthDays
	}
	var out []volHealth
	for _, a := range m.apps[:m.local] { // this host's (or, drawn as a peer, that one's)
		all, errText := m.hostBackups(a.Name)
		for _, v := range a.Volumes {
			h := volHealth{app: a.Name, vol: v.Name, backups: volumeBackups(v, all)}
			var lastSkip, lastFail time.Time
			for _, e := range events {
				if e.App != a.Name || e.Volume != v.Name {
					continue
				}
				i, t, ok := day(e.At)
				mark := byte(dayNone)
				switch e.Type {
				case "backup.succeeded":
					mark = dayBackup
				case "backup.skipped":
					mark = daySkipped
					if t.After(lastSkip) {
						lastSkip = t
					}
				case "backup.failed":
					mark = dayFailed
					if t.After(lastFail) {
						lastFail = t
					}
				}
				if ok && mark > h.days[i] {
					h.days[i] = mark
				}
			}
			for _, b := range h.backups {
				h.bytes += b.BytesUsed
				if i, _, ok := day(b.CreatedAt); ok && h.days[i] < dayBackup {
					h.days[i] = dayBackup // a backup older than the events flk still has
				}
			}
			switch {
			case v.NoBackup: // doctor passes it by too, whatever backups it has
				h.rank, h.state = rankNone, "no backups, on purpose ([flk.backup] none)"
				if n := len(h.backups); n > 0 {
					made, _ := time.Parse(time.RFC3339, h.backups[0].CreatedAt)
					h.state += fmt.Sprintf(" · %s kept, newest %s ago", plural(n, "backup"), span(now.Sub(made)))
				}
			case all == nil && errText != "":
				h.rank, h.state = rankBad, errText
			case all == nil:
				h.rank, h.state = rankLoading, "loading…"
			case len(h.backups) == 0:
				h.rank, h.state = rankNever, "never backed up"
			default:
				h.rank, h.state = healthOf(h.backups, now, lastSkip, lastFail, warnDays, copyDays, copyTo)
			}
			out = append(out, h)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].rank != out[j].rank {
			return out[i].rank < out[j].rank
		}
		if out[i].app != out[j].app {
			return out[i].app < out[j].app
		}
		return out[i].vol < out[j].vol
	})
	return out
}

// healthOf ranks a volume by its backups (newest first), with what the
// events add: the newest skip (the backup is current as of then) and the
// newest failure.
func healthOf(bs []flk.Backup, now, lastSkip, lastFail time.Time, warnDays, copyDays float64, copyTo string) (int, string) {
	b := bs[0]
	made, _ := time.Parse(time.RFC3339, b.CreatedAt)
	fresh := made // as doctor counts it: a skip says nothing was new
	if t, err := time.Parse(time.RFC3339, b.CheckedAt); err == nil && t.After(fresh) {
		fresh = t
	}
	if lastSkip.After(fresh) {
		fresh = lastSkip
	}
	switch {
	case lastFail.After(made):
		return rankBad, "the last backup failed (" + span(now.Sub(lastFail)) + " ago)"
	case b.Check == "errors":
		return rankBad, "the newest backup's check found errors"
	case b.Verify == "errors" || b.Verify == "hook_failed":
		return rankBad, "the newest backup failed its verify"
	case warnDays > 0 && !fresh.IsZero() && now.Sub(fresh) > time.Duration(warnDays*24*float64(time.Hour)):
		return rankStale, "no backup for " + span(now.Sub(fresh))
	}
	// its copy elsewhere: the newest backup's, or how old the newest good one is
	var copied time.Time
	failed := false
	for i, o := range bs {
		for _, c := range o.Copies {
			if i == 0 && !c.OK {
				failed = true
			}
			if t, err := time.Parse(time.RFC3339, o.CreatedAt); err == nil && c.OK && c.PrunedAt == "" && t.After(copied) {
				copied = t
			}
		}
	}
	limit := time.Duration(copyDays * 24 * float64(time.Hour))
	if limit == 0 {
		limit = 24 * time.Hour
	}
	switch {
	case failed:
		return rankCopy, "the newest backup's copy failed"
	case copyTo != "" && copied.IsZero():
		return rankCopy, "no copy in " + copyTo
	case copyTo != "" && copied.Before(made) && now.Sub(copied) > limit:
		return rankCopy, "newest copy is " + span(now.Sub(copied)) + " old"
	case b.Verify == "":
		return rankUnverified, ""
	}
	return rankOK, ""
}

// backupHealthLines renders the tab.
func (m *Model) backupHealthLines(w int) []string {
	rows := m.backupHealth()
	now := m.now().UTC()
	var out []string
	listed := flk.CommandLine("-a", "APP", "volumes", "backups", "--json") + "  (each app)"
	if m.hasAllBackups() { // flk 0.19.0: one call
		listed = m.allBackupsSource().cmd
	}
	for _, l := range wrapIndent("$ "+listed+", "+m.backupEventsSource().cmd, w) {
		out = append(out, styleDim.Render(l))
	}
	if f := m.cache[m.backupEventsSource().cmd]; f != nil && f.err != nil {
		out = append(out, styleDim.Render("no history of the last days: "+firstLine(f.err.Error())))
	}
	out = append(out, "")
	if len(rows) == 0 {
		return append(out, styleDim.Render("no volumes on this host"))
	}
	count := map[int]int{}
	nameW := 0
	var total int64
	for _, r := range rows {
		count[r.rank]++
		total += r.bytes
		nameW = max(nameW, len(r.app)+len(r.vol)+3)
	}
	look := count[rankBad] + count[rankStale] + count[rankCopy]
	head := plural(len(rows), "volume") + ": "
	if look > 0 {
		head += styleWarn.Render(fmt.Sprintf("%d to look at", look)) + ", "
	}
	head += fmt.Sprintf("%d fine", count[rankOK]+count[rankUnverified])
	if n := count[rankNever]; n > 0 {
		head += fmt.Sprintf(", %d never backed up", n)
	}
	if n := count[rankNone]; n > 0 {
		head += fmt.Sprintf(", %d meant to have none", n)
	}
	out = append(out, head+styleDim.Render(" · "+human(total)+" of backups"))
	nameW = min(nameW, max(w-healthDays-4, 12))
	out = append(out, styleDim.Render(fmt.Sprintf("  %-*s %s", nameW, "", stripHead(now))))
	for i, r := range rows {
		m.addRow(tabRow{id: r.app + "/" + r.vol, app: r.app, vol: r.vol}, len(out))
		if i == len(rows)-1 {
			m.settleRows()
		}
		icon := styleOK.Render("✔")
		switch r.rank {
		case rankBad:
			icon = styleBad.Render("✘")
		case rankStale, rankCopy:
			icon = styleWarn.Render("!")
		case rankLoading, rankNever, rankNone:
			icon = styleDim.Render("·")
		}
		name := fit(r.app+" / "+r.vol, nameW)
		if r.rank == rankNone {
			out = append(out, icon+" "+styleDim.Render(name+" "+strings.Repeat("·", healthDays)+"  "+r.state))
			continue
		}
		if r.rank == rankNever {
			out = append(out, icon+" "+styleDim.Render(name+" "+strings.Repeat("·", healthDays)+"  never backed up"))
			continue
		}
		out = append(out, icon+" "+name+" "+stripText(r.days))
		if len(r.backups) == 0 {
			out = append(out, "  "+styleDim.Render(r.state))
			continue
		}
		b := r.backups[0]
		made, _ := time.Parse(time.RFC3339, b.CreatedAt)
		parts := []string{"newest " + span(now.Sub(made)) + " ago", checkText(b)}
		if b.Verify == "" {
			parts = append(parts, "not verified")
		} else if b.Verify == "clean" {
			parts = append(parts, "verified")
		}
		if c := copyWord(b); c != "" {
			parts = append(parts, c)
		}
		parts = append(parts, fmt.Sprintf("%s, %s (holds %s)", plural(len(r.backups), "backup"), human(r.bytes), human(b.BytesUsed)))
		line := strings.Join(parts, " · ")
		if r.state != "" {
			out = append(out, "  "+styleWarn.Render(r.state))
		}
		for _, l := range wrap(line, w-2) {
			out = append(out, "  "+styleDim.Render(l))
		}
	}
	if m.rowsOn { // the cursor's mark: the rows are settled only after the last
		for i, r := range m.tabRows {
			out[r.line] = m.rowMark(i) + out[r.line]
		}
	}
	hint := "i: go through them; enter on one goes to the volume, where its actions are"
	if viewHost != "" {
		hint = "its volumes are in the tree, under " + viewHost
	}
	if m.rowsOn {
		hint = "enter: go to the volume, where its actions are · esc back"
	}
	out = append(out, "", styleDim.Render("● backed up  ○ nothing new (backup --if-changed)  ✘ failed  · nothing"), styleDim.Render(hint))
	return out
}

// copyWord says where the newest backup's copy stands, "" without one.
func copyWord(b flk.Backup) string {
	for _, c := range b.Copies {
		switch {
		case !c.OK:
			return "copy failed"
		case c.PrunedAt != "":
			return "copy pruned"
		}
	}
	if len(b.Copies) > 0 {
		return "copied"
	}
	return ""
}

// stripText is a volume's last days, oldest first.
func stripText(days [healthDays]byte) string {
	var sb strings.Builder
	for _, d := range days {
		switch d {
		case dayBackup:
			sb.WriteString(styleOK.Render("●"))
		case daySkipped:
			sb.WriteString(styleDim.Render("○"))
		case dayFailed:
			sb.WriteString(styleBad.Render("✘"))
		default:
			sb.WriteString(styleDim.Render("·"))
		}
	}
	return sb.String()
}

// stripHead labels the strip's ends: the first day and today (UTC).
func stripHead(now time.Time) string {
	first := now.AddDate(0, 0, -(healthDays - 1)).Format("Jan 2")
	last := "today"
	pad := healthDays - len(first) - len(last)
	if pad < 1 {
		return first
	}
	return first + strings.Repeat(" ", pad) + last
}
