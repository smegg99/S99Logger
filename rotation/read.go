// rotation/read.go

package rotation

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/smegg99/s99logger"
)

const followInterval = 250 * time.Millisecond

// ReadOptions says which records of a log file Read returns.
type ReadOptions struct {
	// Path is the active file; the rotated ones lie beside it.
	Path string
	// Last keeps only this many of the newest records. Zero keeps all.
	Last     int
	Since    time.Time
	MinLevel s99logger.Level
	// Follow goes on with new records until the context ends.
	Follow bool
}

// Read returns records that a Sink wrote, oldest first and through rotated files. Lines that hold no record are left
// out, and a missing file has no records.
func Read(ctx context.Context, opts ReadOptions) iter.Seq2[s99logger.Record, error] {
	return func(yield func(s99logger.Record, error) bool) {
		active := &follower{path: opts.Path}
		defer active.close()
		records, err := active.next(opts)
		if err == nil {
			records, err = opts.withOlder(records)
		}
		if opts.Last > 0 && len(records) > opts.Last {
			records = records[len(records)-opts.Last:]
		}
		for {
			for _, rec := range records {
				if !yield(rec, nil) {
					return
				}
			}
			if err != nil {
				yield(s99logger.Record{}, err)
				return
			}
			if !opts.Follow {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(followInterval):
			}
			records, err = active.next(opts)
		}
	}
}

// Rotated files are read newest first and only while more records are wanted.
func (o ReadOptions) withOlder(records []s99logger.Record) ([]s99logger.Record, error) {
	ext := filepath.Ext(o.Path)
	pattern := strings.TrimSuffix(o.Path, ext) + "-*" + ext
	var files []string
	for _, suffix := range []string{"", ".gz", ".zst"} {
		found, err := filepath.Glob(pattern + suffix)
		if err != nil {
			return nil, fmt.Errorf("list rotated logs: %w", err)
		}
		files = append(files, found...)
	}
	// The names carry the time of the rotation.
	slices.Sort(files)
	for _, path := range slices.Backward(files) {
		if o.Last > 0 && len(records) >= o.Last {
			break
		}
		if info, err := os.Stat(path); err != nil || info.ModTime().Before(o.Since) {
			continue
		}
		older, err := o.readRotated(path)
		// Rotation compresses and removes these files at any time.
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return records, err
		}
		records = append(older, records...)
	}
	return records, nil
}

func (o ReadOptions) readRotated(path string) ([]s99logger.Record, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open rotated log: %w", err)
	}
	defer func() { _ = file.Close() }()
	var in io.Reader = file
	switch filepath.Ext(path) {
	case ".gz":
		unzipped, err := gzip.NewReader(file)
		if err != nil {
			return nil, fmt.Errorf("read rotated log %q: %w", path, err)
		}
		in = unzipped
	case ".zst":
		unzipped, err := zstd.NewReader(file)
		if err != nil {
			return nil, fmt.Errorf("read rotated log %q: %w", path, err)
		}
		defer unzipped.Close()
		in = unzipped
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return nil, fmt.Errorf("read rotated log %q: %w", path, err)
	}
	var records []s99logger.Record
	for line := range bytes.Lines(data) {
		records = o.collect(records, line)
	}
	return records, nil
}

// follower reads the active file from where it stopped, and starts again when rotation put a new file in its place.
type follower struct {
	path string
	file *os.File
	in   *bufio.Reader
	// The start of a line whose end is not written yet.
	part []byte
}

func (f *follower) next(opts ReadOptions) ([]s99logger.Record, error) {
	var records []s99logger.Record
	for {
		if f.file == nil {
			file, err := os.Open(f.path)
			if errors.Is(err, fs.ErrNotExist) {
				return records, nil
			}
			if err != nil {
				return records, fmt.Errorf("open log: %w", err)
			}
			f.file, f.in, f.part = file, bufio.NewReader(file), nil
		}
		replaced := f.replaced()
		for {
			line, err := f.in.ReadBytes('\n')
			f.part = append(f.part, line...)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return records, fmt.Errorf("read log: %w", err)
			}
			records = opts.collect(records, f.part)
			f.part = f.part[:0]
		}
		if !replaced {
			return records, nil
		}
		f.close()
	}
}

func (f *follower) replaced() bool {
	now, err := os.Stat(f.path)
	if err != nil {
		return false
	}
	open, err := f.file.Stat()
	return err == nil && !os.SameFile(now, open)
}

func (f *follower) close() {
	if f.file != nil {
		_ = f.file.Close()
		f.file = nil
	}
}

func (o ReadOptions) collect(records []s99logger.Record, line []byte) []s99logger.Record {
	rec, ok := parseRecord(line)
	if !ok || rec.Level < o.MinLevel || rec.Time.Before(o.Since) {
		return records
	}
	return append(records, rec)
}

func parseRecord(line []byte) (s99logger.Record, bool) {
	fields := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(line))
	// A number stays as it was written.
	decoder.UseNumber()
	if decoder.Decode(&fields) != nil {
		return s99logger.Record{}, false
	}
	take := func(key string) string {
		text, _ := fields[key].(string)
		delete(fields, key)
		return text
	}
	at, err := time.Parse(time.RFC3339Nano, take("time"))
	level, known := s99logger.ParseLevel(take("level"))
	if err != nil || !known {
		return s99logger.Record{}, false
	}
	rec := s99logger.Record{
		Time: at, Level: level, Service: take("service"), Lang: take("lang"),
		MessageID: s99logger.MessageID(take("message_id")), Message: take("message"),
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		rec.Attrs = append(rec.Attrs, s99logger.Any(key, fields[key]))
	}
	return rec, true
}
