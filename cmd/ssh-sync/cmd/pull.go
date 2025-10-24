package cmd

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/spf13/cobra"
)

var forcePull bool

func runPull(cmd *cobra.Command, args []string) error {
	branch := currentBranch()
	if err := store.EnsureRepo(); err != nil {
		return err
	}
	if err := store.EnsureAgeIdentity(); err != nil {
		return err
	}

	// Fetch & checkout branch
	r, err := git.PlainOpen(store.RepoDir())
	if err != nil {
		return err
	}
	ref := plumbing.NewBranchReferenceName(branch)
	_ = r.Fetch(&git.FetchOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{config.RefSpec(fmt.Sprintf("+refs/heads/%[1]s:refs/remotes/origin/%[1]s", branch))},
		Tags:       git.NoTags,
		Force:      true,
	})
	wt, _ := r.Worktree()
	_ = wt.Checkout(&git.CheckoutOptions{
		Branch: ref,
		Force:  true,
	})

	if _, err := os.Stat(store.BundleEncPath()); err != nil {
		return fmt.Errorf("no %s in repo; run push first", filepath.Base(store.BundleEncPath()))
	}

	// Decrypt to tmp tar
	tmpTar := filepath.Join(os.TempDir(), "ssh-sync-pull-"+time.Now().Format("150405")+".tgz")
	if err := ageutil.DecryptFile(store.BundleEncPath(), tmpTar, store.AgeIdentityPath()); err != nil {
		return fmt.Errorf("decryption failed: %w", err)
	}
	defer os.Remove(tmpTar)

	// Preflight: detect overwrites of private-ish files unless --force
	f, err := os.Open(tmpTar)
	if err != nil {
		return err
	}
	defer f.Close()
	gzr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gzr.Close()
	tr := tar.NewReader(gzr)

	var overwrites []string
	for {
		h, er := tr.Next()
		if er != nil {
			break
		}
		base := filepath.Base(h.Name)
		if base == "" {
			continue
		}
		// treat authorized_keys & private keys as private-ish
		if strings.HasSuffix(base, ".pub") {
			continue
		}
		target := filepath.Join(store.SSHDir(), base)
		if _, statErr := os.Stat(target); statErr == nil && !forcePull {
			overwrites = append(overwrites, base)
		}
	}
	if len(overwrites) > 0 {
		return fmt.Errorf("refusing to overwrite existing files: %v (re-run with --force)", overwrites)
	}

	// Extract tar into ~/.ssh
	if err := store.ExtractTarToDir(tmpTar, store.SSHDir()); err != nil {
		return err
	}

	// Fix strict perms
	if err := store.FixKeyPerms(store.SSHDir()); err != nil {
		return err
	}

	fmt.Println("Applied bundle to ~/.ssh")
	return nil
}

func init() {
	c := &cobra.Command{
		Use:   "pull",
		Short: "Pull, decrypt, and apply to ~/.ssh (safe by default)",
		RunE:  runPull,
	}
	c.Flags().BoolVar(&forcePull, "force", false, "allow overwriting existing files (private keys/authorized_keys)")
	rootCmd.AddCommand(c)
}
