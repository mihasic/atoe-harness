package main

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

var ignoredIdea = errors.New("no game idea")
var words = regexp.MustCompile(`[\p{L}\p{M}\p{N}]+`)

// Common whole-word forms only. The model also handles context and code-switching.
var swearing = regexp.MustCompile(`(?i)^((mother)?fuck(er|ers|ing|ed|s|in)?|bullshit|shit(ty|s)?|bitch(es)?|assholes?|cunts?|fucking|godverdomme|tyfus|tering|klote(n)?|kut|klootzak(ken)?|lul|бля(дь|ть|ха|дина)?|сука|суки|хуй|хуя|хуйня|нахуй|пизд(а|ец|ець|ы)|пізд(а|ець)|[еёї]б(ать|ати|аный|аний|учий)|за[еёї]б(ал|али|ав))$`)
var explicit = regexp.MustCompile(`(?i)^(porn(o|ography|ographic)?|nudes?|nudity|naked|sex(ual|y)?|gore|gory|naakt|seks(ueel)?|порно[а-яіїє]*|секс[а-яіїє]*|гол(ая|ый|ые|ий|а|і)|обнаж[её]н[а-я]*)$`)

func cleanIdea(input string) string {
	blocked := false
	text := words.ReplaceAllStringFunc(input, func(word string) string {
		if explicit.MatchString(word) {
			blocked = true
		}
		if swearing.MatchString(word) {
			return " "
		}
		return word
	})
	if blocked || strings.IndexFunc(text, unicode.IsLetter) < 0 {
		return ""
	}
	return strings.TrimLeft(strings.Join(strings.Fields(text), " "), " ,!?.;:–—-")
}
