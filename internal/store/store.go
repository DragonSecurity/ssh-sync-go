package store

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func Home() string              { h, _ := os.UserHomeDir(); return h }
func RootDir() string           { return filepath.Join(Home(), ".ssh-sync") }
func RepoDir() string           { return filepath.Join(RootDir(), "repo") }
func SSHDir() string            { return filepath.Join(Home(), ".ssh") }
func ManifestPath() string      { return filepath.Join(RepoDir(), "manifest.txt") }
func RecipientsPath() string    { return filepath.Join(RepoDir(), "recipients.txt") }
func BundlePlainPath() string   { return filepath.Join(RepoDir(), "bundle.tgz") }
func BundleEncPath() string     { return filepath.Join(RepoDir(), "bundle.tgz.age") }
func ScriptCopyPath() string    { return filepath.Join(RepoDir(), "ssh-sync") }
func ManagedConfigPath() string { return filepath.Join(SSHDir(), "ssh_sync.conf") }

func AgeIdentityPath() string {
	if v := os.Getenv("AGE_IDENTITIES_FILE"); v != "" {
		return v
	}
	return filepath.Join(Home(), ".config", "age", "key.txt")
}

func SelfPath() string {
	p, _ := exec.LookPath("ssh-sync")
	return p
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
		target := filepath.Join(dest, hdr.Name)
		if hdr.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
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
		if name == "config" || name == "known_hosts" || strings.HasSuffix(name, ".pub") {
			continue
		}
		_ = os.Chmod(filepath.Join(dir, name), 0o600)
	}
	return nil
}

// SelfUpdate replaces installed ssh-sync with repo copy if changed.
func SelfUpdate() error {
	repoScript := ScriptCopyPath()
	self := SelfPath()
	if self == "" {
		return nil
	}
	if _, err := os.Stat(repoScript); err != nil {
		return nil
	}
	src, _ := os.ReadFile(repoScript)
	dst, _ := os.ReadFile(self)
	if string(src) == string(dst) {
		return nil
	}
	backup := self + ".bak"
	_ = os.WriteFile(backup, dst, 0o755)
	tmp := self + ".tmp"
	if err := os.WriteFile(tmp, src, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, self); err != nil {
		return err
	}
	fmt.Println("Updated ssh-sync (backup at", backup+")")
	return nil
}

func EnsureIncludeManaged() error {
	conf := filepath.Join(SSHDir(), "config")
	if err := os.MkdirAll(SSHDir(), 0o700); err != nil {
		return err
	}

	// Create config if missing
	if _, err := os.Stat(conf); os.IsNotExist(err) {
		content := "# Created by ssh-sync\nInclude ~/.ssh/ssh_sync.conf\n"
		return os.WriteFile(conf, []byte(content), 0o600)
	}

	b, err := os.ReadFile(conf)
	if err != nil {
		return err
	}
	if strings.Contains(string(b), "Include ~/.ssh/ssh_sync.conf") {
		return nil
	}
	f, err := os.OpenFile(conf, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("\n# Added by ssh-sync\nInclude ~/.ssh/ssh_sync.conf\n")
	return err
}

// ListPrivateKeys returns private key filenames in ~/.ssh (no .pub/config/known_hosts)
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

func FileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func DefaultEditor() string {
	if e := os.Getenv("EDITOR"); e != "" {
		return e
	}
	return "vi"
}
