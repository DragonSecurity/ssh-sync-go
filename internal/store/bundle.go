package store

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// File is one entry of a bundle. Name is relative to ~/.ssh.
type File struct {
	Name string
	Mode os.FileMode
	Data []byte
}

func fileMode(rel string) os.FileMode {
	if strings.HasSuffix(rel, ".pub") || rel == "known_hosts" || rel == "config" {
		return 0o644
	}
	return 0o600
}

// BuildBundle returns a .tgz of the given relative files/dirs under base. It is built in
// memory on purpose: it holds private keys and must not reach a temp dir in plaintext.
func BuildBundle(base string, rels []string) ([]byte, error) {
	if len(rels) == 0 {
		return nil, errors.New("no files to include")
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	add := func(rel string) error {
		// Follow symlinks, so a dotfiles-managed file is synced by content.
		full := filepath.Join(base, rel)
		fi, err := os.Stat(full)
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() {
			return nil // sockets (ControlMaster), pipes
		}
		b, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		hdr := &tar.Header{
			Typeflag: tar.TypeReg, Name: filepath.ToSlash(rel), Size: int64(len(b)),
			Mode: int64(fileMode(rel)), ModTime: fi.ModTime(),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err = tw.Write(b)
		return err
	}

	for _, rel := range rels {
		fi, err := os.Stat(filepath.Join(base, rel))
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			if err := add(rel); err != nil {
				return nil, err
			}
			continue
		}
		err = filepath.WalkDir(filepath.Join(base, rel), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			r, err := filepath.Rel(base, path)
			if err != nil {
				return err
			}
			return add(r)
		})
		if err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ReadBundle parses a .tgz. Recipients are public, so a bundle can be forged by anyone able
// to write to the git repo: any path that would leave ~/.ssh rejects the whole bundle.
func ReadBundle(tgz []byte) ([]File, error) {
	gz, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var out []File
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		name := filepath.FromSlash(hdr.Name)
		if !filepath.IsLocal(name) {
			return nil, fmt.Errorf("unsafe path in bundle: %q", hdr.Name)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue // older versions wrote content-less symlink entries
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		name = filepath.Clean(name)
		out = append(out, File{Name: name, Mode: fileMode(name), Data: b})
	}
}

// WriteFiles writes bundle files under dest.
func WriteFiles(dest string, files []File) error {
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range files {
		full := filepath.Join(dest, f.Name)
		if dir := filepath.Dir(f.Name); dir != "." {
			// OpenRoot refuses a parent that is a symlink out of dest.
			if err := root.MkdirAll(dir, 0o700); err != nil {
				return err
			}
			if err := root.WriteFile(f.Name, f.Data, f.Mode); err != nil {
				return err
			}
		} else if err := os.WriteFile(full, f.Data, f.Mode); err != nil {
			// Top level: follow the user's own symlink (dotfiles), as push does.
			return err
		}
		if err := os.Chmod(full, f.Mode); err != nil {
			return err
		}
	}
	return nil
}
