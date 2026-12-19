//go:build darwin || windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type persistedSession struct {
	Messages   []chatMessage `json:"messages"`
	Summary    string        `json:"summary"`
	Memory     string        `json:"memory"`
	MemoryHash string        `json:"memoryHash"`
}

var sessionMu sync.Mutex

func sessionPath(workspace string) string {
	return filepath.Join(workspace, ".atoe", "session.json")
}

func loadSession(workspace string) persistedSession {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	b, err := os.ReadFile(sessionPath(workspace))
	if err != nil {
		return persistedSession{}
	}
	var s persistedSession
	if json.Unmarshal(b, &s) != nil {
		return persistedSession{}
	}
	return s
}

func saveSession(workspace string, s persistedSession) {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	if len(s.Messages) > 200 {
		s.Messages = s.Messages[len(s.Messages)-200:]
	}
	p := sessionPath(workspace)
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0600) == nil {
		_ = os.Rename(tmp, p)
	}
}

func hashText(s string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(s)))
	return hex.EncodeToString(sum[:])
}

// maintainSessionAsync runs auto-compaction, auto-memorization, and conditional
// memory consolidation in the background after a turn completes.
func maintainSessionAsync(workspace string, msgs []chatMessage, lastUser, lastAssistant string) {
	go func() {
		sess := loadSession(workspace)
		sess.Messages = msgs

		// 1. Background auto-compaction (keeps resumed chats compact & fast)
		if len(msgs) >= 4 {
			var recent strings.Builder
			if sess.Summary != "" {
				recent.WriteString("Previous summary:\n" + sess.Summary + "\n\n")
			}
			start := max(0, len(msgs)-8)
			for _, m := range msgs[start:] {
				recent.WriteString(m.Role + ": " + m.Markdown + "\n")
			}
			if sum, err := helperTranslate(recent.String(),
				"Update the concise project conversation summary (max 120 words) capturing what game is being built, key changes made, and current state. Return ONLY the summary."); err == nil && sum != "" {
				sess.Summary = sum
			}
		}

		// 2. Background auto-memorization gated by typesafe/jev-latest
		turnText := "User: " + lastUser + "\nAssistant: " + lastAssistant
		shouldMemorize, cErr := classifyYesNo(turnText, "Does this turn contain a new durable user preference, game rule, or design decision worth remembering?")
		if cErr != nil || shouldMemorize {
			memInput := "Existing memory:\n" + sess.Memory + "\n\nLatest turn:\n" + turnText
			if mem, err := helperTranslate(memInput,
				"Extract any NEW durable facts, user preferences, or game rules from the latest turn. If nothing new needs to be remembered, reply with EXACTLY: NO_CHANGE. Otherwise return the updated concise bullet-point memory."); err == nil && mem != "" && !strings.Contains(mem, "NO_CHANGE") {
				sess.Memory = mem
			}
		}

		// 3. Conditional memory refactoring (compaction & consolidation) ONLY if memory changed
		curHash := hashText(sess.Memory)
		if sess.Memory != "" && curHash != sess.MemoryHash {
			if len(sess.Memory) > 600 {
				if refactored, err := helperTranslate(sess.Memory,
					"Refactor, deduplicate, and consolidate these memory notes into a clean, compact bullet list (max 150 words). Preserve all important facts. Return ONLY the consolidated bullets."); err == nil && refactored != "" {
					sess.Memory = refactored
				}
			}
			sess.MemoryHash = hashText(sess.Memory)
		}

		saveSession(workspace, sess)
	}()
}
