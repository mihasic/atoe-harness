package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

//go:embed game/*
var assets embed.FS

type Game struct {
	Sky, Player, Obstacle, Shape string
	Speed, Lanes, Spacing        int
}

var starter = Game{"#16132e", "#44ffdf", "#ff4670", "ship", 12, 5, 10}
var color = regexp.MustCompile("^#[a-fA-F0-9]{6}$")

func (g Game) valid() bool {
	return color.MatchString(g.Sky) && color.MatchString(g.Player) && color.MatchString(g.Obstacle) &&
		(g.Shape == "ship" || g.Shape == "cube" || g.Shape == "ball") && g.Speed >= 4 && g.Speed <= 30 && g.Lanes >= 3 && g.Lanes <= 9 && g.Spacing >= 6 && g.Spacing <= 20
}

type Project struct {
	Name    string
	History []Game
	Remote  Remote
}

func (p Project) current() Game { return p.History[len(p.History)-1] }
func (p Project) add(g Game) Project {
	h := append(p.History, g)
	if len(h) > 21 {
		h = h[len(h)-21:]
	}
	p.History = h
	return p
}
func load(path string) ([]Project, error) {
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return []Project{}, nil
	}
	if e != nil {
		return nil, e
	}
	var ps []Project
	if json.Unmarshal(b, &ps) != nil || len(ps) == 0 {
		return nil, errors.New("bad library")
	}
	for _, p := range ps {
		if len(p.History) == 0 {
			return nil, errors.New("missing version")
		}
		for _, g := range p.History {
			if !g.valid() {
				return nil, errors.New("invalid game")
			}
		}
	}
	return ps, nil
}
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func isSkippedWorkspaceDir(name string) bool {
	switch name {
	case ".git", ".atoe", "node_modules", "dist", "build":
		return true
	}
	return false
}

func hasBuildScript(ws string) bool {
	pkgBytes, err := os.ReadFile(filepath.Join(ws, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	return json.Unmarshal(pkgBytes, &pkg) == nil && pkg.Scripts["build"] != ""
}

func save(path string, ps []Project) error {
	b, e := json.Marshal(ps)
	if e != nil {
		return e
	}
	return writeFileAtomic(path, b, 0600)
}

var route = regexp.MustCompile(`^([[:alnum:]_-]+/)*[[:alnum:]_-]+/?$`)

func preview(g Game) (string, func(), error) {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return "", nil, e
	}
	root := "/" + rand.Text() + "/"
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Host != ln.Addr().String() || !strings.HasPrefix(r.URL.Path, root) {
			http.NotFound(w, r)
			return
		}
		file := strings.TrimPrefix(r.URL.Path, root)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if file == "" || (strings.Contains(r.Header.Get("Accept"), "text/html") && route.MatchString(file)) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			page, _ := assets.ReadFile("game/index.html")
			w.Write(bytes.Replace(page, []byte("<html lang=\"en\">"), []byte(`<html lang="en"><base href="`+root+`">`), 1))
			return
		}
		switch file {
		case "settings.json":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(g)
			return
		case "game.js", "controls.js", "three.core.js", "three.module.js":
			w.Header().Set("Content-Type", "text/javascript")
		case "style.css":
			w.Header().Set("Content-Type", "text/css")
		default:
			http.NotFound(w, r)
			return
		}
		f, err := assets.Open("game/" + file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		io.Copy(w, f)
	})}
	go server.Serve(ln)
	return "http://" + ln.Addr().String() + root, func() { server.Close() }, nil
}

type object = map[string]any

var (
	apiKeyMu sync.RWMutex
	apiKey   string
)

func getAPIKey() string {
	apiKeyMu.RLock()
	defer apiKeyMu.RUnlock()
	return apiKey
}

func setAPIKey(k string) {
	apiKeyMu.Lock()
	apiKey = k
	apiKeyMu.Unlock()
}

