package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"grove/internal/config"
	"grove/internal/project"
)

// TestForgeMergedBranchesByName checks that the forge check finds a branch by
// name even when the repository-wide list misses it, fetches the merged
// request's head the clone never saw, and counts the branch as landed because
// its tip sits inside that request.
func TestForgeMergedBranchesByName(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	// A forge whose request #7 grew past the clone's copy of its branch, then
	// merged and had its branch deleted, leaving only refs/pull/7/head
	forge := t.TempDir()
	gitDo(t, forge, "init", "-q", "-b", "main")
	gitCommit(t, forge, "base.txt", "0", "c0")
	gitDo(t, forge, "checkout", "-q", "-b", "feat")
	gitCommit(t, forge, "feat.txt", "1", "f1")
	gitDo(t, forge, "checkout", "-q", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	gitDo(t, filepath.Dir(clone), "clone", "-q", forge, clone)
	gitDo(t, clone, "branch", "-q", "feat", "origin/feat")
	gitDo(t, forge, "checkout", "-q", "feat")
	gitCommit(t, forge, "feat.txt", "2", "review fix")
	head := gitRev(t, forge, "feat")
	gitDo(t, forge, "update-ref", "refs/pull/7/head", "feat")
	gitDo(t, forge, "checkout", "-q", "main")
	gitDo(t, forge, "branch", "-q", "-D", "feat")

	// A gh stand-in that reports #7 only when asked about feat by name, merged
	// into main
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n" +
		"*'--base main'*'--head feat'*) echo '[{\"number\":7,\"headRefName\":\"feat\",\"headRefOid\":\"" + head + "\"}]' ;;\n" +
		"*) echo '[]' ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Look feat up, fetch its request's head, and judge the branch by it
	p := &project.Project{Base: filepath.Join(clone, ".git"), Dir: clone}
	cfg := config.Config{Prune: &config.PruneConfig{Forge: &config.ForgeConfig{Enabled: true, Repo: "owner/repo"}}}
	in := pruneInputs{p: p, def: "main", cfg: cfg}
	in.forgeMerged = in.forgeMergedBranches()
	if !project.GitQuiet(p.Base, "--git-dir=.", "show-ref", "--verify", "refs/grove/pull/7") {
		t.Fatal("merged request head not fetched")
	}
	if got := in.refReason("feat", "feat", false); got != "forge" {
		t.Errorf("refReason(feat) = %q, want forge", got)
	}
}

// TestForgeClosedBranches checks that --closed prunes local branches whose PR
// was closed without merging, while keeping branches with an active open PR,
// branches with local commits past the closed PR head, and origin branches.
func TestForgeClosedBranches(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	forge := t.TempDir()
	gitDo(t, forge, "init", "-q", "-b", "main")
	gitCommit(t, forge, "base.txt", "0", "c0")

	// Abandoned PR whose head contains the local tip
	gitDo(t, forge, "checkout", "-q", "-b", "abandoned", "main")
	gitCommit(t, forge, "a.txt", "1", "a1")
	abandonedHead := gitRev(t, forge, "abandoned")

	// Reused branch with an older closed PR and a newer open PR
	gitDo(t, forge, "checkout", "-q", "-b", "reopened", "main")
	gitCommit(t, forge, "r.txt", "1", "r1")
	reopenedHead := gitRev(t, forge, "reopened")

	// Branch that gained a local commit after its PR was closed
	gitDo(t, forge, "checkout", "-q", "-b", "ahead", "main")
	gitCommit(t, forge, "h.txt", "1", "h1")
	aheadClosedHead := gitRev(t, forge, "ahead")

	gitDo(t, forge, "checkout", "-q", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	gitDo(t, filepath.Dir(clone), "clone", "-q", forge, clone)
	gitDo(t, clone, "branch", "-q", "abandoned", "origin/abandoned")
	gitDo(t, clone, "branch", "-q", "reopened", "origin/reopened")
	gitDo(t, clone, "checkout", "-q", "-b", "ahead", "origin/ahead")
	gitCommit(t, clone, "h.txt", "2", "local follow-up")
	gitDo(t, clone, "checkout", "-q", "main")

	// Stand-in gh returning closed/open PR states per branch
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n" +
		"*'--head abandoned'*) echo '[{\"number\":11,\"state\":\"CLOSED\",\"headRefName\":\"abandoned\",\"headRefOid\":\"" + abandonedHead + "\"}]' ;;\n" +
		"*'--head reopened'*) echo '[{\"number\":12,\"state\":\"CLOSED\",\"headRefName\":\"reopened\",\"headRefOid\":\"" + reopenedHead + "\"},{\"number\":13,\"state\":\"OPEN\",\"headRefName\":\"reopened\",\"headRefOid\":\"" + reopenedHead + "\"}]' ;;\n" +
		"*'--head ahead'*) echo '[{\"number\":14,\"state\":\"CLOSED\",\"headRefName\":\"ahead\",\"headRefOid\":\"" + aheadClosedHead + "\"}]' ;;\n" +
		"*) echo '[]' ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	p := &project.Project{Base: filepath.Join(clone, ".git"), Dir: clone}
	cfg := config.Config{Prune: &config.PruneConfig{Forge: &config.ForgeConfig{Repo: "owner/repo"}}}
	in := pruneInputs{
		p:      p,
		def:    "main",
		cwd:    "/other",
		cfg:    cfg,
		merged: mergedBranches(p, "origin/main"),
	}
	in.forgeClosed = in.forgeClosedBranches()

	wt := func(b string) project.Worktree { return project.Worktree{Path: "/wt/" + b, Branch: b} }
	if got := in.reason(wt("abandoned")); got != "closed #11" {
		t.Errorf("reason(abandoned) = %q, want closed #11", got)
	}
	if got := in.reason(wt("reopened")); got != "" {
		t.Errorf("reason(reopened) = %q, want empty (open PR shields branch)", got)
	}
	if got := in.reason(wt("ahead")); got != "" {
		t.Errorf("reason(ahead) = %q, want empty (local commit past closed PR)", got)
	}

	// Origin branches must never be pruned for closed (unmerged) PRs
	for _, c := range in.originBranchCandidates() {
		if c.branch == "origin/abandoned" {
			t.Errorf("originBranchCandidates included closed unmerged branch %+v", c)
		}
	}

	// Local branches without a worktree are still pruned when closed
	found := map[string]string{}
	for _, c := range in.localBranchCandidates(nil, nil) {
		found[c.branch] = c.reason
	}
	if found["abandoned"] != "closed #11" {
		t.Errorf("localBranchCandidates[abandoned] = %q, want closed #11", found["abandoned"])
	}
}
