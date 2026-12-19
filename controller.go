//go:build darwin || windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	previous = 101 + iota
	nextGame
	create
	play
	talk
	idea
	apply
	undo
	status
	secret
	saveKey
	forgetKey
	title
	settings
	cancel
	keyHint
	clientID
	connect
	disconnect
	githubHint
	publish
	exitGame
	chat
	slot0
	slot1
	slot2
	slot3
	mascot
	mascotSmall
	optionA
	optionB
	delegateChoice
	skipChoice
	done = 0x8001
)

var library []Project
var path string
var selected = -1
var page int
var chats = map[int][]string{}
var recorder mic
var closePreview func()

type result struct {
	game     Game
	memory   []byte
	question *question
	text     string
	err      error
}

var results = make(chan result, 1)

var preferences bool
var pending *question

func newName(ps []Project) string {
	names := []string{"Star Sprint", "Moon Dash", "Rocket Rush", "Cosmic Cat", "Sky Surfer", "Ice Comet", "Sun Racer", "Candy Orbit", "Dino Drift"}
	used := map[string]bool{}
	for _, p := range ps {
		used[strings.ToLower(p.Name)] = true
	}
	for i := len(ps); ; i++ {
		n := names[i%len(names)]
		if i >= len(names) {
			n += " " + strconv.Itoa(i/len(names)+1)
		}
		if !used[strings.ToLower(n)] {
			return n
		}
	}
}
func visible(id int) bool {
	if id == settings || id == status {
		return true
	}
	if preferences {
		return id == secret || id == saveKey || id == forgetKey || id >= keyHint && id <= githubHint
	}
	if selected < 0 {
		if id == mascot {
			return len(library) == 0
		}
		if id == mascotSmall {
			return len(library) > 0
		}
		if id >= slot0 && id <= slot3 {
			return page+id-slot0 < len(library)
		}
		return id == title || id == create || id == previous && page > 0 || id == nextGame && page+4 < len(library)
	}
	if pending != nil {
		return id == exitGame || id == title || id == chat || id == talk || id == play || id >= optionA && id <= skipChoice
	}
	return id == exitGame || id == title || id == chat || id == publish || id >= play && id <= undo || id == cancel && recorder.handle != 0
}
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
	case connect, disconnect:
		githubAction(id, false)
	case saveKey, forgetKey:
		cancelLogin()
		value := ""
		if id == saveKey {
			value = read(secret)
			if !strings.HasPrefix(value, "sk-or-") || len(value) < 20 || len(value) > 512 || strings.ContainsAny(value, " \t\n\r") {
				label(status, "Paste a valid OpenRouter key.")
				return
			}
		}
		label(secret, "")
		if !storeCredential("OpenRouter", value) {
			label(status, "Could not update secure storage.")
			return
		}
		apiKey = ""
		if id == saveKey {
			label(status, "Key saved securely on this device.")
		} else {
			label(status, "Local key removed.")
		}
	case settings:
		cancelLogin()
		preferences = !preferences
		label(secret, "")
		screen()
		if preferences {
			label(clientID, loadCredential("GitHubClient"))
			if loadCredential("GitHub") != "" {
				label(status, "GitHub login saved on this device.")
			} else {
				label(status, "Voice and ideas are sent to OpenRouter.")
			}
		} else {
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
		if apiKey == "" {
			apiKey = loadCredential("OpenRouter")
		}
		if apiKey == "" {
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
func initLibrary() error {
	os.Unsetenv("OPENROUTER_API_KEY")
	dir, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	path = filepath.Join(dir, "Atoe", "games.json")
	library, e = load(path)
	if e == nil {
		memories = startMemory(filepath.Join(filepath.Dir(path), "memory"), library)
	}
	return e
}

func publishGame() {
	token := loadCredential("GitHub")
	if token == "" {
		label(status, "Connect GitHub in Settings first.")
		return
	}
	pub := publisher{token}
	index := selected
	projects := append([]Project(nil), library...)
	r := projects[index].Remote
	if r.Repo == "" {
		r.Repo = newRepo()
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
					githubAction(connect, true)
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
				err := pub.push(owner, r, projects[index].current(), func(next Remote) error {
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
					label(status, "Pushed! GitHub Pages is building the game.")
					if confirm("Game pushed", "https://"+owner+".github.io/"+r.Repo+"/\n\nOpen the GitHub Actions build status?") {
						openURL("https://github.com/" + owner + "/" + r.Repo + "/actions")
					}
				})
			}()
		})
	}()
}
