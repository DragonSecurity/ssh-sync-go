package store

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

// BundlePathsFromManifest expands the manifest (paths and globs relative to ~/.ssh) to
// existing entries. Lines that match nothing are returned as missing.
func BundlePathsFromManifest() (paths, missing []string, err error) {
	rel, err := ReadManifest()
	if err != nil {
		return nil, nil, err
	}
	base := SSHDir()
	for _, rp := range rel {
		if !filepath.IsLocal(rp) {
			return nil, nil, fmt.Errorf("invalid manifest path: %q", rp)
		}
		matches, err := filepath.Glob(filepath.Join(base, rp))
		if err != nil {
			return nil, nil, fmt.Errorf("invalid manifest pattern %q: %w", rp, err)
		}
		if len(matches) == 0 {
			missing = append(missing, rp)
		}
		for _, m := range matches {
			r, err := filepath.Rel(base, m)
			if err != nil {
				return nil, nil, err
			}
			paths = append(paths, r)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), missing, nil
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

const includeLine = "Include ~/.ssh/ssh_sync.conf"

// IncludeActive reports whether ~/.ssh/config includes ssh_sync.conf for every host.
// An Include below a Host or Match line belongs to that block, so it does not count.
func IncludeActive() (bool, error) {
	b, err := os.ReadFile(filepath.Join(SSHDir(), "config"))
	if os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return includeActive(string(b)), nil
}

func includeActive(conf string) bool {
	for _, line := range strings.Split(conf, "\n") {
		f := strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" \t\r=\"", r) })
		if len(f) == 0 {
			continue
		}
		switch strings.ToLower(f[0]) {
		case "host", "match":
			return false
		case "include":
			for _, p := range f[1:] {
				if p == "ssh_sync.conf" || p == "~/.ssh/ssh_sync.conf" || p == ManagedConfigPath() {
					return true
				}
			}
		}
	}
	return false
}

// EnsureIncludeManaged makes ~/.ssh/config include ssh_sync.conf, adding the line at the
// top so it applies to every host. Existing content is left as it is.
func EnsureIncludeManaged() error {
	conf := filepath.Join(SSHDir(), "config")
	if err := os.MkdirAll(SSHDir(), 0o700); err != nil {
		return err
	}
	b, err := os.ReadFile(conf)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if includeActive(string(b)) {
		return nil
	}
	head := "# Added by ssh-sync (must stay above any Host line)\n" + includeLine + "\n"
	if len(b) > 0 {
		head += "\n"
	}
	return os.WriteFile(conf, append([]byte(head), b...), 0o600)
}
