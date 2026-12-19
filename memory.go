package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

//go:embed guidance/memory.md
var memoryRules string

// Only these game concepts can cross the boundary from a model suggestion
// to long-lived memory. No transcript excerpts or generated instructions.
var concepts = map[string][]string{
	"theme":           {"space", "ocean", "jungle", "city", "snow", "desert", "fantasy", "racing", "dinosaurs", "robots", "pirates", "animals"},
	"style":           {"realistic", "cartoon", "low-poly", "pixel art", "comic"},
	"pace":            {"relaxed", "fast", "balanced"},
	"difficulty":      {"easy", "medium", "hard"},
	"favoriteColor":   {"red", "orange", "yellow", "green", "blue", "purple", "pink", "black", "white", "cyan", "gold", "silver"},
	"favoriteShape":   {"ball", "ship", "cube"},
	"poepsikSidekick": {"dog", "mouse", "cat", "robot", "duck", "dinosaur", "parrot", "dragon"},
	"poepsikVehicle":  {"rocket", "skateboard", "car", "submarine", "plane", "boat", "bike"},
	"poepsikPower":    {"flying", "jumping", "speed", "invisibility", "teleportation"},
}

type facts map[string]string

func suggestions(raw json.RawMessage) facts {
	var proposed facts
	if json.Unmarshal(raw, &proposed) != nil || len(proposed) > 3 {
		return nil
	}
	for k, v := range proposed {
		if _, ok := concepts[k]; !ok || (!slices.Contains(concepts[k], v) && v != "forget") {
			return nil
		}
	}
	return proposed
}

type projectNotes struct {
	Choices  facts `json:"choices"`
	Previous *Game `json:"previous,omitempty"`
}
type sharedNotes struct {
	Explicit facts `json:"explicit"`
	Repeated facts `json:"repeated"`
}
type memoryJob struct {
	index    int
	notes    projectNotes
	proposed facts
	reply    chan string
}
type memoryStore struct {
	dir    string
	jobs   chan memoryJob
	done   chan struct{}
	failed atomic.Bool
}

var memories *memoryStore

// The library is append-only. A numeric slot avoids putting player-supplied
// names into paths, prompts, and cross-project summaries.
func notesFor(p Project) projectNotes {
	n := projectNotes{Choices: facts{}}
	g := p.current()
	if len(p.History) > 1 {
		prev := p.History[len(p.History)-2]
		n.Previous = &prev
	}
	if g.Shape != starter.Shape {
		n.Choices["Shape"] = g.Shape
	}
	if g.Player != starter.Player {
		n.Choices["Player"] = strings.ToLower(g.Player)
	}
	if g.Sky != starter.Sky {
		n.Choices["Sky"] = strings.ToLower(g.Sky)
	}
	if g.Obstacle != starter.Obstacle {
		n.Choices["Obstacle"] = strings.ToLower(g.Obstacle)
	}
	if g.Speed != starter.Speed {
		n.Choices["Speed"] = fmt.Sprint(g.Speed)
	}
	if g.Lanes != starter.Lanes {
		n.Choices["Lanes"] = fmt.Sprint(g.Lanes)
	}
	if g.Spacing != starter.Spacing {
		n.Choices["Spacing"] = fmt.Sprint(g.Spacing)
	}
	return n
}

// One vote per game. Undo and corrections replace votes rather than
// accumulating evidence from retries or repeated openings.
func commonChoices(projects map[int]projectNotes) facts {
	votes := map[string]map[string]int{}
	for _, p := range projects {
		for k, v := range p.Choices {
			if votes[k] == nil {
				votes[k] = map[string]int{}
			}
			votes[k][v]++
		}
	}
	out := facts{}
	for k, values := range votes {
		total := 0
		for _, n := range values {
			total += n
		}
		for v, n := range values {
			if n >= 2 && n > total/2 {
				out[k] = v
			}
		}
	}
	return out
}
func atomicNotes(path string, v any) error {
	data, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	data = append(data, '\n')
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".memory-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func readShared(path string) (facts, error) {
	f, e := os.Open(path)
	if os.IsNotExist(e) {
		return facts{}, nil
	}
	if e != nil {
		return nil, e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 16385))
	var n sharedNotes
	if e != nil || len(data) > 16384 || json.Unmarshal(data, &n) != nil || n.Explicit == nil {
		return nil, errors.New("invalid shared memory")
	}
	for k, v := range n.Explicit {
		if !slices.Contains(concepts[k], v) {
			return nil, errors.New("unknown memory value")
		}
	}
	return n.Explicit, nil
}
func startMemory(dir string, ps []Project) *memoryStore {
	m := &memoryStore{dir: dir, jobs: make(chan memoryJob, 16), done: make(chan struct{})}
	initial := map[int]projectNotes{}
	for i, p := range ps {
		initial[i] = notesFor(p)
	}
	go m.run(initial)
	return m
}
func (m *memoryStore) run(projects map[int]projectNotes) {
	defer close(m.done)
	sharedPath := filepath.Join(m.dir, "shared.json")
	localDir := filepath.Join(m.dir, "projects")
	explicit, err := readShared(sharedPath)
	if err != nil {
		explicit = facts{}
	}
	// Preserve damaged or manually edited files for inspection.
	if err != nil || os.MkdirAll(localDir, 0700) != nil {
		m.failed.Store(true)
	}
	writeProject := func(i int) {
		if !m.failed.Load() && atomicNotes(filepath.Join(localDir, fmt.Sprintf("%04d.json", i+1)), projects[i]) != nil {
			m.failed.Store(true)
		}
	}
	shared := sharedNotes{Explicit: explicit}
	consolidate := func() {
		shared.Repeated = commonChoices(projects)
		if !m.failed.Load() && atomicNotes(sharedPath, shared) != nil {
			m.failed.Store(true)
		}
	}
	for i := range projects {
		writeProject(i)
	}
	consolidate()
	for job := range m.jobs {
		if job.reply != nil {
			b, _ := json.Marshal(object{"shared": shared, "project": projects[job.index]})
			job.reply <- string(b)
			continue
		}
		projects[job.index] = job.notes
		writeProject(job.index)
		if !m.failed.Load() {
			for k, v := range job.proposed {
				if v == "forget" {
					delete(explicit, k)
				} else {
					explicit[k] = v
				}
			}
		}
		consolidate()
	}
}
func (m *memoryStore) review(i int, p Project, raw json.RawMessage) {
	if m != nil {
		m.jobs <- memoryJob{index: i, notes: notesFor(p), proposed: suggestions(raw)}
	}
}
func (m *memoryStore) context(i int) string {
	if m == nil {
		return "{}"
	}
	reply := make(chan string, 1)
	m.jobs <- memoryJob{index: i, reply: reply}
	return <-reply
}
func (m *memoryStore) close() {
	if m != nil {
		close(m.jobs)
		<-m.done
	}
}
func memoryPrompt(context string) string {
	vocabulary, _ := json.Marshal(concepts)
	return memoryRules + "\nAllowed vocabulary: " + string(vocabulary) + "\nValidated local hints: " + context + "\n"
}
