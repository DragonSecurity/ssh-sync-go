package hosts

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	Extras       map[string][]string // any other directive; ssh allows repeats
	Source       string              // set for hosts owned by import-hosts
	Comments     []string            // "#" lines belonging to the block
}

const (
	header       = "# Managed by ssh-sync. Edit with 'ssh-sync add-host' etc."
	sourcePrefix = "# ssh-sync source: "
)

var kvRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9]*)(?:\s*=\s*|\s+)(.+)$`)

// Load reads a managed ssh config file. A missing file is an empty list.
func Load(path string) ([]Host, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return []Host{}, nil
	} else if err != nil {
		return nil, err
	}
	defer f.Close()
	list, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return list, nil
}

// Parse reads Host blocks. Anything it could not write back faithfully (Match blocks,
// directives outside a Host) is an error, because callers rewrite the whole file.
func Parse(r io.Reader) ([]Host, error) {
	var list []Host
	var cur *Host
	var pending []string // comments seen since the last directive
	source := ""
	flush := func() {
		if cur != nil {
			list = appendOrReplace(list, *cur)
		}
	}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line == header {
			continue
		}
		if s, ok := strings.CutPrefix(line, sourcePrefix); ok {
			source = s
			continue
		}
		if strings.HasPrefix(line, "#") {
			pending = append(pending, line)
			continue
		}
		m := kvRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("line %d: cannot parse %q", n, line)
		}
		key, val := strings.ToLower(m[1]), m[2]
		if key == "host" {
			flush()
			cur = &Host{Name: val, Extras: map[string][]string{}, Source: source, Comments: pending}
			pending, source = nil, ""
			continue
		}
		if key == "match" || cur == nil {
			return nil, fmt.Errorf("line %d: only Host blocks are supported here; move %q to ~/.ssh/config", n, line)
		}
		cur.Comments = append(cur.Comments, pending...)
		pending = nil
		field := map[string]*string{
			"hostname": &cur.HostName, "user": &cur.User, "port": &cur.Port,
			"identityfile": &cur.IdentityFile, "proxyjump": &cur.ProxyJump,
		}[key]
		if key == "identityfile" {
			val = expandTilde(val)
		}
		switch {
		case field != nil && *field == "":
			*field = val
		case field != nil && key != "identityfile":
			// ssh uses the first value; a repeat has no effect
		default:
			cur.Extras[cTitle(key)] = append(cur.Extras[cTitle(key)], val)
		}
	}
	if cur != nil {
		cur.Comments = append(cur.Comments, pending...)
	}
	flush()
	return list, sc.Err()
}

func Save(path string, list []Host) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(Format(list)), 0o600)
}

// Format renders hosts sorted by name, patterns last: ssh takes the first value it finds,
// so "Host *" defaults ahead of a specific host would override it.
func Format(list []Host) string {
	list = slices.Clone(list)
	pattern := func(h Host) bool { return strings.ContainsAny(h.Name, "*?!") }
	sort.SliceStable(list, func(i, j int) bool {
		pi, pj := pattern(list[i]), pattern(list[j])
		if pi != pj {
			return pj
		}
		if pi {
			return false // order between patterns is meaningful, keep it
		}
		return list[i].Name < list[j].Name
	})
	var b strings.Builder
	b.WriteString(header + "\n")
	line := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "  %s %s\n", k, v)
		}
	}
	for _, h := range list {
		if strings.TrimSpace(h.Name) == "" {
			continue
		}
		for _, c := range h.Comments {
			b.WriteString(c + "\n")
		}
		if h.Source != "" {
			b.WriteString(sourcePrefix + h.Source + "\n")
		}
		fmt.Fprintf(&b, "Host %s\n", h.Name)
		line("HostName", h.HostName)
		line("User", h.User)
		line("Port", h.Port)
		line("IdentityFile", collapseTilde(h.IdentityFile))
		line("ProxyJump", h.ProxyJump)
		for _, k := range slices.Sorted(maps.Keys(h.Extras)) {
			for _, v := range h.Extras[k] {
				line(cTitle(k), collapseTilde(v))
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Changes is what a Merge did, by host name.
type Changes struct{ Added, Updated, Removed, Skipped []string }

// Merge makes the hosts owned by source equal to incoming: new ones are added, changed ones
// updated, vanished ones removed. Hosts owned by anyone else are never touched; a name
// clash with one is reported as skipped.
func Merge(list, incoming []Host, source string) ([]Host, Changes) {
	var ch Changes
	var out []Host
	index := func(l []Host, name string) int {
		return slices.IndexFunc(l, func(h Host) bool { return strings.EqualFold(h.Name, name) })
	}
	for _, h := range list {
		if h.Source == source && index(incoming, h.Name) < 0 {
			ch.Removed = append(ch.Removed, h.Name)
			continue
		}
		out = append(out, h)
	}
	for _, h := range incoming {
		h.Source = source
		i := index(out, h.Name)
		switch {
		case i < 0:
			out = append(out, h)
			ch.Added = append(ch.Added, h.Name)
		case out[i].Source != source:
			ch.Skipped = append(ch.Skipped, h.Name)
		case Format([]Host{out[i]}) != Format([]Host{h}):
			out[i] = h
			ch.Updated = append(ch.Updated, h.Name)
		}
	}
	return out, ch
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
