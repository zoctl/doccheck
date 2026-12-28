package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func check(t *testing.T, tree map[string]string, review bool, want ...string) report {
	t.Helper()
	files := fstest.MapFS{}
	for k, v := range tree {
		files[k] = &fstest.MapFile{Data: []byte(v)}
	}
	r, err := scan(files, review)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range r.Findings {
		got = append(got, fmt.Sprintf("%s:%d:%s", f.Path, f.Line, f.Rule))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v: %+v", got, want, r.Findings)
	}
	return r
}

func TestMarkdown(t *testing.T) {
	check(t, map[string]string{
		"README.md":   "[go][ref]\n\n[ref]: docs/a%20b.md?raw=true#install-go-1\n\n![icon](icon.png)\n\n<https://example.org> [web](//example.org)\n\n`[fake](x)`\n\n````\n[x](missing)\n```\n````\n\n[ok](docs/a%20b.md#manual)",
		"docs/a b.md": "# Install `Go`!\n\n## Install Go\n\n<a id='manual'></a>\n\n[up](../README.md) [image](/icon.png)\n\n~~~json\n{\"ok\":true}\n~~~",
		"icon.png":    ""}, true)
	check(t, map[string]string{"README.md": "# A\r\n[bad](#no)\r\n[case](readme.md)\r\n![x](missing.png)\r\n[up](%2e%2e/out)\r\n[bad](%xy)\r\n\r\n<img src='none'>\r\n\r\n```json\r\n{bad}\r\n"}, false, "README.md:2:link-anchor", "README.md:3:link-path", "README.md:4:link-path", "README.md:5:link-outside", "README.md:6:link-url", "README.md:8:link-path", "README.md:10:json-example", "README.md:10:open-fence")
	check(t, map[string]string{"a.md": "# title\n\n~~~"}, false, "a.md:3:open-fence")
}

func TestAgents(t *testing.T) {
	check(t, map[string]string{
		".zoe/skills/a/SKILL.md": "---\ndescription: test\n---\nwork",
		".zoe/personas/dev.md":   "[bad](gone)",
		"docs/AGENTS.md":         "\t\n", "docs/CLAUDE.md": "rules",
		"b/SKILL.md": "---\nname: c\ndescription: 42\n---\n",
		"c/SKILL.md": "---\ndescription: [\n---\nwork",
		"d/SKILL.md": "no header", "e.md": "\xff",
	}, true, ".zoe/personas/dev.md:1:link-path", "b/SKILL.md:1:skill-description", "b/SKILL.md:1:skill-name", "b/SKILL.md:4:skill-body", "c/SKILL.md:1:skill-header", "d/SKILL.md:1:skill-header", "docs/AGENTS.md:1:empty-instructions", "docs/CLAUDE.md:1:agent-scope", "e.md:1:encoding")
}

func TestReview(t *testing.T) {
	tree := map[string]string{"README.md": "`make test lint`\n`make retired`\n`src/main.go:2` `src/main.go:3`\n`src/old.go`\n\n```sh\n$ make -C sub check gone\nmake -C absent check\n```\n", "docs/missed.md": "# Guide", "src/main.go": "a\nb", "Makefile": "test lint:\n\tretired: not a target\nretired := assignment\n", "sub/Makefile": "check:\n"}
	check(t, tree, false)
	check(t, tree, true, "README.md:2:make-target", "README.md:3:source-line", "README.md:4:source-path", "README.md:7:make-target", "README.md:8:make-file", "docs/missed.md:1:docs-index")
}

func TestBoundaries(t *testing.T) {
	tree := map[string]string{"vendor/a.md": "", ".zoe/sessions/b.md": "", "sub/.git": "gitdir: elsewhere", "sub/c.md": "", ".slots/tmp/doc.md": ""}
	check(t, tree, true, ".:1:no-docs")
	tree["AGENTS.md"] = "`internal/build/eval.go:1`"
	tree["internal/build/eval.go"] = "package build"
	tree["build/output.md"] = "[ignored](no)"
	tree[".gitignore"] = "AGENTS.md\n"
	if r := check(t, tree, true); !slices.Equal(r.Files, []string{"AGENTS.md"}) {
		t.Fatal(r.Files)
	}
	r, err := scan(fstest.MapFS{"symlink.md": {Mode: fs.ModeSymlink, Data: []byte("../private")}, "README.md": {Data: []byte("[x](symlink.md)")}}, true)
	if err != nil || len(r.Findings) != 2 || r.Findings[0].Rule != "link-symlink" || r.Findings[1].Rule != "not-regular" {
		t.Fatal(r, err)
	}
}

func TestCLI(t *testing.T) {
	var stdout, stderr bytes.Buffer
	invoke := func(status int, args ...string) string {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		if got := run(args, &stdout, &stderr); got != status {
			t.Fatalf("got %d want %d: %s %s", got, status, &stdout, &stderr)
		}
		return stdout.String()
	}
	invoke(2, "-bad")
	invoke(2, "a", "b")
	invoke(0, "--help")
	if got := invoke(0, "--version"); got != version+"\n" {
		t.Fatal(got)
	}
	for range 2 {
		dir := t.TempDir()
		file := filepath.Join(dir, "README.md")
		invoke(2, file)
		write := func(s string) {
			if err := os.WriteFile(file, []byte(s), 0600); err != nil {
				t.Fatal(err)
			}
		}
		write("# Clean")
		if got := invoke(0, "-json", dir); got != "{\"schema\":1,\"files\":[\"README.md\"],\"findings\":[]}\n" {
			t.Fatal(got)
		}
		write("[z](z) [a](a) [a](a)\n")
		if got := invoke(1, dir); got != "README.md:1: link-path: missing or wrong case: \"a\"\nREADME.md:1: link-path: missing or wrong case: \"z\"\n1 files, 2 findings\n" {
			t.Fatal(got)
		}
		want := `{"schema":1,"files":["README.md"],"findings":[{"path":"README.md","line":1,"rule":"link-path","message":"missing or wrong case: \"a\""},{"path":"README.md","line":1,"rule":"link-path","message":"missing or wrong case: \"z\""}]}`
		if got := invoke(1, "-json", dir); got != want+"\n" {
			t.Fatal(got)
		}
		write(strings.Repeat("a", maxSize+1))
		if got := invoke(2, "-json", dir); got != "" {
			t.Fatal(got)
		}
	}
}
