package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed VERSION
var rawVersion string

const updateRepo = "mihasic/atoe-harness"

type updateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Applied   bool   `json:"applied"`
	AssetURL  string `json:"-"`
	SHAURL    string `json:"-"`
	Error     string `json:"error,omitempty"`
}

var (
	updateMu     sync.Mutex
	updateState  updateInfo
	updateClient = &http.Client{Timeout: 60 * time.Second}
	updateAPIURL = "https://api.github.com/repos/" + updateRepo + "/releases/latest"
	startExecutable = func(exePath string) error {
		cmd := exec.Command(exePath, os.Args[1:]...)
		cmd.Dir = filepath.Dir(exePath)
		return cmd.Start()
	}
)

func appVersion() string {
	return strings.TrimSpace(rawVersion)
}

func cleanupOldExecutable() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ".old")
}

func compareVersions(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	return 0
}

func checkForUpdate() updateInfo {
	cur := appVersion()
	info := updateInfo{Current: cur, Latest: cur}

	req, err := http.NewRequest("GET", updateAPIURL, nil)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Atoe/"+cur)

	res, err := updateClient.Do(req)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		info.Error = "release check unavailable"
		return info
	}

	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 512<<10)).Decode(&rel); err != nil {
		info.Error = err.Error()
		return info
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	info.Latest = latest
	for _, a := range rel.Assets {
		switch a.Name {
		case "Atoe-Windows-x64.zip":
			info.AssetURL = a.BrowserDownloadURL
		case "Atoe-Windows-x64.zip.sha256":
			info.SHAURL = a.BrowserDownloadURL
		}
	}
	if compareVersions(latest, cur) > 0 && info.AssetURL != "" {
		info.Available = true
	}

	updateMu.Lock()
	updateState = info
	updateMu.Unlock()
	return info
}

func downloadBytes(url string, limit int64) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Atoe/"+appVersion())
	res, err := updateClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("download failed")
	}
	return io.ReadAll(io.LimitReader(res.Body, limit))
}

func applyUpdateToPath(exePath string, info updateInfo) error {
	if !info.Available || info.AssetURL == "" {
		return errors.New("no update available")
	}
	zipBytes, err := downloadBytes(info.AssetURL, 200<<20)
	if err != nil {
		return err
	}
	if info.SHAURL != "" {
		shaBytes, err := downloadBytes(info.SHAURL, 4096)
		if err != nil {
			return err
		}
		fields := strings.Fields(string(shaBytes))
		if len(fields) == 0 {
			return errors.New("invalid checksum file")
		}
		sum := sha256.Sum256(zipBytes)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), fields[0]) {
			return errors.New("update checksum mismatch")
		}
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return err
	}
	var newExe []byte
	for _, f := range zr.File {
		if strings.EqualFold(filepath.Base(f.Name), "Atoe.exe") {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			newExe, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			break
		}
	}
	if len(newExe) == 0 {
		return errors.New("Atoe.exe not found in update archive")
	}

	tmpPath := exePath + ".new"
	oldPath := exePath + ".old"
	if err := os.WriteFile(tmpPath, newExe, 0700); err != nil {
		return err
	}
	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, exePath); err != nil {
		_ = os.Rename(oldPath, exePath)
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func applySelfUpdate() updateInfo {
	updateMu.Lock()
	info := updateState
	updateMu.Unlock()

	if runtime.GOOS != "windows" {
		info.Error = "self-update is only supported on Windows"
		return info
	}
	if !info.Available {
		info = checkForUpdate()
	}
	if !info.Available {
		return info
	}
	exePath, err := os.Executable()
	if err != nil {
		info.Error = err.Error()
		return info
	}
	if err := applyUpdateToPath(exePath, info); err != nil {
		info.Error = err.Error()
		return info
	}
	info.Applied = true
	info.Available = false
	updateMu.Lock()
	updateState = info
	updateMu.Unlock()
	return info
}
