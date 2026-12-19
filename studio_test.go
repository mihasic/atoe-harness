package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "games.json")
	ps, e := load(path)
	if e != nil {
		t.Fatal(e)
	}
	if len(ps) != 0 {
		t.Fatal("new library must be empty")
	}
	ps = append(ps, Project{Name: "Star Sprint", History: []Game{starter}})
	for i := 0; i < 25; i++ {
		g := starter
		g.Speed = 4 + i
		ps[0] = ps[0].add(g)
	}
	ps = append(ps, Project{Name: "Зорі", History: []Game{starter}})
	if e = save(path, ps); e != nil {
		t.Fatal(e)
	}
	ps, e = load(path)
	if e != nil || len(ps[0].History) != 21 || ps[0].current().Speed != 28 || ps[1].current() != starter {
		t.Fatal(ps, e)
	}
	ps[0].History = ps[0].History[:20]
	if ps[0].current().Speed != 27 {
		t.Fatal("undo")
	}
	os.WriteFile(path, []byte("[]"), 0600)
	if _, e = load(path); e == nil {
		t.Fatal("corrupt library")
	}
}
func TestPreview(t *testing.T) {
	url, stop, e := preview(starter)
	if e != nil {
		t.Fatal(e)
	}
	defer stop()
	for _, file := range []string{"", "settings.json", "three.module.js", "three.core.js", "style.css", "game.js", "../games.json", ".env", "main_windows.go"} {
		res, e := http.Get(url + file)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if (res.StatusCode == 200) == (file == "../games.json" || file == ".env" || file == "main_windows.go") {
			t.Fatal(file, res.StatusCode)
		}
	}
	if chrome := os.Getenv("TEST_CHROME"); chrome != "" {
		out, e := exec.Command(chrome, "--headless", "--disable-background-networking", "--enable-unsafe-swiftshader", "--user-data-dir="+t.TempDir(), "--virtual-time-budget=3000", "--dump-dom", url).Output()
		if e != nil || !bytes.Contains(out, []byte("<canvas")) {
			t.Fatal(e, string(out))
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestEdit(t *testing.T) {
	old, key := client.Transport, apiKey
	defer func() { client.Transport = old; apiKey = key }()
	apiKey = "dummy-credential"
	g := starter
	g.Shape = "ball"
	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), apiKey) || r.Header.Get("Authorization") != "Bearer "+apiKey {
			t.Fatal("credential handling")
		}
		var data []byte
		if strings.HasSuffix(r.URL.Path, "audio/transcriptions") {
			if !bytes.Contains(b, wave([]byte{1, 2})) {
				t.Fatal("audio")
			}
			if !bytes.Contains(b, []byte("openai/whisper-large-v3")) || !bytes.Contains(b, []byte("transcribe")) {
				t.Fatalf("missing whisper-large-v3 or transcribe task in %s", string(b))
			}
			data, _ = json.Marshal(object{"text": "make a fucking ball"})
		} else {
			for _, term := range []string{"Poepsik", "monkey dressed as a cat", "sosiski"} {
				if !bytes.Contains(b, []byte(term)) {
					t.Fatalf("missing character guidance: %s", term)
				}
			}
			raw, _ := json.Marshal(g)
			data, _ = json.Marshal(object{"choices": []object{{"message": object{"content": string(raw)}}}})
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	s, e := translate([]byte{1, 2})
	if e != nil || s != "make a ball" {
		t.Fatal(s, e)
	}
	if next, e := change(starter, s); e != nil || next != g {
		t.Fatal(next, e)
	}
	g.Player = "javascript:bad"
	if next, e := change(starter, s); e == nil || next != starter {
		t.Fatal("invalid edits must fail closed")
	}
}

func TestSPARoute(t *testing.T) {
	url, stop, err := preview(starter)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, route := range []string{"levels/2", "missing.js", ".env", "../games.json"} {
		req, _ := http.NewRequest("GET", url+route, nil)
		req.Header.Set("Accept", "text/html")
		res, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if route == "levels/2" {
			if res.StatusCode != 200 || !strings.Contains(string(b), `<base href="`+req.URL.Path[:len(req.URL.Path)-len(route)]+`">`) {
				t.Fatal(string(b))
			}
		} else if res.StatusCode != 404 {
			t.Fatal(route)
		}
	}
}
