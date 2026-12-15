# grove

A branch-centric worktree and workflow launcher. Command: `grove`.

`grove` manages multiple concurrent branches as [git worktrees](https://git-scm.com/docs/git-worktree)
instead of juggling several full clones: one bare "base" repo per project, one
worktree per branch in a predictable folder, and a deterministic per-branch color.
On top of that it runs **recipes** — pluggable actions that bootstrap your dev
environment for a branch (a tmux session, editor theming, a webhook to another
machine, or anything you script yourself).

Responsibilities are deliberately separated:

1. **Worktrees** — one named folder per branch (git is the source of truth; there
   is no separate state file to drift).
2. **Metadata** — a stable color assigned to each branch.
3. **Hooks** — recipes that gate or react to a branch's lifecycle (validate a
   branch before creating it, bootstrap a dev environment, or any other side
   effect you script yourself).

(1) and (2) are core; (3) is configured in a per-project `grove.json` (see
[Configuration](#configuration)).

## Install

At runtime grove needs `git`; `tmux` enables the `tmux` recipe and `fzf` enables
the interactive picker.

Grove addresses its base repository with an explicit `--git-dir`, so it works
with `safe.bareRepository=explicit` without relaxing that setting. Worktree
commands use normal Git discovery, regardless of project filenames.

### Prebuilt binary (no Go)

```sh
curl -fsSL https://raw.githubusercontent.com/KurtPreston/grove/main/install.sh | bash
```

This downloads the latest release for your OS/arch and installs the `grove`
binary to `~/.local/bin`. It also installs optional shell scripts (the `cd`
wrapper and tab-completion helpers) under `$XDG_DATA_HOME/grove` (default
`~/.local/share/grove`). Sourcing those scripts is optional — see
[Shell integration (optional)](#shell-integration-optional). Set `GROVE_VERSION=vX.Y.Z` to pin a version or
`PREFIX=...` to change where the binary lands. You can also download an archive
by hand from the [releases page](https://github.com/KurtPreston/grove/releases).

That's the whole install — `grove` is ready to use.

### Build from source (requires Go)

```sh
git clone <this-repo> grove && cd grove
make install          # builds + installs to ~/.local/bin
```

> Want `grove <branch>` to drop your shell *inside* the worktree it opens? That's
> an opt-in extra that needs a one-line shell hook — see the
> [`cd` recipe](#cd-move-your-shell-into-the-worktree-opt-in). Tab completion
> for branch names and subcommands is also optional — see
> [Shell integration (optional)](#shell-integration-optional). Everything else
> works without either hook.

### Updating

However you installed it, grove can update itself in place:

```sh
grove update           # fetch the latest release and replace the running binary
grove update --force   # reinstall even if already on the latest version
```

`grove update` resolves the latest release from GitHub, downloads the archive for
your OS/arch, verifies it against the release checksums, and atomically swaps the
running binary. If grove's shell-integration scripts are already installed (under
`$XDG_DATA_HOME/grove`, default `~/.local/share/grove` — the `cd` wrapper and
tab-completion scripts), they're refreshed too.
Set `GROVE_VERSION=vX.Y.Z` to pin a specific release (e.g. to downgrade) or
`GROVE_REPO=owner/repo` to update from a fork — the same knobs
[`install.sh`](install.sh) honors.

## Shell integration (optional)

Grove ships small shell scripts alongside the binary. `install.sh` and
`grove update` place them under `$XDG_DATA_HOME/grove` (default
`~/.local/share/grove`); a source checkout has them under `shell/`. None of
this is required for grove to manage worktrees — source only what you want.

### Tab completion

Grove ships optional completion scripts that complete subcommands, flags, and
branch names (local heads plus `origin/*`, filtered by whatever you have typed).
Inside a grove project, `grove sa<TAB>` offers every branch starting with `sa`.

Because a bare argument can also be a directory (see
[Launching any folder](#launching-any-folder)), the same position completes
directory paths: `grove ../../<TAB>` lists the directories in the grandparent,
and `grove ~/Code/<TAB>` walks into `~/Code`. Directory arguments to
`grove launch`, `grove here`, and `grove clone` complete the same way.

Source the script for your shell once (after `compinit` in zsh):

```sh
# bash
source "$HOME/.local/share/grove/grove-completion.bash"
# zsh
source "$HOME/.local/share/grove/grove-completion.zsh"
# fish
source "$HOME/.local/share/grove/grove-completion.fish"
```

Building from source? Point `source` at the matching file under `shell/` in your
checkout instead. Completion requires a grove binary that supports the hidden
`grove __complete` helper (see `grove help`); older builds stay silent.

### `cd` wrapper (for the opt-in `cd` recipe)

The `cd` recipe needs a shell function that reads `$GROVE_CD_FILE` after grove
exits and performs the actual `cd`. Source the wrapper once:

```sh
# bash/zsh
source "$HOME/.local/share/grove/grove.bash"
# fish
source "$HOME/.local/share/grove/grove.fish"
```

See [`cd`: move your shell into the worktree (opt-in)](#cd-move-your-shell-into-the-worktree-opt-in)
for when and why to enable the recipe.

## Usage

| Command | Description |
|---------|-------------|
| `grove clone GIT_URL [FOLDER]` | Clone a repo as a bare `.base` plus a worktree for the default branch under `FOLDER` in the current directory, and seed a starter (commented) `grove.jsonc` |
| `grove BRANCH [--from REF] [--no-fetch] [--sparse PATHS \| --full]` | Switch to (or create) BRANCH's worktree and run the hooks in `grove.json`. When BRANCH is new, `beforeCreateBranch` hooks can abort creation, and `--from REF` bases it off REF (see [Choosing the base branch](#choosing-the-base-branch-for-new-branches)). Creating a worktree fetches only BRANCH and its base branch from `origin`; an existing worktree is fast-forwarded to its upstream, fetching only that branch, while the `onOpen` hooks run. `--no-fetch` skips both and uses local refs. `--sparse PATHS` and `--full` choose which folders the worktree checks out (see [Sparse checkouts](#sparse-checkouts)) |
| `grove DIR` | When the argument is an existing directory (e.g. `grove .` or `grove ~/Code/slakkr`), run its `onOpen` recipes in place — equivalent to `cd DIR && grove here` (see [Launching any folder](#launching-any-folder)). A directory path takes precedence over the branch interpretation |
| `grove open [BRANCH] [TYPES] [--force] [--no-fetch] [--sparse PATHS \| --full]` | Open BRANCH (or the current worktree's branch if omitted/`.`); `TYPES` (comma-separated) filters the configured hooks to those recipe types; `--force` re-runs the `afterFirstOpen` bucket |
| `grove switch [BRANCH] [--no-fetch] [--sparse PATHS \| --full]` | Like a bare BRANCH; with no branch and `fzf` installed, opens a picker |
| `grove path BRANCH [--from REF] [--no-fetch] [--sparse PATHS \| --full]` | Resolve (creating if needed) BRANCH's worktree, fast-forwarding an existing one to its upstream, and print its absolute path to stdout |
| `grove tmux` | Attach the project's tmux session, building a window for every worktree |
| `grove list` / `ls [-t] [--porcelain] [--no-status]` | List worktrees with each branch's last commit time and a `*` for local changes; `-t` orders newest first; `--porcelain` prints `branch<TAB>path`; `--no-status` skips the local-changes check (see [Listing large repos](#listing-large-repos)) |
| `grove prune [--dry-run] [--force] [--keep-branches] [--closed] [--remote \| --no-remote] [--scope local\|all] [--stale DURATION] [--min-age DURATION]` | Remove worktrees whose branches are merged, including squash/rebase merges and detached worktrees whose commits landed, and delete merged branches locally and on `origin` (see [Prune detection](#prune-detection)); never-pushed branches are left alone. A worktree with local changes is kept unless `--force`/`-f` is passed. `--scope local` limits fetching and origin checks to local-related branches. `--closed` also prunes local worktrees and branches whose pull request was closed without merging (via `gh`, without touching `origin`). `--stale DURATION` (e.g. `14d`, `2w`, `48h`) also prunes local worktrees and branches whose last commit is older than `DURATION` without touching `origin`. `--min-age DURATION` (e.g. `12h`, `1d`, `0` to disable) keeps worktrees created more recently than `DURATION` unless `--force` is passed (overrides `prune.minAge`). `--keep-branches` removes only worktrees. `--remote`/`--no-remote` answer the `origin` prompt up front. `--dry-run`/`-n` lists candidates without removing anything |
| `grove rm BRANCH [--force]` | Remove a single worktree (keeps the branch ref); `--force` discards local changes |
| `grove color BRANCH` | Print the deterministic color for a branch |
| `grove launch` / `here [DIR]` | Run the `onOpen` recipes for `DIR` (or cwd) without a worktree — from the project's `grove.json` inside a grove project, otherwise from the user-level config (see [Launching any folder](#launching-any-folder)) |
| `grove update [--force]` | Update grove in place to the latest published release (downloads, verifies, and swaps the binary); `--force` reinstalls even when already current (see [Updating](#updating)) |
| `grove help` | Show help |

Commands write their result to stdout and all status/log output to stderr, so
external tooling can drive grove over SSH and `grove ls | grep foo` filters the
listing. `grove ls` drops its color when stdout is not a terminal; use
`--porcelain` for a stable `branch<TAB>path` format.

`grove rm`/`grove prune` remove a worktree even when it contains submodules —
plain `git worktree remove` refuses those, so grove clears git's submodule guard
for you. Both leave a worktree with local changes (including modified submodule
content) in place: `grove rm BRANCH` tells you to re-run with `--force`, and
`grove prune` lists the branch under "kept because of local changes" and moves
on. Pass `--force` to either one to discard those changes and remove the
worktree anyway. Committed work survives either way: `grove rm` keeps the branch
ref, and `grove prune` only touches branches whose work is already upstream. But
uncommitted work has no ref to survive on, and untracked files are not
recoverable from git at all, which is why `--force` is opt-in.

### Choosing the base branch for new branches

`grove BRANCH` reuses an existing branch when it finds one — locally, or on
`origin` (fetched and tracked). Only when the branch exists nowhere does grove
create it, and then it has to pick a starting point.

Whatever branch you happen to be on, grove **asks** which branch to branch off —
every project branch is offered, with the default and current branches surfaced
first. With `fzf` installed you get the picker; otherwise a numbered menu that
also accepts a typed branch name and defaults to the default branch on a bare
Enter.

Pass `--from REF` to name the base branch up front and skip the prompt (works
with `grove BRANCH`, `grove open`, and `grove path`). This is also what runs in
non-interactive contexts — scripts, pipes, agent shells with stdin at
`/dev/null`, and non-TTY SSH commands never block on the prompt; without
`--from` they fall back to the default branch.

```sh
grove feature/b                 # prompts for the base branch
grove feature/b --from main     # base off main, no prompt
grove feature/b --from feature/a  # stack feature/b on top of feature/a
```

Before creating the branch, grove fetches just two things from `origin`: the
branch itself, in case a teammate already pushed it, and the base branch, so
the new branch starts from its latest commit. Other branches and tags aren't
fetched, which keeps creation fast in repositories with thousands of branches.
If `origin` can't be reached, grove warns and uses local refs.

Pass `--no-fetch` to skip contacting `origin` entirely, or set `"fetch": false`
in `grove.json` to make that the default. The new branch then starts from the
base as last fetched, and a branch that exists only on `origin` but was never
fetched is created fresh instead of tracked. Run `git fetch` yourself first when
that matters. The interactive base-branch picker always lists only branches
already fetched.

## Hooks

When you open a branch, grove runs the recipes declared in the project's
`grove.json` (see [Configuration](#configuration)), grouped into a `hooks`
object with three buckets that control **when** each recipe runs. Each recipe
entry has a `type` plus that type's settings. A recipe is either **built-in**
or an external executable named `grove-recipe-<type>` found on your `PATH`.

Built-in recipes:

| Recipe | Settings | What it does |
|--------|----------|--------------|
| `tmux` | `layout` | Ensures a per-project tmux session with one window per worktree (colored), one pane per `layout` entry, then attaches/switches |
| `vscode-color-config` | — | Writes the branch color into the worktree's `.vscode/settings.json` (shared by VSCode and Cursor) and keeps it out of `git status` |
| `webhook` | `url`, `token`, `params` | POSTs `params` as JSON to `url` (string values support `$VAR` env substitution) |
| `command` | `command`, `shell` | Runs `command` through a login shell (in the worktree, or the project root for a `beforeCreateBranch` entry — see below) |
| `cd` | — | Moves the calling shell into the worktree. Opt-in; needs grove's shell integration sourced (see [below](#cd-move-your-shell-into-the-worktree-opt-in)) |

### The three hooks buckets

They run in a fixed order — **`beforeCreateBranch`** → **`onOpen`** →
**`afterFirstOpen`** — and only `beforeCreateBranch` can **abort** (by exiting
non-zero); the other two only warn on failure and grove continues.

| Bucket | Runs | On failure |
|--------|------|------------|
| `beforeCreateBranch` | Only for a **brand-new branch** (one that exists neither locally nor on `origin`), before it's created | **Aborts** — nothing is created |
| `onOpen` | On **every open**: creating, reopening, or a plain-folder `grove launch`/`here` | Warns, continues |
| `afterFirstOpen` | Once, **after the first open** of a **freshly created worktree** — this includes checking out an *existing* local/origin branch into a new worktree, not just brand-new branches. Runs after `onOpen`; also re-run by `grove open --force` on an existing worktree | Warns, continues |

`afterFirstOpen` is the old create-only (`"onOpen": false`) behavior; `onOpen`
is the old always-run default. Running `onOpen` **first** means a non-blocking
editor launch (e.g. `cursor $GROVE_DIR`) opens immediately, and the one-time
setup runs afterward rather than gating the window behind a long build.
`beforeCreateBranch` is the place for a script that validates the branch itself
— e.g. checking its name against a ticket — before anything exists that would
need cleaning up if it's wrong. It is **not** run by `grove path` (used by
scripts/tooling) and is skipped when reusing an existing branch, since there's
nothing left to gate.

### Interactive-only recipes

Add `"interactiveOnly": true` to any recipe to run it only when grove is started
from a terminal (stdin is a TTY). When a script, pipe, or agent shell runs
`grove BRANCH`, grove skips that recipe and runs the rest, so automation can
provision a worktree and its one-time setup without opening an editor window:

```json
{
  "hooks": {
    "onOpen": [
      { "type": "vscode-color-config" },
      { "type": "command", "command": "zed $GROVE_DIR", "interactiveOnly": true }
    ],
    "afterFirstOpen": [
      { "type": "command", "command": "yarn install" }
    ]
  }
}
```

It works in every bucket, so it can also mark a `beforeCreateBranch` prompt
that only makes sense when a human can answer. Recipes see the same check as
`GROVE_INTERACTIVE`.

> **Renamed:** `afterFirstOpen` was previously called `onCreateWorktree` and ran
> *before* `onOpen`. The old key is still accepted as a deprecated alias (grove
> folds it into `afterFirstOpen` with a warning), but note the order flipped:
> update your config and move any terminal-takeover recipe accordingly (see the
> tmux note below).

```json
{
  "hooks": {
    "beforeCreateBranch": [
      { "type": "command", "command": "$GROVE_PROJECT_DIR/grove-hook-jira-check.sh" }
    ],
    "onOpen": [
      { "type": "vscode-color-config" },
      { "type": "command", "command": "cursor $GROVE_DIR" }
    ],
    "afterFirstOpen": [
      { "type": "command", "command": "nvm use && yarn install && yarn build" }
    ]
  }
}
```

### `command`: run a shell command (e.g. per-project setup, or a branch-name gate)

The `command` recipe runs its `command` through a **login shell** (a no-op
when no `command` is set). Put one-time setup in `afterFirstOpen`; because it
runs after `onOpen`, a non-blocking editor launch opens first and the setup
follows:

```json
{
  "hooks": {
    "onOpen": [
      { "type": "vscode-color-config" },
      { "type": "command", "command": "cursor $GROVE_DIR" }
    ],
    "afterFirstOpen": [
      { "type": "command", "command": "nvm use && yarn install && yarn build" }
    ]
  }
}
```

Now `grove some-branch` in that project creates the worktree, opens the editor,
and only then runs the one-time setup command in it.

> **tmux (and other terminal-takeover recipes):** the `tmux` recipe calls
> `attach`, which hands the terminal to tmux and **blocks grove until you
> detach**. Since `onOpen` now runs before `afterFirstOpen`, a `tmux` recipe in
> `onOpen` would defer `afterFirstOpen` until you detach. For a tmux workflow,
> run one-time setup as a pane command in the tmux `layout` (e.g. `"layout":
> "setup=nvm use && yarn install,shell=,claude=claude"`) rather than in
> `afterFirstOpen`.

Notes:

- The command runs through a **login shell** (`bash -l` by default) so your
  shell environment is sourced — that is what makes shell functions like `nvm
  use` work in a non-interactive run. Override the interpreter with the
  recipe's `shell` field (e.g. `"shell": "zsh"`). The `PATH` grove was
  launched with is put back in front after the profiles run, so a command
  finds the same binaries it does in your terminal (macOS's `path_helper`
  otherwise moves system and Homebrew directories ahead of yours).
- It runs in the **worktree directory**, except for a `beforeCreateBranch`
  entry — the worktree doesn't exist yet there, so it runs in the **project
  root** (`$GROVE_PROJECT_DIR`) instead.
- In `beforeCreateBranch`, a **non-zero exit aborts branch creation** — see
  [Verifying a branch's ticket before creating it](#verifying-a-branchs-ticket-before-creating-it)
  for a worked example.

### `cd`: move your shell into the worktree (opt-in)

By default grove leaves your shell where it is. Add a `cd` recipe to `onOpen`
when you want `grove <branch>` to drop you inside the worktree it just opened:

```json
{ "hooks": { "onOpen": [ { "type": "cd" } ] } }
```

The catch: a binary can't change its parent shell's working directory. So the
`cd` recipe writes the target path to `$GROVE_CD_FILE` and a tiny shell function
does the actual `cd` once grove exits. That function ships with grove, but you
have to source it once from your shell's startup file (see the
[`cd` wrapper](#cd-wrapper-for-the-opt-in-cd-recipe) under
[Shell integration (optional)](#shell-integration-optional)):

```sh
# bash/zsh
echo 'source "$HOME/.local/share/grove/grove.bash"' >> ~/.bashrc
# fish
echo 'source "$HOME/.local/share/grove/grove.fish"' >> ~/.config/fish/config.fish
```

Building from source? Point `source` at `shell/grove.bash` (or `.fish`) inside
your checkout instead. Without the sourced function the `cd` recipe warns once
and does nothing — every other recipe still runs. Put `cd` before a `tmux`
entry in `onOpen` so the destination is recorded before tmux takes over the
terminal.

### `webhook`: generic HTTP POST

The webhook recipe POSTs an arbitrary JSON `params` object to `url`. String
values in `params` (and in `url` / `token`) are expanded with `$VAR` / `${VAR}`
from the grove context environment before the request is sent.

For the remote (SSH) flow, point `url` at the reverse-tunnel endpoint — e.g.
`http://127.0.0.1:39788/open` — which a reverse SSH tunnel
(`RemoteForward 39788 127.0.0.1:39788`) forwards to
[wsm](https://github.com/KurtPreston/wsm) on the machine you SSH'd in from.
When `token` is set, the recipe adds an `Authorization: Bearer <token>` header
(wsm requires a token in all modes).

```json
{
  "type": "webhook",
  "url": "http://127.0.0.1:39788/open",
  "token": "$GROVE_WEBHOOK_TOKEN",
  "params": {
    "host": "devbox",
    "path": "$GROVE_DIR",
    "name": "$GROVE_NAME"
  }
}
```

`GROVE_NAME` is the sanitized branch name (same as grove uses for worktree
directory names). `GROVE_DIR` is the absolute worktree path.

Company-specific companion URLs (JIRA tickets, GitHub PRs, etc.) belong in an
[external recipe](#writing-your-own-recipe) — see
[`docs/grove-recipe-company-links.example.sh`](docs/grove-recipe-company-links.example.sh).

### Writing your own recipe

Use a `type` that isn't built in and drop an executable `grove-recipe-<type>` on
your `PATH`. grove invokes it with the following environment:

| Variable | Meaning |
|----------|---------|
| `GROVE_BRANCH` | the branch being opened (or about to be created) |
| `GROVE_NAME` | sanitized branch name (`/` and `:` → `-`) |
| `GROVE_DIR` | absolute worktree path — in `beforeCreateBranch` this is the *planned* path; the worktree doesn't exist there yet |
| `GROVE_COLOR` / `GROVE_FG` | branch color and a readable foreground |
| `GROVE_PROJECT` / `GROVE_PROJECT_DIR` | project name and its directory |
| `GROVE_BASE` | path to the bare `.base` repo |
| `GROVE_DEFAULT_BRANCH` | the repo's default branch |
| `GROVE_IN_SSH` | `1` when running inside an SSH session |
| `GROVE_CREATED` | `1` when the worktree was created on this invocation (vs. reopened) |
| `GROVE_INTERACTIVE` | `1` when grove was started from a terminal (stdin is a TTY) |
| `GROVE_RECIPE_*` | the recipe entry's own fields (`GROVE_RECIPE_URL`, `GROVE_RECIPE_TOKEN`, `GROVE_RECIPE_LAYOUT`, `GROVE_RECIPE_COMMAND`, `GROVE_RECIPE_SHELL`, plus string `params` keys) |

For a `beforeCreateBranch` entry, the external recipe's exit code is the gate:
non-zero aborts branch creation, just like the built-in `command` recipe.

### Verifying a branch's ticket before creating it

`beforeCreateBranch` is a good place to catch a mistyped ticket number before
it's baked into a branch name (and a PR title, and a changelog...). A `command`
recipe pointed at a small script can look up the ticket, print its summary, and
ask for confirmation — exiting non-zero aborts creation:

```json
{
  "hooks": {
    "beforeCreateBranch": [
      { "type": "command", "command": "$GROVE_PROJECT_DIR/grove-hook-jira-check.sh" }
    ]
  }
}
```

The script extracts a leading `PROJECT-NNN` from `$GROVE_BRANCH`, fetches it
from your issue tracker, and prompts you to confirm the branch and ticket match
before letting `git worktree add` run. Exit `0` for branches with no ticket
prefix, and whenever stdin isn't a TTY (scripted/non-interactive branch
creation), so the hook never blocks automation — only a human declining the
prompt should abort. This is company/tracker-specific, so it's a
`beforeCreateBranch` `command` recipe you write yourself rather than a grove
built-in; see [Writing your own recipe](#writing-your-own-recipe) if you'd
rather ship it as an external `grove-recipe-<type>` instead.

## Example: remote workflow

With this `grove.json` and a reverse SSH tunnel from your workstation
(`RemoteForward 39788 127.0.0.1:39788`):

```json
{
  "hooks": {
    "onOpen": [
      { "type": "vscode-color-config" },
      { "type": "webhook", "url": "http://127.0.0.1:39788/open", "token": "$GROVE_WEBHOOK_TOKEN", "params": { "host": "devbox", "path": "$GROVE_DIR", "name": "$GROVE_NAME" } }
    ]
  }
}
```

1. You're SSH'd into your dev box. In `~/Code/myproj` you type `grove feature/x`.
2. grove creates (or reuses) the `feature-x` worktree (add a [`cd`
   recipe](#cd-move-your-shell-into-the-worktree-opt-in) if you also want your
   dev-box shell moved into it).
3. `vscode-color-config` writes the branch color into `.vscode/settings.json`.
4. `webhook` POSTs `{host, path, name}` (from `params`) back through the tunnel;
   wsm opens/focuses a remote Cursor window on that path.

## Launching any folder

The same color + open-a-view experience works for **any directory**, not just
grove worktrees. This is handy for ordinary repos (e.g. `~/Code/slakkr`) that you
never cloned with `grove clone`.

Put a **user-level** config at `$XDG_CONFIG_HOME/grove/config.json` (default
`~/.config/grove/config.json`). It uses the same `hooks` shape as `grove.json`,
though only the `onOpen` bucket applies — there's no worktree to create outside
a grove project, so `beforeCreateBranch`/`afterFirstOpen` never run here:

```json
{
  "hooks": {
    "onOpen": [
      { "type": "vscode-color-config" },
      { "type": "webhook", "url": "http://127.0.0.1:39788/open", "token": "$GROVE_WEBHOOK_TOKEN", "params": { "host": "devbox", "path": "$GROVE_DIR", "name": "$GROVE_NAME" } }
    ]
  }
}
```

Because it is the same format, grove takes any of four names in that directory —
`config.jsonc`, `config.json`, `grove.jsonc`, `grove.json`, tried in that order.
The `.jsonc` spellings allow comments and trailing commas, exactly as in a
project.

Then, from inside a non-grove folder:

```sh
grove            # bare grove outside a grove project falls back to launch
grove .          # same
grove ~/Code/slakkr          # any existing directory: launch it in place
grove launch     # explicit; grove here is an alias
grove launch ~/Code/slakkr   # launch a specific directory
```

`grove DIR` works whether or not you're inside a grove project: when the
argument names an existing directory it is launched directly (equivalent to
`cd DIR && grove here`), taking precedence over treating the token as a branch
name. Anything that isn't an existing directory still resolves as a branch.

grove runs your user-level `onOpen` hooks against the directory, using the
**folder name** (`slakkr`) for both the color and the webhook view name. No
worktree is created, and your shell is not moved unless you add a
[`cd` recipe](#cd-move-your-shell-into-the-worktree-opt-in).

Notes:

- **The user-level config only applies outside grove projects.** When the
  directory sits under a grove project (a `.base` exists above it), that
  project's `grove.json` supplies the `onOpen` hooks and grove never reads the
  user-level file — so `grove .` in a worktree works even with no user config
  at all.
- **No default hooks are assumed.** For a directory outside every grove project,
  a missing (or unreadable, or malformed) user config is a hard error naming the
  file and the problem — grove never invents behavior.
- The webhook sends whatever you put in `params` (with env substitution) to
  wsm, so the dedicated virtual-desktop view is handled on the workstation.
- Theming a *remote* Cursor window relies on writing the folder's
  `.vscode/settings.json` (added to `.git/info/exclude` locally, just like the
  worktree flow). Drop `vscode-color-config` from the user config if you don't
  want that.
- A bare `grove` inside a grove project behaves as before (fzf picker); the
  no-argument launch fallback only kicks in when no `.base` is found above the
  current directory. An explicit directory argument like `grove .` or
  `grove ~/Code/slakkr`, however, always launches that directory directly.

## Project layout created by `grove clone URL myproj`

```
./myproj/
├── .base/          # bare repo (shared object store) for all worktrees
├── grove.jsonc     # this project's config (machine-local; not committed)
├── main/           # worktree for the default branch
└── feature-x/      # worktree for branch feature/x  ('/' -> '-' in the dir name)
```

## Configuration

All configuration lives in a single `grove.json` at the project root, **beside
`.base`** — not inside a worktree, so it is never committed and can safely hold
machine-specific values (a webhook token, an SSH host alias). grove reads
`grove.jsonc` in preference to `grove.json`, and either extension tolerates `//`
and `/* */` comments plus trailing commas. `grove clone` seeds a starter
`grove.jsonc` (commented, with ready-to-uncomment example recipes); edit it to
taste. See [`examples/`](examples/) for copy-paste configs (e.g. driving wsm
over a reverse SSH tunnel). It is validated by
[`grove.schema.json`](grove.schema.json); add a `$schema` reference for editor
autocomplete and inline validation.

```json
{
  "$schema": "https://raw.githubusercontent.com/KurtPreston/grove/main/grove.schema.json",
  "copy": [".env"],
  "hooks": {
    "beforeCreateBranch": [
      { "type": "command", "command": "$GROVE_PROJECT_DIR/grove-hook-jira-check.sh" }
    ],
    "onOpen": [
      { "type": "vscode-color-config" },
      { "type": "webhook", "url": "http://127.0.0.1:39788/open", "token": "$GROVE_WEBHOOK_TOKEN", "params": { "host": "devbox", "path": "$GROVE_DIR", "name": "$GROVE_NAME" } }
    ],
    "afterFirstOpen": [
      { "type": "command", "command": "nvm use && yarn install && yarn build" }
    ]
  }
}
```

| Key | Default | Description |
|-----|---------|-------------|
| `copy` | `[".env"]` | Untracked files copied from the default-branch worktree into new worktrees |
| `hooks` | `{ "onOpen": [{ "type": "tmux" }] }` | The three lifecycle buckets, each an ordered array of recipes (see [Hooks](#hooks)) |
| `prune` | _(see below)_ | Tunes how `grove prune` decides which branches count as merged (see [Prune detection](#prune-detection)) |
| `fetch` | `true` | Whether opening a branch contacts `origin`; `false` works from local refs, like `--no-fetch` (see [Choosing the base branch](#choosing-the-base-branch-for-new-branches)) |
| `sparse` | _(full checkout)_ | Folders new worktrees check out, for large monorepos (see [Sparse checkouts](#sparse-checkouts)) |
| `list` | `{ "status": true, "statusTimeout": 2 }` | Tunes `grove list`'s local-changes check (see [Listing large repos](#listing-large-repos)) |

When `grove.json` is absent, or its `hooks` key is omitted, grove falls back to
these defaults, so a project works before you write any config. An explicit
`hooks` object (even one that sets only one bucket) is respected exactly, with
the other buckets empty — it does not merge with the defaults. A malformed file
is non-fatal: grove warns and uses the defaults.

### Prune detection

`grove prune` cleans up worktrees and branches together. It keeps any candidate
worktree that has local changes unless you pass `--force`. A worktree is a
candidate when its branch is:

- **merged** — an ancestor of `origin/<default>` (`git branch --merged`);
- **squashed** — its net diff already exists in `origin/<default>`, detected via
  patch-equivalence so squash- and rebase-merged branches are caught even though
  their tips are not ancestors (on by default). When the patches differ because
  `origin/<default>` changed nearby lines before the squash landed, prune also
  tries each commit since the branch forked that touches all of the branch's
  files (up to 50, oldest first): if merging the branch into that commit
  (`git merge-tree`, git 2.38+) changes nothing, the branch's work is already
  there;
- **pr #N** — every commit on it is part of a pull request that was merged or
  squash-merged, even if the request gained more commits after the branch was
  last fetched or was superseded by a later request (on by default; see below);
- **forge** — matched to a merged pull request reported by the forge (opt-in);
- **closed #N** — when `--closed` is passed, matched via `gh` to a closed
  (unmerged) pull request whose head contains the branch's tip, provided the
  branch has no open pull request. Closed-PR worktrees still keep local changes
  unless `--force` is passed, respect `prune.protect`, and never delete
  unmerged branches from `origin`;
- **stale (&lt;age&gt;)** — when `--stale DURATION` (e.g. `14d`, `2w`, `48h`) is
  passed, any local worktree (including detached worktrees) or local branch
  whose tip commit is older than `DURATION`. Stale worktrees still keep local
  changes unless `--force` is passed, respect `prune.protect`, and never delete
  unmerged branches from `origin`.

A detached worktree (`(no branch)` in `grove list`) is judged by its HEAD
commit: **merged** if it is an ancestor of `origin/<default>`, **squashed** if
its net diff is there, or **subject** if every non-merge commit that only HEAD
holds (no branch, remote-tracking ref, or tag reaches it) landed in
`origin/<default>` under the same subject, ignoring a trailing ` (#N)`. The
subject check catches a commit checked out to test a merge and then
squash-merged against a newer default branch, whose diff no longer matches. It
is a heuristic, so it runs only with squash detection on, and prune still lists
each candidate and asks before removing anything.

A branch is never a candidate just because its upstream is "gone". grove points
every branch at `origin/<branch>` for push/pull ergonomics, so a branch that was
never pushed is indistinguishable from one whose upstream was deleted — `git
branch -vv` reports `[origin/<branch>: gone]` for both, and no local ref, reflog,
or track field tells them apart. Pruning on that signal would discard
never-pushed work, so grove removes a worktree only when its work is provably
upstream (merged/squashed/pr/forge).

Branches are judged the same way. Prune deletes the branch of every worktree it
removes, plus any other merged local branch that no remaining worktree has
checked out. One `[y/N]` prompt covers worktrees and local branches. It also
lists merged branches on `origin` and asks `[Y/n]` before deleting them there,
since that changes the remote for everyone. `--remote` deletes them without
asking, and `--no-remote` skips them. Without a terminal (and no flag), prune
leaves `origin` alone. Pass `--keep-branches` to remove worktrees only and keep
every branch ref.

The default branch is never pruned, and neither is any branch matching a
`prune.protect` glob (by default `main`, `master`, `develop`, `staging`, and
`release*`). Those branches are often ancestors of the default branch — a
release branch cut with no new commits yet — without being finished work.

#### Limiting prune on large repositories

By default (`--scope all`), prune fetches all origin branches, mirrors pull
request heads when enabled, and checks every origin branch. For large shared
repositories, limit cleanup to your local work:

```sh
grove prune --scope local --dry-run
grove prune --scope local
```

Local scope still checks all local branches and worktrees, including detached
worktrees. It fetches and checks only origin branches sharing a local branch's
name or configured as a local branch's origin upstream (even with a different
name). The default branch is also fetched for merge detection but never deleted.
Missing selected branches have their stale origin tracking refs pruned; unrelated
origin refs are left alone. It does not fetch tags or mirror pull request heads,
and does not consult previously mirrored heads, even with `pullRefs: true`.

Normal ancestry and squash/rebase detection remain enabled, along with the
optional forge check. Some merged branches may be kept when recognizing their
squash merge requires later commits from a pull request; enable the forge check,
which fetches only the merged requests of local branches, or use `--scope all`
for that broader detection. Dirty-worktree protection, protected branches, and
deletion confirmations are unchanged. `--remote` authorizes deletion only
within the selected scope; `--no-remote` still skips origin deletion candidates.
As with full scope, `--dry-run` refreshes tracking refs but removes no worktrees
or local/remote branches.

Set `"prune": { "scope": "local" }` in your project config to make this the
default. `--scope local` or `--scope all` overrides it for one run; `--scope=local`
and `--scope=all` are also accepted.

The optional `prune` block tunes the scope, squash and forge checks, and protected
branches:

```jsonc
"prune": {
  "scope": "all",                 // default; "local" limits fetching and origin checks to local-related branches
  "minAge": "12h",                // optional; keep worktrees created more recently than this unless --force or --min-age 0
  "detectSquash": true,           // default; set false to disable patch-equivalence detection
  "pullRefs": true,               // default; set false to skip fetching pull request heads
  "forge": {
    "enabled": false,             // default; when true, consult the forge via the gh CLI
    "repo": "github.com/owner/repo" // optional; overrides the slug derived from origin
  },
  "protect": ["main", "master", "develop", "staging", "release*"] // default; branch globs prune never touches
}
```

The pull request check needs no forge API. Prune fetches the head ref forges
publish for every pull request (`refs/pull/N/head` on GitHub and Gitea,
`refs/merge-requests/N/head` on GitLab) into `refs/grove/`. Requests the forge
no longer publishes are pruned. A branch, or a detached worktree's HEAD, counts
as merged when one of those heads contains it and the request landed in
`origin/<default>`: either its head is an ancestor, or a commit naming the
request (as forges title squash merges, such as `(#50)`) carries exactly the
request's net diff. A matching diff alone isn't enough, since an open request
can match an unrelated upstream change by chance. This catches a branch whose
squashed diff no longer matches because review fixes were pushed from
elsewhere. A squash whose message doesn't name its request isn't recognized. A
remote that publishes no such refs fetches nothing. The check runs only with
squash detection on and is skipped on partial clones and in local scope. The first
fetch downloads every pull request's commits, which can be large on a repository
with thousands of them; set `"pullRefs": false` to skip it.

The forge check runs one `gh pr list --state merged` query for the repository's
200 most recent merges into the default branch, plus one per local branch name (and, in local scope, per
selected origin name), so a branch merged long ago on a busy repository is still
found. It fetches the head of each merged request found by name that isn't
local yet into `refs/grove/pull/N`, since forges usually delete a branch on
merge. A branch is a candidate when its tip is inside one of those merged
requests: an ancestor of, or equal to, the request's head. Requests merged into
another branch, such as the lower layer of a stack, don't count. That catches a branch
whose request gained review fixes or `main` merges pushed from elsewhere, and
never counts commits added after the merge or a reused branch name. It requires
`gh` on `PATH` and authentication for the remote's host; if `gh` is missing, the
repo can't be resolved, or the query fails, grove warns once and falls back to
the git-only checks. Run `grove prune --dry-run` to preview candidates (with
their reason) without removing anything.

### Listing large repos

`grove list` marks a worktree with local changes by running `git status` in it.
The checks run in parallel, and rows print in order as each one finishes. On a
very large repo a single status can take seconds, notably the first run after a
reboot while git starts its fsmonitor daemon. So the listing waits at most
`list.statusTimeout` seconds (default 2) in total, and shows `?` for rows still
pending. Those statuses keep running in the background, so the next listing is
usually fast again.

```jsonc
"list": {
  "status": true,       // default; set false to skip the local-changes check
  "statusTimeout": 2    // default; seconds to wait in total, 0 waits for every check
}
```

Pass `--no-status` to skip the check for a single run. `--porcelain` never runs
it.

### Sparse checkouts

In a large monorepo where you mostly work in a few folders, set `sparse` so new
worktrees check out only those folders, using git's cone-mode
[sparse checkout](https://git-scm.com/docs/git-sparse-checkout). Files at the
repository root, such as lockfiles and tool configs, are always included.

```jsonc
"sparse": ["apps/web", "packages/ui"]
```

Commits, branches, merges, and pull requests still cover the whole repository.
Only the files on disk are limited, and files outside those folders stay as
they are in each commit. Include any folders your build, tests, or git hooks
read from, such as shared packages or a folder of pre-commit scripts. A hook
that scans the whole working tree for files can't pass in a sparse checkout;
skip it locally (with pre-commit, `SKIP=hook-id git commit`) and let CI run it.

`sparse` is opt-in, and `grove clone` always checks out the default branch in
full. The setting applies only when grove creates a worktree, so turning it on
leaves existing worktrees alone. To override it or reshape a worktree, pass
these to `grove BRANCH`, `grove open`, `grove switch`, or `grove path`:

- `--sparse PATHS` checks out only `PATHS` (comma-separated, or repeat the
  flag). On an existing worktree it narrows the checkout only when the
  worktree has no local changes, so changes are never hidden. Adding folders
  to a sparse worktree is always allowed.
- `--full` checks out everything. On an existing sparse worktree it widens it
  to a full checkout.

```sh
grove feature/b --from main                   # uses grove.json's "sparse"
grove feature/b --from main --sparse apps/api # just apps/api this time
grove feature/b --full                        # widen an existing worktree
```

Git keeps the sparse setting per worktree. The first sparse worktree turns on
git's `extensions.worktreeConfig` for the project, which needs Git 2.35 or
newer.

The only environment input grove reads directly is `GROVE_CD_FILE`, which the
shell integration sets so the opt-in
[`cd` recipe](#cd-move-your-shell-into-the-worktree-opt-in) can tell it where to
move your shell; it is not user configuration.

A separate **user-level** config at `~/.config/grove/config.json` (honoring
`$XDG_CONFIG_HOME`, and also readable as `config.jsonc`, `grove.jsonc`, or
`grove.json`) drives `grove launch` for folders that are **not** grove
projects; inside a project the project's own `grove.json` is used instead. It
reuses the `hooks` shape above (only `onOpen` applies) but has **no defaults** —
see [Launching any folder](#launching-any-folder).

## tmux theming

The `tmux` recipe stores the branch color in per-window options `@grove_bg` and
`@grove_fg`. Reference them from your `tmux.conf` window-status format, e.g.:

```tmux
set -g window-status-current-format "#[bg=#{?@grove_bg,#{@grove_bg},cyan},fg=#{?@grove_fg,#{@grove_fg},black},bold] #I:#W "
set -g window-status-format "#[fg=#{?@grove_bg,#{@grove_bg},white}] #I:#W "
```
