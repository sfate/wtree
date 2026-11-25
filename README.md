# wtree — Git Worktree Helper

A CLI for managing git worktrees organised by ticket reference or arbitrary name. By default, worktrees are stored in a `.wtree/` subdirectory inside each repository and can be listed, created, and cleaned up with simple commands.

## Install

Build from source and link the binary into `~/.local/bin`:

```bash
git clone https://github.com/sfate/wtree.git
cd wtree
make build
mkdir -p ~/.local/bin
ln -sf "$PWD/build/wtree" ~/.local/bin/wtree
```

Make sure `~/.local/bin` is in your `PATH`:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

## Shell integration

`wtree` needs shell integration to `cd` into worktree directories. Add the matching snippet to your shell config.

**zsh** (`~/.zshrc`):
```zsh
WTREE_BIN="$HOME/.local/bin/wtree"

if [[ -x "$WTREE_BIN" ]]; then
  __wtree_init="$("$WTREE_BIN" --shell-init zsh 2>/dev/null)"
  if [[ $? -eq 0 && -n "$__wtree_init" ]]; then
    eval "$__wtree_init"
  fi
  unset __wtree_init
fi

unset WTREE_BIN
```

**bash** (`~/.bashrc`):
```bash
WTREE_BIN="$HOME/.local/bin/wtree"

if [[ -x "$WTREE_BIN" ]]; then
  __wtree_init="$("$WTREE_BIN" --shell-init bash 2>/dev/null)"
  if [[ $? -eq 0 && -n "$__wtree_init" ]]; then
    eval "$__wtree_init"
  fi
  unset __wtree_init
fi

unset WTREE_BIN
```

Both integrations enable Tab completion for existing worktree names and their checked-out branches. For zsh, initialize the completion system with `autoload -Uz compinit; compinit` before evaluating the integration. Reload your shell configuration after rebuilding wtree to activate completion.

**How it works:** navigation commands (`wtree <ref>`, `wtree --root`) print only the target path to stdout. The shell function captures that output and calls `cd`. All other output (branch names, status messages) goes to stderr and displays in your terminal normally. Non-navigation commands (`--list`, `--delete`, etc.) bypass the wrapper and run directly.

## Configuration

On first run inside a git project, wtree automatically adds an entry for that project to `~/.config/wtree/config.yml`. It then continues with the requested operation using the default settings for that project until you customize them.

```yaml
# ~/.config/wtree/config.yml

projects:
  - path: ~/code/project-abc
    base_dir: ~/.wtree/project-abc   # optional — default is ~/code/project-abc/.wtree
    ticket_prefix: AB-   # optional — enables automatic branch derivation from refs like AB-1234
    branch_prefix: ob-    # optional — prepended to ticket prefix: ob- + ab- → ob-ab-1234
    hooks:
      post_navigation: ~/.config/wtree/hooks/project-abc/post_navigation.sh
      post_delete: ~/.config/wtree/hooks/project-abc/post_delete.sh

  - path: ~/code/project-multi
    ticket_prefix: [AB-, BCD-]   # a list — first prefix the ref starts with wins: AB-6620 → ob-ab-6620, BCD-124 → ob-bcd-124
    branch_prefix: ob-

  - path: ~/code/personal-site
    # no ticket_prefix — branch must always be supplied explicitly
```

**Rules:**
- the YAML root contains `projects` only
- `base_dir` is optional per project; when omitted it defaults to `<project>/.wtree`
- `ticket_prefix` is optional; it is a string or a list of strings. If omitted, `[branch]` must always be passed explicitly
- `branch_prefix` is optional; only meaningful when `ticket_prefix` is set
- `hooks` are optional; each entry is a path to an executable script
- Project `path` must be unique across all entries

**Git ignore:**

If you use the default in-project base dir, add `.wtree/` to your repository’s `.gitignore`:

```gitignore
.wtree/
```

**Hook arguments:**

| Hook | Arguments |
|---|---|
| `post_navigation` | `<ref> <project_name> <worktree_dir>` |
| `post_delete` | `<ref>` |

**Branch derivation:**

| `ticket_prefix` | `branch_prefix` | ref | branch |
|---|---|---|---|
| `AB-` | `ob-` | `AB-1234` | `ob-ab-1234` |
| `AB-` | _(absent)_ | `AB-1234` | `ab-1234` |
| `[AB-, BCD-]` | `ob-` | `BCD-124` | `ob-bcd-124` |
| `[AB-, BCD-]` | `ob-` | `AB-1234` | `[branch]` required |
| _(absent)_ | any | `AB-1234` | `[branch]` required |

## Commands

### Create / switch to a worktree

```bash
wtree <ref> [branch] [base_branch]
```

For an existing worktree, pass either its name or its exact checked-out branch, including branches containing `/`. A worktree name takes precedence over a matching branch. If multiple managed worktrees use the same branch, use the worktree name to disambiguate. Branch aliases apply only when no additional positional arguments are supplied.

If `ticket_prefix` is configured and `<ref>` starts with one of its prefixes, the branch name is derived automatically. Otherwise `[branch]` is required.

```bash
wtree AB-1234                        # auto-derives branch from ticket number
wtree feature-x my-feature-branch    # explicit branch
wtree feature-x my-branch develop    # explicit branch and base branch
wtree my-feature-branch              # navigate to existing feature-x by branch
wtree feat/my-feature                # navigate by an existing slash-containing branch
```

### List worktrees

```bash
wtree --list
```

Prints an ASCII table with Ref, Branch, and Last Activity columns, sorted by most recent activity.

### Delete a worktree

```bash
wtree --delete <ref>
```

### Navigate to project root

```bash
wtree --root
```

### Remove all worktrees for the current project

```bash
wtree --clean
```

### Remove stale worktrees

```bash
wtree --clean-stale
```

Lists worktrees with no commit activity in the last two weeks, shows a confirmation prompt, then removes them.

### Help

```bash
wtree --help
wtree -h
```

### Version

```bash
wtree --version
```

The value comes from the repository [VERSION](/Users/oleksiibobyriev/blackholesun/wtree/VERSION) file by default, and release builds override the embedded value with the same version string.

## Development

```bash
make build       # compile binary
make test        # run tests
make lint        # go vet + golangci-lint
make audit       # govulncheck
make release           # tag and push patch release (v1.2.3 → v1.2.4)
make release BUMP=minor  # v1.2.3 → v1.3.0
make release BUMP=major  # v1.2.3 → v2.0.0
make clean       # remove binary and dist/
```

`make release` requires a clean worktree, verifies that [VERSION](/Users/oleksiibobyriev/blackholesun/wtree/VERSION) matches the latest tag, bumps the version, commits the `VERSION` change, pushes the commit, and then pushes the new tag.

## License

See [LICENSE](/Users/oleksiibobyriev/blackholesun/wtree/LICENSE).
