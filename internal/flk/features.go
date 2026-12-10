package flk

import "fmt"

// Feature is something flk added after lazyflk's first version: a command
// (by path) or one of its options. lazyflk offers it only where this
// flk's own table (help --all --json) lists it, and otherwise says which
// flk brings it. Since is from flk's CHANGELOG.md.
type Feature struct {
	Path   []string
	Option string // its long switch, or "" for the command itself
	Since  string // the flk version it came with; "" while it is unreleased
}

const (
	FeatExtend         = "machine extend"
	FeatSSHMount       = "ssh mount"
	FeatCheck          = "check"
	FeatBootLog        = "logs --boot"
	FeatHostCheck      = "check --host"
	FeatRestoreFromApp = "volumes restore --from-app"
	FeatBackupIfNew    = "volumes backup --if-changed"
	FeatNoBeforeRoll   = "deploy --no-before-roll"
	FeatNoLocalHooks   = "deploy --no-local-hooks"
	FeatSuspend        = "machine suspend"
	FeatColdStart      = "machine start --cold"
	FeatKeepDaily      = "volumes backup --keep-daily"
)

var features = map[string]Feature{
	FeatExtend:         {Path: []string{"machine", "extend"}, Since: "0.4.0"},
	FeatSSHMount:       {Path: []string{"ssh", "mount"}, Since: "0.5.0"},
	FeatCheck:          {Path: []string{"check"}, Since: "0.6.0"},
	FeatBootLog:        {Path: []string{"logs"}, Option: "--boot", Since: "0.6.0"},
	FeatHostCheck:      {Path: []string{"check"}, Option: "--host", Since: "0.7.0"},
	FeatRestoreFromApp: {Path: []string{"volumes", "restore"}, Option: "--from-app", Since: "0.9.0"},
	FeatBackupIfNew:    {Path: []string{"volumes", "backup"}, Option: "--if-changed", Since: "0.9.0"},
	FeatNoBeforeRoll:   {Path: []string{"deploy"}, Option: "--no-before-roll", Since: "0.9.0"},
	FeatNoLocalHooks:   {Path: []string{"deploy"}, Option: "--no-local-hooks", Since: "0.9.0"},
	FeatSuspend:        {Path: []string{"machine", "suspend"}, Since: "0.11.0"},
	FeatColdStart:      {Path: []string{"machine", "start"}, Option: "--cold", Since: "0.11.0"},
	FeatKeepDaily:      {Path: []string{"volumes", "backup"}, Option: "--keep-daily", Since: "0.10.0"},
}

// lastRelease is the newest flk release when the features above were
// listed: one without a Since came after it.
const lastRelease = "0.11.0"

// Has reports whether this flk has a feature (one of the Feat names).
func (h Help) Has(name string) bool {
	f, ok := features[name]
	if !ok {
		return false
	}
	if f.Option == "" {
		return h.HasCommand(f.Path...)
	}
	return h.HasOption(f.Path, f.Option)
}

// Needs is "" when this flk has the feature, and otherwise the reason to
// show where lazyflk would have offered it: "needs flk 0.6.0 or later
// (this is 0.4.0)".
func (h Help) Needs(name string) string {
	if h.Has(name) {
		return ""
	}
	f := features[name]
	need := "needs a flk newer than " + lastRelease
	if f.Since != "" {
		need = "needs flk " + f.Since + " or later"
	}
	if h.Version == "" {
		return need
	}
	return fmt.Sprintf("%s (this is %s)", need, h.Version)
}
