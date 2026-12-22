package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/gitsync"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var forcePull, takeRemote bool

func runPull(cmd *cobra.Command, args []string) error {
	if err := store.EnsureRepo(); err != nil {
		return err
	}
	if err := store.EnsureAgeIdentity(); err != nil {
		return err
	}

	g, err := gitsync.Open(store.RepoDir(), currentBranch())
	if err != nil {
		return err
	}
	if err := g.Fetch(); err != nil {
		return err
	}
	st, err := g.State()
	if err != nil {
		return err
	}
	if st == gitsync.Diverged {
		if !takeRemote {
			return errDiverged
		}
		name, err := g.BackupBranch()
		if err != nil {
			return err
		}
		fmt.Printf("Kept this machine's unpushed bundles on local branch %s\n", name)
	}
	if st == gitsync.Behind || st == gitsync.Diverged {
		if err := g.TakeRemote(filepath.Base(store.ManifestPath()), filepath.Base(store.RecipientsPath())); err != nil {
			return err
		}
	}

	if !store.FileExists(store.BundleEncPath()) {
		return fmt.Errorf("no %s in repo; run push first", filepath.Base(store.BundleEncPath()))
	}
	plain, err := ageutil.Decrypt(store.BundleEncPath(), store.AgeIdentityPath())
	if err != nil {
		return fmt.Errorf("decryption failed: %w", err)
	}
	files, err := store.ReadBundle(plain)
	if err != nil {
		return err
	}

	managed := filepath.Base(store.ManagedConfigPath())
	var apply []store.File
	var kept []string
	hasManaged := false
	for _, f := range files {
		hasManaged = hasManaged || f.Name == managed
		cur, err := os.ReadFile(filepath.Join(store.SSHDir(), f.Name))
		switch {
		case os.IsNotExist(err):
			apply = append(apply, f)
		case err != nil:
			return err
		case bytes.Equal(cur, f.Data):
			// already current
		case f.Name == managed:
			// ssh-sync owns this file, so it follows the remote; keep the old one to look back at.
			bak := filepath.Join(store.RootDir(), "backup", managed+"."+time.Now().Format("20060102-150405"))
			if err := os.MkdirAll(filepath.Dir(bak), 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(bak, cur, 0o600); err != nil {
				return err
			}
			fmt.Printf("Previous %s saved as %s\n", managed, bak)
			apply = append(apply, f)
		case forcePull:
			apply = append(apply, f)
		default:
			kept = append(kept, f.Name)
		}
	}

	if err := store.WriteFiles(store.SSHDir(), apply); err != nil {
		return err
	}
	if err := store.FixKeyPerms(store.SSHDir()); err != nil {
		return err
	}
	if hasManaged {
		if err := store.EnsureIncludeManaged(); err != nil {
			return err
		}
	}

	fmt.Printf("Applied %d of %d files to ~/.ssh\n", len(apply), len(files))
	if len(kept) > 0 {
		fmt.Printf("Kept your own version of: %s (use --force to overwrite)\n", strings.Join(kept, ", "))
	}
	return nil
}

func init() {
	c := &cobra.Command{
		Use:   "pull",
		Short: "Pull, decrypt, and apply to ~/.ssh (safe by default)",
		Long: `Pull, decrypt, and apply to ~/.ssh.

Files that differ from the bundle are kept unless --force is given. The exception is
ssh_sync.conf, which ssh-sync manages: it is updated, and the old copy is saved
under ~/.ssh-sync/backup.`,
		RunE: runPull,
	}
	c.Flags().BoolVar(&forcePull, "force", false, "overwrite existing files that differ (keys, authorized_keys, known_hosts)")
	c.Flags().BoolVar(&takeRemote, "take-remote", false, "if this machine and origin diverged, use origin's bundle and keep local commits on a backup branch")
	rootCmd.AddCommand(c)
}
