//go:build windows || darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	runtime.LockOSThread()
	if initLibrary() != nil {
		showStartupError("Could not read games.json. Your games have been left untouched.")
		return
	}
	var restartExe string
	defer func() {
		memories.close()
		if restartExe != "" {
			_ = startExecutable(restartExe)
		}
	}()
	if runtime.GOOS == "windows" {
		cleanupOldExecutable()
		go ensureBundledRuntime()
		go checkForUpdate()
	}
	srv, err := newStudioServer()
	if err != nil {
		showStartupError("Could not start Atoe Studio.")
		return
	}
	defer srv.stop()
	launchStudioWindow(srv)
	srv.mu.Lock()
	restartExe = srv.restartPath
	srv.mu.Unlock()
}

func openStudioInBrowser(srv *studioServer) {
	if !openURL(srv.url) {
		showStartupError("Could not open Atoe Studio in a browser.")
		return
	}
	srv.waitUntilClosed(nil)
}

func launchStudioWindow(srv *studioServer) {
	url := srv.url
	browser := findAppBrowser()
	if browser == "" {
		openStudioInBrowser(srv)
		return
	}
	profileDir := filepath.Join(os.TempDir(), "atoe-ui-profile")
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		profileDir = filepath.Join(cacheDir, "Atoe", "ui-profile")
	}
	_ = os.MkdirAll(profileDir, 0700)
	cmd := exec.Command(browser,
		"--app="+url,
		"--user-data-dir="+profileDir,
		"--start-maximized",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-mode",
		"--disable-session-crashed-bubble",
		"--hide-crash-restore-bubble",
	)
	if err := cmd.Start(); err != nil {
		openStudioInBrowser(srv)
		return
	}
	procDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(procDone)
	}()
	srv.waitUntilClosed(procDone)
}
