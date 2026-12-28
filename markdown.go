package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"go.yaml.in/yaml/v3"
)

// Only Continue sees an explicit closing fence. Close also runs at EOF.
type fences struct{ parser.BlockParser }

func (f fences) Open(parent ast.Node, r text.Reader, ctx parser.Context) (ast.Node, parser.State) {
	_, seg := r.PeekLine()
	node, state := f.BlockParser.Open(parent, r, ctx)
	if node != nil {
		node.SetAttributeString("opening", seg.Start)
	}
	return node, state
}
func (f fences) Continue(node ast.Node, r text.Reader, ctx parser.Context) parser.State {
	state := f.BlockParser.Continue(node, r, ctx)
	if state == parser.Close {
		node.SetAttributeString("closed", true)
	}
	return state
}

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough), goldmark.WithParserOptions(parser.WithBlockParsers(util.Prioritized(fences{parser.NewFencedCodeBlockParser()}, 699))))

func (c *checker) parse(file string, src []byte) (*document, error) {
	d := &document{anchors: map[string]bool{}}
	switch path.Base(file) {
	case "AGENTS.md", "CLAUDE.md":
		if len(bytes.TrimSpace(src)) == 0 {
			c.add(file, 1, "empty-instructions", "empty agent instructions")
		}
		if c.review && path.Base(file) == "CLAUDE.md" && c.entries[path.Join(path.Dir(file), "AGENTS.md")] != nil {
			c.add(file, 1, "agent-scope", "AGENTS.md also exists in this directory; check precedence")
		}
	case "SKILL.md":
		c.skill(file, src)
	}
	// Keep byte offsets aligned with the original file, even for multiline links.
	var breaks []int
	for i, b := range src {
		if b == '\n' {
			breaks = append(breaks, i)
		}
	}
	line := func(offset int) int { return 1 + sort.SearchInts(breaks, offset) }
	root := markdown.Parser().Parse(text.NewReader(src))
	next := map[string]int{}
	err := ast.Walk(root, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Heading:
			base := slug(string(v.Text(src)))
			id := base
			for d.anchors[id] {
				next[base]++
				id = fmt.Sprintf("%s-%d", base, next[base])
			}
			d.anchors[id] = true
		case *ast.Link:
			d.links = append(d.links, reference{line(position(v)), string(v.Destination)})
		case *ast.Image:
			d.links = append(d.links, reference{line(position(v)), string(v.Destination)})
		case *ast.RawHTML:
			d.htmlRefs(v.Text(src), line(v.Segments.At(0).Start))
		case *ast.HTMLBlock:
			if v.Lines().Len() > 0 {
				d.htmlRefs(v.Text(src), line(v.Lines().At(0).Start))
			}
		case *ast.CodeSpan:
			if c.review {
				if err := c.literal(file, line(position(v)), string(v.Text(src))); err != nil {
					return ast.WalkStop, err
				}
			}
		case *ast.FencedCodeBlock:
			if pos, ok := v.AttributeString("opening"); ok {
				if _, closed := v.AttributeString("closed"); !closed {
					c.add(file, line(pos.(int)), "open-fence", "missing closing code fence")
				}
			}
			switch string(v.Language(src)) {
			case "json":
				if !json.Valid(v.Lines().Value(src)) {
					c.add(file, line(v.Info.Segment.Start), "json-example", "invalid JSON example")
				}
			case "sh", "shell", "bash", "console":
				if c.review {
					for i := 0; i < v.Lines().Len(); i++ {
						seg := v.Lines().At(i)
						if err := c.makeCommand(file, line(seg.Start), string(seg.Value(src))); err != nil {
							return ast.WalkStop, err
						}
					}
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return d, err
}

// Inline nodes don't have Lines. Prefer their first piece of text and fall
// back to the enclosing block for empty labels.
func position(n ast.Node) int {
	for child := n.FirstChild(); child != nil; child = child.FirstChild() {
		if t, ok := child.(*ast.Text); ok {
			return t.Segment.Start
		}
	}
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Type() == ast.TypeBlock && p.Lines().Len() > 0 {
			return p.Lines().At(0).Start
		}
	}
	return 0
}

var htmlAttr = regexp.MustCompile(`(?i)\s(id|name|src|href)\s*=\s*(?:"([^"]*)"|'([^']*)')`)

func (d *document) htmlRefs(b []byte, line int) {
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("<!--")) {
		return
	}
	prev := 0
	for _, m := range htmlAttr.FindAllSubmatchIndex(b, -1) {
		attr := strings.ToLower(string(b[m[2]:m[3]]))
		start, end := m[4], m[5]
		if start < 0 {
			start, end = m[6], m[7]
		}
		value := string(b[start:end])
		line += bytes.Count(b[prev:start], []byte("\n"))
		prev = start
		if attr == "src" || attr == "href" {
			d.links = append(d.links, reference{line, value})
		} else {
			d.anchors[value] = true
		}
	}
}

func slug(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '-' || r == '_':
			return unicode.ToLower(r)
		}
		return -1
	}, html.UnescapeString(s))
}

func (c *checker) link(file string, ref reference) {
	raw := html.UnescapeString(string(util.UnescapePunctuations([]byte(ref.dest))))
	if strings.HasPrefix(raw, "//") {
		return
	}
	u, err := url.Parse(raw)
	if err != nil {
		c.add(file, ref.line, "link-url", "invalid link destination")
		return
	}
	if u.IsAbs() || u.Host != "" {
		return
	}
	target := localPath(file, u.Path)
	if !fs.ValidPath(target) {
		c.add(file, ref.line, "link-outside", "link leaves the scan root")
		return
	}
	if file == "README.md" {
		c.indexed[target] = true
	}
	entry := c.entries[target]
	if entry == nil {
		c.add(file, ref.line, "link-path", fmt.Sprintf("missing or wrong case: %q", target))
		return
	}
	if entry.Type()&fs.ModeSymlink != 0 {
		c.add(file, ref.line, "link-symlink", "not following symlink: "+target)
		return
	}
	if entry.IsDir() {
		target = path.Join(target, "README.md")
	}
	if dest := c.docs[target]; dest != nil && u.Fragment != "" && !dest.anchors[u.Fragment] {
		c.add(file, ref.line, "link-anchor", fmt.Sprintf("no anchor %q in %s", u.Fragment, target))
	}
}

func (c *checker) skill(file string, src []byte) {
	lines := bytes.Split(src, []byte("\n"))
	if string(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if string(lines[i]) != "---" {
				continue
			}
			var fields map[string]any
			if yaml.Unmarshal(bytes.Join(lines[1:i], []byte("\n")), &fields) != nil {
				c.add(file, 1, "skill-header", "invalid YAML front matter")
				return
			}
			if s, _ := fields["description"].(string); strings.TrimSpace(s) == "" {
				c.add(file, 1, "skill-description", "expected a nonempty description string")
			}
			if name, ok := fields["name"]; ok && path.Dir(file) != "." && name != path.Base(path.Dir(file)) {
				c.add(file, 1, "skill-name", "name differs from the parent directory")
			}
			if len(bytes.TrimSpace(bytes.Join(lines[i+1:], []byte("\n")))) == 0 {
				c.add(file, i+1, "skill-body", "missing instructions")
			}
			return
		}
	}
	c.add(file, 1, "skill-header", "expected YAML front matter between --- lines")
}
