// logtest/logtest_test.go

package logtest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/smegg99/s99logger"
	"github.com/smegg99/s99logger/logtest"
)

func TestCaptureTakesTheDefaultLoggersLinesUntilTheTestEnds(t *testing.T) {
	previous := s99logger.Default()
	t.Run("captured", func(t *testing.T) {
		records := logtest.Capture(t)
		s99logger.Debug(s99logger.NewEvent("plan_opened", s99logger.Int("lessons", 3)))
		s99logger.Error(s99logger.NewEvent("plan_failed", s99logger.Err(errors.New("disk full"))))

		if all := records.All(); len(all) != 2 || all[0].MessageID != "plan_opened" {
			t.Fatalf("records = %+v, want both lines in order", all)
		}
		opened := records.Of("plan_opened")
		if len(opened) != 1 {
			t.Fatalf("plan_opened has %d lines, want 1", len(opened))
		}
		if value, ok := opened[0].Get("lessons"); !ok || value != "3" {
			t.Errorf("lessons = %q, %v; want 3", value, ok)
		}
		if _, ok := opened[0].Get("absent"); ok {
			t.Error("an attribute the line does not have was found")
		}
		if text := records.Of("plan_failed")[0].Text(); !strings.Contains(text, "plan_failed") || !strings.Contains(text, "disk full") {
			t.Errorf("text = %q, want the id and the error", text)
		}
	})
	if s99logger.Default() != previous {
		t.Error("the default logger was not put back")
	}
}
