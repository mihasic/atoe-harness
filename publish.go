package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type Remote struct {
	Repo string
	ID   int64
	Head string
}

var repoPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var ownerPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}$`)
var shaPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)
var sensitive = regexp.MustCompile(`(?i)(sk-or-|github_pat_|gh[pousr]_[a-z0-9]{20}|-----BEGIN .*PRIVATE KEY|/Users/|C:\\Users\\)`)
var failed = errors.New("GitHub request failed. Check access and retry.")
var conflict = errors.New("Remote changed. Stopped to protect your work.")
var needAccess = errors.New("Publishing permission needed.")

func newRepo() string { return "atoe-" + strings.ToLower(rand.Text()[:12]) }

// repoSlug converts a project name into a clean kebab-case GitHub repository name.
func repoSlug(projectName string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(projectName)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 63 {
		slug = strings.TrimRight(slug[:63], "-")
	}
	if slug == "" || !repoPattern.MatchString(slug) {
		return "atoe-game-" + strings.ToLower(rand.Text()[:6])
	}
	return slug
}

func snapshot(g Game) (map[string]string, error) {
	if !g.valid() {
		return nil, errors.New("Invalid game settings.")
	}
	files := map[string]string{}
	for _, n := range []string{"index.html", "game.js", "controls.js", "style.css", "three.module.js", "three.core.js", "THREE-LICENSE.txt"} {
		b, e := assets.ReadFile("game/" + n)
		if e != nil || len(b) == 0 || sensitive.Match(b) {
			return nil, errors.New("Unsafe or missing game file.")
		}
		files["site/"+n] = string(b)
	}
	b, _ := json.Marshal(g)
	files["site/settings.json"] = string(b)
	workflow, e := policy.ReadFile("pages.yml")
	if e != nil {
		return nil, failed
	}
	files[".github/workflows/pages.yml"] = string(workflow)
	return files, nil
}

func pagesWorkflowForWorkspace(ws string) string {
	pkgBytes, err := os.ReadFile(filepath.Join(ws, "package.json"))
	if err == nil {
		var pkg struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(pkgBytes, &pkg) == nil && pkg.Scripts["build"] != "" {
			outDir := "dist"
			if _, err := os.Stat(filepath.Join(ws, "build", "index.html")); err == nil {
				if _, distErr := os.Stat(filepath.Join(ws, "dist", "index.html")); distErr != nil {
					outDir = "build"
				}
			}
			return fmt.Sprintf(`name: Publish game
on:
  push:
    branches: [main]
  workflow_dispatch:
permissions:
  contents: read
  pages: write
  id-token: write
concurrency:
  group: pages
  cancel-in-progress: false
jobs:
  build-and-deploy:
    if: github.ref == 'refs/heads/main'
    runs-on: ubuntu-latest
    environment:
      name: github-pages
      url: ${{ steps.deployment.outputs.page_url }}
    steps:
      - uses: actions/checkout@v4
        with:
          persist-credentials: false
      - uses: actions/setup-node@v4
        with:
          node-version: 20
      - name: Install dependencies
        run: npm ci || npm install
      - name: Build project
        run: npm run build
      - uses: actions/configure-pages@v5
      - uses: actions/upload-pages-artifact@v3
        with:
          path: %s
      - uses: actions/deploy-pages@v4
        id: deployment
`, outDir)
		}
	}

	publishPath := "."
	for _, sub := range []string{"site", "public"} {
		if _, err := os.Stat(filepath.Join(ws, sub, "index.html")); err == nil {
			publishPath = sub
			break
		}
	}
	if publishPath == "site" {
		if workflow, err := policy.ReadFile("pages.yml"); err == nil {
			return string(workflow)
		}
	}
	return fmt.Sprintf(`name: Publish game
on:
  push:
    branches: [main]
  workflow_dispatch:
permissions:
  contents: read
  pages: write
  id-token: write
concurrency:
  group: pages
  cancel-in-progress: false
jobs:
  deploy:
    if: github.ref == 'refs/heads/main'
    runs-on: ubuntu-latest
    environment:
      name: github-pages
      url: ${{ steps.deployment.outputs.page_url }}
    steps:
      - uses: actions/checkout@v4
        with:
          persist-credentials: false
      - uses: actions/configure-pages@v5
      - uses: actions/upload-pages-artifact@v3
        with:
          path: %s
      - uses: actions/deploy-pages@v4
        id: deployment
