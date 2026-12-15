# gpipe

![Release Build](https://img.shields.io/github/actions/workflow/status/thomaslaurenson/gpipe/tag.yml?style=flat&label=release&logo=github) ![Main Build](https://img.shields.io/github/actions/workflow/status/thomaslaurenson/gpipe/main.yml?style=flat&label=main&logo=github)

![Release Version](https://img.shields.io/github/v/release/thomaslaurenson/gpipe?style=flat&logo=github) ![Release downloads](https://img.shields.io/github/downloads/thomaslaurenson/gpipe/total?style=flat&label=downloads&logo=github)

![Go Version](https://img.shields.io/github/go-mod/go-version/thomaslaurenson/gpipe?style=flat&logo=go) ![Code Coverage](https://img.shields.io/badge/Coverage-75.1%25-blue?style=flat&logo=go)

Automated, cross-platform, language-agnostic, opinionated installer generation for GitHub binaries, with checksum and cosign signature verification

## Overview

A release that attaches raw binaries leaves every user to pick the right asset, download it, check it and put it on their `PATH`. gpipe generates an `install.sh` and an `install.ps1` that do all of that, so a project installs with `curl | bash`. Each installer detects the platform, downloads the asset, verifies its SHA-256 and, for a signed release, its cosign signature, then installs the binary. gpipe only reads built binaries from disk, so it works whatever produced them.

gpipe runs as a GitHub Action or from the command line. Its installers run on Linux and macOS (`install.sh`) and on Windows (`install.ps1`). It does not build the binaries or publish the release. The step before it builds, and `gh release create` after it publishes.

## Installation

In a workflow, use the action:

```yaml
- uses: thomaslaurenson/gpipe@v1
```

The action builds gpipe from its own checkout, with a Go it sets up itself, so `@v1` gets the latest v1.x and `@v1.4.0` pins exactly.

To run gpipe yourself, download a binary from the [releases page](https://github.com/thomaslaurenson/gpipe/releases), or use the installer script:

```sh
curl -fsSL https://github.com/thomaslaurenson/gpipe/releases/latest/download/install.sh | bash
```

On Windows, use the PowerShell installer script:

```powershell
irm https://github.com/thomaslaurenson/gpipe/releases/latest/download/install.ps1 | iex
```

You can also install with Go:

```sh
go install github.com/thomaslaurenson/gpipe@latest
```

To build from a clone, which needs the Go version named in `go.mod`, run `make build`. It writes the binary to `dist/gpipe`.

## Usage

### Add gpipe to a release

List each platform's binary in `.gpipe.yml`, at the root of the repository. `path` is where the build leaves the binary, and `name` is its asset name on the release:

```yaml
binary: mycli

platforms:
  linux_amd64:
    path: ./dist/mycli-linux-x86_64
    name: mycli-linux-x86_64
  darwin_arm64:
    path: ./dist/mycli-darwin-aarch64
    name: mycli-darwin-aarch64
  windows_amd64:
    path: ./dist/mycli-windows-x86_64.exe
    name: mycli-windows-x86_64.exe
```

Then run gpipe between the build and the release. The pattern is build, gpipe, release, for any toolchain. This workflow builds with goreleaser, and only the build step changes for CMake, Cargo or plain `make`:

```yaml
name: Release

on:
  push:
    tags: ["v*"]

jobs:
  release:
    runs-on: ubuntu-24.04
    permissions:
      contents: write
      id-token: write  # only needed for cosign_sign
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0

      - uses: actions/setup-go@v7
        with:
          go-version-file: go.mod

      - name: Build binaries
        uses: goreleaser/goreleaser-action@v7
        with:
          version: "~> v2"
          args: build --clean
        env:
          GORELEASER_CURRENT_TAG: ${{ github.ref_name }}

      - uses: thomaslaurenson/gpipe@v1
        with:
          cosign_sign: true

      - name: Create release
        run: |
          gh release create "${GITHUB_REF_NAME}" \
            dist/mycli-* \
            install.sh install.ps1 \
            checksums.txt checksums.txt.sigstore.json
        env:
          GH_TOKEN: ${{ github.token }}
```

The action takes the tag and the repository from the run, and `action.yml` describes its inputs. For a Go project, this goreleaser build names the binaries to match `.gpipe.yml` and leaves them straight in `dist/`:

```yaml
builds:
  - env: [CGO_ENABLED=0]
    binary: >-
      mycli-{{ .Os }}-{{ if eq .Arch "amd64" }}x86_64{{ else if eq .Arch "arm64" }}aarch64{{ else }}{{ .Arch }}{{ end }}
    no_unique_dist_dir: true
    goos: [linux, darwin, windows]
    goarch: [amd64, arm64]
```

### Install from a release

A release made this way installs with one command:

```sh
curl -fsSL https://github.com/<owner>/<repo>/releases/latest/download/install.sh | bash
```

The installer puts the binary in `/usr/local/bin`. Where it cannot write there, it offers `sudo` or `~/.local/bin` at a terminal, and prints both commands otherwise. Pass `--user` to go straight to `~/.local/bin`, with `bash -s -- --user` after the pipe. Run an installer with `--help` for its other options.

### Sign a release

Set `cosign_sign: true` on the action, or pass `--sign` to `gpipe generate`, to sign `checksums.txt` with cosign. The job needs `id-token: write`.

The installers of a signed release check the signature before the checksum. When cosign is installed, the check runs. When it is not, the installer warns and carries on with the checksum alone, and `--no-verify` skips the check even when cosign is installed. The installers of an unsigned release verify the SHA-256 only.

### Check an installer before running it

`checksums.txt` covers `install.sh` and `install.ps1` as well as the binaries, so you can check an installer before you run it. This checks gpipe's own:

```console
$ curl -fsSLO https://github.com/thomaslaurenson/gpipe/releases/latest/download/install.sh
$ curl -fsSLO https://github.com/thomaslaurenson/gpipe/releases/latest/download/checksums.txt
$ sha256sum --check --ignore-missing checksums.txt
install.sh: OK
$ bash install.sh
```

For a signed release, the `verify_signature` function in `install.sh` holds the exact `cosign verify-blob` command that checks `checksums.txt` itself.

### Try a config locally

Use this to check `.gpipe.yml` and its hooks before a release:

```console
$ gpipe validate --version v1.6.0
[*] Detected repo: thomaslaurenson/gpipe
[*] Config is valid
```

`--repo` and `--version` default to the git remote and the nearest tag, and gpipe prints what it detected. `gpipe generate --dry-run` writes the installers without needing every binary to be built.

Run `gpipe --help` for every command and flag.

## Configuration

`.gpipe.yml` has three keys:

```yaml
binary: mycli              # required: binary name, also the name written to disk

platforms:                 # required: at least one
  linux_amd64:             # linux_amd64, linux_arm64, darwin_amd64,
    path: ./dist/mycli-linux-x86_64    # darwin_arm64, windows_amd64, windows_arm64
    name: mycli-linux-x86_64

hooks:                     # optional
  pre-sh:   .gpipe/pre-install.sh    # before download in install.sh
  post-sh:  .gpipe/post-install.sh   # after install in install.sh
  pre-ps1:  .gpipe/pre-install.ps1   # before download in install.ps1
  post-ps1: .gpipe/post-install.ps1  # after install in install.ps1
```

Each installer carries only the platforms it can install, so `install.sh` never has a `windows_*` branch. The repository and version are not in the file, because they belong to the run. An unknown key is an error rather than being ignored.

### Hooks

gpipe copies each hook file into its installer as it is. These variables are in scope:

| Variable | Available in | Description |
|---|---|---|
| `GITHUB_REPO` / `$script:GithubRepo` | pre, post | `owner/repo` |
| `VERSION` / `$script:Version` | pre, post | release version tag |
| `BINARY` / `$script:Binary` | pre, post | binary name |
| `INSTALL_DIR` / `$installDir` | post | where the binary was installed |

A bash hook runs in a subshell that inherits `set -euo pipefail`, and a PowerShell hook runs inside `& { }` with `$ErrorActionPreference = 'Stop'`. Guard anything optional, or a failure stops the install after the binary is already in place. Use `exit 0` to leave a hook without stopping the installer.

The installers' `ok`, `info`, `warn` and `error` helpers are in scope, so a hook's output matches the installer's `[LEVEL]` format. gpipe checks each hook's syntax before generating, with `bash -n`, and with the PowerShell parser when `pwsh` is available.

## Development

gpipe needs the Go version named in `go.mod`. Its tests are Go, plus [bats-core](https://github.com/bats-core/bats-core) for `install.sh` and Pester for `install.ps1`. bats is a submodule, so a fresh clone needs `git submodule update --init --recursive`. The PowerShell targets need `pwsh` with Pester 5 or later and PSScriptAnalyzer.

`make help` lists every target. Before you push, run everything CI runs:

```sh
make ci
```
