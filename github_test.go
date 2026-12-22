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
