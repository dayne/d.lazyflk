package ui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/dayne/d.lazyflk/internal/flk"
)

// "Safe to reboot?": flk stop-all --check --json (flk 0.17.0) asks each
// app with a running machine whether a stop of the host suits it now,
// by the app's own [flk] before_host_stop command. lazyflk draws the
// answers: the verdict first, then the apps that object, the ones that
// agree and the ones flk had nothing to ask.

// stopCheckLines turns the command's output into what the job shows:
// out is its stdout (flk's JSON), said what it printed beside it (stderr:
// errors, and with --wait-hooks who objected while it waited). Output
// that isn't flk's JSON (an error, an older flk) stays as it is.
func stopCheckLines(out []string, said []logLine) []logLine {
	var answers []flk.StopAnswer
	if err := json.Unmarshal([]byte(strings.Join(out, "\n")), &answers); err != nil {
		for _, l := range out {
			said = append(said, logLine{text: l, lower: strings.ToLower(l)})
		}
		return said
	}
	lines := stopAnswerLines(answers)
	if len(said) > 0 {
		lines = append(lines, logLine{})
	}
	return append(lines, said...)
}

func stopAnswerLines(answers []flk.StopAnswer) []logLine {
	rank := func(a flk.StopAnswer) int {
		switch {
		case a.OK == nil:
			return 2
		case *a.OK:
			return 1
		}
		return 0
	}
	sort.SliceStable(answers, func(i, j int) bool { return rank(answers[i]) < rank(answers[j]) })
	var object, fine, silent int
	var body []logLine
	for _, a := range answers {
		on := plural(len(a.Machines), "running machine")
		switch rank(a) {
		case 0:
			object++
			body = append(body, logLine{kind: logBanner, text: fmt.Sprintf("  ✘ %s objects: %s", a.App, or(strings.TrimSpace(a.Detail), "its command failed without a word"))})
			body = append(body, logLine{kind: logDim, text: fmt.Sprintf("      %s; asked with: %s", on, commandText(a.Command))})
		case 1:
			fine++
			text := fmt.Sprintf("  ✔ %s: fine with a stop", a.App)
			if d := strings.TrimSpace(a.Detail); d != "" {
				text += ": " + d
			}
			body = append(body, logLine{kind: logOK, text: text})
		default:
			silent++
			body = append(body, logLine{kind: logDim, text: fmt.Sprintf("  - %s: not asked, it has no [flk] before_host_stop (%s)", a.App, on)})
		}
	}
	var head logLine
	switch {
	case len(answers) == 0:
		head = logLine{kind: logHeader, text: "No app has a running machine: nothing to ask."}
	case object > 0:
		head = logLine{kind: logBanner, text: fmt.Sprintf("%s to a stop of the host now.", objects(object))}
	case fine == 0:
		head = logLine{kind: logHeader, text: fmt.Sprintf("Nothing objects, but nothing was asked: none of the %s has [flk] before_host_stop.", plural(silent, "running app"))}
	case silent > 0:
		head = logLine{kind: logHeader, text: fmt.Sprintf("Nothing objects to a stop of the host: %d of %s asked.", fine, plural(len(answers), "running app"))}
	default:
		head = logLine{kind: logHeader, text: "Nothing objects to a stop of the host."}
	}
	out := append([]logLine{head, {}}, body...)
	out = append(out, logLine{}, logLine{kind: logDim, text: "Nothing was stopped. A shutdown itself asks nobody: this is for the one about to type it."})
	for i := range out {
		out[i].lower = strings.ToLower(out[i].text)
	}
	return out
}

func objects(n int) string {
	if n == 1 {
		return "1 app objects"
	}
	return fmt.Sprintf("%d apps object", n)
}
