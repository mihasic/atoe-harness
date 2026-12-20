//go:build darwin || windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func runGit(ws string, args ...string) (string, error) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitBin, args...)
	cmd.Dir = ws
	cmd.Env = agentEnv()
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func ensureWorkspaceGit(ws string) bool {
	if _, err := exec.LookPath("git"); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(ws, ".git")); err != nil {
		if _, err := runGit(ws, "init", "-b", "main"); err != nil {
			if _, err := runGit(ws, "init"); err != nil {
				return false
			}
		}
		_, _ = runGit(ws, "config", "user.name", "Atoe")
		_, _ = runGit(ws, "config", "user.email", "atoe@users.noreply.github.com")
	}
	gi := filepath.Join(ws, ".gitignore")
	if _, err := os.Stat(gi); err != nil {
		_ = os.WriteFile(gi, []byte("node_modules/\ndist/\n.atoe/\n"), 0600)
	}
	return true
}

func autoCommitWorkspace(ws, message string) {
	if !ensureWorkspaceGit(ws) {
		return
	}
	status, err := runGit(ws, "status", "--porcelain")
	if err != nil || strings.TrimSpace(status) == "" {
		return
	}
	msg := strings.TrimSpace(strings.ReplaceAll(message, "\n", " "))
	if msg == "" {
		msg = "Update game"
	}
	if len(msg) > 72 {
		msg = msg[:72]
	}
	_, _ = runGit(ws, "add", "-A")
	_, _ = runGit(ws, "commit", "-m", msg)
}

func revertLastWorkspaceCommit(ws string) bool {
	if _, err := os.Stat(filepath.Join(ws, ".git")); err != nil {
		return false
	}
	count, err := runGit(ws, "rev-list", "--count", "HEAD")
	if err != nil || count == "" || count == "0" || count == "1" {
		return false
	}
	_, err = runGit(ws, "reset", "--hard", "HEAD~1")
	return err == nil
}
