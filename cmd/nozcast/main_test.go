package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/config"
)

func testEnv(t *testing.T, overrides map[string]string) func(string) string {
	t.Helper()
	env := map[string]string{
		"NOZCAST_ADDR":          "127.0.0.1:0",
		"NOZCAST_DATA_DIR":      t.TempDir(),
		"NOZCAST_DOWNLOADS_DIR": t.TempDir(),
		"NOZCAST_PUBLIC_URL":    "http://127.0.0.1",
	}
	for k, v := range overrides {
		env[k] = v
	}
	return func(key string) string { return env[key] }
}

// stopOnLog keeps the log and asks for the shutdown when a line contains text.
// It needs no lock: slog writes one line at a time.
type stopOnLog struct {
	bytes.Buffer
	text string
	stop context.CancelFunc
}

func (w *stopOnLog) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte(w.text)) {
		w.stop()
	}
	return w.Buffer.Write(p)
}

// startAndStop runs the server until it has started and returns its log.
func startAndStop(t *testing.T, env func(string) string) string {
	t.Helper()
	return runUntil(t, env, "server started")
}

// runUntil runs the server until its log contains text.
func runUntil(t *testing.T, env func(string) string, text string) string {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	out := &stopOnLog{text: text, stop: stop}
	if err := run(ctx, nil, env, out, io.Discard); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	return out.String()
}

func TestRunLogsStartAsJSONAndStopsCleanly(t *testing.T) {
	first, rest, _ := strings.Cut(startAndStop(t, testEnv(t, nil)), "\n")

	var entry map[string]any
	if err := json.Unmarshal([]byte(first), &entry); err != nil {
		t.Fatalf("first log line %q is not JSON: %v", first, err)
	}
	if addr, _ := entry["addr"].(string); !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Errorf("log entry = %v, want the listen address in addr", entry)
	}
	if !strings.Contains(rest, "server stopped") {
		t.Errorf("log = %q, want server stopped", rest)
	}
}

func TestLoggerHonoursFormatAndLevel(t *testing.T) {
	var out bytes.Buffer
	logger := newLogger(&out, config.Config{LogFormat: "text", LogLevel: slog.LevelWarn})
	logger.Info("quiet")
	logger.Warn("loud")

	if got := out.String(); strings.Contains(got, "quiet") || !strings.Contains(got, "level=WARN msg=loud") {
		t.Errorf("log = %q, want only the warning, as text", got)
	}
}

func TestRunFailsOnInvalidConfig(t *testing.T) {
	env := testEnv(t, map[string]string{"NOZCAST_DOWNLOADS_DIR": "/nonexistent/nas"})

	err := run(t.Context(), nil, env, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "NOZCAST_DOWNLOADS_DIR") {
		t.Errorf("run() error = %v, want it to name NOZCAST_DOWNLOADS_DIR", err)
	}
}

func TestRunFailsWhenPortIsTaken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	env := testEnv(t, map[string]string{"NOZCAST_ADDR": ln.Addr().String()})

	if err := run(t.Context(), nil, env, io.Discard, io.Discard); err == nil {
		t.Error("run() error = nil, want an error for a port already in use")
	}
}
