package cmd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// lab is a bare remote plus any number of "machines", each with its own HOME.
type lab struct {
	t      *testing.T
	remote string
	id     *age.X25519Identity
	idPath string
}

func newLab(t *testing.T) *lab {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	if _, err := git.PlainInit(remote, true); err != nil {
		t.Fatal(err)
	}
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	idPath := filepath.Join(t.TempDir(), "key.txt")
	write(t, idPath, id.String()+"\n")
	t.Setenv("AGE_IDENTITIES_FILE", idPath)
	t.Setenv("SSH_SYNC_BRANCH", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	return &lab{t, remote, id, idPath}
}

// machine creates a HOME with an initialized repo and returns it; use() switches to it.
func (l *lab) machine() string {
	home := l.t.TempDir()
	l.use(home)
	write(l.t, filepath.Join(home, ".gitconfig"), "[user]\n\tname = t\n\temail = t@example.invalid\n")
	if err := os.MkdirAll(store.SSHDir(), 0o700); err != nil {
		l.t.Fatal(err)
	}
	must(l.t, runInit(nil, []string{l.remote}))
	return home
}

func (l *lab) use(home string) { l.t.Setenv("HOME", home) }

// seed writes manifest + recipients the way a user would before the first push.
func (l *lab) seed(manifest ...string) {
	write(l.t, store.ManifestPath(), strings.Join(manifest, "\n")+"\n")
	write(l.t, store.RecipientsPath(), l.id.Recipient().String()+"\n")
}

func ssh(name string) string { return filepath.Join(store.SSHDir(), name) }

func write(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	must(t, os.WriteFile(path, []byte(content), 0o600))
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestPullPicksUpLaterPushes(t *testing.T) {
	l := newLab(t)
	a := l.machine()
	l.seed("ssh_sync.conf")
	write(t, ssh("ssh_sync.conf"), "Host one\n  HostName 192.0.2.1\n")
	must(t, runPush(nil, nil))

	b := l.machine()
	must(t, runPull(nil, nil))

	l.use(a)
	write(t, ssh("ssh_sync.conf"), "Host two\n  HostName 192.0.2.2\n")
	must(t, runPush(nil, nil))

	l.use(b)
	must(t, runPull(nil, nil))
	if got := read(t, ssh("ssh_sync.conf")); !strings.Contains(got, "192.0.2.2") {
		t.Fatalf("second pull did not apply the newer bundle:\n%s", got)
	}
}

func TestPullReportsFetchFailure(t *testing.T) {
	l := newLab(t)
	l.machine()
	l.seed("ssh_sync.conf")
	write(t, ssh("ssh_sync.conf"), "Host one\n  HostName 192.0.2.1\n")
	must(t, runPush(nil, nil))
	must(t, os.Rename(l.remote, l.remote+".gone"))
	if err := runPull(nil, nil); err == nil {
		t.Fatal("pull claimed success although the remote is unreachable")
	}
}

func TestPullKeepsDifferingLocalFilesButAppliesTheRest(t *testing.T) {
	l := newLab(t)
	l.machine()
	l.seed("known_hosts", "ssh_sync.conf")
	write(t, ssh("known_hosts"), "from-a\n")
	write(t, ssh("ssh_sync.conf"), "Host one\n  HostName 192.0.2.1\n")
	must(t, runPush(nil, nil))

	l.machine()
	write(t, ssh("known_hosts"), "from-b\n")
	must(t, runPull(nil, nil))
	if got := read(t, ssh("known_hosts")); got != "from-b\n" {
		t.Fatalf("local known_hosts was overwritten without --force: %q", got)
	}
	if got := read(t, ssh("ssh_sync.conf")); !strings.Contains(got, "192.0.2.1") {
		t.Fatalf("hosts not applied: %q", got)
	}
}

func TestPullKeepsUncommittedManifestEdit(t *testing.T) {
	l := newLab(t)
	a := l.machine()
	l.seed("ssh_sync.conf")
	write(t, ssh("ssh_sync.conf"), "Host one\n  HostName 192.0.2.1\n")
	must(t, runPush(nil, nil))
	b := l.machine()
	must(t, runPull(nil, nil))
	write(t, store.ManifestPath(), "ssh_sync.conf\nid_new\n")
	l.use(a)
	must(t, runPush(nil, nil))
	l.use(b)
	must(t, runPull(nil, nil))
	if got := read(t, store.ManifestPath()); got != "ssh_sync.conf\nid_new\n" {
		t.Fatalf("pull discarded the manifest edit: %q", got)
	}
}

func TestManifestGlobsAreExpanded(t *testing.T) {
	l := newLab(t)
	l.machine()
	l.seed("*.pub")
	write(t, ssh("id_a.pub"), "PUB-A\n")
	must(t, runPush(nil, nil))
	l.machine()
	must(t, runPull(nil, nil))
	if got := read(t, ssh("id_a.pub")); got != "PUB-A\n" {
		t.Fatalf("got %q", got)
	}
}

func TestSymlinkedFileIsSyncedWithItsContent(t *testing.T) {
	l := newLab(t)
	home := l.machine()
	l.seed("known_hosts")
	write(t, filepath.Join(home, "dotfiles", "known_hosts"), "real content\n")
	must(t, os.Symlink(filepath.Join(home, "dotfiles", "known_hosts"), ssh("known_hosts")))
	must(t, runPush(nil, nil))
	l.machine()
	must(t, runPull(nil, nil))
	if got := read(t, ssh("known_hosts")); got != "real content\n" {
		t.Fatalf("got %q", got)
	}
}

// Plaintext keys must never be written outside ~/.ssh. With no usable temp dir,
// any code path that spills the bundle there fails.
func TestPlaintextBundleNeverTouchesTempDir(t *testing.T) {
	l := newLab(t)
	a, b := l.machine(), l.machine()
	t.Setenv("TMPDIR", filepath.Join(l.remote, "does-not-exist"))
	l.use(a)
	l.seed("id_a")
	write(t, ssh("id_a"), "SECRET\n")
	must(t, runPush(nil, nil))
	must(t, runVerify(nil, nil))
	l.use(b)
	must(t, runPull(nil, nil))
	if got := read(t, ssh("id_a")); got != "SECRET\n" {
		t.Fatalf("got %q", got)
	}
}

// Recipients are public, so anyone who can write to the git repo can forge a bundle.
func TestPullRejectsPathsOutsideSSHDir(t *testing.T) {
	for _, name := range []string{"../evil", "sub/../../evil", "./../evil"} {
		t.Run(name, func(t *testing.T) {
			l := newLab(t)
			l.forge(name, "owned")
			home := l.machine()
			err := runPull(nil, nil)
			if _, statErr := os.Stat(filepath.Join(home, "evil")); statErr == nil {
				t.Fatal("bundle wrote outside ~/.ssh")
			}
			if err == nil {
				t.Fatal("pull accepted a malicious bundle")
			}
		})
	}
}

func TestPullAcceptsSubdirectories(t *testing.T) {
	l := newLab(t)
	l.forge("conf.d/work", "Host w\n")
	l.machine()
	must(t, runPull(nil, nil))
	if got := read(t, ssh("conf.d/work")); got != "Host w\n" {
		t.Fatalf("got %q", got)
	}
}

// forge commits a hand-built bundle straight to the remote.
func (l *lab) forge(name, content string) {
	t := l.t
	t.Helper()
	var plain, enc bytes.Buffer
	gz := gzip.NewWriter(&plain)
	tw := tar.NewWriter(gz)
	must(t, tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(content)), Typeflag: tar.TypeReg}))
	_, err := tw.Write([]byte(content))
	must(t, err)
	must(t, tw.Close())
	must(t, gz.Close())
	w, err := age.Encrypt(&enc, l.id.Recipient())
	must(t, err)
	_, err = w.Write(plain.Bytes())
	must(t, err)
	must(t, w.Close())

	dir := t.TempDir()
	r, err := git.PlainInit(dir, false)
	must(t, err)
	must(t, r.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, "refs/heads/main")))
	write(t, filepath.Join(dir, "bundle.tgz.age"), enc.String())
	write(t, filepath.Join(dir, "manifest.txt"), "x\n")
	write(t, filepath.Join(dir, "recipients.txt"), l.id.Recipient().String()+"\n")
	wt, err := r.Worktree()
	must(t, err)
	must(t, wt.AddGlob("."))
	_, err = wt.Commit("forged", &git.CommitOptions{Author: &object.Signature{Name: "x", Email: "x@example.invalid", When: time.Now()}})
	must(t, err)
	_, err = r.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{l.remote}})
	must(t, err)
	must(t, r.Push(&git.PushOptions{RemoteName: "origin", RefSpecs: []config.RefSpec{"refs/heads/main:refs/heads/main"}}))
}

