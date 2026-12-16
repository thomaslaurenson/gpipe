package installer_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/thomaslaurenson/gpipe/internal/installer"
)

// testTemplateFS points at the root templates/ directory.
// During go test, the working directory is set to the package source directory (internal/installer/),
// so ../../templates resolves to the repo-root templates/ folder.
var testTemplateFS = os.DirFS("../../templates")

// minimalCfg returns a config pointing at real temp binary files.
func minimalCfg(t *testing.T) (*installer.Config, string) {
	t.Helper()
	dir := t.TempDir()

	binPath := filepath.Join(dir, "mycli-linux-x86_64")
	if err := os.WriteFile(binPath, []byte("fake binary content"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &installer.Config{
		GithubRepo: "owner/mycli",
		Version:    "v1.2.3",
		Binary:     "mycli",
		Platforms: map[string]installer.PlatformEntry{
			"linux_amd64": {Path: binPath, Name: "mycli-linux-x86_64"},
		},
	}
	return cfg, dir
}

// fakeTool puts an executable shell script named name first on PATH for the
// rest of the test. It sets PATH, so a test that calls it cannot be parallel.
func fakeTool(t *testing.T, name, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake tools are shell scripts")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// lingerScript exits 0 but leaves a child holding its output open past
// command's WaitDelay, so the run ends in exec.ErrWaitDelay: the command
// finished without giving an answer.
const lingerScript = "echo ok\nsleep 3 &\n"

func TestGenerate_NoLeftoverMarkers(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, s := range []string{out.InstallSh, out.InstallPs1} {
		if strings.Contains(s, "{{") || strings.Contains(s, "}}") {
			t.Errorf("output contains leftover markers:\n%s", s)
		}
	}
}

func TestGenerate_ChecksumFormat(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// One line per platform binary, plus install.sh and install.ps1 themselves
	// (added so the scripts can be verified out-of-band the same way the
	// binaries are).
	lines := strings.Split(strings.TrimSpace(out.Checksums), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 checksum lines, got %d: %q", len(lines), lines)
	}
	// Format: "<64 hex chars>  <filename>" (two-space separator is sha256sum format)
	parts := strings.SplitN(lines[0], "  ", 2)
	if len(parts) != 2 {
		t.Fatalf("checksum line not in sha256sum format: %q", lines[0])
	}
	if len(parts[0]) != 64 {
		t.Errorf("expected 64-char hex hash, got %d chars: %q", len(parts[0]), parts[0])
	}
	if parts[1] != "mycli-linux-x86_64" {
		t.Errorf("expected filename mycli-linux-x86_64, got %q", parts[1])
	}
	if !strings.Contains(lines[1], "  install.sh") {
		t.Errorf("expected install.sh checksum entry, got: %q", lines[1])
	}
	if !strings.Contains(lines[2], "  install.ps1") {
		t.Errorf("expected install.ps1 checksum entry, got: %q", lines[2])
	}
}

func TestGenerate_MultiplePlatformsChecksumOrder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Create fake binaries for multiple platforms
	platforms := map[string]installer.PlatformEntry{}
	for _, p := range []struct {
		id   string
		name string
	}{
		{"linux_amd64", "mycli-linux-x86_64"},
		{"linux_arm64", "mycli-linux-aarch64"},
		{"darwin_amd64", "mycli-darwin-x86_64"},
	} {
		binPath := filepath.Join(dir, p.name)
		if err := os.WriteFile(binPath, []byte("fake binary "+p.id), 0o755); err != nil {
			t.Fatal(err)
		}
		platforms[p.id] = installer.PlatformEntry{Path: binPath, Name: p.name}
	}

	cfg := &installer.Config{
		GithubRepo: "owner/mycli",
		Version:    "v1.2.3",
		Binary:     "mycli",
		Platforms:  platforms,
	}

	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 3 platform binaries, then install.sh and install.ps1 themselves
	lines := strings.Split(strings.TrimSpace(out.Checksums), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 checksum lines, got %d: %q", len(lines), lines)
	}

	// Verify canonical order: linux_amd64, linux_arm64, darwin_amd64
	if !strings.Contains(lines[0], "mycli-linux-x86_64") {
		t.Errorf("expected linux_amd64 first, got: %q", lines[0])
	}
	if !strings.Contains(lines[1], "mycli-linux-aarch64") {
		t.Errorf("expected linux_arm64 second, got: %q", lines[1])
	}
	if !strings.Contains(lines[2], "mycli-darwin-x86_64") {
		t.Errorf("expected darwin_amd64 third, got: %q", lines[2])
	}
	if !strings.Contains(lines[3], "  install.sh") {
		t.Errorf("expected install.sh fourth, got: %q", lines[3])
	}
	if !strings.Contains(lines[4], "  install.ps1") {
		t.Errorf("expected install.ps1 fifth, got: %q", lines[4])
	}
}

// The installers write no shell completions and edit no dotfiles. Both would
// touch files the user did not ask the installer to touch, so their absence is
// asserted rather than left to the templates.
func TestGenerate_NoCompletionsOrDotfileWrites(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, marker := range []string{"completion", ".bashrc", ".zshrc", ".zfunc", "config.fish"} {
		if strings.Contains(out.InstallSh, marker) {
			t.Errorf("install.sh should not reference %q", marker)
		}
	}
	if strings.Contains(out.InstallPs1, "Install-Completion") {
		t.Error("install.ps1 should not contain Install-Completion")
	}
}

func TestGenerate_HookInjectedAndWrapped(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		filename string
		content  string
		set      func(cfg *installer.Config, path string)
		script   func(out *installer.Output) string
		sentinel string
	}{
		{
			name:     "sh pre-install",
			filename: "pre-install.sh",
			content:  "echo 'pre hook'",
			set:      func(cfg *installer.Config, p string) { cfg.Hooks.PreSh = p },
			script:   func(o *installer.Output) string { return o.InstallSh },
			sentinel: "# gpipe test: pre-install-hook",
		},
		{
			name:     "sh post-install",
			filename: "post-install.sh",
			content:  "echo 'post hook'",
			set:      func(cfg *installer.Config, p string) { cfg.Hooks.PostSh = p },
			script:   func(o *installer.Output) string { return o.InstallSh },
			sentinel: "# gpipe test: post-install-hook",
		},
		{
			name:     "ps1 pre-install",
			filename: "pre-install.ps1",
			content:  "Write-Host 'pre hook'",
			set:      func(cfg *installer.Config, p string) { cfg.Hooks.PrePs1 = p },
			script:   func(o *installer.Output) string { return o.InstallPs1 },
			sentinel: "# gpipe test: pre-install-hook",
		},
		{
			name:     "ps1 post-install",
			filename: "post-install.ps1",
			content:  "Write-Host 'post hook'",
			set:      func(cfg *installer.Config, p string) { cfg.Hooks.PostPs1 = p },
			script:   func(o *installer.Output) string { return o.InstallPs1 },
			sentinel: "# gpipe test: post-install-hook",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, dir := minimalCfg(t)
			hookPath := filepath.Join(dir, tc.filename)
			if err := os.WriteFile(hookPath, []byte(tc.content+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			tc.set(cfg, hookPath)

			out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			script := tc.script(out)
			if !strings.Contains(script, tc.sentinel) {
				t.Errorf("missing sentinel %q", tc.sentinel)
			}
			if !strings.Contains(script, tc.content) {
				t.Errorf("missing hook content %q", tc.content)
			}
		})
	}
}

func TestGenerate_NoHookLeavesNoMarker(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, marker := range []string{
		"# gpipe test: pre-install-hook",
		"# gpipe test: post-install-hook",
	} {
		if strings.Contains(out.InstallSh, marker) {
			t.Errorf("install.sh should not contain %q when no hooks are configured", marker)
		}
		if strings.Contains(out.InstallPs1, marker) {
			t.Errorf("install.ps1 should not contain %q when no hooks are configured", marker)
		}
	}
}

func TestGenerate_HookSyntaxErrorFails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		filename string
		content  string
		set      func(cfg *installer.Config, path string)
		want     error
		needPwsh bool
	}{
		{
			name:     "broken bash hook",
			filename: "bad.sh",
			content:  "if [\n",
			set:      func(cfg *installer.Config, p string) { cfg.Hooks.PreSh = p },
			want:     installer.ErrBashSyntax,
		},
		{
			name:     "broken powershell hook",
			filename: "bad.ps1",
			content:  "if (\n",
			set:      func(cfg *installer.Config, p string) { cfg.Hooks.PrePs1 = p },
			want:     installer.ErrPs1Syntax,
			needPwsh: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.needPwsh {
				if _, err := exec.LookPath("pwsh"); err != nil {
					t.Skip("pwsh not installed, cannot exercise the ps1 syntax check")
				}
			}

			cfg, dir := minimalCfg(t)
			hookPath := filepath.Join(dir, tc.filename)
			if err := os.WriteFile(hookPath, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			tc.set(cfg, hookPath)

			_, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
			if !errors.Is(err, tc.want) {
				t.Errorf("expected %v, got: %v", tc.want, err)
			}
		})
	}
}

