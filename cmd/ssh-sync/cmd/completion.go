package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var (
	compOutDir string
)

func init() {
	c := &cobra.Command{
		Use:   "completion",
		Short: "Generate shell completion scripts",
		Long: `Generate completion scripts for Bash, Zsh, Fish, or PowerShell.

Examples:
  # print to stdout (user can redirect)
  ssh-sync completion zsh > _ssh-sync

  # write all shells to a directory
  ssh-sync completion --dir ./completions
`,
	}

	c.PersistentFlags().StringVar(&compOutDir, "dir", "", "write completion files to this directory instead of stdout")

	// bash
	c.AddCommand(&cobra.Command{
		Use:   "bash",
		Short: "Generate Bash completion script",
		RunE: func(cmd *cobra.Command, args []string) error {
			if compOutDir == "" {
				return rootCmd.GenBashCompletion(os.Stdout)
			}
			if err := os.MkdirAll(compOutDir, 0o755); err != nil {
				return err
			}
			dst := filepath.Join(compOutDir, "ssh-sync.bash")
			f, err := os.Create(dst)
			if err != nil {
				return err
			}
			defer f.Close()
			if err := rootCmd.GenBashCompletion(f); err != nil {
				return err
			}
			fmt.Println("Wrote", dst)
			return nil
		},
	})

	// zsh (file should be named _ssh-sync)
	c.AddCommand(&cobra.Command{
		Use:   "zsh",
		Short: "Generate Zsh completion script",
		RunE: func(cmd *cobra.Command, args []string) error {
			if compOutDir == "" {
				return rootCmd.GenZshCompletion(os.Stdout)
			}
			if err := os.MkdirAll(compOutDir, 0o755); err != nil {
				return err
			}
			dst := filepath.Join(compOutDir, "_ssh-sync")
			f, err := os.Create(dst)
			if err != nil {
				return err
			}
			defer f.Close()
			if err := rootCmd.GenZshCompletion(f); err != nil {
				return err
			}
			fmt.Println("Wrote", dst)
			return nil
		},
	})

	// fish
	c.AddCommand(&cobra.Command{
		Use:   "fish",
		Short: "Generate Fish completion script",
		RunE: func(cmd *cobra.Command, args []string) error {
			if compOutDir == "" {
				return rootCmd.GenFishCompletion(os.Stdout, true)
			}
			if err := os.MkdirAll(compOutDir, 0o755); err != nil {
				return err
			}
			dst := filepath.Join(compOutDir, "ssh-sync.fish")
			f, err := os.Create(dst)
			if err != nil {
				return err
			}
			defer f.Close()
			if err := rootCmd.GenFishCompletion(f, true); err != nil {
				return err
			}
			fmt.Println("Wrote", dst)
			return nil
		},
	})

	// powershell
	c.AddCommand(&cobra.Command{
		Use:   "powershell",
		Short: "Generate PowerShell completion script",
		RunE: func(cmd *cobra.Command, args []string) error {
			if compOutDir == "" {
				return rootCmd.GenPowerShellCompletionWithDesc(os.Stdout)
			}
			if err := os.MkdirAll(compOutDir, 0o755); err != nil {
				return err
			}
			dst := filepath.Join(compOutDir, "ssh-sync.ps1")
			f, err := os.Create(dst)
			if err != nil {
				return err
			}
			defer f.Close()
			if err := rootCmd.GenPowerShellCompletionWithDesc(f); err != nil {
				return err
			}
			fmt.Println("Wrote", dst)
			return nil
		},
	})

	rootCmd.AddCommand(c)
}
