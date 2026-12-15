// Package config loads grove's per-project configuration from a machine-local
// grove.json (or grove.jsonc, which additionally allows comments and trailing
// commas) that lives at the project root (beside the bare .base repo). It
// replaces the previous spread of GROVE_* environment variables and the
// .grove/bootstrap script: recipes and their settings are declared once, in one
// file, and validated against grove.schema.json (shipped in the repo root).
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"grove/examples"
	"grove/internal/ui"
)

// Filename is the plain-JSON config name grove looks for at the project root
// (the fallback used when no grove.jsonc is present).
const Filename = "grove.json"

// SeedFilename is the config file `grove clone` writes for a fresh project: a
// commented grove.jsonc.
const SeedFilename = "grove.jsonc"

// Config is the parsed grove.json. Top-level fields hold the few settings that
// are not specific to a single recipe; everything else lives on the per-recipe
// entries nested under Hooks.
type Config struct {
	// Schema holds the optional "$schema" reference some configs set to power
	// editor autocomplete/linting. grove ignores its value, but the field must
	// exist so the unknown-field check (warnUnknownFields) doesn't flag it.
	Schema string `json:"$schema,omitempty"`
	// Copy lists untracked files copied from the default-branch worktree into
	// freshly created worktrees.
	Copy []string `json:"copy,omitempty"`
	// Hooks groups the recipes run at each point in a branch's lifecycle. A nil
	// Hooks (the "hooks" key omitted entirely) falls back to the conventional
	// single-tmux-recipe default; an explicit "hooks" object (even one that
	// only sets one bucket) is respected exactly, with the other buckets empty.
	Hooks *Hooks `json:"hooks,omitempty"`
	// Prune configures `grove prune` merge detection. When omitted, squash/rebase
	// detection is on and the forge PR check is off.
	Prune *PruneConfig `json:"prune,omitempty"`
	// List configures `grove list`. When omitted, the local-changes check is on
	// with a DefaultListStatusTimeout cap.
	List *ListConfig `json:"list,omitempty"`
	// Fetch lets grove contact origin when opening a branch: to fetch the
	// branch and its base while creating a worktree, and to fast-forward a
	// reused one. Defaults to true when nil; false works from local refs only,
	// like --no-fetch.
	Fetch *bool `json:"fetch,omitempty"`
	// Sparse lists the folders new worktrees check out, as a cone-mode sparse
	// checkout; files at the repository root are always included. Omitted or
	// empty checks out everything. --sparse and --full override it per run.
	Sparse []string `json:"sparse,omitempty"`
}

// FetchEnabled reports whether opening a branch may fetch from origin (the
// default).
func (c Config) FetchEnabled() bool {
	return c.Fetch == nil || *c.Fetch
}

// DefaultListStatusTimeout is how long `grove list` waits, in total, for its
// per-worktree local-changes checks unless list.statusTimeout overrides it.
const DefaultListStatusTimeout = 2 * time.Second

// ListConfig holds the settings for `grove list`.
type ListConfig struct {
	// Status enables the per-worktree local-changes column, which runs
	// `git status` in every worktree. Defaults to true when nil.
	Status *bool `json:"status,omitempty"`
	// StatusTimeout caps, in seconds, how long a listing waits for those
	// checks; rows still pending show "?". 0 waits for every check. Defaults to
	// DefaultListStatusTimeout when nil.
	StatusTimeout *float64 `json:"statusTimeout,omitempty"`
}

// ListStatusEnabled reports whether `grove list` should check each worktree for
// local changes (the default).
func (c Config) ListStatusEnabled() bool {
	if c.List == nil || c.List.Status == nil {
		return true
	}
	return *c.List.Status
}

// ListStatusTimeout returns the cap on `grove list`'s local-changes checks, or 0
// for no cap.
func (c Config) ListStatusTimeout() time.Duration {
	if c.List == nil || c.List.StatusTimeout == nil {
		return DefaultListStatusTimeout
	}
	if s := *c.List.StatusTimeout; s > 0 {
		return time.Duration(s * float64(time.Second))
	}
	return 0
}

