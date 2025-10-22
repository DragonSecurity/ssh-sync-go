package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/archive"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var verifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Decrypt bundle and list contents + SHA256 hashes without applying",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := store.EnsureRepo(); err != nil {
			return err
		}
		if err := store.EnsureAgeIdentity(); err != nil {
			return err
		}
		if _, err := os.Stat(store.BundleEncPath()); err != nil {
			return fmt.Errorf("no %s in repo", filepath.Base(store.BundleEncPath()))
		}
		tmp := filepath.Join(os.TempDir(), "ssh-sync-verify-"+time.Now().Format("150405")+".tgz")
		defer os.Remove(tmp)

		if err := ageutil.DecryptFile(store.BundleEncPath(), tmp, store.AgeIdentityPath()); err != nil {
			return err
		}
		fmt.Println("Contents of bundle:")
		if err := archive.ListVerbose(tmp, os.Stdout); err != nil {
			return err
		}
		fmt.Println("\nSHA256 hashes:")
		return archive.PrintHashes(tmp, os.Stdout)
	},
}

func init() {
	rootCmd.AddCommand(verifyCmd)
}
