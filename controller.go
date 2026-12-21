//go:build windows

package main

import (
	"context"
	"errors"
	"strings"
	"time"
)

var chats = map[int][]string{}

var closePreview func()

type result struct {
	game     Game
	memory   []byte
	question *question
	text     string
	err      error
}

var results = make(chan result, 1)

func screen() {
	for id := previous; id <= skipChoice; id++ {
		show(id, visible(id))
	}
	if preferences {
		label(settings, "Back")
	} else {
		label(settings, "Settings")
	}
}
func say(line string) {
	if selected < 0 {
		return
	}
	lines := append(chats[selected], line)
	if len(lines) > 16 {
		lines = lines[len(lines)-16:]
	}
	chats[selected] = lines
	label(chat, strings.Join(lines, "\n\n"))
}
func refresh() {
	screen()
	busy(false)
	if selected < 0 {
		label(title, "My games")
		label(status, "")
		for i := 0; i < 4 && page+i < len(library); i++ {
			label(slot0+i, library[page+i].Name)
		}
		return
	}
	label(title, library[selected].Name)
	if len(chats[selected]) == 0 {
		say("Atoe   What should we change? Try “make my ship blue” or “go faster”.")
	} else {
		label(chat, strings.Join(chats[selected], "\n\n"))
	}
	if pending != nil {
		label(status, pending.prompt)
		label(optionA, pending.labels[0])
		label(optionB, pending.labels[1])
	} else {
		label(status, "Tap Talk, then tell me your idea.")
	}
}
func commit(index int, p Project) {
	next := append([]Project{}, library...)
	if index == len(next) {
		next = append(next, p)
	} else {
		next[index] = p
	}
	if save(path, next) != nil {
		label(status, "Could not save your game.")
		return
	}
	library = next
	memories.review(index, p, nil)
	selected = index
	label(idea, "")
	refresh()
}
func async(work func() result) {
	busy(true)
	go func() { results <- work(); notifyDone() }()
}
func action(id int) {
	if !visible(id) {
		return
	}
	var p Project
	var g Game
	if selected >= 0 {
		p = library[selected]
		g = p.current()
	}
	switch id {
	case optionA, optionB, delegateChoice:
		i := 0
		if id == optionB {
			i = 1
		}
		q := pending
		pending = nil
		commit(selected, p.add(q.games[i]))
		if library[selected].current() != q.games[i] {
			pending = q
			return
		}
		if id == delegateChoice {
			say("Atoe   I picked " + q.labels[i] + "!")
		} else {
			say("You   " + q.labels[i])
		}
		say("Atoe   Ready! Tap Play to try it.")
		label(status, "Your game is saved.")
	case skipChoice:
		pending = nil
		refresh()
	case exitGame:
		pending = nil
		memories.review(selected, p, nil)
		page = selected / 4 * 4
		selected = -1
		label(idea, "")
		refresh()
	case slot0, slot1, slot2, slot3:
		selected = page + id - slot0
		label(idea, "")
		refresh()
	case publish:
		publishGame()
	case connect:
		githubAction(false)
	case settings:
		cancelLogin()
		flushKey()
		preferences = !preferences
		screen()
		if preferences {
			value := loadCredential("OpenRouter")
			fillKey(value)
			if value == "" {
				label(keyNote, "Paste your key. Changes save automatically.")
			} else {
				label(keyNote, "Saved on this device. Clear the field to remove.")
			}
			linked = loadCredential("GitHub") != ""
			loginLabel()
			label(status, "Voice and ideas are sent to OpenRouter.")
		} else {
			fillKey("")
			refresh()
		}
	case cancel:
		if recorder.handle != 0 {
			stopTimer()
			clear(recorder.stop())
			label(talk, "🎤  Talk")
			refresh()
			label(status, "Recording deleted. Try again anytime!")
		}
	case previous, nextGame:
		if id == previous {
			page -= 4
		} else {
			page += 4
		}
		refresh()
	case create:
		commit(len(library), Project{Name: newName(library), History: []Game{starter}})
	case undo:
		if len(p.History) > 1 {
			p.History = p.History[:len(p.History)-1]
			commit(selected, p)
		}
	case play:
		url, stop, err := preview(g)
		if err != nil {
			label(status, "Could not start the game.")
			return
		}
		if closePreview != nil {
			closePreview()
		}
		closePreview = stop
		if !openURL(url) {
			label(status, "Could not open your browser.")
		}
	case talk, apply:
		var s string
		if id == apply {
			s = cleanIdea(read(idea))
			label(idea, s)
			if s == "" {
				label(status, "What should we change in the game?")
				return
			}
		}
		if getAPIKey() == "" {
			setAPIKey(loadCredential("OpenRouter"))
		}
		if getAPIKey() == "" {
			label(status, "Ask a grown-up to set up voice and AI.")
			return
		}
		if id == apply {

			if len([]rune(s)) > 800 {
				label(status, "Try a shorter idea.")
				return
			}
			say("You   " + s)
			label(status, "Making your change…")
			hints := memories.context(selected)
			async(func() result {
				next, q, e := editWithMemory(g, s, hints)
				return result{game: next.Game, memory: next.Memory, question: q, err: e}
			})
		} else if recorder.handle == 0 {
			if !recorder.start() {
				label(status, "Check microphone access.")
				return
			}
			if pending != nil {
				pending = nil
				refresh()
			}
			busy(true)
			enableStop()
			label(talk, "Stop & send")
			label(status, "Listening… I’ll send it in 20 seconds.")
			startTimer()
		} else {
			stopTimer()
			pcm := recorder.stop()
			label(talk, "🎤  Talk")
			if len(pcm) < 3200 {
				refresh()
				return
			}
			label(status, "Listening to your idea…")
			async(func() result { s, e := translate(pcm); return result{text: s, err: e} })
		}
	}
}
func finish() {
	select {
	case update := <-updates:
		update()
		return
	default:
	}
	var r result
	select {
	case r = <-results:
	default:
		return
	}
	busy(false)
	p := library[selected]
	if errors.Is(r.err, ignoredIdea) {
		label(status, "What should we change in the game?")
		return
	}
	if r.err != nil {
		say("Atoe   That didn’t work. Please try again.")
		label(status, "Check your connection or try again.")
	} else if r.question != nil {
		pending = r.question
		label(idea, "")
		say("Atoe   " + pending.prompt)
		refresh()
	} else if r.text != "" {
		label(idea, r.text)
		label(status, "Tap Make it! Or tap Talk to try again.")
	} else if r.game == p.current() && len(suggestions(r.memory)) > 0 {
		remember(p, r.memory)
		label(idea, "")
	} else if r.game == p.current() {
		label(status, "Try a different idea.")
		say("Atoe   I can change colors, shape, speed, lanes or spacing. Try one of those!")
	} else {
		commit(selected, p.add(r.game))
		if library[selected].current() == r.game {
			say("Atoe   Done! Tap Play to try your changes.")
			label(status, "Your game is saved.")
			if len(suggestions(r.memory)) > 0 {
				remember(library[selected], r.memory)
			}
		}
	}
}
func remember(p Project, raw []byte) {
	memories.review(selected, p, raw)
	// Wait for this explicit save before acknowledging it.
	memories.context(selected)
	if memories.failed.Load() {
		label(status, "Could not save memory. Check the memory folder.")
		return
	}
	say("Atoe   I updated what I remember about our games.")
	label(status, "Game memory updated.")
}
func publishGame() {
	token := loadCredential("GitHub")
	if token == "" {
		label(status, "Log in with GitHub in Settings first.")
		return
	}
	pub := publisher{token}
	index := selected
	projects := append([]Project(nil), library...)
	ws := projectWorkspace(projects[index].Name)
	r := projects[index].Remote
	if r.Repo == "" {
		r.Repo = repoSlug(projects[index].Name)
	}
	busy(true)
	label(status, "Checking GitHub…")
	go func() {
		owner, err := pub.owner()
		onUI(func() {
			busy(false)
			if err == needAccess {
				if confirm("Allow publishing?", "GitHub requires repo and workflow access for Pages. This can include private repositories. Use a dedicated account. Continue to GitHub?") {
					action(settings)
					githubAction(true)
				}
				return
			}
			if err != nil {
				label(status, err.Error())
				return
			}
			if !confirm("Publish publicly?", "Everyone will be able to see the game, source and GitHub account.\n\n"+owner+"/"+r.Repo+" • main\n\nCommit and push this game to GitHub Pages?") {
				refresh()
				return
			}
			busy(true)
			label(status, "Publishing…")
			go func() {
				err := pub.push(owner, r, ws, projects[index].current(), func(next Remote) error {
					projects[index].Remote = next
					if save(path, projects) != nil {
						return errors.New("Could not save your publishing progress.")
					}
					return nil
				})
				onUI(func() {
					library = projects
					busy(false)
					if err != nil {
						label(status, err.Error())
						return
					}
					repoName := projects[index].Remote.Repo
					label(status, "Pushed! GitHub Pages is building the game.")
					if confirm("Game pushed", "https://"+owner+".github.io/"+repoName+"/\n\nOpen the GitHub Actions build status?") {
						openURL("https://github.com/" + owner + "/" + repoName + "/actions")
					}
				})
			}()
		})
	}()
}

