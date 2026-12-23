package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
)

// probeWritable checks that the process can create a folder and a file in
// dir, removing both again. A directory that exists and is readable can
// still refuse every write — bind-mount sources Docker created as root are
// the usual case — and without this probe that only surfaces on the first
// real organize, as a bare "permission denied". The probe goes through
// os.Root, like every library write, and its names are unique per run, so
// it never touches an existing entry.
func probeWritable(dir string) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	sub := ".mediamaid-write-probe-" + rand.Text()[:12]
	if err := root.Mkdir(sub, 0o755); err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	// A probe folder that cannot be removed is itself a write problem:
	// report it instead of silently leaving it behind.
	defer func() {
		if rerr := root.Remove(sub); rerr != nil {
			err = errors.Join(err, fmt.Errorf("remove probe folder: %w", rerr))
		}
	}()
	file := path.Join(sub, "probe")
	f, err := root.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	if err := f.Close(); err != nil {
		root.Remove(file)
		return fmt.Errorf("close file: %w", err)
	}
	if err := root.Remove(file); err != nil {
		return fmt.Errorf("remove probe file: %w", err)
	}
	return nil
}

// logWriteProbes probes each configured folder and logs an ERROR for every
// one the process cannot write to. It never blocks startup: like the
// cross-mount warning, a failed probe is a configuration problem the
// operator can fix (chown, compose user:) while Media Maid keeps running,
// and downloads may legitimately be mounted read-only. STATE_DIR is the
// exception that fails anyway a moment later, when the state store opens.
func logWriteProbes(log *slog.Logger, roots map[string]string) {
	for _, name := range []string{"DOWNLOADS_DIR", "MOVIES_DIR", "TV_DIR", "STATE_DIR"} {
		dir := roots[name]
		if err := probeWritable(dir); err != nil {
			log.Error("write probe failed: the process cannot write to this folder; check its ownership and the compose user:",
				"dir", name, "path", dir, "uid", os.Getuid(), "gid", os.Getgid(), "err", err)
		}
	}
}