func TestGenerate_UnfinishedHookCheckIsNotASyntaxError(t *testing.T) {
	tests := []struct {
		name     string
		tool     string
		filename string
		set      func(cfg *installer.Config, path string)
		notWant  error
	}{
		{
			name:     "bash",
			tool:     "bash",
			filename: "hook.sh",
			set:      func(cfg *installer.Config, p string) { cfg.Hooks.PreSh = p },
			notWant:  installer.ErrBashSyntax,
		},
		{
			name:     "pwsh",
			tool:     "pwsh",
			filename: "hook.ps1",
			set:      func(cfg *installer.Config, p string) { cfg.Hooks.PrePs1 = p },
			notWant:  installer.ErrPs1Syntax,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fakeTool(t, tc.tool, lingerScript)

			cfg, dir := minimalCfg(t)
			hookPath := filepath.Join(dir, tc.filename)
			if err := os.WriteFile(hookPath, []byte("echo hello\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			tc.set(cfg, hookPath)

			_, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
			if !errors.Is(err, exec.ErrWaitDelay) {
				t.Errorf("expected %v, got: %v", exec.ErrWaitDelay, err)
			}
			if errors.Is(err, tc.notWant) {
				t.Errorf("a check that did not finish was reported as %v", tc.notWant)
			}
		})
	}
}

func TestGenerate_Ps1SyntaxCheckSkippedWhenPwshMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	dir := t.TempDir()
	hookPath := filepath.Join(dir, "hook.ps1")
	os.WriteFile(hookPath, []byte("Write-Host 'hello'\n"), 0o644)

	cfg := &installer.Config{
		GithubRepo: "owner/mycli",
		Version:    "v1.2.3",
		Binary:     "mycli",
		Platforms: map[string]installer.PlatformEntry{
			"linux_amd64": {Path: "/nonexistent", Name: "mycli-linux-x86_64"},
		},
		Hooks: installer.Hooks{PrePs1: hookPath},
	}

	// Should not error on missing pwsh - syntax check is skipped with a warning
	var warnings bytes.Buffer
	_, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeDryRun, &warnings)
	if err != nil {
		t.Fatalf("missing pwsh should skip syntax check, not error: %v", err)
	}
	if !strings.Contains(warnings.String(), "pwsh") || !strings.Contains(warnings.String(), hookPath) {
		t.Errorf("warnings should name pwsh and the hook, got: %q", warnings.String())
	}
}

