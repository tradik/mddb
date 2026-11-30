package main

import (
	"bytes"
	"runtime/debug"
	"testing"
)

// OPS-019: the release workflow passes -X main.Version and there was no
// main.Version for it to write to, so every released binary reported the
// hardcoded 1.0.0. Self-update makes that a correctness problem: a binary that
// cannot say which version it is cannot tell whether a newer one exists.

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v2.12.0", "v2.11.4", 1},
		{"v2.11.4", "v2.12.0", -1},
		{"v2.12.0", "v2.12.0", 0},
		// The "v" is optional on either side; releases carry it, the mddbd
		// constant does not.
		{"2.12.0", "v2.12.0", 0},
		{"v2.12.0", "2.11.4", 1},
		// Component-wise, not lexicographic: "10" > "9".
		{"v2.10.0", "v2.9.9", 1},
		{"v3.0.0", "v2.99.99", 1},
		{"v2.12.1", "v2.12.0", 1},
		// A release outranks its own pre-releases.
		{"v2.12.0", "v2.12.0-rc1", 1},
		{"v2.12.0-rc1", "v2.12.0", -1},
		{"v2.12.0-rc2", "v2.12.0-rc1", 1},
		{"v2.12.0-rc1", "v2.12.0-rc2", -1},
		{"v2.12.0-rc1", "v2.12.0-rc1", 0},
		// Build metadata is treated like a pre-release suffix; it never makes
		// a version newer than the release it was built from.
		{"v2.12.0+build1", "v2.12.0", -1},
	}

	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// An unparseable version must not be able to stop an update check — it should
// compare as something, not panic or error out.
func TestCompareVersionsSurvivesNonsense(t *testing.T) {
	for _, c := range [][2]string{
		{"", "v2.12.0"},
		{"not-a-version", "v2.12.0"},
		{"v2.x.0", "v2.0.0"},
		{"v2", "v2.0.0"},
		{"v2.12.0.1", "v2.12.0"},
		{"", ""},
	} {
		_ = CompareVersions(c[0], c[1])
	}
}

func TestCurrentVersionFallsBackToDev(t *testing.T) {
	original := Version
	defer func() { Version = original }()

	Version = ""
	// In `go test` the build info main version is "" or "(devel)", so this
	// exercises the last fallback.
	if got := CurrentVersion(); got == "" {
		t.Error("CurrentVersion returned an empty string")
	}
}

func TestCurrentVersionPrefersTheInjectedValue(t *testing.T) {
	original := Version
	defer func() { Version = original }()

	Version = "v2.12.0"
	if got := CurrentVersion(); got != "v2.12.0" {
		t.Errorf("got %q, want the injected version", got)
	}
	if IsDevelopmentBuild() {
		t.Error("an injected version should not read as a development build")
	}
}

func TestIsDevelopmentBuild(t *testing.T) {
	original := Version
	defer func() { Version = original }()

	Version = devVersion
	if !IsDevelopmentBuild() {
		t.Error("the dev sentinel should read as a development build")
	}
}

func TestSplitVersion(t *testing.T) {
	nums, pre := splitVersion("v2.12.0-rc1")
	if nums != [3]int{2, 12, 0} || pre != "rc1" {
		t.Errorf("got %v %q", nums, pre)
	}
	nums, pre = splitVersion("  1.2.3  ")
	if nums != [3]int{1, 2, 3} || pre != "" {
		t.Errorf("whitespace was not trimmed: %v %q", nums, pre)
	}
}

// #467: a local build said only "dev", so two different builds looked the
// same in a report. These drive the pure functions with made-up build info,
// so no binary has to be built.

// vcsInfo is build info as `go build` records it in a git checkout.
func vcsInfo(mainVersion, revision, modified string) *debug.BuildInfo {
	info := &debug.BuildInfo{Main: debug.Module{Path: "mddb-cli", Version: mainVersion}}
	if revision != "" {
		info.Settings = append(info.Settings, debug.BuildSetting{Key: "vcs.revision", Value: revision})
	}
	if modified != "" {
		info.Settings = append(info.Settings, debug.BuildSetting{Key: "vcs.modified", Value: modified})
	}
	return info
}