func addHost(t *testing.T, name string) {
	t.Helper()
	hName, hHostName, hUser, hPort, hIdentity, hProxyJump, hSet = name, "192.0.2.9", "", "", "", "", nil
	must(t, runAddHost(nil, nil))
}

// An Include after a Host line belongs to that Host block and only applies to it.
func TestIncludeIsPlacedBeforeAnyHostBlock(t *testing.T) {
	for name, conf := range map[string]string{
		"no include yet":        "Host last\n  User x\n",
		"include in host block": "Host last\n  User x\n\n# Added by ssh-sync\nInclude ~/.ssh/ssh_sync.conf\n",
		"commented out":         "#Include ~/.ssh/ssh_sync.conf\nHost last\n  User x\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			write(t, ssh("config"), conf)
			addHost(t, "new")
			got := read(t, ssh("config"))
			inc := strings.Index("\n"+got, "\nInclude ~/.ssh/ssh_sync.conf")
			host := strings.Index("\n"+got, "\nHost last")
			if inc < 0 || inc > host {
				t.Fatalf("Include is not global:\n%s", got)
			}
			if !strings.HasSuffix(got, conf) {
				t.Fatalf("existing config was altered:\n%s", got)
			}
		})
	}
}

func TestIncludeIsNotDuplicated(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	conf := "Include ~/.ssh/ssh_sync.conf\nHost last\n  User x\n"
	write(t, ssh("config"), conf)
	addHost(t, "new")
	if got := read(t, ssh("config")); got != conf {
		t.Fatalf("config changed:\n%s", got)
	}
}