func TestGenerate_DryRunSkipsMissingBinary(t *testing.T) {
	t.Parallel()
	cfg := &installer.Config{
		GithubRepo: "owner/mycli",
		Version:    "v1.2.3",
		Binary:     "mycli",
		Platforms: map[string]installer.PlatformEntry{
			"linux_amd64": {Path: "/nonexistent/mycli-linux-x86_64", Name: "mycli-linux-x86_64"},
		},
	}

	var warnings bytes.Buffer
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeDryRun, &warnings)
	if err != nil {
		t.Fatalf("dry-run should not error on missing binary, got: %v", err)
	}
	if !strings.Contains(warnings.String(), "linux_amd64") {
		t.Errorf("warnings should name the skipped platform, got: %q", warnings.String())
	}
	if strings.Contains(out.Checksums, "mycli-linux-x86_64") {
		t.Errorf("missing binary should have no checksum entry, got: %q", out.Checksums)
	}
	// install.sh/install.ps1 are rendered in-memory regardless of which
	// platform binaries are present on disk, so their checksum entries are
	// still expected even when every platform binary is missing.
	if !strings.Contains(out.Checksums, "  install.sh") {
		t.Errorf("expected install.sh checksum entry even with missing binaries, got: %q", out.Checksums)
	}
	if !strings.Contains(out.Checksums, "  install.ps1") {
		t.Errorf("expected install.ps1 checksum entry even with missing binaries, got: %q", out.Checksums)
	}
}

func TestGenerate_HeaderPresent(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out.InstallSh, "Generated by gpipe") {
		t.Error("install.sh missing generated-by header")
	}
	if !strings.Contains(out.InstallPs1, "Generated by gpipe") {
		t.Error("install.ps1 missing generated-by header")
	}
}

