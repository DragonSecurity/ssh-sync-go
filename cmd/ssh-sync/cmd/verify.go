package cmd

import (
	"crypto/sha256"
	"fmt"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

func runVerify(cmd *cobra.Command, args []string) error {
	if err := store.EnsureRepo(); err != nil {
		return err
	}
	plain, err := ageutil.Decrypt(store.BundleEncPath(), store.AgeIdentityPath())
	if err != nil {
		return fmt.Errorf("decrypt: %w", err)
	}
	files, err := store.ReadBundle(plain)
	if err != nil {
		return err
	}
	fmt.Println("Contents of bundle:")
	for _, f := range files {
		fmt.Printf("%x  %s (%d bytes)\n", sha256.Sum256(f.Data), f.Name, len(f.Data))
	}
	return nil
}

func init() {
	c := &cobra.Command{
		Use:   "verify",
		Short: "Decrypt bundle and list its contents + hashes (doesn't modify ~/.ssh)",
		RunE:  runVerify,
	}
	rootCmd.AddCommand(c)
}
