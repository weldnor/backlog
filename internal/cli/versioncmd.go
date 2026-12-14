package cli

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// Version is the release version, baked into every binary built from this
// source. Bump it in the same change as anything user-visible: it stamps the
// installed agent skills, and `backlog validate` compares that stamp with the
// running binary to tell people their skills are stale.
//
// A release pipeline may still override it with
// -ldflags "-X github.com/weldnor/backlog/internal/cli.Version=..."
var Version = "0.10.0"

// BuildInfo describes the binary that is running: the release version plus
// the source revision it was built from, when the toolchain recorded one.
type BuildInfo struct {
	Version  string `json:"version"`
	Commit   string `json:"commit,omitempty"`
	Time     string `json:"time,omitempty"`
	Modified bool   `json:"modified,omitempty"`
	Go       string `json:"go"`
}

// currentBuild reads the revision `go build` embeds in the binary on its own
// when it runs inside a git checkout, so no ldflags are needed for it. A
// binary built outside a checkout (for example `go install ...@latest`)
// carries no revision, and only the version is reported.
func currentBuild() BuildInfo {
	b := BuildInfo{Version: Version, Go: runtime.Version()}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return b
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			b.Commit = s.Value
		case "vcs.time":
			b.Time = s.Value
		case "vcs.modified":
			b.Modified = s.Value == "true"
		}
	}
	return b
}

// String is the one-line form: "backlog 0.5.0 (b1f63b1, 2026-12-14T10:00:00Z, modified)".
func (b BuildInfo) String() string {
	var extra []string
	if b.Commit != "" {
		c := b.Commit
		if len(c) > 12 {
			c = c[:12]
		}
		extra = append(extra, c)
	}
	if b.Time != "" {
		extra = append(extra, b.Time)
	}
	if b.Modified {
		extra = append(extra, "modified")
	}
	s := "backlog " + b.Version
	if len(extra) > 0 {
		s += " (" + strings.Join(extra, ", ") + ")"
	}
	return s
}

func runVersion(env Env, args []string) error {
	fs := newFlagSet("version")
	asJSON := fs.Bool("json", false, "print the version and build details as JSON")
	short := fs.Bool("short", false, "print only the version number")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return usagef("unexpected argument %q", fs.Arg(0))
	}

	b := currentBuild()
	switch {
	case *asJSON:
		return writeJSON(env.Stdout, b)
	case *short:
		fmt.Fprintln(env.Stdout, b.Version)
	default:
		fmt.Fprintln(env.Stdout, b)
	}
	return nil
}
