//go:build darwin || windows

package main

import (
	"errors"
	"strings"
)

const classifierModel = "typesafe/jev-latest"

// classifyChoice asks typesafe/jev-latest to pick one of the provided labels.
// Falls back cleanly on error so callers can default safely.
func classifyChoice(contextText, question string, choices []string) (string, error) {
	if len(choices) == 0 {
		return "", errors.New("no choices")
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	prompt := "Question: " + question + "\nOptions: " + strings.Join(choices, ", ") + "\nContext:\n" + contextText + "\nRespond with ONLY one exact option."
	err := post("chat/completions", object{
		"model":      classifierModel,
		"max_tokens": 16,
		"messages": []object{
			{"role": "user", "content": prompt},
		},
	}, &out)
	if err != nil || len(out.Choices) == 0 {
		return "", errors.New("classifier unavailable")
	}
	ans := strings.TrimSpace(out.Choices[0].Message.Content)
	lowerAns := strings.ToLower(ans)
	for _, c := range choices {
		if strings.ToLower(c) == lowerAns || strings.Contains(lowerAns, strings.ToLower(c)) {
			return c, nil
		}
	}
	return "", errors.New("unrecognized classifier label")
}

// classifyYesNo asks typesafe/jev-latest a binary yes/no question.
func classifyYesNo(contextText, question string) (bool, error) {
	ans, err := classifyChoice(contextText, question, []string{"yes", "no"})
	if err != nil {
		return false, err
	}
	return ans == "yes", nil
}
