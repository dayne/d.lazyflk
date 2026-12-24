package flk

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Types mirror flk's JSON output. Every field is optional: flk may omit or
// null any of them, and unknown fields are ignored. Timestamps stay strings
// so a format change degrades one value, not the whole decode.

// Schema is the JSON schema version lazyflk understands (flk's G6 rule:
// new fields keep the number; renaming, removing or retyping bumps it).
// 0 means an older flk that doesn't say.
const Schema = 1

// HostContext is `flk context --all --json` (with --no-host, Host has
// only LanIP and NextSteps only the per-app items).
type HostContext struct {
	Schema    int      `json:"schema"`
	Flk       FlkInfo  `json:"flk"`
	MountDirs []string `json:"mount_dirs"`
	Host      Host     `json:"host"`
	Apps      []App    `json:"apps"`
	NextSteps []string `json:"next_steps"`
	// NextStepsDetail is NextSteps again, in order, each with what it's
	// about and its kind (flk 40ae7f4); nil from an older flk.
	NextStepsDetail []StepDetail `json:"next_steps_detail"`
	// Peers is set by context --all --peers only (flk 0.24.0).
	Peers []PeerContext `json:"peers"`
}

// StepDetail is one next step: Text is the next_steps string exactly;
// App and Machine are "" when it isn't about one. Kind is problem,
// optional, stopped (a machine stopped on purpose), setup, info or ok.
type StepDetail struct {
	Text    string `json:"text"`
	App     string `json:"app"`
	Machine string `json:"machine"`
	Kind    string `json:"kind"`
}

type FlkInfo struct {
	Version   string `json:"version"`
	StateDir  string `json:"state_dir"`
	Source    string `json:"source"`
	Reference string `json:"reference"`
	// Kernel is the guest kernel machines boot from now on (flk 0.7.0);
	// nil from an older flk.
	Kernel *Kernel `json:"kernel"`
}

// Kernel is a guest kernel: the host's (with Path), or the one a machine
// last booted or a release was made with (flk 0.7.0).
type Kernel struct {
	Path    string `json:"path"`
	Version string `json:"version"` // "6.18.56+"
	SHA256  string `json:"sha256"`
}

type Host struct {
	OK          bool          `json:"ok"`
	Problems    []DoctorCheck `json:"problems"`
	LanIP       string        `json:"lan_ip"`
	Address     string        `json:"address"` // the address to advertise (host.toml), else lan_ip
	BootService bool          `json:"boot_service"`
	// BootedAt is when the host booted (flk 0.15.0); "" from an older flk.
	BootedAt string    `json:"booted_at"`
	Services []Service `json:"services"`
}

// Service is one of flk's systemd units (flk-net, flk-machines). Both are
// oneshot: healthy is active "active", sub "exited".
type Service struct {
	Unit      string `json:"unit"`
	Installed bool   `json:"installed"`
	Enabled   *bool  `json:"enabled"`
	Active    string `json:"active"` // active, inactive, failed, ...
	Sub       string `json:"sub"`
	Result    string `json:"result"`
	Since     string `json:"since"`
}

// App is one entry of context's "apps" (or its "app").
type App struct {
	Name       string    `json:"name"`
	Registered bool      `json:"registered"`
	Home       string    `json:"home"`
	ConfigPath string    `json:"config_path"` // null until launched/deployed by flk with G2
	Release    *Release  `json:"release"`
	Releases   int       `json:"releases"`
	Scale      *int      `json:"scale"`
	Machines   []Machine `json:"machines"`
	Volumes    []Volume  `json:"volumes"`
	Secrets    []string  `json:"secrets"`
	Ports      PortTable `json:"ports"`
	// Peer is the other host this app runs on, "" for this host's own.
	// lazyflk sets it (from context --all --peers) and names such an app
	// APP@HOST: see Route.
	Peer string `json:"-"`
}

// Plain is the app's name as its own host knows it.
func (a App) Plain() string {
	if a.Peer != "" {
		return strings.TrimSuffix(a.Name, "@"+a.Peer)
	}
	return a.Name
}

// PeerContext is one of the peers of `flk context --all --peers --json`
// (flk 0.24.0): another flk host this one knows, asked over ssh. Context
// is that host's own context --all, nil when it couldn't be asked (Why).
type PeerContext struct {
	Name      string       `json:"name"`
	Reachable bool         `json:"reachable"`
	Why       string       `json:"why"`
	Context   *HostContext `json:"context"`
}

// Route makes a command about an app on another host one flk sends
// there. Inside lazyflk such an app is named APP@HOST (an app's name has
// no @), so everything that takes an app's name works for it unchanged;
// here, the one place, `-a APP@HOST ...` becomes `-H HOST -a APP ...`,
// which is also what the admin would type. Other commands pass as is.
func Route(args []string) []string {
	for i, a := range args {
		if a == "--" {
			break
		}
		if (a == "-a" || a == "--app") && i+1 < len(args) {
			name, host, ok := strings.Cut(args[i+1], "@")
			if !ok || name == "" || host == "" {
				return args
			}
			out := append([]string{"-H", host}, args[:i+1]...)
			out = append(out, name)
			return append(out, args[i+2:]...)
		}
	}
	return args
}

