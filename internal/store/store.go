package store

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
)

func Home() string              { h, _ := os.UserHomeDir(); return h }
func RootDir() string           { return filepath.Join(Home(), ".ssh-sync") }
func RepoDir() string           { return filepath.Join(RootDir(), "repo") }
func SSHDir() string            { return filepath.Join(Home(), ".ssh") }
func ManifestPath() string      { return filepath.Join(RepoDir(), "manifest.txt") }
func RecipientsPath() string    { return filepath.Join(RepoDir(), "recipients.txt") }
func BundlePlainPath() string   { return filepath.Join(RepoDir(), "bundle.tgz") }
func BundleEncPath() string     { return filepath.Join(RepoDir(), "bundle.tgz.age") }
func ManagedConfigPath() string { return filepath.Join(SSHDir(), "ssh_sync.conf") }

func AgeIdentityPath() string {
	if v := os.Getenv("AGE_IDENTITIES_FILE"); v != "" {
		return v
	}
	return filepath.Join(Home(), ".config", "age", "key.txt")
}

func EnsureRepo() error {
	if fi, err := os.Stat(filepath.Join(RepoDir(), ".git")); err != nil || !fi.IsDir() {
		return fmt.Errorf("repo not initialized at %s (run 'ssh-sync init <remote>')", RepoDir())
	}
	return nil
}

func EnsureAgeIdentity() error {
	if _, err := os.Stat(AgeIdentityPath()); err != nil {
		return fmt.Errorf("missing age identity at %s (run 'ssh-sync keygen')", AgeIdentityPath())
	}
	return nil
}

// InitRepo initializes ~/.ssh-sync/repo if missing and sets origin remote.
func InitRepo(remoteURL string) error {
	if _, err := os.Stat(filepath.Join(RepoDir(), ".git")); os.IsNotExist(err) {
		if err := os.MkdirAll(RepoDir(), 0o755); err != nil {
			return err
		}
		r, err := git.PlainInit(RepoDir(), false)
		if err != nil {
			return err
		}
		if _, err := r.CreateRemote(&config.RemoteConfig{
			Name: "origin",
			URLs: []string{remoteURL},
		}); err != nil {
			return err
		}
		return nil
	}
	return nil
}

func ReadRecipients() ([]string, error) {
	b, err := os.ReadFile(RecipientsPath())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out, nil
}

func ReadManifest() ([]string, error) {
	b, err := os.ReadFile(ManifestPath())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out, nil
}

// BundlePathsFromManifest returns a list of relative paths (under ~/.ssh) to include.
func BundlePathsFromManifest() ([]string, error) {
	rel, err := ReadManifest()
	if err != nil {
		return nil, err
	}
	var out []string
	base := SSHDir()
	for _, rp := range rel {
		clean := filepath.Clean(rp)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return nil, fmt.Errorf("invalid manifest path: %q", rp)
		}
		full := filepath.Join(base, clean)
		if _, err := os.Stat(full); err != nil {
			// skip missing entries
			continue
		}
		out = append(out, clean)
	}
	// De-dup + stable
	sort.Strings(out)
	uniq := out[:0]
	var last string
	for _, p := range out {
		if p != last {
			uniq = append(uniq, p)
			last = p
		}
	}
	return uniq, nil
}

// CreateTarFromList writes a .tgz containing the given relative paths (files/dirs) from srcBase.
func CreateTarFromList(srcBase string, relPaths []string, destTarPath string) error {
	if len(relPaths) == 0 {
		return errors.New("no files to include")
	}
	dst, err := os.Create(destTarPath)
	if err != nil {
		return err
	}
	defer dst.Close()

	gzw := gzip.NewWriter(dst)
	defer gzw.Close()
	tw := tar.NewWriter(gzw)
	defer tw.Close()

	writeFile := func(full, rel string, fi os.FileInfo) error {
		hdr, err := tar.FileInfoHeader(fi, "")
		if err != nil {
			return err
		}
		// Force relative name inside tar
		hdr.Name = rel
		// Set sane perms
		if strings.HasSuffix(rel, ".pub") || rel == "known_hosts" || rel == "config" {
			hdr.Mode = 0o644
		} else {
			hdr.Mode = 0o600
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			f, err := os.Open(full)
			if err != nil {
				return err
			}
			_, err = io.Copy(tw, f)
			_ = f.Close()
			return err
		}
		return nil
	}

	for _, rp := range relPaths {
		full := filepath.Join(srcBase, rp)
		info, err := os.Lstat(full)
		if err != nil {
			continue
		}
		if info.IsDir() {
			filepath.WalkDir(full, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					return nil
				}
				fi, _ := d.Info()
				rel, _ := filepath.Rel(srcBase, path)
				return writeFile(path, rel, fi)
			})
		} else {
			if err := writeFile(full, rp, info); err != nil {
				return err
			}
		}
	}
	return nil
}

// ExtractTarToDir extracts a .tgz into dest (creates dest).
func ExtractTarToDir(tgzPath, dest string) error {
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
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
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.Clean(hdr.Name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode))
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			return err
		}
		out.Close()
	}
	return nil
}

// FixKeyPerms enforces strict perms: 0600 for private-ish, 0644 for .pub/known_hosts/config.
func FixKeyPerms(dir string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		full := filepath.Join(dir, name)
		mode := os.FileMode(0o600)
		if strings.HasSuffix(name, ".pub") || name == "known_hosts" || name == "config" {
			mode = 0o644
		}
		_ = os.Chmod(full, mode)
	}
	return nil
}

// ----- Helpers used by UI/TUI -----

// ListPrivateKeys returns private key filenames in ~/.ssh (excludes .pub/config/known_hosts).
func ListPrivateKeys() ([]string, error) {
	ents, err := os.ReadDir(SSHDir())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".pub") || name == "config" || name == "known_hosts" {
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}

// DefaultEditor returns $EDITOR or "vi".
func DefaultEditor() string {
	if e := os.Getenv("EDITOR"); e != "" {
		return e
	}
	return "vi"
}

// FileExists returns true if the path exists.
func FileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// EnsureIncludeManaged makes sure ~/.ssh/config includes ssh_sync.conf.
// If ~/.ssh/config doesn't exist, it creates it with the Include line.
func EnsureIncludeManaged() error {
	conf := filepath.Join(SSHDir(), "config")
	if err := os.MkdirAll(SSHDir(), 0o700); err != nil {
		return err
	}

	includeLine := "Include ~/.ssh/ssh_sync.conf"

	// Create new config with Include line if missing
	if _, err := os.Stat(conf); os.IsNotExist(err) {
		content := "# Created by ssh-sync\n" + includeLine + "\n"
		return os.WriteFile(conf, []byte(content), 0o600)
	}

	// Append Include line if it isn't already present
	b, err := os.ReadFile(conf)
	if err != nil {
		return err
	}
	if strings.Contains(string(b), includeLine) {
		return nil
	}
	f, err := os.OpenFile(conf, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("\n# Added by ssh-sync\n" + includeLine + "\n")
	return err
}
