package main

import (
	"fmt"
	"os"
	"strings"

	"grove/internal/project"
)

// pathSentinel asks the completion script to add directory candidates for the
// word being completed. Its value predates path completion on the bare
// `grove WORD` form, and is kept so a newer binary still drives an already
// installed completion script.
const pathSentinel = "__grove_files__"

var completeSubcommands = []string{
	"clone", "open", "switch", "sw", "path", "tmux", "list", "ls",
	"prune", "rm", "remove", "color", "launch", "here", "version", "update", "help",
}

// branchArgIndex maps a subcommand to the positional index (0-based, after the
// subcommand) that expects a branch name. Bare `grove BRANCH` uses index -1.
var branchArgIndex = map[string]int{
	"open": 0, "switch": 0, "sw": 0, "path": 0, "rm": 0, "remove": 0, "color": 0,
}

// pathArgIndex maps a subcommand to positional indices that expect a directory.
var pathArgIndex = map[string][]int{
	"launch": {0}, "here": {0}, "clone": {1},
}

// completeFlags maps a subcommand to its supported flags for completion.
var completeFlags = map[string][]string{
	"open":   {"--force", "-f", "--from", "--no-fetch", "--sparse", "--full"},
	"switch": {"--force", "-f", "--from", "--no-fetch", "--sparse", "--full"},
	"sw":     {"--force", "-f", "--from", "--no-fetch", "--sparse", "--full"},
	"path":   {"--from", "--no-fetch", "--sparse", "--full"},
	"prune":  {"--dry-run", "-n", "--force", "-f", "--keep-branches", "--closed", "--remote", "--no-remote", "--scope", "--stale", "--min-age"},
	"rm":     {"--force", "-f"},
	"remove": {"--force", "-f"},
	"list":   {"--porcelain", "-t", "--time", "--no-status"},
	"ls":     {"--porcelain", "-t", "--time", "--no-status"},
	"update": {"--force", "-f"},
}

// cmdComplete implements `grove __complete WORD...` for shell tab completion.
// It prints newline-separated candidates filtered by the last word's prefix.
// Errors and non-grove contexts produce no output.
func cmdComplete(args []string) {
	if len(args) == 0 {
		return
	}
	cur := args[len(args)-1]
	prior := args[:len(args)-1]

	if len(prior) > 0 && prior[0] == "prune" {
		if prior[len(prior)-1] == "--scope" {
			printCompleteFiltered([]string{"local", "all"}, cur)
			return
		}
		if strings.HasPrefix(cur, "--scope=") {
			printCompleteFiltered([]string{"--scope=local", "--scope=all"}, cur)
			return
		}
		if prior[len(prior)-1] == "--stale" {
			printCompleteFiltered([]string{"7d", "14d", "30d"}, cur)
			return
		}
		if strings.HasPrefix(cur, "--stale=") {
			printCompleteFiltered([]string{"--stale=7d", "--stale=14d", "--stale=30d"}, cur)
			return
		}
		if prior[len(prior)-1] == "--min-age" {
			printCompleteFiltered([]string{"12h", "24h", "7d"}, cur)
			return
		}
		if strings.HasPrefix(cur, "--min-age=") {
			printCompleteFiltered([]string{"--min-age=12h", "--min-age=24h", "--min-age=7d"}, cur)
			return
		}
	}

	if len(prior) > 0 && prior[len(prior)-1] == "--from" {
		printCompleteBranches(cur)
		return
	}

	// --sparse takes repository folders, which don't resolve from the cwd
	if len(prior) > 0 && prior[len(prior)-1] == "--sparse" {
		return
	}

	if strings.HasPrefix(cur, "-") {
		cmd, _, _ := parseCompleteWords(prior)
		printCompleteFiltered(completeFlagsFor(cmd), cur)
		return
	}

	cmd, argIdx, _ := parseCompleteWords(prior)
	if cmd == "" {
		// A bare word may be a subcommand, a branch, or a directory (see
		// existingDir in main.go), so offer all three at once. The empty word
		// is the exception: listing every directory next to every branch is
		// noise before the user has narrowed anything down.
		if cur != "" {
			fmt.Println(pathSentinel)
		}
		var candidates []string
		candidates = append(candidates, completeSubcommands...)
		candidates = append(candidates, completeBranches("")...)
		printCompleteFiltered(candidates, cur)
		return
	}

	if idx, ok := branchArgIndex[cmd]; ok && argIdx == idx {
		printCompleteBranches(cur)
		return
	}

	for _, idx := range pathArgIndex[cmd] {
		if argIdx == idx {
			fmt.Println(pathSentinel)
			return
		}
	}

	if flags := completeFlagsFor(cmd); len(flags) > 0 && argIdx > 0 {
		printCompleteFiltered(flags, cur)
	}
}

// parseCompleteWords walks words before the current completion token, skipping
// flags and their values, and returns the subcommand plus the 0-based index of
// the positional argument being completed.
func parseCompleteWords(words []string) (cmd string, argIdx int, positional []string) {
	i := 0
	for i < len(words) {
		w := words[i]
		if w == "--from" || w == "--sparse" || w == "--scope" || w == "--stale" {
			i += 2
			continue
		}
		if w == "--force" || w == "-f" || w == "--dry-run" || w == "-n" || w == "--closed" || w == "--porcelain" || w == "-t" || w == "--time" || w == "--no-fetch" || w == "--full" {
			i++
			continue
		}
		if cmd == "" {
			cmd = w
			i++
			continue
		}
		positional = append(positional, w)
		i++
	}
	return cmd, len(positional), positional
}

func completeFlagsFor(cmd string) []string {
	return completeFlags[cmd]
}

func completeBranches(prefix string) []string {
	wd, err := os.Getwd()
	if err != nil {
		return nil
	}
	p, err := project.Resolve(wd)
	if err != nil {
		return nil
	}
	return filterCompletePrefix(p.BranchList(), prefix)
}

func printCompleteBranches(prefix string) {
	printCompleteFiltered(completeBranches(prefix), prefix)
}

func printCompleteFiltered(items []string, prefix string) {
	for _, item := range filterCompletePrefix(items, prefix) {
		fmt.Println(item)
	}
}

func filterCompletePrefix(items []string, prefix string) []string {
	if prefix == "" {
		return items
	}
	var out []string
	for _, item := range items {
		if strings.HasPrefix(item, prefix) {
			out = append(out, item)
		}
	}
	return out
}
