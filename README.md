# doccheck

Check Markdown, agent instructions and skills against the files in a checkout.
One Go binary, no network, Git commands or model calls during a scan.

## Install

With Go 1.27 and Make, from a checkout:

```sh
make install
```

Put `~/.local/bin` on `PATH`. For other locations and release binaries see
[development](docs/development.md).

## First run

```sh
doccheck .
doccheck -review -json .
```

The first command checks local links, anchors, examples and agent files.
The second adds checks that need judgment, like whether a documented Make
target belongs to this project. Exit 0 means no findings, 1 means findings,
2 means the scan or invocation failed. A clean scan doesn't prove the prose
matches the code.

| Guide | Contents |
| --- | --- |
| [Checks](docs/checks.md) | Rules, exclusions, report format and limits |
| [Development](docs/development.md) | Build, test, install and release |

## Security

See [SECURITY.md](SECURITY.md) for reporting and trust boundaries.

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
