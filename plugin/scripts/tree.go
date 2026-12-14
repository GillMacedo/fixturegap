package main

import (
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// fixture is one file under a testdata directory.
type fixture struct {
	abs   string // absolute path as found on disk
	canon string // with symlinks resolved
	rel   string // slash path relative to --dir
	root  string // slash path of its testdata directory, relative to --dir
	owner *pkg   // the package whose directory holds the testdata directory, or nil
}

// defaultSkip reports files that are kept in testdata for people or git,
// not for tests.
func defaultSkip(base string) bool {
	switch base {
	case ".gitkeep", ".keep", ".gitignore", ".gitattributes":
		return true
	}
	return strings.HasPrefix(strings.ToLower(base), "readme")
}

// findFixtures lists the files in every testdata directory that the listed
// packages' tests could be expected to read: the one in each package's
// directory, and those in parent directories up to the module root, all
// inside dir. It returns the fixtures, the testdata roots, and how many files
// the default rules and --ignore left out.
func findFixtures(dir string, pkgs []*pkg, ignore []*regexp.Regexp) ([]*fixture, []string, int, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, nil, 0, err
	}
	canonDir := canon(absDir)
	owners := map[string]*pkg{}
	roots := map[string]bool{}
	for _, p := range pkgs {
		pd := canon(p.Dir)
		owners[pd] = p
		mod := canon(p.Module.Dir)
		for d := pd; ; d = filepath.Dir(d) {
			if !within(d, canonDir) {
				break
			}
			td := filepath.Join(d, "testdata")
			if fi, err := os.Stat(td); err == nil && fi.IsDir() {
				roots[td] = true
			}
			if d == mod || d == filepath.Dir(d) {
				break
			}
		}
	}
	var rootList []string
	for r := range roots {
		rootList = append(rootList, r)
	}
	sort.Strings(rootList)
	var out []*fixture
	skipped := 0
	var relRoots []string
	for _, r := range rootList {
		relRoot := relSlash(canonDir, r)
		relRoots = append(relRoots, relRoot)
		owner := owners[filepath.Dir(r)]
		err := filepath.WalkDir(r, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				fi, err := os.Stat(p)
				if err != nil || fi.IsDir() {
					return nil // a broken link or a link to a directory
				}
			} else if !d.Type().IsRegular() {
				return nil
			}
			rel := relSlash(canonDir, p)
			if defaultSkip(d.Name()) || matchesAny(ignore, rel) {
				skipped++
				return nil
			}
			out = append(out, &fixture{abs: p, canon: canon(p), rel: rel, root: relRoot, owner: owner})
			return nil
		})
		if err != nil {
			return nil, nil, 0, fmt.Errorf("reading %s: %v", r, err)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, relRoots, skipped, nil
}

func matchesAny(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// within reports whether p is root or inside it.
func within(p, root string) bool {
	if p == root {
		return true
	}
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func relSlash(base, p string) string {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

// literal is a string constant in Go source and where it is.
type literal struct {
	parts []string // path components; globs kept as written
	path  bool     // the string has a path separator
	pos   string   // file:line relative to --dir
}

// readLiterals returns every string literal in the listed packages' Go
// files, test files and files left out by build constraints included, so a
// fixture read only under -tags integration is named.
func readLiterals(dir string, pkgs []*pkg) ([]literal, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	canonDir := canon(absDir)
	var out []literal
	for _, p := range pkgs {
		var files []string
		for _, list := range [][]string{p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles, p.IgnoredGoFiles} {
			files = append(files, list...)
		}
		for _, f := range files {
			full := filepath.Join(p.Dir, f)
			src, err := os.ReadFile(full)
			if err != nil {
				return nil, err
			}
			rel := relSlash(canonDir, canon(full))
			fset := token.NewFileSet()
			tf := fset.AddFile(full, -1, len(src))
			var s scanner.Scanner
			s.Init(tf, src, nil, 0)
			for {
				pos, tok, lit := s.Scan()
				if tok == token.EOF {
					break
				}
				if tok != token.STRING {
					continue
				}
				v, err := strconv.Unquote(lit)
				if err != nil || v == "" || len(v) > 4096 {
					continue
				}
				parts := splitPath(v)
				if len(parts) == 0 {
					continue
				}
				out = append(out, literal{parts: parts, path: strings.ContainsAny(v, "/\\"), pos: fmt.Sprintf("%s:%d", rel, fset.Position(pos).Line)})
			}
		}
	}
	return out, nil
}

func splitPath(v string) []string {
	var parts []string
	for _, c := range strings.FieldsFunc(v, func(r rune) bool { return r == '/' || r == '\\' }) {
		if c != "." && c != ".." && strings.TrimSpace(c) == c {
			parts = append(parts, c)
		}
	}
	return parts
}

// namedAt returns where Go source names base, as a path component or as a
// glob that matches it, or "" if nowhere.
func namedAt(lits []literal, base string) string {
	for _, l := range lits {
		for _, c := range l.parts {
			if c == base {
				return l.pos
			}
			// A glob counts only in a path ("testdata/*.golden") and with
			// some fixed text: "*" alone, or a pattern in a table of
			// strings, would name every file.
			if l.path && strings.ContainsAny(c, "*?[") && strings.Trim(c, "*?") != "" {
				if ok, err := path.Match(c, base); err == nil && ok {
					return l.pos
				}
			}
		}
	}
	return ""
}