// Hooks groups the recipes grove runs at each point in a branch's lifecycle.
// They run in this order: beforeCreateBranch (a gate that can abort by exiting
// non-zero), then onOpen (every open), then afterFirstOpen (once, after a
// freshly created worktree's first open). Only beforeCreateBranch aborts on
// failure; the others just warn.
type Hooks struct {
	// BeforeCreateBranch runs only when a brand-new branch (one that exists
	// neither locally nor on origin) is about to be created, before the worktree
	// or branch exist. Any recipe exiting non-zero aborts creation entirely -
	// nothing is created. Not run for `grove path`, and not run when reusing an
	// existing local/origin branch (only truly new branches are gated).
	BeforeCreateBranch []RecipeConfig `json:"beforeCreateBranch,omitempty"`
	// OnOpen runs on every open: creating, reopening, and a plain-folder
	// `grove launch`/`here`. It runs before AfterFirstOpen so an editor-launch
	// recipe (e.g. `cursor $GROVE_DIR`) isn't blocked behind one-time setup.
	// Failures warn but don't abort.
	OnOpen []RecipeConfig `json:"onOpen,omitempty"`
	// AfterFirstOpen runs once, after the first open of a freshly created
	// worktree - which includes checking out an existing local/origin branch
	// into a new worktree, not just brand-new branches. It runs after OnOpen and
	// is re-run by `grove open --force` on an existing worktree. Failures warn
	// but don't abort. This is the bucket for one-time setup (e.g. `yarn install`).
	AfterFirstOpen []RecipeConfig `json:"afterFirstOpen,omitempty"`
	// OnCreateWorktreeLegacy is the deprecated pre-rename name for
	// AfterFirstOpen, accepted so existing configs keep working. migrateLegacy
	// folds it into AfterFirstOpen (warning once); do not read it directly.
	OnCreateWorktreeLegacy []RecipeConfig `json:"onCreateWorktree,omitempty"`
}

// PruneConfig holds the settings `grove prune` uses to decide which worktrees'
// branches count as merged.
type PruneConfig struct {
	// Scope limits fetching and origin candidates to local-related branches
	// when set to "local". Omitted means "all".
	Scope *string `json:"scope,omitempty"`
	// MinAge preserves worktrees created more recently than this duration
	// (e.g. "12h", "1d") unless --force or --min-age=0 is passed. Omitted or
	// "0" disables the guard.
	MinAge *string `json:"minAge,omitempty"`
	// DetectSquash enables patch-equivalence detection of squash/rebase merges
	// (branches whose tip is not an ancestor of origin/default). Defaults to true
	// when nil.
	DetectSquash *bool `json:"detectSquash,omitempty"`
	// PullRefs extends squash detection to branches whose pull request gained
	// more commits before it was squash-merged, by fetching the head refs forges
	// publish for each pull request. Defaults to true when nil; it only runs
	// while squash detection does.
	PullRefs *bool `json:"pullRefs,omitempty"`
	// Forge optionally consults a forge (via the gh CLI) for authoritative
	// merged-PR state.
	Forge *ForgeConfig `json:"forge,omitempty"`
	// Protect lists branch-name globs prune never removes or deletes, locally or
	// on origin. Defaults to DefaultPruneProtect when nil; the default branch is
	// always protected.
	Protect []string `json:"protect,omitempty"`
}

// DefaultPruneProtect is the prune.protect list used when none is configured:
// long-lived branches that are often ancestors of the default branch without
// being finished work.
var DefaultPruneProtect = []string{"main", "master", "develop", "staging", "release*"}

// ForgeConfig configures the optional forge PR check used by `grove prune`.
type ForgeConfig struct {
	// Enabled turns on the gh-based merged-PR lookup. Requires gh on PATH and
	// authentication for the remote's host.
	Enabled bool `json:"enabled,omitempty"`
	// Repo overrides the auto-detected host/owner/repo passed to `gh --repo`.
	Repo string `json:"repo,omitempty"`
}

