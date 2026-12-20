package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	if compareVersions("0.2", "0.1") <= 0 {
		t.Fatal("expected 0.2 > 0.1")
	}
	if compareVersions("v0.1", "0.1") != 0 {
		t.Fatal("expected v0.1 == 0.1")
	}
	if compareVersions("0.1", "0.2") >= 0 {
		t.Fatal("expected 0.1 < 0.2")
	}
	if compareVersions("1.0", "0.9") <= 0 {
		t.Fatal("expected 1.0 > 0.9")
	}
}

func TestCheckAndApplyUpdate(t *testing.T) {
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w, _ := zw.Create("Atoe.exe")
	w.Write([]byte("new-atoe-binary"))
	zw.Close()
	zipBytes := zipBuf.Bytes()
	sum := sha256.Sum256(zipBytes)
	shaLine := hex.EncodeToString(sum[:]) + "  Atoe-Windows-x64.zip\n"

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v9.9",
				"assets": []map[string]any{
					{"name": "Atoe-Windows-x64.zip", "browser_download_url": srv.URL + "/app.zip"},
					{"name": "Atoe-Windows-x64.zip.sha256", "browser_download_url": srv.URL + "/app.zip.sha256"},
				},
			})
		case "/app.zip":
			w.Write(zipBytes)
		case "/app.zip.sha256":
			w.Write([]byte(shaLine))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldURL := updateAPIURL
	updateAPIURL = srv.URL + "/latest"
	defer func() { updateAPIURL = oldURL }()

	info := checkForUpdate()
	if !info.Available || info.Latest != "9.9" {
		t.Fatalf("expected update 9.9 available, got %+v", info)
	}

	exePath := filepath.Join(t.TempDir(), "Atoe.exe")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdateToPath(exePath, info); err != nil {
		t.Fatalf("applyUpdateToPath failed: %v", err)
	}
	got, err := os.ReadFile(exePath)
	if err != nil || string(got) != "new-atoe-binary" {
		t.Fatalf("got %q, err=%v", string(got), err)
	}
	oldGot, err := os.ReadFile(exePath + ".old")
	if err != nil || string(oldGot) != "old-binary" {
		t.Fatalf("expected .old backup, got %q, err=%v", string(oldGot), err)
	}
}

func TestRequestRestartUnblocksWaitUntilClosed(t *testing.T) {
	srv := &studioServer{quitCh: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		srv.waitUntilClosed(nil)
		close(done)
	}()

	srv.requestRestart("/tmp/Atoe.exe")
	srv.requestRestart("/tmp/Atoe-ignored.exe")

	<-done
	if srv.restartPath != "/tmp/Atoe.exe" {
		t.Fatalf("expected restartPath /tmp/Atoe.exe, got %q", srv.restartPath)
	}
}
