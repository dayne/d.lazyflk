// Package actions is lazyflk's action table (SPEC 5.4): for a selection,
// everything that can be done to it, each as the exact flk command it
// runs. It knows nothing about the screen; the UI shows these, asks for
// fields and confirmation, then runs Command.Args.
package actions

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dayne/d.lazyflk/internal/flk"
	"github.com/dayne/d.lazyflk/internal/host"
)

// Kind is what's selected.
type Kind int

const (
	App Kind = iota
	Machine
	Volume
	Ports
	Host
)

// Target is the selection, with what flk reported about it.
type Target struct {
	Kind       Kind
	App        flk.App     // all kinds but Host
	Machine    flk.Machine // Machine
	Volume     flk.Volume  // Volume
	Apps       []flk.App   // Host: every app
	Problems   []flk.DoctorCheck
	Backups    []flk.Backup    // the app's backups; nil until loaded
	BackupsErr string          // why they couldn't be listed
	Releases   []flk.Release   // the app's releases; nil until loaded
	StateDir   string          // flk's state dir: volumes outside it are external
	Help       *flk.Help       // flk's command table, for options newer flks have; nil until loaded
	HostConfig *flk.HostConfig // Host: host.toml's settings (flk config show --host); nil until loaded
	Mounts     []flk.SSHMount  // App, Machine: its directories mounted on the host (flk ssh mounts)
	Hooks      *LocalHooks     // App: its [deploy] local_before / local_after (flk config show); nil until loaded
}

// LocalHooks are an app's [deploy] local_before and local_after: commands
// flk deploy runs on the host it is typed at, so a deploy from lazyflk
// runs them here, as the user lazyflk runs as. "" is none.
type LocalHooks struct{ Before, After string }

// has reports whether the flk in use takes an option (see flk.Help.HasOption).
func (t Target) has(long string, path ...string) bool {
	return t.Help != nil && t.Help.HasOption(path, long)
}

// External reports a volume whose file lives outside flk's state dir
// (created with --path, or imported); flk keeps such files unless told
// otherwise. Same rule as flk's App.external_volume?.
func External(v flk.Volume, stateDir string) bool {
	return v.External || (stateDir != "" && !strings.HasPrefix(v.Path, strings.TrimRight(stateDir, "/")+"/"))
}

// Confirm is how much the admin must do before an action runs.
type Confirm int

const (
	NoConfirm Confirm = iota
	Ask               // y runs it
	Type              // type a name (destroying data)
)

// Field is one input of an action's form.
type Field struct {
	Name     string // key in the values map
	Label    string
	Help     string
	Default  string
	Choices  []string // pick one; the first is the default
	Secret   bool     // never shown, sent on stdin
	Required bool
	Number   bool // a whole number
}

// Command is what an action runs. Stdin carries secret values, so they
// never appear in Args, on screen or in the command log.
type Command struct {
	Args  []string
	Stdin string
	Warn  string // shown when confirming: what this will do
	// TypeName, if set, must be typed to confirm (overrides the action's).
	TypeName string
	// Interactive commands get the terminal (console attach).
	Interactive bool
	// Program is what runs: "" for flk, else another tool on the host
	// (podman, sh for an app's own actions).
	Program string
	// Read: it only looks (flk check), so it runs on any app under
	// --test-apps.
	Read bool
	// Exits says what a non-zero exit status means when it isn't the
	// command breaking (flk check exits 2 when a check fails).
	Exits map[int]string
	// Shape names JSON output the UI draws itself once the command is
	// over ("stop-check": flk stop-all --check --json); "" for text.
	Shape string
}

// Line is the command as the admin would type it.
func (c Command) Line() string {
	if c.Program != "" {
		return flk.CommandLineFor(c.Program, c.Args...)
	}
	return flk.CommandLine(c.Args...)
}

// View names an action the UI handles itself instead of running flk.
type View string

const (
	ViewLogs   View = "logs"
	ViewRecord View = "record" // the machine's Record tab
	ViewHealth View = "health" // the host's Health tab
	ViewCopy   View = "copy"   // copy Copy to the clipboard
	ViewAttach View = "attach" // the console, in the real terminal
	ViewSend   View = "send"   // type one line into the console
	ViewFiles  View = "files"  // browse the volume's files (flk files)
	ViewEdit   View = "edit"   // open File in the admin's editor
)

type Action struct {
	Key      string // menu shortcut
	Label    string
	Help     string // one line: what it does
	Disabled string // why it can't run now ("" when it can)
	Fields   []Field
	Confirm  Confirm
	TypeName string // what to type for Confirm == Type
	Long     bool   // takes a while; the UI keeps its output in view
	View     View
	Copy     string   // for ViewCopy
	File     string   // for ViewEdit
	Seed     string   // for ViewEdit: written to File first when it doesn't exist yet
	Notes    []string // flk's notes on the command, shown in its form
	Logs     *Command // for ViewLogs from a provider: the command to follow
	Read     bool     // it only looks: offered on any app under --test-apps
	// Looks: its form can only look (a dry run, the default) or change
	// something. It stays on the menu under --test-apps and --read-only,
	// where the command that only looks (Command.Read) runs and the other
	// is refused.
	Looks bool
	check func(vals map[string]string) string
	build func(vals map[string]string) Command
}

// Command builds the command from the form's values (defaults filled in).
func (a Action) Command(vals map[string]string) Command {
	if a.build == nil {
		return Command{}
	}
	full := map[string]string{}
	for _, f := range a.Fields {
		full[f.Name] = f.Default
		if len(f.Choices) > 0 && f.Default == "" {
			full[f.Name] = f.Choices[0]
		}
	}
	for k, v := range vals {
		full[k] = v
	}
	c := a.build(full)
	c.Read = c.Read || a.Read
	return c
}

// Check reports what's wrong with the form's values, or "".
func (a Action) Check(vals map[string]string) string {
	if a.check != nil {
		if why := a.check(vals); why != "" {
			return why
		}
	}
	for _, f := range a.Fields {
		v := strings.TrimSpace(vals[f.Name])
		if v == "" {
			v = f.Default
		}
		if f.Required && v == "" {
			return f.Label + " is required"
		}
		if f.Number && v != "" {
			if n, err := strconv.Atoi(v); err != nil || n < 0 {
				return f.Label + " must be a whole number"
			}
		}
	}
	return ""
}

func fixed(args ...string) func(map[string]string) Command {
	return func(map[string]string) Command { return Command{Args: args} }
}

func app(a flk.App, rest ...string) []string { return append([]string{"-a", a.Name}, rest...) }

func machineRef(m flk.Machine) string { return m.ID }

func machineName(m flk.Machine) string {
	if m.Name != "" {
		return m.ID + " [" + m.Name + "]"
	}
	return m.ID
}

// For lists the actions for a target, available ones and greyed-out ones.
func For(t Target) []Action {
	switch t.Kind {
	case Machine:
		return append(append(machineActions(t), extendRoot(t)...), checkNow(t)...)
	case App:
		return append(append(appActions(t), unmount(t)...), checkNow(t)...)
	case Volume:
		return volumeActions(t)
	case Ports:
		return []Action{portsSync()}
	case Host:
		return append(hostActions(t), checkNow(t)...)
	}
	return nil
}

// buildLogs are the builds whose log flk still has, for the build log
// form: "newest build" first, then each release, newest first, with what
// flk releases log takes for it (vN, or a failed build's file name).
func buildLogs(rels []flk.Release) (choices []string, ref map[string]string) {
	choices, ref = []string{"newest build"}, map[string]string{}
	sorted := append([]flk.Release(nil), rels...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Version > sorted[j].Version })
	for _, r := range sorted {
		if r.BuildLog == "" {
			continue
		}
		label, arg := fmt.Sprintf("v%d", r.Version), fmt.Sprintf("v%d", r.Version)
		if r.Failed() {
			label, arg = label+" (failed)", filepath.Base(r.BuildLog)
		}
		if _, dup := ref[label]; dup {
			continue
		}
		choices, ref[label] = append(choices, label), arg
	}
	return choices, ref
}

// extendRoot grows a machine's root disk (flk machine extend, flk 0.4.0):
// for a / that filled up after the boot. It lasts until the next deploy.
func extendRoot(t Target) []Action {
	if t.Help == nil || !t.Help.Has(flk.FeatExtend) {
		return nil
	}
	a, m := t.App, t.Machine
	now := 0
	if m.RootDiskMB != nil {
		now = (*m.RootDiskMB + 1023) / 1024
	}
	act := Action{Key: "g", Label: "extend root disk", Help: "grow its / (grow only): for a root disk that filled up; lasts until the next deploy (flk machine extend)",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "size", Label: "new size GB", Default: strconv.Itoa(now + 1), Required: true, Number: true,
			Help: "sparse: the new room takes host disk only as it's used"}},
		check: func(v map[string]string) string {
			if n, err := strconv.Atoi(strings.TrimSpace(v["size"])); err == nil && m.RootDiskMB != nil && n*1024 <= *m.RootDiskMB {
				return fmt.Sprintf("it is %dMB now: grow only", *m.RootDiskMB)
			}
			return ""
		},
		build: func(v map[string]string) Command {
			size := strings.TrimSpace(v["size"])
			args := app(a, "machine", "extend", machineRef(m), "--size", size)
			warn := fmt.Sprintf("Grows the root disk of %s to %sGB. Files on / are kept.", machineName(m), size)
			if m.RootDiskMB != nil {
				warn = fmt.Sprintf("Grows the root disk of %s from %dMB to %sGB. Files on / are kept.", machineName(m), *m.RootDiskMB, size)
			}
			if m.Started() {
				args = append(args, "--restart")
				warn += " It is running: flk stops it for this and starts it again (--restart)."
			}
			return Command{Args: args, Warn: warn + " The next deploy or rollback starts from the release's image again: for room on every deploy, raise [flk] rootfs_extra_mb in flk.toml."}
		}}
	if m.ShouldRun() {
		act.Disabled = "it should be running but isn't: start it first, or stop it"
	}
	return []Action{act}
}

