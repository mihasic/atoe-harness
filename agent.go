//go:build darwin || windows

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	agentModel  = "deepseek/deepseek-v4.1-flash"
	helperModel = "openrouter/auto"
)

var (
	agentLogger     func(format string, args ...any)
	agentProgress   func(line string)
	webClient       = &http.Client{Timeout: 30 * time.Second}
	systemBrowserMu sync.Once
	systemBrowser   string
)

func logAgent(format string, args ...any) {
	if agentLogger != nil {
		agentLogger(format, args...)
	}
}

func emitProgress(line string) {
	if agentProgress != nil {
		agentProgress(line)
	}
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func projectWorkspace(projectName string) string {
	base := os.TempDir()
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		base = filepath.Join(dir, "Atoe", "workspaces")
	} else if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		base = filepath.Join(dir, "Atoe", "workspaces")
	}
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.TrimSpace(projectName))
	safe = strings.Trim(safe, "-")
	if safe == "" {
		safe = "project"
	}
	dir := filepath.Join(base, safe)
	_ = os.MkdirAll(dir, 0700)
	return dir
}

var agentTools = []object{
		{
			"type": "function",
			"function": object{
				"name":        "run_command",
				"description": "Execute any shell/PowerShell/cmd/node/npm/git command in the workspace. Bundled node and npm are on PATH. Use PowerShell on Windows or sh on macOS/Linux. Can run scripts, install packages, run git, fetch web data, etc.",
				"parameters": object{
					"type": "object",
					"properties": object{
						"command": object{"type": "string", "description": "The command or script to execute"},
						"cwd":     object{"type": "string", "description": "Optional working directory (defaults to project workspace)"},
					},
					"required": []string{"command"},
				},
			},
		},
		{
			"type": "function",
			"function": object{
				"name":        "read_file",
				"description": "Read the contents of a file.",
				"parameters": object{
					"type": "object",
					"properties": object{
						"path": object{"type": "string", "description": "Path to file (relative to workspace or absolute)"},
					},
					"required": []string{"path"},
				},
			},
		},
		{
			"type": "function",
			"function": object{
				"name":        "write_file",
				"description": "Create or overwrite a file with the given content.",
				"parameters": object{
					"type": "object",
					"properties": object{
						"path":    object{"type": "string", "description": "Path to file (relative to workspace or absolute)"},
						"content": object{"type": "string", "description": "Full file content"},
					},
					"required": []string{"path", "content"},
				},
			},
		},
		{
			"type": "function",
			"function": object{
				"name":        "edit_file",
				"description": "Make one or more targeted search-and-replace edits in an existing file. Pass either target+replacement for a single edit, OR an edits array of {target, replacement} pairs to batch all edits to the same file in ONE call (much faster).",
				"parameters": object{
					"type": "object",
					"properties": object{
						"path":        object{"type": "string", "description": "Path to file (relative to workspace or absolute)"},
						"target":      object{"type": "string", "description": "Exact text to find (for single edit)"},
						"replacement": object{"type": "string", "description": "Replacement text (for single edit)"},
						"edits": object{
							"type":        "array",
							"description": "Batch of {target, replacement} edits to apply to this file in one call",
							"items": object{
								"type": "object",
								"properties": object{
									"target":      object{"type": "string"},
									"replacement": object{"type": "string"},
								},
								"required": []string{"target", "replacement"},
							},
						},
					},
					"required": []string{"path"},
				},
			},
		},
		{
			"type": "function",
			"function": object{
				"name":        "list_dir",
				"description": "List files and subdirectories in a directory.",
				"parameters": object{
					"type": "object",
					"properties": object{
						"path": object{"type": "string", "description": "Directory path (defaults to workspace root)"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": object{
				"name":        "clone_github_repo",
				"description": "Clone or download a public GitHub repository (e.g. 'mihasic/poepsik-stars') into the workspace. Uses git clone if git is installed, otherwise downloads and extracts the GitHub zipball automatically without needing admin rights.",
				"parameters": object{
					"type": "object",
					"properties": object{
						"repo":   object{"type": "string", "description": "GitHub repository in 'owner/name' format or full URL"},
						"target": object{"type": "string", "description": "Optional subdirectory name inside workspace (defaults to workspace root)"},
					},
					"required": []string{"repo"},
				},
			},
		},
		{
			"type": "function",
			"function": object{
				"name":        "web_fetch",
				"description": "Fetch content from a web URL (HTTP GET) and return the response text.",
				"parameters": object{
					"type": "object",
					"properties": object{
						"url": object{"type": "string", "description": "HTTP/HTTPS URL to fetch"},
					},
					"required": []string{"url"},
				},
			},
		},
		{
			"type": "function",
			"function": object{
				"name":        "search_files",
				"description": "Search for a text pattern (case-insensitive) across all source files in the workspace (skips node_modules, dist, .git). Returns matching file:line:text entries.",
				"parameters": object{
					"type": "object",
					"properties": object{
						"query": object{"type": "string", "description": "Text or substring to search for"},
					},
					"required": []string{"query"},
				},
			},
		},
		{
			"type": "function",
			"function": object{
				"name":        "translate_text",
				"description": "Translate text accurately and naturally between languages (especially Dutch, Ukrainian, Russian, English). ALWAYS use this tool whenever you need to understand a non-English request, localize game UI text, or write a natural reply in Dutch, Ukrainian, or Russian.",
				"parameters": object{
					"type": "object",
					"properties": object{
						"text":            object{"type": "string", "description": "The text to translate"},
						"target_language": object{"type": "string", "description": "Target language (e.g. 'Dutch', 'Ukrainian', 'Russian', 'English')"},
					},
					"required": []string{"text", "target_language"},
				},
			},
		},
}

func resolvePath(workspace, p string) string {
	if p == "" {
		return workspace
	}
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(workspace, p)
}

func agentEnv() []string {
	env := os.Environ()
	var extraPaths []string
	if rt, err := ensureBundledRuntime(); err == nil && rt != "" {
		extraPaths = append(extraPaths, rt)
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		gitCmd := filepath.Join(cacheDir, "Atoe", "git", "cmd")
		if _, err := os.Stat(gitCmd); err == nil {
			extraPaths = append(extraPaths, gitCmd)
		}
	}
	env = append(env, "PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1")
	if browser := cachedSystemBrowser(); browser != "" {
		env = append(env, "ATOE_BROWSER_PATH="+browser)
	}
	if len(extraPaths) == 0 {
		return env
	}
	prefix := strings.Join(extraPaths, string(os.PathListSeparator))
	for i, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			idx := strings.IndexByte(kv, '=')
			env[i] = kv[:idx+1] + prefix + string(os.PathListSeparator) + kv[idx+1:]
			return env
		}
	}
	return append(env, "PATH="+prefix)
}

func cachedSystemBrowser() string {
	systemBrowserMu.Do(func() {
		systemBrowser = findSystemBrowser()
	})
	return systemBrowser
}

func findSystemBrowser() string {
	var candidates []string
	if runtime.GOOS == "darwin" {
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	} else if runtime.GOOS == "windows" {
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			)
		}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, bin := range []string{"google-chrome", "chromium", "msedge", "chrome"} {
		if p, err := exec.LookPath(bin); err == nil {
			return p
		}
	}
	return ""
}

