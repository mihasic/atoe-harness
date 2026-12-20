//go:build darwin || windows

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestParsePlanJSON(t *testing.T) {
	raw := "```json\n{\"tasks\":[{\"id\":\"1\",\"title\":\"Create starfield\",\"parallel\":false},{\"id\":\"2\",\"title\":\"Add sound effects\",\"parallel\":true},{\"id\":\"\",\"title\":\"  \"}]}\n```"
	p, err := parsePlanJSON(raw)
	if err != nil {
		t.Fatalf("parsePlanJSON failed: %v", err)
	}
	if len(p.Tasks) != 2 {
		t.Fatalf("expected 2 tasks, got %d", len(p.Tasks))
	}
	if p.Tasks[0].Title != "Create starfield" || p.Tasks[0].Status != "pending" {
		t.Fatalf("unexpected task[0]: %+v", p.Tasks[0])
	}
	if !p.Tasks[1].Parallel {
		t.Fatalf("expected task[1] to be parallel")
	}
}

func TestEmitStageAndEmoji(t *testing.T) {
	var got string
	prev := agentProgress
	agentProgress = func(line string) { got = line }
	defer func() { agentProgress = prev }()

	emitStage(StageEvent{
		Stage: stagePlanning,
		Label: "Making a game plan...",
	})
	if !strings.HasPrefix(got, "STAGE:") {
		t.Fatalf("expected STAGE: prefix, got %q", got)
	}
	var ev StageEvent
	if err := json.Unmarshal([]byte(strings.TrimPrefix(got, "STAGE:")), &ev); err != nil {
		t.Fatalf("invalid stage json: %v", err)
	}
	if ev.Emoji != "🗺️" || ev.Stage != stagePlanning {
		t.Fatalf("unexpected event: %+v", ev)
	}
}

func TestActiveRunStopAndContinue(t *testing.T) {
	ctx, end := beginActiveRun()
	defer end()

	done := make(chan bool, 1)
	go func() {
		done <- askContinueOrStop(ctx, nil, 18, 40)
	}()

	// Wait briefly for askContinueOrStop to register continueCh.
	time.Sleep(25 * time.Millisecond)
	if !respondContinue(true) {
		t.Fatalf("expected respondContinue(true) to succeed")
	}
	if !<-done {
		t.Fatalf("expected askContinueOrStop to return true")
	}

	// Now test stopActiveRun cancels the context.
	stopActiveRun()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatalf("expected ctx to be cancelled by stopActiveRun")
	}
}