// unmount takes away a directory of the app's machines that flk ssh
// mount put on the host (flk 0.5.0). Offered while there is one; making
// a mount stays on the command line (it needs a path and a directory).
func unmount(t Target) []Action {
	if len(t.Mounts) == 0 {
		return nil
	}
	a := t.App
	var dirs []string
	for _, mt := range t.Mounts {
		dirs = append(dirs, mt.Dir)
	}
	if len(dirs) > 1 {
		dirs = append(dirs, "all of them")
	}
	return []Action{{Key: "M", Label: "unmount", Help: "take a mounted directory of its machine off the host (flk ssh unmount); the directory stays, empty",
		Confirm: Ask,
		Fields: []Field{{Name: "dir", Label: "mounted at", Choices: dirs},
			{Name: "force", Label: "if busy", Choices: []string{"refuse", "detach anyway"}, Help: "detach anyway: also when something has files open there (--force)"}},
		build: func(v map[string]string) Command {
			args := app(a, "ssh", "unmount")
			what := v["dir"]
			if what == "all of them" {
				args, what = append(args, "--all"), "every mount of "+a.Name
			} else {
				args = append(args, what)
			}
			if v["force"] == "detach anyway" {
				args = append(args, "--force")
			}
			return Command{Args: args, Warn: "Unmounts " + what + ". Nothing in the machine changes; whatever has files open there loses them."}
		}}}
}

var waitTimeRE = regexp.MustCompile(`^[0-9]+[smh]$`)

// ShapeStopCheck is the JSON of flk stop-all --check --json.
const ShapeStopCheck = "stop-check"

// StopCheckExits is what flk stop-all --check's exit status 2 means: it
// asked, and an app objects.
var StopCheckExits = map[int]string{2: "an app objects to a stop"}

// CheckExits is what flk check's exit status 2 means: it ran, and a check
// fails. Not the command breaking.
var CheckExits = map[int]string{2: "a check is failing"}

// checkNow runs the [checks] now (flk check, flk 0.6.0) and shows flk's
// table: a machine's, an app's, or the host's own (flk 0.7.0). It only
// looks, and keeps what it finds for flk status. Not offered until flk's
// command table is in; a flk without it says which flk has it.
func checkNow(t Target) []Action {
	if t.Help == nil {
		return nil
	}
	act := Action{Key: "C", Label: "check now", Read: true, Long: true}
	feat := flk.FeatCheck
	var args []string
	switch t.Kind {
	case Machine:
		act.Help = "run its [checks] now and show what they find (flk check); the next one flk runs itself is at each check's interval"
		args = app(t.App, "check", "-i", machineRef(t.Machine))
		switch {
		case !t.Machine.Started():
			act.Disabled = "not running"
		case t.Machine.Checks != nil && len(t.Machine.Checks) == 0:
			act.Disabled = "no [checks] in its flk.toml"
		}
	case App:
		act.Help = "run the [checks] of its running machines now and show what they find (flk check)"
		args = app(t.App, "check")
		running, checks := 0, 0
		for _, m := range t.App.Machines {
			if m.Started() {
				running++
				checks += len(m.Checks)
			}
		}
		switch {
		case running == 0:
			act.Disabled = "nothing running"
		case checks == 0 && t.App.Machines[0].Checks != nil:
			act.Disabled = "no [checks] in its flk.toml"
		}
	case Host:
		feat = flk.FeatHostCheck
		act.Help = "run the host's own checks now (what Health shows; flk check --host): flk's timer does every 5 minutes"
		args = []string{"check", "--host"}
	default:
		return nil
	}
	if why := t.Help.Needs(feat); why != "" {
		act.Disabled = why
	}
	act.build = func(map[string]string) Command { return Command{Args: args, Exits: CheckExits} }
	return []Action{act}
}

func machineActions(t Target) []Action {
	a, m := t.App, t.Machine
	id := machineRef(m)
	start := Action{Key: "s", Label: "start", Help: "boot it",
		build: fixed(app(a, "machine", "start", id)...)}
	if m.Suspended() { // flk 0.11.0: start goes on from the snapshot
		start = resumeAction(t)
	}
	stop := Action{Key: "S", Label: "stop", Help: "stop gracefully; it stays stopped, also after reboots",
		Confirm: Ask, build: func(map[string]string) Command {
			warn := fmt.Sprintf("%s stops (SIGTERM to the app, killed after its kill_timeout).", machineName(m))
			if m.Suspended() {
				warn = fmt.Sprintf("%s is suspended: flk goes on from its snapshot first, then stops it gracefully (SIGTERM to the app, killed after its kill_timeout). The snapshot is used up.", machineName(m))
			}
			return Command{Args: app(a, "machine", "stop", id), Warn: warn}
		}}
	// flk 0.11.0: its memory to disk and its process gone; start goes on
	// from there in under a second
	suspend := Action{Key: "z", Label: "suspend", Help: "write its memory to disk and end its process: no RAM or CPU used, and start goes on where it was, in under a second (flk machine suspend)",
		Confirm: Ask, Long: true, build: func(map[string]string) Command {
			return Command{Args: app(a, "machine", "suspend", id),
				Warn: fmt.Sprintf("%s is paused and its memory (up to %dMB) written to disk; its process ends, so it is unreachable until started. It stays suspended, also after reboots. Not a backup: the snapshot only works with the disks it was taken with.", machineName(m), m.MemoryMB)}
		}}
	switch {
	case t.Help == nil:
		suspend.Disabled = "flk's command table isn't in yet"
	case t.Help.Needs(flk.FeatSuspend) != "":
		suspend.Disabled = t.Help.Needs(flk.FeatSuspend)
	case m.Suspended():
		suspend.Disabled = "already suspended"
	case !m.Started():
		suspend.Disabled = "not running"
	case m.HugePages != "":
		suspend.Disabled = "not for machines with huge_pages"
	}
	restart := Action{Key: "r", Label: "restart", Help: "stop, then boot",
		Confirm: Ask, build: func(map[string]string) Command {
			return Command{Args: app(a, "machine", "restart", id),
				Warn: fmt.Sprintf("%s stops and boots again.", machineName(m))}
		}}
	switch {
	case m.Started():
		start.Disabled = "already running"
	case m.ShouldRun():
		stop.Help = "it isn't running, but should be: this records it as stopped, so resume leaves it alone"
		restart.Disabled = "not running: start it"
	case m.Suspended():
		stop.Help = "go on from its snapshot, then stop it gracefully; it stays stopped"
		restart.Disabled = "suspended: start it"
	default:
		stop.Disabled = "already stopped"
		restart.Disabled = "not running: start it"
	}
	console := Action{Key: "c", Label: "console", Help: "attach to its serial console (detach: Ctrl-b d)", View: ViewAttach}
	send := Action{Key: ">", Label: "send a line", Help: "type one line into the app's stdin and watch the log answer (console --send)", View: ViewSend}
	shell := Action{Key: "h", Label: "shell", Help: "a shell inside it (bash, else sh), through flk's agent (flk ssh console)",
		Fields: []Field{{Name: "user", Label: "as user", Help: "a name, UID or UID:GID; empty: root (! on the main view opens one as root)"}},
		build: func(v map[string]string) Command {
			args := app(a, "ssh", "console", id)
			if u := strings.TrimSpace(v["user"]); u != "" {
				args = append(args, "--user", u)
			}
			return Command{Args: args, Interactive: true}
		}}
	run := Action{Key: "e", Label: "run a command", Help: "run one command inside it and show its output (flk exec)",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "cmd", Label: "command", Required: true, Help: "a shell line, run with sh -c inside the machine"},
			{Name: "how", Label: "run it", Choices: []string{"with sh -c", "as is"},
				Help: "as is: split into words and run directly, for images without a shell (scratch, distroless)"},
			{Name: "user", Label: "as user", Help: "empty: root"}},
		build: func(v map[string]string) Command {
			args := app(a, "exec", "-i", id)
			if u := strings.TrimSpace(v["user"]); u != "" {
				args = append(args, "--user", u)
			}
			line := strings.TrimSpace(v["cmd"])
			cmd := []string{"sh", "-c", line}
			if v["how"] == "as is" {
				cmd = strings.Fields(line)
			}
			return Command{Args: append(append(args, "--"), cmd...),
				Warn: fmt.Sprintf("Runs it inside %s (as %s), through flk's agent. Its output shows here; flk exits with its status.", machineName(m), or(strings.TrimSpace(v["user"]), "root"))}
		}}
	if !m.Started() {
		console.Disabled, send.Disabled, shell.Disabled, run.Disabled = "not running", "not running", "not running", "not running"
	}
	acts := []Action{start, stop, restart}
	if t.Help == nil || t.Help.Has(flk.FeatSuspend) || m.Suspended() {
		acts = append(acts, suspend)
	}
	return append(acts, run, shell,
		Action{Key: "l", Label: "logs", Help: "follow its console output", View: ViewLogs},
		console, send,
		Action{Key: "R", Label: "record", Help: "flk machine status: its record and state", View: ViewRecord},
	)
}

// resumeAction is start for a suspended machine (flk 0.11.0): it goes on
// from its snapshot, or, cold, drops the snapshot and boots. A snapshot
// that can't be loaded any more leaves only the cold start.
func resumeAction(t Target) Action {
	a, m := t.App, t.Machine
	id := machineRef(m)
	const warm, cold = "from its snapshot", "cold: drop the snapshot and boot"
	lost := m.Snapshot != nil && !m.Snapshot.Fits
	act := Action{Key: "s", Label: "start", Help: "go on from its snapshot, where it was paused, in under a second",
		Confirm: Ask, build: func(v map[string]string) Command {
			if v["how"] == cold || (lost && t.has("--cold", "machine", "start")) {
				return Command{Args: app(a, "machine", "start", id, "--cold"),
					Warn: fmt.Sprintf("Drops the snapshot of %s and boots it: what was only in its memory is lost (what the app hadn't written to disk).", machineName(m))}
			}
			return Command{Args: app(a, "machine", "start", id),
				Warn: fmt.Sprintf("%s goes on from its snapshot, where it was paused, with its clock set. No boot; the snapshot is used up by it.", machineName(m))}
		}}
	switch {
	case lost:
		act.Help = "its snapshot can't be loaded (" + or(m.Snapshot.Why, "flk doesn't say why") + "): boot it cold, without what was in memory"
	case t.has("--cold", "machine", "start"):
		act.Fields = []Field{{Name: "how", Label: "start", Choices: []string{warm, cold},
			Help: "cold: what was only in memory is lost; for a snapshot you don't want back"}}
	}
	return act
}