// Routed is the host a command goes to (its leading -H), "" for this one.
func Routed(args []string) string {
	if r := Route(args); len(r) >= 2 && r[0] == "-H" {
		return r[1]
	}
	return ""
}

type Release struct {
	Version   int    `json:"version"`
	Tag       string `json:"tag"`
	Path      string `json:"path"`
	Source    string `json:"source"`
	CreatedAt string `json:"created_at"`
	// releases list only (flk 1d428f4)
	Current    bool   `json:"current"`
	Image      bool   `json:"image"`    // its image is kept: it can be rolled back to
	Machines   int    `json:"machines"` // machines on it now
	Status     string `json:"status"`   // "failed", or empty
	Failure    string `json:"failure"`  // why it failed its health checks
	FailedAt   string `json:"failed_at"`
	RollbackOf int    `json:"rollback_of"` // the release it copies, for a rollback
	// volumes backed up by the roll to this release (flk 3f618a4,
	// [flk.backup] before_deploy): the data from before it
	Backups []ReleaseBackup `json:"backups"`
	// BuildLog is the file with the build's whole output (flk R1, 7f0317f):
	// "" from an older flk, or once flk pruned it.
	BuildLog string `json:"build_log"`
	// Warnings are what flk saw in the release's image that would go wrong
	// only once it runs (flk 8947c87); nil from an older flk.
	Warnings []ImageWarning `json:"warnings"`
	// Kernel is the guest kernel at the deploy (flk 0.7.0); nil on older
	// releases.
	Kernel *Kernel `json:"kernel"`
	// Origin is where another host sent the release from (flk 0.8.0); nil
	// for one built here.
	Origin *Origin `json:"origin"`
}

// Origin is the host and directory a release was sent from.
type Origin struct {
	Host   string `json:"host"`
	Path   string `json:"path"`
	Commit string `json:"commit"`
	Dirty  bool   `json:"dirty"`
}

// ImageWarning is one of flk's findings about an image, with its fix.
type ImageWarning struct {
	Code    string `json:"code"` // no-cmd, ...
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

type ReleaseBackup struct {
	Machine  string `json:"machine"`
	Volume   string `json:"volume"`
	VolumeID string `json:"volume_id"`
	File     string `json:"file"`
}

// Failed reports a release that failed its health checks on deploy.
func (r Release) Failed() bool { return r.Status == "failed" }

type Machine struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	State        string    `json:"state"`
	DesiredState string    `json:"desired_state"`
	PID          *int      `json:"pid"` // firecracker's; null when not running
	Restart      *Restart  `json:"restart"`
	Restarts     *Restarts `json:"restarts"`
	// RestartLoop is set while the machine keeps falling over (flk 0.25.0).
	RestartLoop  *RestartLoop  `json:"restart_loop"`
	Release      int           `json:"release"`
	IP           string        `json:"ip"`
	CPUs         int           `json:"cpus"`
	MemoryMB     int           `json:"memory_mb"`
	HugePages    string        `json:"huge_pages"` // "2M", or empty for normal pages
	InternalPort int           `json:"internal_port"`
	Ports        []MachinePort `json:"ports"`
	Volumes      []Mount       `json:"volumes"`
	CreatedAt    string        `json:"created_at"`
	UpdatedAt    string        `json:"updated_at"`
	// InternalNames are the names other machines reach it by, as on its
	// /etc/hosts line ([flk] internal_hosts, flk 0227eac): [] when off,
	// nil from an older flk.
	InternalNames []string `json:"internal_names"`
	// RootDiskMB is the size of / (flk 7545806): nil from an older flk, or
	// when the disk file is missing.
	RootDiskMB *int `json:"root_disk_mb"`
	// Snapshot is a suspended machine's memory on disk (flk 0.11.0): what
	// flk machine start goes on from. ResumedAt is when it last did.
	Snapshot  *Snapshot `json:"snapshot"`
	ResumedAt string    `json:"resumed_at"`
	// Checks are the [checks.NAME] results since this boot (flk 0.6.0);
	// nil from an older flk.
	Checks map[string]CheckResult `json:"checks"`
	// Kernel is what its latest boot ran (flk 0.7.0); nil before flk
	// recorded it.
	Kernel *Kernel `json:"kernel"`
}

// CheckResult is a machine's last result for one check. OK is nil when it
// hasn't run since this boot (or the machine is stopped); Interval is
// seconds, nil for a check only deploys run.
type CheckResult struct {
	Type     string   `json:"type"` // tcp, http, log, exec, udp, disk
	Interval *float64 `json:"interval"`
	OK       *bool    `json:"ok"`
	At       string   `json:"at"`
	Since    string   `json:"since"` // when it began passing or failing
	Detail   string   `json:"detail"`
	// A check that restarts its machine (on_failure = "restart", flk
	// 0.22.0): after Failures failed scheduled runs in a row. FailedRuns
	// is the row so far, Restarts how often it did, GaveUp that flk
	// stopped restarting until the check passes again. Absent otherwise.
	OnFailure  string `json:"on_failure"`
	Failures   int    `json:"failures"`
	FailedRuns int    `json:"failed_runs"`
	Restarts   int    `json:"restarts"`
	GaveUp     bool   `json:"gave_up"`
	// Action is what a scheduled run did about a failure ("restarted",
	// or why not); in check --json only.
	Action string `json:"action"`
}

