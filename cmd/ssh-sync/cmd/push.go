package cmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/gitsync"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var errDiverged = errors.New("this machine and origin both have bundles the other lacks; " +
	"run 'ssh-sync pull --take-remote' (your commits are kept on a backup branch), then push")

func runPush(cmd *cobra.Command, args []string) error {
	branch := currentBranch()
	if err := store.EnsureRepo(); err != nil {
		return err
	}
	if err := store.EnsureAgeIdentity(); err != nil {
		return err
	}

	// A bundle replaces the previous one whole, so never build on a stale base.
	g, err := gitsync.Open(store.RepoDir(), branch)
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
	switch st {
	case gitsync.Behind:
		return errors.New("origin has a newer bundle; run 'ssh-sync pull' first")
	case gitsync.Diverged:
		return errDiverged
	}

	relPaths, missing, err := store.BundlePathsFromManifest()
	if err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	if len(missing) > 0 {
		fmt.Printf("Not in ~/.ssh, skipped: %s\n", strings.Join(missing, ", "))
	}
	if len(relPaths) == 0 {
		return fmt.Errorf("nothing in ~/.ssh matches the manifest: %s", store.ManifestPath())
	}
	plain, err := store.BuildBundle(store.SSHDir(), relPaths)
	if err != nil {
		return fmt.Errorf("build bundle: %w", err)
	}
	if err := ageutil.Encrypt(plain, store.BundleEncPath(), store.RecipientsPath()); err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}

	msg := "ssh-sync: update bundle " + time.Now().UTC().Format(time.RFC3339)
	if err := g.CommitAndPush(msg,
		filepath.Base(store.BundleEncPath()),
		filepath.Base(store.ManifestPath()),
		filepath.Base(store.RecipientsPath()),
	); err != nil {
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
