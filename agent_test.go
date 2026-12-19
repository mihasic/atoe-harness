//go:build darwin || windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecuteTools(t *testing.T) {
	ws := t.TempDir()

	res := executeTool(ws, "write_file", `{"path":"hello.txt","content":"hi from atoe"}`)
	if !strings.Contains(res, "Wrote") {
		t.Fatalf("write_file failed: %s", res)
	}
	got := executeTool(ws, "read_file", `{"path":"hello.txt"}`)
	if got != "hi from atoe" {
		t.Fatalf("read_file got %q", got)
	}
	ls := executeTool(ws, "list_dir", `{}`)
	if !strings.Contains(ls, "hello.txt") {
		t.Fatalf("list_dir got %q", ls)
	}
	out := executeTool(ws, "run_command", `{"command":"echo atoe-ok"}`)
	if !strings.Contains(out, "atoe-ok") {
		t.Fatalf("run_command got %q", out)
	}
	if _, err := os.Stat(filepath.Join(ws, "hello.txt")); err != nil {
		t.Fatal(err)
	}
}
