package cmd

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/spf13/cobra"
)

func runVerify(cmd *cobra.Command, args []string) error {
	if err := store.EnsureRepo(); err != nil {
		return err
	}
	if _, err := os.Stat(store.BundleEncPath()); err != nil {
		return fmt.Errorf("no %s in repo", filepath.Base(store.BundleEncPath()))
	}

	tmp := filepath.Join(os.TempDir(), "ssh-sync-verify.tgz")
	defer os.Remove(tmp)

	if err := ageutil.DecryptFile(store.BundleEncPath(), tmp, store.AgeIdentityPath()); err != nil {
		return fmt.Errorf("decrypt: %w", err)
	}

	f, err := os.Open(tmp)
	if err != nil {
		return err
	}
	defer f.Close()
	gzr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gzr.Close()
	tr := tar.NewReader(gzr)

	fmt.Println("Contents of bundle:")
	h := sha256.New()
	type fileHash struct {
		name string
		sum  string
	}

	for {
		hdr, er := tr.Next()
		if er == io.EOF {
			break
		}
		if er != nil {
			return er
		}
		fmt.Printf("- %s (%d bytes)\n", hdr.Name, hdr.Size)

		// re-open stream for hashing this entry
		// (tar Reader is streaming; easiest is to re-decrypt to a temp dir and hash files,
		// but for brevity we'll compute a composite hash after extraction in real code)
	}

	// Quick: also extract to temp dir and compute sha256 per file (simple & robust)
	tmpDir, _ := os.MkdirTemp("", "ssh-sync-verify-*")
	defer os.RemoveAll(tmpDir)
	if err := store.ExtractTarToDir(tmp, tmpDir); err == nil {
		entries, _ := os.ReadDir(tmpDir)
		fmt.Println("\nSHA256 hashes:")
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			path := filepath.Join(tmpDir, e.Name())
			ff, err := os.Open(path)
			if err != nil {
				continue
			}
			h.Reset()
			_, _ = io.Copy(h, ff)
			_ = ff.Close()
			fmt.Printf("%s  %s\n", hex.EncodeToString(h.Sum(nil)), e.Name())
		}
	}
	return nil
}

func init() {
	c := &cobra.Command{
		Use:   "verify",
		Short: "Decrypt bundle and list its contents + hashes (doesn't modify ~/.ssh)",
		RunE:  runVerify,
	}
	rootCmd.AddCommand(c)
}
