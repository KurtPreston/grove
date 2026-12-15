package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"grove/internal/config"
	"grove/internal/project"
)

// resolvePruneMinAge extracts --min-age <duration> / --min-age=<duration> from
// args, with the last flag overriding prune.minAge from config. Validates before
// any fetch or deletion so a typo fails fast. "0" or "" disables the guard.
func resolvePruneMinAge(args []string, cfg config.Config) ([]string, time.Duration, string, error) {
	raw := cfg.PruneMinAge()
	fromFlag := false
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--min-age":
			if i+1 == len(args) || strings.HasPrefix(args[i+1], "-") {
				return nil, 0, "", fmt.Errorf("--min-age requires a duration (e.g. 12h, 1d, 0 to disable)")
			}
			i++
			raw = args[i]
			fromFlag = true
		case strings.HasPrefix(arg, "--min-age="):
			raw = strings.TrimPrefix(arg, "--min-age=")
			fromFlag = true
		default:
			rest = append(rest, arg)
		}
	}
	if raw == "" && !fromFlag {
		return rest, 0, "", nil
	}
	d, err := parseMinAgeDuration(raw)
	if err != nil {
		return nil, 0, "", err
	}
	return rest, d, raw, nil
}

// parseMinAgeDuration parses a non-negative duration for prune.minAge /
// --min-age: "0" to disable, integer days ("1d"), integer weeks ("2w"), or any
// standard Go duration ("12h", "30m", "0s").
func parseMinAgeDuration(raw string) (time.Duration, error) {
	if raw == "" {
		return 0, fmt.Errorf("invalid --min-age/prune.minAge duration %q: must be 0 or positive (e.g. 12h, 1d, 30m)", raw)
	}
	if raw == "0" {
		return 0, nil
	}
	var d time.Duration
	var err error
	switch {
	case strings.HasSuffix(raw, "d"):
		n, parseErr := strconv.Atoi(strings.TrimSuffix(raw, "d"))
		if parseErr != nil {
			err = parseErr
		} else {
			d = time.Duration(n) * 24 * time.Hour
		}
	case strings.HasSuffix(raw, "w"):
		n, parseErr := strconv.Atoi(strings.TrimSuffix(raw, "w"))
		if parseErr != nil {
			err = parseErr
		} else {
			d = time.Duration(n) * 7 * 24 * time.Hour
		}
	default:
		d, err = time.ParseDuration(raw)
	}
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid --min-age/prune.minAge duration %q: must be 0 or positive (e.g. 12h, 1d, 30m)", raw)
	}
	return d, nil
}

// isTooNew reports whether the worktree at wtPath was created more recently
// than in.minAgeCutoff, along with its age.
func (in pruneInputs) isTooNew(wtPath string) (bool, time.Duration) {
	if in.minAgeCutoff.IsZero() {
		return false, 0
	}
	created, ok := project.WorktreeCreatedAt(wtPath)
	if !ok || !created.After(in.minAgeCutoff) {
		return false, 0
	}
	age := in.now.Sub(created)
	if age < 0 {
		age = 0
	}
	return true, age
}

// splitRecentCandidates separates worktrees kept for being newer than
// prune.minAge from the ones prune removes. --force opts recent worktrees back
// in, mirroring how it handles local changes.
func splitRecentCandidates(cands []pruneCandidate, force bool) (remove, kept []pruneCandidate) {
	for _, c := range cands {
		if c.young && !force {
			kept = append(kept, c)
		} else {
			remove = append(remove, c)
		}
	}
	return remove, kept
}

// formatRecentAge formats a recently created worktree's age concisely.
func formatRecentAge(age time.Duration) string {
	if age >= 24*time.Hour {
		return fmt.Sprintf("%dd", int(age/(24*time.Hour)))
	} else if age >= time.Hour {
		return fmt.Sprintf("%dh", int(age/time.Hour))
	} else if age >= time.Minute {
		return fmt.Sprintf("%dm", int(age/time.Minute))
	}
	return "<1m"
}
