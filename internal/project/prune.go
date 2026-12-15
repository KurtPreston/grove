package project

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// WorktreeCreatedAt returns when the worktree at wtPath was created, using the
// mtime of its .git file (written once by `git worktree add` and untouched by
// normal git operations). Falls back to wtPath's own mtime if .git is missing.
func WorktreeCreatedAt(wtPath string) (time.Time, bool) {
	if info, err := os.Stat(filepath.Join(wtPath, ".git")); err == nil {
		return info.ModTime(), true
	}
	if info, err := os.Stat(wtPath); err == nil {
		return info.ModTime(), true
	}
	return time.Time{}, false
}

// CommitTime returns the committer timestamp of rev, or (zero, false) if rev
// cannot be resolved.
func (p *Project) CommitTime(rev string) (time.Time, bool) {
	out, err := GitOut(p.Base, "--git-dir=.", "log", "-1", "--format=%ct", rev)
	if err != nil {
		return time.Time{}, false
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(sec, 0), true
}

// LocalOriginBranches returns origin branch names related to local heads:
// same-named branches and any differently named upstreams on origin.
func (p *Project) LocalOriginBranches() ([]string, error) {
	out, err := GitOut(p.Base, "--git-dir=.", "for-each-ref",
		"--format=%(refname:lstrip=2)%09%(upstream:remotename)%09%(upstream:remoteref)", "refs/heads/")
	if err != nil {
		return nil, fmt.Errorf("list local branches and upstreams: %w", err)
	}
	names := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Split(line, "\t")
		if fields[0] == "" {
			continue
		}
		names[fields[0]] = true
		if len(fields) == 3 && fields[1] == "origin" && strings.HasPrefix(fields[2], "refs/heads/") {
			names[strings.TrimPrefix(fields[2], "refs/heads/")] = true
		}
	}
	var result []string
	for name := range names {
		result = append(result, name)
	}
	sort.Strings(result)
	return result, nil
}

// PruneLocal refreshes only names and the default branch, without fetching tags
// or unrelated branches. Missing branches lose only their selected tracking ref.
// A fetch failure stops the refresh so an unreachable origin is reported once.
func (p *Project) PruneLocal(names []string, def string) error {
	seen := map[string]bool{}
	for _, name := range append([]string{def}, names...) {
		if seen[name] || name == "HEAD" {
			continue
		}
		seen[name] = true
		exists, err := fetchOriginBranchState(p.Base, name)
		if err != nil {
			return err
		}
		if !exists {
			ref := "refs/remotes/origin/" + name
			if err := Git(p.Base, "--git-dir=.", "update-ref", "--no-deref", "-d", ref); err != nil {
				return fmt.Errorf("prune %s: %w", ref, err)
			}
		}
	}
	return nil
}
