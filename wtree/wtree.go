// Package wtree provides a library for managing git worktrees organised by ticket
// or arbitrary reference names. It keeps worktrees in a central directory and
// exposes lifecycle hooks so embedders can run project-specific setup/teardown.
package wtree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	gitpkg "github.com/sfate/wtree/git"
	"github.com/sfate/wtree/tools"
)

// WorktreeEntry describes a single worktree tracked by the manager.
type WorktreeEntry struct {
	Ref          string
	Branch       string
	LastCommitAt time.Time
}

// RelativeAge returns a human-readable string such as "3 days ago".
func (e WorktreeEntry) RelativeAge() string {
	return tools.TimeRelative(e.LastCommitAt)
}

// Manager provides operations over git worktrees for a single project.
type Manager struct {
	cfg        Config
	projectDir string
	git        gitpkg.Client
	logger     Logger
}

// New creates a Manager rooted at the git project that contains the current
// working directory. It returns an error if the CWD is not inside a git repo.
func New(cfg Config) (*Manager, error) {
	dir, err := gitpkg.FindRoot()
	if err != nil {
		return nil, err
	}
	return NewManager(dir, cfg, ManagerDeps{}), nil
}

// NewAt creates a Manager with an explicit project directory, skipping git
// root detection.
func NewAt(cfg Config, projectDir string) *Manager {
	return NewManager(projectDir, cfg, ManagerDeps{})
}

// NewManager creates a Manager with explicit project directory and dependencies.
func NewManager(projectDir string, cfg Config, deps ManagerDeps) *Manager {
	gitClient := deps.Git
	if gitClient == nil {
		gitClient = gitpkg.NewClient()
	}
	logger := deps.Logger
	if logger == nil {
		logger = discardLogger{}
	}
	return &Manager{
		cfg:        cfg,
		projectDir: projectDir,
		git:        gitClient,
		logger:     logger,
	}
}

// ProjectDir returns the absolute path of the git project root.
func (m *Manager) ProjectDir() string { return m.projectDir }

// ProjectName returns the base name of the project directory.
func (m *Manager) ProjectName() string { return filepath.Base(m.projectDir) }

func (m *Manager) worktreeProjectDir() string {
	return m.cfg.BaseDir
}

func (m *Manager) worktreeDir(ref string) string {
	return filepath.Join(m.worktreeProjectDir(), ref)
}

// List returns all worktree entries for the current project, sorted by
// LastCommitAt descending.
func (m *Manager) List() ([]WorktreeEntry, error) {
	wpd := m.worktreeProjectDir()
	dirEntries, err := os.ReadDir(wpd)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var entries []WorktreeEntry
	for _, de := range dirEntries {
		if !de.IsDir() {
			continue
		}
		ref := de.Name()
		wtDir := filepath.Join(wpd, ref)

		registered, err := m.git.WorktreeRegistered(m.projectDir, wtDir)
		if err != nil {
			return nil, err
		}
		if !registered {
			continue
		}

		branch, err := m.git.CurrentBranch(wtDir)
		if err != nil || branch == "" {
			continue
		}

		commitTime, _ := m.git.LastCommitTime(wtDir, branch)

		entries = append(entries, WorktreeEntry{
			Ref:          ref,
			Branch:       branch,
			LastCommitAt: commitTime,
		})
	}

	sortEntriesDesc(entries)
	return entries, nil
}

