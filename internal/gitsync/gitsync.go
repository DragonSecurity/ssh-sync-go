// Package gitsync keeps the local bundle repo in step with its remote.
package gitsync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
)

// State is how the local branch relates to origin's.
type State int

const (
	UpToDate State = iota // same commit, or nothing on the remote yet
	Ahead                 // local commits the remote lacks
	Behind                // remote commits we lack
	Diverged              // both
)

// Repo is the local bundle repo on one branch.
type Repo struct {
	r      *git.Repository
	branch plumbing.ReferenceName
	remote plumbing.ReferenceName
	dir    string
}

// Open opens dir and makes branch the one HEAD points at. Files are not touched.
func Open(dir, branch string) (*Repo, error) {
	r, err := git.PlainOpen(dir)
	if err != nil {
		return nil, err
	}
	g := &Repo{
		r:      r,
		branch: plumbing.NewBranchReferenceName(branch),
		remote: plumbing.NewRemoteReferenceName("origin", branch),
		dir:    dir,
	}
	head, err := r.Reference(plumbing.HEAD, false)
	if err != nil {
		return nil, err
	}
	if head.Target() == g.branch {
		return g, nil
	}
	// Switching away from a branch that has commits needs a real checkout.
	if _, err := r.Head(); err == nil {
		if _, err := r.Reference(g.branch, true); err == nil {
			wt, err := r.Worktree()
			if err != nil {
				return nil, err
			}
			return g, wt.Checkout(&git.CheckoutOptions{Branch: g.branch, Keep: true})
		}
	}
	return g, r.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, g.branch))
}

// Fetch updates origin's branch. An empty remote, or one without the branch, is fine.
func (g *Repo) Fetch() error {
	err := g.r.Fetch(&git.FetchOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{config.RefSpec(fmt.Sprintf("+%s:%s", g.branch, g.remote))},
		Tags:       git.NoTags,
	})
	var noRef git.NoMatchingRefSpecError
	if err == nil || errors.Is(err, git.NoErrAlreadyUpToDate) ||
		errors.Is(err, transport.ErrEmptyRemoteRepository) || errors.As(err, &noRef) {
		return nil
	}
	return fmt.Errorf("fetch from origin: %w", err)
}

// State compares the local branch with the last fetched remote one.
func (g *Repo) State() (State, error) {
	remote, err := g.r.Reference(g.remote, true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return UpToDate, nil
	} else if err != nil {
		return 0, err
	}
	local, err := g.r.Reference(g.branch, true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return Behind, nil
	} else if err != nil {
		return 0, err
	}
	if local.Hash() == remote.Hash() {
		return UpToDate, nil
	}
	lc, err := g.r.CommitObject(local.Hash())
	if err != nil {
		return 0, err
	}
	rc, err := g.r.CommitObject(remote.Hash())
	if err != nil {
		return 0, err
	}
	if anc, err := rc.IsAncestor(lc); err != nil {
		return 0, err
	} else if anc {
		return Ahead, nil
	}
	if anc, err := lc.IsAncestor(rc); err != nil {
		return 0, err
	} else if anc {
		return Behind, nil
	}
	return Diverged, nil
}

// TakeRemote moves the local branch to the remote's commit. Uncommitted edits to the
// keep files survive unless the remote changed the same file, which is an error.
func (g *Repo) TakeRemote(keep ...string) error {
	remote, err := g.r.Reference(g.remote, true)
	if err != nil {
		return err
	}
	var base plumbing.Hash
	if local, err := g.r.Reference(g.branch, true); err == nil {
		base = local.Hash()
	}
	edits := map[string][]byte{}
	for _, name := range keep {
		cur, err := os.ReadFile(filepath.Join(g.dir, name))
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		was, err := g.fileAt(base, name)
		if err != nil {
			return err
		}
		theirs, err := g.fileAt(remote.Hash(), name)
		if err != nil {
			return err
		}
		if string(cur) == was || string(cur) == theirs {
			continue
		}
		if theirs != was {
			return fmt.Errorf("%s has uncommitted edits and also changed on the remote; "+
				"move your copy aside, pull, then redo the edit", filepath.Join(g.dir, name))
		}
		edits[name] = cur
	}
	wt, err := g.r.Worktree()
	if err != nil {
		return err
	}
	if err := g.r.Storer.SetReference(plumbing.NewHashReference(g.branch, remote.Hash())); err != nil {
		return err
	}
	if err := wt.Reset(&git.ResetOptions{Commit: remote.Hash(), Mode: git.HardReset}); err != nil {
		return err
	}
	for name, b := range edits {
		if err := os.WriteFile(filepath.Join(g.dir, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// BackupBranch saves the current local branch under a new name and returns it.
func (g *Repo) BackupBranch() (string, error) {
	local, err := g.r.Reference(g.branch, true)
	if err != nil {
		return "", err
	}
	name := "backup/" + g.branch.Short() + "-" + time.Now().UTC().Format("20060102-150405")
	return name, g.r.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName(name), local.Hash()))
}

// CommitAndPush commits the named files (if they changed) and pushes the branch.
func (g *Repo) CommitAndPush(msg string, files ...string) error {
	wt, err := g.r.Worktree()
	if err != nil {
		return err
	}
	for _, f := range files {
		if _, err := wt.Add(f); err != nil {
			return fmt.Errorf("git add %s: %w", f, err)
		}
	}
	if _, err := wt.Commit(msg, &git.CommitOptions{}); err != nil && !errors.Is(err, git.ErrEmptyCommit) {
		return fmt.Errorf("commit: %w", err)
	}
	err = g.r.Push(&git.PushOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{config.RefSpec(fmt.Sprintf("%[1]s:%[1]s", g.branch))},
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return fmt.Errorf("push: %w", err)
	}
	return nil
}

// fileAt returns a file's content in a commit, or "" if either does not exist.
func (g *Repo) fileAt(h plumbing.Hash, name string) (string, error) {
	if h.IsZero() {
		return "", nil
	}
	c, err := g.r.CommitObject(h)
	if err != nil {
		return "", err
	}
	f, err := c.File(name)
	if err != nil {
		return "", nil
	}
	return f.Contents()
}
