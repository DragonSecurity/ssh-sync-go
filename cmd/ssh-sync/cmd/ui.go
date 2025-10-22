package cmd

import (
	"github.com/DragonSecurity/ssh-sync-go/internal/ui"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "ui",
		Short: "Launch the ssh-sync terminal UI",
		RunE: func(cmd *cobra.Command, args []string) error {
			return ui.Run()
		},
	})
}