func appActions(t Target) []Action {
	a := t.App
	running, should := 0, 0
	for _, m := range a.Machines {
		if m.Started() {
			running++
		}
		if m.ShouldRun() {
			should++
		}
	}
	deploy := Action{Key: "d", Label: "deploy", Help: "build the image and roll machines to a new release",
		Long: true, Confirm: Ask,
		Fields: []Field{{Name: "image", Label: "image", Help: "deploy this image instead of building (empty: build from the app's Dockerfile)"},
			checksField()},
		build: func(v map[string]string) Command {
			args := app(a, "deploy")
			if img := strings.TrimSpace(v["image"]); img != "" {
				args = append(args, "--image", img)
			}
			warn := "Builds from " + a.ConfigPath + ", then replaces each machine with one on the new release."
			if running > 0 {
				warn += fmt.Sprintf(" Restarts %s.", plural(running, "running machine"))
			}
			if n := suspended(a); n > 0 {
				warn += fmt.Sprintf(" %s: flk goes on from the snapshot first and stops it gracefully, then replaces it.", plural(n, "suspended machine"))
			}
			if v["backup"] == "skip it" {
				args = append(args, "--no-backup")
				warn += " No before-deploy backup of its volumes (--no-backup): roll back can't take the data back to before this deploy."
			}
			if v["before_roll"] == "skip it" {
				args = append(args, "--no-before-roll")
				warn += " The app's [deploy] before_roll command isn't run (--no-before-roll)."
			}
			h := t.Hooks
			switch {
			case v["local_hooks"] == "skip them":
				args = append(args, "--no-local-hooks")
				if h == nil || h.Before != "" || h.After != "" {
					warn += " The app's [deploy] local_before and local_after commands aren't run (--no-local-hooks)."
				}
			case h == nil && t.has("--no-local-hooks", "deploy"):
				warn += " If its flk.toml has [deploy] local_before or local_after, those commands run on this host (its Config tab shows them)."
			case h != nil && (h.Before != "" || h.After != ""):
				warn += " Runs on this host, as you:"
				if h.Before != "" {
					warn += " local_before: " + h.Before + " (first; if it fails, nothing is deployed)."
				}
				if h.After != "" {
					warn += " local_after: " + h.After + " (once the deploy is over, however it ended)."
				}
			}
			return withChecks(Command{Args: args, Warn: warn}, v)
		}}
	if t.has("--no-backup", "deploy") { // flk R1
		deploy.Fields = append(deploy.Fields, Field{Name: "backup", Label: "backup first", Choices: []string{"as configured", "skip it"},
			Help: "with [flk.backup] before_deploy, volumes are backed up first and a failed backup stops the deploy; skip it: deploy without (--no-backup)"})
	}
	if t.has("--no-before-roll", "deploy") { // flk after 0.8.0
		deploy.Fields = append(deploy.Fields, Field{Name: "before_roll", Label: "before_roll", Choices: []string{"as configured", "skip it"},
			Help: "with [deploy] before_roll, that command runs once the image is built and can stop the deploy before a machine is touched; skip it: --no-before-roll"})
	}
	if t.has("--no-local-hooks", "deploy") && (t.Hooks == nil || t.Hooks.Before != "" || t.Hooks.After != "") { // flk 14d3109
		deploy.Fields = append(deploy.Fields, Field{Name: "local_hooks", Label: "local hooks", Choices: []string{"as configured", "skip them"},
			Help: "[deploy] local_before and local_after run on this host, around the whole deploy; skip them: --no-local-hooks"})
	}
	// flk c4afa65: a build's whole output, failed or not (what to read
	// after a failed deploy). It opens in the log viewer: the newest
	// build's, or one picked from the releases whose log flk still has.
	buildLog := Action{Key: "B", Label: "build log", Help: "a build's output, failed or not: the newest, or a release's (flk releases log)",
		View: ViewLogs, Logs: &Command{Args: app(a, "releases", "log")}}
	if which, refs := buildLogs(t.Releases); len(which) > 1 {
		buildLog.Fields = []Field{{Name: "which", Label: "build", Choices: which, Help: "newest first; flk keeps the logs of the kept releases and the last few failures"}}
		buildLog.build = func(v map[string]string) Command {
			args := app(a, "releases", "log")
			if ref := refs[v["which"]]; ref != "" {
				args = append(args, ref)
			}
			return Command{Args: args, Read: true}
		}
	}
	// flk 2ca82f0: what a deploy would build and how it would boot, with
	// flk's warnings, and no release or machine touched.
	checkBuild := Action{Key: "K", Label: "check build", Help: "build the image and say how it would boot, and what flk warns about; no release, no machine touched (flk build)",
		Confirm: Ask, Long: true,
		build: func(map[string]string) Command {
			return Command{Args: app(a, "build"),
				Warn: "Builds from " + a.ConfigPath + " like a deploy would (as long, and as much disk), then reports. Nothing is deployed and no machine restarts; flk images prune removes the build."}
		}}
	edit := Action{Key: "E", Label: "edit flk.toml", Help: "open it in your editor; then Config shows how flk reads it, and d deploys it",
		View: ViewEdit, File: a.ConfigPath}
	editActions := Action{Key: "A", Label: "edit app actions", Help: "this menu's own commands for the app: .lazyflk.toml next to flk.toml (new when you save it)",
		View: ViewEdit}
	if a.ConfigPath == "" {
		deploy.Disabled = "flk doesn't know where its flk.toml is: run flk deploy once in its directory"
		edit.Disabled, editActions.Disabled, checkBuild.Disabled = deploy.Disabled, deploy.Disabled, deploy.Disabled
	} else {
		editActions.File = filepath.Join(filepath.Dir(a.ConfigPath), ".lazyflk.toml")
	}
	scale := ""
	if a.Scale != nil {
		scale = strconv.Itoa(*a.Scale)
	} else {
		scale = strconv.Itoa(len(a.Machines))
	}
	resume := Action{Key: "u", Label: "resume", Help: "start its machines that should be running",
		build: fixed(app(a, "resume")...)}
	if should == 0 {
		resume.Disabled = "nothing to resume"
	}
	stopAll := Action{Key: "p", Label: "stop all", Help: "stop its running machines for now: they stay meant to run, and resume (u) brings them back",
		Confirm: Ask, Long: true, build: func(map[string]string) Command {
			return Command{Args: app(a, "stop-all"),
				Warn: fmt.Sprintf("Stops %s of %s. They stay meant to run: resume (u) starts them again.", plural(running, "machine"), a.Name)}
		}}
	if running == 0 {
		stopAll.Disabled = "nothing running"
	}
	unset := Action{Key: "U", Label: "unset secret", Help: "remove a secret",
		Confirm: Ask,
		Fields: []Field{{Name: "name", Label: "name", Choices: a.Secrets},
			stageField(running, suspendedCount(a))},
		build: func(v map[string]string) Command {
			args := app(a, "secrets", "unset", v["name"])
			return secretCommand(args, v, running, suspendedCount(a), "")
		}}
	if len(a.Secrets) == 0 {
		unset.Disabled = "no secrets"
	}
	destroy := Action{Key: "D", Label: "destroy app", Help: "delete the app, its machines, releases and volumes",
		Confirm: Type, TypeName: a.Name,
		Fields: []Field{{Name: "backups", Label: "its backups", Choices: []string{"keep", "delete"},
			Help: "keep: they stay in the backup dir, so a volume can be restored later (flk apps prune --backups deletes them)"}},
		build: func(v map[string]string) Command {
			warn := fmt.Sprintf("Deletes %s: %s, %s and its releases.", a.Name,
				plural(len(a.Machines), "machine"), plural(len(a.Volumes), "volume"))
			if n := suspended(a); n > 0 {
				warn += fmt.Sprintf(" %s: resumed from the snapshot and stopped gracefully first.", plural(n, "suspended machine"))
			}
			for _, v := range a.Volumes {
				if External(v, t.StateDir) {
					warn += " External volume files are kept."
					break
				}
			}
			args := []string{"apps", "destroy", a.Name, "--yes"}
			if v["backups"] == "delete" {
				args = append(args, "--with-backups")
				warn += " Its backups are deleted too."
			} else {
				warn += " Its backups are kept."
			}
			return Command{Args: args, Warn: warn + " This can't be undone."}
		}}
	acts := []Action{deploy, rollback(a, t.Releases, t.Backups, running)}
	if t.Help != nil && t.Help.HasCommand("releases", "log") {
		acts = append(acts, buildLog)
	}
	if t.Help != nil && t.Help.HasCommand("build") {
		acts = append(acts, checkBuild)
	}
	if t.Help != nil && t.Help.HasCommand("start") { // flk a6c6975: every machine of the app at once
		acts = append(acts, appLifecycle(a, running)...)
	}
	acts = append(acts,
		Action{Key: "c", Label: "scale", Help: "set the number of machines",
			Confirm: Ask, Long: true,
			Fields: []Field{{Name: "count", Label: "machines", Default: scale, Required: true, Number: true}},
			build: func(v map[string]string) Command {
				n, _ := strconv.Atoi(strings.TrimSpace(v["count"]))
				warn := fmt.Sprintf("%s goes from %d to %s.", a.Name, len(a.Machines), plural(n, "machine"))
				if n < len(a.Machines) {
					warn += " Extra machines are destroyed; their volumes are kept, unattached."
				}
				return Command{Args: app(a, "scale", "count", strconv.Itoa(n)), Warn: warn}
			}},
		resume, stopAll,
		Action{Key: "e", Label: "set secret", Help: "set a secret; the value goes to flk on stdin, never on the command line",
			Confirm: Ask,
			Fields: []Field{
				{Name: "name", Label: "name", Required: true, Help: "an env var name, e.g. API_KEY"},
				{Name: "value", Label: "value", Secret: true, Help: "never shown or logged"},
				stageField(running, suspendedCount(a))},
			build: func(v map[string]string) Command {
				args := app(a, "secrets", "set", strings.TrimSpace(v["name"])+"=-")
				return secretCommand(args, v, running, suspendedCount(a), v["value"]+"\n")
			}},
		unset,
		volumeCreate(t, ""), volumeImport(a), backup(t, nil),
	)
	if t.Help != nil && t.Help.Has(flk.FeatRestoreFromApp) { // an app without volumes can take one too
		acts = append(acts, restoreFromApp(a, ""))
	}
	acts = append(acts,
		Action{Key: "l", Label: "logs", Help: "follow all its machines' console output", View: ViewLogs},
		edit, editActions,
		destroy,
	)
	return acts
}

// appLifecycle is start, stop and restart for all of an app's machines
// (flk start|stop|restart), like the machine menu's for one.
func appLifecycle(a flk.App, running int) []Action {
	stopped := len(a.Machines) - running
	start := Action{Key: "s", Label: "start", Help: "boot every stopped machine",
		Long: true, build: fixed(app(a, "start")...)}
	stop := Action{Key: "S", Label: "stop", Help: "stop every machine gracefully; they stay stopped, also after reboots",
		Confirm: Ask, Long: true, build: func(map[string]string) Command {
			return Command{Args: app(a, "stop"),
				Warn: fmt.Sprintf("Stops %s of %s. They stay stopped until started (s), also after a reboot.", plural(running, "running machine"), a.Name)}
		}}
	restart := Action{Key: "R", Label: "restart", Help: "stop and boot every machine, one at a time",
		Confirm: Ask, Long: true, build: func(map[string]string) Command {
			return Command{Args: app(a, "restart"),
				Warn: fmt.Sprintf("Restarts %s of %s, one at a time.", plural(len(a.Machines), "machine"), a.Name)}
		}}
	switch {
	case len(a.Machines) == 0:
		start.Disabled, stop.Disabled, restart.Disabled = "no machines: deploy first", "no machines", "no machines"
	case stopped == 0:
		start.Disabled = "all running"
	case running == 0:
		stop.Disabled = "nothing running"
	}
	return []Action{start, stop, restart}
}

