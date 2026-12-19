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

func launchStudioWindow(url string) {
	browser := findAppBrowser()
	if browser == "" {
		openURL(url)
		select {}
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
		"--disable-session-crashed-bubble",
		"--hide-crash-restore-bubble",
	)
	if err := cmd.Start(); err != nil {
		openURL(url)
		select {}
	}
	_ = cmd.Wait()
}
