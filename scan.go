package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"
)

const maxSize = 4 << 20

type document struct {
	anchors map[string]bool
	links   []reference
}

type reference struct {
	line int
	dest string
}

type checker struct {
	report
	fsys    fs.FS
	review  bool
	entries map[string]fs.DirEntry
	docs    map[string]*document
	indexed map[string]bool
	targets map[string]map[string]bool
	lines   map[string]int
}

func scan(fsys fs.FS, review bool) (report, error) {
	c := &checker{
		report: report{Schema: 1, Files: []string{}, Findings: []finding{}},
		fsys:   fsys, review: review,
		entries: map[string]fs.DirEntry{}, docs: map[string]*document{}, indexed: map[string]bool{},
		targets: map[string]map[string]bool{}, lines: map[string]int{},
	}
	if err := fs.WalkDir(fsys, ".", c.visit); err != nil {
		return report{}, err
	}
	for _, file := range c.Files {
		data, err := c.read(file)
		if err != nil {
			return report{}, err
		}
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			c.add(file, 1, "encoding", "expected UTF-8 text")
			continue
		}
		data = bytes.ReplaceAll(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), []byte("\r\n"), []byte("\n"))
		doc, err := c.parse(file, data)
		if err != nil {
			return report{}, err
		}
		c.docs[file] = doc
	}
	for _, file := range c.Files {
		if d := c.docs[file]; d != nil {
			for _, ref := range d.links {
				c.link(file, ref)
			}
		}
	}
	if review && c.docs["README.md"] != nil {
		for _, file := range c.Files {
			if path.Dir(file) == "docs" && !c.indexed[file] {
				c.add(file, 1, "docs-index", "not linked from README.md")
			}
		}
	}
	if len(c.Files) == 0 {
		c.add(".", 1, "no-docs", "no Markdown files found")
	}
	c.sort()
	return c.report, nil
}

// Match paths against directory entries, not Stat: a case-insensitive checkout
// must give the same result as a case-sensitive CI runner.
func (c *checker) visit(name string, d fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	if !utf8.ValidString(name) {
		return errors.New("non-UTF-8 path in checkout")
	}
	c.entries[name] = d
	if d.IsDir() {
		if path.Base(path.Dir(name)) == ".zoe" && d.Name() != "skills" && d.Name() != "personas" {
			return fs.SkipDir
		}
		if name == "build" || name == "dist" {
			return fs.SkipDir
		}
		switch d.Name() {
		case ".git", ".hg", ".svn", ".slots", "node_modules", "vendor", ".venv", "venv", ".cache", ".next", "__pycache__":
			return fs.SkipDir
		}
		if name != "." {
			if _, err := fs.Lstat(c.fsys, name+"/.git"); err == nil {
				return fs.SkipDir
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	if !strings.EqualFold(path.Ext(name), ".md") && !strings.EqualFold(path.Ext(name), ".markdown") {
		return nil
	}
	if !d.Type().IsRegular() {
		c.add(name, 1, "not-regular", "skipped symlink or special file")
		return nil
	}
	c.Files = append(c.Files, name)
	return nil
}

func (c *checker) read(name string) ([]byte, error) {
	f, err := c.fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxSize {
		return nil, fmt.Errorf("%s exceeds %d bytes", name, maxSize)
	}
	return b, nil
}

func localPath(file, target string) string {
	if target == "" {
		return file
	}
	if strings.HasPrefix(target, "/") {
		return path.Clean(target[1:])
	}
	return path.Join(path.Dir(file), target)
}