func execShellCommand(workspace, command, cwd string) string {
	return execShellCommandContext(context.Background(), workspace, command, cwd)
}

func execShellCommandContext(ctx context.Context, workspace, command, cwd string) string {
	dir := resolvePath(workspace, cwd)
	_ = os.MkdirAll(dir, 0700)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		shell := "powershell.exe"
		if p, err := exec.LookPath("pwsh.exe"); err == nil {
			shell = p
		}
		cmd = exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", command)
	} else {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", command)
	}
	cmd.Dir = dir
	cmd.Env = agentEnv()
	prepareAgentCommand(cmd)
	out, err := cmd.CombinedOutput()
	res := string(out)
	if len(res) > 16000 {
		res = res[:8000] + "\n... [truncated] ...\n" + res[len(res)-8000:]
	}
	if err != nil {
		return fmt.Sprintf("exit error: %v\n%s", err, res)
	}
	if strings.TrimSpace(res) == "" {
		return "(command succeeded with no output)"
	}
	return res
}

func cloneGitHubRepo(workspace, repo, target string) string {
	return cloneGitHubRepoContext(context.Background(), workspace, repo, target)
}

func cloneGitHubRepoContext(ctx context.Context, workspace, repo, target string) string {
	repo = strings.TrimSpace(repo)
	repo = strings.TrimPrefix(repo, "https://github.com/")
	repo = strings.TrimPrefix(repo, "http://github.com/")
	repo = strings.TrimSuffix(repo, ".git")
	repo = strings.Trim(repo, "/")
	if !strings.Contains(repo, "/") {
		return "error: repo must be in owner/name format (e.g. mihasic/poepsik-stars)"
	}
	dest := resolvePath(workspace, target)
	_ = os.MkdirAll(dest, 0700)

	// Try git clone if git is installed and dest is empty
	if gitPath, err := exec.LookPath("git"); err == nil {
		entries, _ := os.ReadDir(dest)
		if len(entries) == 0 {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, gitPath, "clone", "https://github.com/"+repo+".git", ".")
			cmd.Dir = dest
			cmd.Env = agentEnv()
			prepareAgentCommand(cmd)
			if out, err := cmd.CombinedOutput(); err == nil {
				return fmt.Sprintf("Cloned %s into %s via git.\n%s", repo, dest, string(out))
			}
		}
	}

	// Fallback: download GitHub zipball directly (no git or admin rights needed)
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+repo+"/zipball", nil)
	if err != nil {
		return "error: " + err.Error()
	}
	req.Header.Set("User-Agent", "Atoe/"+appVersion())
	res, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return "error downloading repo: " + err.Error()
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Sprintf("error: GitHub returned %s for %s", res.Status, repo)
	}
	zipData, err := io.ReadAll(io.LimitReader(res.Body, 150<<20))
	if err != nil {
		return "error reading archive: " + err.Error()
	}
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return "error opening zip: " + err.Error()
	}
	var prefix string
	if len(zr.File) > 0 {
		if i := strings.IndexByte(zr.File[0].Name, '/'); i > 0 {
			prefix = zr.File[0].Name[:i+1]
		}
	}
	if err := extractZipContext(ctx, zipData, dest, prefix); err != nil {
		return "error extracting archive: " + err.Error()
	}
	return fmt.Sprintf("Downloaded and extracted %s into %s (%d entries).", repo, dest, len(zr.File))
}

