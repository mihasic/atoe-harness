package main

import (
	"encoding/json"
	"errors"
	"strings"
)

type editProposal struct {
	Game
	Memory json.RawMessage
	Choice *choiceRequest
}

type choiceRequest struct {
	Field   string
	Options []string
}

type question struct {
	prompt string
	labels [2]string
	games  [2]Game
}

var palette = map[string]string{
	"red": "#ff4356", "orange": "#ff912b", "yellow": "#ffe141", "green": "#36da72", "blue": "#398aff",
	"purple": "#915aff", "pink": "#ff74be", "black": "#000000", "white": "#ffffff", "cyan": "#00ffff",
}

// The model can select a question type, never supply UI copy or executable actions.
func (c choiceRequest) resolve(current Game) (*question, error) {
	invalid := errors.New("invalid choice")
	if len(c.Options) != 2 {
		return nil, invalid
	}
	q := &question{}
	for i, v := range c.Options {
		g := current
		switch c.Field {
		case "Shape":
			q.prompt = "What do you want to play as?"
			g.Shape = v
		case "Sky", "Player", "Obstacle":
			color, ok := palette[v]
			if !ok {
				return nil, invalid
			}
			switch c.Field {
			case "Sky":
				q.prompt = "What color should the sky be?"
				g.Sky = color
			case "Player":
				q.prompt = "Which color do you want to be?"
				g.Player = color
			case "Obstacle":
				q.prompt = "What color should the obstacles be?"
				g.Obstacle = color
			}
		case "Speed":
			q.prompt = "How fast should we go?"
			switch v {
			case "faster":
				g.Speed = min(30, g.Speed+3)
			case "slower":
				g.Speed = max(4, g.Speed-3)
			default:
				return nil, invalid
			}
		case "Spacing":
			q.prompt = "How tricky should the course be?"
			switch v {
			case "easier":
				g.Spacing = min(20, g.Spacing+3)
			case "harder":
				g.Spacing = max(6, g.Spacing-2)
			default:
				return nil, invalid
			}
		default:
			return nil, invalid
		}
		if !g.valid() || g == current || i == 1 && g == q.games[0] {
			return nil, invalid
		}
		q.labels[i] = strings.ToUpper(v[:1]) + v[1:]
		q.games[i] = g
	}
	return q, nil
}
