package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoSlug(t *testing.T) {
	cases := map[string]string{
		"Star Sprint":        "star-sprint",
		"  Poepsik_Stars!! ": "poepsik-stars",
		"Candy Orbit 2":      "candy-orbit-2",
		"My---Cool---Game":   "my-cool-game",
	}
	for in, want := range cases {
		if got := repoSlug(in); got != want {
			t.Fatalf("repoSlug(%q) = %q, want %q", in, got, want)
		}
	}
	fallback := repoSlug("Космический кот")
	if !strings.HasPrefix(fallback, "atoe-game-") || !repoPattern.MatchString(fallback) {
		t.Fatalf("unexpected fallback slug: %q", fallback)
	}
}

func TestWorkspaceSnapshot(t *testing.T) {
	// Empty workspace falls back to starter snapshot.
	emptyDir := t.TempDir()
	files, err := workspaceSnapshot(emptyDir, starter)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["site/index.html"]; !ok {
		t.Fatal("expected starter site/index.html")
	}
	if _, ok := files[".github/workflows/pages.yml"]; !ok {
		t.Fatal("expected starter pages.yml")
	}

	// Node/Vite workspace includes full source code + Node build Pages pipeline,
	// excluding node_modules and dist.
	nodeDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(nodeDir, "src"), 0700)
	_ = os.MkdirAll(filepath.Join(nodeDir, "node_modules", "pkg"), 0700)
	_ = os.MkdirAll(filepath.Join(nodeDir, "dist"), 0700)
	_ = os.WriteFile(filepath.Join(nodeDir, "package.json"), []byte(`{"name":"star-sprint","scripts":{"build":"vite build"}}`), 0600)
	_ = os.WriteFile(filepath.Join(nodeDir, "src", "main.ts"), []byte(`console.log("hello");`), 0600)
	_ = os.WriteFile(filepath.Join(nodeDir, "node_modules", "pkg", "index.js"), []byte(`ignored`), 0600)
	_ = os.WriteFile(filepath.Join(nodeDir, "dist", "index.html"), []byte(`ignored`), 0600)

	nodeFiles, err := workspaceSnapshot(nodeDir, starter)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := nodeFiles["src/main.ts"]; !ok {
		t.Fatal("missing src/main.ts")
	}
	if _, ok := nodeFiles["package.json"]; !ok {
		t.Fatal("missing package.json")
	}
	if _, ok := nodeFiles["node_modules/pkg/index.js"]; ok {
		t.Fatal("node_modules should be excluded")
	}
	if _, ok := nodeFiles["dist/index.html"]; ok {
		t.Fatal("dist should be excluded")
	}
	wf := string(nodeFiles[".github/workflows/pages.yml"])
	if !strings.Contains(wf, "npm run build") || !strings.Contains(wf, "path: dist") {
		t.Fatalf("expected Node build workflow, got:\n%s", wf)
	}

	// Secret detection blocks publishing.
	_ = os.WriteFile(filepath.Join(nodeDir, "src", "leak.ts"), []byte(`const k = "sk-or-v1-secret";`), 0600)
	if _, err := workspaceSnapshot(nodeDir, starter); err == nil {
		t.Fatal("expected secret detection error")
	}
}

