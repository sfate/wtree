package wtree

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type fakeGitClient struct {
	currentBranches map[string]string
	registeredPaths map[string]bool
	branches        map[string]bool
	remoteBranches  map[string]bool
	findBranch      map[string]string
	findBranchErr   error
	removeErrors    map[string]error
	dirtyPaths      map[string]bool
	dirtyErrors     map[string]error
	removedPaths    []string
	ensureBranch    string
	ensureBase      string
	baseBranch      string
	baseBranchErr   error
	ensureBranchErr error
}

func (f *fakeGitClient) CurrentBranch(dir string) (string, error) {
	return f.currentBranches[dir], nil
}

func (f *fakeGitClient) LastCommitTime(dir, branch string) (time.Time, error) {
	return time.Time{}, nil
}

func (f *fakeGitClient) BaseBranch(dir string) (string, error) {
	if f.baseBranchErr != nil {
		return "", f.baseBranchErr
	}
	if f.baseBranch != "" {
		return f.baseBranch, nil
	}
	return "main", nil
}

func (f *fakeGitClient) FindBranch(dir, branch string) (string, error) {
	if f.findBranchErr != nil {
		return "", f.findBranchErr
	}
	if found, ok := f.findBranch[branch]; ok {
		return found, nil
	}
	return "", nil
}

func (f *fakeGitClient) BranchExists(dir, branch string) (bool, error) {
	return f.branches[branch], nil
}

func (f *fakeGitClient) RemoteBranchExists(dir, remote, branch string) (bool, error) {
	return f.remoteBranches[remote+"/"+branch], nil
}

func (f *fakeGitClient) EnsureBranch(dir, branch, baseBranch string) error {
	f.ensureBranch = branch
	f.ensureBase = baseBranch
	return f.ensureBranchErr
}

func (f *fakeGitClient) WorktreeRegistered(projectDir, worktreeDir string) (bool, error) {
	return f.registeredPaths[worktreeDir], nil
}

func (f *fakeGitClient) WorktreeDirty(worktreeDir string) (bool, error) {
	if err := f.dirtyErrors[worktreeDir]; err != nil {
		return false, err
	}
	return f.dirtyPaths[worktreeDir], nil
}

func (f *fakeGitClient) WorktreeAdd(projectDir, worktreeDir, branch string) error {
	return nil
}

func (f *fakeGitClient) WorktreeRemove(projectDir, worktreeDir string) error {
	f.removedPaths = append(f.removedPaths, worktreeDir)
	if err, ok := f.removeErrors[worktreeDir]; ok {
		return err
	}
	return nil
}

func TestSortEntriesDesc(t *testing.T) {
	now := time.Now()
	entries := []WorktreeEntry{
		{Ref: "old", LastCommitAt: now.Add(-3 * 24 * time.Hour)},
		{Ref: "newest", LastCommitAt: now.Add(-1 * time.Hour)},
		{Ref: "middle", LastCommitAt: now.Add(-1 * 24 * time.Hour)},
	}

	sortEntriesDesc(entries)

	require.Equal(t, "newest", entries[0].Ref)
	require.Equal(t, "middle", entries[1].Ref)
	require.Equal(t, "old", entries[2].Ref)
}

func TestWorktreeEntryRelativeAge(t *testing.T) {
	e := WorktreeEntry{
		Ref:          "test",
		LastCommitAt: time.Now().Add(-2 * time.Hour),
	}
	require.Equal(t, "2 hours ago", e.RelativeAge())
}

func TestDefaultProjectConfig(t *testing.T) {
	cfg := Config{
		BaseDir:        "/code/myproject/.wtree",
		TicketPrefixes: []string{"AB-"},
		BranchPrefix:   "ob-",
	}

	require.Equal(t, "/code/myproject/.wtree", cfg.BaseDir)
	require.Equal(t, []string{"AB-"}, cfg.TicketPrefixes)
	require.Equal(t, "ob-", cfg.BranchPrefix)
}

