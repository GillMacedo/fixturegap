package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// execFlag is the first argument when go test runs fixturegap as its -exec
// program. It is not meant for people to use.
const execFlag = "--exec-test-binary"

// logDirEnv tells the -exec wrapper where to write test logs.
const logDirEnv = "FIXTUREGAP_LOGDIR"

// runOptions are the go test settings fixturegap passes through.
type runOptions struct {
	tags    string
	short   bool
	timeout string
	bench   bool
}

// execWrapper runs one test binary, as go test -exec does, with the testing
// package's own action log turned on. It writes the log and the package
// directory to the log directory, and exits with the binary's exit code.
func execWrapper(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "fixturegap: "+execFlag+" needs a test binary")
		return 2
	}
	logDir := os.Getenv(logDirEnv)
	if logDir == "" || !filepath.IsAbs(logDir) {
		fmt.Fprintln(os.Stderr, "fixturegap: "+execFlag+" is only for go test -exec, run by fixturegap")
		return 2
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixturegap: %v\n", err)
		return 2
	}
	f, err := os.CreateTemp(logDir, "pkg-*.log")
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixturegap: %v\n", err)
		return 2
	}
	logPath := f.Name()
	f.Close()
	if err := os.WriteFile(strings.TrimSuffix(logPath, ".log")+".dir", []byte(cwd), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "fixturegap: %v\n", err)
		return 2
	}
	// The log flag goes first, so a positional argument later can't hide it.
	cmdArgs := append([]string{"-test.testlogfile=" + logPath}, args[1:]...)
	cmd := exec.Command(args[0], cmdArgs...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ee.ExitCode() < 0 {
			return 1
		}
		return ee.ExitCode()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "fixturegap: running %s: %v\n", args[0], err)
		return 2
	}
	return 0
}

// quoteExec quotes a path for go test -exec, which splits on spaces and
// understands single and double quotes.
func quoteExec(p string) string {
	if !strings.ContainsAny(p, " \t\n'\"") {
		return p
	}
	if !strings.Contains(p, "'") {
		return "'" + p + "'"
	}
	return `"` + p + `"`
}

// goTest runs go test -json with fixturegap as the -exec program and
// returns its stdout and stderr, and an error only if go test couldn't start.
func goTest(dir, logDir string, opts runOptions, patterns []string) (stdout, stderr []byte, exitCode int, err error) {
	self, err := os.Executable()
	if err != nil {
		return nil, nil, 0, err
	}
	args := []string{"test", "-json", "-count=1", "-exec", quoteExec(self) + " " + execFlag}
	if opts.tags != "" {
		args = append(args, "-tags", opts.tags)
	}
	if opts.short {
		args = append(args, "-short")
	}
	if opts.bench {
		args = append(args, "-bench", ".", "-benchtime", "1x")
	}
	if opts.timeout != "" {
		args = append(args, "-timeout", opts.timeout)
	}
	args = append(args, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), logDirEnv+"="+logDir)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.Bytes(), errb.Bytes(), ee.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, 0, fmt.Errorf("can't run go test: %v", err)
	}
	return out.Bytes(), errb.Bytes(), 0, nil
}

// event is one line of go test -json output.
type event struct {
	Action     string
	Package    string
	Test       string
	Output     string
	ImportPath string
}

// pkgResult is what one package's events show.
type pkgResult struct {
	final     string // pass, fail, skip, or "" if the stream ended first
	passed    []string
	skipped   []string // top-level tests
	skipMsg   map[string]string
	failed    []string
	output    []string // package-level output lines
	ranTests  int
	buildFail bool
}

