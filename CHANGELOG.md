# Changelog

## 1.5.3 - 2026-12-08

### Updated

- Bump cosign-installer to 4.1.4

## 1.5.2 - 2026-11-20

### Fixed

- Stamp installers with the commit SHA when the action is pinned to one

### Updated

- Bump cosign-installer to 4.1.3
- Build with the newest Go patch even when the runner has an older one cached

## 1.5.1 - 2026-10-23

### Updated

- Build the action and release binaries with the newest Go 1.27 patch release
- Update dependencies

## 1.5.0 - 2026-09-24

### Changed

- Warn and continue with the checksum check when cosign is not installed

### Fixed

- Generate installers without a signature step for unsigned releases

## 1.4.1 - 2026-08-11

### Fixed

- Install Go in the action instead of relying on the runner image

## 1.4.0 - 2026-08-06

### Added

- Ship the GitHub Action from this repository, replacing gpipe-action

### Changed

- Print errors once instead of twice, without a usage dump
- Report the install directory instead of editing shell profiles

### Fixed

- Detect a shadowing binary on PATH for user installs, not just system installs
- Stop treating a failed release lookup as no release in the prerelease workflow
- Run CI for changes to the installer templates

### Removed

- Remove the install-name, sign, and completions config keys
- Remove the platforms subcommand and the binary and install-name flags
- Remove shell completion installation from the generated installers
- Remove the version pin and sync machinery the separate action repository needed

## 1.3.0 - 2026-08-02

### Added

- Stamp the generating gpipe version into both install scripts
- Notify gpipe-action on release so it can bump its pinned gpipe version

### Changed

- Rename the generated Version header to Release-Version

## 1.2.0 - 2026-07-29

### Added

- Validate PowerShell hooks before generation, matching the existing bash hook check
- Include the install scripts in checksums.txt so they can be verified before being run

### Changed

- Bind the cosign certificate identity to the release tag so signatures cannot be replayed
- Reject unknown keys in .gpipe.yml and non-github.com remotes, accept prerelease versions
- Limit each generated script to the platforms it can actually install
- Give every line of installer output a level label, and hide cosign and download chatter unless it fails

### Fixed

- Fix Windows PowerShell user installs, PATH scope, duplicate .exe naming, and silent failures
- Fix shell completion install paths and zsh fpath wiring so completions load
- Retry failed downloads and warn when another binary shadows the install directory on PATH

## 1.1.1 - 2026-07-06

### Added

- Add windows/arm64 to the release build matrix
- Add an MIT license

### Changed

- Consolidate install script test fixtures into a single generated set

### Fixed

- Harden repo, binary, and asset name validation against shell metacharacter injection
- Anchor the cosign certificate identity pattern so it matches the target repository
- Match checksums and PATH entries exactly instead of by substring
- Fix install.ps1 parameter binding by declaring the param block at script

### Updated

- Update actions/checkout to v7 in all workflows

## 1.1.0 - 2026-05-28

### Added

- Bash testing using BATS
- Powershell testing using Pester

### Updated

- Modularised install scripts to improve testing capability
- General test coverage in gpipe tool

## 1.0.0 - 2026-05-17

### Added

- Initial release
