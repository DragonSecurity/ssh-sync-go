package cmd

import (
	"fmt"
	"runtime"

	"github.com/DragonSecurity/ssh-sync-go/internal/buildinfo"
	"github.com/DragonSecurity/ssh-sync-go/internal/selfupdate"
	"github.com/spf13/cobra"
)

var (
	updateToVersion string
	updateRepoOwner string
	updateRepoName  string
)

func init() {
	c := &cobra.Command{
		Use:   "self-update",
		Short: "Update ssh-sync from GitHub Releases",
		Long:  "Downloads the latest (or specified) release asset for your OS/arch, verifies SHA256, and installs it.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := selfupdate.Config{
				Owner: updateRepoOwner,
				Repo:  updateRepoName,
			}
			installedPath, newVer, updated, err := cfg.Update(buildinfo.Version, updateToVersion)
			if err != nil {
				return err
			}
			if runtime.GOOS == "windows" && !updated {
				fmt.Printf("Downloaded %s (zip). Please extract and place ssh-sync.exe in your PATH.\n", installedPath)
				return nil
			}
			if !updated {
				fmt.Printf("Already up to date (v%s).\n", newVer)
				return nil
			}
			fmt.Printf("Updated ssh-sync to v%s at %s\n", newVer, installedPath)
			return nil
		},
	}
	c.Flags().StringVar(&updateToVersion, "to", "latest", "Version to install (e.g. 1.2.3 or 'latest')")
	c.Flags().StringVar(&updateRepoOwner, "owner", "DragonSecurity", "GitHub org/user that owns the releases")
	c.Flags().StringVar(&updateRepoName, "repo", "ssh-sync-go", "GitHub repo name containing releases")
	rootCmd.AddCommand(c)
}