// Failing reports a check whose last run failed.
func (c CheckResult) Failing() bool { return c.OK != nil && !*c.OK }

// Watched reports a check flk tries again while the machine runs: one
// with an interval. The others ran at the deploy, and whoever runs flk
// check since.
func (c CheckResult) Watched() bool { return c.Interval != nil }

// CheckNames are the machine's checks by name, in order.
func (m Machine) CheckNames() []string {
	names := make([]string, 0, len(m.Checks))
	for n := range m.Checks {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// FailingChecks names the checks whose last run failed: flk lists each as
// a problem, whether or not it has an interval.
func (m Machine) FailingChecks() []string {
	var out []string
	for _, n := range m.CheckNames() {
		if m.Checks[n].Failing() {
			out = append(out, n)
		}
	}
	return out
}

// ChecksPass reports a running machine that is known to be well: nothing
// fails, and a check flk keeps trying has passed. A check only deploys
// run says how the machine was then, so by itself it says nothing now.
func (m Machine) ChecksPass() bool {
	if !m.Started() || len(m.FailingChecks()) > 0 {
		return false
	}
	for _, c := range m.Checks {
		if c.Watched() && c.OK != nil && *c.OK {
			return true
		}
	}
	return false
}

// CheckRun is a row of `flk check --json` (flk 0.6.0): a check just run.
// A host check's row (flk check --host, flk 0.7.0) has no App or Machine,
// Type "host", Name the doctor check's id and Status pass, warn or fail.
// flk check exits 2 when one fails: that isn't the command breaking.
type CheckRun struct {
	App      string   `json:"app"`
	Machine  string   `json:"machine"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	What     string   `json:"what"` // "disk /data under 90%"
	Interval *float64 `json:"interval"`
	OK       *bool    `json:"ok"`
	Status   string   `json:"status"`
	At       string   `json:"at"`
	Since    string   `json:"since"`
	Detail   string   `json:"detail"`
	Changed  string   `json:"changed"` // failed, recovered, passed; "" when it's as before
	Skipped  string   `json:"skipped"` // why it wasn't run ("the machine is stopped")
}

// SSHMount is a directory of a running machine mounted on the host with
// sshfs (flk 0.5.0): a row of `flk ssh mounts --json`, and of status's
// ssh_mounts. State is ok, "machine stopped" or "machine gone".
type SSHMount struct {
	App      string `json:"app"`
	Machine  string `json:"machine"`
	User     string `json:"user"`
	Path     string `json:"path"` // in the machine
	Dir      string `json:"dir"`  // on the host
	ReadOnly bool   `json:"read_only"`
	State    string `json:"state"`
}

// Restart is a machine's restart policy ([[restart]] in flk.toml).
type Restart struct {
	Policy  string `json:"policy"` // on-failure, always, never
	Retries int    `json:"retries"`
}

// RestartLoop says the restart policy brought the machine back Restarts
// times within WindowSecs (flk 0.25.0): it keeps falling over.
type RestartLoop struct {
	At         string `json:"at"`
	Restarts   int    `json:"restarts"`
	WindowSecs int    `json:"window_secs"`
}

// Restarts is the restart policy's running count; null when it hasn't acted.
type Restarts struct {
	Count    int    `json:"count"`
	LastAt   string `json:"last_at"`
	GaveUpAt string `json:"gave_up_at"`
}

// Snapshot is the memory of a suspended machine: Bytes on disk, of
// ApparentBytes (its memory_mb). Fits is false, with Why, when it can't
// be loaded any more (flk setup replaced Firecracker, a file is gone):
// only a cold start is left.
type Snapshot struct {
	At            string `json:"at"`
	Bytes         int64  `json:"bytes"`
	ApparentBytes int64  `json:"apparent_bytes"`
	Fits          bool   `json:"fits"`
	Why           string `json:"why"`
}

// Started reports whether the machine is running.
func (m Machine) Started() bool { return m.State == "started" }

// Suspended reports a machine whose memory is on disk and whose process
// is gone (flk machine suspend, flk 0.11.0): start goes on from there.
func (m Machine) Suspended() bool { return m.State == "suspended" }

// Parked reports a machine the admin stopped, or suspended, and left so:
// not a problem, however long it lasts.
func (m Machine) Parked() bool {
	return (m.DesiredState == "stopped" || m.DesiredState == "suspended" && m.Suspended()) && !m.Started() &&
		(m.Restarts == nil || m.Restarts.GaveUpAt == "")
}

// ShouldRun reports a machine that is meant to run but doesn't.
func (m Machine) ShouldRun() bool { return m.DesiredState == "started" && !m.Started() }

type MachinePort struct {
	Proto        string `json:"proto"`
	Port         int    `json:"port"`
	InternalPort int    `json:"internal_port"`
}

type Mount struct {
	Volume      string `json:"volume"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	// Discard: the volume's drive takes discards, so a trim in the machine
	// gives deleted files' blocks back to the host ([[mounts]] discard,
	// flk 0.13.0). Only there when on.
	Discard bool `json:"discard"`
}

type Volume struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	SizeGB          int    `json:"size_gb"`
	Path            string `json:"path"`
	External        bool   `json:"external"`
	AttachedMachine string `json:"attached_machine"`
	CreatedAt       string `json:"created_at"`
	RestoredFrom    string `json:"restored_from"` // the backup file it was made from (restore --as)
	// RestoredFromApp is the other app whose backup that was (restore
	// --from-app, flk after 0.8.0); "" for its own.
	RestoredFromApp string `json:"restored_from_app"`
	// OwnerFromImage: its root takes the owner of the mount point in the
	// image when a machine first uses it (flk a6c6975, G14).
	OwnerFromImage bool `json:"owner_from_image"`
	// RestoreLeftovers are the images earlier restores kept aside
	// (FILE.before-restore-TIME; flk 0.14.0), deleted with `volumes
	// restore NAME --discard-previous`.
	RestoreLeftovers []RestoreLeftover `json:"restore_leftovers"`
	// NoBackup: the app's flk.toml names it in [flk.backup] none (flk
	// 0.23.0): it is meant to have no backups.
	NoBackup bool `json:"no_backup"`
}

// RestoreLeftover is one image a restore kept aside.
type RestoreLeftover struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	At    string `json:"at"`
}

