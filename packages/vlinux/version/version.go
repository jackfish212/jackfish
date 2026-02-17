package version

import (
	"fmt"
	"runtime"
	"time"
)

// Build information. These variables are set via ldflags at build time.
//
// Example:
//
//	go build -ldflags "-X github.com/jackfish212/jackfish/vlinux/version.version=1.0.0 \
//	  -X github.com/jackfish212/jackfish/vlinux/version.buildDate=2024-01-15"
var (
	// version is the semantic version of the build
	version = "dev"

	// buildDate is the date the binary was built
	buildDate = ""

	// gitCommit is the git commit hash
	gitCommit = ""
)

// VersionInfo holds version and build information
type VersionInfo struct {
	Version   string
	BuildDate string
	GitCommit string
	GoVersion string
	Platform  string
}

// GetVersion returns the current version info
func GetVersion() VersionInfo {
	buildDateVal := buildDate
	if buildDateVal == "" {
		buildDateVal = time.Now().Format("2006-01-02")
	}

	return VersionInfo{
		Version:   version,
		BuildDate: buildDateVal,
		GitCommit: gitCommit,
		GoVersion: runtime.Version(),
		Platform:  fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
	}
}

// ProcVersion returns the content for /proc/version in Linux format
// Example: Linux version 5.15.0 (user@host) (gcc version 11.2.0) #1 SMP Feb 17 2026
func (v VersionInfo) ProcVersion() string {
	commit := v.GitCommit
	if commit != "" && len(commit) > 8 {
		commit = commit[:8]
	}
	if commit != "" {
		commit = " (" + commit + ")"
	}

	return fmt.Sprintf("Jack-Fish version %s%s (Go %s) #1 %s",
		v.Version, commit, v.GoVersion, v.BuildDate)
}

// Uname returns system information for uname command
func (v VersionInfo) Uname() UnameInfo {
	return UnameInfo{
		SysName:  "Jack-Fish",
		NodeName: "vos",
		Release:  v.Version,
		Version:  v.BuildDate,
		Machine:  runtime.GOARCH,
	}
}

// UnameInfo holds system information similar to struct utsname
type UnameInfo struct {
	SysName  string // Operating system name (e.g., "Linux")
	NodeName string // Network node hostname
	Release  string // Operating system release (e.g., "5.15.0")
	Version  string // Operating system version
	Machine  string // Hardware identifier (e.g., "x86_64")
}