func executeTool(workspace, name, rawArgs string) string {
	return executeToolContext(context.Background(), workspace, name, rawArgs)
}

func executeToolContext(ctx context.Context, workspace, name, rawArgs string) string {
	if runExpired(ctx) {
		return "error: task stopped"
	}
	var raw map[string]any
	if strings.TrimSpace(rawArgs) != "" {
		if err := json.Unmarshal([]byte(rawArgs), &raw); err != nil {
			return "error: invalid tool JSON arguments (" + err.Error() + "). Use smaller targeted edit_file calls instead of rewriting huge files."
		}
	}
	args := map[string]string{}
	for k, v := range raw {
		if s, ok := v.(string); ok {
			args[k] = s
		}
	}

	switch name {
	case "run_command":
		return execShellCommandContext(ctx, workspace, args["command"], args["cwd"])
	case "read_file":
		p := resolvePath(workspace, args["path"])
		b, err := os.ReadFile(p)
		if err != nil {
			return "error: " + err.Error()
		}
		if len(b) > 24000 {
			return string(b[:24000]) + "\n... [truncated]"
		}
		return string(b)
	case "write_file":
		p := resolvePath(workspace, args["path"])
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return "error: " + err.Error()
		}
		if err := os.WriteFile(p, []byte(args["content"]), 0600); err != nil {
			return "error: " + err.Error()
		}
		return "Wrote " + p
	case "edit_file":
		p := resolvePath(workspace, args["path"])
		b, err := os.ReadFile(p)
		if err != nil {
			return "error: " + err.Error()
		}
		src := string(b)
		type editPair struct {
			Target      string
			Replacement string
		}
		var pairs []editPair
		if list, ok := raw["edits"].([]any); ok && len(list) > 0 {
			for _, item := range list {
				if m, ok := item.(map[string]any); ok {
					t, _ := m["target"].(string)
					r, _ := m["replacement"].(string)
					if t != "" {
						pairs = append(pairs, editPair{Target: t, Replacement: r})
					}
				}
			}
		} else if args["target"] != "" {
			pairs = append(pairs, editPair{Target: args["target"], Replacement: args["replacement"]})
		}
		if len(pairs) == 0 {
			return "error: provide target+replacement or non-empty edits array"
		}
		applied := 0
		var missed []string
		for _, ep := range pairs {
			if !strings.Contains(src, ep.Target) {
				missed = append(missed, ep.Target)
				continue
			}
			src = strings.Replace(src, ep.Target, ep.Replacement, 1)
			applied++
		}
		if applied == 0 {
			return "error: target text not found in " + p
		}
		if err := os.WriteFile(p, []byte(src), 0600); err != nil {
			return "error: " + err.Error()
		}
		if len(missed) > 0 {
			return fmt.Sprintf("Edited %s (%d applied, %d not found)", p, applied, len(missed))
		}
		return fmt.Sprintf("Edited %s (%d edits applied)", p, applied)
	case "list_dir":
		p := resolvePath(workspace, args["path"])
		entries, err := os.ReadDir(p)
		if err != nil {
			return "error: " + err.Error()
		}
		var lines []string
		for _, e := range entries {
			suffix := ""
			if e.IsDir() {
				suffix = "/"
			}
			lines = append(lines, e.Name()+suffix)
		}
		return strings.Join(lines, "\n")
	case "clone_github_repo":
		return cloneGitHubRepoContext(ctx, workspace, args["repo"], args["target"])
	case "web_fetch":
		req, err := http.NewRequestWithContext(ctx, "GET", args["url"], nil)
		if err != nil {
			return "error: " + err.Error()
		}
		req.Header.Set("User-Agent", "Atoe/"+appVersion())
		res, err := webClient.Do(req)
		if err != nil {
			return "error: " + err.Error()
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(res.Body, 24000))
		return fmt.Sprintf("HTTP %s\n%s", res.Status, string(b))
	case "search_files":
		q := strings.ToLower(strings.TrimSpace(args["query"]))
		if q == "" {
			return "error: empty query"
		}
		var matches []string
		_ = filepath.WalkDir(workspace, func(p string, d os.DirEntry, err error) error {
			if ctx.Err() != nil {
				return filepath.SkipAll
			}
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if isSkippedWorkspaceDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() || info.Size() > 256<<10 {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(workspace, p)
			for i, line := range strings.Split(string(b), "\n") {
				if strings.Contains(strings.ToLower(line), q) {
					if len(line) > 160 {
						line = line[:160] + "…"
					}
					matches = append(matches, fmt.Sprintf("%s:%d: %s", rel, i+1, strings.TrimSpace(line)))
					if len(matches) >= 60 {
						return filepath.SkipAll
					}
				}
			}
			return nil
		})
		if len(matches) == 0 {
			return "No matches found for: " + args["query"]
		}
		return strings.Join(matches, "\n")
	case "translate_text":
		targetLang := strings.TrimSpace(args["target_language"])
		if targetLang == "" {
			targetLang = "English"
		}
		translated, err := helperTranslateContext(ctx, args["text"], "Translate the following text accurately and naturally into "+targetLang+". Preserve Markdown formatting and code identifiers. Return ONLY the translation.")
		if err != nil {
			return "error: " + err.Error()
		}
		return translated
	default:
		return "unknown tool: " + name
	}
}