// readEvents reads go test -json output strictly: every line must be an
// event, and the last line must end with a newline.
func readEvents(data []byte) (map[string]*pkgResult, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("go test printed nothing")
	}
	if data[len(data)-1] != '\n' {
		return nil, errors.New("go test output was cut off: the last line has no line break")
	}
	res := map[string]*pkgResult{}
	get := func(p string) *pkgResult {
		r := res[p]
		if r == nil {
			r = &pkgResult{skipMsg: map[string]string{}}
			res[p] = r
		}
		return r
	}
	lastOut := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	n := 0
	for sc.Scan() {
		n++
		line := sc.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var e event
		if line[0] != '{' || json.Unmarshal(line, &e) != nil || e.Action == "" {
			return nil, fmt.Errorf("line %d of go test output is not a go test -json event: %q", n, truncate(string(line), 120))
		}
		switch e.Action {
		case "build-output":
			continue
		case "build-fail":
			get(e.ImportPath).buildFail = true
			continue
		}
		if e.Package == "" {
			continue
		}
		r := get(e.Package)
		if e.Test == "" {
			switch e.Action {
			case "pass", "fail", "skip":
				r.final = e.Action
			case "output":
				// Before Go 1.24, build errors went to stderr and the
				// package's output only says this.
				if strings.Contains(e.Output, "[build failed]") || strings.Contains(e.Output, "[setup failed]") {
					r.buildFail = true
				}
				r.output = append(r.output, strings.TrimRight(e.Output, "\n"))
			}
			continue
		}
		top := !strings.Contains(e.Test, "/")
		key := e.Package + "\x00" + e.Test
		switch e.Action {
		case "run":
			if top {
				r.ranTests++
			}
		case "output":
			if t := strings.TrimSpace(e.Output); t != "" && !strings.HasPrefix(t, "=== ") && !strings.HasPrefix(t, "--- ") {
				lastOut[key] = t
			}
		case "pass":
			if top {
				r.passed = append(r.passed, e.Test)
			}
		case "skip":
			if top {
				r.skipped = append(r.skipped, e.Test)
				r.skipMsg[e.Test] = skipReason(lastOut[key])
			}
		case "fail":
			r.failed = append(r.failed, e.Test)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading go test output: %v", err)
	}
	return res, nil
}

// skipReason trims the file:line prefix from a t.Skip message.
func skipReason(s string) string {
	if i := strings.Index(s, ": "); i > 0 && strings.Contains(s[:i], ".go:") {
		s = s[i+2:]
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// checkRun refuses a run that didn't fully pass: a failed build or test may
// have stopped before the tests that read fixtures.
func checkRun(pkgs []*pkg, res map[string]*pkgResult, exitCode int, stderr []byte) error {
	var problems []string
	var names []string
	for name := range res {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		r := res[name]
		switch {
		case r.buildFail:
			problems = append(problems, name+" didn't build")
		case len(r.failed) > 0:
			problems = append(problems, fmt.Sprintf("%s failed (%s)", name, strings.Join(firstN(r.failed, 3), ", ")))
		case r.final == "fail":
			problems = append(problems, fmt.Sprintf("%s failed: %s", name, lastNonEmpty(r.output)))
		}
	}
	if len(problems) == 0 && exitCode != 0 {
		problems = append(problems, fmt.Sprintf("go test exited %d: %s", exitCode, firstLines(string(stderr), 4)))
	}
	if len(problems) > 0 {
		msg := strings.Join(firstN(problems, 5), "; ")
		if e := strings.TrimSpace(string(stderr)); e != "" {
			msg += "; go test stderr: " + firstLines(e, 4)
		}
		return fmt.Errorf("the tests didn't pass, so they may have stopped before reading their fixtures: %s", msg)
	}
	for _, p := range pkgs {
		if !p.hasTests() {
			continue
		}
		r := res[p.ImportPath]
		if r == nil || r.final == "" {
			return fmt.Errorf("go test output has no result for %s: the run was cut off or the package wasn't tested", p.ImportPath)
		}
		if r.final != "pass" {
			return fmt.Errorf("%s has test files but go test reported %q for it", p.ImportPath, r.final)
		}
	}
	return nil
}

func firstN(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return append(append([]string{}, s[:n]...), fmt.Sprintf("and %d more", len(s)-n))
}

func lastNonEmpty(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		// Skip the frame lines go test adds around a package's output.
		if t == "" || t == "FAIL" || t == "PASS" || strings.HasPrefix(t, "FAIL\t") || strings.HasPrefix(t, "ok ") || strings.HasPrefix(t, "ok\t") || strings.HasPrefix(t, "testing: warning: no tests to run") {
			continue
		}
		return truncate(t, 160)
	}
	return "no output"
}

// readAllFile reads a file, for logs.
func readAllFile(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
