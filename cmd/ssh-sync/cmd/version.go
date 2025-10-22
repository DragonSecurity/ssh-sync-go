package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"text/tabwriter"

	"github.com/DragonSecurity/ssh-sync-go/internal/buildinfo"
	"github.com/spf13/cobra"
)

var (
	versionJSON  bool
	versionShort bool
)

func init() {
	c := &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		RunE: func(cmd *cobra.Command, args []string) error {
			if versionShort {
				fmt.Println(buildinfo.Version)
				return nil
			}
			info := map[string]string{
				"version": buildinfo.Version,
				"commit":  first8(buildinfo.Commit),
				"date":    buildinfo.Date,
				"go":      runtime.Version(),
				"os":      runtime.GOOS,
				"arch":    runtime.GOARCH,
			}
			if versionJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(info)
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintf(w, "Version:\t%s\n", info["version"])
			fmt.Fprintf(w, "Commit:\t%s\n", info["commit"])
			fmt.Fprintf(w, "Date:\t%s\n", info["date"])
			fmt.Fprintf(w, "Go:\t%s\n", info["go"])
			fmt.Fprintf(w, "OS/Arch:\t%s/%s\n", info["os"], info["arch"])
			_ = w.Flush()
			return nil
		},
	}
	c.Flags().BoolVar(&versionJSON, "json", false, "output JSON")
	c.Flags().BoolVar(&versionShort, "short", false, "print version only")
	rootCmd.AddCommand(c)
}

func first8(s string) string {
	if len(s) >= 8 {
		return s[:8]
	}
	return s
}
