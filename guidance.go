package main

import (
	"embed"
	"strings"
)

//go:embed guidance/*.md pages.yml
var policy embed.FS

func guidance() string {
	var b strings.Builder
	for _, file := range []string{"harness", "game-design", "threejs", "publication", "choices", "playwright"} {
		data, err := policy.ReadFile("guidance/" + file + ".md")
		if err != nil {
			panic(err)
		}
		b.Write(data)
		b.WriteString("\n")
	}
	return b.String()
}

//go:embed guidance/child-safety.md
var childSafety string

//go:embed guidance/poepsik.md
var poepsik string

var speechInstructions = childSafety + "\n" + poepsik
var instructions = speechInstructions + "\n" + guidance()
