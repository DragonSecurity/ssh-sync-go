package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/DragonSecurity/ssh-sync-go/internal/hosts"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var (
	importSource string
	importDryRun bool
)

func init() {
	c := &cobra.Command{
		Use:   "import-hosts [FILE]",
		Short: "Add, update and remove the hosts of one source in ~/.ssh/ssh_sync.conf",
		Long: `Read ssh_config Host blocks from FILE (or stdin) and make them the hosts of --source.

Hosts of that source that are no longer listed are removed. Hosts added by hand or by
another source are never changed; clashing names are skipped and reported.`,
		Args: cobra.MaximumNArgs(1),
		RunE: runImportHosts,
	}
	c.Flags().StringVar(&importSource, "source", "", "name that owns these hosts, e.g. the inventory they come from (required)")
	c.Flags().BoolVar(&importDryRun, "dry-run", false, "show what would change without writing")
	_ = c.MarkFlagRequired("source")
	rootCmd.AddCommand(c)
}

func runImportHosts(cmd *cobra.Command, args []string) error {
	source := strings.TrimSpace(importSource)
	if source == "" || strings.ContainsAny(source, "\r\n") {
		return fmt.Errorf("--source must be a non-empty single line")
	}
	var in io.Reader = cmd.InOrStdin()
	if len(args) == 1 && args[0] != "-" {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	}
	incoming, err := hosts.Parse(in)
	if err != nil {
		return err
	}
	// A failed exporter pipes in nothing; that must not wipe the source's hosts.
	if len(incoming) == 0 {
		return fmt.Errorf("no Host blocks in the input; nothing changed")
	}
	list, err := hosts.Load(store.ManagedConfigPath())
	if err != nil {
		return err
	}
	list, ch := hosts.Merge(list, incoming, source)

	out := cmd.OutOrStdout()
	for _, c := range []struct {
		label string
		names []string
	}{
		{"Added", ch.Added}, {"Updated", ch.Updated}, {"Removed", ch.Removed},
		{"Skipped, name already used by a host outside " + source, ch.Skipped},
	} {
		if len(c.names) > 0 {
			fmt.Fprintf(out, "%s (%d): %s\n", c.label, len(c.names), strings.Join(c.names, ", "))
		}
	}
	if len(ch.Added)+len(ch.Updated)+len(ch.Removed) == 0 {
		fmt.Fprintln(out, "No changes.")
	}
	if importDryRun {
		fmt.Fprintln(out, "Dry run: nothing written.")
		return nil
	}
	if err := hosts.Save(store.ManagedConfigPath(), list); err != nil {
		return err
	}
	return store.EnsureIncludeManaged()
}
