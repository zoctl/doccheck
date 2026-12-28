# Development

`make` lists targets. `make build` produces `bin/doccheck`. `make install`
builds and installs in `~/.local/bin`. Set `PREFIX` for its `bin` directory,
`BINDIR` for an exact directory or `DESTDIR` for staging. `make uninstall`
uses the same settings. `GO`, `VERSION` and `LDFLAGS` override the Go command,
Git-derived version and linker flags. `make clean` removes `bin/` and `dist/`.

`make check` runs vet, race tests, cross builds, formatting checks, installer
tests with a fake GitHub CLI and the review scan on this checkout. Add both
positive and negative examples for new rules. Keep output stable across roots,
keep rule identifiers stable and document new checks here in [checks](checks.md).

## Releases

CI checks pushes to main and pull requests on Linux and macOS. A pushed `v*`
tag runs the same checks before the release job runs `make dist` and creates a
GitHub release. Use a new version tag for each release. Packages include
cgo-free binaries for Linux (amd64, arm64, arm), macOS (amd64, arm64) and
Windows (amd64), plus `checksums.txt`, LICENSE and NOTICE.

After a release exists, review [install.sh](../install.sh) and run
`sh install.sh` on macOS or Linux with GitHub CLI access to the repository.
It downloads the latest release or `DOCCHECK_VERSION` tag and checks the
binary against that release's SHA-256 manifest before installing it in
`DOCCHECK_INSTALL_DIR` (default `~/.local/bin`). It needs `sha256sum` or
`shasum`. Checksums detect corruption, not a compromised publisher. On Windows,
download the `.exe` and verify its SHA-256 against the same release's manifest.
