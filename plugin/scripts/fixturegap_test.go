package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTestLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pkg")
	other := filepath.Join(t.TempDir(), "other")
	data := testlogMagic +
		"getenv HOME\n" +
		"open testdata/a.txt\n" +
		"stat testdata/b.txt\n" +
		"chdir " + other + "\n" +
		"open c.txt\n" +
		"open " + filepath.Join(dir, "testdata", "d.txt") + "\n"
	l, err := parseTestLog([]byte(data), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]access{
		filepath.Join(dir, "testdata", "a.txt"): {opened: true},
		filepath.Join(dir, "testdata", "b.txt"): {statted: true},
		filepath.Join(other, "c.txt"):           {opened: true},
		filepath.Join(dir, "testdata", "d.txt"): {opened: true},
	}
	if len(l.paths) != len(want) {
		t.Fatalf("got %d paths, want %d: %v", len(l.paths), len(want), l.paths)
	}
	for p, a := range want {
		if got := l.paths[p]; got == nil || *got != a {
			t.Errorf("%s: got %v, want %v", p, got, a)
		}
	}
}

func TestParseTestLogRelativeChdir(t *testing.T) {
	dir := t.TempDir()
	l, err := parseTestLog([]byte(testlogMagic+"chdir sub\nopen x\n"), dir)
	if err != nil {
		t.Fatal(err)
	}
	if l.paths[filepath.Join(dir, "sub", "x")] == nil {
		t.Errorf("relative chdir not followed: %v", l.paths)
	}
}

