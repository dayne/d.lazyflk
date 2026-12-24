package flk

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"sync"
)

// Fake is a Runner that answers from captured flk output (fixtures/, see
// its README for which command made which file) and records every call. A
// command with no fixture fails the way flk does, with an "Error:" message.
type Fake struct {
	FS fs.FS
	// Fail, if set, decides whether an action (a streamed command with no
	// fixture) fails, and how.
	Fail func(args []string) error
	// NoPeers: a host that knows no other (flk's context has no --peers
	// answer to give): most tests are about one host.
	NoPeers bool

	mu     sync.Mutex
	calls  [][]string
	stdins []string
}

func NewFake(fsys fs.FS) *Fake { return &Fake{FS: fsys} }

// Calls returns the argv of every command run so far.
func (f *Fake) Calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.calls...)
}

// Stdins returns the stdin given to each streamed command so far.
func (f *Fake) Stdins() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.stdins...)
}

func (f *Fake) record(args []string) {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string(nil), args...))
	f.mu.Unlock()
}

func (f *Fake) missing(args []string) error {
	return &Error{Args: args, Err: fs.ErrNotExist,
		Stderr: fmt.Sprintf("Error: demo mode has no captured output for: %s", CommandLine(args...))}
}

func (f *Fake) Run(ctx context.Context, args ...string) ([]byte, error) {
	f.record(args)
	if err := ctx.Err(); err != nil {
		return nil, &Error{Args: args, Err: err}
	}
	if name, ok := fixtureFor(args); ok && !(f.NoPeers && name == "context-all-peers.json") {
		out, err := f.read(name)
		if err == nil && (name != "machine-status.json" || recordMatches(out, args[len(args)-1])) {
			return out, nil
		}
	}
	return nil, f.missing(args)
}

// read is a fixture's content. The events are events.txt and then, being
// later, the host's own (events-host.txt: host.problem, host.recovered)
// and a test app's (events-test-app.txt: checks, a stop's reason, a
// skipped backup).
func (f *Fake) read(name string) ([]byte, error) {
	out, err := fs.ReadFile(f.FS, name)
	if err == nil && name == "events.txt" {
		for _, later := range []string{"events-host.txt", "events-test-app.txt", "events-suspend.txt", "events-follow-live.txt"} {
			if more, err := fs.ReadFile(f.FS, later); err == nil {
				out = append(out, more...)
			}
		}
	}
	return out, err
}

// fixtureFor maps a command line to its fixture file name.
func fixtureFor(args []string) (string, bool) {
	// a command for another host (-H HOST, or -a APP@HOST): that host's
	// fixtures are named by its apps, which this host has none of
	peer := false
	if args = Route(args); len(args) >= 2 && args[0] == "-H" {
		args, peer = args[2:], true
	}
	app := ""
	if len(args) >= 2 && (args[0] == "-a" || args[0] == "--app") {
		app, args = args[1], args[2:]
	}
	cmd := strings.Join(args, " ")
	if len(args) > 0 && args[0] == "events" {
		if peer {
			return "events-peer.txt", true
		}
		if hasAny(args, "--since") && !hasAny(args, "-f", "--follow") {
			return "events-backups.txt", true // the Backups tab's history
		}
		return "events.txt", true
	}
	if app == "" && len(args) == 2 && args[0] == "help" && !strings.HasPrefix(args[1], "-") {
		return "help-" + args[1] + ".txt", true
	}
	if peer && app == "" && cmd == "help --all --json" {
		return "help-all.json", true // the same flk on both hosts
	}
	if app == "" {
		name, ok := map[string]string{
			"context":                        "context.txt",
			"context --all":                  "context-all.txt",
			"context --all --json":           "context-all.json",
			"context --all --json --no-host": "context-all-nohost.json",
			"context --all --peers --json":   "context-all-peers.json",
			"machine stats --all --json":     "machine-stats.json",
			"disk --json":                    "disk.json",
			"images --json":                  "images.json",
			"images prune --dry-run":         "images-prune-dry-run.txt",
			"stop-all --check --json":        "stop-check.json",
			"volumes backups --all --json":   "backups-all.json",
			"help --all --json":              "help-all.json",
			"doctor --json":                  "doctor.json",
			"apps list --json":               "apps-list.json",
			"ports list --json":              "ports-list.json",
			"config show --host":             "config-host.json",
			"check --host --json":            "check-host.json",
			"ssh mounts --json":              "ssh-mounts.json",
		}[cmd]
		if ok && peer { // another host's own: peer-doctor.json, peer-disk.json...
			name = "peer-" + name
		}
		return name, ok
	}
	switch {
	case cmd == "context --json":
		return "context-" + app + ".json", true
	case cmd == "status --json":
		return "status-" + app + ".json", true
	case cmd == "check --json", len(args) == 4 && args[0] == "check" && args[1] == "-i" && args[3] == "--json":
		return "check-failing.json", true // any app's: a test app with one check failing
	case peer && len(args) > 0 && args[0] == "logs" && !hasAny(args, "-f", "--follow"):
		return "logs-boot.txt", true // an app's on another host: no real server's log is kept (capture.sh)
	case len(args) > 0 && args[0] == "logs" && hasAny(args, "--boot") && !hasAny(args, "-f", "--follow"):
		return "logs-boot.txt", true // any machine's: a test app's boot
	case len(args) >= 2 && args[0] == "releases" && args[1] == "log": // any app's, any release's: a test app's build (see fixtures/README.md)
		return "releases-log.txt", true
	case cmd == "releases --json":
		return "releases-" + app + ".json", true
	case cmd == "volumes list --json":
		return "volumes-" + app + ".json", true
	case cmd == "secrets list --json":
		return "secrets-" + app + ".json", true
	case cmd == "volumes backups --json":
		return "backups-" + app + ".json", true
	case cmd == "config show", cmd == "config show --json":
		return "config-" + app + ".json", true
	case len(args) >= 3 && args[0] == "files" && (args[1] == "ls" || args[1] == "cat"):
		// files-ls-PATH.json / files-cat-PATH.txt, PATH with / as -
		_, p, _ := strings.Cut(args[2], ":")
		p = strings.ReplaceAll(strings.Trim(p, "/"), "/", "-")
		if p == "" {
			p = "root"
		}
		if args[1] == "ls" {
			return "files-ls-" + p + ".json", true
		}
		return "files-cat-" + p + ".txt", true
	case len(args) == 3 && args[0] == "machine" && args[1] == "status":
		return "machine-status.json", true
	case len(args) > 0 && args[0] == "logs" && !hasAny(args, "-f", "--follow"):
		return "logs-" + app + ".txt", true
	}
	return "", false
}

// recordMatches reports whether a machine record answers to ref, which flk
// accepts as an ID prefix or the machine name.
func recordMatches(out []byte, ref string) bool {
	var r MachineRecord
	if json.Unmarshal(out, &r) != nil || ref == "" {
		return false
	}
	return strings.HasPrefix(r.ID, ref) || r.Name == ref
}

func hasAny(args []string, opts ...string) bool {
	for _, a := range args {
		for _, o := range opts {
			if a == o {
				return true
			}
		}
	}
	return false
}
