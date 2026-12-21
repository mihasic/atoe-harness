//go:build darwin || windows

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecoverMissedProgress(t *testing.T) {
	s := &studioServer{chat: &chatStatus{Project: "Moon"}}
	for _, line := range []string{"one", "two", "three", "four", `STAGE:{"stage":"waiting","askContinue":true}`} {
		s.broadcastProgress(line)
	}
	status := func() *chatStatus {
		w := httptest.NewRecorder()
		s.handleAPI(w, httptest.NewRequest("GET", "/api/chat/status", nil), "chat/status")
		var got *chatStatus
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := status()
	if got == nil || got.Project != "Moon" || got.Updated == 0 || got.Stage == nil || !got.Stage.AskContinue || len(got.Lines) != 3 || got.Lines[0] != "two" {
		t.Fatalf("missed progress: %+v", got)
	}
	s.chat = nil
	if status() != nil {
		t.Fatal("a completed request should no longer show progress")
	}
}

func TestInterruptedChatCheckpoint(t *testing.T) {
	ws := t.TempDir()
	saveSession(ws, persistedSession{Memory: "keep this"})
	msgs := []chatMessage{{Role: "user", Markdown: "add a moon", Interrupted: true}}
	saveChatMessages(ws, msgs)
	saved := loadSession(ws)
	if saved.Memory != "keep this" || !hasInterruptedRequest(saved.Messages) || saved.Messages[0].Markdown != "add a moon" {
		t.Fatalf("lost checkpoint: %+v", saved)
	}
	msgs[0].Interrupted = false
	saveChatMessages(ws, append(msgs, chatMessage{Role: "assistant", Markdown: "Stopped here."}))
	if hasInterruptedRequest(loadSession(ws).Messages) {
		t.Fatal("prompt survived dismissal")
	}
}

func TestStudioWindowAssets(t *testing.T) {
	previous := agentProgress
	defer func() { agentProgress = previous }()
	srv, err := newStudioServer()
	if err != nil {
		t.Fatal(err)
	}
	defer srv.stop()
	for _, path := range []string{"", "app.js", "style.css"} {
		resp, err := http.Get(srv.url + path)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || len(data) == 0 {
			t.Fatalf("loading /%s: %s, %v", path, resp.Status, err)
		}
		if path == "" {
			html := string(data)
			if strings.Contains(html, "__ATOE_TOKEN__") || !strings.Contains(html, `src="/app.js"`) || !strings.Contains(html, `href="/style.css"`) {
				t.Fatal("studio page missing shared assets or token substitution")
			}
		}
	}
}
