//go:build darwin || windows

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed ui/* branding/poepsik.png
var uiAssets embed.FS

type chatMessage struct {
	Interrupted bool   `json:"interrupted,omitempty"`
	Role        string `json:"role"`
	Markdown    string `json:"markdown"`
}

func hasInterruptedRequest(msgs []chatMessage) bool {
	return len(msgs) > 0 && msgs[len(msgs)-1].Interrupted
}

type chatStatus struct {
	Project string      `json:"project"`
	Updated int64       `json:"updated"`
	Stage   *StageEvent `json:"stage"`
	Lines   []string    `json:"lines"`
}

type studioServer struct {
	chat           *chatStatus
	mu             sync.Mutex
	url            string
	stop           func()
	chatLog        map[int][]chatMessage
	agentHistory   map[int][]object
	previewStop    func()
	micActive      bool
	activeClients  int
	hadClient      bool
	lastDisconnect time.Time
	eventSubs      map[chan string]struct{}
	ghLoginCancel  context.CancelFunc
	ghLoginCode    string
	ghLoginStatus  string
	ghLoginUser    string
	quitCh         chan struct{}
	restartPath    string
}

func newStudioServer() (*studioServer, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	token := rand.Text()
	s := &studioServer{
		chatLog:      map[int][]chatMessage{},
		agentHistory: map[int][]object{},
		eventSubs:    map[chan string]struct{}{},
		quitCh:       make(chan struct{}),
	}
	agentProgress = s.broadcastProgress
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "api/events" {
			if r.URL.Query().Get("token") != token {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			s.handleEvents(w, r)
			return
		}
		if strings.HasPrefix(p, "api/") {
			if r.Header.Get("X-Atoe-Token") != token {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			s.handleAPI(w, r, strings.TrimPrefix(p, "api/"))
			return
		}
		switch p {
		case "app.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			b, _ := uiAssets.ReadFile("ui/app.js")
			w.Write(b)
		case "style.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			b, _ := uiAssets.ReadFile("ui/style.css")
			w.Write(b)
		case "poepsik.png", "favicon.ico":
			w.Header().Set("Content-Type", "image/png")
			b, _ := uiAssets.ReadFile("branding/poepsik.png")
			w.Write(b)
		default:
			b, _ := uiAssets.ReadFile("ui/index.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(bytes.ReplaceAll(b, []byte("__ATOE_TOKEN__"), []byte(token)))
		}
	})

	srv := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler:           mux,
	}
	go srv.Serve(ln)
	s.url = "http://" + ln.Addr().String() + "/"
	s.stop = func() {
		s.mu.Lock()
		if s.previewStop != nil {
			s.previewStop()
		}
		if s.micActive {
			recorder.stop()
			s.micActive = false
		}
		if s.ghLoginCancel != nil {
			s.ghLoginCancel()
			s.ghLoginCancel = nil
		}
		s.mu.Unlock()
		srv.Close()
	}
	return s, nil
}

func (s *studioServer) broadcastProgress(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if chat := s.chat; chat != nil {
		chat.Updated = time.Now().UnixMilli()
		if raw, ok := strings.CutPrefix(line, "STAGE:"); ok {
			var stage StageEvent
			if json.Unmarshal([]byte(raw), &stage) == nil {
				chat.Stage = &stage
			}
		} else {
			chat.Lines = append(chat.Lines, line)
			if len(chat.Lines) > 3 {
				chat.Lines = chat.Lines[1:]
			}
		}
	}
	for ch := range s.eventSubs {
		select {
		case ch <- line:
		default:
		}
	}
}

func (s *studioServer) handleEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, _ := w.(http.Flusher)

	ch := make(chan string, 16)
	s.mu.Lock()
	s.activeClients++
	s.hadClient = true
	s.eventSubs[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.eventSubs, ch)
		s.activeClients--
		if s.activeClients <= 0 {
			s.activeClients = 0
			s.lastDisconnect = time.Now()
		}
		s.mu.Unlock()
	}()

	fmt.Fprint(w, ": ok\n\n")
	if flusher != nil {
		flusher.Flush()
	}
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case line := <-ch:
			fmt.Fprintf(w, "event: progress\ndata: %s\n\n", strings.ReplaceAll(line, "\n", " "))
			if flusher != nil {
				flusher.Flush()
			}
		case <-ticker.C:
			fmt.Fprint(w, ": ping\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
}

func (s *studioServer) requestRestart(exePath string) {
	s.mu.Lock()
	if s.restartPath == "" {
		s.restartPath = exePath
		close(s.quitCh)
	}
	s.mu.Unlock()
}

func (s *studioServer) waitUntilClosed(procDone <-chan struct{}) {
	start := time.Now()
	procExited := false
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.quitCh:
			return
		case <-procDone:
			procExited = true
			procDone = nil
		case <-ticker.C:
			s.mu.Lock()
			active := s.activeClients
			had := s.hadClient
			sinceDisc := time.Since(s.lastDisconnect)
			s.mu.Unlock()

			if had && active == 0 && sinceDisc > 4*time.Second {
				return
			}
			if !had && procExited && time.Since(start) > 45*time.Second {
				return
			}
		}
	}
}

func previewDir(dir string) (string, func(), error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	fs := http.FileServer(http.Dir(dir))
	srv := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			fs.ServeHTTP(w, r)
		}),
	}
	go srv.Serve(ln)
	return "http://" + ln.Addr().String() + "/", func() { srv.Close() }, nil
}

func newestSourceMtime(ws string) time.Time {
	var newest time.Time
	_ = filepath.WalkDir(ws, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if isSkippedWorkspaceDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return newest
}

func ensureFreshBuild(ws string) {
	if !hasBuildScript(ws) {
		return
	}
	var outTime time.Time
	for _, sub := range []string{"dist", "build"} {
		if info, err := os.Stat(filepath.Join(ws, sub, "index.html")); err == nil {
			outTime = info.ModTime()
			break
		}
	}
	if !outTime.IsZero() && !newestSourceMtime(ws).After(outTime) {
		return
	}
	if _, err := os.Stat(filepath.Join(ws, "node_modules")); err != nil {
		_ = execShellCommand(ws, "npm install", "")
	}
	_ = execShellCommand(ws, "npm run build", "")
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *studioServer) respondTranscription(w http.ResponseWriter, fn func() (string, error)) {
	key := loadCredential("OpenRouter")
	if key == "" {
		writeJSON(w, map[string]any{"error": "Add your OpenRouter key in Settings to use voice."})
		return
	}
	setAPIKey(key)
	s.mu.Unlock()
	text, err := fn()
	s.mu.Lock()
	if err != nil {
		writeJSON(w, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"text": text})
}

func (s *studioServer) statePayload() map[string]any {
	type projView struct {
		Name       string `json:"name"`
		HistoryLen int    `json:"historyLen"`
		Current    Game   `json:"current"`
		Repo       string `json:"repo"`
	}
	projs := make([]projView, len(library))
	for i, p := range library {
		projs[i] = projView{
			Name:       p.Name,
			HistoryLen: len(p.History),
			Current:    p.current(),
			Repo:       p.Remote.Repo,
		}
	}
	var msgs []chatMessage
	if selected >= 0 && selected < len(library) {
		msgs = s.chatLog[selected]
		if len(msgs) == 0 {
			ws := projectWorkspace(library[selected].Name)
			if sess := loadSession(ws); len(sess.Messages) > 0 {
				msgs = sess.Messages
			} else {
				msgs = []chatMessage{{
					Role:     "assistant",
					Markdown: fmt.Sprintf("### %s\nTell me what to build or change — type or tap the mic in Dutch, Russian, Ukrainian, or English!", library[selected].Name),
				}}
			}
			s.chatLog[selected] = msgs
		}
	}
	var choiceView any
	if pending != nil {
		choiceView = map[string]any{
			"prompt":  pending.prompt,
			"options": []string{pending.labels[0], pending.labels[1]},
		}
	}
	return map[string]any{
		"chat":             s.chat,
		"projects":         projs,
		"selected":         selected,
		"messages":         msgs,
		"pendingChoice":    choiceView,
		"hasOpenRouterKey": loadCredential("OpenRouter") != "",
		"githubConnected":  loadCredential("GitHub") != "",
		"supportsUpdates":  runtime.GOOS == "windows",
		"micActive":        s.micActive,
	}
}

func formatGameMarkdown(g Game, prev Game) string {
	var b strings.Builder
	b.WriteString("Updated your game!\n\n")
	if g.Shape != prev.Shape {
		fmt.Fprintf(&b, "- **Shape**: `%s` → `%s`\n", prev.Shape, g.Shape)
	}
	if g.Sky != prev.Sky {
		fmt.Fprintf(&b, "- **Sky**: `%s` → `%s`\n", prev.Sky, g.Sky)
	}
	if g.Player != prev.Player {
		fmt.Fprintf(&b, "- **Player**: `%s` → `%s`\n", prev.Player, g.Player)
	}
	if g.Obstacle != prev.Obstacle {
		fmt.Fprintf(&b, "- **Obstacles**: `%s` → `%s`\n", prev.Obstacle, g.Obstacle)
	}
	if g.Speed != prev.Speed {
		fmt.Fprintf(&b, "- **Speed**: `%d` → `%d`\n", prev.Speed, g.Speed)
	}
	if g.Lanes != prev.Lanes {
		fmt.Fprintf(&b, "- **Lanes**: `%d` → `%d`\n", prev.Lanes, g.Lanes)
	}
	if g.Spacing != prev.Spacing {
		fmt.Fprintf(&b, "- **Spacing**: `%d` → `%d`\n", prev.Spacing, g.Spacing)
	}
	if b.Len() == len("Updated your game!\n\n") {
		fmt.Fprintf(&b, "Current settings: shape `%s`, speed `%d`, lanes `%d`, spacing `%d`.", g.Shape, g.Speed, g.Lanes, g.Spacing)
	}
	b.WriteString("\nPress **Play** to try it out!")
	return b.String()
}

func (s *studioServer) handleAPI(w http.ResponseWriter, r *http.Request, ep string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ep == "projects/delete" && s.chat != nil {
		writeJSON(w, map[string]string{"error": "Finish or stop the current request before deleting a game."})
		return
	}
	if s.chat != nil || hasInterruptedRequest(s.chatLog[selected]) {
		switch ep {
		case "publish":
			writeJSON(w, map[string]string{"error": "Finish or stop the current request first."})
			return
		case "undo", "choice":
			writeJSON(w, s.statePayload())
			return
		}
	}
	switch ep {
	case "state":
		writeJSON(w, s.statePayload())

	case "projects", "projects/new":
		var req struct{ Name string }
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = newName(library)
		}
		library = append(library, Project{Name: name, History: []Game{starter}})
		selected = len(library) - 1
		pending = nil
		_ = save(path, library)
		writeJSON(w, s.statePayload())

	case "projects/select":
		var req struct{ Index int }
		_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req)
		if req.Index >= -1 && req.Index < len(library) {
			selected = req.Index
			pending = nil
		}
		writeJSON(w, s.statePayload())

	case "projects/delete":
		var req struct{ Index int }
		_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req)
		if req.Index >= 0 && req.Index < len(library) {
			library = append(library[:req.Index], library[req.Index+1:]...)
			nextChat := map[int][]chatMessage{}
			nextHist := map[int][]object{}
			for k, v := range s.chatLog {
				if k < req.Index {
					nextChat[k] = v
				} else if k > req.Index {
					nextChat[k-1] = v
				}
			}
			for k, v := range s.agentHistory {
				if k < req.Index {
					nextHist[k] = v
				} else if k > req.Index {
					nextHist[k-1] = v
				}
			}
			s.chatLog = nextChat
			s.agentHistory = nextHist
			if selected == req.Index {
				selected = -1
			} else if selected > req.Index {
				selected--
			}
			pending = nil
			if len(library) == 0 {
				_ = os.Remove(path)
			} else {
				_ = save(path, library)
			}
		}
		writeJSON(w, s.statePayload())

	case "undo":
		if selected >= 0 && selected < len(library) {
			ws := projectWorkspace(library[selected].Name)
			reverted := revertLastWorkspaceCommit(ws)
			if len(library[selected].History) > 1 {
				library[selected].History = library[selected].History[:len(library[selected].History)-1]
				pending = nil
				_ = save(path, library)
				reverted = true
			}
			if reverted {
				s.chatLog[selected] = append(s.chatLog[selected], chatMessage{
					Role:     "assistant",
					Markdown: "Undid the last change.",
				})
			}
		}
		writeJSON(w, s.statePayload())

	case "play":
		if selected < 0 || selected >= len(library) {
			writeJSON(w, map[string]any{"error": "No game selected."})
			return
		}
		if s.previewStop != nil {
			s.previewStop()
			s.previewStop = nil
		}
		curGame := library[selected].current()
		ws := projectWorkspace(library[selected].Name)
		s.mu.Unlock()
		ensureFreshBuild(ws)
		s.mu.Lock()
		var (
			url  string
			stop func()
			err  error
		)
		for _, sub := range []string{"dist", "build", "public", "."} {
			dir := filepath.Join(ws, sub)
			if _, statErr := os.Stat(filepath.Join(dir, "index.html")); statErr == nil {
				url, stop, err = previewDir(dir)
				break
			}
		}
		if url == "" && err == nil {
			url, stop, err = preview(curGame)
		}
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		if s.previewStop != nil {
			s.previewStop()
		}
		s.previewStop = stop
		openURL(url)
		writeJSON(w, map[string]any{"url": url})

	case "chat/status":
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, s.chat)

	case "chat/stop":
		stopActiveRun()
		writeJSON(w, map[string]any{"ok": true})

	case "chat/continue":
		var req struct {
			Continue bool `json:"continue"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req)
		ok := respondContinue(req.Continue)
		writeJSON(w, map[string]any{"ok": ok})

	case "chat/clear":
		if s.chat != nil {
			writeJSON(w, s.statePayload())
			return
		}
		if selected >= 0 && selected < len(library) {
			ws := projectWorkspace(library[selected].Name)
			delete(s.chatLog, selected)
			delete(s.agentHistory, selected)
			pending = nil
			_ = os.Remove(sessionPath(ws))
		}
		writeJSON(w, s.statePayload())

	case "chat/dismiss":
		msgs := s.chatLog[selected]
		if s.chat == nil && selected >= 0 && selected < len(library) && hasInterruptedRequest(msgs) {
			msgs[len(msgs)-1].Interrupted = false
			s.chatLog[selected] = append(msgs, chatMessage{Role: "assistant", Markdown: "Stopped here. Any changes already saved are still in your game."})
			saveChatMessages(projectWorkspace(library[selected].Name), s.chatLog[selected])
		}
		writeJSON(w, s.statePayload())

	case "chat":
		if s.chat != nil {
			writeJSON(w, s.statePayload())
			return
		}
		var req struct {
			Text   string
			Resume bool
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req)
		text := strings.TrimSpace(req.Text)
		msgs := s.chatLog[selected]
		interrupted := hasInterruptedRequest(msgs)
		if req.Resume && interrupted {
			text = msgs[len(msgs)-1].Markdown
		}
		if selected < 0 || selected >= len(library) || text == "" || req.Resume != interrupted {
			writeJSON(w, s.statePayload())
			return
		}
		key := loadCredential("OpenRouter")
		if key == "" && req.Resume {
			payload := s.statePayload()
			payload["error"] = "Add your OpenRouter key in Settings first."
			writeJSON(w, payload)
			return
		}
		if key == "" {
			s.chatLog[selected] = append(s.chatLog[selected],
				chatMessage{Role: "user", Markdown: text},
				chatMessage{Role: "assistant", Markdown: "Add your **OpenRouter key** in **Settings** first so Atoe can run tools and edit your project."},
			)
			writeJSON(w, s.statePayload())
			return
		}
		setAPIKey(key)
		idx := selected
		projName := library[idx].Name
		ws := projectWorkspace(projName)
		hist := append([]object(nil), s.agentHistory[idx]...)
		if !req.Resume {
			s.chatLog[idx] = append(msgs, chatMessage{Role: "user", Markdown: text, Interrupted: true})
		}

		// Fast path: if no custom workspace code exists yet, ask typesafe/jev-latest
		// whether this is a simple starter-game tweak (color/speed/lanes/shape) vs full coding agent.
		hasCustomCode := false
		for _, f := range []string{"index.html", "package.json", "dist/index.html"} {
			if _, stErr := os.Stat(filepath.Join(ws, f)); stErr == nil {
				hasCustomCode = true
				break
			}
		}
		curGame := library[idx].current()

		// A forced session close may skip all cleanup. Replace this checkpoint
		// with the actual outcome when the request finishes.
		saveChatMessages(ws, s.chatLog[idx])
		if req.Resume {
			text = "Continue the interrupted request below. Inspect the current project first. Keep completed changes and do only the remaining work.\n\n" + text
		}
		now := time.Now().UnixMilli()
		s.chat = &chatStatus{Project: projName, Updated: now}
		ctx, endRun := beginActiveRun()
		defer endRun()
		s.mu.Unlock()
		var reply string
		var nextHist []object
		var err error
		if !hasCustomCode && !req.Resume {
			if route, cErr := classifyChoiceContext(ctx, text, "Is this a simple 3D dodge game setting tweak (colors, speed, lanes, spacing, shape) or a full coding/repo/feature task?", []string{"simple_tweak", "full_agent"}); cErr == nil && route == "simple_tweak" {
				prop, q, eErr := editWithMemoryContext(ctx, curGame, text, "{}")
				if !runExpired(ctx) && eErr == nil && q == nil && prop.Game != curGame {
					s.mu.Lock()
					s.chat = nil
					if idx < len(library) && library[idx].Name == projName {
						s.chatLog[idx][len(s.chatLog[idx])-1].Interrupted = false
						library[idx] = library[idx].add(prop.Game)
						_ = save(path, library)
						reply = formatGameMarkdown(prop.Game, curGame)
						s.chatLog[idx] = append(s.chatLog[idx], chatMessage{Role: "assistant", Markdown: reply})
						persistChatTurnContext(ctx, ws, s.chatLog[idx], text, reply)
					}
					writeJSON(w, s.statePayload())
					return
				}
			}
		}
		ensureWorkspaceGitContext(ctx, ws)
		if !runExpired(ctx) {
			reply, nextHist, err = runAgentTurnContext(ctx, ws, projName, hist, text)
		}
		if !runExpired(ctx) && err == nil {
			autoCommitWorkspaceContext(ctx, ws, text)
		}
		if runExpired(ctx) {
			reply, nextHist, err = stoppedReply(ctx), hist, nil
		}
		s.mu.Lock()
		s.chat = nil

		if idx < len(library) && library[idx].Name == projName && !isLongPause(ctx) {
			s.chatLog[idx][len(s.chatLog[idx])-1].Interrupted = false
			if err != nil {
				s.chatLog[idx] = append(s.chatLog[idx], chatMessage{
					Role:     "assistant",
					Markdown: fmt.Sprintf("Error: `%s`", err.Error()),
				})
				saveChatMessages(ws, s.chatLog[idx])
			} else {
				s.agentHistory[idx] = nextHist
				s.chatLog[idx] = append(s.chatLog[idx], chatMessage{
					Role:     "assistant",
					Markdown: reply,
				})
				persistChatTurnContext(ctx, ws, s.chatLog[idx], text, reply)
			}
		}
		writeJSON(w, s.statePayload())

	case "choice":
		var req struct{ Action string }
		_ = json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req)
		if selected >= 0 && pending != nil {
			cur := library[selected].current()
			switch req.Action {
			case "a":
				g := pending.games[0]
				library[selected] = library[selected].add(g)
				_ = save(path, library)
				s.chatLog[selected] = append(s.chatLog[selected], chatMessage{Role: "assistant", Markdown: formatGameMarkdown(g, cur)})
			case "b":
				g := pending.games[1]
				library[selected] = library[selected].add(g)
				_ = save(path, library)
				s.chatLog[selected] = append(s.chatLog[selected], chatMessage{Role: "assistant", Markdown: formatGameMarkdown(g, cur)})
			case "delegate":
				g := pending.games[0]
				library[selected] = library[selected].add(g)
				_ = save(path, library)
				s.chatLog[selected] = append(s.chatLog[selected], chatMessage{Role: "assistant", Markdown: "I picked **" + pending.labels[0] + "**!\n\n" + formatGameMarkdown(g, cur)})
			case "skip":
				s.chatLog[selected] = append(s.chatLog[selected], chatMessage{Role: "assistant", Markdown: "Skipped that choice. What would you like to try next?"})
			}
			pending = nil
		}
		writeJSON(w, s.statePayload())

	case "mic/start":
		if !s.micActive {
			if !recorder.start() {
				writeJSON(w, map[string]any{"error": "Could not open microphone."})
				return
			}
			s.micActive = true
		}
		writeJSON(w, map[string]any{"ok": true})

	case "transcribe":
		var req struct {
			Wav       string `json:"wav"`
			WavBase64 string `json:"wavBase64"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&req)
		rawB64 := req.WavBase64
		if rawB64 == "" {
			rawB64 = req.Wav
		}
		wav, err := base64.StdEncoding.DecodeString(rawB64)
		if err != nil || len(wav) <= 44 {
			writeJSON(w, map[string]any{"error": "No audio captured from microphone."})
			return
		}
		s.respondTranscription(w, func() (string, error) { return translateWAV(wav) })

	case "mic/stop":
		if !s.micActive {
			writeJSON(w, map[string]any{"text": ""})
			return
		}
		pcm := recorder.stop()
		s.micActive = false
		if len(pcm) < 1600 {
			writeJSON(w, map[string]any{"error": "No audio captured from microphone."})
			return
		}
		s.respondTranscription(w, func() (string, error) { return translate(pcm) })

	case "settings", "settings/openrouter":
		if r.Method == "GET" {
			k := loadCredential("OpenRouter")
			masked := ""
			if len(k) > 12 {
				masked = k[:10] + "…" + k[len(k)-4:]
			} else if k != "" {
				masked = "saved"
			}
			writeJSON(w, map[string]any{
				"hasOpenRouterKey": k != "",
				"maskedKey":        masked,
				"githubConnected":  loadCredential("GitHub") != "",
			})
			return
		}
		var req struct {
			Key         string `json:"key"`
			APIKey      string `json:"apiKey"`
			GitHubToken string `json:"githubToken"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		val := strings.TrimSpace(req.Key)
		if val == "" {
			val = strings.TrimSpace(req.APIKey)
		}
		if val != "" {
			if !keyPattern.MatchString(val) {
				writeJSON(w, map[string]any{"error": "Incomplete OpenRouter key."})
				return
			}
			if !storeCredential("OpenRouter", val) {
				writeJSON(w, map[string]any{"error": "Unable to save OpenRouter key in secure storage."})
				return
			}
			setAPIKey(val)
		}
		ghTok := strings.TrimSpace(req.GitHubToken)
		if ghTok != "" {
			if !storeCredential("GitHub", ghTok) {
				writeJSON(w, map[string]any{"error": "Unable to save GitHub token in secure storage."})
				return
			}
		}
		writeJSON(w, map[string]any{
			"ok":               true,
			"hasOpenRouterKey": loadCredential("OpenRouter") != "",
			"githubConnected":  loadCredential("GitHub") != "",
		})

	case "github/connect":
		if s.ghLoginCancel != nil {
			s.ghLoginCancel()
			s.ghLoginCancel = nil
		}
		if githubClientID == "" {
			writeJSON(w, map[string]any{"error": "GitHub app login is not configured in this build."})
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.ghLoginCancel = cancel
		s.ghLoginCode = ""
		s.ghLoginStatus = "Starting GitHub login..."
		codeCh := make(chan string, 1)
		go func() {
			tok, user, err := authorize(ctx, githubClientID, true, func(code string) {
				s.mu.Lock()
				s.ghLoginCode = code
				s.ghLoginStatus = "Enter code " + code + " at github.com/login/device"
				s.mu.Unlock()
				openURL("https://github.com/login/device")
				select {
				case codeCh <- code:
				default:
				}
			})
			s.mu.Lock()
			s.ghLoginCancel = nil
			s.ghLoginCode = ""
			if err != nil {
				s.ghLoginStatus = "Login failed or expired. Please try again."
			} else if !storeCredential("GitHub", tok) {
				s.ghLoginStatus = "Could not save your GitHub login."
			} else {
				s.ghLoginUser = user
				s.ghLoginStatus = "Connected as @" + user
			}
			s.mu.Unlock()
		}()
		s.mu.Unlock()
		var code string
		select {
		case code = <-codeCh:
		case <-time.After(8 * time.Second):
		}
		s.mu.Lock()
		writeJSON(w, map[string]any{
			"code":      code,
			"status":    s.ghLoginStatus,
			"pending":   s.ghLoginCancel != nil,
			"connected": loadCredential("GitHub") != "",
		})

	case "github/status":
		writeJSON(w, map[string]any{
			"connected": loadCredential("GitHub") != "",
			"user":      s.ghLoginUser,
			"code":      s.ghLoginCode,
			"status":    s.ghLoginStatus,
			"pending":   s.ghLoginCancel != nil,
		})

	case "github/disconnect":
		if s.ghLoginCancel != nil {
			s.ghLoginCancel()
			s.ghLoginCancel = nil
		}
		storeCredential("GitHub", "")
		s.ghLoginCode = ""
		s.ghLoginUser = ""
		s.ghLoginStatus = ""
		writeJSON(w, map[string]any{"connected": false})

	case "publish":
		if selected < 0 {
			writeJSON(w, map[string]any{"error": "Open a game first."})
			return
		}
		ghTok := loadCredential("GitHub")
		if ghTok == "" {
			writeJSON(w, map[string]any{"error": "Connect your GitHub account in Settings first to share games online."})
			return
		}
		idx := selected
		proj := library[idx]
		ws := projectWorkspace(proj.Name)
		if proj.Remote.Repo == "" {
			proj.Remote.Repo = repoSlug(proj.Name)
			library[idx].Remote = proj.Remote
			_ = save(path, library)
		}
		p := publisher{token: ghTok}
		s.mu.Unlock()
		owner, err := p.owner()
		if err == nil {
			err = p.push(owner, proj.Remote, ws, proj.current(), func(next Remote) error {
				s.mu.Lock()
				defer s.mu.Unlock()
				if idx < len(library) {
					library[idx].Remote = next
					return save(path, library)
				}
				return nil
			})
		}
		s.mu.Lock()
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		repoName := proj.Remote.Repo
		sameProj := idx < len(library) && library[idx].Name == proj.Name
		if sameProj {
			repoName = library[idx].Remote.Repo
		}
		liveURL := "https://" + owner + ".github.io/" + repoName + "/"
		repoURL := "https://github.com/" + owner + "/" + repoName
		if sameProj {
			s.chatLog[idx] = append(s.chatLog[idx], chatMessage{
				Role:     "assistant",
				Markdown: fmt.Sprintf("Published **%s**! Your game will be live in about 1 minute at:\n\n%s\n\nSource & Pages pipeline: %s", proj.Name, liveURL, repoURL),
			})
		}
		writeJSON(w, map[string]any{"url": liveURL, "repo": repoURL, "message": "Published! Live at " + liveURL})

	case "update":
		fresh := r.URL.Query().Get("fresh") == "1"
		updateMu.Lock()
		info := updateState
		updateMu.Unlock()
		if fresh || info.Current == "" {
			s.mu.Unlock()
			info = checkForUpdate()
			s.mu.Lock()
		}
		writeJSON(w, info)

	case "update/apply":
		s.mu.Unlock()
		info := applySelfUpdate()
		s.mu.Lock()
		writeJSON(w, info)
		if info.Applied {
			if exePath, err := os.Executable(); err == nil {
				go func() {
					time.Sleep(400 * time.Millisecond)
					s.requestRestart(exePath)
				}()
			}
		}

	default:
		http.NotFound(w, r)
	}
}
