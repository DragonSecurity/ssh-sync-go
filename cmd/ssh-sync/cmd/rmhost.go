package cmd

import (
	"fmt"

	"github.com/DragonSecurity/ssh-sync-go/internal/hosts"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var rmName string

func init() {
	c := &cobra.Command{
		Use:   "rm-host",
		Short: "Remove a Host entry from ~/.ssh/ssh_sync.conf",
		RunE: func(cmd *cobra.Command, args []string) error {
			if rmName == "" {
				return fmt.Errorf("--name is required")
			}
			list, err := hosts.Load(store.ManagedConfigPath())
			if err != nil {
				return err
			}
			before := len(list)
			list = hosts.Remove(list, rmName)
			if len(list) == before {
				fmt.Println("Nothing removed — host not found.")
				return nil
			}
			if err := hosts.Save(store.ManagedConfigPath(), list); err != nil {
				return err
			}
			fmt.Printf("Removed host %q\n", rmName)
			return nil
		},
	}
	c.Flags().StringVar(&rmName, "name", "", "Host alias to remove")
	rootCmd.AddCommand(c)
}
