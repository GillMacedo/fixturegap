// Command fixturegap runs a Go module's tests with the testing package's
// action log turned on, and lists the files under testdata directories that
// no test opened or embedded.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

const version = "0.1.0"

// errUntrusted marks input fixturegap can't check. It exits 2.
type errUntrusted struct{ msg string }

func (e *errUntrusted) Error() string { return e.msg }

func untrusted(format string, a ...any) error {
	return &errUntrusted{fmt.Sprintf(format, a...)}
}

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(s string) error { *m = append(*m, s); return nil }

func main() {
	if len(os.Args) > 1 && os.Args[1] == execFlag {
		os.Exit(execWrapper(os.Args[2:]))
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("fixturegap", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("dir", ".", "module `directory` to test")
	tags := fl.String("tags", "", "build `tags` passed to go list and go test")
	short := fl.Bool("short", false, "pass -short to go test")
	bench := fl.Bool("bench", false, "also run every benchmark once (-bench . -benchtime 1x), so fixtures only benchmarks read count")
	timeout := fl.String("timeout", "", "go test -timeout `duration`")
	format := fl.String("format", "text", "output format: text or json")
	failOn := fl.String("fail-on", "error", "exit 1 on findings at or above this level: error, warn or never")
	var ignore multiFlag
	fl.Var(&ignore, "ignore", "leave out fixtures whose slash path relative to --dir matches this `regexp` (repeatable)")
	showVersion := fl.Bool("version", false, "print the version")
	fl.Usage = func() {
		fmt.Fprintf(stderr, "usage: fixturegap [flags] [packages]\n\nRuns go test on the packages (default ./...) in --dir and lists files under\ntestdata directories that no test opened or embedded.\n\n")
		fl.PrintDefaults()
	}
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "fixturegap", version)
		return 0
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "fixturegap: --format must be text or json, not %q\n", *format)
		return 2
	}
	switch *failOn {
	case "error", "warn", "never":
	default:
		fmt.Fprintf(stderr, "fixturegap: --fail-on must be error, warn or never, not %q\n", *failOn)
		return 2
	}
	var res []*regexp.Regexp
	for _, s := range ignore {
		re, err := regexp.Compile(s)
		if err != nil {
			fmt.Fprintf(stderr, "fixturegap: bad --ignore %q: %v\n", s, err)
			return 2
		}
		res = append(res, re)
	}
	patterns := fl.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	for _, p := range patterns {
		if strings.HasPrefix(p, "-") {
			fmt.Fprintf(stderr, "fixturegap: flags go before packages: %q\n", p)
			return 2
		}
	}

	rep, err := analyze(*dir, runOptions{tags: *tags, short: *short, timeout: *timeout, bench: *bench}, patterns, res)
	if err != nil {
		var ue *errUntrusted
		if errors.As(err, &ue) {
			fmt.Fprintf(stderr, "fixturegap: can't trust the result, nothing was reported: %s\n", ue.msg)
		} else {
			fmt.Fprintf(stderr, "fixturegap: can't trust the result, nothing was reported: %v\n", err)
		}
		return 2
	}

	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fmt.Fprintf(stderr, "fixturegap: %v\n", err)
			return 2
		}
	} else {
		printText(stdout, rep)
	}
	errs, warns := counts(rep)
	switch {
	case *failOn == "error" && errs > 0:
		return 1
	case *failOn == "warn" && errs+warns > 0:
		return 1
	}
	return 0
}