var client = &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func post(ctx context.Context, endpoint string, body object, out any) error {
	if runExpired(ctx) {
		return ctx.Err()
	}
	key := getAPIKey()
	if key == "" {
		return errors.New("missing key")
	}
	b, e := json.Marshal(body)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://openrouter.ai/api/v1/"+endpoint, bytes.NewReader(b))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, e := client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return errors.New("provider error (" + res.Status + "): " + strings.TrimSpace(string(msg)))
	}
	return json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(out)
}
func chatComplete(ctx context.Context, model string, maxTokens int, messages []object, extra object) (string, error) {
	body := object{
		"model":      model,
		"max_tokens": maxTokens,
		"messages":   messages,
	}
	for k, v := range extra {
		body[k] = v
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := post(ctx, "chat/completions", body, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("empty model response")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

func change(g Game, idea string) (Game, error) {
	next, _, err := editWithMemory(g, idea, "{}")
	return next.Game, err
}
func editWithMemory(g Game, idea, hints string) (editProposal, *question, error) {
	return editWithMemoryContext(context.Background(), g, idea, hints)
}

func editWithMemoryContext(ctx context.Context, g Game, idea, hints string) (editProposal, *question, error) {
	idea = cleanIdea(idea)
	if idea == "" {
		return editProposal{Game: g}, nil, ignoredIdea
	}
	current, _ := json.Marshal(g)
	content, err := chatComplete(ctx, "deepseek/deepseek-v4.1-flash", 1600, []object{
		{"role": "system", "content": instructions + memoryPrompt(hints) + "Active task: game settings and memory review only. No coding tools. Edit this 3D dodge game using mixed Russian, Dutch, Ukrainian or English. Return ONLY complete JSON with the same game keys plus optional Memory or Choice, retaining unrelated fields. Sky, Player, Obstacle are #rrggbb. Shape ship|ball|cube. Integers Speed 4..30, Lanes 3..9, Spacing 6..20. If impossible return unchanged. Current: " + string(current)},
		{"role": "user", "content": idea},
	}, object{"response_format": object{"type": "json_object"}})
	if err != nil {
		return editProposal{Game: g}, nil, err
	}
	var next editProposal
	if json.Unmarshal([]byte(content), &next) != nil || !next.valid() {
		return editProposal{Game: g}, nil, errors.New("invalid edit")
	}
	if next.Choice != nil {
		q, e := next.Choice.resolve(g)
		return editProposal{Game: g}, q, e
	}
	return next, nil, nil
}
func wave(pcm []byte) []byte {
	var b bytes.Buffer
	write := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	write(uint32(36 + len(pcm)))
	b.WriteString("WAVEfmt ")
	write(uint32(16))
	write([]uint16{1, 1})
	write([]uint32{16000, 32000})
	write([]uint16{2, 16})
	b.WriteString("data")
	write(uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}
func translate(pcm []byte) (string, error) {
	return translateWAV(wave(pcm))
}

const (
	sttPrimaryModel  = "elevenlabs/scribe-v2"
	sttFallbackModel = "openai/whisper-large-v3-turbo"
)

func transcribeWithModel(key, model string, wav []byte) (string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("model", model)
	if strings.HasPrefix(model, "openai/whisper") {
		_ = mw.WriteField("task", "transcribe")
	}
	part, err := mw.CreateFormFile("file", "audio.wav")
	if err != nil {
		return "", err
	}
	if _, err := part.Write(wav); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", "https://openrouter.ai/api/v1/audio/transcriptions", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return "", errors.New("provider error (" + res.Status + "): " + strings.TrimSpace(string(msg)))
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(&out); err != nil {
		return "", err
	}
	return out.Text, nil
}

func translateWAV(wav []byte) (string, error) {
	if len(wav) <= 44 {
		return "", errors.New("no audio recorded")
	}
	key := getAPIKey()
	if key == "" {
		return "", errors.New("missing key")
	}
	raw, err := transcribeWithModel(key, sttPrimaryModel, wav)
	if err != nil {
		raw, err = transcribeWithModel(key, sttFallbackModel, wav)
		if err != nil {
			return "", err
		}
	}
	text := cleanIdea(stripTranscriptArtifacts(raw))
	if text == "" {
		return "", ignoredIdea
	}
	return text, nil
}