// SquashDetectionEnabled reports whether `grove prune` should use
// patch-equivalence to catch squash/rebase merges (the default).
func (c Config) SquashDetectionEnabled() bool {
	if c.Prune == nil || c.Prune.DetectSquash == nil {
		return true
	}
	return *c.Prune.DetectSquash
}

// PullRefsEnabled reports whether `grove prune` should fetch pull request head
// refs and judge branches against them (the default). Squash detection must
// also be on, since the check judges those heads by patch-equivalence.
func (c Config) PullRefsEnabled() bool {
	if !c.SquashDetectionEnabled() {
		return false
	}
	if c.Prune == nil || c.Prune.PullRefs == nil {
		return true
	}
	return *c.Prune.PullRefs
}

// ForgeEnabled reports whether `grove prune` should consult the forge for
// merged-PR state.
func (c Config) ForgeEnabled() bool {
	return c.Prune != nil && c.Prune.Forge != nil && c.Prune.Forge.Enabled
}

// ForgeRepo returns the configured host/owner/repo override for the forge check,
// or "" to auto-detect from the origin remote.
func (c Config) ForgeRepo() string {
	if c.Prune == nil || c.Prune.Forge == nil {
		return ""
	}
	return c.Prune.Forge.Repo
}

// PruneProtected reports whether branch matches a prune.protect glob (or the
// defaults when unset). A malformed glob matches nothing.
func (c Config) PruneProtected(branch string) bool {
	globs := DefaultPruneProtect
	if c.Prune != nil && c.Prune.Protect != nil {
		globs = c.Prune.Protect
	}
	for _, g := range globs {
		if ok, _ := path.Match(g, branch); ok {
			return true
		}
	}
	return false
}

// BeforeCreateBranch returns the recipes gating brand-new branch creation, or
// nil when Hooks is unset.
func (c Config) BeforeCreateBranch() []RecipeConfig {
	if c.Hooks == nil {
		return nil
	}
	return c.Hooks.BeforeCreateBranch
}

// AfterFirstOpen returns the recipes run once, after the first open of a freshly
// created worktree, or nil when Hooks is unset.
func (c Config) AfterFirstOpen() []RecipeConfig {
	if c.Hooks == nil {
		return nil
	}
	return c.Hooks.AfterFirstOpen
}

// OnOpen returns the recipes run on every open, or nil when Hooks is unset.
func (c Config) OnOpen() []RecipeConfig {
	if c.Hooks == nil {
		return nil
	}
	return c.Hooks.OnOpen
}

// migrateLegacy folds the deprecated "onCreateWorktree" bucket into
// AfterFirstOpen (its current name) when the new key is unset, so pre-rename
// configs keep working. It warns so the config gets updated.
func (h *Hooks) migrateLegacy() {
	if len(h.OnCreateWorktreeLegacy) == 0 {
		return
	}
	if len(h.AfterFirstOpen) == 0 {
		h.AfterFirstOpen = h.OnCreateWorktreeLegacy
		ui.Warn(`grove.json: "onCreateWorktree" is deprecated; rename it to "afterFirstOpen" (it now runs after onOpen).`)
	} else {
		ui.Warn(`grove.json: both "afterFirstOpen" and the deprecated "onCreateWorktree" are set; ignoring "onCreateWorktree".`)
	}
	h.OnCreateWorktreeLegacy = nil
}

// RecipeConfig is one entry in a hooks bucket: a recipe Type plus the
// type-specific settings it needs. Fields not relevant to a given type are
// simply left unset. Which bucket an entry lives in decides when it runs; see
// Hooks.
type RecipeConfig struct {
	Type string `json:"type"`

	// InteractiveOnly skips the recipe when grove isn't run from a terminal
	// (stdin not a TTY), e.g. an editor launch a script doesn't need.
	InteractiveOnly bool `json:"interactiveOnly,omitempty"`

	// webhook
	URL    string         `json:"url,omitempty"`
	Token  string         `json:"token,omitempty"`
	Params map[string]any `json:"params,omitempty"`

	// tmux
	Layout string `json:"layout,omitempty"`

	// command
	Command string `json:"command,omitempty"`
	Shell   string `json:"shell,omitempty"`
}

