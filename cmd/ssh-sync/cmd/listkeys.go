package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "list-keys",
		Short: "List private keys in ~/.ssh",
		RunE: func(cmd *cobra.Command, args []string) error {
			ents, err := os.ReadDir(store.SSHDir())
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tPUB_EXISTS\tSIZE")
			for _, e := range ents {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				if strings.HasSuffix(name, ".pub") {
					continue
				}
				if name == "config" || name == "known_hosts" {
					continue
				}
				path := filepath.Join(store.SSHDir(), name)
				fi, _ := os.Stat(path)
				_, err := os.Stat(path + ".pub")
				pub := "no"
				if err == nil {
					pub = "yes"
				}
				fmt.Fprintf(w, "%s\t%s\t%d\n", name, pub, fi.Size())
			}
			return w.Flush()
		},
	})
}
