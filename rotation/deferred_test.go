// rotation/deferred_test.go

package rotation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/smegg99/s99logger"
)

func write(t *testing.T, sink s99logger.Sink, id s99logger.MessageID) {
	t.Helper()
	if err := sink.Write(context.Background(), s99logger.Record{MessageID: id}); err != nil {
		t.Fatal(err)
	}
}

func TestDeferredWritesTheFileOnlyFromOpen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	sink := &Deferred{}
	write(t, sink, "before_the_options")
	sink.Set(Options{Directory: dir, Filename: "program.log"})
	write(t, sink, "before_open")
	if path := sink.Path(); path != filepath.Join(dir, "program.log") {
		t.Fatalf("path = %q", path)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the log folder exists before Open: %v", err)
	}
	if err := sink.Open(); err != nil {
		t.Fatal(err)
	}
	write(t, sink, "after_open")
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(sink.Path())
	if err != nil {
		t.Fatal(err)
	}
	at := -1
	for _, id := range []string{"before_the_options", "before_open", "after_open"} {
		next := strings.Index(string(body), id)
		if next <= at {
			t.Fatalf("log file = %s, want %s after the records before it", body, id)
		}
		at = next
	}
}

func TestDeferredCloseKeepsTheRecordsOfAFailedStart(t *testing.T) {
	sink := &Deferred{}
	sink.Set(Options{Directory: filepath.Join(t.TempDir(), "logs")})
	write(t, sink, "start_failed")
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(sink.Path()); err != nil || !strings.Contains(string(body), "start_failed") {
		t.Errorf("log file = %s, %v", body, err)
	}
}

func TestDeferredWithoutADirectoryClosesQuietly(t *testing.T) {
	sink := &Deferred{}
	write(t, sink, "start_failed")
	if err := sink.Close(); err != nil {
		t.Errorf("close = %v, want nil: the program named no folder yet", err)
	}
	if path := sink.Path(); path != "" {
		t.Errorf("path = %q, want none", path)
	}
}

func TestDeferredDropsRecordsAfterAFailedOpen(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	sink := &Deferred{}
	sink.Set(Options{Directory: filepath.Join(blocked, "logs")})
	if err := sink.Open(); err == nil {
		t.Fatal("a log folder inside a file was opened")
	}
	write(t, sink, "dropped")
	if len(sink.held) != 0 {
		t.Errorf("%d records held for a file that never opens", len(sink.held))
	}
	if path := sink.Path(); path != "" {
		t.Errorf("path = %q, want none after a failed open", path)
	}
	if err := sink.Close(); err != nil {
		t.Errorf("close after a failed open = %v", err)
	}
}
