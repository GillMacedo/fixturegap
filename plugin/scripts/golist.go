package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// pkg is the part of go list -json output fixturegap uses.
type pkg struct {
	ImportPath      string
	Dir             string
	Name            string
	ForTest         string
	GoFiles         []string
	CgoFiles        []string
	IgnoredGoFiles  []string
	TestGoFiles     []string
	XTestGoFiles    []string
	EmbedFiles      []string
	TestEmbedFiles  []string
	XTestEmbedFiles []string
	Module          *struct {
		Path string
		Dir  string
		Main bool
	}
	Error *struct {
		Err string
	}
	DepsErrors []*struct {
		Err string
	}
}

func (p *pkg) hasTests() bool {
	return len(p.TestGoFiles)+len(p.XTestGoFiles) > 0
}

// listPackages runs go list on the patterns in dir. Any package error, an
// empty result, or output that isn't go list -json makes it fail: a tree that
// doesn't load can't be tested.
func listPackages(dir string, tags string, patterns []string) ([]*pkg, error) {
	args := []string{"list", "-e", "-test", "-json"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list failed (%v): %s", err, firstLines(stderr.String(), 6))
	}
	pkgs, err := decodePackages(&stdout)
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = "no packages"
		}
		return nil, fmt.Errorf("go list found no packages for %s: %s", strings.Join(patterns, " "), firstLines(msg, 3))
	}
	return pkgs, nil
}

// decodePackages reads a stream of go list -json objects strictly.
func decodePackages(r io.Reader) ([]*pkg, error) {
	dec := json.NewDecoder(r)
	var pkgs []*pkg
	for {
		var p pkg
		err := dec.Decode(&p)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("go list output is not JSON: %v", err)
		}
		if p.ImportPath == "" || p.Dir == "" {
			if p.Error != nil {
				return nil, fmt.Errorf("go list: %s", oneLine(p.Error.Err))
			}
			return nil, fmt.Errorf("go list output has a package with no import path or directory")
		}
		if p.Error != nil {
			return nil, fmt.Errorf("package %s doesn't load: %s", p.ImportPath, oneLine(p.Error.Err))
		}
		for _, e := range p.DepsErrors {
			return nil, fmt.Errorf("a dependency of %s doesn't load: %s", p.ImportPath, oneLine(e.Err))
		}
		if p.Module == nil || !p.Module.Main {
			return nil, fmt.Errorf("package %s is not in a main module of %s; pass patterns for this module's own packages", p.ImportPath, "--dir")
		}
		// go list -test adds test variants and test mains; their errors
		// count, but they are the same directories.
		if p.ForTest != "" || strings.Contains(p.ImportPath, " [") || (p.Name == "main" && strings.HasSuffix(p.ImportPath, ".test")) {
			continue
		}
		pp := p
		pkgs = append(pkgs, &pp)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].ImportPath < pkgs[j].ImportPath })
	return pkgs, nil
}

// moduleRoots returns the module directories of the packages.
func moduleRoots(pkgs []*pkg) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range pkgs {
		d := filepath.Clean(p.Module.Dir)
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}

func oneLine(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\n", "; ")
	s = strings.ReplaceAll(s, "\t", " ")
	return s
}

// firstLines returns up to n non-empty lines of s, joined with "; ".
func firstLines(s string, n int) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		out = append(out, l)
		if len(out) == n {
			break
		}
	}
	if len(out) == 0 {
		return "(no output)"
	}
	return strings.Join(out, "; ")
}
