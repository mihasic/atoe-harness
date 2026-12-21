//go:build darwin || windows

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	previous = 101 + iota
	nextGame
	create
	play
	talk
	idea
	apply
	undo
	status
	secret
	eye
	keyNote
	title
	settings
	cancel
	keyHint
	connect
	githubHint
	publish
	exitGame
	chat
	slot0
	slot1
	slot2
	slot3
	mascot
	mascotSmall
	optionA
	optionB
	delegateChoice
	skipChoice
	done = 0x8001
)

var library []Project
var path string
var selected = -1
var page int
var recorder mic
var preferences bool
var pending *question

func newName(ps []Project) string {
	names := []string{"Star Sprint", "Moon Dash", "Rocket Rush", "Cosmic Cat", "Sky Surfer", "Ice Comet", "Sun Racer", "Candy Orbit", "Dino Drift"}
	used := map[string]bool{}
	for _, p := range ps {
		used[strings.ToLower(p.Name)] = true
	}
	for i := len(ps); ; i++ {
		n := names[i%len(names)]
		if i >= len(names) {
			n += " " + strconv.Itoa(i/len(names)+1)
		}
		if !used[strings.ToLower(n)] {
			return n
		}
	}
}
func visible(id int) bool {
	if id == settings || id == status {
		return true
	}
	if preferences {
		return id == secret || id == eye || id == keyNote || id >= keyHint && id <= githubHint
	}
	if selected < 0 {
		if id == mascot {
			return len(library) == 0
		}
		if id == mascotSmall {
			return len(library) > 0
		}
		if id >= slot0 && id <= slot3 {
			return page+id-slot0 < len(library)
		}
		return id == title || id == create || id == previous && page > 0 || id == nextGame && page+4 < len(library)
	}
	if pending != nil {
		return id == exitGame || id == title || id == chat || id == talk || id == play || id >= optionA && id <= skipChoice
	}
	return id == exitGame || id == title || id == chat || id == publish || id >= play && id <= undo || id == cancel && recorder.handle != 0
}
func initLibrary() error {
	os.Unsetenv("OPENROUTER_API_KEY")
	dir, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	path = filepath.Join(dir, "Atoe", "games.json")
	library, e = load(path)
	if e == nil {
		memories = startMemory(filepath.Join(filepath.Dir(path), "memory"), library)
	}
	return e
}