func compactHistory(history []object) []object {
	if len(history) <= 24 {
		return history
	}
	cut := len(history) - 12
	for cut > 1 && history[cut]["role"] == "tool" {
		cut--
	}
	if cut <= 1 {
		return history
	}
	var notes []string
	for _, m := range history[1:cut] {
		role, _ := m["role"].(string)
		content, _ := m["content"].(string)
		content = strings.TrimSpace(content)
		if content == "" || role == "tool" {
			continue
		}
		if len(content) > 140 {
			content = content[:140] + "…"
		}
		notes = append(notes, role+": "+content)
	}
	summary := "Earlier conversation summary (auto-compacted):\n" + strings.Join(notes, "\n")
	out := make([]object, 0, 2+len(history)-cut)
	out = append(out, history[0])
	out = append(out, object{"role": "system", "content": summary})
	out = append(out, history[cut:]...)
	return out
}

func helperTranslate(text, instruction string) (string, error) {
	return helperTranslateContext(context.Background(), text, instruction)
}

func helperTranslateContext(ctx context.Context, text, instruction string) (string, error) {
	return chatComplete(ctx, helperModel, 1000, []object{
		{"role": "system", "content": instruction},
		{"role": "user", "content": text},
	}, nil)
}

func runTranslatedAgentTurn(ctx context.Context, workspace string, baseHistory []object, userText string) (string, []object, error) {
	enPrompt, err := helperTranslateContext(ctx, userText, "Translate this game-development request into clear English. Return ONLY the English translation.")
	if err != nil || enPrompt == "" {
		return "", baseHistory, errors.New("translate failed")
	}
	trHistory := append(append([]object{}, baseHistory...), object{"role": "user", "content": enPrompt})
	reply, newHistory, err := runAgentLoopBudget(ctx, workspace, trHistory, defaultMaxRequestSteps)
	if err != nil {
		return "", baseHistory, err
	}
	if strings.TrimSpace(reply) == "" {
		reply = "Done! Press Play to try your game."
	}
	if localized, lErr := helperTranslateContext(ctx, reply, "Translate this short friendly game-builder reply into the same language as this user message: "+userText+"\nKeep Markdown formatting. Return ONLY the translated reply."); lErr == nil && localized != "" {
		reply = localized
	}
	return reply, newHistory, nil
}

