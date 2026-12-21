//go:build darwin || windows

package main

import "regexp"

// Public OAuth app identifier. Device authorization never uses a client secret.
const githubClientID = "Ov23libavOxdVnGf5Vpc"

var keyPattern = regexp.MustCompile(`^sk-or-v1-[a-zA-Z0-9_-]{64}$`)
