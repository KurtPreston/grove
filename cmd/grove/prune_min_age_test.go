package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"grove/internal/config"
)

func TestResolvePruneMinAge(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	cases := []struct {
		name      string
		cfg       config.Config
		args      []string
		wantDur   time.Duration
		wantLabel string
		wantRest  []string
		wantErr   bool
	}{
		{
			name:     "unset",
			args:     []string{"--dry-run"},
			wantDur:  0,
			wantRest: []string{"--dry-run"},
		},
		{
			name:      "config 12h",
			cfg:       config.Config{Prune: &config.PruneConfig{MinAge: strPtr("12h")}},
			args:      []string{"--dry-run"},
			wantDur:   12 * time.Hour,
			wantLabel: "12h",
			wantRest:  []string{"--dry-run"},
		},
		{
			name:      "flag overrides config",
			cfg:       config.Config{Prune: &config.PruneConfig{MinAge: strPtr("12h")}},
			args:      []string{"--min-age", "2d", "--dry-run"},
			wantDur:   48 * time.Hour,
			wantLabel: "2d",
			wantRest:  []string{"--dry-run"},
		},
		{
			name:      "flag zero disables config",
			cfg:       config.Config{Prune: &config.PruneConfig{MinAge: strPtr("12h")}},
			args:      []string{"--min-age=0"},
			wantDur:   0,
			wantLabel: "0",
		},
		{
			name:      "last flag wins",
			args:      []string{"--min-age=12h", "--min-age", "30m"},
			wantDur:   30 * time.Minute,
			wantLabel: "30m",
		},
		{
			name:    "missing value",
			args:    []string{"--min-age"},
			wantErr: true,
		},
		{
			name:    "next token is flag",
			args:    []string{"--min-age", "--dry-run"},
			wantErr: true,
		},
		{
			name:    "empty equals value",
			args:    []string{"--min-age="},
			wantErr: true,
		},
		{
			name:    "negative duration",
			args:    []string{"--min-age=-1h"},
			wantErr: true,
		},
		{
			name:    "invalid config duration",
			cfg:     config.Config{Prune: &config.PruneConfig{MinAge: strPtr("bogus")}},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rest, dur, label, err := resolvePruneMinAge(tc.args, tc.cfg)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got dur=%v", dur)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if dur != tc.wantDur {
				t.Errorf("dur = %v, want %v", dur, tc.wantDur)
			}
			if label != tc.wantLabel {
				t.Errorf("label = %q, want %q", label, tc.wantLabel)
			}
			if !reflect.DeepEqual(rest, tc.wantRest) {
				t.Errorf("rest = %v, want %v", rest, tc.wantRest)
			}
		})
	}
}

func TestIsTooNewUsesGitFileMtime(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	in := pruneInputs{
		now:          now,
		minAgeCutoff: now.Add(-12 * time.Hour),
	}

	// Brand-new worktree created 25 minutes ago
	fresh := t.TempDir()
	freshGit := filepath.Join(fresh, ".git")
	if err := os.WriteFile(freshGit, []byte("gitdir: ../.base/worktrees/fresh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	freshTime := now.Add(-25 * time.Minute)
	if err := os.Chtimes(freshGit, freshTime, freshTime); err != nil {
		t.Fatal(err)
	}

	if young, age := in.isTooNew(fresh); !young || age != 25*time.Minute {
		t.Errorf("fresh worktree: got (%v, %v), want (true, 25m)", young, age)
	}

	// Older worktree created 2 days ago (even though the directory itself was just touched)
	old := t.TempDir()
	oldGit := filepath.Join(old, ".git")
	if err := os.WriteFile(oldGit, []byte("gitdir: ../.base/worktrees/old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := now.Add(-48 * time.Hour)
	if err := os.Chtimes(oldGit, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if young, _ := in.isTooNew(old); young {
		t.Errorf("old worktree: expected young=false")
	}
}

func TestSplitRecentCandidates(t *testing.T) {
	cands := []pruneCandidate{
		{branch: "old-merged", reason: "merged"},
		{branch: "fresh-empty", reason: "merged", young: true, youngAge: 25 * time.Minute},
	}

	remove, kept := splitRecentCandidates(cands, false)
	if got := branchList(remove); got != "old-merged" {
		t.Errorf("without force: remove = %q, want old-merged", got)
	}
	if got := branchList(kept); got != "fresh-empty" {
		t.Errorf("without force: kept = %q, want fresh-empty", got)
	}

	remove, kept = splitRecentCandidates(cands, true)
	if got := branchList(remove); got != "old-merged,fresh-empty" {
		t.Errorf("with force: remove = %q, want both", got)
	}
	if len(kept) != 0 {
		t.Errorf("with force: kept = %q, want empty", branchList(kept))
	}
}
