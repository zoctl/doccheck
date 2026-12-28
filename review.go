package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Treat literal project paths as leads, not proof: examples can refer to
// generated files or another checkout. Don't open arbitrary linked files.
var sourceRef = regexp.MustCompile(`^([a-zA-Z0-9_./-]+\.(?:go|rs|py|rb|sh|swift|java|js|jsx|ts|tsx|c|cc|h|cpp|cs|kt|md|proto|sql|toml|ya?ml|json|hcl))(?::([0-9]+))?$`)

func (c *checker) literal(file string, line int, s string) error {
	if strings.HasPrefix(s, "make ") {
		return c.makeCommand(file, line, s)
	}
	m := sourceRef.FindStringSubmatch(s)
	if m == nil || strings.HasPrefix(s, "/") {
		return nil
	}
	name := path.Clean(m[1])
	if c.entries[name] == nil {
		name = localPath(file, m[1])
	}
	entry := c.entries[name]
	if entry == nil {
		// A bare filename without a line number often names a format, not a file.
		if m[2] != "" || strings.Contains(m[1], "/") && c.entries[strings.Split(path.Clean(m[1]), "/")[0]] != nil {
			c.add(file, line, "source-path", "no matching file: "+m[1])
		}
		return nil
	}
	if m[2] == "" || !entry.Type().IsRegular() {
		return nil
	}
	n, ok := c.lines[name]
	if !ok {
		data, err := c.read(name)
		if err != nil {
			return err
		}
		n = bytes.Count(data, []byte("\n"))
		if len(data) > 0 && data[len(data)-1] != '\n' {
			n++
		}
		c.lines[name] = n
	}
	if pos, err := strconv.Atoi(m[2]); err != nil || pos < 1 || pos > n {
		c.add(file, line, "source-line", fmt.Sprintf("%s is outside %d lines", s, n))
	}
	return nil
}

var simpleTarget = regexp.MustCompile(`^[a-zA-Z0-9_./][a-zA-Z0-9_./-]*$`)

// Never call make, even with -n: Makefiles can run commands at parse time.
func (c *checker) makeCommand(file string, line int, s string) error {
	words := strings.Fields(strings.TrimPrefix(strings.TrimSpace(s), "$ "))
	if len(words) < 2 || words[0] != "make" {
		return nil
	}
	args := words[1:]
	dir := "."
	if args[0] == "-C" && len(args) > 1 {
		dir = path.Clean(args[1])
		args = args[2:]
		if !simpleTarget.MatchString(dir) || !fs.ValidPath(dir) {
			return nil
		}
	}
	for _, arg := range args {
		if strings.Contains(arg, "=") {
			continue
		}
		if !simpleTarget.MatchString(arg) {
			break
		}
		mk := c.makefile(dir)
		if mk == "" {
			c.add(file, line, "make-file", "no regular makefile in "+dir)
			return nil
		}
		targets, ok := c.targets[mk]
		if !ok {
			data, err := c.read(mk)
			if err != nil {
				return err
			}
			targets = makeTargets(string(data))
			c.targets[mk] = targets
		}
		if !targets[arg] && c.entries[path.Join(dir, arg)] == nil {
			c.add(file, line, "make-target", fmt.Sprintf("no literal target %q in %s", arg, mk))
		}
	}
	return nil
}

func (c *checker) makefile(dir string) string {
	for _, base := range []string{"GNUmakefile", "makefile", "Makefile"} {
		name := path.Join(dir, base)
		if d := c.entries[name]; d != nil && d.Type().IsRegular() {
			return name
		}
	}
	return ""
}

func makeTargets(data string) map[string]bool {
	targets := map[string]bool{}
	for line := range strings.SplitSeq(strings.ReplaceAll(data, "\\\n", " "), "\n") {
		if strings.HasPrefix(line, "\t") {
			continue
		}
		line, _, _ = strings.Cut(line, "#")
		left, right, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(right, "=") || strings.Contains(left, "=") {
			continue
		}
		for _, word := range strings.Fields(left) {
			targets[word] = true
		}
	}
	return targets
}
