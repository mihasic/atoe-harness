//go:build darwin || windows

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEvalPoepsikRussian(t *testing.T) {
	key := strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY"))
	if key == "" {
		key = loadCredential("OpenRouter")
	}
	if key == "" {
		t.Skip("Skipping live eval: set OPENROUTER_API_KEY or save OpenRouter key in keychain to run")
	}
	apiKey = key
	agentLogger = t.Logf
	defer func() { agentLogger = nil }()

	ws := t.TempDir()
	out := cloneGitHubRepo(ws, "mihasic/poepsik-stars", "")
	if strings.HasPrefix(out, "error:") {
		t.Fatalf("clone failed: %s", out)
	}
	t.Logf("Clone output: %s", out)

	prompt := "переведи весь интерфейс на русский язык"
	reply, history, err := runAgentTurn(ws, "poepsik-stars", nil, prompt)
	if err != nil {
		t.Fatalf("runAgentTurn failed: %v", err)
	}
	t.Logf("Agent reply:\n%s", reply)
	t.Logf("History length: %d messages", len(history))

	// Enforce rebuild just like Play button does
	ensureFreshBuild(ws)

	// Check 1: Built dist/index.html must exist
	distHTMLBytes, err := os.ReadFile(filepath.Join(ws, "dist", "index.html"))
	if err != nil {
		t.Fatalf("dist/index.html missing after build: %v", err)
	}
	distHTML := string(distHTMLBytes)

	// Check 2: Source index.html must contain Russian Cyrillic text
	srcHTMLBytes, err := os.ReadFile(filepath.Join(ws, "index.html"))
	if err != nil {
		t.Fatalf("index.html missing: %v", err)
	}
	srcHTML := string(srcHTMLBytes)
	cyrillic := regexp.MustCompile(`[А-Яа-яЁё]{3,}`)
	if !cyrillic.MatchString(srcHTML) {
		t.Errorf("index.html does NOT contain Russian Cyrillic UI text!")
	}
	if !cyrillic.MatchString(distHTML) {
		t.Errorf("dist/index.html does NOT contain Russian Cyrillic UI text!")
	}

	// Check 3: Untranslated English/Dutch UI strings that should have been translated
	leftovers := []string{
		"Trofeeënpad",
		"Worstjesjacht",
		"Standaard",
		"Terug",
		"YOUR HITS",
		"MAIN MENU",
		"Hold the ring for 30 seconds to win.",
		"WASD or arrows move",
	}
	var foundLeftovers []string
	for _, s := range leftovers {
		if strings.Contains(srcHTML, s) {
			foundLeftovers = append(foundLeftovers, s)
		}
	}
	if len(foundLeftovers) > 0 {
		t.Errorf("Untranslated UI strings still present in index.html: %v", foundLeftovers)
	}

	// Check 4: Existing tests in poepsik-stars should still pass
	testOut := executeTool(ws, "run_command", `{"command":"npm test"}`)
	t.Logf("npm test output:\n%s", testOut)
	if strings.Contains(testOut, "exit status") || strings.Contains(testOut, "not ok") {
		t.Errorf("poepsik-stars tests failed after translation:\n%s", testOut)
	}
}
