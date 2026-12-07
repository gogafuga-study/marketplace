package search

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

type Hunspell struct {
	dictionaryPath string
	timeout        time.Duration
}

func (h *Hunspell) Suggest(ctx context.Context, word string) ([]string, error) {
	limitedCtx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	cmd := exec.CommandContext(
		limitedCtx,
		"hunspell",
		"-a",
		"-i", "UTF-8",
		"-d", h.dictionaryPath,
	)
	cmd.Stdin = strings.NewReader("^" + word + "\n")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	rows := strings.Split(string(output), "\n")
	for _, line := range rows {
		if strings.HasPrefix(line, "& ") {
			_, suggestions, found := strings.Cut(line, ":")
			if found == false {
				continue
			}
			suggest := strings.Split(suggestions, ",")
			for i := range suggest {
				suggest[i] = strings.TrimSpace(suggest[i])
			}
			return suggest, nil
		}

	}
	return nil, nil
}

func NewHunspell(dictionaryPath string, timeout time.Duration) *Hunspell {
	return &Hunspell{
		dictionaryPath: dictionaryPath,
		timeout:        timeout,
	}
}
