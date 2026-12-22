//go:build darwin || windows

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var library []Project
var path string
var selected = -1
var recorder mic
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