// LeftoverBytes is what the volume's restore leftovers hold.
func (v Volume) LeftoverBytes() (n int64) {
	for _, l := range v.RestoreLeftovers {
		n += l.Bytes
	}
	return n
}

// PortTable is the active/waiting/blocked split flk uses everywhere.
type PortTable struct {
	Active  []Port `json:"active"`
	Waiting []Port `json:"waiting"`
	Blocked []Port `json:"blocked"`
}

type Port struct {
	Key          string  `json:"key"`  // proto/port; with binds, (Bind, Key) is the identity
	Bind         *string `json:"bind"` // a host address, or null for every address
	Proto        string  `json:"proto"`
	Port         int     `json:"port"`
	IP           string  `json:"ip"`
	InternalPort int     `json:"internal_port"`
	App          string  `json:"app"`
	Machine      string  `json:"machine"`
	Address      string  `json:"address"`
	Blocked      string  `json:"blocked"`
}

// AppContext is `flk -a APP context --json`.
type AppContext struct {
	Flk       FlkInfo      `json:"flk"`
	Host      Host         `json:"host"`
	Cwd       string       `json:"cwd"`
	App       *App         `json:"app"`
	OtherApps []AppSummary `json:"other_apps"`
	NextSteps []string     `json:"next_steps"`
	// NextStepsDetail: each step's kind (flk 40ae7f4), as in HostContext.
	NextStepsDetail []StepDetail   `json:"next_steps_detail"`
	Config          map[string]any `json:"config"`
}

// AppSummary is a row of `flk apps list --json`.
type AppSummary struct {
	Name       string `json:"name"`
	Machines   int    `json:"machines"`
	Started    int    `json:"started"`
	Release    int    `json:"release"`
	ConfigPath string `json:"config_path"`
}

// Doctor is `flk doctor --json`.
type Doctor struct {
	Schema   int           `json:"schema"`
	OK       bool          `json:"ok"`
	Checks   []DoctorCheck `json:"checks"`
	Services []Service     `json:"services"`
	// Kernel (flk 0.7.0), Memory and Setup (after 0.8.0) are nil from an
	// older flk; Setup also before the first setup-host.sh that records.
	Kernel *Kernel      `json:"kernel"`
	Memory *HostMemory  `json:"memory"`
	Setup  *SetupRecord `json:"setup"`
}

// DoctorCheck is one host check. ID stays the same while Label changes
// with what the check found (flk 0.7.0; "" from an older flk): tell
// checks apart by it. NeedsRoot: its fix is root's (an admin's, for a
// user without sudo).
type DoctorCheck struct {
	ID        string `json:"id"` // bridge, boot_service, disk:/data, …
	Label     string `json:"label"`
	Status    string `json:"status"` // pass, warn, fail
	Hint      string `json:"hint"`
	NeedsRoot bool   `json:"needs_root"`
}

// Key identifies a check across reports: its id, or its label on a flk
// without ids.
func (c DoctorCheck) Key() string {
	if c.ID != "" {
		return c.ID
	}
	return c.Label
}

// HostMemory is the host's memory: MachinesMB is what every machine is
// set to use, RunningMB what the running ones are.
type HostMemory struct {
	TotalMB     int `json:"total_mb"`
	AvailableMB int `json:"available_mb"`
	MachinesMB  int `json:"machines_mb"`
	RunningMB   int `json:"running_mb"`
	// ReserveMB is the host setting memory_reserve_mb (flk 0.18.0):
	// memory kept for the host itself. nil when unset or from an older flk.
	ReserveMB *int `json:"reserve_mb"`
}

