package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

const defaultMaxRequestTime = 4 * time.Minute

type activeRunState struct {
	ctx            context.Context
	cancel         context.CancelCauseFunc
	deadline       time.Time
	promptDeadline time.Time
	lastCheck      time.Time
	continueCh     chan bool
}

var (
	runCtrlMu sync.Mutex
	activeRun *activeRunState
)

func beginActiveRun() (context.Context, func()) {
	runCtrlMu.Lock()
	if activeRun != nil {
		activeRun.cancel(context.Canceled)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	run := &activeRunState{ctx: ctx, cancel: cancel, lastCheck: time.Now().Round(0), deadline: time.Now().Add(defaultMaxRequestTime)}
	activeRun = run
	runCtrlMu.Unlock()

	// A normal Go timeout can pause during laptop sleep. Check wall time too.
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if runExpired(ctx) {
					return
				}
			}
		}
	}()
	cleanup := func() {
		cancel(context.Canceled)
		runCtrlMu.Lock()
		if activeRun == run {
			activeRun = nil
		}
		runCtrlMu.Unlock()
	}
	return ctx, cleanup
}

var errLongPause = errors.New("task paused for two hours or more")

func isLongPause(ctx context.Context) bool {
	runExpired(ctx)
	return context.Cause(ctx) == errLongPause
}

func stoppedReply(ctx context.Context) string {
	if context.Cause(ctx) == context.DeadlineExceeded {
		return "Time ran out. Your changes so far are saved. Ask me to continue when you're ready."
	}
	return "Stopped! Your changes so far are saved."
}

// Check both clocks so a backward clock adjustment cannot extend a run.
func pastDeadline(now, deadline time.Time) bool {
	return !now.Before(deadline) || !now.Round(0).Before(deadline)
}

func runExpired(ctx context.Context) bool {
	runCtrlMu.Lock()
	defer runCtrlMu.Unlock()
	if run := activeRun; run != nil && run.ctx == ctx {
		run.checkTime(time.Now())
	}
	return ctx.Err() != nil
}

// Called with runCtrlMu held. A long suspension takes priority over an
// expired deadline so the UI offers to resume from the saved workspace.
func (run *activeRunState) checkTime(now time.Time) {
	wall := now.Round(0)
	if wall.Sub(run.lastCheck) >= 2*time.Hour {
		run.cancel(errLongPause)
	} else if pastDeadline(now, run.deadline) || (!run.promptDeadline.IsZero() && pastDeadline(now, run.promptDeadline)) {
		run.cancel(context.DeadlineExceeded)
	}
	run.lastCheck = wall
}

func stopActiveRun() {
	runCtrlMu.Lock()
	run := activeRun
	var ch chan bool
	if run != nil {
		ch = run.continueCh
		run.continueCh = nil
		run.cancel(context.Canceled)
	}
	runCtrlMu.Unlock()
	if ch != nil {
		select {
		case ch <- false:
		default:
		}
	}
}

func respondContinue(keepGoing bool) bool {
	runCtrlMu.Lock()
	run := activeRun
	var ch chan bool
	if run != nil {
		ch = run.continueCh
		run.continueCh = nil
	}
	runCtrlMu.Unlock()
	if ch == nil {
		return false
	}
	select {
	case ch <- keepGoing:
		return true
	default:
		return false
	}
}
