package tests

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// shopFindings is what the example module must report.
var shopFindings = []string{
	"never-read parser/testdata/legacy_header.golden",
	"never-read render/testdata/cases/ (3 files)",
	"stat-only report/testdata/rows/march.CSV",
	"named-not-read config/testdata/prod.conf",
}

func TestShop(t *testing.T) {
	rep, r := runJSON(t, nil, "--dir", shopDir)
	if r.code != 1 {
		t.Fatalf("exit %d, want 1\n%s", r.code, r.stderr)
	}
	if got := codes(rep); !reflect.DeepEqual(got, shopFindings) {
		t.Errorf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(shopFindings, "\n"))
	}
	// 12 fixtures: 5 opened, 1 embedded, and 6 in the findings. The README
	// in report/testdata/rows is left out by default.
	if rep.Packages != 5 || rep.Tests != 5 || rep.Skipped != 1 || rep.Fixtures != 12 || rep.Read != 5 || rep.Embedded != 1 || rep.Ignored != 1 || rep.Unread != 6 || rep.TestdataDirs != 5 {
		t.Errorf("counts: %+v", rep)
	}
	if got := rep.Findings[1].Files; len(got) != 3 || got[0] != "render/testdata/cases/dozen.yaml" {
		t.Errorf("grouped files: %v", got)
	}
	if !strings.Contains(rep.Findings[3].Message, `TestProduction ("SHOP_CONFIG_PROD not set")`) {
		t.Errorf("skip reason missing: %s", rep.Findings[3].Message)
	}
}

// TestShopExitCodes checks --fail-on on the same findings.
func TestShopExitCodes(t *testing.T) {
	for _, c := range []struct {
		failOn string
		want   int
	}{{"error", 1}, {"warn", 1}, {"never", 0}} {
		if r := runTool(t, nil, "--fail-on", c.failOn, "--dir", shopDir); r.code != c.want {
			t.Errorf("--fail-on %s: exit %d, want %d", c.failOn, r.code, c.want)
		}
	}
	// With the variable set, the skipped test reads prod.conf, and only the
	// errors and the stat-only warning remain.
	rep, r := runJSON(t, []string{"SHOP_CONFIG_PROD=1"}, "--dir", shopDir)
	if r.code != 1 || len(rep.Findings) != 3 || rep.Skipped != 0 {
		t.Errorf("exit %d, findings %v", r.code, codes(rep))
	}
	// Ignoring the errors leaves one warning: exit 0 by default, 1 with warn.
	args := []string{"--ignore", "legacy_header", "--ignore", "^render/", "--dir", shopDir}
	if r := runTool(t, []string{"SHOP_CONFIG_PROD=1"}, args...); r.code != 0 || !strings.Contains(r.stdout, "0 errors, 1 warning") {
		t.Errorf("exit %d\n%s", r.code, r.stdout)
	}
	if r := runTool(t, []string{"SHOP_CONFIG_PROD=1"}, append([]string{"--fail-on", "warn"}, args...)...); r.code != 1 {
		t.Errorf("--fail-on warn: exit %d", r.code)
	}
}

// TestShopHealthy checks a package whose tests read all their fixtures.
func TestShopHealthy(t *testing.T) {
	for _, failOn := range []string{"error", "warn"} {
		r := runTool(t, nil, "--fail-on", failOn, "--dir", shopDir, "./cart/...")
		if r.code != 0 || !strings.HasSuffix(r.stdout, "No problems: the tests opened or embedded the one testdata file.\n") {
			t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
}

// TestShopFixed fixes each problem in a copy of the example, and the result
// must be clean.
func TestShopFixed(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, filepath.Join("..", shopDir), dir)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Remove(filepath.Join(dir, "parser/testdata/legacy_header.golden")))
	edit(t, filepath.Join(dir, "render/render_test.go"), "*.json", "*.yaml")
	edit(t, filepath.Join(dir, "report/report_test.go"), `strings.HasSuffix(p, ".csv")`, `strings.HasSuffix(strings.ToLower(p), ".csv")`)
	r := runTool(t, []string{"SHOP_CONFIG_PROD=1"}, "--fail-on", "warn", "--dir", dir)
	if r.code != 0 || !strings.Contains(r.stdout, "No problems: the tests opened or embedded all 11 testdata files.") {
		t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

func edit(t *testing.T, p, old, new string) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s has no %q", p, old)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSymlinkedDir runs on the example through a symlink, as on macOS where
// /tmp is a link, and must find the same things.
func TestSymlinkedDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	abs, err := filepath.Abs(filepath.Join("..", shopDir))
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "shop")
	if err := os.Symlink(abs, link); err != nil {
		t.Fatal(err)
	}
	rep, r := runJSON(t, nil, "--dir", link)
	if r.code != 1 || !reflect.DeepEqual(codes(rep), shopFindings) {
		t.Errorf("exit %d, findings %v\n%s", r.code, codes(rep), r.stderr)
	}
}