// SetupRecord is what root's setup-host.sh found when it checked its own
// work (/etc/flk/setup.json): who it set flk up for, when, and a result
// per part (ufw, firewalld, docker, sudoers).
type SetupRecord struct {
	User    string                `json:"user"`
	At      string                `json:"at"`
	Version string                `json:"version"`
	Checks  map[string]SetupCheck `json:"checks"`
}

type SetupCheck struct {
	Status string `json:"status"` // pass, warn, fail, skip
	Detail string `json:"detail"`
}

// PortsList is `flk ports list --json`.
type PortsList struct {
	HelperInstalled bool   `json:"helper_installed"`
	PerAddress      *bool  `json:"per_address"` // the helper supports bind
	MinPort         int    `json:"min_port"`
	HostAddress     string `json:"host_address"`
	PortTable
}

// Status is `flk -a APP status --json`.
type Status struct {
	App struct {
		Name       string   `json:"name"`
		Release    *Release `json:"release"`
		Home       string   `json:"home"`
		ConfigPath string   `json:"config_path"`
	} `json:"app"`
	Machines []Machine `json:"machines"`
	// SSHMounts are this app's mounted directories (flk 0.5.0); nil from an
	// older flk.
	SSHMounts []SSHMount `json:"ssh_mounts"`
}

// Secret is a row of `flk -a APP secrets list --json` (never the value).
type Secret struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

// MachineRecord is `flk -a APP machine status ID`.
type MachineRecord struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	App          string        `json:"app"`
	TapIndex     int           `json:"tap_index"`
	IP           string        `json:"ip"`
	MAC          string        `json:"mac"`
	Release      int           `json:"release"`
	Config       MachineConfig `json:"config"`
	CreatedAt    string        `json:"created_at"`
	UpdatedAt    string        `json:"updated_at"`
	StartedAt    string        `json:"started_at"`
	StoppedAt    string        `json:"stopped_at"`
	DesiredState string        `json:"desired_state"`
	State        string        `json:"state"`
}

type MachineConfig struct {
	CPUs         int               `json:"cpus"`
	MemoryMB     int               `json:"memory_mb"`
	Env          map[string]string `json:"env"`
	MountSpecs   []Mount           `json:"mount_specs"`
	InternalPort int               `json:"internal_port"`
	Ports        []MachinePort     `json:"ports"`
	KillTimeout  int               `json:"kill_timeout"`
	KernelArgs   string            `json:"kernel_args"`
	Stdin        string            `json:"stdin"`
	Restart      *Restart          `json:"restart"`
	Mounts       []Mount           `json:"mounts"`
	Checks       []Check           `json:"checks"`
	HugePages    string            `json:"huge_pages"`
	// InternalHosts is [flk] internal_hosts (flk ad960ec); nil from an older flk.
	InternalHosts *bool `json:"internal_hosts"`
	// OnHostStop is [flk] on_host_stop, "stop" or "suspend" (flk 0.11.0):
	// what happens to the machines when the host goes down. nil from an
	// older flk.
	OnHostStop *string `json:"on_host_stop"`
	// LogMaxMB is [flk] log_max_mb (flk 0.6.0): nil for the host's limit.
	LogMaxMB *float64 `json:"log_max_mb"`
}

// Check is a health check a machine must pass on deploy (flk 1d428f4),
// and again while it runs when it has an interval (flk 0.6.0).
type Check struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // tcp, http, log, exec, udp, disk
	GracePeriod int    `json:"grace_period"`
	Port        int    `json:"port"`
	Path        string `json:"path"`  // http: what to GET; disk: the directory
	Match       string `json:"match"` // log: the line to wait for
	// Interval is seconds between tries while the machine runs; nil for a
	// check only deploys run.
	Interval   *float64 `json:"interval"`
	Command    any      `json:"command"`     // exec: a line, or its words
	MaxPercent int      `json:"max_percent"` // disk: fails this full
}

// ConfigShow is `flk config show`: what flk understood of the app's config.
type ConfigShow struct {
	File string `json:"file"`
	// Parsed is the file as flk parsed it: every key it sets, also ones
	// flk doesn't read.
	Parsed        map[string]any `json:"parsed"`
	MachineConfig MachineConfig  `json:"machine_config"`
	Warnings      []string       `json:"warnings"`
	// ImageWarnings are the current release's (flk 8947c87): empty when
	// there are none, nil before a deploy or from an older flk.
	ImageWarnings []ImageWarning `json:"image_warnings"`
	// Preflight and BeforeRoll are [deploy]'s host commands: before the
	// build, and after it just before the first machine (flk after 0.8.0).
	Preflight  any `json:"preflight"`
	BeforeRoll any `json:"before_roll"`
	// LocalBefore and LocalAfter are [deploy]'s commands of the host flk
	// deploy is typed at, around the whole deploy (flk 14d3109).
	LocalBefore any `json:"local_before"`
	LocalAfter  any `json:"local_after"`
	// BeforeHostStop is [flk] before_host_stop (flk 0.17.0): the app's
	// answer to flk stop-all --check. nil when it has none.
	BeforeHostStop any `json:"before_host_stop"`
}

