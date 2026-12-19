//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

func findAppBrowser() string {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, p := range candidates {
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func launchStudioWindow(srv *studioServer) {
	url := srv.url
	browser := findAppBrowser()
	if browser == "" {
		openURL(url)
		srv.waitUntilClosed(nil)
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
		openURL(url)
		srv.waitUntilClosed(nil)
		return
	}
	procDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(procDone)
	}()
	srv.waitUntilClosed(procDone)
}
