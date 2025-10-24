package cmd

import (
	"fmt"

	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/spf13/cobra"
)

func runInit(cmd *cobra.Command, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: ssh-sync init <remote>")
	}
	remoteURL := args[0]
	branch := currentBranch()

	// Init repo dir if needed
	if err := store.InitRepo(remoteURL); err != nil {
		return err
	}
	r, err := git.PlainOpen(store.RepoDir())
	if err != nil {
		return err
	}

	refName := plumbing.NewBranchReferenceName(branch)

	// Create tracking branch config if missing
	cfg, err := r.Config()
	if err != nil {
		return err
	}
	if cfg.Branches[branch] == nil {
		cfg.Branches[branch] = &config.Branch{
			Name:   branch,
			Remote: "origin",
			Merge:  refName,
		}
		if err := r.Storer.SetConfig(cfg); err != nil {
			return err
		}
	}
	fmt.Printf("Initialized repo at %s on branch '%s'\n", store.RepoDir(), branch)
	return nil
}

func init() {
	c := &cobra.Command{
		Use:   "init <remote>",
		Short: "Initialize the encrypted sync repo and set remote",
		RunE:  runInit,
	}
	rootCmd.AddCommand(c)
}