// checksField is --no-rollback: what happens to a machine that fails its
// health checks.
func checksField() Field {
	return Field{Name: "checks", Label: "failing checks", Choices: []string{"roll back", "leave it"},
		Help: "a machine that fails its health checks goes back to its old release; leave it: stays on the new one, to debug (--no-rollback)"}
}

func withChecks(c Command, v map[string]string) Command {
	if v["checks"] == "leave it" {
		c.Args = append(c.Args, "--no-rollback")
		c.Warn += " A machine that fails its health checks stays on the new release (--no-rollback)."
	}
	return c
}

// attachedVolumes are the app's volumes in use by its machines.
func attachedVolumes(a flk.App) []flk.Volume {
	var out []flk.Volume
	for _, v := range a.Volumes {
		if v.AttachedMachine != "" {
			out = append(out, v)
		}
	}
	return out
}

// missingPreDeploy names the attached volumes with no before-deploy backup
// taken while their machine left release n (flk's volumes_of_release!).
func missingPreDeploy(attached []flk.Volume, backups []flk.Backup, n int) []string {
	var missing []string
	for _, v := range attached {
		found := false
		for _, b := range backups {
			if b.Reason == "before_deploy" && b.Release == n && b.VolumeID == v.ID {
				found = true
			}
		}
		if !found {
			missing = append(missing, v.Name)
		}
	}
	return missing
}

// rollback makes a new release from an older one's image and config, and
// rolls it out like a deploy (flk releases rollback).
func rollback(a flk.App, rels []flk.Release, backups []flk.Backup, running int) Action {
	cur := 0
	if a.Release != nil {
		cur = a.Release.Version
	}
	// a machine left on a failed release (deploy --no-rollback) goes back
	// to the current release, so it's offered first (flk 3fd7177)
	stranded := false
	for _, m := range a.Machines {
		for _, r := range rels {
			if r.Version == m.Release && r.Version > cur && r.Failed() {
				stranded = true
			}
		}
	}
	// releases it can go to, newest first: kept image, not failed, not current
	var to []string
	for i := len(rels) - 1; i >= 0; i-- {
		if r := rels[i]; r.Image && !r.Failed() && (r.Version != cur || stranded) {
			to = append(to, fmt.Sprintf("v%d", r.Version))
		}
	}
	fields := []Field{{Name: "to", Label: "to", Choices: to,
		Help: "a release whose image is kept ([flk] keep_releases)"}}
	attached := attachedVolumes(a)
	if len(attached) > 0 {
		fields = append(fields, Field{Name: "volumes", Label: "volumes", Choices: []string{"as they are", "back to then"},
			Help: "back to then: restore the backups a deploy took when the machines left that release ([flk.backup] before_deploy); today's data is backed up first (--with-volumes)"})
	}
	act := Action{Key: "r", Label: "roll back", Help: "back to an older release's image and config, rolled out like a deploy",
		Confirm: Ask, Long: true,
		Fields: append(fields, checksField()),
		check: func(v map[string]string) string {
			if v["volumes"] != "back to then" {
				return ""
			}
			if backups == nil {
				return "the backups are still loading"
			}
			r := strings.TrimSpace(v["to"])
			n, err := strconv.Atoi(strings.TrimPrefix(r, "v"))
			if err != nil {
				return "pick a release to roll the volumes back with"
			}
			if missing := missingPreDeploy(attached, backups, n); len(missing) > 0 {
				return fmt.Sprintf("no before-deploy backup from %s of %s (needs [flk.backup] before_deploy = true when it was deployed over; keep prunes them)", r, strings.Join(missing, ", "))
			}
			return ""
		},
		build: func(v map[string]string) Command {
			args := app(a, "releases", "rollback")
			what := "the release before the current one"
			if r := strings.TrimSpace(v["to"]); r != "" {
				args, what = append(args, r), r
			}
			warn := fmt.Sprintf("Makes a new release with %s's image and machine config, then replaces each machine like a deploy.", what)
			if running > 0 {
				warn += fmt.Sprintf(" Restarts %s.", plural(running, "running machine"))
			}
			if v["volumes"] == "back to then" {
				args = append(args, "--with-volumes")
				warn += fmt.Sprintf(" Volumes go back to their data from when the machines left %s: today's data is backed up first, then replaced.", what)
			} else {
				warn += " Volumes stay as they are: data written since isn't rolled back."
			}
			return withChecks(Command{Args: args, Warn: warn}, v)
		}}
	switch {
	case cur == 0:
		act.Disabled = "no release yet"
	case rels != nil && len(to) == 0:
		act.Disabled = "no kept release to go back to (keep more with [flk] keep_releases)"
	case rels == nil:
		act.Fields[0].Help = "loading the releases… (empty: the one before the current)"
	}
	return act
}

// suspendedCount is the app's machines that are suspended: a snapshot
// to go on from, no process.
func suspendedCount(a flk.App) int {
	n := 0
	for _, m := range a.Machines {
		if m.Suspended() {
			n++
		}
	}
	return n
}

func stageField(running, suspended int) Field {
	f := Field{Name: "stage", Label: "apply", Choices: []string{"now", "later"},
		Help: "now restarts running machines; later stages it for the next start or deploy (--stage)"}
	switch {
	case suspended > 0:
		f.Help = "now restarts running machines, and wakes suspended ones to restart them too (their snapshots are used up); later stages it for the next start or deploy (--stage)"
	case running == 0:
		f.Help = "no machine is running, so it applies on the next start either way"
	}
	return f
}

// secretCommand words what a changed secret does. flk restarts the
// running machines, and a suspended one too: it goes on from its
// snapshot only to be stopped gracefully, then boots with the new value.
func secretCommand(args []string, v map[string]string, running, suspended int, stdin string) Command {
	c := Command{Args: args, Stdin: stdin}
	var parts []string
	if running > 0 {
		parts = append(parts, fmt.Sprintf("Restarts %s to pick it up.", plural(running, "running machine")))
	}
	if suspended > 0 {
		parts = append(parts, fmt.Sprintf("Wakes %s from the snapshot, stops and boots again: what was in memory is gone, as after a restart.",
			plural(suspended, "suspended machine")))
	}
	switch {
	case v["stage"] == "later" && suspended > 0:
		c.Args = append(c.Args, "--stage")
		c.Warn = "Staged: running machines keep the old value until they restart or the app deploys; suspended ones stay suspended, and go on with the old value when they resume."
	case v["stage"] == "later":
		c.Args = append(c.Args, "--stage")
		c.Warn = "Staged: running machines keep the old value until they restart or the app deploys."
	default:
		c.Warn = strings.Join(parts, " ")
	}
	return c
}

func volumeCreate(t Target, name string) Action {
	a := t.App
	fields := []Field{
		{Name: "name", Label: "name", Default: name, Required: true, Help: "the [[mounts]] source it's for"},
		{Name: "size", Label: "size GB", Default: "1", Required: true, Number: true},
		{Name: "path", Label: "file", Help: "put the image here, e.g. on a bigger disk (empty: flk's state dir)"},
		{Name: "from", Label: "copy from", Help: "fill it with a copy of this directory (empty: start empty)"},
	}
	if t.has("--owner", "volumes", "create") {
		fields = append(fields, Field{Name: "owner", Label: "owner", Help: "UID[:GID] of its root dir (empty: the image's owner of the mount point, at first use)"})
	}
	return Action{Key: "n", Label: "new volume", Help: "create a volume for [[mounts]] source = NAME",
		Long: true, Fields: fields,
		build: func(v map[string]string) Command {
			args := app(a, "volumes", "create", strings.TrimSpace(v["name"]), "--size", strings.TrimSpace(v["size"]))
			if p := strings.TrimSpace(v["path"]); p != "" {
				args = append(args, "--path", p)
			}
			if d := strings.TrimSpace(v["from"]); d != "" {
				args = append(args, "--from-dir", d)
			}
			if o := strings.TrimSpace(v["owner"]); o != "" {
				args = append(args, "--owner", o)
			}
			return Command{Args: args}
		}}
}

func volumeImport(a flk.App) Action {
	return Action{Key: "i", Label: "import volume", Help: "register an existing ext4 image; flk never deletes it",
		Fields: []Field{
			{Name: "name", Label: "name", Required: true, Help: "the [[mounts]] source it's for"},
			{Name: "path", Label: "image file", Required: true, Help: "an existing ext4 image"},
		},
		build: func(v map[string]string) Command {
			return Command{Args: app(a, "volumes", "import", strings.TrimSpace(v["name"]), "--path", strings.TrimSpace(v["path"]))}
		}}
}

// backup copies one volume, or all of the app's when v is nil.
func backup(t Target, v *flk.Volume) Action {
	a := t.App
	args := app(a, "volumes", "backup")
	what := "all of " + a.Name + "'s volumes"
	if v != nil {
		args = append(args, v.Name)
		what = v.Name
	}
	v0 := v
	act := Action{Key: "b", Label: "back up", Help: "copy " + what + " to the backup dir, then prune old copies",
		Confirm: Ask, Long: true, build: func(v map[string]string) Command {
			warn := "Copies " + what + ". In stop mode (the default) the machine using a volume stops for the copy and starts again; [flk.backup] mode in flk.toml can make it live or pause." +
				" If the backup dir is short on space, the oldest backups beyond keep go first; if it still won't fit, nothing is copied."
			warn += lastWait(t.Backups, v0)
			args := append([]string(nil), args...)
			for _, k := range []struct{ field, opt, word string }{{"daily", "--keep-daily", "days"}, {"weekly", "--keep-weekly", "weeks"}} {
				if n := strings.TrimSpace(v[k.field]); n != "" {
					args = append(args, k.opt, n)
					warn += fmt.Sprintf(" For this run, the newest good backup of each of the last %s %s that have one is kept (%s).", n, k.word, k.opt)
				}
			}
			return Command{Args: args, Warn: warn}
		}}
	if t.Help != nil && t.Help.Has(flk.FeatKeepDaily) { // flk 0.10.0
		act.Fields = []Field{
			{Name: "daily", Label: "keep by day", Number: true, Help: "beside the newest ones: the newest good backup of each of this many days (empty: as flk.toml or host.toml say)"},
			{Name: "weekly", Label: "keep by week", Number: true, Help: "the same for weeks (empty: as configured)"}}
	}
	if len(a.Volumes) == 0 {
		act.Disabled = "no volumes"
	}
	return act
}

