// rotation/read_test.go

package rotation

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/smegg99/s99logger"
)

func say(t *testing.T, sink s99logger.Sink, at time.Time, level s99logger.Level, id string, attrs ...s99logger.Attr) {
	t.Helper()
	rec := s99logger.Record{Time: at, Level: level, MessageID: s99logger.MessageID(id), Message: "text of " + id, Service: "node", Lang: "pl", Attrs: attrs}
	if err := sink.Write(t.Context(), rec); err != nil {
		t.Fatal(err)
	}
}

func ids(t *testing.T, opts ReadOptions) string {
	t.Helper()
	var out []string
	for rec, err := range Read(t.Context(), opts) {
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(rec.MessageID))
	}
	return strings.Join(out, " ")
}

func TestReadGoesThroughRotatedFiles(t *testing.T) {
	for _, compression := range []string{"none", "gzip", "zstd"} {
		t.Run(compression, func(t *testing.T) {
			dir := t.TempDir()
			sink, err := New(Options{Directory: dir, Filename: "node.log", Compression: compression})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			say(t, sink, now.Add(-3*time.Hour), s99logger.LevelInfo, "first")
			say(t, sink, now.Add(-2*time.Hour), s99logger.LevelWarn, "second")
			if err := sink.Rotate(); err != nil {
				t.Fatal(err)
			}
			say(t, sink, now.Add(-time.Hour), s99logger.LevelDebug, "third")
			say(t, sink, now, s99logger.LevelError, "fourth", s99logger.Int("count", 12000000), s99logger.String("address", "a"))
			if err := sink.Close(); err != nil {
				t.Fatal(err)
			}
			if compression != "none" {
				waitForCompression(t, dir)
			}

			path := filepath.Join(dir, "node.log")
			for _, c := range []struct {
				opts ReadOptions
				want string
			}{
				{ReadOptions{}, "first second third fourth"},
				{ReadOptions{Last: 3}, "second third fourth"},
				{ReadOptions{Last: 1}, "fourth"},
				{ReadOptions{MinLevel: s99logger.LevelWarn}, "second fourth"},
				{ReadOptions{Since: now.Add(-150 * time.Minute)}, "second third fourth"},
			} {
				c.opts.Path = path
				if got := ids(t, c.opts); got != c.want {
					t.Errorf("%+v = %q, want %q", c.opts, got, c.want)
				}
			}
			for rec := range Read(t.Context(), ReadOptions{Path: path, Last: 1}) {
				if rec.Message != "text of fourth" || rec.Service != "node" || rec.Lang != "pl" || !rec.Time.Equal(now) ||
					len(rec.Attrs) != 2 || rec.Attrs[0].Key != "address" || rec.Attrs[1].Value.(interface{ String() string }).String() != "12000000" {
					t.Errorf("record = %+v", rec)
				}
			}
		})
	}
}

// timberjack compresses in the background.
func waitForCompression(t *testing.T, dir string) {
	t.Helper()
	for range 200 {
		plain, _ := filepath.Glob(filepath.Join(dir, "node-*.log"))
		if len(plain) == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the rotated file was not compressed")
}

func TestReadFollowsThroughARotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "node.log")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	seen := make(chan string, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for rec, err := range Read(ctx, ReadOptions{Path: path, Last: 10, Follow: true}) {
			if err != nil {
				t.Error(err)
				return
			}
			seen <- string(rec.MessageID)
		}
	}()
	want := func(id string) {
		t.Helper()
		select {
		case got := <-seen:
			if got != id {
				t.Fatalf("got %s, want %s", got, id)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no %s", id)
		}
	}

	sink, err := New(Options{Directory: dir, Filename: "node.log", Compression: "none"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sink.Close() }()
	say(t, sink, time.Now(), s99logger.LevelInfo, "first")
	want("first")
	say(t, sink, time.Now(), s99logger.LevelInfo, "before")
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	say(t, sink, time.Now(), s99logger.LevelInfo, "after")
	want("before")
	want("after")
	stop()
	<-done
}

func TestReadLeavesOutWhatIsNoRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.log")
	if got := ids(t, ReadOptions{Path: path}); got != "" {
		t.Errorf("a missing file has records: %s", got)
	}
	lines := `panic: something
{"time":"2026-05-29T10:30:00Z","level":"info","message_id":"kept"}
{"level":"info","message_id":"without_time"}
{"time":"2026-05-29T10:30:00Z","level":"info","message_id":"cut`
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ids(t, ReadOptions{Path: path}); got != "kept" {
		t.Errorf("records = %q, want kept", got)
	}
}
