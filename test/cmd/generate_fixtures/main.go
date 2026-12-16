// Command generate_fixtures renders the install-script fixtures used by the
// bash (bats) and PowerShell (Pester) test suites into test/fixtures/, using
// the real gpipe generator so the fixtures always match the current templates
// rather than being hand-maintained.
//
// It produces:
//
//   - install_rendered.sh / install_rendered.ps1, rendered from a config with
//     pre/post hooks injected from test/fixtures/hooks/. The suites both call
//     individual functions from these files and grep them for the hook
//     sentinels.
//
//   - install_unsigned.sh / install_unsigned.ps1, the same config rendered
//     without signing, which the suites grep to prove an unsigned release's
//     installers carry no signature step.
//
//   - checksums.txt (and the fake_binary it covers), used by the checksum
//     verification tests.
//
// Fake binaries (fake_binary_go, fake_binary) are written as needed so checksum
// generation has real files to hash.
//
// This is called by `make generate_test_fixtures` and is a prerequisite of the
// bash and PS test targets.
//
// Usage:
//
//	go run ./test/cmd/generate_fixtures
package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/thomaslaurenson/gpipe/internal/installer"
)

func main() {
	repoRoot, err := repoRoot()
	if err != nil {
		log.Fatalf("could not resolve repo root: %v", err)
	}

	fixtureDir := filepath.Join(repoRoot, "test", "fixtures")
	if err := os.MkdirAll(fixtureDir, 0o755); err != nil {
		log.Fatalf("creating fixture dir: %v", err)
	}

	// Write a minimal fake binary so the generator can compute a real checksum
	fakeBinary := filepath.Join(fixtureDir, "fake_binary_go")
	if err := os.WriteFile(fakeBinary, []byte("fake binary for fixture generation\n"), 0o755); err != nil {
		log.Fatalf("writing fake binary: %v", err)
	}

	platforms := map[string]installer.PlatformEntry{
		"linux_amd64":   {Path: fakeBinary, Name: "mytool_linux_amd64"},
		"linux_arm64":   {Path: fakeBinary, Name: "mytool_linux_arm64"},
		"darwin_amd64":  {Path: fakeBinary, Name: "mytool_darwin_amd64"},
		"darwin_arm64":  {Path: fakeBinary, Name: "mytool_darwin_arm64"},
		"windows_amd64": {Path: fakeBinary, Name: "mytool_windows_amd64.exe"},
		"windows_arm64": {Path: fakeBinary, Name: "mytool_windows_arm64.exe"},
	}

	tplFS := os.DirFS(filepath.Join(repoRoot, "templates"))

	if err := generateFull(fixtureDir, repoRoot, platforms, tplFS); err != nil {
		log.Fatalf("generating fixtures: %v", err)
	}

	if err := generateChecksums(fixtureDir, tplFS); err != nil {
		log.Fatalf("generating checksum fixtures: %v", err)
	}

	fmt.Println("fixtures up to date")
}

// generateFull renders the install scripts, signed and unsigned, with pre/post
// hooks sourced from test/fixtures/hooks/.
func generateFull(fixtureDir, repoRoot string, platforms map[string]installer.PlatformEntry, tplFS fs.FS) error {
	hooksDir := filepath.Join(repoRoot, "test", "fixtures", "hooks")

	cfg := &installer.Config{
		GithubRepo: "testowner/testrepo",
		Version:    "v1.2.3",
		// Pinned so fixtures do not churn as `git describe` output changes
		GpipeVersion: "v0.0.0-fixture",
		Binary:       "mytool",
		Platforms:    platforms,
		// Signed, so the suites can exercise verify_signature and
		// Confirm-Signature with mocked cosign
		Sign: true,
		Hooks: installer.Hooks{
			PreSh:   filepath.Join(hooksDir, "pre_install.sh"),
			PostSh:  filepath.Join(hooksDir, "post_install.sh"),
			PrePs1:  filepath.Join(hooksDir, "pre_install.ps1"),
			PostPs1: filepath.Join(hooksDir, "post_install.ps1"),
		},
	}

	signed, err := installer.Generate(context.Background(), cfg, tplFS, installer.ModeNormal, os.Stderr)
	if err != nil {
		return err
	}

	cfg.Sign = false
	unsigned, err := installer.Generate(context.Background(), cfg, tplFS, installer.ModeNormal, os.Stderr)
	if err != nil {
		return err
	}

	return writeFiles(fixtureDir, map[string]string{
		"install_rendered.sh":  signed.InstallSh,
		"install_rendered.ps1": signed.InstallPs1,
		"install_unsigned.sh":  unsigned.InstallSh,
		"install_unsigned.ps1": unsigned.InstallPs1,
	})
}

// generateChecksums writes a stable checksums.txt fixture for bats tests.
func generateChecksums(fixtureDir string, tplFS fs.FS) error {
	checksumsFixture := filepath.Join(fixtureDir, "fake_binary")
	if err := os.WriteFile(checksumsFixture, []byte("#!/usr/bin/env bash\necho fake-binary\n"), 0o755); err != nil {
		return err
	}

	cfg := &installer.Config{
		GithubRepo: "testowner/testrepo",
		Version:    "v1.2.3",
		// Pinned so fixtures do not churn as `git describe` output changes
		GpipeVersion: "v0.0.0-fixture",
		Binary:       "mytool",
		Platforms: map[string]installer.PlatformEntry{
			"linux_amd64": {Path: checksumsFixture, Name: "fake_binary"},
		},
	}

	out, err := installer.Generate(context.Background(), cfg, tplFS, installer.ModeNormal, os.Stderr)
	if err != nil {
		return err
	}

	checksumsPath := filepath.Join(fixtureDir, "checksums.txt")
	if err := os.WriteFile(checksumsPath, []byte(out.Checksums), 0o644); err != nil {
		return fmt.Errorf("writing checksums.txt: %w", err)
	}
	fmt.Printf("wrote %s\n", checksumsPath)
	return nil
}

func writeFiles(dir string, files map[string]string) error {
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
		}
		fmt.Printf("wrote %s\n", path)
	}
	return nil
}

// repoRoot walks up from the working directory looking for go.mod.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found from %s", dir)
		}
		dir = parent
	}
}
