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

func runGit(ctx context.Context, ws string, args ...string) (string, error) {
	if runExpired(ctx) {
		return "", ctx.Err()
	}
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitBin, args...)
	cmd.Dir = ws
	cmd.Env = agentEnv()
	prepareAgentCommand(cmd)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func ensureWorkspaceGitContext(ctx context.Context, ws string) bool {
	if _, err := exec.LookPath("git"); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(ws, ".git")); err != nil {
		if _, err := runGit(ctx, ws, "init", "-b", "main"); err != nil {
			if _, err := runGit(ctx, ws, "init"); err != nil {
				return false
			}
		}
		_, _ = runGit(ctx, ws, "config", "user.name", "Atoe")
		_, _ = runGit(ctx, ws, "config", "user.email", "atoe@users.noreply.github.com")
	}
	if runExpired(ctx) {
		return false
	}
	gi := filepath.Join(ws, ".gitignore")
	if _, err := os.Stat(gi); err != nil {
		_ = os.WriteFile(gi, []byte("node_modules/\ndist/\n.atoe/\n"), 0600)
	}
	return true
}

func autoCommitWorkspaceContext(ctx context.Context, ws, message string) {
	if !ensureWorkspaceGitContext(ctx, ws) {
		return
	}
	status, err := runGit(ctx, ws, "status", "--porcelain")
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
	_, _ = runGit(ctx, ws, "add", "-A")
	_, _ = runGit(ctx, ws, "commit", "-m", msg)
}

func revertLastWorkspaceCommit(ws string) bool {
	ctx := context.Background()
	if _, err := os.Stat(filepath.Join(ws, ".git")); err != nil {
		return false
	}
	count, err := runGit(ctx, ws, "rev-list", "--count", "HEAD")
	if err != nil || count == "" || count == "0" || count == "1" {
		return false
	}
	_, err = runGit(ctx, ws, "reset", "--hard", "HEAD~1")
	return err == nil
}
