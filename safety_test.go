package main

import (
	"errors"
	"strings"
	"testing"
)

func TestKidIdeas(t *testing.T) {
	for input, want := range map[string]string{
		"Oh, crap! My wheels!":     "Oh, crap! My wheels!",
		"Блин! Опять камень!":      "Блин! Опять камень!",
		"Verdorie! Weer een muur!": "Verdorie! Weer een muur!",
		"Дідько! Моє колесо!":      "Дідько! Моє колесо!",

		"FUCKING make it green!":       "make it green!",
		"блядь, сделай faster":         "сделай faster",
		"godverdomme maak de bal rood": "maak de bal rood",
		"бляха зроби швидше":           "зроби швидше",
		"shit! сука...":                "", "?": "", "add gore": "", "добавь порно": "", "maak het naakt": "",
		"add a cockpit and a glass bridge": "add a cockpit and a glass bridge",
	} {
		if got := cleanIdea(input); got != want {
			t.Errorf("%q => %q, want %q", input, got, want)
		}
	}
	if !strings.Contains(instructions, childSafety) || childSafety == "" {
		t.Fatal("missing child rules")
	}
	if g, err := change(starter, "fuck!"); g != starter || !errors.Is(err, ignoredIdea) {
		t.Fatal("should ignore without request")
	}
}

func TestStripTranscriptArtifacts(t *testing.T) {
	for input, want := range map[string]string{
		"Субтитры сделал DimaTorzok":                                   "",
		"Субтитры создавал DimaTorzok.":                                 "",
		"Редактор субтитров А.Семкин Корректор А.Егорова":               "",
		"Сделай корабль синим. Субтитры сделал DimaTorzok.":             "Сделай корабль синим.",
		"Добавь больше звёзд! Спасибо за просмотр!":                     "Добавь больше звёзд!",
		"Подписывайтесь на мой канал!":                                  "",
		"Subtitles by Amara.org community":                              "",
		"Make it faster. Thanks for watching!":                          "Make it faster.",
		"Ondertiteling door iemand":                                     "",
		"(silence) maak de raket blauw [music]":                         "maak de raket blauw",
		"Субтитри створив хтось. Зроби гру швидшою":                     "Зроби гру швидшою",
		"Продолжение следует...":                                        "",
	} {
		got := cleanIdea(stripTranscriptArtifacts(input))
		if got != want {
			t.Errorf("cleanIdea(stripTranscriptArtifacts(%q)) = %q, want %q", input, got, want)
		}
	}
}
