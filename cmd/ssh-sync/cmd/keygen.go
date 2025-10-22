package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"filippo.io/age"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var force bool

func runKeygen(cmd *cobra.Command, args []string) error {
	path := store.AgeIdentityPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil && !force {
		fmt.Println("Age identity already exists at", path)
		fmt.Println("\nPublic key:")
		return showPub(path)
	}
	if force {
		if _, err := os.Stat(path); err == nil {
			bak := path + ".bak." + time.Now().UTC().Format("20060102-150405")
			_ = copyFile(path, bak)
			_ = os.Remove(path)
			fmt.Println("Backed up old identity to", bak)
		}
	}
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintf(f, "# created: %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(f, "# public key: %s\n", id.Recipient())
	fmt.Fprintln(f, id.String())
	fmt.Println("✅ Age key created at", path)
	fmt.Println("Public key:", id.Recipient())
	return nil
}

func showPub(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// try to extract comment first
	for _, line := range splitLines(string(data)) {
		const p = "# public key: "
		if len(line) > len(p) && line[:len(p)] == p {
			fmt.Println(line[len(p):])
			return nil
		}
	}
	// fallback: parse identity to recipient
	id, err := age.ParseX25519Identity(string(data))
	if err != nil {
		return err
	}
	fmt.Println(id.Recipient())
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = out.ReadFrom(in)
	return err
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i, r := range s {
		if r == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start <= len(s)-1 {
		out = append(out, s[start:])
	}
	return out
}

func init() {
	k := &cobra.Command{
		Use:   "keygen",
		Short: "Create (or show) the age identity used for encryption/decryption",
		RunE:  runKeygen,
	}
	k.Flags().BoolVar(&force, "force", false, "overwrite any existing identity (backs up previous)")
	rootCmd.AddCommand(k)
}
