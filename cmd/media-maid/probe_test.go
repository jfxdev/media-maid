package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProbeWritable(t *testing.T) {
	dir := t.TempDir()
	if err := probeWritable(dir); err != nil {
		t.Fatalf("writable dir: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("probe left entries behind: %v", entries)
	}

	// A read-only folder (the root-owned bind-mount source of issue #15)
	// fails the probe instead of the first organize.
	ro := filepath.Join(dir, "ro")
	if err := os.Mkdir(ro, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ro, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(ro, 0o755) })
	if os.Getuid() == 0 {
		t.Skip("root writes anyway")
	}
	if err := probeWritable(ro); err == nil {
		t.Error("read-only dir: probe succeeded, want error")
	}
	if entries, _ := os.ReadDir(ro); len(entries) != 0 {
		t.Errorf("failed probe left entries behind: %v", entries)
	}

	if err := probeWritable(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing dir: probe succeeded, want error")
	}
}

func TestLogWriteProbes(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	good := t.TempDir()
	roots := map[string]string{
		"DOWNLOADS_DIR": good, "MOVIES_DIR": filepath.Join(good, "missing"),
		"TV_DIR": good, "STATE_DIR": good,
	}
	logWriteProbes(log, roots)
	out := buf.String()
	if strings.Count(out, "write probe failed") != 1 {
		t.Errorf("want exactly one probe error, got: %s", out)
	}
	for _, want := range []string{`"level":"ERROR"`, `"dir":"MOVIES_DIR"`, `"uid":`, `"gid":`} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %s: %s", want, out)
		}
	}
}