// Help is `flk help --all --json`: the command table.
type Help struct {
	Schema        int               `json:"schema"`
	Version       string            `json:"version"`
	StateDir      string            `json:"state_dir"`
	GlobalOptions []Option          `json:"global_options"`
	ExitCodes     map[string]string `json:"exit_codes"`
	Commands      []Command         `json:"commands"`
	Topics        map[string]string `json:"topics"`
	// ConfigKeys are the flk.toml keys this flk reads; nil from an older one.
	ConfigKeys []ConfigKey `json:"config_keys"`
	// HostKeys are host.toml's keys with their types (flk 5e9745d); nil
	// from an older flk.
	HostKeys []HostKey `json:"host_keys"`
}

// HostKey is one host.toml key: Type is string, number, list or table;
// Settable, whether flk config set writes it (a table it doesn't).
type HostKey struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Settable bool     `json:"settable"`
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
}

// ConfigKey is one flk.toml key: Key is its whole path
// ("checks.NAME.interval"), Type flk's word for the value.
type ConfigKey struct {
	Key     string `json:"key"`
	Table   string `json:"table"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Default any    `json:"default"`
	Doc     string `json:"doc"`
	// FlkOnly: fly.toml has no such key. Read false: a fly.toml key flk
	// accepts and doesn't use (nil from a flk that doesn't say).
	FlkOnly bool  `json:"flk_only"`
	Read    *bool `json:"read"`
}

type Command struct {
	Name              string    `json:"name"`
	Usage             string    `json:"usage"`
	Summary           string    `json:"summary"`
	Args              string    `json:"args"`
	Aliases           []string  `json:"aliases"`
	Options           []Option  `json:"options"`
	JSON              bool      `json:"json"`
	Blocks            string    `json:"blocks"`
	Notes             []string  `json:"notes"`
	DefaultSubcommand string    `json:"default_subcommand"`
	Subcommands       []Command `json:"subcommands"`
}

// Find is this flk's command by path ("config", "set"), or nil.
func (h Help) Find(path ...string) *Command {
	cmds := h.Commands
	var c *Command
	for _, name := range path {
		c = nil
		for i := range cmds {
			if cmds[i].Name == name {
				c = &cmds[i]
				break
			}
		}
		if c == nil {
			return nil
		}
		cmds = c.Subcommands
	}
	return c
}

// HasCommand reports whether this flk has a command (by path: "start").
func (h Help) HasCommand(path ...string) bool { return h.Find(path...) != nil }

// HostConfig is `flk config show --host` (flk 21ffec9): host.toml's
// settings as flk parses them; Settings is empty when File doesn't exist.
type HostConfig struct {
	File     string         `json:"file"`
	Settings map[string]any `json:"settings"`
}

// Value is a setting as text ("" when unset): a list's items joined by
// ", ".
func (h HostConfig) Value(key string) string {
	return settingText(h.Settings[key])
}

// Count is how many values a setting has (a list's length; else 0 or 1).
func (h HostConfig) Count(key string) int {
	switch v := h.Settings[key].(type) {
	case nil:
		return 0
	case []any:
		return len(v)
	}
	return 1
}

func settingText(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		var parts []string
		for _, x := range v {
			parts = append(parts, settingText(x))
		}
		return strings.Join(parts, ", ")
	}
	return fmt.Sprint(v)
}

// HasOption reports whether this flk's command (by path: "volumes",
// "create") takes an option (its long switch: "--owner"). Newer flks add
// options; lazyflk offers them only where flk lists them.
func (h Help) HasOption(path []string, long string) bool {
	cmds := h.Commands
	var c *Command
	for _, name := range path {
		c = nil
		for i := range cmds {
			if cmds[i].Name == name {
				c = &cmds[i]
				break
			}
		}
		if c == nil {
			return false
		}
		cmds = c.Subcommands
	}
	if c == nil {
		return false
	}
	for _, o := range c.Options {
		for _, s := range o.Switches {
			if s == long || strings.HasPrefix(s, long+" ") || strings.HasPrefix(s, long+"=") {
				return true
			}
		}
	}
	return false
}

type Option struct {
	Switches    []string `json:"switches"`
	Description string   `json:"description"`
}

// Backup is a row of `flk -a APP volumes backups --json`, newest first.
type Backup struct {
	File      string  `json:"file"`
	Path      string  `json:"path"`
	CreatedAt string  `json:"created_at"`
	BytesUsed int64   `json:"bytes_used"`
	Volume    string  `json:"volume"` // the volume's name
	App       string  `json:"app"`
	VolumeID  string  `json:"volume_id"`
	SizeGB    int     `json:"size_gb"`
	Source    string  `json:"source"`
	Machine   string  `json:"machine"`
	Release   int     `json:"release"`
	Mode      string  `json:"mode"`  // stop, live, pause, offline
	Check     string  `json:"check"` // clean, repaired, errors, unchecked
	Journal   bool    `json:"journal_replayed"`
	Seconds   float64 `json:"seconds"`
	// WindowSeconds is how long the machine was stopped, paused or (live)
	// being copied, where Seconds is the whole backup (flk 0.12.0). Nil
	// from an older flk, and where flk didn't measure one.
	WindowSeconds *float64 `json:"window_seconds"`
	// TrimmedBytes is what the machine gave back to the host just before
	// the copy, on a volume mounted with discard (flk 0.13.0); nil else.
	TrimmedBytes *int64 `json:"trimmed_bytes"`
	// flk volumes verify (flk 4ff9e9b); empty until it's been verified
	Verify       string `json:"verify"` // clean, errors, hook_failed
	VerifiedAt   string `json:"verified_at"`
	VerifyDetail string `json:"verify_detail"`
	// a backup a deploy took before rolling (flk 3f618a4): Reason
	// "before_deploy", Release the release the machine left, ForRelease
	// the one being deployed
	Reason     string `json:"reason"`
	ForRelease int    `json:"for_release"`
	// copies elsewhere (flk a04fcc6): one per destination, latest attempt
	Copies []BackupCopy `json:"copies"`
	// CheckedAt is when a later `volumes backup --if-changed` found nothing
	// new since this backup (flk after 0.8.0): it is current as of then.
	CheckedAt     string `json:"checked_at"`
	CheckedDetail string `json:"checked_detail"`
	// KeptAs is why the backup stays (flk 0.10.0): last, daily, weekly.
	// Empty (not nil): it goes at the next backup. Nil from an older flk.
	KeptAs []string `json:"kept_as"`
}

// BackupCopy is a backup's copy at one destination (backup_copy_to or
// volumes copy --dest).
type BackupCopy struct {
	To      string  `json:"to"` // a local dir, or HOST:DIR
	At      string  `json:"at"`
	OK      bool    `json:"ok"`
	Seconds float64 `json:"seconds"`
	Error   string  `json:"error"`
	// PrunedAt is when flk found the copy gone from To (pruned there by
	// backup_copy_keep; flk 56721dc): "" while it's there.
	PrunedAt string `json:"pruned_at"`
}

// Event is a line of `flk events --json` (flk c0a98f4, G7): something
// that happened to an app or machine. Machine is "" for app events
// (deploy.*, backup.copied); Release and Detail when there's one. A host
// event (host.problem, host.recovered; flk 0.7.0) has no App either, and
// its Detail is "ID: STATUS: label -> fix".
type Event struct {
	At      string `json:"at"` // UTC, milliseconds
	App     string `json:"app"`
	Machine string `json:"machine"`
	Type    string `json:"type"` // machine.started, deploy.failed, … (flk help --all, "Events")
	Release int    `json:"release"`
	Detail  string `json:"detail"`
	Log     string `json:"log"` // deploy.failed: the build's log file (flk R1)
	// Reason is why a machine stopped or started (stop, deploy, backup,
	// host, policy, …; flk after 0.8.0), Kernel what a boot ran (flk 0.7.0).
	Reason string `json:"reason"`
	Kernel string `json:"kernel"`
	// From is "snapshot" on a machine.resumed that went on from one (flk
	// 0.11.0); empty at the end of a backup's pause.
	From string `json:"from"`
	// Volume and File name a backup.* event's volume and backup file,
	// Why says what a backup.skipped found (flk after 0.8.0).
	Volume string `json:"volume"`
	File   string `json:"file"`
	Why    string `json:"why"`
	// On host.started (flk 0.15.0): Boot is true at a boot of the host,
	// false at a restart of flk's units, nil when flk couldn't tell;
	// BootedAt is when the host booted. On host.stopping: Shutdown is
	// true when the host is going down, false when only the units stop.
	// Machines is how many flk set out to start or stop.
	Boot     *bool  `json:"boot"`
	BootedAt string `json:"booted_at"`
	Shutdown *bool  `json:"shutdown"`
	Machines *int   `json:"machines"`
	// Raw is the line as flk printed it: every field, also those a newer
	// flk adds. Set by who reads the stream.
	Raw string `json:"-"`
}

// Host reports an event about the host itself, not an app.
func (e Event) Host() bool { return e.App == "" && strings.HasPrefix(e.Type, "host.") }

// FileEntry is a row of `flk files ls VOL:PATH --json` (flk ef6f865).
type FileEntry struct {
	Name  string `json:"name"`
	Type  string `json:"type"` // file, dir, symlink, other
	Size  int64  `json:"size"`
	UID   int    `json:"uid"`
	GID   int    `json:"gid"`
	Mode  string `json:"mode"`  // "0644"
	MTime string `json:"mtime"` // to the minute
}

// FilesArgs is a flk files read (ls, cat, cp out) of VOL:PATH in app,
// from a backup when backup isn't "".
func FilesArgs(app, sub, vol, path, backup string, rest ...string) []string {
	args := []string{"-a", app, "files", sub, vol + ":" + path}
	args = append(args, rest...)
	if backup != "" {
		args = append(args, "--backup", backup)
	}
	return args
}

// MachineStats is a row of `flk machine stats --all --json`. The live
// numbers are null when the machine isn't running.
type MachineStats struct {
	App        string   `json:"app"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	State      string   `json:"state"`
	PID        *int     `json:"pid"`
	CPUs       int      `json:"cpus"`
	MemoryMB   int      `json:"memory_mb"`
	CPUPercent *float64 `json:"cpu_percent"` // 100 = one host CPU
	RSSMB      *int     `json:"rss_mb"`
	UptimeS    *int     `json:"uptime_s"`
}

