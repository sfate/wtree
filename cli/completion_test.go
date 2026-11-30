package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sfate/wtree/config"
	"github.com/stretchr/testify/require"
)

func completionRepository(t *testing.T) string {
	t.Helper()
	repo, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	run := func(args ...string) {
		command := exec.Command("git", args...)
		command.Dir = repo
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	run("init", "-b", "main")
	run("-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-m", "initial")
	t.Chdir(repo)
	return repo
}

func TestCompletionDoesNotCreateConfig(t *testing.T) {
	completionRepository(t)
	oldPath := config.ConfigPath
	path := filepath.Join(t.TempDir(), "missing", "config.yml")
	config.ConfigPath = func() string { return path }
	t.Cleanup(func() { config.ConfigPath = oldPath })
	cmd, out := newTestCommand()
	cmd.SetArgs([]string{"--complete"})
	require.NoError(t, cmd.Execute())
	require.Empty(t, out.String())
	_, err := os.Stat(path)
	require.True(t, os.IsNotExist(err))
}

func TestShellCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			shellPath, err := exec.LookPath(shell)
			if err != nil {
				t.Skip(err)
			}
			cmd, out := newTestCommand()
			cmd.SetArgs([]string{"--shell-init", shell})
			require.NoError(t, cmd.Execute())
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "wtree"), []byte("#!/bin/sh\n[ \"$1\" = --complete ] || exit 90\nprintf '%s\\n' 'ticket name' 'feat/topic' 'other'\n"), 0755))
			script := out.String()
			if shell == "bash" {
				script += "\ncomplete -p wtree\nCOMP_WORDS=(wtree 'feat/'); COMP_CWORD=1; _wtree_complete; printf 'MATCH:%s\\n' \"${COMPREPLY[@]}\"\nCOMP_WORDS=(wtree 'ticket '); _wtree_complete; printf 'SPACE:%s\\n' \"${COMPREPLY[@]}\"\nCOMP_WORDS=(wtree name ''); COMP_CWORD=2; _wtree_complete; [ ${#COMPREPLY[@]} -eq 0 ] || exit 91\n"
			} else {
				script = "autoload -Uz compinit; compinit -D -i\n" + script
				script += "\nprintf 'REGISTER:%s\\n' \"${_comps[wtree]}\"\ncompadd() { printf 'MATCH:%s\\n' \"$@\"; }\nwords=(wtree 'feat/'); CURRENT=2; _wtree_complete\ncompadd() { exit 91; }\nwords=(wtree name ''); CURRENT=3; _wtree_complete\n"
			}
			script += "\nwtree --complete\n"
			process := exec.Command(shellPath, "-c", script)
			process.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "ZDOTDIR="+dir)
			got, err := process.CombinedOutput()
			require.NoError(t, err, string(got))
			require.Contains(t, string(got), "MATCH:feat/topic")
			require.Contains(t, string(got), "ticket name")
			if shell == "bash" {
				require.Contains(t, string(got), "complete -F _wtree_complete wtree")
			} else {
				require.Contains(t, string(got), "REGISTER:_wtree_complete")
			}
		})
	}
}

func TestCompletionListsSortedUniqueNamesAndBranches(t *testing.T) {
	repo := completionRepository(t)
	base := filepath.Join(t.TempDir(), "custom worktrees")
	for _, pair := range [][2]string{{"ticket name", "feat/topic"}, {"same", "same"}} {
		command := exec.Command("git", "worktree", "add", "-b", pair[1], filepath.Join(base, pair[0]))
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	oldPath := config.ConfigPath
	path := filepath.Join(t.TempDir(), "config.yml")
	config.ConfigPath = func() string { return path }
	t.Cleanup(func() { config.ConfigPath = oldPath })
	cfg := config.Config{Projects: []config.ProjectConfig{{Path: repo, BaseDir: base}}}
	require.NoError(t, cfg.Save())
	cmd, out := newTestCommand()
	cmd.SetArgs([]string{"--complete"})
	require.NoError(t, cmd.Execute())
	require.Equal(t, "feat/topic\nsame\nticket name\n", out.String())
}