func TestDescribeBuild(t *testing.T) {
	const rev = "c87c340b9f0d48f0ba3cb7faf4e702d90e444965"
	cases := []struct {
		name            string
		version, commit string
		info            *debug.BuildInfo
		want            string
	}{
		{"nothing known at all", "", "", nil, "dev"},
		{"build info without a VCS stamp", "", "", vcsInfo("(devel)", "", ""), "dev"},
		{"plain go build in a clean checkout", "", "", vcsInfo("(devel)", rev, "false"), "dev (commit c87c340b9f0d)"},
		{"plain go build with local changes", "", "", vcsInfo("(devel)", rev, "true"), "dev (commit c87c340b9f0d-dirty)"},
		{"a revision shorter than the cut", "", "", vcsInfo("", "abc1234", ""), "dev (commit abc1234)"},
		{"go install pkg@version", "", "", vcsInfo("v2.19.13", "", ""), "v2.19.13"},
		// The release workflow injects only the version; the checkout it
		// builds in adds the commit. The first token stays the release.
		{"release build", "v2.19.13", "", vcsInfo("(devel)", rev, "false"), "v2.19.13 (commit c87c340b9f0d)"},
		{"release build without a VCS stamp", "v2.19.13", "", nil, "v2.19.13"},
		// make build injects both; the injected commit wins over the stamp.
		{"make build", "2.19.13", "c87c340b9f0d-dirty", vcsInfo("(devel)", rev, "false"), "2.19.13 (commit c87c340b9f0d-dirty)"},
		{"injected commit, no build info", "", "abc1234", nil, "dev (commit abc1234)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := describeBuild(c.version, c.commit, c.info); got != c.want {
				t.Errorf("describeBuild(%q, %q) = %q, want %q", c.version, c.commit, got, c.want)
			}
		})
	}
}

// The version token is what self-update compares and what the User-Agent
// carries, so the commit must never leak into it.
func TestReleaseVersionCarriesNoCommit(t *testing.T) {
	info := vcsInfo("(devel)", "c87c340b9f0d48f0", "true")
	if got := releaseVersion("", info); got != devVersion {
		t.Errorf("releaseVersion = %q, want %q", got, devVersion)
	}
	if got := releaseVersion("v2.19.13", info); got != "v2.19.13" {
		t.Errorf("releaseVersion = %q, want the injected version", got)
	}
}

// stubBuildInfo replaces readBuildInfo for one test.
func stubBuildInfo(t *testing.T, info *debug.BuildInfo, ok bool) {
	t.Helper()
	original := readBuildInfo
	t.Cleanup(func() { readBuildInfo = original })
	readBuildInfo = func() (*debug.BuildInfo, bool) { return info, ok }
}

func TestVersionLineReadsTheBinarysBuildInfo(t *testing.T) {
	originalVersion, originalCommit := Version, Commit
	defer func() { Version, Commit = originalVersion, originalCommit }()
	Version, Commit = "", ""

	stubBuildInfo(t, vcsInfo("(devel)", "0123456789abcdef", "false"), true)
	if got := VersionLine(); got != "dev (commit 0123456789ab)" {
		t.Errorf("VersionLine = %q", got)
	}
	if !IsDevelopmentBuild() {
		t.Error("a build with only a VCS stamp is still a development build")
	}

	// ReadBuildInfo reports nothing in a binary built without module support.
	stubBuildInfo(t, &debug.BuildInfo{}, false)
	if got := VersionLine(); got != devVersion {
		t.Errorf("VersionLine without build info = %q, want %q", got, devVersion)
	}
}

func TestRootCommandPrintsTheVersionLine(t *testing.T) {
	originalVersion, originalCommit := Version, Commit
	defer func() { Version, Commit = originalVersion, originalCommit }()
	Version, Commit = "v2.19.13", "abc1234"

	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--version"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "mddb-cli version v2.19.13 (commit abc1234)\n" {
		t.Errorf("--version printed %q", got)
	}
}