func runAgentTurn(workspace, projectName string, history []object, userText string) (string, []object, error) {
	ctx, endRun := beginActiveRun()
	defer endRun()
	return runAgentTurnContext(ctx, workspace, projectName, history, userText)
}

func runAgentTurnContext(ctx context.Context, workspace, projectName string, history []object, userText string) (string, []object, error) {
	reply, next, err := agentTurn(ctx, workspace, projectName, history, userText)
	if runExpired(ctx) {
		return stoppedReply(ctx), history, nil
	}
	return reply, next, err
}

func agentTurn(ctx context.Context, workspace, projectName string, history []object, userText string) (string, []object, error) {
	if len(history) == 0 {
		sess := loadSession(workspace)
		sysPrompt := fmt.Sprintf(
			"You are Atoe, a friendly, creative game-making assistant and autonomous coding agent running on %s/%s.\n"+
				"Active game: %s\nWorkspace directory: %s\n\n"+
				"You have full access to tools: run_command (PowerShell/shell with bundled Node.js & npm on PATH), read_file, write_file, edit_file, list_dir, search_files, clone_github_repo, web_fetch, and translate_text.\n"+
				"- Prefer batching multiple edits to the same file into ONE `edit_file` call using the `edits` array instead of many sequential calls or rewriting huge files. Use `search_files` to find all occurrences across the workspace.\n"+
				"- Build fun, polished, multi-file web/3D games (Three.js, Canvas, WebAudio, TypeScript/Vite, npm packages, levels, menus, particles, physics).\n"+
				"- Every game MUST be playable without a mouse: pair arrow keys with WASD, support touch and touchpad input, provide large on-screen controls, and include start/retry/menus in keyboard & touch coverage.\n"+
				"- When asked to clone, fork, or download a GitHub repo (e.g. mihasic/poepsik-stars), use clone_github_repo right away, install dependencies, and continue building.\n"+
				"- This workspace is a single standalone project and its own separate Git repository (one project = one repository). Keep all source files for this project at the workspace root; do not nest unrelated projects or extra git repositories inside it.\n"+
				"- Atoe automatically commits after every applied change. You can use `git log --oneline -n 10`, `git diff`, or `git revert` / `git checkout` via `run_command` whenever the user asks to undo, revert, or inspect previous changes.\n"+
				"- When published to GitHub Pages, this entire project repository (full source code plus its `.github/workflows/pages.yml` deployment pipeline) is pushed to its own kebab-case GitHub repository.\n"+
				"- If a project uses a build step (e.g. Vite), run `npm run build` so `dist/index.html` is ready for the Play button.\n"+
				"- When needed to verify gameplay, controls, or bug fixes, you can run headless Playwright browser tests using `playwright-core` with the system browser (`process.env.ATOE_BROWSER_PATH`, `channel: 'chrome'`, or `channel: 'msedge'`; `PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1` is pre-set).\n"+
				"- For Dutch, Ukrainian, Russian, or any non-English translation or game UI text, ALWAYS call the `translate_text` tool instead of guessing translations yourself.\n"+
				"- Speak warmly and simply like a helpful creative partner for a kid. Avoid technical jargon unless asked. Always reply in the EXACT same language the user used (Dutch, Russian, Ukrainian, or English).\n"+
				"- After performing any action, always end with a short, clear 1-2 sentence summary of what you did.\n\n"+
				"Game & architecture guidance:\n%s",
			runtime.GOOS, runtime.GOARCH, projectName, workspace, instructions,
		)
		if sess.Memory != "" {
			sysPrompt += "\n\nRemembered project notes:\n" + sess.Memory
		}
		if sess.Summary != "" {
			sysPrompt += "\n\nCompacted summary of earlier chat:\n" + sess.Summary
		}
		history = append(history, object{"role": "system", "content": sysPrompt})
		// The current request is already checkpointed and will be added below.
		if n := len(sess.Messages); n > 0 && sess.Messages[n-1].Interrupted {
			sess.Messages = sess.Messages[:n-1]
		}
		// Seed with the last 4 visible messages for smooth resumed continuity
		if len(sess.Messages) > 0 {
			start := max(0, len(sess.Messages)-4)
			for _, m := range sess.Messages[start:] {
				role := "assistant"
				if m.Role == "user" {
					role = "user"
				}
				history = append(history, object{"role": role, "content": m.Markdown})
			}
		}
	}
	history = compactHistory(history)

	// Upfront language routing via typesafe/jev-latest: translate Dutch/Ukrainian/Other
	// before calling deepseek-v4.1-flash so we avoid a wasted failed/empty round-trip.
	needsTranslation := false
	if lang, cErr := classifyChoiceContext(ctx, userText, "What language is this message written in?", []string{"English", "Russian", "Dutch", "Ukrainian", "Other"}); cErr == nil {
		if lang == "Dutch" || lang == "Ukrainian" || lang == "Other" {
			needsTranslation = true
		}
	}

	if runExpired(ctx) {
		return "", history, ctx.Err()
	}
	if needsTranslation {
		return runTranslatedAgentTurn(ctx, workspace, history, userText)
	}

	if shouldPlanRequest(ctx, userText) {
		reply, newHistory, err := runStagedRequest(ctx, workspace, history, userText)
		if runExpired(ctx) {
			return "", history, ctx.Err()
		}
		if err == nil && strings.TrimSpace(reply) != "" {
			return reply, newHistory, nil
		}
		if err != nil {
			logAgent("staged request error (falling back): %v", err)
		}
	}

	emitStage(StageEvent{
		Stage: stageWorking,
		Label: "Building your change...",
	})
	rawHistory := append(append([]object{}, history...), object{"role": "user", "content": userText})
	reply, newHistory, err := runAgentLoopBudget(ctx, workspace, rawHistory, defaultMaxRequestSteps)
	if runExpired(ctx) {
		return "", history, ctx.Err()
	}
	if err == nil && strings.TrimSpace(reply) != "" {
		emitStage(StageEvent{Stage: stageDone, Label: "Ready to play!"})
		return reply, newHistory, nil
	}

	// Fallback when primary model returns empty or fails on non-English input.
	trReply, trHistory, trErr := runTranslatedAgentTurn(ctx, workspace, history, userText)
	if trErr == nil {
		return trReply, trHistory, nil
	}
	if err != nil {
		return "", history, err
	}
	return "I'm ready! Tell me what you'd like to build or change in your game.", newHistory, nil
}

