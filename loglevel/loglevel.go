// loglevel/loglevel.go

// Package loglevel picks a program's level: its flag, its environment variable, else debug on a terminal, info otherwise.
package loglevel

import (
	"strings"

	"github.com/smegg99/s99logger"
)

// Where a level came from, as a start-up line can say it.
const (
	FromFlag        = "flag"
	FromEnv         = "env"
	FromTerminal    = "terminal"
	FromNotTerminal = "not-terminal"
)

// Choice is the level a program logs at and where it came from.
type Choice struct {
	Level s99logger.Level
	From  string
	// Ignored is a value of the variable that is not a level. The default is used in its place.
	Ignored string
}

// Choose takes named (the flag, nil when not given), then env (the variable's value), then the default for terminal.
func Choose(named *s99logger.Level, env string, terminal bool) Choice {
	if named != nil {
		return Choice{Level: *named, From: FromFlag}
	}
	choice := Choice{Level: s99logger.LevelInfo, From: FromNotTerminal}
	if terminal {
		choice = Choice{Level: s99logger.LevelDebug, From: FromTerminal}
	}
	// A shell's NAME= leaves an empty variable, which counts as not set.
	if value := strings.TrimSpace(env); value != "" {
		level, ok := s99logger.ParseLevel(value)
		if !ok {
			choice.Ignored = env
			return choice
		}
		return Choice{Level: level, From: FromEnv}
	}
	return choice
}
