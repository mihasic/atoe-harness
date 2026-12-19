//go:build darwin || windows

package main

import (
	"strings"
	"testing"
)

func TestSettings(t *testing.T) {
	if !clientPattern.MatchString(githubClientID) {
		t.Fatal("missing public app ID")
	}
	key := "sk-or-v1-" + strings.Repeat("a", 64)
	if !keyPattern.MatchString(key) {
		t.Fatal("complete key rejected")
	}
	for _, bad := range []string{key[:len(key)-1], key + "x", "invalid", key + "\nsecret"} {
		if keyPattern.MatchString(bad) {
			t.Fatal("invalid replacement accepted")
		}
	}
	preferences = true
	defer func() { preferences = false }()
	if !visible(eye) || !visible(secret) || !visible(connect) || visible(publish) {
		t.Fatal("settings controls")
	}
}
