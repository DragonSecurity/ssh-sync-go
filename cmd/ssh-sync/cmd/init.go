package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config" // ← add this import
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(initCmd)
}

var initCmd = &cobra.Command{
	Use:   "init <git_remote>",
	Short: "Initialize ~/.ssh-sync/repo and link to a remote",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		remoteURL := args[0]
		repoDir := store.RepoDir()
		if err := os.MkdirAll(repoDir, 0o700); err != nil {
			return err
		}

		r, err := git.PlainOpen(repoDir)
		if err == git.ErrRepositoryNotExists {
			r, err = git.PlainInit(repoDir, false)
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		}

		// Create or update the "origin" remote
		if _, err := r.Remote("origin"); err == git.ErrRemoteNotFound {
			_, err = r.CreateRemote(&config.RemoteConfig{
				Name: "origin",
				URLs: []string{remoteURL},
				Fetch: []config.RefSpec{
					"+refs/heads/*:refs/remotes/origin/*",
				},
			})
			if err != nil {
				return err
			}
		}

		// Write default files if missing
		if _, err := os.Stat(store.ManifestPath()); err != nil {
			_ = os.WriteFile(store.ManifestPath(), []byte(
				"config\nknown_hosts\n*.pub\n# add private keys explicitly below:\n# id_ed25519\n# id_rsa\n",
			), 0o600)
		}
		if _, err := os.Stat(store.RecipientsPath()); err != nil {
			_ = os.WriteFile(store.RecipientsPath(), []byte{}, 0o600)
		}

		// after writing default files:
		if _, err := os.Stat(store.ManifestPath()); err != nil {
			_ = os.WriteFile(store.ManifestPath(), []byte(
				"config\nknown_hosts\nssh_sync.conf\n*.pub\n# add private keys explicitly below:\n# id_ed25519\n# id_rsa\n",
			), 0o600)
		}

		// ensure ~/.ssh/config includes managed file
		if err := store.EnsureIncludeManaged(); err != nil {
			return err
		}

		// ensure ssh_sync.conf is in manifest (idempotent)
		b, _ := os.ReadFile(store.ManifestPath())
		if !strings.Contains(string(b), "ssh_sync.conf") {
			_ = os.WriteFile(store.ManifestPath(), append(b, []byte("ssh_sync.conf\n")...), 0o600)
		}

		fmt.Println("Initialized at", filepath.Dir(repoDir))
		fmt.Println("Next: add age public keys to", store.RecipientsPath(), "then run: ssh-sync push")
		return nil
	},
}
