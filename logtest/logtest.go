// logtest/logtest.go

// Package logtest captures the process-wide s99logger output for tests.
package logtest

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/smegg99/s99logger"
)

// Records are the lines written since Capture.
type Records struct {
	// mu guards list, because the logger writes from any goroutine.
	mu   sync.Mutex
	list []s99logger.Record
}

// Capture sends the default logger's lines to the returned records, so its test must not run in parallel.
func Capture(t testing.TB) *Records {
	t.Helper()
	previous := s99logger.Default()
	r := &Records{}
	s99logger.SetDefault(s99logger.New(r, s99logger.Options{Service: "test"}))
	t.Cleanup(func() { s99logger.SetDefault(previous) })
	return r
}

// Write takes one record as the sink of the logger.
func (r *Records) Write(_ context.Context, rec s99logger.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, rec)
	return nil
}

// Of returns the records of one message, in order.
func (r *Records) Of(id string) []Line {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Line
	for _, rec := range r.list {
		if string(rec.MessageID) == id {
			out = append(out, Line{rec})
		}
	}
	return out
}

// All returns every record, in order.
func (r *Records) All() []Line {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Line, 0, len(r.list))
	for _, rec := range r.list {
		out = append(out, Line{rec})
	}
	return out
}

// Line is one record, read by its attributes.
type Line struct{ s99logger.Record }

// Get returns an attribute's value as text, and whether the line has it.
func (l Line) Get(key string) (string, bool) {
	for _, attr := range l.Attrs {
		if attr.Key == key {
			return fmt.Sprint(attr.Value), true
		}
	}
	return "", false
}

// Text returns the message id, the message and every attribute as one text, for a search.
func (l Line) Text() string {
	out := string(l.MessageID) + " " + l.Message
	for _, attr := range l.Attrs {
		out += fmt.Sprintf(" %s=%v", attr.Key, attr.Value)
	}
	return out
}