func TestRewritingHostsKeepsRepeatedDirectives(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	write(t, ssh("ssh_sync.conf"), "Host db\n  LocalForward 1 a:1\n  LocalForward 2 b:2\n  IdentityFile /k1\n  IdentityFile /k2\n")
	addHost(t, "new")
	got := read(t, ssh("ssh_sync.conf"))
	for _, want := range []string{"1 a:1", "2 b:2", "/k1", "/k2"} {
		if !strings.Contains(got, want) {
			t.Errorf("lost %q:\n%s", want, got)
		}
	}
}

// ssh uses the first value it finds, so "Host *" defaults have to come last.
func TestWildcardHostsAreWrittenLast(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	write(t, ssh("ssh_sync.conf"), "Host *\n  User fallback\n")
	addHost(t, "zeta")
	got := read(t, ssh("ssh_sync.conf"))
	if strings.Index(got, "Host *") < strings.Index(got, "Host zeta") {
		t.Fatalf("wildcard precedes specific host:\n%s", got)
	}
}

func TestDivergedMachineRecoversWithTakeRemote(t *testing.T) {
	l := newLab(t)
	a := l.machine()
	l.seed("ssh_sync.conf")
	write(t, ssh("ssh_sync.conf"), "Host one\n  HostName 192.0.2.1\n")
	must(t, runPush(nil, nil))
	b := l.machine()
	must(t, runPull(nil, nil))

	l.use(a)
	write(t, ssh("ssh_sync.conf"), "Host two\n  HostName 192.0.2.2\n")
	must(t, runPush(nil, nil))

	l.use(b)
	if err := runPush(nil, nil); err == nil {
		t.Fatal("push from a stale machine must be refused")
	}
	// What the old version did: commit locally, then fail to push.
	r, err := git.PlainOpen(store.RepoDir())
	must(t, err)
	wt, err := r.Worktree()
	must(t, err)
	write(t, store.ManifestPath(), "ssh_sync.conf\nlocal\n")
	_, err = wt.Add("manifest.txt")
	must(t, err)
	stale, err := wt.Commit("stale", &git.CommitOptions{})
	must(t, err)

	if err := runPull(nil, nil); err == nil {
		t.Fatal("pull must not resolve a divergence silently")
	}
	takeRemote = true
	defer func() { takeRemote = false }()
	must(t, runPull(nil, nil))
	if got := read(t, ssh("ssh_sync.conf")); !strings.Contains(got, "192.0.2.2") {
		t.Fatalf("remote bundle not applied: %q", got)
	}
	refs, err := r.Branches()
	must(t, err)
	kept := false
	must(t, refs.ForEach(func(ref *plumbing.Reference) error {
		kept = kept || (strings.HasPrefix(ref.Name().Short(), "backup/") && ref.Hash() == stale)
		return nil
	}))
	if !kept {
		t.Fatal("local commits were not kept on a backup branch")
	}
	must(t, runPush(nil, nil))
}
