package main

import (
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
)

// Version is the release this binary was built from.
//
// OPS-019: the release workflow already passes
// `-ldflags "-X main.Version=${VERSION}"`, and there was no `main.Version` for
// it to write to — Go's linker ignores `-X` for a symbol that does not exist,
// silently. So every released binary reported the `1.0.0` that was hardcoded
// into the command definition, no matter which release it came from. Nothing
// caught it because nothing compared the two.
//
// Self-update makes that a correctness problem rather than a cosmetic one: a
// binary that cannot say which version it is cannot tell whether a newer one
// exists.
var Version = ""

// Commit is the revision this binary was built from, as
// `-ldflags "-X main.Commit=..."` sets it (`make build` passes
// `git describe --always --dirty`). Empty means: use the VCS stamp Go records
// when it builds inside a git checkout (#467).
var Commit = ""

// devVersion is what a binary built outside the release pipeline reports.
const devVersion = "dev"

// shortRevisionLength is how much of a VCS revision --version shows; twelve
// hex digits stay unambiguous in a repository of this size.
const shortRevisionLength = 12

// readBuildInfo is debug.ReadBuildInfo; a test replaces it.
var readBuildInfo = debug.ReadBuildInfo

// buildInfo is this binary's build info, or nil when Go recorded none.
func buildInfo() *debug.BuildInfo {
	if info, ok := readBuildInfo(); ok {
		return info
	}
	return nil
}

// CurrentVersion reports this binary's version: one token, no commit, because
// self-update compares it and the User-Agent carries it.
func CurrentVersion() string {
	return releaseVersion(Version, buildInfo())
}

// VersionLine is what `mddb-cli --version` prints after "mddb-cli version":
// the version, then the commit in parentheses when one is known (#467).
func VersionLine() string {
	return describeBuild(Version, Commit, buildInfo())
}

// releaseVersion picks the version from three sources, in descending order of
// trust: the linker-injected value, the module version Go records for
// `go install pkg@version`, and finally "dev". info may be nil.
func releaseVersion(injected string, info *debug.BuildInfo) string {
	if injected != "" {
		return injected
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return devVersion
}

// buildCommit picks the commit: the linker-injected value, else the VCS stamp
// shortened and marked "-dirty" when the tree had local changes — the same
// shape `git describe --always --dirty` gives. "" when neither is known.
func buildCommit(injected string, info *debug.BuildInfo) string {
	if injected != "" || info == nil {
		return injected
	}
	var revision, modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	if revision == "" {
		return ""
	}
	if len(revision) > shortRevisionLength {
		revision = revision[:shortRevisionLength]
	}
	if modified == "true" {
		revision += "-dirty"
	}
	return revision
}

// describeBuild renders the version line. The version stays the first token,
// as before #467, so scripts that read it keep working; the commit follows in
// parentheses only when known, so "dev" alone means nothing was recorded.
func describeBuild(version, commit string, info *debug.BuildInfo) string {
	line := releaseVersion(version, info)
	if c := buildCommit(commit, info); c != "" {
		line += " (commit " + c + ")"
	}
	return line
}

// IsDevelopmentBuild reports whether this binary came from outside a release.
//
// Self-update refuses on one: there is no release to compare against, and
// replacing a locally built binary with a published one would throw away
// whatever the developer was testing.
func IsDevelopmentBuild() bool {
	return CurrentVersion() == devVersion
}

// CompareVersions orders two semantic versions, returning -1, 0 or 1.
//
// A leading "v" is optional on either side, and pre-release suffixes are
// compared as strings after the numeric parts — enough to keep 2.12.0-rc1
// below 2.12.0, which is the only pre-release ordering this project produces.
// A component that is not a number sorts as zero rather than failing: an
// unparseable version must not be able to stop an update check.
func CompareVersions(a, b string) int {
	an, apre := splitVersion(a)
	bn, bpre := splitVersion(b)

	for i := 0; i < 3; i++ {
		if an[i] != bn[i] {
			if an[i] < bn[i] {
				return -1
			}
			return 1
		}
	}

	// Equal numerically. A release outranks its own pre-releases.
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	case apre < bpre:
		return -1
	default:
		return 1
	}
}

// splitVersion parses "v2.12.0-rc1" into [2 12 0] and "rc1".
func splitVersion(v string) ([3]int, string) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")

	var pre string
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		pre = v[i+1:]
		v = v[:i]
	}

	var out [3]int
	// SplitN caps the result at three, so every index is in range.
	for i, part := range strings.SplitN(v, ".", 3) {
		n, err := strconv.Atoi(part)
		if err != nil {
			continue
		}
		out[i] = n
	}
	return out, pre
}

// realpath resolves symlinks in a path.
//
// Separate so a test can drive the symlink case without creating one, and
// because `os.Executable` returning a symlink is common enough — a binary in
// /usr/local/bin linked from ~/bin — that replacing the link instead of the
// target would be a quiet no-op.
func realpath(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