`, publishPath)
}

func isTextContent(b []byte) bool {
	return utf8.Valid(b) && !bytes.ContainsRune(b, 0)
}

// workspaceSnapshot collects the full project source code plus its GitHub Pages
// deployment pipeline. If the workspace has no custom files yet, it falls back
// to the embedded starter game snapshot.
func workspaceSnapshot(ws string, g Game) (map[string][]byte, error) {
	files := map[string][]byte{}
	if ws != "" {
		if info, err := os.Stat(ws); err == nil && info.IsDir() {
			err = filepath.WalkDir(ws, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				name := d.Name()
				if d.IsDir() {
					switch name {
					case ".git", ".atoe", "node_modules", "dist", "build":
						return filepath.SkipDir
					}
					return nil
				}
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				switch name {
				case ".DS_Store", "Thumbs.db":
					return nil
				}
				rel, err := filepath.Rel(ws, p)
				if err != nil {
					return err
				}
				rel = filepath.ToSlash(rel)
				if rel == ".gitignore" || strings.HasPrefix(rel, ".git/") {
					if rel != ".gitignore" {
						return nil
					}
				}
				b, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				if isTextContent(b) && sensitive.Match(b) {
					return errors.New("Unsafe file content detected: " + rel)
				}
				files[rel] = b
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}

	// Count actual project files (ignoring only .gitignore).
	hasProjectFiles := false
	for p := range files {
		if p != ".gitignore" {
			hasProjectFiles = true
			break
		}
	}

	if !hasProjectFiles {
		starterFiles, err := snapshot(g)
		if err != nil {
			return nil, err
		}
		out := make(map[string][]byte, len(starterFiles))
		for k, v := range starterFiles {
			out[k] = []byte(v)
		}
		return out, nil
	}

	const wfPath = ".github/workflows/pages.yml"
	if _, ok := files[wfPath]; !ok {
		wf := pagesWorkflowForWorkspace(ws)
		files[wfPath] = []byte(wf)
		// Persist the pipeline into the workspace so the local git repo includes it too.
		if ws != "" {
			fullWf := filepath.Join(ws, ".github", "workflows", "pages.yml")
			if err := os.MkdirAll(filepath.Dir(fullWf), 0700); err == nil {
				_ = os.WriteFile(fullWf, []byte(wf), 0600)
			}
		}
	}
	return files, nil
}

type publisher struct{ token string }

func (p publisher) api(ctx context.Context, method, path string, body any, out any) (int, error) {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, e := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, bytes.NewReader(data))
	if e != nil {
		return 0, failed
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, e := client.Do(req)
	if e != nil {
		return 0, failed
	}
	defer res.Body.Close()
	if path == "/user" && res.StatusCode == 401 {
		return 401, needAccess
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return res.StatusCode, failed
	}
	if path == "/user" {
		scopes := "," + strings.ReplaceAll(res.Header.Get("X-OAuth-Scopes"), " ", "") + ","
		if !strings.Contains(scopes, ",repo,") || !strings.Contains(scopes, ",workflow,") {
			return 0, needAccess
		}
	}
	if out != nil && json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out) != nil {
		return 0, failed
	}
	return res.StatusCode, nil
}

func (p publisher) owner() (string, error) {
	var user struct{ Login string }
	if _, err := p.api(context.Background(), "GET", "/user", nil, &user); err != nil {
		return "", err
	}
	if !ownerPattern.MatchString(user.Login) {
		return "", failed
	}
	return user.Login, nil
}

// push publishes the project's full source code and GitHub Pages pipeline to
// its own kebab-case GitHub repository. Checkpoint each remote mutation so a
// Pages setup failure can be retried without creating another repo.
func (p publisher) push(owner string, r Remote, ws string, g Game, checkpoint func(Remote) error) error {
	files, e := workspaceSnapshot(ws, g)
	if e != nil {
		return e
	}
	if !ownerPattern.MatchString(owner) || !repoPattern.MatchString(r.Repo) {
		return conflict
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var repo struct {
		ID         int64
		Full       string `json:"full_name"`
		Visibility string
		Branch     string `json:"default_branch"`
		Fork       bool
	}
	if r.ID == 0 {
		var status int
		status, e = p.api(ctx, "POST", "/user/repos", object{"name": r.Repo, "private": false, "auto_init": false}, &repo)
		if status == 422 {
			// Name already exists on GitHub; retry once with a short kebab-case suffix.
			r.Repo = r.Repo + "-" + strings.ToLower(rand.Text()[:4])
			_, e = p.api(ctx, "POST", "/user/repos", object{"name": r.Repo, "private": false, "auto_init": false}, &repo)
		}
	} else {
		_, e = p.api(ctx, "GET", "/repos/"+owner+"/"+r.Repo, nil, &repo)
	}
	if e != nil {
		return e
	}
	base := "/repos/" + owner + "/" + r.Repo
	if repo.Fork || repo.Full != owner+"/"+r.Repo || repo.Visibility != "public" || repo.ID == 0 || r.ID != 0 && repo.ID != r.ID {
		return conflict
	}
	r.ID = repo.ID
	if e = checkpoint(r); e != nil {
		return e
	}
	if repo.Branch != "main" {
		return errors.New("Set the default branch to main before publishing.")
	}
	identity := object{"name": "Atoe", "email": "atoe@users.noreply.github.com"}
	if r.Head == "" {
		// The Git Data API requires an initial commit.
		initPath := "site/THREE-LICENSE.txt"
		if _, ok := files[initPath]; !ok {
			if _, ok := files[".github/workflows/pages.yml"]; ok {
				initPath = ".github/workflows/pages.yml"
			} else {
				paths := make([]string, 0, len(files))
				for k := range files {
					paths = append(paths, k)
				}
				sort.Strings(paths)
				initPath = paths[0]
			}
		}
		var init struct{ Commit struct{ SHA string } }
		_, e = p.api(ctx, "PUT", base+"/contents/"+initPath, object{
			"branch":    "main",
			"message":   "Initial commit",
			"content":   base64.StdEncoding.EncodeToString(files[initPath]),
			"author":    identity,
			"committer": identity,
		}, &init)
		if e != nil || !shaPattern.MatchString(init.Commit.SHA) {
			return failed
		}
		r.Head = init.Commit.SHA
		if e = checkpoint(r); e != nil {
			return e
		}
	}
	var head struct{ Object struct{ SHA string } }
	if _, e = p.api(ctx, "GET", base+"/git/ref/heads/main", nil, &head); e != nil || !shaPattern.MatchString(r.Head) || head.Object.SHA != r.Head {
		return conflict
	}
	var pages struct {
		Build  string `json:"build_type"`
		Domain string `json:"cname"`
	}
	status, e := p.api(ctx, "GET", base+"/pages", nil, &pages)
	if status == 404 {
		_, e = p.api(ctx, "POST", base+"/pages", object{"build_type": "workflow"}, nil)
	} else if e == nil && (pages.Build != "workflow" || pages.Domain != "") {
		return conflict
	}
	if e != nil {
		return errors.New("Could not enable Pages. Check repository settings.")
	}

	paths := make([]string, 0, len(files))
	for k := range files {
		paths = append(paths, k)
	}
	sort.Strings(paths)

	entries := make([]object, 0, len(paths))
	for _, path := range paths {
		content := files[path]
		if isTextContent(content) {
			entries = append(entries, object{"path": path, "mode": "100644", "type": "blob", "content": string(content)})
		} else {
			var blob struct{ SHA string }
			if _, e = p.api(ctx, "POST", base+"/git/blobs", object{
				"content":  base64.StdEncoding.EncodeToString(content),
				"encoding": "base64",
			}, &blob); e != nil || !shaPattern.MatchString(blob.SHA) {
				return failed
			}
			entries = append(entries, object{"path": path, "mode": "100644", "type": "blob", "sha": blob.SHA})
		}
	}
	var tree, commit struct{ SHA string }
	if _, e = p.api(ctx, "POST", base+"/git/trees", object{"tree": entries}, &tree); e != nil || !shaPattern.MatchString(tree.SHA) {
		return failed
	}
	if _, e = p.api(ctx, "POST", base+"/git/commits", object{"message": "Publish game", "tree": tree.SHA, "parents": []string{r.Head}, "author": identity, "committer": identity}, &commit); e != nil || !shaPattern.MatchString(commit.SHA) {
		return failed
	}
	if _, e = p.api(ctx, "PATCH", base+"/git/refs/heads/main", object{"sha": commit.SHA, "force": false}, nil); e != nil {
		return conflict
	}
	r.Head = commit.SHA
	return checkpoint(r)
}
