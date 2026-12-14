package main

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// finding is one problem fixturegap reports.
type finding struct {
	Severity string   `json:"severity"`
	Code     string   `json:"code"`
	Path     string   `json:"path"`
	Files    []string `json:"files"`
	Package  string   `json:"package,omitempty"`
	Message  string   `json:"message"`
	Fix      string   `json:"fix"`
}

// usage sums up how the tests used the fixtures.
type usage struct {
	opened   map[string]bool // canonical path
	statted  map[string]bool
	embedded map[string]bool
}

// collectUsage merges the logs and the embedded files of every package.
func collectUsage(pkgs []*pkg, logs []*pkgLog) *usage {
	u := &usage{opened: map[string]bool{}, statted: map[string]bool{}, embedded: map[string]bool{}}
	for _, p := range pkgs {
		for _, list := range [][]string{p.EmbedFiles, p.TestEmbedFiles, p.XTestEmbedFiles} {
			for _, f := range list {
				u.embedded[canon(filepath.Join(p.Dir, filepath.FromSlash(f)))] = true
			}
		}
	}
	for _, l := range logs {
		for p, a := range l.paths {
			c := canon(p)
			if a.opened {
				u.opened[c] = true
			}
			if a.statted {
				u.statted[c] = true
			}
		}
	}
	return u
}

// report is everything printed.
type report struct {
	Version  string    `json:"version"`
	Dir      string    `json:"dir"`
	Packages int       `json:"packages"`
	Tests    int       `json:"tests"`
	Skipped  int       `json:"skipped"`
	Roots    int       `json:"testdataDirs"`
	Fixtures int       `json:"fixtures"`
	Read     int       `json:"read"`
	Embedded int       `json:"embedded"`
	Ignored  int       `json:"ignored"`
	Unread   int       `json:"unread"`
	Findings []finding `json:"findings"`
}

// check classifies every fixture and builds the findings.
func check(dir string, pkgs []*pkg, res map[string]*pkgResult, fixtures []*fixture, roots []string, lits []literal, u *usage) *report {
	rep := &report{Version: version, Dir: dir, Roots: len(roots), Fixtures: len(fixtures), Findings: []finding{}}
	for _, p := range pkgs {
		if p.hasTests() {
			rep.Packages++
		}
		if r := res[p.ImportPath]; r != nil {
			rep.Tests += len(r.passed)
			rep.Skipped += len(r.skipped)
		}
	}

	var never []*fixture
	for _, f := range fixtures {
		switch {
		case u.opened[f.canon]:
			rep.Read++
			continue
		case u.embedded[f.canon]:
			rep.Embedded++
			continue
		}
		rep.Unread++
		base := path.Base(f.rel)
		named := namedAt(lits, base)
		pkgName := ""
		if f.owner != nil {
			pkgName = f.owner.ImportPath
		}
		skipNote := skipNote(f.owner, res)
		switch {
		case u.statted[f.canon]:
			msg := "a test stat'd it but no test opened it; filepath.Walk stats every file it visits, so a walk that filters by name or extension does this"
			if named != "" {
				msg += "; it is named at " + named
			}
			rep.Findings = append(rep.Findings, finding{
				Severity: "WARN", Code: "stat-only", Path: f.rel, Files: []string{f.rel}, Package: pkgName,
				Message: msg + skipNote,
				Fix:     "check the walk's filter or the test's file list; delete the file if no test should read it",
			})
		case named != "":
			rep.Findings = append(rep.Findings, finding{
				Severity: "WARN", Code: "named-not-read", Path: f.rel, Files: []string{f.rel}, Package: pkgName,
				Message: "named at " + named + ", but no test opened or embedded it in this run; a skipped test, a read in init or in TestMain before m.Run, or a subprocess may read it" + skipNote,
				Fix:     "run with what the skipped tests need, or remove the reference and the file if the code is dead",
			})
		default:
			never = append(never, f)
		}
	}

	rep.Findings = append(rep.Findings, groupNever(never, fixtures, res)...)

	sort.SliceStable(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		if a.Severity != b.Severity {
			return a.Severity == "ERROR"
		}
		if a.Code != b.Code {
			return codeOrder(a.Code) < codeOrder(b.Code)
		}
		return a.Path < b.Path
	})
	return rep
}

