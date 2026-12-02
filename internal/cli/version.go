package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

// Build-time metadata set via -ldflags.
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

// BuildInfo describes the compiled MOSR binary version and environment metadata.
type BuildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	GoVersion string `json:"go_version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// CurrentBuildInfo returns build metadata merged with Go module/VCS debug info when available.
func CurrentBuildInfo() BuildInfo {
	info := BuildInfo{
		Version:   Version,
		Commit:    Commit,
		BuildDate: BuildDate,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}

	if bi, ok := debug.ReadBuildInfo(); ok {
		if info.Version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			info.Version = bi.Main.Version
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if info.Commit == "none" && s.Value != "" {
					rev := s.Value
					if len(rev) > 7 {
						rev = rev[:7]
					}
					info.Commit = rev
				}
			case "vcs.time":
				if info.BuildDate == "unknown" && s.Value != "" {
					info.BuildDate = s.Value
				}
			}
		}
	}

	return info
}

// FormatVersion formats BuildInfo into a concise single-line version string.
func FormatVersion(info BuildInfo) string {
	var meta []string
	if info.Commit != "" && info.Commit != "none" {
		meta = append(meta, "commit "+info.Commit)
	}
	if info.BuildDate != "" && info.BuildDate != "unknown" {
		meta = append(meta, "built "+info.BuildDate)
	}
	if len(meta) == 0 {
		return info.Version
	}
	return fmt.Sprintf("%s (%s)", info.Version, strings.Join(meta, ", "))
}

func newVersionCmd(stdout io.Writer) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print MOSR version and build metadata",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			info := CurrentBuildInfo()
			if asJSON {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(info)
			}
			_, err := fmt.Fprintf(stdout, "mosr %s\n", FormatVersion(info))
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print version metadata as JSON")
	return cmd
}
