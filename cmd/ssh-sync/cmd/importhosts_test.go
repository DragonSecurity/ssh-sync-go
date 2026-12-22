package cmd

import (
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func importFrom(source, in string, dry bool) error {
	importSource, importDryRun = source, dry
	c := &cobra.Command{}
	c.SetIn(strings.NewReader(in))
	c.SetOut(io.Discard)
	return runImportHosts(c, nil)
}

func TestImportOwnsOnlyItsSource(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	write(t, ssh("ssh_sync.conf"), "# my box\nHost mine\n  HostName 192.0.2.50\n  User me\n")

	must(t, importFrom("lab", "Host a\n  HostName 192.0.2.1\nHost b\n  HostName 192.0.2.2\n", false))
	must(t, importFrom("other", "Host c\n  HostName 192.0.2.3\n", false))
	// b vanished, a moved, and "MINE" clashes with the hand-made host.
	must(t, importFrom("lab", "Host a\n  HostName 192.0.2.11\nHost MINE\n  HostName 192.0.2.99\n", false))

	want := `# Managed by ssh-sync. Edit with 'ssh-sync add-host' etc.
# ssh-sync source: lab
Host a
  HostName 192.0.2.11

# ssh-sync source: other
Host c
  HostName 192.0.2.3

# my box
Host mine
  HostName 192.0.2.50
  User me

`
	if got := read(t, ssh("ssh_sync.conf")); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestImportLeavesFileAloneOnDryRunEmptyInputOrUnsupportedConfig(t *testing.T) {
	const lab = "# ssh-sync source: lab\nHost a\n  HostName 192.0.2.1\n"
	for name, tc := range map[string]struct {
		file, in string
		dry, ok  bool
	}{
		"dry run":           {lab, "Host z\n  HostName 192.0.2.9\n", true, true},
		"empty input":       {lab, "", false, false},
		"match in the file": {"Match user x\n  Port 1\n", "Host z\n  HostName 192.0.2.9\n", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			write(t, ssh("ssh_sync.conf"), tc.file)
			if err := importFrom("lab", tc.in, tc.dry); (err == nil) != tc.ok {
				t.Fatalf("err = %v", err)
			}
			if got := read(t, ssh("ssh_sync.conf")); got != tc.file {
				t.Fatalf("file changed:\n%s", got)
			}
		})
	}
}
