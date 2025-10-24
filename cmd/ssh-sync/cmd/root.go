package cmd

import (
	"fmt"
	"os"

	"github.com/DragonSecurity/ssh-sync-go/internal/buildinfo"
	"github.com/spf13/cobra"
)

var (
	branchFlag string
)

func currentBranch() string {
	if branchFlag != "" {
		return branchFlag
	}
	if v := os.Getenv("SSH_SYNC_BRANCH"); v != "" {
		return v
	}
	return "main"
}

var rootCmd = &cobra.Command{
	Use:   "ssh-sync",
	Short: "Encrypted SSH config & keys sync (Go + age + git)",
}

func Execute() {
	rootCmd.Version = buildinfo.Version
	// Disable Cobra's default completion if you added a custom one elsewhere.
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&branchFlag, "branch", "b", "", "Git branch to use (default: main; or SSH_SYNC_BRANCH)")
}
