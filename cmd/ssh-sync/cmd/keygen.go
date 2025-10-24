package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/DragonSecurity/ssh-sync-go/internal/util"
	"github.com/spf13/cobra"
)

var (
	keygenOut    string
	keygenForce  bool
	keygenToRecs bool // -y behavior
)

func runKeygen(cmd *cobra.Command, args []string) error {
	// Mode A: Convert identity → recipients (like `age-keygen -y`)
	if keygenToRecs {
		var inPath string
		if len(args) > 0 && args[0] != "" {
			inPath = args[0]
		} else {
			// Default to the normal identity location
			inPath = store.AgeIdentityPath()
		}

		outPath := keygenOut // may be empty => print to stdout
		result, err := ageutil.ExportRecipients(inPath, outPath)
		if err != nil {
			return err
		}
		// If no output file, print to stdout
		if outPath == "" {
			// result is recipients text
			fmt.Print(result)
		} else {
			fmt.Printf("Wrote recipients to %s\n", result)
		}
		return nil
	}

	// Mode B: Generate a new identity
	out := keygenOut
	if out == "" {
		out = store.AgeIdentityPath()
	}
	pub, path, err := ageutil.GenerateIdentity(out, keygenForce)
	if err != nil {
		return err
	}

	// Friendly output similar to age-keygen
	fmt.Printf("Age identity written to %s\n", path)
	fmt.Printf("Public key: %s\n", pub)

	// If this is the default key location and recipients.txt exists, offer to append
	recipFile := store.RecipientsPath()
	if _, err := os.Stat(recipFile); err == nil {
		// Append if missing
		if err := util.EnsureRecipientInFile(pub, recipFile); err == nil {
			fmt.Printf("Ensured recipient present in %s\n", recipFile)
		}
	} else {
		// Create recipients.txt with this single recipient
		if err := os.MkdirAll(filepath.Dir(recipFile), 0o755); err == nil {
			_ = os.WriteFile(recipFile, []byte(pub+"\n"), 0o644)
			fmt.Printf("Created %s with your public key.\n", recipFile)
		}
	}
	return nil
}

func init() {
	c := &cobra.Command{
		Use:   "keygen [INPUT]",
		Short: "Generate a new age identity or convert identity to recipients (-y)",
		Long: `Generate a new age identity (X25519) and write it to a file, or convert an existing identity to recipients.

Examples:
  # Generate at default location (~/.config/age/key.txt)
  ssh-sync keygen

  # Overwrite existing identity (dangerous if you don't back it up!)
  ssh-sync keygen --force

  # Generate to a specific path
  ssh-sync keygen -o /tmp/key.txt

  # Convert identity to recipients (like age-keygen -y)
  ssh-sync keygen -y ~/.config/age/key.txt
  ssh-sync keygen -y -o recipients.txt
`,
		RunE: runKeygen,
	}

	c.Flags().StringVarP(&keygenOut, "output", "o", "", "Write result to OUTPUT (identity by default, or recipients with -y)")
	c.Flags().BoolVar(&keygenForce, "force", false, "Overwrite existing identity file")
	c.Flags().BoolVarP(&keygenToRecs, "recipient", "y", false, "Convert identity to recipients (like age-keygen -y). If INPUT omitted, uses default identity path")

	rootCmd.AddCommand(c)
}
