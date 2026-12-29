// rotation/deferred.go

package rotation

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"sync"

	"github.com/smegg99/s99logger"
)

// Deferred holds records in memory until Open, so a process that ends before it, such as a second instance of an app,
// never writes the file. The zero value is ready to use.
type Deferred struct {
	// mu guards every field below.
	mu   sync.Mutex
	opts Options
	sink *Sink
	held []s99logger.Record
	// opened is set even when Open fails. Later records are then dropped.
	opened bool
}

var _ s99logger.Sink = (*Deferred)(nil)

// Set gives the options that Open passes to New. After Open it does nothing.
func (d *Deferred) Set(opts Options) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.opened {
		d.opts = opts
	}
}

// Path is the log file, also before Open; empty when no Directory is set or Open failed.
func (d *Deferred) Path() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.opts.Directory == "" || d.opened && d.sink == nil {
		return ""
	}
	return filepath.Join(d.opts.Directory, cmp.Or(d.opts.Filename, defaultFilename))
}

// Write holds rec until Open and writes it to the file after.
func (d *Deferred) Write(ctx context.Context, rec s99logger.Record) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.sink != nil:
		return d.sink.Write(ctx, rec)
	case !d.opened:
		d.held = append(d.held, rec)
	}
	return nil
}

// Open creates the file and writes the held records first; only the first call does anything.
func (d *Deferred) Open() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.opened {
		return nil
	}
	d.opened = true
	held := d.held
	d.held = nil
	sink, err := New(d.opts)
	if err != nil {
		return err
	}
	d.sink = sink
	for _, rec := range held {
		_ = sink.Write(context.Background(), rec)
	}
	return nil
}

// Close opens the file when Open never ran, so the records of a failed start reach it, unless no Directory is set.
func (d *Deferred) Close() error {
	if err := d.Open(); err != nil && !errors.Is(err, errDirectoryRequired) {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sink == nil {
		return nil
	}
	return d.sink.Close()
}
