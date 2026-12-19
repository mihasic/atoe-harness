//go:build darwin || windows

package main

import (
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed ui/* branding/poepsik.png
var uiAssets embed.FS

type chatMessage struct {
	Role     string `json:"role"`
	Markdown string `json:"markdown"`
}

type studioServer struct {
	mu          sync.Mutex
	url         string
	stop        func()
	chatLog     map[int][]chatMessage
	previewStop func()
	micActive   bool
}

func newStudioServer() (*studioServer, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	token := rand.Text()
	s := &studioServer{
		chatLog: map[int][]chatMessage{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != ln.Addr().String() {
			http.NotFound(w, r)
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" || p == "index.html" {
			b, _ := uiAssets.ReadFile("ui/index.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-Atoe-Token", token)
			w.Write(bytesReplaceToken(b, token))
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
		case "poepsik.png":
			w.Header().Set("Content-Type", "image/png")
			b, _ := uiAssets.ReadFile("branding/poepsik.png")
			w.Write(b)
		default:
			if strings.HasPrefix(p, "api/") {
				if r.Header.Get("X-Atoe-Token") != token {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				s.handleAPI(w, r, strings.TrimPrefix(p, "api/"))
				return
			}
			http.NotFound(w, r)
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
		s.mu.Unlock()
		srv.Close()
	}
	return s, nil
}

func bytesReplaceToken(b []byte, token string) []byte {
	return []byte(strings.ReplaceAll(string(b), "__ATOE_TOKEN__", token))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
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
	if selected >= 0 {
		msgs = s.chatLog[selected]
		if len(msgs) == 0 {
			msgs = []chatMessage{{
				Role:     "assistant",
				Markdown: fmt.Sprintf("### %s\nTell me how you want to change your game — type or press **Talk** in Russian, Dutch, Ukrainian, or English!\n\n- **Colors**: sky, player, obstacles\n- **Shape**: `ship`, `ball`, or `cube`\n- **Gameplay**: speed (`4–30`), lanes (`3–9`), spacing (`6–20`)", library[selected].Name),
			}}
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
		"projects":         projs,
		"selected":         selected,
		"messages":         msgs,
		"pendingChoice":    choiceView,
		"hasOpenRouterKey": loadCredential("OpenRouter") != "",
		"githubConnected":  loadCredential("GitHub") != "",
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

	switch ep {
	case "state":
		writeJSON(w, s.statePayload())

	case "projects":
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

	case "undo":
		if selected >= 0 && len(library[selected].History) > 1 {
			library[selected].History = library[selected].History[:len(library[selected].History)-1]
			pending = nil
			_ = save(path, library)
			s.chatLog[selected] = append(s.chatLog[selected], chatMessage{
				Role:     "assistant",
				Markdown: "Undid the last change.",
			})
		}
		writeJSON(w, s.statePayload())

	case "play":
		if selected < 0 {
			writeJSON(w, map[string]any{"error": "No game selected."})
			return
		}
		if s.previewStop != nil {
			s.previewStop()
			s.previewStop = nil
		}
		url, stop, err := preview(library[selected].current())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		s.previewStop = stop
		writeJSON(w, map[string]any{"url": url})

	case "chat":
		var req struct{ Text string }
		_ = json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req)
		text := strings.TrimSpace(req.Text)
		if selected < 0 || text == "" {
			writeJSON(w, s.statePayload())
			return
		}
		key := loadCredential("OpenRouter")
		if key == "" {
			s.chatLog[selected] = append(s.chatLog[selected],
				chatMessage{Role: "user", Markdown: text},
				chatMessage{Role: "assistant", Markdown: "Add your **OpenRouter key** in **Settings** first so I can edit your game."},
			)
			writeJSON(w, s.statePayload())
			return
		}
		apiKey = key
		s.chatLog[selected] = append(s.chatLog[selected], chatMessage{Role: "user", Markdown: text})
		cur := library[selected].current()
		hints := memories.context(selected)

		s.mu.Unlock()
		proposal, q, err := editWithMemory(cur, text, hints)
		s.mu.Lock()

		if err != nil {
			msg := "I couldn't apply that change. Try describing a color, shape, speed, or lane count."
			if err == ignoredIdea {
				msg = "I didn't catch a game idea there. Try again!"
			}
			s.chatLog[selected] = append(s.chatLog[selected], chatMessage{Role: "assistant", Markdown: msg})
		} else if q != nil {
			pending = q
			s.chatLog[selected] = append(s.chatLog[selected], chatMessage{
				Role:     "assistant",
				Markdown: fmt.Sprintf("**%s**\n\nPick an option below, or let me decide!", q.prompt),
			})
		} else {
			library[selected] = library[selected].add(proposal.Game)
			_ = save(path, library)
			s.chatLog[selected] = append(s.chatLog[selected], chatMessage{
				Role:     "assistant",
				Markdown: formatGameMarkdown(proposal.Game, cur),
			})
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
			WavBase64 string `json:"wavBase64"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&req)
		wav, err := base64.StdEncoding.DecodeString(req.WavBase64)
		if err != nil || len(wav) <= 44 {
			writeJSON(w, map[string]any{"error": "No audio captured from microphone."})
			return
		}
		key := loadCredential("OpenRouter")
		if key == "" {
			writeJSON(w, map[string]any{"error": "Add your OpenRouter key in Settings to use voice."})
			return
		}
		apiKey = key
		s.mu.Unlock()
		text, err := translateWAV(wav)
		s.mu.Lock()
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"text": text})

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
		key := loadCredential("OpenRouter")
		if key == "" {
			writeJSON(w, map[string]any{"error": "Add your OpenRouter key in Settings to use voice."})
			return
		}
		apiKey = key
		s.mu.Unlock()
		text, err := translate(pcm)
		s.mu.Lock()
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"text": text})

	case "settings/openrouter":
		if r.Method == "GET" {
			writeJSON(w, map[string]any{"key": loadCredential("OpenRouter")})
			return
		}
		var req struct{ Key string }
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		val := strings.TrimSpace(req.Key)
		if val != "" && !keyPattern.MatchString(val) {
			writeJSON(w, map[string]any{"error": "Incomplete OpenRouter key."})
			return
		}
		if !storeCredential("OpenRouter", val) {
			writeJSON(w, map[string]any{"error": "Unable to save key in secure storage."})
			return
		}
		apiKey = val
		writeJSON(w, map[string]any{"ok": true, "hasOpenRouterKey": val != ""})

	case "update":
		updateMu.Lock()
		info := updateState
		updateMu.Unlock()
		if info.Current == "" {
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

	default:
		http.NotFound(w, r)
	}
}