func TestPublish(t *testing.T) {
	old := client.Transport
	defer func() { client.Transport = old }()
	slug := repoSlug("Star Sprint")
	remote := Remote{Repo: slug}
	parent, tree, head := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	base := "/repos/owner/" + slug
	visibility := "public"
	var pushed bool
	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatal("destination")
		}
		var body object
		if r.Body != nil {
			json.NewDecoder(r.Body).Decode(&body)
		}
		response := object{}
		status := 200
		switch r.Method + " " + r.URL.Path {
		case "GET /user":
			response["login"] = "owner"
		case "POST /user/repos", "GET " + base:
			if r.Method == "POST" && (body["private"] != false || body["name"] != slug) {
				t.Fatal("visibility")
			}
			response = object{"full_name": "owner/" + slug, "visibility": visibility, "id": 42, "default_branch": "main"}
		case "PUT " + base + "/contents/site/THREE-LICENSE.txt":
			if body["branch"] != "main" {
				t.Fatal("wrong branch")
			}
			response["commit"] = object{"sha": parent}
		case "GET " + base + "/git/ref/heads/main":
			response["object"] = object{"sha": parent}
		case "GET " + base + "/pages":
			status = 404
		case "POST " + base + "/pages":
			if body["build_type"] != "workflow" {
				t.Fatal("pages")
			}
		case "POST " + base + "/git/trees":
			entries := body["tree"].([]any)
			if len(entries) != 9 {
				t.Fatal("file count")
			}
			for _, v := range entries {
				entry := v.(map[string]any)
				content := entry["content"].(string)
				if strings.Contains(content, "test-token") || strings.Contains(content, "private-draft") {
					t.Fatal("leak")
				}
				if entry["path"] == ".github/workflows/pages.yml" && (!strings.Contains(content, "branches: [main]") || !strings.Contains(content, "path: site")) {
					t.Fatal("workflow")
				}
			}
			response["sha"] = tree
		case "POST " + base + "/git/commits":
			if body["tree"] != tree || body["parents"].([]any)[0] != parent {
				t.Fatal("history")
			}
			response["sha"] = head
		case "PATCH " + base + "/git/refs/heads/main":
			if body["force"] != false || body["sha"] != head {
				t.Fatal("unsafe update")
			}
			pushed = true
		default:
			t.Fatal("unexpected endpoint", r.URL)
		}
		b, _ := json.Marshal(response)
		return &http.Response{StatusCode: status, Header: http.Header{"X-Oauth-Scopes": {"repo, workflow"}}, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})
	pub := publisher{"test-token"}
	owner, err := pub.owner()
	if err != nil {
		t.Fatal(err)
	}
	saveRemote := func(r Remote) error { remote = r; return nil }
	if err = pub.push(owner, remote, "", starter, saveRemote); err != nil || !pushed || remote.Head != head {
		t.Fatal(err, remote)
	}
	pushed = false
	if err = pub.push(owner, remote, "", starter, saveRemote); err != conflict || pushed {
		t.Fatal("overwrote changed remote")
	}
	visibility = "private"
	if err = pub.push(owner, remote, "", starter, saveRemote); err != conflict || pushed {
		t.Fatal("private repo")
	}
	invalid := starter
	invalid.Shape = "private-draft"
	if _, err := snapshot(invalid); err == nil {
		t.Fatal("invalid game exported")
	}
	if _, err := pub.api(context.Background(), "GET", "/user", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPublishWorkspaceWithBinaryAndPipeline(t *testing.T) {
	old := client.Transport
	defer func() { client.Transport = old }()

	ws := t.TempDir()
	_ = os.WriteFile(filepath.Join(ws, "index.html"), []byte("<!doctype html><h1>My Game</h1>"), 0600)
	_ = os.WriteFile(filepath.Join(ws, "sprite.png"), []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00}, 0600)

	slug := repoSlug("Cosmic Cat")
	remote := Remote{Repo: slug}
	parent, blobSHA, tree, head := strings.Repeat("1", 40), strings.Repeat("2", 40), strings.Repeat("3", 40), strings.Repeat("4", 40)
	base := "/repos/owner/" + slug
	var sawBlob, sawWorkflow, sawIndex, pushed bool

	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		var body object
		if r.Body != nil {
			json.NewDecoder(r.Body).Decode(&body)
		}
		response := object{}
		status := 200
		switch r.Method + " " + r.URL.Path {
		case "POST /user/repos":
			response = object{"full_name": "owner/" + slug, "visibility": "public", "id": 99, "default_branch": "main"}
		case "PUT " + base + "/contents/.github/workflows/pages.yml":
			response["commit"] = object{"sha": parent}
		case "GET " + base + "/git/ref/heads/main":
			response["object"] = object{"sha": parent}
		case "GET " + base + "/pages":
			status = 404
		case "POST " + base + "/pages":
		case "POST " + base + "/git/blobs":
			if body["encoding"] != "base64" {
				t.Fatal("expected base64 blob")
			}
			sawBlob = true
			response["sha"] = blobSHA
		case "POST " + base + "/git/trees":
			for _, v := range body["tree"].([]any) {
				entry := v.(map[string]any)
				switch entry["path"] {
				case ".github/workflows/pages.yml":
					sawWorkflow = true
				case "index.html":
					sawIndex = true
				case "sprite.png":
					if entry["sha"] != blobSHA {
						t.Fatal("expected blob sha for sprite.png")
					}
				}
			}
			response["sha"] = tree
		case "POST " + base + "/git/commits":
			response["sha"] = head
		case "PATCH " + base + "/git/refs/heads/main":
			pushed = true
		default:
			t.Fatal("unexpected endpoint", r.Method, r.URL.Path)
		}
		b, _ := json.Marshal(response)
		return &http.Response{StatusCode: status, Header: http.Header{"X-Oauth-Scopes": {"repo, workflow"}}, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})

	pub := publisher{"test-token"}
	if err := pub.push("owner", remote, ws, starter, func(r Remote) error { remote = r; return nil }); err != nil {
		t.Fatal(err)
	}
	if !sawBlob || !sawWorkflow || !sawIndex || !pushed {
		t.Fatalf("missing expected publish steps: blob=%v wf=%v index=%v pushed=%v", sawBlob, sawWorkflow, sawIndex, pushed)
	}
}
