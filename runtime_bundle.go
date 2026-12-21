package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const (
	bundledNodeVersion = "node-v26.15.1-win-x64"
	bundledNodeArchive = "runtime_windows_amd64.zip"
)

//go:embed LICENSE branding/POEPSIK-LICENSE.txt game/THREE-LICENSE.txt
var licenseFiles embed.FS

var (
	runtimeOnce sync.Once
	runtimeDir  string
	runtimeErr  error
)

// safeRuntimeRoots returns candidate user-writable directories without
// touching system paths or requiring administrator privileges.
func safeRuntimeRoots() []string {
	var roots []string
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		roots = append(roots, filepath.Join(dir, "Atoe", "runtime"))
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		roots = append(roots, filepath.Join(dir, "Atoe", "runtime"))
	}
	if dir, err := os.UserHomeDir(); err == nil && dir != "" {
		roots = append(roots, filepath.Join(dir, ".atoe", "runtime"))
	}
	return roots
}

func isWritableDir(dir string) bool {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false
	}
	probe := filepath.Join(dir, ".atoe-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0600); err != nil {
		return false
	}
	_ = os.Remove(probe)
	return true
}

func pickRuntimeBase(roots []string) (string, error) {
	for _, root := range roots {
		if isWritableDir(root) {
			return root, nil
		}
	}
	return "", errors.New("no user-writable runtime directory found")
}

func runtimeInstalled(targetDir, expectedHash string) bool {
	marker, err := os.ReadFile(filepath.Join(targetDir, ".installed"))
	if err != nil || strings.TrimSpace(string(marker)) != expectedHash {
		return false
	}
	if _, err := os.Stat(filepath.Join(targetDir, "node.exe")); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(targetDir, "npm.cmd")); err != nil {
		return false
	}
	return true
}

func installBundledRuntime(archive []byte, roots []string) (string, error) {
	if len(archive) == 0 {
		return "", nil
	}
	base, err := pickRuntimeBase(roots)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(archive)
	hash := hex.EncodeToString(sum[:])
	targetDir := filepath.Join(base, bundledNodeVersion)
	if runtimeInstalled(targetDir, hash) {
		return targetDir, nil
	}

	tmpDir := targetDir + ".tmp"
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0700); err != nil {
		return "", err
	}
	if err := extractZip(archive, tmpDir, bundledNodeVersion+"/"); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", err
	}
	if err := writeLicenses(filepath.Join(tmpDir, "licenses")); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, ".installed"), []byte(hash+"\n"), 0600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", err
	}

	_ = os.RemoveAll(targetDir)
	if err := os.Rename(tmpDir, targetDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", err
	}
	return targetDir, nil
}

func extractZip(archive []byte, destDir, stripPrefix string) error {
	return extractZipContext(context.Background(), archive, destDir, stripPrefix)
}

func extractZipContext(ctx context.Context, archive []byte, destDir, stripPrefix string) error {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := strings.TrimPrefix(f.Name, stripPrefix)
		name = strings.TrimPrefix(name, "/")
		if name == "" {
			continue
		}
		target := filepath.Join(destDir, filepath.FromSlash(name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
			return errors.New("invalid archive path")
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func writeLicenses(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, src := range []string{"LICENSE", "branding/POEPSIK-LICENSE.txt", "game/THREE-LICENSE.txt"} {
		b, err := licenseFiles.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(src)), b, 0600); err != nil {
			return err
		}
	}
	return nil
}

// ensureBundledRuntime detects the current system safely and extracts the
// bundled Node.js + npm runtime into a user-writable directory on first run.
func ensureBundledRuntime() (string, error) {
	runtimeOnce.Do(func() {
		if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || len(embeddedRuntimeZip) == 0 {
			return
		}
		runtimeDir, runtimeErr = installBundledRuntime(embeddedRuntimeZip, safeRuntimeRoots())
	})
	return runtimeDir, runtimeErr
}