// Defaults returns the configuration used when no grove.json is present: a
// single tmux recipe (on every open) and the conventional .env copy.
func Defaults() Config {
	return Config{
		Copy:  []string{".env"},
		Hooks: &Hooks{OnOpen: []RecipeConfig{{Type: "tmux"}}},
	}
}

// Load reads the project config, preferring <projectDir>/grove.jsonc over
// grove.json (both accept comments and trailing commas). A missing file yields
// Defaults() with no error. An unreadable or invalid file is non-fatal: it
// returns Defaults() and the error so the caller can warn. On success the
// parsed config is validated (emitting warnings for obviously-misconfigured
// recipes) and returned, with omitted top-level keys falling back to their
// defaults.
func Load(projectDir string) (Config, error) {
	b, path, found, err := readConfig([]string{
		filepath.Join(projectDir, "grove.jsonc"),
		filepath.Join(projectDir, Filename),
	})
	if err != nil {
		return Defaults(), err
	}
	if !found {
		return Defaults(), nil
	}

	// Start from defaults so an omitted "copy" key keeps the conventional
	// behavior, while an explicit (even empty) value overrides it. Hooks is
	// cleared first: encoding/json unmarshals into an existing non-nil pointer
	// by reusing its underlying struct, which would merge a partial "hooks"
	// object into the default's OnOpen bucket instead of replacing it.
	cfg := Defaults()
	cfg.Hooks = nil
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Defaults(), err
	}
	warnUnknownFields(b, filepath.Base(path))
	if cfg.Hooks == nil {
		cfg.Hooks = Defaults().Hooks
	}
	cfg.Hooks.migrateLegacy()
	cfg.validate()
	return cfg, nil
}

// readConfig reads the first existing file among paths and returns its
// JSONC-stripped bytes along with the path that matched (used to label
// warnings). found is false when none of the paths exist; an
// existing-but-unreadable file is reported via err (found=true).
func readConfig(paths []string) (b []byte, path string, found bool, err error) {
	for _, p := range paths {
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			if errors.Is(rerr, fs.ErrNotExist) {
				continue
			}
			return nil, p, true, rerr
		}
		return stripJSONC(raw), p, true, nil
	}
	return nil, "", false, nil
}

// warnUnknownFields re-decodes b strictly (DisallowUnknownFields) to catch keys
// that match no config field - the most common misconfiguration, e.g. a
// top-level "recipes" array (recipes belong under "hooks") or a recipe field
// like "sshHost". The lenient Unmarshal used to load the config silently drops
// such keys, so without this check a wrong-shaped config appears to load fine
// while doing nothing. It only warns (pointing at grove.schema.json); the
// config still loads via the lenient parse. The decoder stops at the first
// unknown field, so one warning is emitted per load even if several keys are
// wrong. source labels the file (e.g. "grove.jsonc").
func warnUnknownFields(b []byte, source string) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var probe Config
	err := dec.Decode(&probe)
	if err == nil {
		return
	}
	const prefix = "json: unknown field "
	if strings.HasPrefix(err.Error(), prefix) {
		field := strings.TrimPrefix(err.Error(), prefix)
		ui.Warn(source + ": unknown field " + field +
			"; it will be ignored (check the config against grove.schema.json).")
	}
}

// userConfigDir returns grove's user-level config directory, honoring
// $XDG_CONFIG_HOME and falling back to ~/.config/grove.
func userConfigDir() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "grove"), nil
}

// UserConfigNames are the file names LoadUser accepts in the user-level config
// directory, in the order it tries them. config.json is the canonical name; the
// grove.json spellings are accepted because the file has the same shape as a
// project's grove.json, and that is the name people reach for.
var UserConfigNames = []string{"config.jsonc", "config.json", "grove.jsonc", "grove.json"}

// ProblemNotFound is the UserConfigError.Problem used when no user-level config
// exists at all, as opposed to one that exists but could not be used. Callers
// match on it to tell "create a config" apart from "fix this file".
const ProblemNotFound = "not found"

