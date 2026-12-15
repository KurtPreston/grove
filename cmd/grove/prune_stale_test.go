package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"grove/internal/config"
	"grove/internal/project"
)

func TestResolvePruneStale(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		want  time.Duration
		rest  string
		error bool
	}{
		{name: "unset", args: []string{"--dry-run"}, want: 0, rest: "--dry-run"},
		{name: "days", args: []string{"--stale", "14d", "--dry-run"}, want: 14 * 24 * time.Hour, rest: "--dry-run"},
		{name: "weeks equals", args: []string{"--stale=2w", "--force"}, want: 14 * 24 * time.Hour, rest: "--force"},
		{name: "go duration", args: []string{"--stale=48h"}, want: 48 * time.Hour},
		{name: "last wins", args: []string{"--stale", "30d", "--stale=7d"}, want: 7 * 24 * time.Hour},
		{name: "missing value", args: []string{"--stale"}, error: true},
		{name: "flag as value", args: []string{"--stale", "--dry-run"}, error: true},
		{name: "empty value", args: []string{"--stale="}, error: true},
		{name: "zero days", args: []string{"--stale=0d"}, error: true},
		{name: "negative days", args: []string{"--stale=-5d"}, error: true},
		{name: "invalid", args: []string{"--stale=2months"}, error: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rest, got, err := resolvePruneStale(tc.args)
			if tc.error {
				if err == nil {
					t.Fatalf("resolvePruneStale(%v) = %v, want error", tc.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolvePruneStale(%v) error: %v", tc.args, err)
			}
			if got != tc.want {
				t.Errorf("resolvePruneStale(%v) = %v, want %v", tc.args, got, tc.want)
			}
			if joined := strings.Join(rest, " "); joined != tc.rest {
				t.Errorf("remaining args = %q, want %q", joined, tc.rest)
			}
		})
	}
}

// gitCommitAt writes a file and commits it with explicit author and committer
// timestamps so stale-cutoff tests are deterministic.
func gitCommitAt(t *testing.T, dir, file, content, msg string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gitDo(t, dir, "add", file)
	ts := at.UTC().Format(time.RFC3339)
	cmd := exec.Command("git", "commit", "-q", "-m", msg)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+ts, "GIT_COMMITTER_DATE="+ts)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit at %s: %v\n%s", ts, err, out)
	}
}

func TestPruneStaleClassification(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	oldTime := now.Add(-30 * 24 * time.Hour)
	recentTime := now.Add(-3 * 24 * time.Hour)

	base := t.TempDir()
	gitDo(t, base, "init", "-q", "-b", "main")
	gitDo(t, base, "config", "user.email", "grove@test")
	gitDo(t, base, "config", "user.name", "grove")
	gitDo(t, base, "config", "commit.gpgsign", "false")
	gitDo(t, base, "remote", "add", "origin", base)
	p := &project.Project{Base: filepath.Join(base, ".git"), Dir: base}

	gitCommitAt(t, base, "base.txt", "0", "c0", oldTime)

	// Old merged branch: should still classify as "merged", not "stale"
	gitDo(t, base, "checkout", "-q", "-b", "old-merged")
	gitCommitAt(t, base, "merged.txt", "1", "m1", oldTime)
	gitDo(t, base, "checkout", "-q", "main")
	gitDo(t, base, "merge", "--no-ff", "-m", "merge old-merged", "old-merged")
	gitDo(t, base, "update-ref", "refs/remotes/origin/main", "main")

	// Old unmerged branch (also mirrored on origin): stale locally, never on origin
	gitDo(t, base, "checkout", "-q", "-b", "old-unmerged", "main")
	gitCommitAt(t, base, "old.txt", "1", "old1", oldTime)
	gitDo(t, base, "update-ref", "refs/remotes/origin/old-unmerged", "old-unmerged")

	// Recent unmerged branch: must be kept
	gitDo(t, base, "checkout", "-q", "-b", "recent-unmerged", "main")
	gitCommitAt(t, base, "recent.txt", "1", "r1", recentTime)

	// Old protected branch: must be kept
	gitDo(t, base, "checkout", "-q", "-b", "release-old", "main")
	gitCommitAt(t, base, "rel.txt", "1", "rel1", oldTime)

	// Old detached commit: should classify as stale
	gitDo(t, base, "checkout", "-q", "--detach", "main")
	gitCommitAt(t, base, "det.txt", "1", "det1", oldTime)
	oldDetached := gitRev(t, base, "HEAD")

	gitDo(t, base, "checkout", "-q", "main")

	in := pruneInputs{
		p:           p,
		def:         "main",
		cwd:         "/other",
		cfg:         config.Config{},
		merged:      mergedBranches(p, "origin/main"),
		now:         now,
		staleCutoff: now.Add(-14 * 24 * time.Hour),
	}

	wt := func(b string) project.Worktree { return project.Worktree{Path: "/wt/" + b, Branch: b} }
	cases := []struct {
		name string
		w    project.Worktree
		want string
	}{
		{"old merged keeps merged reason", wt("old-merged"), "merged"},
		{"old unmerged is stale", wt("old-unmerged"), "stale (30d)"},
		{"recent unmerged kept", wt("recent-unmerged"), ""},
		{"old protected kept", wt("release-old"), ""},
		{"default branch kept", wt("main"), ""},
		{"old detached is stale", project.Worktree{Path: "/wt/det", Head: oldDetached, Detached: true}, "stale (30d)"},
	}
	for _, tc := range cases {
		if got := in.reason(tc.w); got != tc.want {
			t.Errorf("%s: reason = %q, want %q", tc.name, got, tc.want)
		}
	}

	// Origin branches must never be pruned for staleness alone
	origins := in.originBranchCandidates()
	for _, c := range origins {
		if c.branch == "origin/old-unmerged" {
			t.Errorf("originBranchCandidates included stale unmerged branch %+v", c)
		}
	}

	// Local branches without a worktree are still pruned when stale
	locals := in.localBranchCandidates(nil, nil)
	found := map[string]string{}
	for _, c := range locals {
		found[c.branch] = c.reason
	}
	if found["old-unmerged"] != "stale (30d)" {
		t.Errorf("localBranchCandidates[old-unmerged] = %q, want stale (30d)", found["old-unmerged"])
	}
	if found["recent-unmerged"] != "" || found["release-old"] != "" {
		t.Errorf("localBranchCandidates included non-stale or protected branch: %v", found)
	}
}
