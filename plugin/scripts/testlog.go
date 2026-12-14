package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// testlogMagic starts every test log; see testing/internal/testdeps.
const testlogMagic = "# test log\n"

// access is what a test log says a package did to one path.
type access struct {
	opened  bool
	statted bool
}

// pkgLog is one test binary's log: the directory it ran in and the absolute,
// cleaned paths it opened or stat'd.
type pkgLog struct {
	dir   string
	paths map[string]*access
}

// parseTestLog reads a log written by -test.testlogfile. Relative paths are
// resolved against dir and every later chdir, as cmd/go does. It is strict:
// a log without the header, cut off mid-line, or with an unknown operation
// is an error.
func parseTestLog(data []byte, dir string) (*pkgLog, error) {
	if len(data) == 0 {
		return nil, errors.New("the test log is empty: the test binary stopped before m.Run started the log")
	}
	if !bytes.HasPrefix(data, []byte(testlogMagic)) {
		return nil, errors.New("the test log doesn't start with the testing package's header")
	}
	if data[len(data)-1] != '\n' {
		return nil, errors.New("the test log was cut off mid-line")
	}
	l := &pkgLog{dir: dir, paths: map[string]*access{}}
	pwd := dir
	lines := strings.Split(string(data[len(testlogMagic):]), "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		op, name, ok := strings.Cut(line, " ")
		if !ok || name == "" {
			return nil, fmt.Errorf("line %d of the test log is malformed: %q", i+2, truncate(line, 80))
		}
		switch op {
		case "getenv":
		case "chdir":
			if !filepath.IsAbs(name) {
				name = filepath.Join(pwd, name)
			}
			pwd = filepath.Clean(name)
		case "open", "stat":
			if !filepath.IsAbs(name) {
				name = filepath.Join(pwd, name)
			}
			name = filepath.Clean(name)
			a := l.paths[name]
			if a == nil {
				a = &access{}
				l.paths[name] = a
			}
			if op == "open" {
				a.opened = true
			} else {
				a.statted = true
			}
		default:
			return nil, fmt.Errorf("line %d of the test log has an unknown operation %q", i+2, op)
		}
	}
	return l, nil
}

// readLogs reads every log the -exec wrapper wrote to logDir.
func readLogs(logDir string) ([]*pkgLog, error) {
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return nil, err
	}
	var logs []*pkgLog
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		base := strings.TrimSuffix(e.Name(), ".log")
		dir, err := os.ReadFile(filepath.Join(logDir, base+".dir"))
		if err != nil {
			return nil, fmt.Errorf("test log %s has no directory record: %v", e.Name(), err)
		}
		data, err := readAllFile(filepath.Join(logDir, e.Name()))
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			// The binary ended before m.Run started the log; checkLogs
			// reports the package with what it printed.
			continue
		}
		l, err := parseTestLog(data, string(dir))
		if err != nil {
			return nil, fmt.Errorf("test binary run in %s: %v", string(dir), err)
		}
		logs = append(logs, l)
	}
	return logs, nil
}

// canon returns p with symlinks resolved when that works, so paths read
// through a symlinked directory match the files found on disk.
func canon(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	// For a path that doesn't exist, resolve the parent.
	if r, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(r, filepath.Base(p))
	}
	return filepath.Clean(p)
}
