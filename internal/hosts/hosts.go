package hosts

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Host struct {
	Name         string
	HostName     string
	User         string
	Port         string
	IdentityFile string
	ProxyJump    string
	Extras       map[string]string // arbitrary key=val
}

// Parse a simple ssh config subset from a managed file.
func Load(path string) ([]Host, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return []Host{}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var hosts []Host
	var cur *Host
	kvRe := regexp.MustCompile(`^\s*([A-Za-z][A-Za-z0-9]+)\s+(.*?)\s*$`)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "Host ") {
			name := strings.TrimSpace(strings.TrimPrefix(line, "Host"))
			if cur != nil && cur.Name != "" {
				hosts = appendOrReplace(hosts, *cur)
			}
			cur = &Host{Name: name, Extras: map[string]string{}}
			continue
		}
		if cur == nil {
			// ignore lines outside Host blocks
			continue
		}
		if m := kvRe.FindStringSubmatch(line); m != nil {
			key := strings.ToLower(m[1])
			val := m[2]
			switch key {
			case "hostname":
				cur.HostName = val
			case "user":
				cur.User = val
			case "port":
				cur.Port = val
			case "identityfile":
				cur.IdentityFile = expandTilde(val)
			case "proxyjump":
				cur.ProxyJump = val
			default:
				if cur.Extras == nil {
					cur.Extras = map[string]string{}
				}
				cur.Extras[cTitle(key)] = val
			}
		}
	}
	if cur != nil && cur.Name != "" {
		hosts = appendOrReplace(hosts, *cur)
	}
	return hosts, sc.Err()
}

func Save(path string, list []Host) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Sort by name for determinism
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	var b strings.Builder
	b.WriteString("# Managed by ssh-sync. Edit with 'ssh-sync add-host' etc.\n")
	for _, h := range list {
		if strings.TrimSpace(h.Name) == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("Host %s\n", h.Name))
		if h.HostName != "" {
			b.WriteString(fmt.Sprintf("  HostName %s\n", h.HostName))
		}
		if h.User != "" {
			b.WriteString(fmt.Sprintf("  User %s\n", h.User))
		}
		if h.Port != "" {
			b.WriteString(fmt.Sprintf("  Port %s\n", h.Port))
		}
		if h.IdentityFile != "" {
			b.WriteString(fmt.Sprintf("  IdentityFile %s\n", collapseTilde(h.IdentityFile)))
		}
		if h.ProxyJump != "" {
			b.WriteString(fmt.Sprintf("  ProxyJump %s\n", h.ProxyJump))
		}
		// extras (stable order)
		keys := make([]string, 0, len(h.Extras))
		for k := range h.Extras {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := h.Extras[k]
			if v != "" {
				b.WriteString(fmt.Sprintf("  %s %s\n", cTitle(k), v))
			}
		}
		b.WriteString("\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func Upsert(list []Host, item Host) []Host {
	return appendOrReplace(list, item)
}

func Remove(list []Host, name string) []Host {
	out := make([]Host, 0, len(list))
	for _, h := range list {
		if !strings.EqualFold(h.Name, name) {
			out = append(out, h)
		}
	}
	return out
}

func appendOrReplace(list []Host, item Host) []Host {
	replaced := false
	for i := range list {
		if strings.EqualFold(list[i].Name, item.Name) {
			list[i] = item
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, item)
	}
	return list
}

func cTitle(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func expandTilde(p string) string {
	if strings.HasPrefix(p, "~"+string(os.PathSeparator)) || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, strings.TrimPrefix(p, "~"+string(os.PathSeparator)))
	}
	return p
}

func collapseTilde(p string) string {
	home, _ := os.UserHomeDir()
	if strings.HasPrefix(p, home+string(os.PathSeparator)) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