// Size is disk use: Bytes allocated (sparse-aware) and Apparent.
type Size struct {
	Bytes    int64 `json:"bytes"`
	Apparent int64 `json:"apparent"`
}

// DiskUse is `flk disk --json`: what flk keeps where.
type DiskUse struct {
	StateDir struct {
		Path string `json:"path"`
		Size
	} `json:"state_dir"`
	Apps   []AppDisk `json:"apps"`
	Totals struct {
		Images          Size `json:"images"`
		Rootfs          Size `json:"rootfs"`
		Volumes         Size `json:"volumes"`
		Logs            Size `json:"logs"`
		Snapshots       Size `json:"snapshots"` // suspended machines' memory (flk 0.11.0)
		ExternalVolumes Size `json:"external_volumes"`
	} `json:"totals"`
	Backups *struct {
		Dir string `json:"dir"`
		Size
		Apps map[string]BackupUse `json:"apps"`
	} `json:"backups"` // null without a backup_dir
	// EngineStore is the container engine's image store and what flk
	// images prune would free of it; Filesystems is where the state dir,
	// the backups and their copies live (both flk 0.14.0, nil before).
	EngineStore *EngineStore          `json:"engine_store"`
	Filesystems map[string]Filesystem `json:"filesystems"` // state_dir, backup_dir, backup_copy_to
}

