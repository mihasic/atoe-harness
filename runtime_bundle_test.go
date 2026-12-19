package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func makeTestNodeZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInstallBundledRuntime(t *testing.T) {
	archive := makeTestNodeZip(t, map[string]string{
		bundledNodeVersion + "/node.exe":                      "node-binary",
		bundledNodeVersion + "/npm.cmd":                       "@echo off",
		bundledNodeVersion + "/npx.cmd":                       "@echo off",
		bundledNodeVersion + "/LICENSE":                       "node-license",
		bundledNodeVersion + "/node_modules/npm/bin/npm-cli.js": "console.log('npm')",
	})

	root := filepath.Join(t.TempDir(), "runtime")
	dir, err := installBundledRuntime(archive, []string{root})
	if err != nil {
		t.Fatalf("installBundledRuntime failed: %v", err)
	}
	wantDir := filepath.Join(root, bundledNodeVersion)
	if dir != wantDir {
		t.Fatalf("got dir %q, want %q", dir, wantDir)
	}

	for _, rel := range []string{
		"node.exe",
		"npm.cmd",
		"npx.cmd",
		"LICENSE",
		filepath.Join("node_modules", "npm", "bin", "npm-cli.js"),
		filepath.Join("licenses", "LICENSE"),
		filepath.Join("licenses", "POEPSIK-LICENSE.txt"),
		filepath.Join("licenses", "THREE-LICENSE.txt"),
		".installed",
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("expected extracted file %s: %v", rel, err)
		}
	}

	// Second run should be a fast no-op and keep existing files intact.
	sentinel := filepath.Join(dir, "keep-me")
	if err := os.WriteFile(sentinel, []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	dir2, err := installBundledRuntime(archive, []string{root})
	if err != nil || dir2 != dir {
		t.Fatalf("second install failed: dir=%q err=%v", dir2, err)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Errorf("expected second run to skip re-extraction")
	}
}

func TestExtractZipRejectsTraversal(t *testing.T) {
	archive := makeTestNodeZip(t, map[string]string{
		bundledNodeVersion + "/../escape.txt": "bad",
	})
	if _, err := installBundledRuntime(archive, []string{t.TempDir()}); err == nil {
		t.Fatal("expected zip traversal error")
	}
}