// Create creates (or navigates to an existing) worktree for the given ref.
//
// With no branch or baseBranch, ref may also be the exact branch of an existing
// managed worktree. An existing worktree name takes precedence over a branch.
// If branch is empty, the manager attempts to derive one from the ref using
// TicketPrefixes/BranchPrefix. Missing local branches are created from
// origin/<branch> when that remote branch exists; otherwise baseBranch is used,
// resolving from origin/HEAD when baseBranch is empty.
//
// Returns the worktree directory path, whether the worktree already existed,
// and any error.
func (m *Manager) Create(ref, branch, baseBranch string) (dir string, existed bool, err error) {
	if branch == "" && baseBranch == "" {
		ref, err = m.resolveNavigationRef(ref)
		if err != nil {
			return "", false, err
		}
	}
	if err := validateRef(ref); err != nil {
		return "", false, err
	}

	wtDir := m.worktreeDir(ref)

	// Ensure parent directory exists.
	if err := os.MkdirAll(m.worktreeProjectDir(), 0o755); err != nil {
		return "", false, err
	}

	// Check if worktree is already registered.
	registered, err := m.git.WorktreeRegistered(m.projectDir, wtDir)
	if err != nil {
		return "", false, err
	}
	if registered {
		m.logger.Errorf("Worktree already exists.\n")
		if m.cfg.PostNavigation != nil {
			if err := m.cfg.PostNavigation(ref, m.ProjectName(), wtDir); err != nil {
				return wtDir, true, err
			}
		}
		return wtDir, true, nil
	}
	if _, err := os.Stat(wtDir); err == nil {
		return "", false, fmt.Errorf("worktree path exists but is not registered: %s", wtDir)
	} else if !os.IsNotExist(err) {
		return "", false, err
	}

	// Derive branch if not supplied.
	if branch == "" {
		branch, err = m.deriveBranch(ref)
		if err != nil {
			return "", false, err
		}
	}

	m.logger.Errorf("Using branch name: %s\n", branch)
	exists, err := m.git.BranchExists(m.projectDir, branch)
	if err != nil {
		return "", false, err
	}
	if !exists {
		startPoint := baseBranch
		remoteBranch := "origin/" + branch
		remoteExists, err := m.git.RemoteBranchExists(m.projectDir, "origin", branch)
		if err != nil {
			return "", false, err
		}
		if remoteExists {
			startPoint = remoteBranch
			m.logger.Errorf("Branch does not exist locally; creating from remote: %s.\n", startPoint)
		} else {
			// Derive base branch if not supplied.
			if startPoint == "" {
				startPoint, err = m.git.BaseBranch(m.projectDir)
				if err != nil {
					return "", false, err
				}
			}
			m.logger.Errorf("Branch does not exist; creating from: %s.\n", startPoint)
		}
		if err := m.git.EnsureBranch(m.projectDir, branch, startPoint); err != nil {
			return "", false, err
		}
	}

	if err := m.git.WorktreeAdd(m.projectDir, wtDir, branch); err != nil {
		return "", false, err
	}

	if m.cfg.PostNavigation != nil {
		if err := m.cfg.PostNavigation(ref, m.ProjectName(), wtDir); err != nil {
			return wtDir, false, err
		}
	}
	return wtDir, false, nil
}

