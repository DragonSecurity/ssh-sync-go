package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/DragonSecurity/ssh-sync-go/internal/util"
	"github.com/spf13/cobra"
)

var (
	rotOut      string // optional new identity output path
	rotForce    bool   // allow overwrite
	rotNoBackup bool   // don't create .bak of old identity
	rotDropOld  bool   // remove old recipient from recipients.txt
)

func runRotate(cmd *cobra.Command, args []string) error {
	idPath := store.AgeIdentityPath()
	if rotOut != "" {
		idPath = rotOut
	}

	// Read old identity recipient(s) if exists
	var oldRecs []string
	if _, err := os.Stat(store.AgeIdentityPath()); err == nil {
		if s, err := ageutil.ExportRecipients(store.AgeIdentityPath(), ""); err == nil {
			oldRecs = linesSplit(s)
		}
	}

	// Backup old identity (if targeting same path)
	if rotOut == "" || rotOut == store.AgeIdentityPath() {
		if !rotNoBackup {
			if _, err := os.Stat(store.AgeIdentityPath()); err == nil {
				bak := store.AgeIdentityPath() + ".bak-" + time.Now().Format("20060102-150405")
				if err := copyFile(store.AgeIdentityPath(), bak, 0o600); err == nil {
					fmt.Printf("Backed up old identity to %s\n", bak)
				}
			}
		}
	}

	// Generate new identity
	pub, actualPath, err := ageutil.GenerateIdentity(idPath, rotForce)
	if err != nil {
		return err
	}
	fmt.Printf("New identity: %s\nPublic key:   %s\n", actualPath, pub)

	// Ensure recipients.txt has new recipient
	recipFile := store.RecipientsPath()
	if err := os.MkdirAll(filepath.Dir(recipFile), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(recipFile); os.IsNotExist(err) {
		if err := os.WriteFile(recipFile, []byte(pub+"\n"), 0o644); err != nil {
			return err
		}
		fmt.Printf("Created %s and added new recipient.\n", recipFile)
	} else {
		if err := util.EnsureRecipientInFile(pub, recipFile); err == nil {
			fmt.Printf("Ensured new recipient present in %s\n", recipFile)
		}
	}

	// Optionally drop old recipient(s)
	if rotDropOld && len(oldRecs) > 0 {
		for _, r := range oldRecs {
			_ = removeRecipientFromFile(r, recipFile)
		}
		fmt.Println("Removed old recipient(s) from recipients.txt")
	} else if len(oldRecs) > 0 {
		fmt.Println("Kept old recipient(s) in recipients.txt so other machines can still decrypt.")
	}

	fmt.Println("\nNext steps:")
	fmt.Println("  1) Re-encrypt & push the bundle so it includes the new recipient:")
	fmt.Println("       ssh-sync push")
	fmt.Println("  2) On other machines, run:")
	fmt.Println("       ssh-sync pull")
	return nil
}

func init() {
	c := &cobra.Command{
		Use:   "rotate",
		Short: "Rotate your age identity safely (backs up old, appends new recipient, optional --drop-old)",
		RunE:  runRotate,
	}
	c.Flags().StringVarP(&rotOut, "output", "o", "", "Write new identity to this path (default: ~/.config/age/key.txt)")
	c.Flags().BoolVar(&rotForce, "force", false, "Overwrite identity file if it exists")
	c.Flags().BoolVar(&rotNoBackup, "no-backup", false, "Do not create a .bak of the previous identity")
	c.Flags().BoolVar(&rotDropOld, "drop-old", false, "Remove old recipient(s) from recipients.txt")
	rootCmd.AddCommand(c)
}

// ---- small local helpers ----

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.WriteFile(dst, nil, perm); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = out.ReadFrom(in)
	return err
}

func removeRecipientFromFile(rec, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := linesSplit(string(b))
	var out []string
	for _, l := range lines {
		if l != rec {
			out = append(out, l)
		}
	}
	return os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o644)
}
