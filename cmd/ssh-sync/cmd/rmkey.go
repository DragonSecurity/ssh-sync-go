package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var rmKeyName string

func init() {
	c := &cobra.Command{
		Use:   "rm-key",
		Short: "Delete a key pair from ~/.ssh (private and .pub)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if rmKeyName == "" {
				return fmt.Errorf("--name is required")
			}
			priv := filepath.Join(store.SSHDir(), rmKeyName)
			pub := priv + ".pub"
			_ = os.Remove(priv)
			_ = os.Remove(pub)
			fmt.Printf("Removed %s and %s (if they existed)\n", priv, pub)
			return nil
		},
	}
	c.Flags().StringVar(&rmKeyName, "name", "", "Key filename (without .pub)")
	rootCmd.AddCommand(c)
}