// analyze lists the packages and fixtures, runs the tests, and checks the
// logs. Every error it returns means nothing can be reported.
func analyze(dir string, opts runOptions, patterns []string, ignore []*regexp.Regexp) (*report, error) {
	fi, err := os.Stat(dir)
	if err != nil {
		return nil, untrusted("--dir %s: %v", dir, err)
	}
	if !fi.IsDir() {
		return nil, untrusted("--dir %s is not a directory", dir)
	}
	pkgs, err := listPackages(dir, opts.tags, patterns)
	if err != nil {
		return nil, untrusted("%v", err)
	}
	withTests := 0
	for _, p := range pkgs {
		if p.hasTests() {
			withTests++
		}
	}
	if withTests == 0 {
		return nil, untrusted("no package in %s has test files, so no test could read a fixture", strings.Join(patterns, " "))
	}
	fixtures, roots, ignored, err := findFixtures(dir, pkgs, ignore)
	if err != nil {
		return nil, untrusted("%v", err)
	}
	if len(fixtures) == 0 {
		if ignored > 0 {
			return nil, untrusted("all %d files under testdata were left out by --ignore or the default rules; nothing to check", ignored)
		}
		return nil, untrusted("no files under testdata directories of the tested packages; nothing to check")
	}
	lits, err := readLiterals(dir, pkgs)
	if err != nil {
		return nil, untrusted("reading Go source: %v", err)
	}

	logDir, err := os.MkdirTemp("", "fixturegap-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(logDir)
	out, errOut, code, err := goTest(dir, logDir, opts, patterns)
	if err != nil {
		return nil, untrusted("%v", err)
	}
	results, err := readEvents(out)
	if err != nil {
		return nil, untrusted("%v; go test stderr: %s", err, firstLines(string(errOut), 4))
	}
	if err := checkRun(pkgs, results, code, errOut); err != nil {
		return nil, untrusted("%v", err)
	}
	logs, err := readLogs(logDir)
	if err != nil {
		return nil, untrusted("%v", err)
	}
	if err := checkLogs(pkgs, results, logs); err != nil {
		return nil, untrusted("%v", err)
	}
	u := collectUsage(pkgs, logs)
	rep := check(dir, pkgs, results, fixtures, roots, lits, u)
	rep.Ignored = ignored
	return rep, nil
}

// checkLogs makes sure every package with tests left a log. A package that
// passed without one ran its binary without m.Run: a TestMain that returned
// or exited early, so its reads weren't seen.
func checkLogs(pkgs []*pkg, res map[string]*pkgResult, logs []*pkgLog) error {
	have := map[string]bool{}
	for _, l := range logs {
		have[canon(l.dir)] = true
	}
	for _, p := range pkgs {
		if !p.hasTests() {
			continue
		}
		if !have[canon(p.Dir)] {
			return fmt.Errorf("%s passed but its test binary wrote no test log: a TestMain that returns or calls os.Exit before m.Run does this (it printed: %s), so its reads can't be seen", p.ImportPath, lastNonEmpty(res[p.ImportPath].output))
		}
	}
	return nil
}

func counts(rep *report) (errs, warns int) {
	for _, f := range rep.Findings {
		if f.Severity == "ERROR" {
			errs++
		} else {
			warns++
		}
	}
	return
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func printText(w io.Writer, rep *report) {
	fmt.Fprintf(w, "fixturegap %s: %s, %s, %s passed, %s skipped; %s in %s",
		rep.Version, rep.Dir, plural(rep.Packages, "package with tests", "packages with tests"),
		plural(rep.Tests, "test", "tests"), fmt.Sprint(rep.Skipped),
		plural(rep.Fixtures, "testdata file", "testdata files"), plural(rep.Roots, "testdata directory", "testdata directories"))
	if rep.Ignored > 0 {
		fmt.Fprintf(w, " (%d left out)", rep.Ignored)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w)
	for _, f := range rep.Findings {
		fmt.Fprintf(w, "%s %s  %s\n", f.Severity, f.Code, f.Path)
		fmt.Fprintf(w, "  %s\n", f.Message)
		fmt.Fprintf(w, "  fix: %s\n\n", f.Fix)
	}
	errs, warns := counts(rep)
	if errs+warns == 0 {
		if rep.Fixtures == 1 {
			fmt.Fprintln(w, "No problems: the tests opened or embedded the one testdata file.")
		} else {
			fmt.Fprintf(w, "No problems: the tests opened or embedded all %d testdata files.\n", rep.Fixtures)
		}
		return
	}
	fmt.Fprintf(w, "%s, %s: %d of %d testdata files were not opened or embedded\n",
		plural(errs, "error", "errors"), plural(warns, "warning", "warnings"), rep.Unread, rep.Fixtures)
}