func TestParseTestLogRejects(t *testing.T) {
	good := testlogMagic + "open testdata/a.txt\n"
	cases := map[string]string{
		"empty":          "",
		"garbage":        "\x00\x01\x02 not a log\n",
		"no header":      "open testdata/a.txt\n",
		"cut mid-line":   good[:len(good)-3],
		"cut in header":  testlogMagic[:5],
		"unknown op":     testlogMagic + "write testdata/a.txt\n",
		"no name":        testlogMagic + "open\n",
		"go test output": "ok  \texample.com/shop/cart\t0.002s\n",
		"html":           "<html><body>502 Bad Gateway</body></html>\n",
	}
	for name, data := range cases {
		if _, err := parseTestLog([]byte(data), t.TempDir()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestReadEvents(t *testing.T) {
	data := `{"Action":"start","Package":"ex/a"}
{"Action":"run","Package":"ex/a","Test":"TestOne"}
{"Action":"pass","Package":"ex/a","Test":"TestOne"}
{"Action":"run","Package":"ex/a","Test":"TestTwo"}
{"Action":"output","Package":"ex/a","Test":"TestTwo","Output":"    a_test.go:9: no DB_URL\n"}
{"Action":"skip","Package":"ex/a","Test":"TestTwo"}
{"Action":"run","Package":"ex/a","Test":"TestTwo/sub"}
{"Action":"pass","Package":"ex/a"}
`
	res, err := readEvents([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	r := res["ex/a"]
	if r.final != "pass" || r.ranTests != 2 || len(r.passed) != 1 || len(r.skipped) != 1 {
		t.Fatalf("got %+v", r)
	}
	if r.skipMsg["TestTwo"] != "no DB_URL" {
		t.Errorf("skip message %q", r.skipMsg["TestTwo"])
	}
}

func TestReadEventsRejects(t *testing.T) {
	good := `{"Action":"start","Package":"ex/a"}
{"Action":"pass","Package":"ex/a"}
`
	cases := map[string]string{
		"empty":            "",
		"blank":            "\n\n",
		"garbage":          "\x00\x01garbage\n",
		"plain go test":    "ok  \tex/a\t0.002s\n",
		"cut mid-line":     good[:len(good)-10],
		"no final newline": strings.TrimSuffix(good, "\n"),
		"build errors":     "# ex/a\na.go:3:1: syntax error: unexpected EOF\n",
		"json not event":   `{"foo":1}` + "\n",
	}
	for name, data := range cases {
		if _, err := readEvents([]byte(data)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCheckRunRejects(t *testing.T) {
	p := &pkg{ImportPath: "ex/a", TestGoFiles: []string{"a_test.go"}}
	cases := map[string]string{
		"build failed": `{"ImportPath":"ex/a","Action":"build-fail"}
{"Action":"start","Package":"ex/a"}
{"Action":"fail","Package":"ex/a"}
`,
		"test failed": `{"Action":"run","Package":"ex/a","Test":"TestX"}
{"Action":"fail","Package":"ex/a","Test":"TestX"}
{"Action":"fail","Package":"ex/a"}
`,
		"package failed": `{"Action":"start","Package":"ex/a"}
{"Action":"output","Package":"ex/a","Output":"panic: boom\n"}
{"Action":"fail","Package":"ex/a"}
`,
		"cut before result": `{"Action":"start","Package":"ex/a"}
{"Action":"run","Package":"ex/a","Test":"TestX"}
`,
		"other package only": `{"Action":"start","Package":"ex/b"}
{"Action":"pass","Package":"ex/b"}
`,
	}
	for name, data := range cases {
		res, err := readEvents([]byte(data))
		if err != nil {
			continue // refused earlier, which is also fine
		}
		if err := checkRun([]*pkg{p}, res, 0, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A clean stream with a non-zero exit code is refused too.
	res, err := readEvents([]byte(`{"Action":"pass","Package":"ex/a"}` + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRun([]*pkg{p}, res, 1, []byte("go: something broke")); err == nil {
		t.Error("exit 1 accepted")
	}
	if err := checkRun([]*pkg{p}, res, 0, nil); err != nil {
		t.Errorf("clean run refused: %v", err)
	}
}

func TestDecodePackagesRejects(t *testing.T) {
	cases := map[string]string{
		"garbage":    "not json",
		"truncated":  `{"ImportPath":"ex/a","Dir":"/x"`,
		"no path":    `{"Dir":"/x"}`,
		"pkg error":  `{"ImportPath":"ex/a","Dir":"/x","Module":{"Main":true},"Error":{"Err":"no Go files"}}`,
		"deps error": `{"ImportPath":"ex/a","Dir":"/x","Module":{"Main":true},"DepsErrors":[{"Err":"missing go.sum entry"}]}`,
		"not main":   `{"ImportPath":"ex/a","Dir":"/x","Module":{"Main":false}}`,
		"no module":  `{"ImportPath":"ex/a","Dir":"/x"}`,
	}
	for name, data := range cases {
		if _, err := decodePackages(strings.NewReader(data)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNamedAt(t *testing.T) {
	lits := []literal{
		{parts: splitPath("testdata/basic.golden"), path: true, pos: "a_test.go:3"},
		{parts: splitPath("testdata/cases/*.json"), path: true, pos: "a_test.go:9"},
		{parts: splitPath("b*"), path: false, pos: "a_test.go:12"},
		{parts: splitPath("testdata/*"), path: true, pos: "a_test.go:15"},
	}
	cases := map[string]string{
		"basic.golden":  "a_test.go:3",
		"one.json":      "a_test.go:9",
		"one.yaml":      "",
		"build.bash":    "", // "b*" is not a path
		"legacy.golden": "",
	}
	for base, want := range cases {
		if got := namedAt(lits, base); got != want {
			t.Errorf("namedAt(%q) = %q, want %q", base, got, want)
		}
	}
}

func TestGroupNever(t *testing.T) {
	mk := func(rel string) *fixture { return &fixture{rel: rel, root: "p/testdata"} }
	a, b, c, d := mk("p/testdata/cases/x/1.in"), mk("p/testdata/cases/x/2.in"), mk("p/testdata/keep.txt"), mk("p/testdata/old.txt")
	got := groupNever([]*fixture{a, b, d}, []*fixture{a, b, c, d}, nil)
	if len(got) != 2 {
		t.Fatalf("got %d findings: %+v", len(got), got)
	}
	if got[0].Path != "p/testdata/cases/x/ (2 files)" || got[1].Path != "p/testdata/old.txt" {
		t.Errorf("paths %q, %q", got[0].Path, got[1].Path)
	}
}

func TestQuoteExec(t *testing.T) {
	if quoteExec("/a b/fg") != "'/a b/fg'" || quoteExec("/ab/fg") != "/ab/fg" || quoteExec("/it's here/fg") != `"/it's here/fg"` {
		t.Error("quoteExec")
	}
}
