//go:build darwin || windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	stageThinking  = "thinking"
	stagePlanning  = "planning"
	stageWorking   = "working"
	stageRefining  = "refining"
	stageVerifying = "verifying"
	stageWaiting   = "waiting"
	stageDone      = "done"

	defaultMaxRequestSteps   = 40
	defaultMaxRequestTime    = 4 * time.Minute
	defaultSoftStepLimit     = 18
	defaultSoftTimeLimit     = 90 * time.Second
	defaultContinueSteps     = 15
	defaultContinueTime      = 2 * time.Minute
	defaultMaxPlanRefines    = 2
	maxParallelSubtasks      = 3
)

type activeRunState struct {
	ctx        context.Context
	cancel     context.CancelFunc
	continueCh chan bool
}

var (
	runCtrlMu sync.Mutex
	activeRun *activeRunState
)

func beginActiveRun() (context.Context, func()) {
	runCtrlMu.Lock()
	if activeRun != nil {
		activeRun.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &activeRunState{ctx: ctx, cancel: cancel}
	activeRun = run
	runCtrlMu.Unlock()

	cleanup := func() {
		cancel()
		runCtrlMu.Lock()
		if activeRun == run {
			activeRun = nil
		}
		runCtrlMu.Unlock()
	}
	return ctx, cleanup
}

func stopActiveRun() {
	runCtrlMu.Lock()
	run := activeRun
	var ch chan bool
	if run != nil {
		ch = run.continueCh
		run.continueCh = nil
		run.cancel()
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

func askContinueOrStop(ctx context.Context, tasks []StageTask, stepsUsed, maxSteps int) bool {
	ch := make(chan bool, 1)
	runCtrlMu.Lock()
	if activeRun != nil {
		activeRun.continueCh = ch
	}
	runCtrlMu.Unlock()

	emitStage(StageEvent{
		Stage:       stageWaiting,
		Emoji:       "⏱️",
		Label:       "This is taking a while — keep going or stop here?",
		Step:        stepsUsed,
		MaxStep:     maxSteps,
		Tasks:       tasks,
		AskContinue: true,
	})

	timer := time.NewTimer(2 * time.Minute)
	defer timer.Stop()
	select {
	case keepGoing := <-ch:
		return keepGoing
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

// StageTask represents a single sub-task in a request plan.
type StageTask struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Parallel bool   `json:"parallel,omitempty"`
	Status   string `json:"status,omitempty"` // "pending", "active", "done", "skipped"
}

// StageEvent is broadcast over SSE as "STAGE:<json>" so the UI can render
// Poepsik's mood/icon, left-to-right stage pills, and live sub-task checklist.
type StageEvent struct {
	Stage       string      `json:"stage"`
	Emoji       string      `json:"emoji"`
	Label       string      `json:"label"`
	Step        int         `json:"step,omitempty"`
	MaxStep     int         `json:"maxStep,omitempty"`
	Tasks       []StageTask `json:"tasks,omitempty"`
	AskContinue bool        `json:"askContinue,omitempty"`
}

type requestPlan struct {
	Tasks []StageTask `json:"tasks"`
}

func stageEmoji(stage string) string {
	switch stage {
	case stageThinking:
		return "🧠"
	case stagePlanning:
		return "🗺️"
	case stageWorking:
		return "🛠️"
	case stageRefining:
		return "🔄"
	case stageVerifying:
		return "🧪"
	case stageWaiting:
		return "⏱️"
	case stageDone:
		return "🎉"
	default:
		return "✨"
	}
}

func emitStage(ev StageEvent) {
	if ev.Emoji == "" {
		ev.Emoji = stageEmoji(ev.Stage)
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	emitProgress("STAGE:" + string(b))
}

// parsePlanJSON extracts a requestPlan from raw model output (handling code fences).
func parsePlanJSON(raw string) (*requestPlan, error) {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "{"); idx >= 0 {
		s = s[idx:]
	}
	if idx := strings.LastIndex(s, "}"); idx >= 0 {
		s = s[:idx+1]
	}
	var p requestPlan
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return nil, err
	}
	var clean []StageTask
	for i, t := range p.Tasks {
		title := strings.TrimSpace(t.Title)
		if title == "" {
			continue
		}
		id := strings.TrimSpace(t.ID)
		if id == "" {
			id = fmt.Sprintf("%d", i+1)
		}
		clean = append(clean, StageTask{
			ID:       id,
			Title:    title,
			Parallel: t.Parallel,
			Status:   "pending",
		})
		if len(clean) >= 5 {
			break
		}
	}
	if len(clean) == 0 {
		return nil, fmt.Errorf("empty plan")
	}
	return &requestPlan{Tasks: clean}, nil
}

// shouldPlanRequest asks the fast classifier whether a user request is complex enough
// to benefit from splitting into sub-tasks, vs. a quick single-pass edit.
func shouldPlanRequest(userText string) bool {
	emitStage(StageEvent{
		Stage: stageThinking,
		Label: "Thinking about your idea...",
	})
	ans, err := classifyChoice(
		userText,
		"Is this a simple single-step tweak (like changing a color, speed, or text) or a complex multi-part request (like creating a new game, cloning a repo and modifying it, or adding multiple features)?",
		[]string{"simple", "complex"},
	)
	if err != nil {
		return false
	}
	return ans == "complex"
}

// buildRequestPlan asks the model to split a complex request into 2-5 small sub-tasks.
func buildRequestPlan(userText string) (*requestPlan, error) {
	emitStage(StageEvent{
		Stage: stagePlanning,
		Label: "Making a game plan...",
	})
	prompt := "Break this game-building request into 2 to 5 short, concrete sub-tasks in execution order.\n" +
		"Mark \"parallel\": true ONLY for read-only or completely independent tasks that do not edit the same files.\n" +
		"Return ONLY valid JSON: {\"tasks\":[{\"id\":\"1\",\"title\":\"Short kid-friendly step\",\"parallel\":false}]}\n\n" +
		"Request: " + userText
	raw, err := chatComplete(agentModel, 512, []object{
		{"role": "user", "content": prompt},
	}, nil)
	if err != nil {
		return nil, err
	}
	return parsePlanJSON(raw)
}

// runStagedRequest orchestrates a complex request through Plan -> Execute (with optional
// parallel groups) -> Coordinator Refine/Verify -> Done, bounded by step & time limits.
func runStagedRequest(ctx context.Context, workspace string, history []object, userText string) (string, []object, error) {
	plan, err := buildRequestPlan(userText)
	if err != nil || len(plan.Tasks) < 2 {
		// Fallback gracefully to the standard single-pass loop
		emitStage(StageEvent{
			Stage: stageWorking,
			Label: "Building your change...",
		})
		rawHistory := append(append([]object{}, history...), object{"role": "user", "content": userText})
		reply, newHistory, loopErr := runAgentLoopBudget(ctx, workspace, rawHistory, defaultMaxRequestSteps, time.Now().Add(defaultMaxRequestTime))
		if loopErr == nil {
			emitStage(StageEvent{Stage: stageDone, Label: "All done!"})
		}
		return reply, newHistory, loopErr
	}

	maxSteps := defaultMaxRequestSteps
	deadline := time.Now().Add(defaultMaxRequestTime)
	softStepAt := defaultSoftStepLimit
	softTimeAt := time.Now().Add(defaultSoftTimeLimit)
	stepsUsed := 0
	var allTools []string
	curHistory := append([]object{}, history...)

	emitStage(StageEvent{
		Stage:   stagePlanning,
		Label:   fmt.Sprintf("Plan ready (%d steps)!", len(plan.Tasks)),
		Step:    0,
		MaxStep: maxSteps,
		Tasks:   plan.Tasks,
	})

	// Execute tasks in order, grouping consecutive parallel tasks (up to maxParallelSubtasks).
	for i := 0; i < len(plan.Tasks); {
		if ctx.Err() != nil {
			for k := i; k < len(plan.Tasks); k++ {
				if plan.Tasks[k].Status == "pending" {
					plan.Tasks[k].Status = "skipped"
				}
			}
			break
		}
		if stepsUsed >= softStepAt || time.Now().After(softTimeAt) {
			if askContinueOrStop(ctx, plan.Tasks, stepsUsed, maxSteps) {
				maxSteps += defaultContinueSteps
				deadline = deadline.Add(defaultContinueTime)
				softStepAt = stepsUsed + defaultContinueSteps
				softTimeAt = time.Now().Add(defaultContinueTime)
			} else {
				for k := i; k < len(plan.Tasks); k++ {
					if plan.Tasks[k].Status == "pending" {
						plan.Tasks[k].Status = "skipped"
					}
				}
				break
			}
		}
		if stepsUsed >= maxSteps || time.Now().After(deadline) {
			for k := i; k < len(plan.Tasks); k++ {
				if plan.Tasks[k].Status == "pending" {
					plan.Tasks[k].Status = "skipped"
				}
			}
			break
		}

		// Collect a batch: either 1 sequential task or 2..maxParallelSubtasks parallel tasks.
		batchEnd := i + 1
		if plan.Tasks[i].Parallel {
			for batchEnd < len(plan.Tasks) && plan.Tasks[batchEnd].Parallel && (batchEnd-i) < maxParallelSubtasks {
				batchEnd++
			}
		}

		for k := i; k < batchEnd; k++ {
			plan.Tasks[k].Status = "active"
		}
		activeLabel := plan.Tasks[i].Title
		if batchEnd-i > 1 {
			activeLabel = fmt.Sprintf("Working on %d tasks together...", batchEnd-i)
		}
		emitStage(StageEvent{
			Stage:   stageWorking,
			Label:   activeLabel,
			Step:    stepsUsed,
			MaxStep: maxSteps,
			Tasks:   plan.Tasks,
		})

		remaining := maxSteps - stepsUsed
		if batchEnd-i == 1 {
			subPrompt := fmt.Sprintf("Overall request: %s\nCurrent sub-task (%d/%d): %s\nComplete this sub-task cleanly and report any important discoveries.", userText, i+1, len(plan.Tasks), plan.Tasks[i].Title)
			subHist := append(append([]object{}, curHistory...), object{"role": "user", "content": subPrompt})
			perTaskBudget := min(remaining, 14)
			_, nextHist, used, tools, subErr := runAgentLoopDetailed(ctx, workspace, subHist, perTaskBudget, deadline, false)
			stepsUsed += used
			allTools = append(allTools, tools...)
			if subErr != nil {
				logAgent("subtask %d error: %v", i+1, subErr)
			} else {
				curHistory = nextHist
			}
			plan.Tasks[i].Status = "done"
		} else {
			// Run parallel batch concurrently, each on its own history snapshot.
			type batchRes struct {
				idx   int
				reply string
				used  int
				tools []string
				err   error
			}
			resCh := make(chan batchRes, batchEnd-i)
			var wg sync.WaitGroup
			perTaskBudget := max(4, min(remaining/(batchEnd-i), 10))
			for k := i; k < batchEnd; k++ {
				wg.Add(1)
				go func(idx int, task StageTask) {
					defer wg.Done()
					subPrompt := fmt.Sprintf("Overall request: %s\nParallel sub-task (%d/%d): %s\nComplete ONLY this sub-task without touching unrelated files.", userText, idx+1, len(plan.Tasks), task.Title)
					subHist := append(append([]object{}, curHistory...), object{"role": "user", "content": subPrompt})
					rep, _, used, tools, sErr := runAgentLoopDetailed(ctx, workspace, subHist, perTaskBudget, deadline, false)
					resCh <- batchRes{idx: idx, reply: rep, used: used, tools: tools, err: sErr}
				}(k, plan.Tasks[k])
			}
			wg.Wait()
			close(resCh)
			var summaries []string
			for r := range resCh {
				stepsUsed += r.used
				allTools = append(allTools, r.tools...)
				plan.Tasks[r.idx].Status = "done"
				if r.err == nil && strings.TrimSpace(r.reply) != "" {
					summaries = append(summaries, fmt.Sprintf("- %s: %s", plan.Tasks[r.idx].Title, strings.TrimSpace(r.reply)))
				}
			}
			if len(summaries) > 0 {
				curHistory = append(curHistory, object{
					"role":    "assistant",
					"content": "Completed parallel sub-tasks:\n" + strings.Join(summaries, "\n"),
				})
			}
		}
		i = batchEnd
	}

	// Coordinator verification & bounded refinement loop.
	for refine := 0; refine < defaultMaxPlanRefines && ctx.Err() == nil && stepsUsed < maxSteps && time.Now().Before(deadline); refine++ {
		emitStage(StageEvent{
			Stage:   stageVerifying,
			Label:   "Checking that everything works...",
			Step:    stepsUsed,
			MaxStep: maxSteps,
			Tasks:   plan.Tasks,
		})
		checkCtx := fmt.Sprintf("Original request: %s\nTools run: %s\nSteps used: %d/%d", userText, strings.Join(allTools, ", "), stepsUsed, maxSteps)
		verdict, cErr := classifyChoice(
			checkCtx,
			"Does this game-building request look complete, or does the coordinator need one more refinement/fix pass (e.g. missing build, broken controls, or missed requirement)?",
			[]string{"complete", "refine"},
		)
		if cErr != nil || verdict != "refine" || ctx.Err() != nil {
			break
		}
		refineTask := StageTask{
			ID:     fmt.Sprintf("r%d", refine+1),
			Title:  "Polish & fix discoveries",
			Status: "active",
		}
		plan.Tasks = append(plan.Tasks, refineTask)
		emitStage(StageEvent{
			Stage:   stageRefining,
			Label:   "Refining based on what I found...",
			Step:    stepsUsed,
			MaxStep: maxSteps,
			Tasks:   plan.Tasks,
		})
		refinePrompt := "Coordinator refinement pass: verify all parts of the original request, check keyboard/touch controls, fix any bugs or missing pieces, and run `npm run build` if applicable."
		subHist := append(append([]object{}, curHistory...), object{"role": "user", "content": refinePrompt})
		_, nextHist, used, tools, rErr := runAgentLoopDetailed(ctx, workspace, subHist, min(maxSteps-stepsUsed, 10), deadline, false)
		stepsUsed += used
		allTools = append(allTools, tools...)
		if rErr == nil {
			curHistory = nextHist
		}
		plan.Tasks[len(plan.Tasks)-1].Status = "done"
	}

	// Produce one final warm summary for the user.
	reply := "Done! Press **Play** to try your game."
	if ctx.Err() != nil {
		reply = "Stopped! Everything built so far is saved — press **Play** or tell me what to do next."
	} else {
		summaryHist := append(append([]object{}, curHistory...), object{
			"role":    "user",
			"content": "Summarize concisely in 1-2 friendly sentences (in the same language as my original request) what you just built or changed.",
		})
		if summary, sErr := chatComplete(agentModel, 600, summaryHist, nil); sErr == nil && strings.TrimSpace(summary) != "" {
			reply = strings.TrimSpace(summary)
		}
	}
	curHistory = append(curHistory, object{"role": "assistant", "content": reply})
	if len(allTools) > 0 {
		reply += fmt.Sprintf("\n\n[[actions:%d|%s]]", len(allTools), strings.Join(allTools, ", "))
	}

	emitStage(StageEvent{
		Stage:   stageDone,
		Label:   "Ready to play!",
		Step:    stepsUsed,
		MaxStep: maxSteps,
		Tasks:   plan.Tasks,
	})
	return reply, curHistory, nil
}
