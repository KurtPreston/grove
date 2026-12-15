package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// resolvePruneStale extracts --stale <duration> / --stale=<duration> from args,
// with the last flag winning. Validates before any fetch or deletion so a typo
// fails fast.
func resolvePruneStale(args []string) ([]string, time.Duration, error) {
	var stale time.Duration
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--stale":
			if i+1 == len(args) || strings.HasPrefix(args[i+1], "-") {
				return nil, 0, fmt.Errorf("--stale requires a positive duration (e.g. 14d, 2w, 48h)")
			}
			i++
			d, err := parseStaleDuration(args[i])
			if err != nil {
				return nil, 0, err
			}
			stale = d
		case strings.HasPrefix(arg, "--stale="):
			raw := strings.TrimPrefix(arg, "--stale=")
			d, err := parseStaleDuration(raw)
			if err != nil {
				return nil, 0, err
			}
			stale = d
		default:
			rest = append(rest, arg)
		}
	}
	return rest, stale, nil
}

// parseStaleDuration parses a positive cutoff duration: integer days ("14d"),
// integer weeks ("2w"), or any standard Go duration ("48h", "30m").
func parseStaleDuration(raw string) (time.Duration, error) {
	if raw == "" {
		return 0, fmt.Errorf("invalid --stale duration %q: must be positive (e.g. 14d, 2w, 48h)", raw)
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
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid --stale duration %q: must be positive (e.g. 14d, 2w, 48h)", raw)
	}
	return d, nil
}

// formatStaleAge formats a commit's age concisely for prune listings.
func formatStaleAge(age time.Duration) string {
	if age >= 24*time.Hour {
		return fmt.Sprintf("%dd", int(age/(24*time.Hour)))
	} else if age >= time.Hour {
		return fmt.Sprintf("%dh", int(age/time.Hour))
	}
	return "<1h"
}

// staleReason reports "stale (<age>)" when --stale is active and rev's tip
// commit is older than the cutoff. Callers only invoke this for local worktrees
// and local branches, never for origin branches.
func (in pruneInputs) staleReason(rev string) string {
	if in.staleCutoff.IsZero() {
		return ""
	}
	commitTime, ok := in.p.CommitTime(rev)
	if !ok || !commitTime.Before(in.staleCutoff) {
		return ""
	}
	return fmt.Sprintf("stale (%s)", formatStaleAge(in.now.Sub(commitTime)))
}

// hasStaleCandidate reports whether any candidate in cands was matched by
// --stale rather than merge detection, so headers avoid calling them "merged".
func hasStaleCandidate(cands []pruneCandidate) bool {
	for _, c := range cands {
		if strings.HasPrefix(c.reason, "stale (") {
			return true
		}
	}
	return false
}
