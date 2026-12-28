// Command doccheck checks documentation against a directory tree without running project code.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var version = "dev"

type finding struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type report struct {
	Schema   int       `json:"schema"`
	Files    []string  `json:"files"`
	Findings []finding `json:"findings"`
}

func (r *report) add(file string, line int, rule, message string) {
	r.Findings = append(r.Findings, finding{file, line, rule, message})
}

func (r *report) sort() {
	slices.Sort(r.Files)
	slices.SortFunc(r.Findings, func(a, b finding) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Message, b.Message))
	})
	r.Findings = slices.Compact(r.Findings)
}

func printable(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return strconv.Quote(s)
	}
	return s
}

func run(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("doccheck", flag.ContinueOnError)
	flags.SetOutput(errOut)
	asJSON := flags.Bool("json", false, "write a JSON report including the file inventory")
	review := flags.Bool("review", false, "also check literal source paths, make targets and docs index coverage")
	showVersion := flags.Bool("version", false, "print the version")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "Usage: doccheck [options] [directory]\n\nCheck Markdown and agent files offline. Default directory: .")
		flags.PrintDefaults()
		fmt.Fprintln(errOut, "Exit: 0 clean, 1 findings, 2 usage or scan error.")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	if *showVersion {
		fmt.Fprintln(out, version)
		return 0
	}
	dir := "."
	if flags.NArg() == 1 {
		dir = flags.Arg(0)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		fmt.Fprintln(errOut, "doccheck:", printable(err.Error()))
		return 2
	}
	defer root.Close()
	r, err := scan(root.FS(), *review)
	if err != nil {
		fmt.Fprintln(errOut, "doccheck:", printable(err.Error()))
		return 2
	}
	if *asJSON {
		err = json.NewEncoder(out).Encode(r)
	} else {
		for _, f := range r.Findings {
			if _, err = fmt.Fprintf(out, "%s:%d: %s: %s\n", printable(f.Path), f.Line, f.Rule, printable(f.Message)); err != nil {
				break
			}
		}
		if err == nil {
			_, err = fmt.Fprintf(out, "%d files, %d findings\n", len(r.Files), len(r.Findings))
		}
	}
	if err != nil {
		fmt.Fprintln(errOut, "doccheck:", err)
		return 2
	}
	if len(r.Findings) > 0 {
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
