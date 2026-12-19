package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPublish(t *testing.T) {
	old := client.Transport
	defer func() { client.Transport = old }()
	slug := newRepo()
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
	if err = pub.push(owner, remote, starter, saveRemote); err != nil || !pushed || remote.Head != head {
		t.Fatal(err, remote)
	}
	pushed = false
	if err = pub.push(owner, remote, starter, saveRemote); err != conflict || pushed {
		t.Fatal("overwrote changed remote")
	}
	visibility = "private"
	if err = pub.push(owner, remote, starter, saveRemote); err != conflict || pushed {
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
