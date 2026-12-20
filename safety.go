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

// Known STT hallucination artifacts (especially Whisper subtitle credits on silence/noise)
// and non-speech audio-event tags like (silence) or [music].
var transcriptArtifacts = []*regexp.Regexp{
	// Russian / Ukrainian subtitle & outro hallucinations (e.g. "Субтитры сделал DimaTorzok", "Редактор субтитров А.Семкин Корректор А.Егорова")
	regexp.MustCompile(`(?i)(редактор\s+субтитров|корректор(\s+субтитров)?|субтитры\s+(сделал|создавал|делал|подготовил|подготовлены|добавил|написал|перев[её]л)|субтитри\s+(створив|зробив|підготував|переклав))(?:[^!?\n.]|\.\S)*[.!?…]*`),
	regexp.MustCompile(`(?i)(продолжение\s+следует|спасибо\s+за\s+просмотр|подписывайтесь\s+на\s+(мой\s+)?канал|ставьте\s+лайк[и]?|дякую\s+за\s+перегляд|підписуйтесь\s+на\s+канал|далі\s+буде)(?:[^!?\n.]|\.\S)*[.!?…]*`),
	regexp.MustCompile(`(?i)\bdimatorzok\b(?:[^!?\n.]|\.\S)*[.!?…]*`),
	// English / Dutch subtitle & outro hallucinations
	regexp.MustCompile(`(?i)(subtitles?\s+(by|made\s+by|created\s+by)|captioned\s+by|transcribed\s+by|amara\.org|ondertiteling\s+(door|verzorgd\s+door))(?:[^!?\n.]|\.\S)*[.!?…]*`),
	regexp.MustCompile(`(?i)(thanks?\s+for\s+watching|thank\s+you\s+for\s+watching|please\s+subscribe|bedankt\s+voor\s+het\s+kijken|abonneer\s+je\s+op\s+het\s+kanaal)(?:[^!?\n.]|\.\S)*[.!?…]*`),
	// Non-speech audio event tags emitted by STT models (e.g. "(silence)", "[music]", "(background noise)")
	regexp.MustCompile(`(?i)[\(\[]\s*(silence|music|noise|background\s+noise|applause|laughter|sigh|cough|breathing|inaudible|тишина|музыка|шум|смех)\s*[\)\]]`),
}

func stripTranscriptArtifacts(input string) string {
	text := input
	for _, re := range transcriptArtifacts {
		text = re.ReplaceAllString(text, " ")
	}
	return strings.TrimSpace(strings.Join(strings.Fields(text), " "))
}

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
