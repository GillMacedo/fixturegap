package tests

import (
	"path/filepath"
	"strings"
	"testing"
)

// healthy is a small module whose tests read every fixture in several ways.
func healthy() map[string]string {
	return map[string]string{
		"a/a.go": "package a\n\nfunc Upper(s string) string { return s }\n",
		"a/a_test.go": `package a

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRead(t *testing.T) {
	if _, err := os.ReadFile("testdata/one.txt"); err != nil {
		t.Fatal(err)
	}
	// Through os.DirFS.
	if _, err := fs.ReadFile(os.DirFS("testdata"), "sub/two.txt"); err != nil {
		t.Fatal(err)
	}
	// A shared directory at the module root.
	if _, err := os.ReadFile(filepath.Join("..", "testdata", "shared.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestChdir(t *testing.T) {
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	if err := os.Chdir("testdata/sub"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile("three.txt"); err != nil {
		t.Fatal(err)
	}
}
`,
		"a/testdata/one.txt":       "1\n",
		"a/testdata/sub/two.txt":   "2\n",
		"a/testdata/sub/three.txt": "3\n",
		"a/testdata/.gitkeep":      "",
		"testdata/shared.txt":      "s\n",
	}
}

func TestHealthyModule(t *testing.T) {
	dir := writeModule(t, healthy())
	rep, r := runJSON(t, nil, "--fail-on", "warn", "--dir", dir)
	if r.code != 0 || len(rep.Findings) != 0 || rep.Fixtures != 4 || rep.Read != 4 || rep.Ignored != 1 {
		t.Errorf("exit %d, %+v\n%s", r.code, rep, r.stderr)
	}
}

// TestInitRead: a read in a package-level var runs before the test log
// starts, so it can't be seen; the file is named in the source, so it is a
// warning, never a clean result and never an error.
func TestInitRead(t *testing.T) {
	files := healthy()
	files["a/init_test.go"] = `package a

import "os"

var golden, _ = os.ReadFile("testdata/init.golden")
`
	files["a/testdata/init.golden"] = "g\n"
	dir := writeModule(t, files)
	rep, r := runJSON(t, nil, "--dir", dir)
	if r.code != 0 || len(rep.Findings) != 1 || rep.Findings[0].Code != "named-not-read" || !strings.Contains(rep.Findings[0].Message, "a/init_test.go:5") {
		t.Errorf("exit %d, %v\n%s", r.code, codes(rep), r.stderr)
	}
	if r := runTool(t, nil, "--fail-on", "warn", "--dir", dir); r.code != 1 {
		t.Errorf("--fail-on warn: exit %d", r.code)
	}
}

