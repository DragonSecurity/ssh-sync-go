package cmd

import (
	"fmt"
	"os"

	"github.com/DragonSecurity/ssh-sync-go/internal/buildinfo"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "ssh-sync",
	Short: "Encrypted SSH config & keys sync (Go + age + git)",
}

func Execute() {
	rootCmd.Version = buildinfo.Version
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