var keyDirty bool
var fillingKey bool
var keyTimer *time.Timer
var keyGeneration uint64
var linked bool

func fillKey(value string) {
	fillingKey = true
	label(secret, value)
	fillingKey = false
	keyDirty = false
}
func keyEdited() {
	if !preferences || fillingKey {
		return
	}
	keyDirty = true
	keyGeneration++
	version := keyGeneration
	if keyTimer != nil {
		keyTimer.Stop()
	}
	label(keyNote, "Checking key…")
	keyTimer = time.AfterFunc(700*time.Millisecond, func() {
		onUI(func() {
			if preferences && version == keyGeneration {
				flushKey()
			}
		})
	})
}
func flushKey() {
	if !preferences || !keyDirty {
		return
	}
	keyGeneration++
	if keyTimer != nil {
		keyTimer.Stop()
	}
	value := read(secret)
	if value != "" && !keyPattern.MatchString(value) {
		label(keyNote, "Incomplete key. Previous setting kept.")
		return
	}
	if !storeCredential("OpenRouter", value) {
		label(keyNote, "Unable to save. Check secure storage.")
		return
	}
	keyDirty = false
	setAPIKey("")
	if value == "" {
		label(keyNote, "Key removed.")
	} else {
		label(keyNote, "Saved on this device.")
	}
}
func loginLabel() {
	if linked {
		label(connect, "Sign out of GitHub")
	} else {
		label(connect, "Log in with GitHub")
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
		loginLabel()
	}
}
func githubAction(publishing bool) {
	if loginCancel != nil {
		cancelLogin()
		label(status, "Login cancelled.")
		return
	}
	if linked && !publishing {
		if storeCredential("GitHub", "") {
			linked = false
			loginLabel()
			label(status, "Signed out on this device.")
		} else {
			label(status, "Could not remove the GitHub login.")
		}
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	loginCancel = stop
	version := loginVersion
	label(connect, "Cancel login")
	label(status, "Starting GitHub login…")
	go func() {
		token, user, err := authorize(ctx, githubClientID, publishing, func(code string) {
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
				label(status, "Login failed or expired. Please try again.")
				return
			}
			if !storeCredential("GitHub", token) {
				label(status, "Could not save your GitHub login.")
				return
			}
			linked = true
			loginLabel()
			label(status, "Connected to GitHub as @"+user)
		})
	}()
}
