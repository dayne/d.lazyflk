package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/dayne/d.lazyflk/fixtures"
)

func textLines(s string) []string {
	return strings.Split(strings.TrimRight(s, "\n"), "\n")
}

func joined(lines []logLine) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.text + "\n")
	}
	return b.String()
}

// "Safe to reboot?": flk's answers (stop-all --check --json, from three
// test apps and the host's own) are drawn with the verdict first, then
// the app that objects, the one that agrees, the ones not asked.
func TestStopCheckAnswers(t *testing.T) {
	raw, err := fixtures.FS.ReadFile("stop-check-flkt.json")
	if err != nil {
		t.Fatal(err)
	}
	// what flk says while it waits is stderr, and plain text to the job
	lines := stopCheckLines(textLines(string(raw)), []logLine{{text: "==> Waiting up to 10m for 1 app", kind: logHeader}, {text: "warning: slow"}})
	s := joined(lines)
	if lines[0].text != "1 app objects to a stop of the host now." || lines[0].kind != logBanner {
		t.Errorf("the verdict comes first: %+v", lines[0])
	}
	obj, fine, not := strings.Index(s, "✘ flkt-lazyflk-s13a objects: 2 players on"), strings.Index(s, "✔ flkt-lazyflk-s13b: fine with a stop: nobody on"), strings.Index(s, "- flkt-lazyflk-s13c: not asked")
	if obj < 0 || fine < obj || not < fine {
		t.Errorf("objects, fine, not asked, in that order (%d %d %d):\n%s", obj, fine, not, s)
	}
	if !strings.Contains(s, "asked with: echo checking players; echo 2 players on; exit 1") || !strings.Contains(s, "Nothing was stopped.") {
		t.Errorf("the command that objected, and that nothing stopped:\n%s", s)
	}
	if !strings.HasSuffix(s, "warning: slow\n") || strings.Contains(s, `"app"`) {
		t.Errorf("flk's stderr stays, its JSON doesn't:\n%s", s)
	}

	// the host as it is (no app has the key): nothing objects, and that
	// says nothing
	raw, err = fixtures.FS.ReadFile("stop-check.json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"ok": true`) || strings.Contains(string(raw), `"ok": false`) {
		t.Skip("an app on the host has before_host_stop now: the fixture has answers")
	}
	if s := joined(stopCheckLines(textLines(string(raw)), nil)); !strings.HasPrefix(s, "Nothing objects, but nothing was asked: none of the ") {
		t.Errorf("nobody asked isn't a yes:\n%s", s)
	}

	// what isn't flk's JSON stays as flk printed it
	plain := []logLine{{text: "Error: unknown option --check", kind: logError}}
	if got := stopCheckLines(nil, plain); len(got) != 1 || got[0].text != plain[0].text {
		t.Errorf("an error stays: %+v", got)
	}
	if got := joined(stopCheckLines(textLines("[]"), nil)); !strings.HasPrefix(got, "No app has a running machine") {
		t.Errorf("no running app: %s", got)
	}
}

// The check only looks: on the host's menu under --test-apps and
// --read-only, and it asks to run flk stop-all --check.
func TestStopCheckRunsEverywhere(t *testing.T) {
	for _, mode := range []string{"", "test-apps", "read-only"} {
		m := demoModel(t, 160, 48)
		switch mode {
		case "test-apps":
			m.opt.TestApps = "flkt-"
		case "read-only":
			m.opt.ReadOnly = true
		}
		goTo(m, kindHost)
		press(m, "enter")
		if s := screen(m); !strings.Contains(s, "R  safe to reboot?  ask each running app") {
			t.Fatalf("%q: on the menu, not greyed:\n%s", mode, s)
		}
		press(m, "R") // the form (flk 0.21.0): ask once is the default
		for i := 0; i < 4 && m.confirm == nil && m.form != nil; i++ {
			press(m, "enter")
		}
		s := screen(m)
		if m.confirm == nil || !strings.Contains(s, "$ flk stop-all --check --json") || !strings.Contains(s, "Stops nothing.") {
			t.Fatalf("%q: asks first, saying what runs: note %q\n%s", mode, m.note, s)
		}
		press(m, "y")
		if j := m.shown; j == nil || j.shape == "" || j.exits[2] == "" || m.note != "" {
			t.Errorf("%q: it runs: job %+v note %q", mode, j, m.note)
		}
	}
}

// [flk] before_host_stop is said on the Config summary.
func TestConfigBeforeHostStop(t *testing.T) {
	raw, err := fixtures.FS.ReadFile("config-flkt-lazyflk-s13a.json") // flk 0.17.0
	if err != nil {
		t.Fatal(err)
	}
	s := ansi.Strip(strings.Join(configLines(string(raw), 200), "\n"))
	if !strings.Contains(s, "reboot?   echo checking players; echo 2 players on; exit 1 (what safe to reboot? on the host's menu asks") {
		t.Errorf("the command isn't said:\n%s", s[:min(len(s), 900)])
	}
	raw, _ = fixtures.FS.ReadFile("config-minecraft-flk.json")
	if s := ansi.Strip(strings.Join(configLines(string(raw), 200), "\n")); strings.Contains(s, "reboot?") {
		t.Errorf("an app without the key has no line:\n%s", s[:min(len(s), 900)])
	}
}