func runAgentLoopBudget(ctx context.Context, workspace string, history []object, maxSteps int) (string, []object, error) {
	reply, newHistory, _, _, err := runAgentLoopDetailed(ctx, workspace, history, maxSteps, true)
	return reply, newHistory, err
}

func runAgentLoopDetailed(ctx context.Context, workspace string, history []object, maxSteps int, enableVerify bool) (string, []object, int, []string, error) {
	var toolLog []string
	verifiedOnce := false
	stepsUsed := 0
	softStepAt := defaultSoftStepLimit
	softTimeAt := time.Now().Round(0).Add(defaultSoftTimeLimit)
	for step := 0; step < maxSteps; step++ {
		if runExpired(ctx) {
			break
		}
		if enableVerify && (step >= softStepAt || time.Now().After(softTimeAt)) {
			if askContinueOrStop(ctx, nil, step, maxSteps) {
				maxSteps += defaultContinueSteps
				softStepAt = step + defaultContinueSteps
				softTimeAt = time.Now().Round(0).Add(defaultContinueTime)
				emitStage(StageEvent{
					Stage: stageWorking,
					Label: "Keeping going on your game...",
				})
			} else {
				break
			}
		}
		stepsUsed = step + 1
		logAgent("step %d: calling %s (history=%d)", step, agentModel, len(history))
		var out struct {
			Choices []struct {
				Message struct {
					Content   string     `json:"content"`
					ToolCalls []toolCall `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
		}
		err := post(ctx, "chat/completions", object{
			"model":      agentModel,
			"max_tokens": 16384,
			"messages":   history,
			"tools":      agentTools,
		}, &out)
		if err != nil {
			return "", history, stepsUsed, toolLog, err
		}
		if len(out.Choices) == 0 {
			return "", history, stepsUsed, toolLog, errors.New("empty model response")
		}
		msg := out.Choices[0].Message
		if len(msg.ToolCalls) == 0 {
			content := strings.TrimSpace(msg.Content)
			if content == "" && len(toolLog) == 0 {
				return "", history, stepsUsed, toolLog, nil
			}
			// Jev-guided workflow check: after a coding/editing pass, ask typesafe/jev-latest
			// whether the task looks complete or needs one quick verification/fix pass.
			if enableVerify && !verifiedOnce && len(toolLog) > 0 && step < maxSteps-6 {
				verifiedOnce = true
				emitStage(StageEvent{
					Stage: stageVerifying,
					Label: "Checking that everything works...",
				})
				checkCtx := "Tools run: " + strings.Join(toolLog, ", ") + "\nAgent reply: " + content
				if verdict, cErr := classifyChoiceContext(ctx, checkCtx, "Does this coding/editing task look complete, or does it need one more verification pass (e.g. missed files, untranslated UI strings, or missing build)?", []string{"complete", "needs_followup"}); cErr == nil && verdict == "needs_followup" {
					emitStage(StageEvent{
						Stage: stageRefining,
						Label: "Polishing a few details...",
					})
					history = append(history,
						object{"role": "assistant", "content": content},
						object{"role": "user", "content": "Quick verification pass: use search_files to check if any files or UI strings were missed, fix them with edit_file, and run npm run build if applicable."},
					)
					continue
				}
			}
			history = append(history, object{"role": "assistant", "content": content})
			reply := content
			if len(toolLog) > 0 && enableVerify {
				devTag := fmt.Sprintf("[[actions:%d|%s]]", len(toolLog), strings.Join(toolLog, ", "))
				if reply != "" {
					reply = reply + "\n\n" + devTag
				} else {
					reply = "Done! Press **Play** to try your game.\n\n" + devTag
				}
			}
			return reply, history, stepsUsed, toolLog, nil
		}

		history = append(history, object{
			"role":       "assistant",
			"content":    msg.Content,
			"tool_calls": msg.ToolCalls,
		})
		for _, tc := range msg.ToolCalls {
			if runExpired(ctx) {
				break
			}
			toolLog = append(toolLog, tc.Function.Name)
			logAgent("  tool: %s args=%d bytes", tc.Function.Name, len(tc.Function.Arguments))
			emitProgress(formatToolProgress(tc.Function.Name, tc.Function.Arguments))
			result := executeToolContext(ctx, workspace, tc.Function.Name, tc.Function.Arguments)
			logAgent("  -> result: %d bytes", len(result))
			history = append(history, object{
				"role":         "tool",
				"tool_call_id": tc.ID,
				"content":      result,
			})
		}
	}
	// Step cap, deadline, or user stop reached: return a clean summary.
	reply := "Done! Press **Play** to try your game."
	if runExpired(ctx) {
		return stoppedReply(ctx), history, stepsUsed, toolLog, nil
	} else {
		summaryHistory := append(append([]object{}, history...), object{
			"role":    "user",
			"content": "Summarize concisely in 1-2 friendly sentences (in the same language as my original request) what you just completed.",
		})
		if summary, err := chatComplete(ctx, agentModel, 600, summaryHistory, nil); err == nil && summary != "" {
			reply = summary
		}
	}
	if len(toolLog) > 0 && enableVerify {
		reply += fmt.Sprintf("\n\n[[actions:%d|%s]]", len(toolLog), strings.Join(toolLog, ", "))
	}
	return reply, history, stepsUsed, toolLog, nil
}

func formatToolProgress(name, rawArgs string) string {
	var args map[string]any
	_ = json.Unmarshal([]byte(rawArgs), &args)
	str := func(k string) string {
		if s, ok := args[k].(string); ok {
			return s
		}
		return ""
	}
	switch name {
	case "read_file":
		return "Reading " + str("path")
	case "edit_file":
		return "Editing " + str("path")
	case "write_file":
		return "Writing " + str("path")
	case "search_files":
		return "Searching for \"" + str("query") + "\""
	case "list_dir":
		return "Listing files"
	case "translate_text":
		return "Translating to " + str("target_language")
	case "run_command":
		cmd := str("command")
		if len(cmd) > 48 {
			cmd = cmd[:48] + "…"
		}
		return "Running: " + cmd
	case "clone_github_repo":
		return "Cloning " + str("repo")
	default:
		return "Running " + name
	}
}
