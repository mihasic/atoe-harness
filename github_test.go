//go:build darwin || windows

package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDeviceLogin(t *testing.T) {
	old := client.Transport
	defer func() { client.Transport = old }()
	step := 0
	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		step++
		var response string
		switch step {
		case 1:
			if r.URL.String() != "https://github.com/login/device/code" || r.FormValue("scope") != "" {
				t.Fatal("unexpected authorization request")
			}
			response = `{"device_code":"test-device","user_code":"ABCD-1234","interval":5,"expires_in":900}`
		case 2:
			if r.URL.String() != "https://github.com/login/oauth/access_token" || r.FormValue("device_code") != "test-device" {
				t.Fatal("token request")
			}
			response = `{"access_token":"fake"}`
		case 3:
			if r.URL.String() != "https://api.github.com/user" || r.Header.Get("Authorization") != "Bearer fake" {
				t.Fatal("user lookup")
			}
			response = `{"login":"test-user"}`
		default:
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	var code string
	token, user, err := authorize(context.Background(), "test-client-id", false, func(c string) { code = c })
	if err != nil || user != "test-user" || token != "fake" || code != "ABCD-1234" {
		t.Fatal("login failed")
	}
}

func TestViews(t *testing.T) {
	defer func() { library = nil; selected = -1; preferences = false }()
	if !visible(create) || !visible(settings) || visible(publish) || visible(slot0) || visible(talk) {
		t.Fatal("empty home")
	}
	library = []Project{{Name: "Star Sprint", History: []Game{starter}}}
	if !visible(slot0) || visible(slot1) || visible(publish) {
		t.Fatal("picker")
	}
	selected = 0
	if !visible(publish) || !visible(exitGame) || !visible(chat) || !visible(talk) || visible(create) || visible(secret) {
		t.Fatal("workspace")
	}
	preferences = true
	if visible(publish) || visible(chat) || !visible(secret) || !visible(connect) {
		t.Fatal("settings")
	}
}

func TestQuestionScreen(t *testing.T) {
	defer func() { library = nil; selected = -1; preferences = false; pending = nil }()
	library = []Project{{Name: "Star Sprint", History: []Game{starter}}}
	selected = 0
	pending, _ = (choiceRequest{"Shape", []string{"ball", "cube"}}).resolve(starter)
	if !visible(optionA) || !visible(optionB) || !visible(skipChoice) || !visible(delegateChoice) || visible(apply) || visible(undo) || visible(publish) {
		t.Fatal("question screen")
	}
	preferences = true
	if visible(optionA) || visible(optionB) {
		t.Fatal("settings")
	}
	preferences = false
	selected = -1
	if visible(optionA) || visible(optionB) {
		t.Fatal("home")
	}
}
