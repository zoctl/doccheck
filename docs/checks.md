# Checks

`doccheck [-json] [-review] [directory]` scans the directory (default `.`).
Use `-help` for usage or `-version` for the build identifier. Run once per
repository, from a stable checkout. No Git index or ignore file is needed:
local and ignored Markdown, including nested instructions, counts too.

## Inputs

The scanner inventories regular `.md` and `.markdown` files, ignoring extension
case. It skips nested repositories identified by `.git`, root `build/` and
`dist/`, and directories named `.git`, `.hg`, `.svn`, `.slots`, `node_modules`,
`vendor`, `.venv`, `venv`, `.cache`, `.next` or `__pycache__`. Under `.zoe/`
it scans immediate Markdown files and descends only into `skills/` and
`personas/`. Files in excluded directories aren't available as link targets.
Use the directory itself as a separate scan root if appropriate.

Each file read must fit in 4 MiB. An oversized input, unreadable directory or
file, or non-UTF-8 filename fails the scan. The scanner doesn't follow symlinks
in the tree. It does not check tracked status, external links, commands at
runtime, or whether an instruction applies or is still true.

## Default rules

| Rule | Finding |
| --- | --- |
| `no-docs` | No regular Markdown files found |
| `encoding`, `not-regular` | Non-UTF-8 or NUL in Markdown, or a symlink or special file instead of a regular document |
| `link-url`, `link-outside` | Invalid URL or local link that leaves the scan root |
| `link-path`, `link-symlink` | No exact-case entry, or the target itself is a symlink |
| `link-anchor` | Fragment not found in the target Markdown or directory README |
| `open-fence`, `json-example` | Unclosed code fence or invalid JSON in a `json` fence |
| `empty-instructions` | Empty or whitespace-only AGENTS.md or CLAUDE.md |
| `skill-header`, `skill-description` | SKILL.md needs YAML between `---` lines with a nonempty string description |
| `skill-name`, `skill-body` | Optional name doesn't match the containing directory below the root, or instructions are empty |

Markdown uses Goldmark with tables and strikethrough. Links and images include
resolved reference links and simple quoted HTML `href` and `src` attributes.
An unresolved reference label is ordinary text. Paths are relative to the
source document; a leading slash means the scan root. Paths and fragments are
URL-decoded, queries ignored. Absolute URLs and network locations aren't fetched.

Heading IDs approximate GitHub: lowercase letters, numbers, marks, underscores
and hyphens survive, spaces become hyphens and repeats take `-1`, `-2`, etc.
Quoted HTML `id` and `name` attributes also count. Complex HTML, Unicode,
renderer extensions and generated anchors can differ from the published page.

## Review rules

`-review` adds these findings to the same report and exit status. Confirm them
against the source before editing. They are candidates, not CI requirements.

- `docs-index`: a Markdown file directly under `docs/` isn't linked from the
  root README.md, if present.
- `agent-scope`: AGENTS.md and CLAUDE.md share a directory. Check precedence.
- `source-path`, `source-line`: inline code names a missing source file or a
  line outside it. The scanner recognizes common source and config extensions,
  tries the root then the document directory, and only flags missing files
  with a line number or a path under a known top-level entry.
- `make-file`, `make-target`: simple Make commands in inline code or `sh`,
  `bash`, `shell` and `console` fences don't match a local makefile or literal
  target. Commands start at the scan root and may use a leading `-C` directory.
  Existing paths also count as targets. Includes, variable expansion, pattern
  rules, shell state and instructions for another repository need human review.

## Reports

Text gives `path:line: rule: message` and totals. `-json` writes one object
on stdout with the sorted inventory and findings, including empty arrays:

```json
{"schema":1,"files":["README.md"],"findings":[{"path":"README.md","line":3,"rule":"link-path","message":"missing or wrong case: \"guide.md\""}]}
```

Paths are slash-separated relative to the scan root. Lines start at 1; a
file-level finding uses line 1. Findings sort by path, numeric line, rule and
message. Identical findings collapse. Reports contain no timestamps or absolute
checkout prefix. Compare the same binary, flags and input tree, including
ignored files. Exit 0 or 1 yields a complete report. On exit 2, read stderr
and discard partial output.