// WaitWord is what a machine did while a backup in mode was taken.
func WaitWord(mode string) string {
	switch mode {
	case "stop":
		return "machine down" // flk's own words for each
	case "pause":
		return "machine paused"
	case "live":
		return "copied live"
	}
	return "machine waited"
}

// Secs is a duration in seconds: tenths below ten, whole above.
func Secs(s float64) string {
	if s < 10 {
		return fmt.Sprintf("%.1fs", s)
	}
	return fmt.Sprintf("%.0fs", s)
}

// lastWait is a sentence for the backup confirm: how long the machine
// waited at the newest backup flk measured (window_seconds, flk 0.12.0),
// of one volume or, with v nil, the longest among each volume's newest.
// "" when flk measured none.
func lastWait(backups []flk.Backup, v *flk.Volume) string {
	var worst *flk.Backup
	seen := map[string]bool{}
	for i, b := range backups { // newest first
		key := or(b.VolumeID, b.Volume)
		if seen[key] || b.Mode == "offline" || (v != nil && b.VolumeID != v.ID && (b.VolumeID != "" || b.Volume != v.Name)) {
			continue
		}
		seen[key] = true
		if b.WindowSeconds != nil && (worst == nil || *b.WindowSeconds > *worst.WindowSeconds) {
			worst = &backups[i]
		}
	}
	if worst == nil {
		return ""
	}
	return fmt.Sprintf(" Last time (%s, mode %s): %s %s of %s.", worst.Volume, or(worst.Mode, "?"), WaitWord(worst.Mode), Secs(*worst.WindowSeconds), Secs(worst.Seconds))
}

// volumeNameRE is flk's rule for volume names.
var volumeNameRE = regexp.MustCompile(`^[a-z0-9_]{1,30}$`)

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// CopyOut copies a file or directory out of a volume (or a backup of it)
// to this host: flk files cp VOL:PATH LOCAL. dest is where it goes by
// default: a directory, so the copy keeps its name.
func CopyOut(a flk.App, vol, path, backup, dest string) Action {
	from := vol + ":" + path
	if backup != "" {
		from += " (backup " + backup + ")"
	}
	return Action{Key: "c", Label: "copy out", Help: "copy " + from + " to this host",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "to", Label: "to", Default: dest, Required: true,
			Help: "a dir that exists (ends in /: the copy keeps its name), or a new name"}},
		build: func(v map[string]string) Command {
			to := strings.TrimSpace(v["to"])
			return Command{Args: flk.FilesArgs(a.Name, "cp", vol, path, backup, to),
				Warn: "Copies " + from + " to " + to + " on this host. Nothing in the volume changes."}
		}}
}

// restoredName is restore --as's default: NAME_restored, within 30.
func restoredName(name string) string {
	return name[:min(len(name), 30-len("_restored"))] + "_restored"
}

// VolumeInUse is why a volume can't be written now ("" when it can):
// flk files writes, restores and moves need its machine stopped.
func VolumeInUse(a flk.App, v flk.Volume) string {
	for _, m := range a.Machines {
		if m.ID == v.AttachedMachine && m.Started() {
			return fmt.Sprintf("machine %s is using it: stop it first", machineName(m))
		}
	}
	return ""
}

// CopyIn copies a file or directory of this host into dir of a volume:
// flk files cp LOCAL VOL:DIR. The machine must be stopped; flk ends
// with an e2fsck of the volume.
func CopyIn(a flk.App, v flk.Volume, dir string) Action {
	into := v.Name + ":" + dir
	return Action{Key: "p", Label: "copy in", Help: "copy a file or directory of this host into " + into + " (flk files cp, machine stopped)",
		Confirm: Ask, Long: true, Disabled: VolumeInUse(a, v),
		Fields: []Field{{Name: "from", Label: "from", Required: true, Help: "a file or directory on this host; it keeps its name"},
			{Name: "owner", Label: "owner", Help: "UID or UID:GID, as numbers; empty: the owner of " + dir}},
		check: func(val map[string]string) string {
			if o := strings.TrimSpace(val["owner"]); o != "" && !ownerRE.MatchString(o) {
				return "owner: UID or UID:GID, as numbers"
			}
			return ""
		},
		build: func(val map[string]string) Command {
			from := localPath(val["from"])
			args := app(a, "files", "cp", from, into)
			owner := "the owner of " + dir
			if o := strings.TrimSpace(val["owner"]); o != "" {
				args = append(args, "--owner", o)
				owner = o
			}
			return Command{Args: args, Warn: "Copies " + from + " into " + into + ", owned by " + owner + ". A file of the same name there is replaced; " +
				"a directory is copied with everything in it. flk then checks the volume (e2fsck). Its machine stays stopped until you start it."}
		}}
}

// localPath is a path typed in a form, with a leading ~/ made the home
// directory: flk gets it as typed, no shell in between.
func localPath(p string) string {
	p = strings.TrimSpace(p)
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return p
}

// MakeDir makes a directory in dir of a volume: flk files mkdir.
func MakeDir(a flk.App, v flk.Volume, dir string) Action {
	return Action{Key: "n", Label: "new directory", Help: "make a directory in " + v.Name + ":" + dir + " (flk files mkdir, machine stopped)",
		Confirm: Ask, Disabled: VolumeInUse(a, v),
		Fields: []Field{{Name: "name", Label: "name", Required: true, Help: "one name, no /"},
			{Name: "owner", Label: "owner", Help: "UID or UID:GID, as numbers; empty: the owner of " + dir}},
		check: func(val map[string]string) string {
			n := strings.TrimSpace(val["name"])
			switch {
			case n == "." || n == ".." || strings.Contains(n, "/"):
				return "name: one name, no /"
			}
			if o := strings.TrimSpace(val["owner"]); o != "" && !ownerRE.MatchString(o) {
				return "owner: UID or UID:GID, as numbers"
			}
			return ""
		},
		build: func(val map[string]string) Command {
			at := v.Name + ":" + path.Join(dir, strings.TrimSpace(val["name"]))
			args := app(a, "files", "mkdir", at)
			if o := strings.TrimSpace(val["owner"]); o != "" {
				args = append(args, "--owner", o)
			}
			return Command{Args: args, Warn: "Makes the directory " + at + ", then checks the volume (e2fsck). Its machine stays stopped until you start it."}
		}}
}

// DeleteFile deletes one entry of a volume's directory: flk files rm,
// with --recursive for a directory. Its name is typed to confirm.
func DeleteFile(a flk.App, v flk.Volume, dir string, e flk.FileEntry) Action {
	at := v.Name + ":" + path.Join(dir, e.Name)
	return Action{Key: "d", Label: "delete", Help: "delete " + at + " (flk files rm, machine stopped)",
		Confirm: Type, TypeName: e.Name, Long: e.Type == "dir", Disabled: VolumeInUse(a, v),
		build: func(map[string]string) Command {
			args := app(a, "files", "rm", at)
			what := "the " + e.Type + " " + at
			if e.Type == "dir" {
				args = append(args, "--recursive")
				what = "the directory " + at + " and everything in it"
			}
			return Command{Args: args, Warn: "Deletes " + what + ". There is no undo but a backup of " + v.Name +
				" (b in the browser reads them). flk then checks the volume (e2fsck). Its machine stays stopped until you start it."}
		}}
}

