// Package tests runs fixturegap as a binary, the way the skill does, on the
// example module and on modules the tests write, including broken ones.
package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var bin string // the fixturegap binary

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fixturegap-tests")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "fixturegap")
	cmd := exec.Command("go", "build", "-o", bin, "./plugin/scripts")
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building fixturegap: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// testEnv keeps the user's Go settings from changing what the tests see.
func testEnv(extra ...string) []string {
	env := append(os.Environ(), "GOFLAGS=", "GOTOOLCHAIN=local", "GOWORK=off", "SHOP_CONFIG_PROD=")
	return append(env, extra...)
}

type result struct {
	code           int
	stdout, stderr string
}

// runTool runs fixturegap from the repository root.
func runTool(t *testing.T, env []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = ".."
	cmd.Env = testEnv(env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return result{code, out.String(), errb.String()}
}

type jsonFinding struct {
	Severity, Code, Path, Package, Message, Fix string
	Files                                       []string
}

type jsonReport struct {
	Version                                                             string
	Packages, Tests, Skipped, Fixtures, Read, Embedded, Ignored, Unread int
	TestdataDirs                                                        int
	Findings                                                            []jsonFinding
}

func runJSON(t *testing.T, env []string, args ...string) (jsonReport, result) {
	t.Helper()
	r := runTool(t, env, append([]string{"--format", "json"}, args...)...)
	var rep jsonReport
	if r.code == 0 || r.code == 1 {
		if err := json.Unmarshal([]byte(r.stdout), &rep); err != nil {
			t.Fatalf("bad JSON (%v):\n%s\nstderr: %s", err, r.stdout, r.stderr)
		}
	}
	return rep, r
}

// codes lists "CODE path" for each finding, in order.
func codes(rep jsonReport) []string {
	var out []string
	for _, f := range rep.Findings {
		out = append(out, f.Code+" "+f.Path)
	}
	return out
}

func writeFile(t *testing.T, dir, name, data string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeModule writes a module from a map of file names to contents. A
// go.mod for example.com/m is added unless the map has one.
func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if _, ok := files["go.mod"]; !ok {
		files["go.mod"] = "module example.com/m\n\ngo 1.22\n"
	}
	for name, data := range files {
		writeFile(t, dir, name, data)
	}
	return dir
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", p))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const shopDir = "examples/shop"
