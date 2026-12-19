package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestChoice(t *testing.T) {
	for _, c := range []choiceRequest{
		{"Shape", []string{"ball", "cube"}},
		{"Speed", []string{"faster", "slower"}},
		{"Spacing", []string{"easier", "harder"}},
		{"Player", []string{"red", "green"}},
		{"Sky", []string{"purple", "cyan"}},
		{"Obstacle", []string{"yellow", "blue"}},
	} {
		q, e := c.resolve(starter)
		if e != nil || q.games[0] == q.games[1] || q.games[0] == starter || q.games[1] == starter || q.prompt == "" {
			t.Fatal(c, e)
		}
	}
	for _, c := range []choiceRequest{
		{"Shape", []string{"ship", "cube"}},
		{"Shape", []string{"cube", "cube"}},
		{"Shape", []string{"cube", ""}},
		{"Player", []string{"blue", "unknown"}},
		{"Publish", []string{"yes", "no"}},
		{"Speed", []string{"faster"}},
	} {
		if _, e := c.resolve(starter); e == nil {
			t.Fatal(c)
		}
	}
}
func TestQuestionDoesNotApplyAnEditOrSaveMemory(t *testing.T) {
	old, key := client.Transport, apiKey
	defer func() { client.Transport = old; apiKey = key }()
	apiKey = "dummy"
	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "Solve the request yourself") {
			t.Fatal("missing instructions")
		}
		g := starter
		g.Speed = 20
		raw, _ := json.Marshal(editProposal{Game: g, Memory: json.RawMessage(`{"theme":"space"}`), Choice: &choiceRequest{"Shape", []string{"cube", "ball"}}})
		body, _ := json.Marshal(object{"choices": []object{{"message": object{"content": string(raw)}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
	next, q, err := editWithMemory(starter, "Cube or ball?", "{}")
	if err != nil || next.Game != starter || next.Memory != nil || q == nil || q.games[0].Shape != "cube" || q.games[0].Speed != starter.Speed {
		t.Fatal(next, q, err)
	}
}