func volumeActions(t Target) []Action {
	a, v := t.App, t.Volume
	var user *flk.Machine
	for i, m := range a.Machines {
		if m.ID == v.AttachedMachine {
			user = &a.Machines[i]
		}
	}
	inUse := ""
	if user != nil && user.Started() {
		inUse = fmt.Sprintf("machine %s is using it: stop it first", machineName(*user))
	}

	var backups []string
	for _, b := range t.Backups {
		if b.VolumeID == v.ID || (b.VolumeID == "" && b.Volume == v.Name) {
			backups = append(backups, b.File)
		}
	}
	restore := Action{Key: "t", Label: "restore", Help: "replace its data with a backup; the current image is kept aside",
		Confirm: Type, TypeName: v.Name, Long: true,
		Fields: []Field{{Name: "backup", Label: "backup", Choices: backups,
			Help: "newest first (flk volumes backups)"}},
		build: func(val map[string]string) Command {
			args := app(a, "volumes", "restore", v.Name)
			if b := val["backup"]; b != "" {
				args = append(args, b)
			}
			return Command{Args: args, Warn: fmt.Sprintf("Replaces %s's data with the backup. The current image is kept next to it (.before-restore-…) until you delete it.", v.Name)}
		}}
	switch {
	case inUse != "":
		restore.Disabled = inUse
	case t.Backups == nil && t.BackupsErr != "":
		restore.Disabled = t.BackupsErr
	case t.Backups == nil:
		restore.Disabled = "loading its backups…"
	case len(backups) == 0:
		restore.Disabled = "no backups of it yet"
	}
	extend := Action{Key: "g", Label: "extend", Help: "grow it and its filesystem (grow only)",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "size", Label: "new size GB", Default: strconv.Itoa(v.SizeGB + 1), Required: true, Number: true}},
		build: func(val map[string]string) Command {
			size := strings.TrimSpace(val["size"])
			return Command{Args: app(a, "volumes", "extend", v.Name, "--size", size),
				Warn: fmt.Sprintf("Grows %s from %dGB to %sGB (sparse: no space is used until written).", v.Name, v.SizeGB, size)}
		}}
	if inUse != "" {
		extend.Disabled = inUse
	}

	restoreAs := Action{Key: "a", Label: "restore as new", Help: "copy a backup into a new volume, to test it or look inside; nothing stops",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "backup", Label: "backup", Choices: backups, Help: "newest first"},
			{Name: "as", Label: "new volume", Default: restoredName(v.Name), Required: true,
				Help: "its name; if it's a [[mounts]] source, the next machine that needs one may attach it"},
			{Name: "path", Label: "file", Help: "put its image here (empty: flk's state dir)"}},
		check: func(val map[string]string) string {
			n := strings.TrimSpace(val["as"])
			switch {
			case n == v.Name:
				return "pick a new name: restore (t) replaces " + v.Name + " itself"
			case !volumeNameRE.MatchString(n):
				return "volume names: up to 30 lowercase letters, digits, underscores"
			}
			return ""
		},
		build: func(val map[string]string) Command {
			as := strings.TrimSpace(val["as"])
			args := app(a, "volumes", "restore", v.Name)
			if b := val["backup"]; b != "" {
				args = append(args, b)
			}
			args = append(args, "--as", as)
			if p := strings.TrimSpace(val["path"]); p != "" {
				args = append(args, "--path", p)
			}
			return Command{Args: args, Warn: fmt.Sprintf("Copies the backup into a new, unattached volume %s (as big as %s). Nothing stops, and %s isn't touched.", as, v.Name, v.Name)}
		}}
	// an image file from anywhere, not a backup in the backup dir (flk 0.20.0)
	fileHelp := "an ext4 image on this host: a copy at backup_copy_to, a backup made on another host; it is copied, the file stays"
	fromFile := Action{Key: "i", Label: "restore a file", Help: "replace its data with an image file from anywhere (restore --from); the current image is kept aside",
		Confirm: Type, TypeName: v.Name, Long: true, Disabled: inUse,
		Fields: []Field{{Name: "file", Label: "image file", Required: true, Help: fileHelp}},
		build: func(val map[string]string) Command {
			return Command{Args: app(a, "volumes", "restore", v.Name, "--from", strings.TrimSpace(val["file"])),
				Warn: fmt.Sprintf("Replaces %s's data with a copy of that file. flk replays its journal if it needs that, and refuses an image e2fsck can't repair before anything changes. The current image is kept next to it (.before-restore-…) until you delete it.", v.Name)}
		}}
	fromFileAs := Action{Key: "I", Label: "restore a file as new", Help: "copy an image file from anywhere into a new volume, to test it or look inside; nothing stops",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "file", Label: "image file", Required: true, Help: fileHelp},
			{Name: "as", Label: "new volume", Default: restoredName(v.Name), Required: true,
				Help: "its name; if it's a [[mounts]] source, the next machine that needs one may attach it"}},
		check: restoreAs.check,
		build: func(val map[string]string) Command {
			as := strings.TrimSpace(val["as"])
			return Command{Args: app(a, "volumes", "restore", v.Name, "--from", strings.TrimSpace(val["file"]), "--as", as),
				Warn: fmt.Sprintf("Copies that file into a new, unattached volume %s. Nothing stops, and %s isn't touched.", as, v.Name)}
		}}
	verify := Action{Key: "v", Label: "verify", Help: "check backups without changing them: e2fsck -n, then the app's verify hook",
		Long: true,
		Fields: []Field{{Name: "backup", Label: "backup", Choices: append(append([]string{}, backups...), "all"),
			Help: "one backup (newest first), or all of them"}},
		build: func(val map[string]string) Command {
			args := app(a, "volumes", "verify", v.Name)
			switch b := val["backup"]; b {
			case "all":
				args = append(args, "--all")
			case "":
			default:
				args = append(args, "--backup", b)
			}
			return Command{Args: args}
		}}
	cp := Action{Key: "c", Label: "copy", Help: "copy a backup off this disk or host (rsync), then prune old copies there",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "backup", Label: "backup", Choices: backups, Help: "newest first"},
			{Name: "dest", Label: "to", Help: "a dir or HOST:DIR (empty: backup_copy_to in ~/.config/flk/host.toml)"}},
		build: func(val map[string]string) Command {
			args := app(a, "volumes", "copy", v.Name)
			if b := val["backup"]; b != "" {
				args = append(args, "--backup", b)
			}
			dest := strings.TrimSpace(val["dest"])
			if dest != "" {
				args = append(args, "--dest", dest)
			}
			return Command{Args: args, Warn: "Copies the backup to " + or(dest, "backup_copy_to") +
				"/" + a.Name + "/" + v.Name + "/ (skipped if it's there), then deletes the oldest copies there beyond the copy keep count."}
		}}
	for _, x := range []*Action{&restoreAs, &verify, &cp} {
		switch {
		case t.Backups == nil && t.BackupsErr != "":
			x.Disabled = t.BackupsErr
		case t.Backups == nil:
			x.Disabled = "loading its backups…"
		case len(backups) == 0:
			x.Disabled = "no backups of it yet"
		}
	}

	keep := "The old file is deleted (it's in flk's state dir)."
	if External(v, t.StateDir) {
		keep = "The old file at " + v.Path + " is kept for you to delete."
	}
	move := Action{Key: "m", Label: "move", Help: "move its image file to another directory or disk (machine stopped)",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "dir", Label: "to dir", Help: "e.g. a bigger disk, or XFS for instant backups; flk's state dir makes it an ordinary volume again"},
			{Name: "path", Label: "or file", Help: "exactly this file instead of a dir"}},
		check: func(val map[string]string) string {
			d, p := strings.TrimSpace(val["dir"]), strings.TrimSpace(val["path"])
			switch {
			case d == "" && p == "":
				return "give a dir (or a file)"
			case d != "" && p != "":
				return "a dir or a file, not both"
			}
			return ""
		},
		build: func(val map[string]string) Command {
			args := app(a, "volumes", "move", v.Name)
			to := strings.TrimSpace(val["dir"])
			if to != "" {
				args = append(args, "--dir", to)
			} else {
				to = strings.TrimSpace(val["path"])
				args = append(args, "--path", to)
			}
			return Command{Args: args, Warn: fmt.Sprintf("Copies %s (sparse) to %s, checks the copy with e2fsck, then points the volume at it. %s"+
				" On another disk, the boot service must start after that disk is mounted (flk says if not).", v.Name, to, keep)}
		}}
	if inUse != "" {
		move.Disabled = inUse
	}

	browse := Action{Key: "f", Label: "browse files", Help: "look inside it, or a backup of it: list, read, copy out (flk files)", View: ViewFiles}

	owner := Action{Key: "o", Label: "owner", Help: "give its files to the user the app runs as, when it can't write its volume (flk files chown, machine stopped)",
		Confirm: Ask, Disabled: inUse,
		Fields: []Field{{Name: "owner", Label: "UID:GID", Required: true, Help: "numbers, e.g. 1000:1000 (the image's USER: id inside the machine, or flk.toml)"},
			{Name: "what", Label: "of", Choices: []string{"its root (/)", "everything in it"}, Help: "everything: --recursive"}},
		check: func(val map[string]string) string {
			if o := strings.TrimSpace(val["owner"]); o != "" && !ownerRE.MatchString(o) {
				return "UID or UID:GID, as numbers"
			}
			return ""
		},
		build: func(val map[string]string) Command {
			args := app(a, "files", "chown", strings.TrimSpace(val["owner"]), v.Name+":/")
			what := v.Name + "'s root directory"
			if val["what"] == "everything in it" {
				args = append(args, "--recursive")
				what = "every file in " + v.Name
			}
			return Command{Args: args, Warn: "Changes the owner of " + what + ", then checks the volume (e2fsck). Its machine stays stopped until you start it."}
		}}

	acts := []Action{browse, backup(t, &v), verify, cp, restore, restoreAs, extend, move}
	if t.Help != nil && t.Help.Has(flk.FeatRestoreFromApp) {
		acts = append(acts, restoreFromApp(a, v.Name))
	}
	if t.has("--from", "volumes", "restore") { // flk 0.20.0
		acts = append(acts, fromFile, fromFileAs)
	}
	if t.Help != nil && t.Help.HasCommand("files", "chown") {
		acts = append(acts, owner)
	}
	if t.Help != nil && t.Help.HasCommand("volumes", "trim") { // flk 0.13.0
		trim := Action{Key: "T", Label: "trim", Help: "give the blocks of deleted files back to the host (its mount needs discard = true; the machine keeps running)",
			Confirm: Ask, Long: true, build: func(map[string]string) Command {
				return Command{Args: app(a, "volumes", "trim", v.Name),
					Warn: "Has the running machine's filesystem discard its free blocks, so " + v.Name + "'s image on the host shrinks to what the volume holds. " +
						"Nothing stops and no file changes. flk refuses when the mount has no discard = true in flk.toml (set it, then deploy once)."}
			}}
		if user == nil || !user.Started() {
			trim.Disabled = "no machine is running on it: the machine's own filesystem does the trim"
		}
		acts = append(acts, trim)
	}
	// the images earlier restores kept aside (flk 0.14.0): offered while there are any
	if n := len(v.RestoreLeftovers); n > 0 && t.has("--discard-previous", "volumes", "restore") {
		acts = append(acts, Action{Key: "d", Label: "delete kept images", Help: fmt.Sprintf("delete what restores kept aside: %s, %s (restore --discard-previous; restores nothing)", plural(n, "image"), host.Human(v.LeftoverBytes()/1024)),
			Confirm: Type, TypeName: v.Name,
			build: func(map[string]string) Command {
				var files []string
				for _, l := range v.RestoreLeftovers {
					files = append(files, l.Path)
				}
				return Command{Args: app(a, "volumes", "restore", v.Name, "--discard-previous"),
					Warn: fmt.Sprintf("Deletes %s's data from before %s: %s. The volume as it is now and its backups stay; nothing is restored and nothing stops. This can't be undone.",
						v.Name, plural(n, "earlier restore"), strings.Join(files, ", "))}
			}})
	}
	attached := ""
	if v.AttachedMachine != "" {
		attached = "attached to machine " + v.AttachedMachine + ": destroy that machine (or scale down) first"
	}
	if External(v, t.StateDir) {
		unreg := Action{Key: "D", Label: "unregister", Help: "forget it; the file stays at " + v.Path,
			Confirm: Type, TypeName: v.Name, Disabled: attached,
			build: func(map[string]string) Command {
				return Command{Args: app(a, "volumes", "destroy", v.ID),
					Warn: "flk forgets " + v.Name + "; the file stays at " + v.Path + "."}
			}}
		del := Action{Key: "X", Label: "destroy with data", Help: "forget it and delete " + v.Path,
			Confirm: Type, TypeName: v.Name, Disabled: attached,
			build: func(map[string]string) Command {
				return Command{Args: app(a, "volumes", "destroy", v.ID, "--delete-data"),
					Warn: "Deletes " + v.Path + " and everything in it. This can't be undone."}
			}}
		acts = append(acts, unreg, del)
	} else {
		acts = append(acts, Action{Key: "D", Label: "destroy", Help: "delete it and its data",
			Confirm: Type, TypeName: v.Name, Disabled: attached,
			build: func(map[string]string) Command {
				return Command{Args: app(a, "volumes", "destroy", v.ID),
					Warn: "Deletes " + v.Name + " (" + v.Path + ") and everything in it. This can't be undone."}
			}})
	}
	return append(acts, volumeCreate(t, v.Name))
}

func portsSync() Action {
	return Action{Key: "p", Label: "sync ports", Help: "rewrite the host's port map from the running machines",
		build: fixed("ports", "sync")}
}

