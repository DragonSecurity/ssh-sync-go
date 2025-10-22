package archive

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func BuildTarFromManifest(patterns []string, baseDir, outPath string) error {
	files := make([]string, 0)
	for _, p := range patterns {
		matches, _ := filepath.Glob(filepath.Join(baseDir, p))
		for _, m := range matches {
			if _, err := os.Stat(m); err == nil {
				files = append(files, m)
			}
		}
	}
	if len(files) == 0 {
		return fmt.Errorf("nothing matched manifest in %s", baseDir)
	}
	// harden perms on likely private keys
	for _, f := range files {
		name := filepath.Base(f)
		if name != "config" && name != "known_hosts" && !strings.HasSuffix(name, ".pub") {
			_ = os.Chmod(f, 0o600)
		}
	}

	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer out.Close()
	gzw := gzip.NewWriter(out)
	defer gzw.Close()
	tw := tar.NewWriter(gzw)
	defer tw.Close()

	for _, abs := range files {
		rel, _ := filepath.Rel(baseDir, abs)
		fi, _ := os.Stat(abs)
		hdr, _ := tar.FileInfoHeader(fi, "")
		hdr.Name = rel
		// normalize perms inside archive
		if rel == "config" || rel == "known_hosts" || strings.HasSuffix(rel, ".pub") {
			hdr.Mode = 0o644
		} else {
			hdr.Mode = 0o600
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		f, _ := os.Open(abs)
		_, err := io.Copy(tw, f)
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func ListVerbose(tgzPath string, w io.Writer) error {
	f, err := os.Open(tgzPath)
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
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "- %s (%d bytes, mode %o)\n", h.Name, h.Size, h.FileInfo().Mode().Perm())
	}
	return nil
}

func PrintHashes(tgzPath string, w io.Writer) error {
	f, err := os.Open(tgzPath)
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
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		hh := sha256.New()
		if _, err := io.Copy(hh, tr); err != nil {
			return err
		}
		fmt.Fprintf(w, "%x  %s\n", hh.Sum(nil), h.Name)
	}
	return nil
}
