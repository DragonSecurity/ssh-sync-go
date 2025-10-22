package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

var (
	keyType    string // ed25519|rsa
	keyBits    int    // for rsa
	keyName    string // filename in ~/.ssh (no extension)
	keyComment string
	noPass     bool
)

func init() {
	c := &cobra.Command{
		Use:   "add-key",
		Short: "Generate a new SSH key pair (ed25519 or rsa) in ~/.ssh",
		RunE:  runAddKey,
	}
	c.Flags().StringVar(&keyType, "type", "ed25519", "Key type: ed25519 or rsa")
	c.Flags().IntVar(&keyBits, "bits", 4096, "RSA bits (only for --type rsa)")
	c.Flags().StringVar(&keyName, "name", "id_ed25519", "Key file name (no .pub; placed in ~/.ssh)")
	c.Flags().StringVar(&keyComment, "comment", "", "Key comment")
	c.Flags().BoolVar(&noPass, "no-passphrase", false, "Generate with empty passphrase (insecure)")
	rootCmd.AddCommand(c)
}

func runAddKey(cmd *cobra.Command, args []string) error {
	if err := os.MkdirAll(store.SSHDir(), 0o700); err != nil {
		return err
	}
	priv := filepath.Join(store.SSHDir(), keyName)
	pub := priv + ".pub"
	if _, err := os.Stat(priv); err == nil {
		return fmt.Errorf("key already exists: %s", priv)
	}
	argsK := []string{"-t", keyType, "-f", priv}
	if keyType == "rsa" {
		argsK = append(argsK, "-b", fmt.Sprintf("%d", keyBits))
	}
	if keyComment != "" {
		argsK = append(argsK, "-C", keyComment)
	}
	if noPass {
		argsK = append(argsK, "-N", "")
	}
	// Let ssh-keygen prompt if noPass is false
	cmdK := exec.Command("ssh-keygen", argsK...)
	cmdK.Stdout = os.Stdout
	cmdK.Stderr = os.Stderr
	cmdK.Stdin = os.Stdin
	if err := cmdK.Run(); err != nil {
		return err
	}
	_ = os.Chmod(priv, 0o600)
	_ = os.Chmod(pub, 0o644)
	fmt.Printf("Created %s and %s\n", priv, pub)
	return nil
}
