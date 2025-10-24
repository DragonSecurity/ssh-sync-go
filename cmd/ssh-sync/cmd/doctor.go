package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/DragonSecurity/ssh-sync-go/internal/ageutil"
	"github.com/DragonSecurity/ssh-sync-go/internal/store"
	"github.com/go-git/go-git/v5"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "doctor",
		Short: "Run a full health check (age, git, branch, includes, perms, recipients, bundle)",
		RunE:  runDoctor,
	})
}

type check struct {
	name string
	ok   bool
	msg  string
	fix  string
}

func runDoctor(cmd *cobra.Command, args []string) error {
	var checks []check

	// repo
	if err := store.EnsureRepo(); err != nil {
		checks = append(checks, check{"Repo initialized", false, err.Error(), "ssh-sync init <git-remote>"})
	} else {
		checks = append(checks, check{"Repo initialized", true, store.RepoDir(), ""})
	}

	// Active branch
	checks = append(checks, check{"Branch", true, currentBranch(), ""})

	// git remote origin & fetch
	if r, err := git.PlainOpen(store.RepoDir()); err == nil {
		if rem, err := r.Remote("origin"); err == nil && len(rem.Config().URLs) > 0 {
			checks = append(checks, check{"Remote 'origin'", true, rem.Config().URLs[0], ""})
		} else {
			checks = append(checks, check{"Remote 'origin'", false, "missing", "git -C ~/.ssh-sync/repo remote add origin <url>"})
		}
		err = r.Fetch(&git.FetchOptions{RemoteName: "origin"})
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "already up-to-date") && !strings.Contains(strings.ToLower(err.Error()), "up to date") {
			checks = append(checks, check{"Fetch from origin", false, err.Error(), "check network/credentials"})
		} else {
			checks = append(checks, check{"Fetch from origin", true, "ok", ""})
		}
	} else {
		checks = append(checks, check{"Git repo openable", false, err.Error(), ""})
	}

	// age identity present
	idPath := store.AgeIdentityPath()
	if !store.FileExists(idPath) {
		checks = append(checks, check{"Age identity", false, "missing at " + idPath, "ssh-sync keygen"})
	} else {
		checks = append(checks, check{"Age identity", true, idPath, ""})
	}

	// recipients present + count
	recips, recErr := store.ReadRecipients()
	if recErr != nil || len(recips) == 0 {
		checks = append(checks, check{"Recipients", false, "none in " + store.RecipientsPath(), "echo age1... >> ~/.ssh-sync/repo/recipients.txt"})
	} else {
		checks = append(checks, check{"Recipients", true, fmt.Sprintf("%d recipients", len(recips)), ""})
	}

	// Ensure identity public key(s) are in recipients.txt
	if store.FileExists(idPath) && recErr == nil {
		identsRecs, err := ageutil.ExportRecipients(idPath, "") // returns string of recipients\n
		if err != nil {
			checks = append(checks, check{"Identity ↔ Recipients", false, "failed to parse identity: " + err.Error(), ""})
		} else {
			missing := diffMissing(linesSplit(identsRecs), recips)
			if len(missing) == 0 {
				checks = append(checks, check{"Identity ↔ Recipients", true, "identity recipients present", ""})
			} else {
				checks = append(checks, check{
					"Identity ↔ Recipients",
					false,
					"missing: " + strings.Join(missing, ", "),
					`for r in ` + strings.Join(missing, " ") + `; do echo "$r" >> ~/.ssh-sync/repo/recipients.txt; done`,
				})
			}
		}
	}

	// include managed file
	if err := store.EnsureIncludeManaged(); err != nil {
		checks = append(checks, check{"Include ssh_sync.conf", false, err.Error(), ""})
	} else {
		checks = append(checks, check{"Include ssh_sync.conf", true, filepath.Join(store.SSHDir(), "config") + " includes ssh_sync.conf", ""})
	}

	// managed file present (warn if not listed in manifest)
	inManifest := false
	if pats, err := store.ReadManifest(); err == nil {
		for _, p := range pats {
			if p == "ssh_sync.conf" {
				inManifest = true
				break
			}
		}
	}
	if store.FileExists(store.ManagedConfigPath()) {
		if inManifest {
			checks = append(checks, check{"Managed file", true, "ssh_sync.conf present & in manifest", ""})
		} else {
			checks = append(checks, check{"Managed file", false, "ssh_sync.conf present but NOT in manifest", "echo ssh_sync.conf >> ~/.ssh-sync/repo/manifest.txt"})
		}
	} else {
		checks = append(checks, check{"Managed file", true, "will be created on first add-host", ""})
	}

	// bundle presence
	if store.FileExists(store.BundleEncPath()) {
		checks = append(checks, check{"Encrypted bundle", true, filepath.Base(store.BundleEncPath()), ""})
	} else {
		checks = append(checks, check{"Encrypted bundle", false, "not found in repo", "ssh-sync push"})
	}

	// file perms in ~/.ssh (private keys 600)
	if keys, err := store.ListPrivateKeys(); err == nil {
		bad := []string{}
		for _, k := range keys {
			p := filepath.Join(store.SSHDir(), k)
			if fi, err := os.Stat(p); err == nil {
				if fi.Mode().Perm() != 0o600 {
					bad = append(bad, k)
				}
			}
		}
		if len(bad) == 0 {
			checks = append(checks, check{"Private key perms", true, "600 ok", ""})
		} else {
			checks = append(checks, check{"Private key perms", false, "fix these: " + strings.Join(bad, ", "), "chmod 600 ~/.ssh/<key> ..."})
		}
	}

	// editor available for TUI actions
	editor := store.DefaultEditor()
	if _, err := exec.LookPath(strings.Fields(editor)[0]); err != nil {
		checks = append(checks, check{
			"$EDITOR available", false,
			editor + " not found in PATH",
			`export EDITOR="nano"  # or vim, code -w, etc.`,
		})
	} else {
		if os.Getenv("EDITOR") == "" {
			checks = append(checks, check{"$EDITOR set", true, "using default: " + editor, `export EDITOR="vim"`})
		} else {
			checks = append(checks, check{"$EDITOR set", true, os.Getenv("EDITOR"), ""})
		}
		checks = append(checks, check{"$EDITOR available", true, editor, ""})
	}

	// print
	okIcon, badIcon := "✅", "❌"
	for _, c := range checks {
		icon := okIcon
		if !c.ok {
			icon = badIcon
		}
		fmt.Printf("%s %-24s — %s\n", icon, c.name, c.msg)
		if !c.ok && c.fix != "" {
			fmt.Printf("   ↳ fix: %s\n", c.fix)
		}
	}

	// exit non-zero if any failed
	for _, c := range checks {
		if !c.ok {
			return fmt.Errorf("one or more checks failed")
		}
	}
	return nil
}

func linesSplit(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func diffMissing(idRecs, fileRecs []string) []string {
	set := map[string]struct{}{}
	for _, r := range fileRecs {
		set[strings.TrimSpace(r)] = struct{}{}
	}
	var missing []string
	for _, r := range idRecs {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if _, ok := set[r]; !ok {
			missing = append(missing, r)
		}
	}
	return missing
}
