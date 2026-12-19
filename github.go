//go:build darwin || windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type device struct {
	Code     string `json:"device_code"`
	UserCode string `json:"user_code"`
	Interval int
	Expires  int `json:"expires_in"`
}

var clientPattern = regexp.MustCompile("^[A-Za-z0-9._-]{12,64}$")
var codePattern = regexp.MustCompile("^[A-Z0-9]{4}-[A-Z0-9]{4}$")
var ghError = errors.New("GitHub login failed")

func githubRequest(ctx context.Context, endpoint string, form url.Values, token string, out any) error {
	var req *http.Request
	var err error
	if token != "" {
		req, err = http.NewRequestWithContext(ctx, "GET", "https://api.github.com/user", nil)
	} else {
		req, err = http.NewRequestWithContext(ctx, "POST", "https://github.com/login/"+endpoint, strings.NewReader(form.Encode()))
	}
	if err != nil {
		return ghError
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return ghError
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return ghError
	}
	return json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(out)
}
func authorize(ctx context.Context, id string, publishing bool, show func(string)) (string, string, error) {
	var d device
	form := url.Values{"client_id": {id}}
	if publishing {
		form.Set("scope", "repo workflow")
	}
	if !clientPattern.MatchString(id) || githubRequest(ctx, "device/code", form, "", &d) != nil || d.Code == "" || !codePattern.MatchString(d.UserCode) || d.Expires <= 0 {
		return "", "", ghError
	}
	ctx, cancelLogin := context.WithTimeout(ctx, time.Duration(min(d.Expires, 900))*time.Second)
	defer cancelLogin()
	show(d.UserCode)
	interval := max(5, d.Interval)
	for {
		select {
		case <-ctx.Done():
			return "", "", ghError
		case <-time.After(time.Duration(interval) * time.Second):
		}
		var response struct {
			Token string `json:"access_token"`
			Error string
		}
		if githubRequest(ctx, "oauth/access_token", url.Values{"client_id": {id}, "device_code": {d.Code}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}, "", &response) != nil {
			return "", "", ghError
		}
		switch response.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5
			continue
		case "":
			var user struct{ Login string }
			if response.Token != "" && githubRequest(ctx, "", nil, response.Token, &user) == nil && user.Login != "" {
				return response.Token, user.Login, nil
			}
		}
		return "", "", ghError
	}
}

var loginCancel context.CancelFunc
var loginVersion int
var updates = make(chan func(), 8)

func onUI(f func()) { updates <- f; notifyDone() }
func cancelLogin() {
	if loginCancel != nil {
		loginCancel()
		loginCancel = nil
		loginVersion++
		label(connect, "Connect GitHub")
	}
}
func githubAction(id int, publishing bool) {
	if id == disconnect {
		cancelLogin()
		if storeCredential("GitHub", "") {
			label(status, "GitHub disconnected on this device.")
		} else {
			label(status, "Could not remove the GitHub login.")
		}
		return
	}
	if loginCancel != nil {
		cancelLogin()
		label(status, "Login cancelled.")
		return
	}
	appID := read(clientID)
	if appID == "" {
		openURL("https://github.com/settings/applications/new")
		label(status, "Enable device flow, then paste the public client ID.")
		return
	}
	if !clientPattern.MatchString(appID) || !storeCredential("GitHubClient", appID) {
		label(status, "Check your GitHub OAuth client ID.")
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	loginCancel = stop
	version := loginVersion
	label(connect, "Cancel login")
	label(status, "Starting GitHub login…")
	go func() {
		token, user, err := authorize(ctx, appID, publishing, func(code string) {
			onUI(func() {
				if version != loginVersion {
					return
				}
				label(status, "Enter "+code+" at github.com/login/device")
				openURL("https://github.com/login/device")
			})
		})
		onUI(func() {
			if version != loginVersion {
				return
			}
			cancelLogin()
			if err != nil {
				label(status, "Login failed. Check device flow and try again.")
				return
			}
			if !storeCredential("GitHub", token) {
				label(status, "Could not save your GitHub login.")
				return
			}
			label(status, "Connected to GitHub as @"+user)
		})
	}()
}
