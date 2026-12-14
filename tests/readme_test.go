package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadme runs every "$ " line in the README's indented code blocks from
// the repository root and compares its output with the lines that follow.
func TestReadme(t *testing.T) {
	lines := strings.Split(readFile(t, "README.md"), "\n")
	found := 0
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "    $ ") {
			continue
		}
		cmdline := strings.TrimPrefix(lines[i], "    $ ")
		var want []string
		for j := i + 1; j < len(lines); j++ {
			l := lines[j]
			if l == "" && j+1 < len(lines) && strings.HasPrefix(lines[j+1], "    ") && !strings.HasPrefix(lines[j+1], "    $ ") {
				want = append(want, "")
				continue
			}
			if !strings.HasPrefix(l, "    ") || strings.HasPrefix(l, "    $ ") {
				break
			}
			want = append(want, strings.TrimPrefix(l, "    "))
		}
		found++
		if !strings.HasPrefix(cmdline, "go run ./plugin/scripts ") {
			t.Errorf("README command doesn't start with go run ./plugin/scripts: %s", cmdline)
			continue
		}
		cmd := exec.Command("sh", "-c", strings.Replace(cmdline, "go run ./plugin/scripts", bin, 1))
		cmd.Dir = ".."
		cmd.Env = testEnv()
		out, err := cmd.Output()
		if err != nil {
			t.Errorf("%s: %v", cmdline, err)
		}
		if got := strings.TrimRight(string(out), "\n"); got != strings.TrimRight(strings.Join(want, "\n"), "\n") {
			t.Errorf("%s: README output differs.\n--- got\n%s\n--- README\n%s", cmdline, got, strings.Join(want, "\n"))
		}
	}
	if found < 2 {
		t.Errorf("found %d commands in the README, expected at least 2", found)
	}
}

// TestReadmeRefusal makes the failure the README describes and checks the
// message it quotes.
func TestReadmeRefusal(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, filepath.Join("..", shopDir), dir)
	edit(t, filepath.Join(dir, "cart", "cart_test.go"), "got != 1748", "got != 1700")
	r := runTool(t, nil, "--dir", dir)
	const msg = "fixturegap: can't trust the result, nothing was reported: the tests didn't pass, so they may have stopped before reading their fixtures: example.com/shop/cart failed (TestTotal)"
	if r.code != 2 || r.stdout != "" || strings.TrimSpace(r.stderr) != msg {
		t.Errorf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(readFile(t, "README.md"), "    "+msg+"\n") {
		t.Error("README's refusal example changed; update this test")
	}
}

// TestInstalledPlugin copies plugin/ out of the repository, as Claude Code
// installs it, and builds it with the skill's own command.
func TestInstalledPlugin(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, filepath.Join("..", "plugin"), filepath.Join(dir, "plugin"))
	skill := readFile(t, "plugin/skills/finding-unread-go-testdata/SKILL.md")
	var build string
	for _, l := range strings.Split(skill, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "go build ") {
			build = strings.TrimSpace(l)
		}
	}
	if build == "" {
		t.Fatal("no go build line in the skill")
	}
	out := filepath.Join(dir, "fixturegap")
	cmd := exec.Command("sh", "-c", build)
	cmd.Env = append(testEnv(), "CLAUDE_PLUGIN_ROOT="+filepath.Join(dir, "plugin"), "TMPDIR="+dir, "GO111MODULE=")
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", build, err, b)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("the skill's build line didn't write %s: %v", out, err)
	}
	v, err := exec.Command(out, "--version").Output()
	if err != nil || strings.TrimSpace(string(v)) != "fixturegap 0.1.0" {
		t.Errorf("version: %q %v", v, err)
	}
}
