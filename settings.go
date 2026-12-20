//go:build darwin || windows

package main

import (
	"regexp"
	"time"
)

// Public OAuth app identifier. Device authorization never uses a client secret.
const githubClientID = "Ov23libavOxdVnGf5Vpc"

var keyPattern = regexp.MustCompile(`^sk-or-v1-[a-zA-Z0-9_-]{64}$`)
var keyDirty bool
var fillingKey bool
var keyTimer *time.Timer
var keyGeneration uint64
var linked bool

func fillKey(value string) {
	fillingKey = true
	label(secret, value)
	fillingKey = false
	keyDirty = false
}
func keyEdited() {
	if !preferences || fillingKey {
		return
	}
	keyDirty = true
	keyGeneration++
	version := keyGeneration
	if keyTimer != nil {
		keyTimer.Stop()
	}
	label(keyNote, "Checking key…")
	keyTimer = time.AfterFunc(700*time.Millisecond, func() {
		onUI(func() {
			if preferences && version == keyGeneration {
				flushKey()
			}
		})
	})
}
func flushKey() {
	if !preferences || !keyDirty {
		return
	}
	keyGeneration++
	if keyTimer != nil {
		keyTimer.Stop()
	}
	value := read(secret)
	if value != "" && !keyPattern.MatchString(value) {
		label(keyNote, "Incomplete key. Previous setting kept.")
		return
	}
	if !storeCredential("OpenRouter", value) {
		label(keyNote, "Unable to save. Check secure storage.")
		return
	}
	keyDirty = false
	setAPIKey("")
	if value == "" {
		label(keyNote, "Key removed.")
	} else {
		label(keyNote, "Saved on this device.")
	}
}
func loginLabel() {
	if linked {
		label(connect, "Sign out of GitHub")
	} else {
		label(connect, "Log in with GitHub")
	}
}