// UserConfigPath returns the canonical path to grove's user-level config, used
// by the launch flow when cwd is not inside a grove project (and in the
// "not configured" error message). LoadUser also accepts the other
// UserConfigNames in that directory.
func UserConfigPath() (string, error) {
	dir, err := userConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// userConfigCandidates lists the paths LoadUser tries, in order.
func userConfigCandidates(dir string) []string {
	paths := make([]string, 0, len(UserConfigNames))
	for _, name := range UserConfigNames {
		paths = append(paths, filepath.Join(dir, name))
	}
	return paths
}

// UserConfigError reports why the user-level config could not be used. It names
// the file grove tried and states the problem in words fit for an error message,
// so the launch flow can point at a specific file to fix instead of a generic
// "not configured".
type UserConfigError struct {
	// Path is the file grove tried: the one that exists but failed, or the
	// canonical config.json path when nothing exists.
	Path string
	// Problem completes the sentence "the file was ..." - e.g. "not found".
	Problem string
	// Err is the underlying os/json failure, nil when the file is simply absent.
	Err error
}

func (e *UserConfigError) Error() string {
	msg := e.Path + " was " + e.Problem
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *UserConfigError) Unwrap() error { return e.Err }

// LoadUser reads the user-level config, taking the first of UserConfigNames
// that exists (see UserConfigPath). Unlike Load, it does NOT fall back to
// Defaults(): outside a grove project there is no sensible implicit recipe, so
// every failure - missing, unreadable, or invalid - is an error, reported as a
// *UserConfigError naming the file and the problem.
func LoadUser() (cfg Config, err error) {
	dir, err := userConfigDir()
	if err != nil {
		return Config{}, &UserConfigError{
			Path:    filepath.Join("~", ".config", "grove", "config.json"),
			Problem: "not locatable (no home directory)",
			Err:     err,
		}
	}
	canonical := filepath.Join(dir, "config.json")
	b, path, found, err := readConfig(userConfigCandidates(dir))
	if err != nil {
		return Config{}, &UserConfigError{Path: path, Problem: "not readable", Err: err}
	}
	if !found {
		return Config{}, &UserConfigError{Path: canonical, Problem: ProblemNotFound}
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, &UserConfigError{Path: path, Problem: "not valid JSON", Err: err}
	}
	warnUnknownFields(b, filepath.Base(path))
	if cfg.Hooks != nil {
		cfg.Hooks.migrateLegacy()
	}
	cfg.validate()
	return cfg, nil
}

// Seed writes a starter grove.jsonc at projectDir, but only if no config
// (grove.jsonc or grove.json) exists yet, so re-cloning or manual edits are
// never clobbered.
func Seed(projectDir string) error {
	for _, name := range []string{SeedFilename, Filename} {
		if _, err := os.Stat(filepath.Join(projectDir, name)); err == nil {
			return nil
		}
	}
	return os.WriteFile(filepath.Join(projectDir, SeedFilename), []byte(examples.Starter), 0o644)
}

// validate emits warnings for recipe entries that are missing the fields their
// type requires. It never fails: grove stays usable so a single bad entry does
// not block opening a branch.
func (c Config) validate() {
	if c.Hooks == nil {
		return
	}
	for _, bucket := range []struct {
		name    string
		recipes []RecipeConfig
	}{
		{"beforeCreateBranch", c.Hooks.BeforeCreateBranch},
		{"onOpen", c.Hooks.OnOpen},
		{"afterFirstOpen", c.Hooks.AfterFirstOpen},
	} {
		for i, r := range bucket.recipes {
			if r.Type == "" {
				ui.Warn("grove.json: hooks." + bucket.name + "[" + strconv.Itoa(i) + "] is missing \"type\"; ignoring.")
				continue
			}
			switch r.Type {
			case "webhook":
				if r.URL == "" {
					ui.Warn("grove.json: webhook recipe (hooks." + bucket.name + ") is missing \"url\"; it will be skipped.")
				}
			case "command":
				if r.Command == "" {
					ui.Warn("grove.json: command recipe (hooks." + bucket.name + ") is missing \"command\"; it will be skipped.")
				}
			}
		}
	}
}