// TestBench: a fixture only a benchmark reads is never read without --bench.
func TestBench(t *testing.T) {
	files := healthy()
	files["a/bench_test.go"] = `package a

import (
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkBig(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := os.ReadFile(filepath.Join("testdata", "big" + ".input")); err != nil {
			b.Fatal(err)
		}
	}
}
`
	files["a/testdata/big.input"] = "x\n"
	dir := writeModule(t, files)
	rep, r := runJSON(t, nil, "--dir", dir)
	if r.code != 1 || len(rep.Findings) != 1 || rep.Findings[0].Code != "never-read" {
		t.Errorf("without --bench: exit %d, %v\n%s", r.code, codes(rep), r.stderr)
	}
	if r := runTool(t, nil, "--bench", "--fail-on", "warn", "--dir", dir); r.code != 0 {
		t.Errorf("with --bench: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// badTrees are modules or settings fixturegap must refuse: exit 2, nothing on
// stdout, whatever --fail-on says.
func badTrees(t *testing.T) map[string][]string {
	mod := func(over map[string]string) string {
		files := healthy()
		for k, v := range over {
			files[k] = v
		}
		return writeModule(t, files)
	}
	cutTest := healthy()["a/a_test.go"]
	return map[string][]string{
		"empty dir":         {"--dir", t.TempDir()},
		"missing dir":       {"--dir", filepath.Join(t.TempDir(), "nope")},
		"dir is a file":     {"--dir", filepath.Join(mod(nil), "go.mod")},
		"empty go.mod":      {"--dir", mod(map[string]string{"go.mod": ""})},
		"garbage go.mod":    {"--dir", mod(map[string]string{"go.mod": "\x00\x01\x02garbage{{{\n"})},
		"cut-off go.mod":    {"--dir", mod(map[string]string{"go.mod": "module example.com/m\n\ngo 1."})},
		"html go.mod":       {"--dir", mod(map[string]string{"go.mod": "<html><body>404 Not Found</body></html>\n"})},
		"cut-off test file": {"--dir", mod(map[string]string{"a/a_test.go": cutTest[:len(cutTest)/2]})},
		"empty test file":   {"--dir", mod(map[string]string{"a/a_test.go": ""})},
		"garbage test file": {"--dir", mod(map[string]string{"a/a_test.go": "\x00\x01garbage"})},
		"build fails": {"--dir", mod(map[string]string{
			"a/a.go": "package a\n\nfunc Upper(s string) string { return 1 }\n"})},
		"test fails": {"--dir", mod(map[string]string{
			"a/fail_test.go": "package a\n\nimport \"testing\"\n\nfunc TestFail(t *testing.T) { t.Fatal(\"broken\") }\n"})},
		"test panics": {"--dir", mod(map[string]string{
			"a/fail_test.go": "package a\n\nimport \"testing\"\n\nfunc TestPanic(t *testing.T) { var m map[string]int; m[\"x\"] = 1 }\n"})},
		"os.Exit(0) in a test": {"--dir", mod(map[string]string{
			"a/fail_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestExit(t *testing.T) { os.Exit(0) }\n"})},
		"TestMain exits 0 before m.Run": {"--dir", mod(map[string]string{
			"a/main_test.go": "package a\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\tfmt.Println(\"no database, skipping\")\n\tos.Exit(0)\n}\n"})},
		"TestMain returns before m.Run": {"--dir", mod(map[string]string{
			"a/main_test.go": "package a\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) {}\n"})},
		"TestMain exits 1": {"--dir", mod(map[string]string{
			"a/main_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) { m.Run(); os.Exit(1) }\n"})},
		"timeout": {"--timeout", "1s", "--dir", mod(map[string]string{
			"a/slow_test.go": "package a\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSlow(t *testing.T) { time.Sleep(20 * time.Second) }\n"})},
		"missing import": {"--dir", mod(map[string]string{
			"a/dep_test.go": "package a\n\nimport _ \"example.com/notthere\"\n"})},
		"no test files": {"--dir", writeModule(t, map[string]string{
			"a/a.go": "package a\n", "a/testdata/x.txt": "x\n"})},
		"no testdata": {"--dir", writeModule(t, map[string]string{
			"a/a.go": "package a\n", "a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"})},
		"everything ignored":   {"--ignore", ".", "--dir", mod(nil)},
		"pattern matches none": {"--dir", mod(nil), "./nothere/..."},
		"bad format":           {"--format", "xml", "--dir", mod(nil)},
		"bad fail-on":          {"--fail-on", "sometimes", "--dir", mod(nil)},
		"bad ignore":           {"--ignore", "(", "--dir", mod(nil)},
		"flag after package":   {"--dir", mod(nil), "./...", "--short"},
		"exec flag by hand":    {"--exec-test-binary", "/bin/true"},
	}
}

func TestBadTrees(t *testing.T) {
	for name, args := range badTrees(t) {
		name, args := name, args
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, failOn := range []string{"", "never"} {
				a := args
				if failOn != "" && name != "exec flag by hand" && name != "bad fail-on" {
					a = append([]string{"--fail-on", failOn}, args...)
				}
				r := runTool(t, nil, a...)
				if r.code != 2 || r.stdout != "" {
					t.Errorf("%v: exit %d, stdout %q, stderr %s", a, r.code, r.stdout, r.stderr)
				}
				if r.stderr == "" {
					t.Errorf("%v: no reason on stderr", a)
				}
				if strings.Contains(r.stdout+r.stderr, "No problems") {
					t.Errorf("%v: printed a clean result", a)
				}
			}
		})
	}
}

// TestRefusalMessages checks that the reasons name the real problem.
func TestRefusalMessages(t *testing.T) {
	trees := badTrees(t)
	for name, want := range map[string]string{
		"test fails":                    "TestFail",
		"build fails":                   "didn't build",
		"TestMain exits 0 before m.Run": "no database, skipping",
		"cut-off test file":             "doesn't load",
		"empty go.mod":                  "go list",
		"timeout":                       "didn't pass",
	} {
		r := runTool(t, nil, trees[name]...)
		if !strings.Contains(r.stderr, "can't trust the result, nothing was reported") || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: stderr %q doesn't say %q", name, r.stderr, want)
		}
	}
}

// TestFuzzCorpus: the testing package reads a fuzz target's seed corpus on
// a normal run, so those files count as read without fuzzing.
func TestFuzzCorpus(t *testing.T) {
	files := healthy()
	files["a/fuzz_test.go"] = `package a

import "testing"

func FuzzUpper(f *testing.F) {
	f.Fuzz(func(t *testing.T, s string) { Upper(s) })
}
`
	files["a/testdata/fuzz/FuzzUpper/seed1"] = "go test fuzz v1\nstring(\"abc\")\n"
	dir := writeModule(t, files)
	rep, r := runJSON(t, nil, "--fail-on", "warn", "--dir", dir)
	if r.code != 0 || rep.Fixtures != 5 || rep.Read != 5 {
		t.Errorf("exit %d, %+v\n%s", r.code, rep, r.stderr)
	}
}

// TestBuildTaggedReader: a fixture read only by a test behind a build tag
// is named in the source, so it is a warning without the tag and read with it.
func TestBuildTaggedReader(t *testing.T) {
	files := healthy()
	files["a/integration_test.go"] = `//go:build integration

package a

import (
	"os"
	"testing"
)

func TestIntegration(t *testing.T) {
	if _, err := os.ReadFile("testdata/integration.json"); err != nil {
		t.Fatal(err)
	}
}
`
	files["a/testdata/integration.json"] = "{}\n"
	dir := writeModule(t, files)
	rep, r := runJSON(t, nil, "--dir", dir)
	if r.code != 0 || len(rep.Findings) != 1 || rep.Findings[0].Code != "named-not-read" {
		t.Errorf("without tag: exit %d, %v\n%s", r.code, codes(rep), r.stderr)
	}
	if r := runTool(t, nil, "--tags", "integration", "--fail-on", "warn", "--dir", dir); r.code != 0 {
		t.Errorf("with tag: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}
