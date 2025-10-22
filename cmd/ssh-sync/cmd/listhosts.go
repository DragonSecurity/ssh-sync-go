package cmd

import (
	"fmt"
	"sort"
	"text/tabwriter"

	"github.com/DragonSecurity/ssh-sync-go/internal/hosts"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "list-hosts",
		Short: "List managed hosts from ~/.ssh/ssh_sync.conf",
		RunE: func(cmd *cobra.Command, args []string) error {
			list, err := hosts.Load(store.ManagedConfigPath())
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tHOSTNAME\tUSER\tPORT\tIDENTITYFILE\tPROXYJUMP")
			for _, h := range list {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", h.Name, h.HostName, h.User, h.Port, h.IdentityFile, h.ProxyJump)
			}
			return w.Flush()
		},
	})
}
