//go:build darwin || windows

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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

func TestRunWakeDeadline(t *testing.T) {
	for _, tc := range []struct {
		gap   time.Duration
		cause error
	}{
		{time.Minute, nil}, {5 * time.Minute, context.DeadlineExceeded}, {2 * time.Hour, errLongPause},
	} {
		t.Run(tc.gap.String(), func(t *testing.T) {
			ctx, end := beginActiveRun()
			defer end()
			runCtrlMu.Lock()
			activeRun.lastCheck = activeRun.lastCheck.Add(-tc.gap)
			activeRun.deadline = activeRun.deadline.Add(-tc.gap)
			runCtrlMu.Unlock()
			dir := t.TempDir()
			executeToolContext(ctx, dir, "write_file", `{"path":"marker","content":"ran"}`)
			if _, err := os.Stat(filepath.Join(dir, "marker")); (err == nil) != (tc.cause == nil) {
				t.Fatalf("unexpected tool execution, stat: %v", err)
			}
			if context.Cause(ctx) != tc.cause || isLongPause(ctx) != (tc.cause == errLongPause) {
				t.Fatalf("got %v, want %v", context.Cause(ctx), tc.cause)
			}
		})
	}
}

func TestStopInterruptsTranslation(t *testing.T) {
	old, key := client.Transport, getAPIKey()
	defer func() { client.Transport = old; setAPIKey(key) }()
	setAPIKey("dummy")
	ctx, end := beginActiveRun()
	defer end()
	calls := 0
	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		stopActiveRun()
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(time.Second):
			t.Fatal("request ignored Stop")
			return nil, nil
		}
	})
	if _, _, err := runTranslatedAgentTurn(ctx, t.TempDir(), nil, "verander de kleur"); err == nil || calls != 1 {
		t.Fatalf("got %v after %d calls", err, calls)
	}
}

func TestStopInterruptsCommand(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	command := "sleep 15 & wait"
	if runtime.GOOS == "windows" {
		command = "Start-Sleep -Seconds 15"
	}
	start := time.Now()
	out := execShellCommandContext(ctx, t.TempDir(), command, "")
	if ctx.Err() == nil || !strings.Contains(out, "exit error") || time.Since(start) > 6*time.Second {
		t.Fatalf("command did not stop promptly: %v %q", time.Since(start), out)
	}
}

func TestRunWatchdogDuringPrompt(t *testing.T) {
	ctx, end := beginActiveRun()
	defer end()
	prev := agentProgress
	defer func() { agentProgress = prev }()
	agentProgress = func(string) {
		runCtrlMu.Lock()
		activeRun.lastCheck = time.Now().Add(-3 * time.Hour)
		activeRun.promptDeadline = time.Now().Add(-time.Hour)
		runCtrlMu.Unlock()
	}
	timer := time.AfterFunc(5*time.Second, stopActiveRun)
	defer timer.Stop()
	if askContinueOrStop(ctx, nil, 18, 40) || !isLongPause(ctx) || respondContinue(true) {
		t.Fatalf("unexpected prompt result after sleep: %v", context.Cause(ctx))
	}
}
