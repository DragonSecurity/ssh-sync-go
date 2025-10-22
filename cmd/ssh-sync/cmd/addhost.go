package cmd

import (
	"fmt"

	"github.com/DragonSecurity/ssh-sync-go/internal/hosts"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var (
	hName, hHostName, hUser, hPort, hIdentity, hProxyJump string
	hSet                                                  []string // key=val extras
)

func init() {
	c := &cobra.Command{
		Use:   "add-host",
		Short: "Add or update a Host entry (managed in ~/.ssh/ssh_sync.conf)",
		RunE:  runAddHost,
	}
	c.Flags().StringVar(&hName, "name", "", "Host alias (e.g. 'github')")
	c.Flags().StringVar(&hHostName, "hostname", "", "HostName (e.g. github.com)")
	c.Flags().StringVar(&hUser, "user", "", "User (e.g. git)")
	c.Flags().StringVar(&hPort, "port", "", "Port (e.g. 22)")
	c.Flags().StringVar(&hIdentity, "identity", "", "IdentityFile (path to private key)")
	c.Flags().StringVar(&hProxyJump, "proxyjump", "", "ProxyJump (e.g. bastion)")
	c.Flags().StringArrayVar(&hSet, "set", nil, "Extra directive key=val (repeatable)")
	rootCmd.AddCommand(c)
}

func runAddHost(cmd *cobra.Command, args []string) error {
	if hName == "" {
		return fmt.Errorf("--name is required")
	}
	if err := store.EnsureIncludeManaged(); err != nil {
		return err
	}

	list, err := hosts.Load(store.ManagedConfigPath())
	if err != nil {
		return err
	}

	entry := hosts.Host{
		Name:         hName,
		HostName:     hHostName,
		User:         hUser,
		Port:         hPort,
		IdentityFile: hIdentity,
		ProxyJump:    hProxyJump,
		Extras:       map[string]string{},
	}

	for _, kv := range hSet {
		parts := splitKV(kv)
		if len(parts) == 2 {
			if entry.Extras == nil {
				entry.Extras = map[string]string{}
			}
			entry.Extras[parts[0]] = parts[1]
		}
	}

	list = hosts.Upsert(list, entry)
	if err := hosts.Save(store.ManagedConfigPath(), list); err != nil {
		return err
	}
	fmt.Printf("Host %q saved in %s\n", hName, store.ManagedConfigPath())
	return nil
}

func splitKV(s string) []string {
	i := -1
	for idx, r := range s {
		if r == '=' {
			i = idx
			break
		}
	}
	if i < 0 {
		return []string{s}
	}
	return []string{s[:i], s[i+1:]}
}