func hostActions(t Target) []Action {
	running, should := 0, 0
	for _, a := range t.Apps {
		for _, m := range a.Machines {
			if m.Started() {
				running++
			}
			if m.ShouldRun() {
				should++
			}
		}
	}
	resume := Action{Key: "u", Label: "resume all", Help: "start every machine that should be running",
		build: fixed("resume")}
	if should == 0 {
		resume.Disabled = "nothing to resume"
	}
	stop := Action{Key: "S", Label: "stop all", Help: "stop every running machine, remembering to resume them",
		Confirm: Ask, Long: true, build: func(map[string]string) Command {
			return Command{Args: []string{"stop-all"},
				Warn: fmt.Sprintf("Stops %s on this host (what a shutdown does). resume (u) starts them again.", plural(running, "running machine"))}
		}}
	if running == 0 {
		stop.Disabled = "nothing running"
	}
	pruneImages := Action{Key: "P", Label: "prune images", Help: "remove container images of apps that no longer exist",
		Confirm: Ask, build: func(map[string]string) Command {
			return Command{Args: []string{"apps", "prune"}, Warn: "Removes image tags of destroyed apps."}
		}}
	if t.has("--dry-run", "apps", "prune") { // flk 0.14.0
		pruneImages.Looks = true
		pruneImages.Fields = []Field{{Name: "how", Label: "do", Choices: []string{"look first", "look first, backups too", "remove the images"},
			Help: "look first: only says what would go, with sizes (--dry-run); backups too: also what prune backups (B) would delete"}}
		pruneImages.build = func(v map[string]string) Command {
			switch v["how"] {
			case "remove the images":
				return Command{Args: []string{"apps", "prune"}, Warn: "Removes image tags of destroyed apps. Look first shows which."}
			case "look first, backups too":
				return Command{Args: []string{"apps", "prune", "--backups", "--dry-run"}, Read: true,
					Warn: "Only lists the images and the backups destroyed apps left, with sizes. Nothing is removed."}
			}
			return Command{Args: []string{"apps", "prune", "--dry-run"}, Read: true,
				Warn: "Only lists the images destroyed apps left, with sizes. Nothing is removed."}
		}
	}
	acts := []Action{resume, stop}
	if t.has("--check", "stop-all") { // flk 0.17.0
		ask := Action{Key: "R", Label: "safe to reboot?", Help: "ask each running app whether a stop suits it now; stops nothing (flk stop-all --check)",
			Confirm: Ask, Long: true, Read: true, build: func(map[string]string) Command {
				return Command{Args: []string{"stop-all", "--check", "--json"}, Read: true, Exits: StopCheckExits, Shape: ShapeStopCheck,
					Warn: "Stops nothing. Runs the [flk] before_host_stop command of each app with a running machine: on this host, in the app's directory, 60s at most each. An app without the key isn't asked."}
			}}
		if running == 0 {
			ask.Disabled = "nothing running: no app to ask"
		}
		if t.has("--wait-hooks", "stop-all") { // flk 0.21.0
			const once, wait = "ask once", "wait until nothing objects"
			ask.Fields = []Field{{Name: "how", Label: "do", Choices: []string{once, wait},
				Help: "wait: asks again every 15s until no app objects, and still stops nothing"},
				{Name: "for", Label: "wait at most", Default: "10m", Help: "when waiting: 90s, 10m, 2h"}}
			ask.check = func(v map[string]string) string {
				if v["how"] == wait && !waitTimeRE.MatchString(strings.TrimSpace(or(v["for"], "10m"))) {
					return "wait at most: a time like 90s, 10m or 2h"
				}
				return ""
			}
			askOnce := ask.build
			ask.build = func(v map[string]string) Command {
				c := askOnce(v)
				if v["how"] == wait {
					c.Args = []string{"stop-all", "--check", "--wait-hooks", strings.TrimSpace(v["for"]), "--json"}
					c.Warn = "Stops nothing. Runs the [flk] before_host_stop command of each app with a running machine, again every 15s until none objects or the time is up. Interrupt it (ctrl+c) to stop waiting."
				}
				return c
			}
		}
		acts = append(acts, ask)
	}
	acts = append(acts, portsSync(), pruneImages,
		Action{Key: "B", Label: "prune backups", Help: "delete the backups of apps that no longer exist",
			Confirm: Type, TypeName: "backups", build: func(map[string]string) Command {
				return Command{Args: []string{"apps", "prune", "--backups"},
					Warn: "Deletes the per-app backup dirs of apps that no longer exist (only dirs holding nothing but flk's backups), and images of destroyed apps. Restoring a destroyed app's volume needs those backups. This can't be undone."}
			}},
		Action{Key: "h", Label: "health", Help: "flk doctor: every host check", View: ViewHealth},
	)
	if t.Help != nil && t.Help.HasCommand("images", "prune") { // flk R1
		acts = append(acts, Action{Key: "F", Label: "free space", Help: "remove images flk doesn't keep: past keep_releases, of destroyed apps, dangling (flk images prune)",
			Confirm: Ask, Long: true, Looks: true,
			Fields: []Field{{Name: "how", Label: "do", Choices: []string{"look first", "remove them"},
				Help: "look first: only says what would go (--dry-run)"}},
			build: func(v map[string]string) Command {
				if v["how"] == "remove them" {
					return Command{Args: []string{"images", "prune"},
						Warn: "Removes image tags past each app's keep_releases (not a release a machine is on), images of destroyed apps and dangling images. Base images and build caches stay. Look first shows which."}
				}
				return Command{Args: []string{"images", "prune", "--dry-run"}, Read: true, Warn: "Only lists what flk images prune would remove. Nothing is removed."}
			}})
	}
	if set, ok := HostSettings(t, ""); ok {
		acts = append(acts, set)
	}
	if t.has("--test-notify", "check") { // flk 0.22.0
		try := Action{Key: "N", Label: "test notify", Help: "run the host's notify command now with a sample event, and show how it went (flk check --test-notify)",
			Confirm: Ask, Long: true, build: func(map[string]string) Command {
				return Command{Args: []string{"check", "--test-notify"},
					Warn: "Runs the notify command of host.toml with a sample event (type notify.test): whoever it tells is told. Nothing else changes."}
			}}
		switch {
		case t.HostConfig == nil:
			try.Disabled = "loading the settings…"
		case t.HostConfig.Value("notify") == "":
			try.Disabled = "no notify command yet: settings (c), notify"
		}
		acts = append(acts, try)
	}
	if fix, ok := SetupFix(t.Help); ok {
		// flk 0.11.0 refuses while a machine is suspended: a new
		// Firecracker couldn't load its snapshot
		for _, a := range t.Apps {
			for _, m := range a.Machines {
				if m.Suspended() && fix.Disabled == "" {
					fix.Disabled = fmt.Sprintf("%s of %s is suspended: flk setup refuses, since a new Firecracker couldn't load its snapshot. Start it first", machineName(m), a.Name)
				}
			}
		}
		acts = append(acts, fix)
	}
	keys := "123456789"
	n := 0
	for _, p := range t.Problems {
		if cmd := rootStep(p.Hint); cmd != "" && n < len(keys) {
			acts = append(acts, Action{Key: keys[n : n+1], Label: "copy: " + cmd,
				Help: RootHelp(p.Hint) + " (" + p.Label + ")",
				View: ViewCopy, Copy: cmd})
			n++
		}
	}
	return acts
}

// RootHelp says who runs a fix that is root's, which lazyflk never does:
// the admin at a shell, or, where flk found this user has no sudo ("ask
// an admin to run: sudo ..."), an admin they send it to.
func RootHelp(hint string) string {
	if strings.Contains(hint, "ask an admin") {
		return "root's, and you have no sudo: lazyflk doesn't run it; copy it for an admin"
	}
	return "needs root, so lazyflk doesn't run it: paste it in a shell"
}

// SetupFixes are the doctor checks (by id) that flk setup --fix repairs
// without root.
var SetupFixes = map[string]bool{"short_names": true, "firecracker": true, "kernel": true}

// SetupFix is flk setup --fix: the fixes that need no root. Not offered
// by a flk without the option, or before its command table is in.
func SetupFix(h *flk.Help) (Action, bool) {
	if h == nil || !h.HasOption([]string{"setup"}, "--fix") {
		return Action{}, false
	}
	return Action{Key: "f", Label: "fix setup", Help: "the fixes that need no root: firecracker and the guest kernel, the ~/.local/bin/flk link, podman's short image names; then flk doctor (flk setup --fix)",
		Confirm: Ask, Long: true,
		build: func(map[string]string) Command {
			return Command{Args: []string{"setup", "--fix"},
				Warn: "Downloads firecracker and the guest kernel if they're missing or old, links ~/.local/bin/flk and lets podman resolve short image names (FROM ruby:3.3) where those are missing, then runs flk doctor. No root, and safe to run again. A newer guest kernel replaces the old one: running machines keep theirs until their next start."}
		}}, true
}

// settingHelp says what each host setting is for; a key flk adds later
// shows without one.
var settingHelp = map[string]string{
	"backup_dir":              "where volume backups go (a directory this user can write)",
	"backup_keep":             "backups kept per volume",
	"address":                 "the host address apps are reached at",
	"bind":                    "the host address ports are forwarded on (or all)",
	"backup_copy_to":          "where each backup is copied after it's made: a directory, or HOST:DIR",
	"backup_copy_keep":        "copies kept there per volume",
	"backup_copy_warn_days":   "flk doctor warns when the newest copy is older than this",
	"backup_warn_days":        "flk doctor warns when a backed-up volume has no backup this recent (unset: not checked)",
	"disk_warn_percent":       "flk doctor warns when a disk under flk's state or volumes is this full (default 90)",
	"name":                    "this host's name among flk hosts (default: the hostname)",
	"backup_keep_daily":       "beside the newest backup_keep: the newest good backup of each of this many days (0 or unset: none)",
	"backup_keep_weekly":      "the same for weeks",
	"backup_copy_keep_daily":  "copies kept by day at backup_copy_to (default: backup_keep_daily)",
	"backup_copy_keep_weekly": "copies kept by week there (default: backup_keep_weekly)",
	"memory_reserve_mb":       "memory kept for the host itself, in MB: flk doctor warns when the machines and it pass what the host has (unset: none)",
	"notify":                  "a command the host runs when a check fails or recovers, a machine is restarted for its check or given up on, or a host check changes; the event is JSON on its stdin",
	"notify_events":           "which events run notify, when not flk's own choice (check.*,backup.failed)",
}

// tableSettings are host.toml tables ([peers]): config set writes one
// value per key, so they are left to the file.
var tableSettings = map[string]bool{"peers": true}

