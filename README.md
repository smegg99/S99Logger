# S99Logger

`s99logger` is a small structured Go logger built around typed events,
human-readable console output, JSON logs, and optional localization.

Console logs are colored by default when writing to a terminal. JSON logs keep
stable machine fields such as `message_id` and `service`.

## Features

- Typed app-owned events.
- A `log/slog` handler for libraries that log through slog.
- Console, JSON, and multi-sink in the core package; `MinLevel` gives each sink its own level.
- Process-wide default logger with a one-call `rotation.Configure` setup.
- Integrated i18n and log rotation.
- `rotation.Read` returns the records of a rotated JSON log, filtered or as they arrive.
- `loglevel` picks the level from a flag, an environment variable or the terminal.
- `logtest` captures the default logger's records in a test.
- Configurable console prefixes, service prefix, and colors.
- Optional context as the last log argument for per-request language.
- Translation coverage checks with `Translator.Verify`.

## Install

```sh
go get github.com/smegg99/s99logger
```

## Shape

Log calls are event-first. Context is optional and goes last when needed.

```go
event := s99logger.NewEvent("server_starting", s99logger.Int("port", 8080))
logger.Info(event)
logger.Info(event, s99logger.LanguageContext("pl"))
```

For named app events, wrap `NewEvent` in a small function. For plural
translations, use `s99logger.NewPluralEvent`.

## Global logger

For apps that would rather not thread a `*Logger` through every call, the
package keeps a process-wide default. `rotation.Configure` builds a console
logger (plus a rotating JSON file sink when `EnableFiles` is set) and installs
it; `Close` releases the file sink at shutdown.

```go
if err := rotation.Configure(rotation.Config{
    Service:     "api",
    Level:       "info",
    EnableFiles: true,
    Directory:   "logs",
}); err != nil {
    panic(err)
}
defer s99logger.Close()

s99logger.Info(s99logger.NewEvent("server_starting", s99logger.Int("port", 8080)))
```

`s99logger.Default()` returns the installed logger when you need a `*Logger`
value (e.g. to derive a request-scoped child with `With`), and `SetDefault`
swaps it directly when you build sinks yourself. The default is usable before
configuration: it writes to stderr at debug level.

`ParseLevel` reads a level name from config or flags: `debug`, `info`, `warn`
(or `warning`) and `error`, trimmed and in any case. It reports `false` for
anything else, so a typo is an error, not a silent info; `rotation.Configure`
returns that error for an unknown `Level`. `MinLevel(sink, level)` wraps one
sink so it drops records below its own level, for example a console at info
beside a debug file.

Attributes that JSON cannot encode (a NaN, a channel) are written as text, and
errors as their message, so the record is never lost. A rotating sink drops
writes after `Close`.

`Fatal` logs at error level, releases the sinks so the record reaches disk, and
exits with status 1. Deferred functions do not run, so keep it to startup
failures the application cannot continue past.

Use `examples/` for complete, runnable code.

## Sinks

A `Sink` receives each resolved `Record`. Every sink here is safe for
concurrent use, and the logger discards a sink's error.

| Sink | Writes |
| --- | --- |
| `NewConsoleSink(w)` | one human-readable line per record; colored only when `w` is a terminal |
| `NewJSONSink(w)` | one JSON object per line, time in UTC RFC 3339 |
| `MultiSink(sinks...)` | every record to each sink |
| `MinLevel(sink, level)` | records at `level` or above to `sink` |
| `rotation.New(opts)` | JSON to `opts.Directory/opts.Filename`, rotated daily at `RotateAt` and by `MaxSizeMB`; old files compressed with `gzip` unless `Compression` says `none` or `zstd`, and any other value is an error; writes after `Close` are dropped |
| `rotation.Deferred` | the same file, from `Open` on; until then it holds the records in memory |

`rotation.Configure` uses the same defaults as `rotation.New`.

`rotation.Deferred` is for a program that must not touch the log file at once,
such as a second instance that hands over to the first and ends. `Set` gives the
options as soon as they are known, `Open` writes the held records and creates the
file, and `Path` names it before that. `Close` opens the file if `Open` never ran,
so a failed start still reaches it; without a `Directory` it drops the records.

```go
file := &rotation.Deferred{}
s99logger.SetDefault(s99logger.New(s99logger.MultiSink(console, file), opts), file)
file.Set(rotation.Options{Directory: dir, Filename: "app.log"})
// Once this process is known to be the one that runs:
err := file.Open()
```

## Reading a log file

`rotation.Read` returns the records that a rotating sink wrote, oldest first and
through the rotated files. `Last`, `Since` and `MinLevel` choose the records, and
`Follow` goes on with new ones until the context ends. A record keeps its id and
attributes, so `Translator.Reword` can say it again in the reader's language.

```go
for record, err := range rotation.Read(ctx, rotation.ReadOptions{Path: path, Last: 100}) {
    // ...
}
```

## slog

`Logger.SlogHandler(id)` adapts the logger for libraries that log through
`log/slog`, such as Wails. Each slog record becomes event `id` with the slog
message under `detail`; slog groups become dotted keys, and errors their text.
`Logger.Enabled(level)` reports whether the logger passes a record at `level` to
its sink; a `MinLevel` sink further down may still drop it.

```go
slog.SetDefault(slog.New(s99logger.Default().SlogHandler("runtime")))
```

## Level choice

`loglevel.Choose(named, env, terminal)` returns the level and where it came from:
the flag when given, then the environment variable's value, else debug on a
terminal and info otherwise. The program reads its own flag and variable. A value
that is not a level is left in `Ignored`, so the program can say so.

```go
choice := loglevel.Choose(flag, os.Getenv("APP_LOG"), term.IsTerminal(int(os.Stderr.Fd())))
```

## Tests

`logtest.Capture(t)` sends the default logger's records to the test and puts the
previous logger back when it ends, so that test must not run in parallel. `Of(id)`
returns the records of one event, and `Get(key)` an attribute as text.

```go
records := logtest.Capture(t)
// ...
if lines := records.Of("server_starting"); len(lines) != 1 { ... }
```

## Examples

Run any example with `go run ./examples/name`.

| Example | Shows |
| --- | --- |
| [`minimal`](./examples/minimal) | console logging with `NewEvent` |
| [`global`](./examples/global) | process-wide default logger via `rotation.Configure` |
| [`basic`](./examples/basic) | TOML translations with go-i18n |
| [`pluralization`](./examples/pluralization) | plural messages selected by event count |
| [`mixedformats`](./examples/mixedformats) | JSON, TOML, and YAML locale files together |
| [`localizedprefixes`](./examples/localizedprefixes) | language-specific console prefixes/colors |
| [`consoleprefixes`](./examples/consoleprefixes) | custom console prefixes, colors, and service style |
| [`jsonstdout`](./examples/jsonstdout) | newline-delimited JSON |
| [`multisink`](./examples/multisink) | console and JSON from one log call |
| [`rotatingfile`](./examples/rotatingfile) | optional `rotation` package for daily JSON files |
| [`scopedattrs`](./examples/scopedattrs) | `Logger.With` and `Options.MinLevel` |
| [`verifytranslations`](./examples/verifytranslations) | `Translator.Verify` coverage check |
| [`customsink`](./examples/customsink) | implementing `Sink` |

## License

MIT