func TestValidateRef(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		invalid bool
	}{
		{name: "ticket", ref: "AB-1234"},
		{name: "arbitrary name", ref: "feature-name"},
		{name: "empty", ref: "", invalid: true},
		{name: "dot", ref: ".", invalid: true},
		{name: "parent traversal", ref: "..", invalid: true},
		{name: "parent path", ref: "../outside", invalid: true},
		{name: "nested path", ref: "feature/name", invalid: true},
		{name: "windows path", ref: `feature\name`, invalid: true},
		{name: "nul byte", ref: "name\x00suffix", invalid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRef(tt.ref)
			if tt.invalid {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestCreateRejectsTraversalRefBeforeCreatingDirectories(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	m := NewManager(projectDir, Config{BaseDir: baseDir}, ManagerDeps{Git: &fakeGitClient{}})

	_, _, err := m.Create("../outside", "branch", "")
	require.ErrorContains(t, err, "invalid ref")
	_, statErr := os.Stat(baseDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestDeleteRejectsTraversalRef(t *testing.T) {
	m := NewManager(t.TempDir(), Config{BaseDir: t.TempDir()}, ManagerDeps{Git: &fakeGitClient{}})

	err := m.Delete("../outside")
	require.ErrorContains(t, err, "invalid ref")
}

func TestDeriveBranchErrorPath(t *testing.T) {
	projectDir := t.TempDir()
	m := NewManager(projectDir, Config{
		BaseDir:        filepath.Join(projectDir, ".wtree"),
		TicketPrefixes: []string{"AB-"},
		BranchPrefix:   "ob-",
	}, ManagerDeps{
		Git: &fakeGitClient{},
	})

	// Ref without a ticket prefix should return an error.
	_, err := m.deriveBranch("no-prefix-123")
	require.Error(t, err)
	require.Contains(t, err.Error(), "[branch] is required")
}

func TestDeriveBranchHappyPath(t *testing.T) {
	projectDir := t.TempDir()
	m := NewManager(projectDir, Config{
		BaseDir:        filepath.Join(projectDir, ".wtree"),
		TicketPrefixes: []string{"AB-"},
		BranchPrefix:   "ob-",
	}, ManagerDeps{
		Git: &fakeGitClient{},
	})

	// Use a ticket ref that is unlikely to match an existing branch.
	branch, err := m.deriveBranch("AB-99999")
	require.NoError(t, err)
	require.Equal(t, "ob-ab-99999", branch)
}

func TestDeriveBranchPropagatesFindBranchError(t *testing.T) {
	projectDir := t.TempDir()
	lookupErr := errors.New("git lookup failed")
	m := NewManager(projectDir, Config{
		TicketPrefixes: []string{"AB-"},
		BranchPrefix:   "ob-",
	}, ManagerDeps{Git: &fakeGitClient{findBranchErr: lookupErr}})

	_, err := m.deriveBranch("AB-1234")
	require.ErrorIs(t, err, lookupErr)
	require.ErrorContains(t, err, `find branch "ob-ab-1234"`)
}

func TestDeriveBranchUsesExactBranchMatch(t *testing.T) {
	projectDir := t.TempDir()
	m := NewManager(projectDir, Config{
		BaseDir:        filepath.Join(projectDir, ".wtree"),
		TicketPrefixes: []string{"AB-"},
		BranchPrefix:   "ob-",
	}, ManagerDeps{
		Git: &fakeGitClient{
			findBranch: map[string]string{
				"ob-ab-1234": "ob-ab-1234",
			},
		},
	})

	branch, err := m.deriveBranch("AB-1234")
	require.NoError(t, err)
	require.Equal(t, "ob-ab-1234", branch)
}

func TestDeriveBranchMultiplePrefixes(t *testing.T) {
	projectDir := t.TempDir()
	m := NewManager(projectDir, Config{
		BaseDir:        filepath.Join(projectDir, ".wtree"),
		TicketPrefixes: []string{"AB-", "BCD-"},
		BranchPrefix:   "ob-",
	}, ManagerDeps{
		Git: &fakeGitClient{},
	})

	branch, err := m.deriveBranch("AB-6620")
	require.NoError(t, err)
	require.Equal(t, "ob-ab-6620", branch)

	branch, err = m.deriveBranch("BCD-124")
	require.NoError(t, err)
	require.Equal(t, "ob-bcd-124", branch)

	_, err = m.deriveBranch("XYZ-1")
	require.ErrorContains(t, err, "[branch] is required")
}

func TestDeriveBranchNoPrefixes(t *testing.T) {
	projectDir := t.TempDir()
	m := NewManager(projectDir, Config{
		BaseDir: filepath.Join(projectDir, ".wtree"),
	}, ManagerDeps{
		Git: &fakeGitClient{},
	})

	_, err := m.deriveBranch("AB-1234")
	require.ErrorContains(t, err, "[branch] is required")
}

func TestCleanReturnsJoinedErrors(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "ref-a"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "ref-b"), 0o755))

	var out bytes.Buffer
	gitClient := &fakeGitClient{
		removeErrors: map[string]error{
			filepath.Join(baseDir, "ref-b"): errors.New("remove failed"),
		},
	}
	m := NewManager(projectDir, Config{
		BaseDir: baseDir,
		PostDelete: func(ref string) error {
			if ref == "ref-a" {
				return errors.New("hook failed")
			}
			return nil
		},
	}, ManagerDeps{
		Git:    gitClient,
		Logger: NewUI(nil, &out, &out),
	})

	err := m.Clean()
	require.Error(t, err)
	require.ErrorContains(t, err, "remove ref-b")
	require.ErrorContains(t, err, "post-delete ref-a")
}

func TestDeleteEntriesReturnsJoinedErrors(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	var out bytes.Buffer
	gitClient := &fakeGitClient{
		removeErrors: map[string]error{
			filepath.Join(baseDir, "ref-b"): errors.New("remove failed"),
		},
	}
	m := NewManager(projectDir, Config{
		BaseDir: baseDir,
		PostDelete: func(ref string) error {
			if ref == "ref-a" {
				return errors.New("hook failed")
			}
			return nil
		},
	}, ManagerDeps{
		Git:    gitClient,
		Logger: NewUI(nil, &out, &out),
	})

	err := m.DeleteEntries([]WorktreeEntry{
		{Ref: "ref-a"},
		{Ref: "ref-b"},
	})
	require.Error(t, err)
	require.ErrorContains(t, err, "post-delete ref-a")
	require.ErrorContains(t, err, "remove ref-b")
}

func TestDeleteRefusesDirtyWorktree(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	worktreeDir := filepath.Join(baseDir, "ref-a")
	require.NoError(t, os.MkdirAll(worktreeDir, 0o755))
	gitClient := &fakeGitClient{dirtyPaths: map[string]bool{worktreeDir: true}}
	m := NewManager(projectDir, Config{BaseDir: baseDir}, ManagerDeps{Git: gitClient})

	err := m.Delete("ref-a")
	require.ErrorContains(t, err, "uncommitted changes: ref-a")
	require.Empty(t, gitClient.removedPaths)
}

func TestCleanRefusesAllRemovalWhenAnyWorktreeIsDirty(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	cleanDir := filepath.Join(baseDir, "clean")
	dirtyDir := filepath.Join(baseDir, "dirty")
	require.NoError(t, os.MkdirAll(cleanDir, 0o755))
	require.NoError(t, os.MkdirAll(dirtyDir, 0o755))
	gitClient := &fakeGitClient{dirtyPaths: map[string]bool{dirtyDir: true}}
	m := NewManager(projectDir, Config{BaseDir: baseDir}, ManagerDeps{Git: gitClient})

	err := m.Clean()
	require.ErrorContains(t, err, "uncommitted changes: dirty")
	require.Empty(t, gitClient.removedPaths)
}

func TestDeleteEntriesRefusesAllRemovalWhenAnyWorktreeIsDirty(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	dirtyDir := filepath.Join(baseDir, "dirty")
	gitClient := &fakeGitClient{dirtyPaths: map[string]bool{dirtyDir: true}}
	m := NewManager(projectDir, Config{BaseDir: baseDir}, ManagerDeps{Git: gitClient})

	err := m.DeleteEntries([]WorktreeEntry{{Ref: "clean"}, {Ref: "dirty"}})
	require.ErrorContains(t, err, "uncommitted changes: dirty")
	require.Empty(t, gitClient.removedPaths)
}

func TestCreatePropagatesBranchExistsError(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	gitClient := &branchExistsErrorGit{err: errors.New("branch lookup failed")}
	m := NewManager(projectDir, Config{
		BaseDir:        baseDir,
		TicketPrefixes: []string{"AB-"},
		BranchPrefix:   "ob-",
	}, ManagerDeps{
		Git:    gitClient,
		Logger: NewUI(nil, &bytes.Buffer{}, &bytes.Buffer{}),
	})

	_, _, err := m.Create("AB-1234", "", "")
	require.Error(t, err)
	require.ErrorContains(t, err, "branch lookup failed")
}

func TestCreateUsesRemoteBranchWhenLocalBranchDoesNotExist(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	gitClient := &fakeGitClient{
		remoteBranches: map[string]bool{
			"origin/feature-abc": true,
		},
	}
	m := NewManager(projectDir, Config{
		BaseDir: baseDir,
	}, ManagerDeps{
		Git:    gitClient,
		Logger: NewUI(nil, &bytes.Buffer{}, &bytes.Buffer{}),
	})

	_, _, err := m.Create("ref-abc", "feature-abc", "")
	require.NoError(t, err)
	require.Equal(t, "feature-abc", gitClient.ensureBranch)
	require.Equal(t, "origin/feature-abc", gitClient.ensureBase)
}

func TestCreateFallsBackToBaseBranchWhenRemoteBranchDoesNotExist(t *testing.T) {
	projectDir := t.TempDir()
	baseDir := filepath.Join(projectDir, ".wtree")
	gitClient := &fakeGitClient{baseBranch: "develop"}
	m := NewManager(projectDir, Config{
		BaseDir: baseDir,
	}, ManagerDeps{
		Git:    gitClient,
		Logger: NewUI(nil, &bytes.Buffer{}, &bytes.Buffer{}),
	})

	_, _, err := m.Create("ref-abc", "feature-abc", "")
	require.NoError(t, err)
	require.Equal(t, "feature-abc", gitClient.ensureBranch)
	require.Equal(t, "develop", gitClient.ensureBase)
}

type branchExistsErrorGit struct {
	fakeGitClient
	err error
}

func (f *branchExistsErrorGit) BranchExists(dir, branch string) (bool, error) {
	return false, f.err
}

func (f *branchExistsErrorGit) BaseBranch(dir string) (string, error) {
	return "main", nil
}

func (f *branchExistsErrorGit) WorktreeRegistered(projectDir, worktreeDir string) (bool, error) {
	return false, nil
}

func (f *branchExistsErrorGit) EnsureBranch(dir, branch, baseBranch string) error {
	return fmt.Errorf("unexpected ensure call")
}

func TestCreateNavigatesByExistingBranch(t *testing.T) {
	for _, branch := range []string{"feature-name", "feature/name"} {
		t.Run(branch, func(t *testing.T) {
			baseDir := t.TempDir()
			target := filepath.Join(baseDir, "ticket")
			require.NoError(t, os.Mkdir(target, 0o755))
			gitClient := &fakeGitClient{currentBranches: map[string]string{target: branch}, registeredPaths: map[string]bool{target: true}}
			var hookRef string
			m := NewManager(t.TempDir(), Config{BaseDir: baseDir, PostNavigation: func(ref, projectName, dir string) error {
				hookRef = ref
				require.Equal(t, target, dir)
				return nil
			}}, ManagerDeps{Git: gitClient})
			dir, existed, err := m.Create(branch, "", "")
			require.NoError(t, err)
			require.True(t, existed)
			require.Equal(t, target, dir)
			require.Equal(t, "ticket", hookRef)
			require.Empty(t, gitClient.ensureBranch)
		})
	}
}

func TestCreateBranchAliasResolution(t *testing.T) {
	tests := []struct {
		name, input, explicitBranch, expectedRef, errorText string
		registered                                          bool
		duplicate                                           bool
	}{
		{name: "name wins", input: "ticket", expectedRef: "ticket", registered: true},
		{name: "ambiguous branch", input: "shared", errorText: `branch "shared" matches multiple worktrees: other, ticket`, registered: true, duplicate: true},
		{name: "unregistered branch ignored", input: "shared", errorText: "[branch] is required"},
		{name: "unregistered name wins", input: "ticket", errorText: "worktree path exists but is not registered"},
		{name: "explicit creation unchanged", input: "shared", explicitBranch: "new-branch", expectedRef: "shared", registered: true},
		{name: "prefix is not a match", input: "sha", errorText: "[branch] is required", registered: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			baseDir := t.TempDir()
			target := filepath.Join(baseDir, "ticket")
			other := filepath.Join(baseDir, "other")
			require.NoError(t, os.Mkdir(target, 0o755))
			require.NoError(t, os.Mkdir(other, 0o755))
			otherBranch := "ticket"
			if tt.duplicate {
				otherBranch = "shared"
			}
			gitClient := &fakeGitClient{currentBranches: map[string]string{target: "shared", other: otherBranch}, registeredPaths: map[string]bool{target: tt.registered, other: true}}
			m := NewManager(t.TempDir(), Config{BaseDir: baseDir}, ManagerDeps{Git: gitClient})
			dir, _, err := m.Create(tt.input, tt.explicitBranch, "")
			if tt.errorText != "" {
				require.ErrorContains(t, err, tt.errorText)
				return
			}
			require.NoError(t, err)
			require.Equal(t, filepath.Join(baseDir, tt.expectedRef), dir)
		})
	}
}

func TestListIncludesOnlyRegisteredWorktrees(t *testing.T) {
	baseDir := t.TempDir()
	registered := filepath.Join(baseDir, "registered")
	unrelated := filepath.Join(baseDir, "unrelated")
	require.NoError(t, os.Mkdir(registered, 0o755))
	require.NoError(t, os.Mkdir(unrelated, 0o755))
	m := NewManager(t.TempDir(), Config{BaseDir: baseDir}, ManagerDeps{Git: &fakeGitClient{
		currentBranches: map[string]string{registered: "feature/registered", unrelated: "main"},
		registeredPaths: map[string]bool{registered: true},
	}})
	entries, err := m.List()
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "registered", entries[0].Ref)
}
