package cmd

import (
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

func runPush(cmd *cobra.Command, args []string) error {
	branch := currentBranch()
	if err := store.EnsureRepo(); err != nil {
		return err
	}
	if err := store.EnsureAgeIdentity(); err != nil {
		return err
	}

	// Read manifest and collect bundle paths
	relPaths, err := store.BundlePathsFromManifest()
	if err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	if len(relPaths) == 0 {
		return fmt.Errorf("manifest is empty: %s", store.ManifestPath())
	}

	// Build plaintext tar at tmp
	tmpTar := filepath.Join(os.TempDir(), "ssh-sync-"+time.Now().Format("20060102-150405")+".tgz")
	if err := store.CreateTarFromList(store.SSHDir(), relPaths, tmpTar); err != nil {
		return fmt.Errorf("create tar: %w", err)
	}
	defer os.Remove(tmpTar)

	// Encrypt to repo
	if err := ageutil.EncryptFile(tmpTar, store.BundleEncPath(), store.RecipientsPath()); err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}

	// Commit & push to chosen branch
	r, err := git.PlainOpen(store.RepoDir())
	if err != nil {
		return err
	}
	wt, err := r.Worktree()
	if err != nil {
		return err
	}

	_, _ = wt.Add(filepath.Base(store.BundleEncPath()))
	_, _ = wt.Add(filepath.Base(store.ManifestPath()))
	_, _ = wt.Add(filepath.Base(store.RecipientsPath()))

	msg := "ssh-sync: update bundle " + time.Now().UTC().Format(time.RFC3339)
	if _, err := wt.Commit(msg, &git.CommitOptions{}); err != nil && !strings.Contains(err.Error(), "nothing to commit") {
		return err
	}

	// Ensure branch exists locally
	ref := plumbing.NewBranchReferenceName(branch)
	_ = wt.Checkout(&git.CheckoutOptions{
		Branch: ref,
		Force:  true,
	})
	// Push just that branch
	if err := r.Push(&git.PushOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{config.RefSpec(fmt.Sprintf("refs/heads/%[1]s:refs/heads/%[1]s", branch))},
	}); err != nil && !strings.Contains(strings.ToLower(err.Error()), "up to date") {
		return err
	}

	fmt.Printf("Pushed encrypted bundle to remote (branch %q).\n", branch)
	return nil
}

func init() {
	c := &cobra.Command{
		Use:   "push",
		Short: "Build encrypted bundle from manifest and push to remote",
		RunE:  runPush,
	}
	rootCmd.AddCommand(c)
}
