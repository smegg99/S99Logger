// loglevel/loglevel_test.go

package loglevel_test

import (
	"testing"

	"github.com/smegg99/s99logger"
	"github.com/smegg99/s99logger/loglevel"
)

func TestChoose(t *testing.T) {
	warn, warning := s99logger.LevelWarn, s99logger.LevelWarn
	cases := []struct {
		name     string
		named    *s99logger.Level
		env      string
		terminal bool
		want     loglevel.Choice
	}{
		{"a terminal reads everything", nil, "", true, loglevel.Choice{Level: s99logger.LevelDebug, From: loglevel.FromTerminal}},
		{"a file or a launcher gets info", nil, "", false, loglevel.Choice{Level: s99logger.LevelInfo, From: loglevel.FromNotTerminal}},
		{"the flag wins over everything", &warn, "debug", true, loglevel.Choice{Level: s99logger.LevelWarn, From: loglevel.FromFlag}},
		{"the flag wins over a variable that is not a level", &warning, "verbose", false, loglevel.Choice{Level: s99logger.LevelWarn, From: loglevel.FromFlag}},
		{"the variable wins over the terminal", nil, "info", true, loglevel.Choice{Level: s99logger.LevelInfo, From: loglevel.FromEnv}},
		{"the variable turns a file up", nil, " Debug ", false, loglevel.Choice{Level: s99logger.LevelDebug, From: loglevel.FromEnv}},
		{"an empty variable is not set", nil, "", true, loglevel.Choice{Level: s99logger.LevelDebug, From: loglevel.FromTerminal}},
		{"a variable that is not a level is ignored and said", nil, "verbose", false, loglevel.Choice{Level: s99logger.LevelInfo, From: loglevel.FromNotTerminal, Ignored: "verbose"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := loglevel.Choose(c.named, c.env, c.terminal); got != c.want {
				t.Fatalf("Choose = %+v, want %+v", got, c.want)
			}
		})
	}
}