func TestGenerate_GpipeVersionStamped(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t) // Version: v1.2.3
	cfg.GpipeVersion = "v1.4.2"

	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for name, script := range map[string]string{"install.sh": out.InstallSh, "install.ps1": out.InstallPs1} {
		if !strings.Contains(script, "# Gpipe-Version: v1.4.2") {
			t.Errorf("%s missing Gpipe-Version stamp", name)
		}
		if !strings.Contains(script, "# Release-Version: v1.2.3") {
			t.Errorf("%s missing Release-Version header", name)
		}
	}
}

func TestGenerate_GpipeVersionDefaultsToUnknown(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t) // GpipeVersion deliberately unset

	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(out.InstallSh, "# Gpipe-Version: unknown") {
		t.Error("install.sh should stamp 'unknown' when GpipeVersion is unset")
	}
}

// The binary is built with an unprefixed version (goreleaser's .Version, which
// is also what the CLI prints), but the header is a tag reference and must be
// v-prefixed to match the Release-Version above it.
func TestGenerate_GpipeVersionStampIsTagPrefixed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given string
		want  string
	}{
		{name: "unprefixed release", given: "1.4.2", want: "v1.4.2"},
		{name: "unprefixed snapshot", given: "1.2.1-dev", want: "v1.2.1-dev"},
		{name: "already prefixed from git describe", given: "v1.4.2", want: "v1.4.2"},
		{name: "plain go build", given: "dev", want: "dev"},
		{name: "action pinned to a major tag", given: "v1", want: "v1"},
		{name: "action pinned to a commit SHA", given: "756fe2d284c7292c4e9b62c8a28f1e5629c59532", want: "756fe2d284c7292c4e9b62c8a28f1e5629c59532"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, _ := minimalCfg(t)
			cfg.GpipeVersion = tc.given

			out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			want := "# Gpipe-Version: " + tc.want + "\n"
			if !strings.Contains(out.InstallSh, want) {
				t.Errorf("install.sh: GpipeVersion %q should stamp %q", tc.given, tc.want)
			}
			if !strings.Contains(out.InstallPs1, want) {
				t.Errorf("install.ps1: GpipeVersion %q should stamp %q", tc.given, tc.want)
			}
		})
	}
}

// The cosign certificate identity is baked into both scripts as one literal.
// Each case asserts a different property of that literal: the full anchored
// form, that regex metacharacters in the repo name are escaped, and that the
// pattern is bound to this exact release tag so a signature made for another
// release cannot be replayed against it.
func TestGenerate_CosignIdentity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		repo    string
		version string
		want    string
	}{
		{
			name:    "anchored to repo and tag",
			repo:    "owner/mycli",
			version: "v1.2.3",
			want:    `^https://github\.com/owner/mycli/\.github/workflows/.+@refs/tags/v1\.2\.3$`,
		},
		{
			name:    "escapes dots in repo name",
			repo:    "owner/my.tool",
			version: "v1.0.0",
			want:    `owner/my\.tool`,
		},
		{
			name:    "bound to the release tag ref",
			repo:    "owner/mycli",
			version: "v1.2.3",
			want:    `@refs/tags/v1\.2\.3$`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, _ := minimalCfg(t)
			cfg.GithubRepo = tc.repo
			cfg.Version = tc.version
			cfg.Sign = true

			out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !strings.Contains(out.InstallSh, tc.want) {
				t.Errorf("install.sh cosign identity missing %q", tc.want)
			}
			if !strings.Contains(out.InstallPs1, tc.want) {
				t.Errorf("install.ps1 cosign identity missing %q", tc.want)
			}
		})
	}
}

func TestGenerate_Ps1FunctionsPresent(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	cfg.Sign = true // Confirm-Signature is rendered only for a signed release
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, fn := range []string{
		"function Get-Platform",
		"function Resolve-Asset",
		"function Invoke-DownloadAsset",
		"function Confirm-Signature",
		"function Confirm-Checksum",
		"function Resolve-InstallDir",
		"function Install-Binary",
		"function Update-Path",
		"function Invoke-Installer",
	} {
		if !strings.Contains(out.InstallPs1, fn) {
			t.Errorf("install.ps1 missing expected function: %s", fn)
		}
	}
}