// resolveNavigationRef maps an exact branch alias to a managed worktree name.
func (m *Manager) resolveNavigationRef(ref string) (string, error) {
	if validateRef(ref) == nil {
		wtDir := m.worktreeDir(ref)
		registered, err := m.git.WorktreeRegistered(m.projectDir, wtDir)
		if err != nil {
			return "", err
		}
		if registered {
			return ref, nil
		}
		if _, err := os.Stat(wtDir); err == nil {
			return ref, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}

	entries, err := m.List()
	if err != nil {
		return "", err
	}
	var matches []string
	for _, entry := range entries {
		if entry.Branch == ref {
			matches = append(matches, entry.Ref)
		}
	}
	switch len(matches) {
	case 0:
		return ref, nil
	case 1:
		return matches[0], nil
	default:
		sort.Strings(matches)
		return "", fmt.Errorf("branch %q matches multiple worktrees: %s; use a worktree name", ref, strings.Join(matches, ", "))
	}
}

// Delete removes the worktree identified by ref.
func (m *Manager) Delete(ref string) error {
	if err := validateRef(ref); err != nil {
		return fmt.Errorf("delete: %w", err)
	}

	wtDir := m.worktreeDir(ref)
	if _, err := os.Stat(wtDir); os.IsNotExist(err) {
		return fmt.Errorf("worktree not found: %s", ref)
	}
	if err := m.ensureWorktreesClean([]string{ref}); err != nil {
		return err
	}

	m.logger.Infof("Removing worktree: %s\n", ref)
	if err := m.git.WorktreeRemove(m.projectDir, wtDir); err != nil {
		return err
	}
	m.logger.Infof("Worktree removed.\n")

	if m.cfg.PostDelete != nil {
		return m.cfg.PostDelete(ref)
	}
	return nil
}

// Clean removes all worktrees for the current project.
func (m *Manager) Clean() error {
	wpd := m.worktreeProjectDir()
	dirEntries, err := os.ReadDir(wpd)
	if err != nil {
		if os.IsNotExist(err) {
			m.logger.Infof("No worktrees to clean for project: %s\n", m.ProjectName())
			return nil
		}
		return err
	}
	var refs []string
	for _, de := range dirEntries {
		if de.IsDir() {
			refs = append(refs, de.Name())
		}
	}
	if err := m.ensureWorktreesClean(refs); err != nil {
		return err
	}

	m.logger.Infof("Cleaning all worktrees for project: %s\n", m.ProjectName())

	var errs []error
	for _, de := range dirEntries {
		if !de.IsDir() {
			continue
		}
		ref := de.Name()
		wtDir := filepath.Join(wpd, ref)
		m.logger.Infof("Removing: %s\n", ref)
		if err := m.git.WorktreeRemove(m.projectDir, wtDir); err != nil {
			errs = append(errs, fmt.Errorf("remove %s: %w", ref, err))
			continue
		}

		if m.cfg.PostDelete != nil {
			if err := m.cfg.PostDelete(ref); err != nil {
				errs = append(errs, fmt.Errorf("post-delete %s: %w", ref, err))
			}
		}
	}

	// Remove empty project worktree directory.
	m.removeEmptyDir(wpd)
	if len(errs) == 0 {
		m.logger.Infof("All worktrees cleaned.\n")
		return nil
	}
	return errors.Join(errs...)
}

// CleanStale returns worktree entries with no commit activity within the given
// age duration. Results are sorted by LastCommitAt descending.
func (m *Manager) CleanStale(age time.Duration) ([]WorktreeEntry, error) {
	entries, err := m.List()
	if err != nil {
		return nil, err
	}

	cutoff := time.Now().Add(-age)
	var stale []WorktreeEntry
	for _, e := range entries {
		if !e.LastCommitAt.IsZero() && e.LastCommitAt.Before(cutoff) {
			stale = append(stale, e)
		}
	}
	return stale, nil
}

// DeleteEntries removes all worktrees in the provided slice.
func (m *Manager) DeleteEntries(entries []WorktreeEntry) error {
	refs := make([]string, 0, len(entries))
	for _, e := range entries {
		refs = append(refs, e.Ref)
	}
	if err := m.ensureWorktreesClean(refs); err != nil {
		return err
	}

	var errs []error
	for _, e := range entries {
		if err := validateRef(e.Ref); err != nil {
			errs = append(errs, fmt.Errorf("remove %q: %w", e.Ref, err))
			continue
		}
		m.logger.Infof("Removing: %s\n", e.Ref)
		wtDir := m.worktreeDir(e.Ref)
		if err := m.git.WorktreeRemove(m.projectDir, wtDir); err != nil {
			errs = append(errs, fmt.Errorf("remove %s: %w", e.Ref, err))
			continue
		}

		if m.cfg.PostDelete != nil {
			if err := m.cfg.PostDelete(e.Ref); err != nil {
				errs = append(errs, fmt.Errorf("post-delete %s: %w", e.Ref, err))
			}
		}
	}

	m.removeEmptyDir(m.worktreeProjectDir())
	return errors.Join(errs...)
}

func (m *Manager) ensureWorktreesClean(refs []string) error {
	var dirty []string
	for _, ref := range refs {
		isDirty, err := m.git.WorktreeDirty(m.worktreeDir(ref))
		if err != nil {
			return fmt.Errorf("check worktree %q status: %w", ref, err)
		}
		if isDirty {
			dirty = append(dirty, ref)
		}
	}
	if len(dirty) > 0 {
		return fmt.Errorf("refusing to remove worktrees with uncommitted changes: %s", strings.Join(dirty, ", "))
	}
	return nil
}

func validateRef(ref string) error {
	if ref == "" {
		return fmt.Errorf("ref is required")
	}
	if ref == "." || ref == ".." || strings.ContainsAny(ref, "/\\\x00") {
		return fmt.Errorf("invalid ref %q: refs must be a single path component", ref)
	}
	return nil
}

// deriveBranch converts a ticket-style ref (e.g. "AB-1234") into a branch name
// using the first configured ticket prefix that the ref starts with.
func (m *Manager) deriveBranch(ref string) (string, error) {
	prefix, ok := m.matchTicketPrefix(ref)
	if !ok {
		return "", fmt.Errorf("[branch] is required")
	}
	num := strings.TrimPrefix(ref, prefix)
	branchName := m.cfg.BranchPrefix + strings.ToLower(prefix) + num

	found, err := m.git.FindBranch(m.projectDir, branchName)
	if err != nil {
		return "", fmt.Errorf("find branch %q: %w", branchName, err)
	}
	if found != "" {
		return found, nil
	}
	return branchName, nil
}

func (m *Manager) matchTicketPrefix(ref string) (string, bool) {
	for _, p := range m.cfg.TicketPrefixes {
		if p != "" && strings.HasPrefix(ref, p) {
			return p, true
		}
	}
	return "", false
}

func (m *Manager) removeEmptyDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) == 0 {
		_ = os.Remove(dir)
	}
}

func sortEntriesDesc(entries []WorktreeEntry) {
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].LastCommitAt.After(entries[j].LastCommitAt)
	})
}