// SettingKeys are host.toml's keys: flk's own list with their types
// (host_keys, flk 5e9745d), tables included; before that, the ones config
// set's help names ("Known keys: a, b"), so a newer flk's keys show up by
// themselves.
func SettingKeys(h *flk.Help) []string {
	if h == nil {
		return nil
	}
	c := h.Find("config", "set")
	if c == nil {
		return nil
	}
	if len(h.HostKeys) > 0 {
		keys := make([]string, 0, len(h.HostKeys))
		for _, k := range h.HostKeys {
			keys = append(keys, k.Name)
		}
		return keys
	}
	for _, n := range c.Notes {
		if rest, ok := strings.CutPrefix(n, "Known keys: "); ok {
			var keys []string
			for _, k := range strings.Split(rest, ",") {
				if k = strings.TrimSpace(k); k != "" {
					keys = append(keys, k)
				}
			}
			return keys
		}
	}
	return []string{"backup_dir", "backup_keep", "address", "bind", "backup_copy_to", "backup_copy_keep", "backup_copy_warn_days"}
}

// hostSettings is the form over `flk config set` (flk 21ffec9): a field
// per key with what host.toml has now; only what changed is set. Not
// offered by a flk without the command. first, when it names a key, leads
// the form (the key a doctor hint says to set).
func HostSettings(t Target, first string) (Action, bool) {
	keys := SettingKeys(t.Help)
	if len(keys) == 0 {
		return Action{}, false
	}
	sort.SliceStable(keys, func(i, j int) bool { return keys[i] == first && keys[j] != first })
	act := Action{Key: "c", Label: "settings", Help: "host.toml: backup dir and how many to keep, address, copies (flk config set)",
		Confirm: Ask}
	if c := t.Help.Find("config", "set"); c != nil {
		act.Notes = c.Notes
	}
	hc := t.HostConfig
	if hc == nil {
		act.Disabled = "loading the settings…"
		return act, true
	}
	// flk 1cb50a2: config set KEY=A,B writes a list, and config unset removes
	// keys. Before it, set wrote one value: a key with several is left to the file.
	lists := t.Help.HasCommand("config", "unset")
	norm := func(v string) string { // "A, B" and "A,B" are the same list
		var parts []string
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				parts = append(parts, x)
			}
		}
		return strings.Join(parts, ",")
	}
	// what flk says of each key (host_keys); without it, what lazyflk
	// knew of flk 0.8.0's: numbers by their endings, [peers] a table
	typed := map[string]flk.HostKey{}
	for _, k := range t.Help.HostKeys {
		typed[k.Name] = k
	}
	limits := map[string]flk.HostKey{}
	var offered []string
	for _, k := range keys {
		f := Field{Name: k, Label: k, Help: settingHelp[k], Default: hc.Value(k),
			Number: strings.HasSuffix(k, "_keep") || strings.HasSuffix(k, "_days") || strings.HasSuffix(k, "_percent")}
		_, table := hc.Settings[k].(map[string]any)
		table = table || tableSettings[k]
		list := k == "bind"
		if hk, ok := typed[k]; ok {
			f.Number, list = hk.Type == "number", hk.Type == "list"
			table = hk.Type == "table" || !hk.Settable
			if hk.Min != nil || hk.Max != nil {
				limits[k] = hk
				f.Help = strings.TrimSpace(f.Help + " (" + rangeText(hk) + ")")
			}
		}
		if table {
			act.Notes = append(act.Notes, fmt.Sprintf("[%s] is a table: edit %s to change it", k, hc.File))
			continue
		}
		if hc.Count(k) > 1 && !lists {
			act.Notes = append(act.Notes, fmt.Sprintf("%s has %d values (%s): edit %s to change it", k, hc.Count(k), hc.Value(k), hc.File))
			continue
		}
		if lists && f.Default != "" {
			f.Help = strings.TrimSpace(f.Help + " (emptied: unset, flk's default applies)")
		}
		if lists && list {
			f.Help += "; several: A,B"
		}
		offered = append(offered, k)
		act.Fields = append(act.Fields, f)
	}
	changed := func(vals map[string]string) (set, unset []string) {
		for _, k := range offered {
			v, shown := vals[k]
			switch v = norm(v); {
			case v == "" && shown && lists && hc.Value(k) != "": // the form had it, the admin emptied it
				unset = append(unset, k)
			case v != "" && v != norm(hc.Value(k)):
				set = append(set, k+"="+v)
			}
		}
		return set, unset
	}
	act.check = func(vals map[string]string) string {
		set, unset := changed(vals)
		for _, c := range set { // flk's own limits, said before it refuses
			k, v, _ := strings.Cut(c, "=")
			hk, ok := limits[k]
			n, err := strconv.ParseFloat(v, 64)
			if ok && err == nil && (hk.Min != nil && n < *hk.Min || hk.Max != nil && n > *hk.Max) {
				return k + ": " + rangeText(hk)
			}
		}
		switch {
		case len(set) == 0 && len(unset) == 0:
			return "nothing changed"
		case len(set) > 0 && len(unset) > 0:
			return "changing values and emptying others are two commands (flk config set, flk config unset): one at a time"
		}
		return ""
	}
	act.build = func(vals map[string]string) Command {
		set, unset := changed(vals)
		check := " flk checks the result first: if it refuses, nothing changes. Then see Health (flk doctor)."
		ports := ""
		for _, c := range append(append([]string(nil), set...), unset...) {
			if k, _, _ := strings.Cut(c, "="); k == "address" || k == "bind" {
				ports = " address and bind decide where every app's ports are forwarded."
			}
		}
		if len(set) == 0 && len(unset) > 0 {
			return Command{Args: append([]string{"config", "unset"}, unset...),
				Warn: "Removes " + strings.Join(unset, ", ") + " from " + hc.File + ": flk's defaults apply." + check + ports}
		}
		return Command{Args: append([]string{"config", "set"}, set...), Warn: "Writes " + hc.File + "." + check + ports}
	}
	return act, true
}

// suspended counts an app's suspended machines.
func suspended(a flk.App) int {
	n := 0
	for _, m := range a.Machines {
		if m.Suspended() {
			n++
		}
	}
	return n
}

// rangeText is a host key's limits in words: "1 to 100".
func rangeText(k flk.HostKey) string {
	num := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	switch {
	case k.Min != nil && k.Max != nil:
		return num(*k.Min) + " to " + num(*k.Max)
	case k.Min != nil:
		return num(*k.Min) + " or more"
	}
	return num(*k.Max) + " or less"
}

// restoreFromApp copies another app's backup into a new volume of this
// app (flk volumes restore NAME --from-app APP --as NEW): a restore drill
// in a trial app. The other app isn't touched, and may be gone.
func restoreFromApp(a flk.App, name string) Action {
	return Action{Key: "F", Label: "restore from another app", Help: "copy another app's backup into a new volume of this app: a restore drill; that app isn't touched",
		Confirm: Ask, Long: true,
		Fields: []Field{{Name: "from", Label: "from app", Required: true, Help: "the app whose backup it is (it may be an app that's gone)"},
			{Name: "volume", Label: "its volume", Default: name, Required: true, Help: "the volume's name in that app"},
			{Name: "backup", Label: "backup", Help: "a file name from that app's backups, or part of it (its date); empty: the latest"},
			{Name: "as", Label: "new volume", Help: "its name here (empty: the same name); if it's a [[mounts]] source, the next machine that needs one may attach it"}},
		check: func(val map[string]string) string {
			from, as := strings.TrimSpace(val["from"]), strings.TrimSpace(val["as"])
			switch {
			case from == a.Name:
				return "that is this app: a volume's restore as new (a) copies its own backups"
			case as != "" && !volumeNameRE.MatchString(as):
				return "volume names: up to 30 lowercase letters, digits, underscores"
			}
			here := or(as, strings.TrimSpace(val["volume"]))
			for _, x := range a.Volumes {
				if x.Name == here {
					return a.Name + " already has a volume " + here + ": give the new one another name"
				}
			}
			return ""
		},
		build: func(val map[string]string) Command {
			from, vol, as := strings.TrimSpace(val["from"]), strings.TrimSpace(val["volume"]), strings.TrimSpace(val["as"])
			args := app(a, "volumes", "restore", vol)
			if b := strings.TrimSpace(val["backup"]); b != "" {
				args = append(args, b)
			}
			args = append(args, "--from-app", from)
			if as != "" {
				args = append(args, "--as", as)
			}
			return Command{Args: args, Warn: fmt.Sprintf("Copies %s's backup of %s into a new, unattached volume %s of %s. Nothing stops, and %s isn't touched.", from, vol, or(as, vol), a.Name, from)}
		}}
}

var ownerRE = regexp.MustCompile(`^[0-9]+(:[0-9]+)?$`)

var sudoRE = regexp.MustCompile(`sudo [^;,()]+`)

// rootStep is the sudo command in a hint, if any.
func rootStep(hint string) string {
	return strings.TrimRight(strings.TrimSpace(sudoRE.FindString(hint)), ".")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// Run is an action that runs c as is (for providers: podman, sh...).
func Run(key, label, help string, confirm Confirm, typeName string, c Command) Action {
	return Action{Key: key, Label: label, Help: help, Confirm: confirm, TypeName: typeName, Long: true,
		build: func(map[string]string) Command { return c }}
}

// CopyOnly is an action that only copies a command (root steps).
func CopyOnly(key, label, help, cmd string) Action {
	return Action{Key: key, Label: label, Help: help, View: ViewCopy, Copy: cmd}
}

// FollowLogs is an action that follows c's output in the logs view.
func FollowLogs(key, help string, c Command) Action {
	return Action{Key: key, Label: "logs", Help: help, View: ViewLogs, Logs: &c}
}

// Custom is an action whose command is made from typed input (an app's
// own actions): make returns the command, or why it can't run.
func Custom(key, label, help string, needsInput bool, make func(input string) (Command, string)) Action {
	a := Action{Key: key, Label: label, Help: help, Confirm: Ask, Long: true,
		build: func(v map[string]string) Command { c, _ := make(v["input"]); return c },
		check: func(v map[string]string) string { _, why := make(v["input"]); return why }}
	if needsInput {
		a.Fields = []Field{{Name: "input", Label: "input", Required: true, Help: "goes where the command says {input}"}}
	}
	return a
}

// TargetApp is the one app a command acts on: its -a/--app, or the NAME
// of apps destroy. "" when it isn't an flk command, or acts on no single
// app (host-wide ones: stop-all, resume, ports sync, apps prune...).
// --test-apps lets only commands on test apps run.
func TargetApp(c Command) string {
	if c.Program != "" {
		return ""
	}
	args := c.Args
	for i, a := range args {
		switch {
		case a == "--":
			return ""
		case (a == "-a" || a == "--app") && i+1 < len(args):
			return args[i+1]
		case strings.HasPrefix(a, "--app="):
			return strings.TrimPrefix(a, "--app=")
		case a == "apps" && i+2 < len(args) && args[i+1] == "destroy":
			return args[i+2]
		}
	}
	return ""
}
