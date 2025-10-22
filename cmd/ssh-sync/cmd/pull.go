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
	"github.com/spf13/cobra"
)

var forcePull bool

func runPull(cmd *cobra.Command, args []string) error {
	if err := store.EnsureRepo(); err != nil {
		return err
	}
	if err := store.EnsureAgeIdentity(); err != nil {
		return err
	}

	// git pull
	r, err := git.PlainOpen(store.RepoDir())
	if err != nil {
		return err
	}
	if err := r.Fetch(&git.FetchOptions{RemoteName: "origin"}); err != nil && !strings.Contains(strings.ToLower(err.Error()), "already up-to-date") && !strings.Contains(err.Error(), "up to date") {
		// ignore if already up to date or no remote
	}
	wt, _ := r.Worktree()
	_ = wt.Pull(&git.PullOptions{RemoteName: "origin"})

	if _, err := os.Stat(store.BundleEncPath()); err != nil {
		// still attempt self-update
		_ = store.SelfUpdate()
		return fmt.Errorf("no %s in repo; run push first", filepath.Base(store.BundleEncPath()))
	}

	tmp := filepath.Join(os.TempDir(), "ssh-sync-pull-"+time.Now().Format("150405")+".tgz")
	defer os.Remove(tmp)

	if err := ageutil.DecryptFile(store.BundleEncPath(), tmp, store.AgeIdentityPath()); err != nil {
		_ = store.SelfUpdate()
		return fmt.Errorf("decryption failed: %w", err)
	}

	// Would-overwrite check by peeking tar
	f, err := os.Open(tmp)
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
		if base == "" || base == "config" || base == "known_hosts" || strings.HasSuffix(base, ".pub") {
			continue
		}
		if _, err := os.Stat(filepath.Join(store.SSHDir(), base)); err == nil && !forcePull {
			overwrites = append(overwrites, base)
		}
	}
	if len(overwrites) > 0 {
		_ = store.SelfUpdate()
		return fmt.Errorf("refusing to overwrite private-ish files: %v (re-run with --force)", overwrites)
	}

	// Extract
	if err := store.ExtractTarToDir(tmp, store.SSHDir()); err != nil {
		return err
	}
	// perms
	if err := store.FixKeyPerms(store.SSHDir()); err != nil {
		return err
	}

	fmt.Println("Applied bundle to ~/.ssh")
	// self-update
	if err := store.SelfUpdate(); err == nil {
		// optional message already printed
	}
	return nil
}

func init() {
	p := &cobra.Command{
		Use:   "pull",
		Short: "Pull, decrypt, and apply to ~/.ssh (safe by default)",
		RunE:  runPull,
	}
	p.Flags().BoolVar(&forcePull, "force", false, "allow overwriting existing private keys")
	rootCmd.AddCommand(p)
}