// EngineStore is podman's (or docker's) image store. Estimate says how
// FreeableBytes was counted: "layers" (shared layers left out) or
// "sizes" (whole image sizes, an upper bound). At is when flk measured.
type EngineStore struct {
	Engine         string `json:"engine"`
	Path           string `json:"path"`
	Bytes          int64  `json:"bytes"`
	Images         int    `json:"images"`
	FreeableBytes  int64  `json:"freeable_bytes"`
	FreeableImages int    `json:"freeable_images"`
	Estimate       string `json:"estimate"`
	Prune          string `json:"prune"`
	At             string `json:"at"`
}

// Filesystem is where one of flk's directories lives. A remote copy
// destination has only Path and Remote.
type Filesystem struct {
	Path      string `json:"path"`
	Remote    any    `json:"remote"`
	Device    string `json:"device"`
	FSType    string `json:"fstype"`
	FreeBytes int64  `json:"free_bytes"`
	Reflink   *bool  `json:"reflink"`
}

// BackupUse is one app's backups; Volumes is per volume name (flk 4b26b65).
type BackupUse struct {
	Size
	Volumes map[string]struct {
		Size
		Count int `json:"count"`
	} `json:"volumes"`
}

// AppDisk is one app's use; Total is inside the state dir (external
// volumes aren't in it).
type AppDisk struct {
	App             string `json:"app"`
	Images          Size   `json:"images"`
	Rootfs          Size   `json:"rootfs"`
	Volumes         Size   `json:"volumes"`
	Logs            Size   `json:"logs"`
	Snapshots       Size   `json:"snapshots"`
	ExternalVolumes Size   `json:"external_volumes"`
	Total           Size   `json:"total"`
	// RestoreLeftovers: the images restores kept aside (flk 0.14.0).
	RestoreLeftovers struct {
		Size
		Count int `json:"count"`
	} `json:"restore_leftovers"`
}

// Image is a row of `flk images --json`, one per tag (two tags of one
// image share ID and size).
type Image struct {
	Repo      string `json:"repo"`
	Tag       string `json:"tag"`
	ID        string `json:"id"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt string `json:"created_at"`
	App       string `json:"app"`
	Release   *int   `json:"release"`
	Orphan    bool   `json:"orphan"`  // its app is gone (apps prune)
	Current   bool   `json:"current"` // the app's latest release
	InUse     bool   `json:"in_use"`  // a machine is on it
	Running   bool   `json:"running"` // a running machine is on it
}

// Shown is a port as flk's text output shows it: "tcp/25565", or
// "10.47.11.3:tcp/25565" when it's bound to one address.
func (p Port) Shown() string {
	if p.Bind != nil && *p.Bind != "" {
		return *p.Bind + ":" + p.Key
	}
	return p.Key
}

// StopAnswer is one app's answer to flk stop-all --check (flk 0.17.0):
// whether a stop of the host suits it now.
type StopAnswer struct {
	App      string   `json:"app"`
	Machines []string `json:"machines"` // its running machines
	Command  any      `json:"command"`  // [flk] before_host_stop; nil when it has none
	OK       *bool    `json:"ok"`       // nil: not asked
	Detail   string   `json:"detail"`   // the command's last line
}
