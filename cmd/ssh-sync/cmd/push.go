package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/archive"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/spf13/cobra"
)

var pushCmd = &cobra.Command{
	Use:   "push",
	Short: "Build + encrypt bundle, commit & push",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := store.EnsureRepo(); err != nil {
			return err
		}
		if err := store.EnsureAgeIdentity(); err != nil {
			return err
		}
		recips, err := store.ReadRecipients()
		if err != nil || len(recips) == 0 {
			return fmt.Errorf("no recipients in %s", store.RecipientsPath())
		}

		manifest, err := store.ReadManifest()
		if err != nil {
			return err
		}

		tmpTar := filepath.Join(os.TempDir(), "ssh-sync-bundle-"+time.Now().Format("150405")+".tgz")
		if err := archive.BuildTarFromManifest(manifest, store.SSHDir(), tmpTar); err != nil {
			return err
		}
		defer os.Remove(tmpTar)

		if err := os.WriteFile(store.BundlePlainPath(), mustRead(tmpTar), 0o600); err != nil {
			return err
		}
		defer os.Remove(store.BundlePlainPath())

		if err := ageutil.EncryptFile(store.BundlePlainPath(), store.BundleEncPath(), recips); err != nil {
			return err
		}

		// also copy the built binary/script reference if present in PATH
		if self := store.SelfPath(); self != "" {
			_ = copyFile(self, store.ScriptCopyPath())
			_ = os.Chmod(store.ScriptCopyPath(), 0o755)
		}

		// commit & push
		r, err := git.PlainOpen(store.RepoDir())
		if err != nil {
			return err
		}
		w, err := r.Worktree()
		if err != nil {
			return err
		}
		_, _ = w.Add(filepath.Base(store.BundleEncPath()))
		_, _ = w.Add(filepath.Base(store.ManifestPath()))
		_, _ = w.Add(filepath.Base(store.RecipientsPath()))
		_, _ = w.Add(filepath.Base(store.ScriptCopyPath()))
		_, _ = w.Commit("ssh-sync: update bundle & script "+time.Now().UTC().Format(time.RFC3339), &git.CommitOptions{
			Author: &object.Signature{Name: "ssh-sync", Email: "ssh-sync@local", When: time.Now()},
		})
		err = r.Push(&git.PushOptions{RemoteName: "origin"})
		if err != nil && err.Error() != "already up-to-date" {
			return err
		}
		fmt.Println("Pushed encrypted bundle and script to remote.")
		return nil
	},
}

func mustRead(p string) []byte {
	b, _ := os.ReadFile(p)
	return b
}

func init() {
	rootCmd.AddCommand(pushCmd)
}