func TestGenerate_Ps1DotSourceGuardPresent(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(out.InstallPs1, "MyInvocation.InvocationName -ne '.'") {
		t.Error("install.ps1 missing dot-source guard for testability")
	}
}

func TestGenerate_Ps1ScriptScopeConstants(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, constant := range []string{
		"$script:GithubRepo",
		"$script:Version",
		"$script:Binary",
	} {
		if !strings.Contains(out.InstallPs1, constant) {
			t.Errorf("install.ps1 missing script-scoped constant: %s", constant)
		}
	}
}

func TestGenerate_ShFunctionsPresent(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	cfg.Sign = true // verify_signature is rendered only for a signed release
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, fn := range []string{
		"parse_args()",
		"detect_platform()",
		"resolve_asset()",
		"setup_downloader()",
		"download_assets()",
		"verify_signature()",
		"verify_checksum()",
		"_try_install()",
		"install_binary()",
		"manage_path()",
	} {
		if !strings.Contains(out.InstallSh, fn) {
			t.Errorf("install.sh missing expected function: %s", fn)
		}
	}
}

func TestGenerate_ShBashSourceGuardPresent(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(out.InstallSh, `BASH_SOURCE[0]}" == "${0}"`) {
		t.Error("install.sh missing BASH_SOURCE guard for testability")
	}
}

// Signing is a separate step driven by --sign, never something Generate does
// on its own, so generation must not depend on cosign being installed.
func TestGenerate_DoesNotRequireCosign(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	if _, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard); err != nil {
		t.Fatalf("generation should not require cosign, got error: %v", err)
	}
}

// An unsigned release has no bundle to fetch, so its installers carry no
// signature step at all: no bundle download, no cosign call and no flag to
// skip either. Anything left outside an {{if .Signed}} block shows up here.
func TestGenerate_UnsignedOmitsSignatureVerification(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t) // Sign deliberately unset
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for name, script := range map[string]string{"install.sh": out.InstallSh, "install.ps1": out.InstallPs1} {
		for _, marker := range []string{"cosign", "sigstore", "no-verify", "NoVerify", "NO_VERIFY", "--sign"} {
			if strings.Contains(script, marker) {
				t.Errorf("%s should not reference %q when the release is unsigned", name, marker)
			}
		}
	}
}

func TestGenerate_SignedVerifiesSignature(t *testing.T) {
	t.Parallel()
	cfg, _ := minimalCfg(t)
	cfg.Sign = true
	out, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeNormal, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, marker := range []string{"verify_signature()", "checksums.txt.sigstore.json", "--no-verify", "--sign"} {
		if !strings.Contains(out.InstallSh, marker) {
			t.Errorf("install.sh missing %q for a signed release", marker)
		}
	}
	for _, marker := range []string{"function Confirm-Signature", "checksums.txt.sigstore.json", "-NoVerify", "--sign"} {
		if !strings.Contains(out.InstallPs1, marker) {
			t.Errorf("install.ps1 missing %q for a signed release", marker)
		}
	}
}

func TestSignChecksums_CosignMissingReturnsError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	err := installer.SignChecksums(t.Context(), "/some/checksums.txt")
	if !errors.Is(err, installer.ErrCosignNotFound) {
		t.Errorf("expected %v, got: %v", installer.ErrCosignNotFound, err)
	}
}

func TestSignChecksums_BashSyntaxCheckSkippedWhenBashMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	dir := t.TempDir()
	hookPath := filepath.Join(dir, "hook.sh")
	// Valid bash syntax - should not error even without bash available
	os.WriteFile(hookPath, []byte("echo hello\n"), 0o644)

	cfg := &installer.Config{
		GithubRepo: "owner/mycli",
		Version:    "v1.2.3",
		Binary:     "mycli",
		Platforms: map[string]installer.PlatformEntry{
			"linux_amd64": {Path: "/nonexistent", Name: "mycli-linux-x86_64"},
		},
		Hooks: installer.Hooks{PreSh: hookPath},
	}

	// Should not error on missing bash - syntax check is skipped with a warning
	var warnings bytes.Buffer
	_, err := installer.Generate(t.Context(), cfg, testTemplateFS, installer.ModeDryRun, &warnings)
	if err != nil {
		t.Fatalf("missing bash should skip syntax check, not error: %v", err)
	}
	if !strings.Contains(warnings.String(), "bash") || !strings.Contains(warnings.String(), hookPath) {
		t.Errorf("warnings should name bash and the hook, got: %q", warnings.String())
	}
}