func codeOrder(c string) int {
	switch c {
	case "never-read":
		return 0
	case "stat-only":
		return 1
	case "named-not-read":
		return 2
	}
	return 3
}

// skipNote names the tests skipped in the package that owns the testdata
// directory, since one of them may be the reader.
func skipNote(owner *pkg, res map[string]*pkgResult) string {
	if owner == nil {
		return ""
	}
	r := res[owner.ImportPath]
	if r == nil || len(r.skipped) == 0 {
		return ""
	}
	var parts []string
	for _, t := range r.skipped {
		if m := r.skipMsg[t]; m != "" {
			parts = append(parts, fmt.Sprintf("%s (%q)", t, truncate(m, 80)))
		} else {
			parts = append(parts, t)
		}
	}
	return "; skipped in " + owner.ImportPath + ": " + strings.Join(firstN(parts, 3), ", ")
}

// groupNever turns never-read files into findings, one per directory when
// every fixture under that directory was never read.
func groupNever(never, all []*fixture, res map[string]*pkgResult) []finding {
	if len(never) == 0 {
		return nil
	}
	total := map[string]int{}
	unread := map[string]int{}
	for _, f := range all {
		for d := path.Dir(f.rel); ; d = path.Dir(d) {
			total[d]++
			if d == f.root || d == "." || d == "/" {
				break
			}
		}
	}
	for _, f := range never {
		for d := path.Dir(f.rel); ; d = path.Dir(d) {
			unread[d]++
			if d == f.root || d == "." || d == "/" {
				break
			}
		}
	}
	// The highest directory, up to the testdata root, in which every file is
	// unread and that holds at least two files.
	groupOf := func(f *fixture) string {
		best := ""
		for d := path.Dir(f.rel); ; d = path.Dir(d) {
			if unread[d] == total[d] && total[d] >= 2 {
				best = d
			}
			if d == f.root || d == "." || d == "/" {
				break
			}
		}
		return best
	}
	groups := map[string][]*fixture{}
	var order []string
	for _, f := range never {
		key := groupOf(f)
		if key == "" {
			key = f.rel
		} else {
			key += "/"
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], f)
	}
	sort.Strings(order)
	var out []finding
	for _, key := range order {
		fs := groups[key]
		var files []string
		for _, f := range fs {
			files = append(files, f.rel)
		}
		if strings.HasSuffix(key, "/") {
			key = commonDir(files) + "/"
		}
		pkgName := ""
		if fs[0].owner != nil {
			pkgName = fs[0].owner.ImportPath
		}
		msg := "no test opened, stat'd or embedded it, and no string in the Go source names it"
		p := key
		if strings.HasSuffix(key, "/") {
			p = fmt.Sprintf("%s (%d files)", key, len(fs))
			msg = fmt.Sprintf("no test opened, stat'd or embedded any of its %d files, and no string in the Go source names them", len(fs))
		}
		out = append(out, finding{
			Severity: "ERROR", Code: "never-read", Path: p, Files: files, Package: pkgName,
			Message: msg + skipNote(fs[0].owner, res),
			Fix:     "a test whose glob or file list no longer matches passes without these cases: fix the test so it reads them, or delete them if no test should",
		})
	}
	return out
}

// commonDir returns the deepest directory that holds all the files.
func commonDir(files []string) string {
	d := path.Dir(files[0])
	for _, f := range files[1:] {
		for d != "." && !strings.HasPrefix(f, d+"/") {
			d = path.Dir(d)
		}
	}
	return d
}
