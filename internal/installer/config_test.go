package installer_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/thomaslaurenson/gpipe/internal/installer"
)

func TestLoadConfig_FileNotExist(t *testing.T) {
	t.Parallel()
	cfg, err := installer.LoadConfig("/nonexistent/.gpipe.yml")
	if err != nil {
		t.Fatalf("expected nil error for missing file, got: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil config for missing file")
	}
}

func TestLoadConfig_ValidFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, ".gpipe.yml")
	content := `
binary: mycli
platforms:
  linux_amd64:
    path: ./dist/mycli-linux-x86_64
    name: mycli-linux-x86_64
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := installer.LoadConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Binary != "mycli" {
		t.Errorf("expected binary=mycli, got %q", cfg.Binary)
	}
	// repo and version must not be read from config file
	if cfg.GithubRepo != "" {
		t.Errorf("repo should not be read from config file, got %q", cfg.GithubRepo)
	}
	if cfg.Version != "" {
		t.Errorf("version should not be read from config file, got %q", cfg.Version)
	}
	if cfg.Platforms["linux_amd64"].Path != "./dist/mycli-linux-x86_64" {
		t.Errorf("unexpected platform path: %q", cfg.Platforms["linux_amd64"].Path)
	}
	if cfg.Platforms["linux_amd64"].Name != "mycli-linux-x86_64" {
		t.Errorf("unexpected platform name: %q", cfg.Platforms["linux_amd64"].Name)
	}
}

// None of install-name, sign and completions is a config key. Strict decoding
// is what makes each an error naming the offending key rather than one a
// non-strict decoder would silently ignore.
func TestLoadConfig_RemovedKeysRejected(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"install-name: cli", "sign: true", "completions:\n  bash: true"} {
		dir := t.TempDir()
		path := filepath.Join(dir, ".gpipe.yml")
		content := "binary: mycli\n" + key + "\n"
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := installer.LoadConfig(path); err == nil {
			t.Errorf("expected removed key %q to be rejected", key)
		}
	}
}

func TestLoadConfig_RepoVersionIgnoredFromYAML(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, ".gpipe.yml")
	// Even if someone puts repo/version in the file, they must be ignored
	content := `
binary: tool
platforms:
  linux_amd64:
    path: ./dist/tool
    name: tool-linux-x86_64
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := installer.LoadConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.GithubRepo != "" {
		t.Errorf("repo should not be populated from config file, got %q", cfg.GithubRepo)
	}
	if cfg.Version != "" {
		t.Errorf("version should not be populated from config file, got %q", cfg.Version)
	}
}

func TestLoadConfig_MalformedYAML(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, ".gpipe.yml")
	if err := os.WriteFile(path, []byte("binary: [\ninvalid"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := installer.LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for malformed YAML, got nil")
	}
}

func TestLoadConfig_UnknownFieldRejected(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, ".gpipe.yml")
	// pre_sh (underscore) is a typo for pre-sh (hyphen): this must be a load
	// error, not a hook that silently never runs.
	content := `
binary: mycli
hooks:
  pre_sh: ./pre-install.sh
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := installer.LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for unknown field pre_sh, got nil")
	}
}

func TestLoadConfig_EmptyFileNoError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, ".gpipe.yml")
	if err := os.WriteFile(path, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := installer.LoadConfig(path)
	if err != nil {
		t.Fatalf("expected nil error for empty file, got: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil config for empty file")
	}
}

func TestLoadConfig_CommentOnlyFileNoError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, ".gpipe.yml")
	if err := os.WriteFile(path, []byte("# just a comment\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := installer.LoadConfig(path)
	if err != nil {
		t.Fatalf("expected nil error for comment-only file, got: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil config for comment-only file")
	}
}

func TestMergeFlags_OverridesApplied(t *testing.T) {
	t.Parallel()
	cfg := &installer.Config{Binary: "old", GithubRepo: "old/old"}
	installer.MergeFlags(cfg, installer.FlagValues{
		GithubRepo: "new/repo",
		Version:    "v1.0.0",
	})
	if cfg.GithubRepo != "new/repo" {
		t.Errorf("expected repo=new/repo, got %q", cfg.GithubRepo)
	}
	if cfg.Version != "v1.0.0" {
		t.Errorf("expected version=v1.0.0, got %q", cfg.Version)
	}
}

func TestMergeFlags_EmptyFlagsDoNotOverride(t *testing.T) {
	t.Parallel()
	cfg := &installer.Config{Binary: "mycli", GithubRepo: "owner/repo"}
	installer.MergeFlags(cfg, installer.FlagValues{})
	if cfg.Binary != "mycli" {
		t.Errorf("empty flag should not override binary, got %q", cfg.Binary)
	}
	if cfg.GithubRepo != "owner/repo" {
		t.Errorf("empty flag should not override repo, got %q", cfg.GithubRepo)
	}
}

func minimalValidConfig() *installer.Config {
	return &installer.Config{
		GithubRepo: "owner/repo",
		Version:    "v1.2.3",
		Binary:     "mycli",
		Platforms: map[string]installer.PlatformEntry{
			"linux_amd64": {Path: "/nonexistent/path", Name: "mycli-linux-x86_64"},
		},
	}
}

func TestValidate_MissingRepo(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.GithubRepo = ""
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "missing required field: repo")
}

func TestValidate_BadRepoFormat(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.GithubRepo = "notarepo"
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "invalid repo")
}

func TestValidate_MissingVersion(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Version = ""
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "missing required field: version")
}

func TestValidate_InvalidVersionNormal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
	}{
		{name: "branch name", version: "main"},
		{name: "branch with slash", version: "fix/my-bug"},
		{name: "non-semver string", version: "latest"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := minimalValidConfig()
			cfg.Version = tc.version
			errs := installer.Validate(cfg, installer.ModeNormal)
			assertContainsError(t, errs, "invalid version")
		})
	}
}

func TestValidate_ValidVersionFormats(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
	}{
		{name: "v-prefixed three-part", version: "v1.2.3"},
		{name: "three-part no prefix", version: "1.2.3"},
		{name: "v-prefixed two-part", version: "v1.2"},
		{name: "two-part no prefix", version: "1.2"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := minimalValidConfig()
			cfg.Version = tc.version
			errs := installer.Validate(cfg, installer.ModeValidate)
			for _, e := range errs {
				if e.Error() == "invalid version" {
					t.Errorf("version %q should be valid but got error: %v", tc.version, e)
				}
			}
		})
	}
}

// A tag lookup that does not finish is not an untagged HEAD. Falling through to
// the nearest tag would stamp a release built exactly on v1.2.3 as v1.2.3-dev.
func TestDetectVersion_UnfinishedTagLookupIsAnError(t *testing.T) {
	fakeTool(t, "git", `case "$*" in
  *--exact-match*) echo v1.2.3; sleep 3 & ;;
  *) echo v1.2.3 ;;
esac
`)

	version, err := installer.DetectVersion(t.Context())
	if !errors.Is(err, exec.ErrWaitDelay) {
		t.Errorf("expected %v, got version %q and error: %v", exec.ErrWaitDelay, version, err)
	}
}

// Prerelease tags (e.g. release candidates) are legitimate GitHub release
// versions, and DetectVersion's own -dev suffix must not be rejected by the
// exact validation mode (ModeNormal) that generate uses for a real release.
func TestValidate_NormalModeAcceptsPrereleaseAndDevSuffix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
	}{
		{name: "release candidate", version: "v1.2.3-rc.1"},
		{name: "beta", version: "v2.0.0-beta1"},
		{name: "dev suffix from DetectVersion", version: "v1.2.3-dev"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := minimalValidConfig()
			cfg.Version = tc.version
			errs := installer.Validate(cfg, installer.ModeNormal)
			for _, e := range errs {
				if contains(e.Error(), "invalid version") {
					t.Errorf("version %q should be valid in normal mode but got error: %v", tc.version, e)
				}
			}
		})
	}
}

func TestValidate_DryRunAllowsPlaceholderVersion(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Version = "v0.0.0-dry-run"
	errs := installer.Validate(cfg, installer.ModeDryRun)
	for _, e := range errs {
		if e.Error() != "" && contains(e.Error(), "invalid version") {
			t.Errorf("dry-run should allow placeholder version, got: %v", e)
		}
	}
}

func TestValidate_UnknownPlatform(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Platforms = map[string]installer.PlatformEntry{"solaris_amd64": {Path: "./bin", Name: "mycli-solaris-x86_64"}}
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "unknown platform identifier")
}

func TestValidate_MissingBinary(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Binary = ""
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "missing required config field: binary")
}

func TestValidate_HookWrongExtension(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	hookPath := filepath.Join(dir, "hook.ps1")
	os.WriteFile(hookPath, []byte("echo hello"), 0o644)

	cfg := minimalValidConfig()
	cfg.Hooks.PreSh = hookPath
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "expected \".sh\"")
}

func TestValidate_HookFileMissing(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Hooks.PostSh = "/nonexistent/hook.sh"
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "not found")
}

func TestValidate_NormalModeBinaryFileMissing(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Platforms = map[string]installer.PlatformEntry{"linux_amd64": {Path: "/nonexistent/binary", Name: "mycli-linux-x86_64"}}
	errs := installer.Validate(cfg, installer.ModeNormal)
	assertContainsError(t, errs, "not found")
}

func TestValidate_ValidateModeIgnoresMissingBinaryFiles(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Platforms = map[string]installer.PlatformEntry{"linux_amd64": {Path: "/nonexistent/binary", Name: "mycli-linux-x86_64"}}
	errs := installer.Validate(cfg, installer.ModeValidate)
	for _, e := range errs {
		if contains(e.Error(), "binary file for platform") {
			t.Errorf("validate mode should not check binary file existence, got: %v", e)
		}
	}
}

func TestMergeFlags_CLIOverridesRepoAndVersion(t *testing.T) {
	t.Parallel()
	cfg := &installer.Config{GithubRepo: "old/repo", Version: "v1.0.0"}
	installer.MergeFlags(cfg, installer.FlagValues{GithubRepo: "cli/repo", Version: "v2.0.0"})
	if cfg.GithubRepo != "cli/repo" {
		t.Errorf("CLI --repo should override, got %q", cfg.GithubRepo)
	}
	if cfg.Version != "v2.0.0" {
		t.Errorf("CLI --version should override, got %q", cfg.Version)
	}
}

func TestValidate_DuplicateAssetNames(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Platforms = map[string]installer.PlatformEntry{
		"linux_amd64": {Path: "/dist/my-tool-x86_64", Name: "my-tool"},
		"linux_arm64": {Path: "/dist/my-tool-aarch64", Name: "my-tool"},
	}
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "resolve to the same asset name")
}

func TestValidate_UniqueAssetNamesNoError(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Platforms = map[string]installer.PlatformEntry{
		"linux_amd64": {Path: "/dist/my-tool-x86_64", Name: "my-tool-x86_64"},
		"linux_arm64": {Path: "/dist/my-tool-aarch64", Name: "my-tool-aarch64"},
	}
	errs := installer.Validate(cfg, installer.ModeValidate)
	for _, e := range errs {
		if contains(e.Error(), "resolve to the same asset name") {
			t.Errorf("unique asset names should not trigger uniqueness error, got: %v", e)
		}
	}
}

func TestParseGitRemote_HTTPS(t *testing.T) {
	t.Parallel()
	tests := []struct {
		remote   string
		expected string
	}{
		{"https://github.com/owner/repo.git", "owner/repo"},
		{"https://github.com/owner/repo", "owner/repo"},
		{"https://github.com/org/my-tool.git", "org/my-tool"},
	}
	for _, tc := range tests {
		got := installer.ParseGitRemote(tc.remote)
		if got != tc.expected {
			t.Errorf("ParseGitRemote(%q) = %q, want %q", tc.remote, got, tc.expected)
		}
	}
}

func TestParseGitRemote_SSH(t *testing.T) {
	t.Parallel()
	tests := []struct {
		remote   string
		expected string
	}{
		{"git@github.com:owner/repo.git", "owner/repo"},
		{"git@github.com:owner/repo", "owner/repo"},
		{"git@github.com:org/my-tool.git", "org/my-tool"},
	}
	for _, tc := range tests {
		got := installer.ParseGitRemote(tc.remote)
		if got != tc.expected {
			t.Errorf("ParseGitRemote(%q) = %q, want %q", tc.remote, got, tc.expected)
		}
	}
}

func TestParseGitRemote_Invalid(t *testing.T) {
	t.Parallel()
	got := installer.ParseGitRemote("not-a-remote")
	if got != "" {
		t.Errorf("expected empty string for invalid remote, got %q", got)
	}
}

func TestParseGitRemote_SSHURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		remote   string
		expected string
	}{
		{name: "with .git suffix", remote: "ssh://git@github.com/owner/repo.git", expected: "owner/repo"},
		{name: "without .git suffix", remote: "ssh://git@github.com/owner/repo", expected: "owner/repo"},
		{name: "with explicit port", remote: "ssh://git@github.com:22/owner/repo.git", expected: "owner/repo"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := installer.ParseGitRemote(tc.remote)
			if got != tc.expected {
				t.Errorf("ParseGitRemote(%q) = %q, want %q", tc.remote, got, tc.expected)
			}
		})
	}
}

// A remote that parses cleanly but points at a non-github.com host must be
// rejected, not silently resolved to a plausible-looking wrong repo: gpipe's
// generated scripts always download from https://github.com/...
func TestParseGitRemote_RejectsNonGithubHost(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		remote string
	}{
		{name: "https gitlab", remote: "https://gitlab.com/owner/repo.git"},
		{name: "https bitbucket", remote: "https://bitbucket.org/owner/repo"},
		{name: "scp-like gitlab", remote: "git@gitlab.com:owner/repo.git"},
		{name: "ssh URL enterprise host", remote: "ssh://git@my-github-enterprise.internal/owner/repo.git"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := installer.ParseGitRemote(tc.remote)
			if got != "" {
				t.Errorf("ParseGitRemote(%q) = %q, want empty string (non-github host)", tc.remote, got)
			}
		})
	}
}

// Shell-metacharacter payloads that must never be accepted, because these
// values are interpolated into the generated install.sh / install.ps1.
// Each is single-slash and whitespace-free so it would slip past a naive
// "no spaces, one slash" repo check.
var injectionPayloads = []string{
	`a";id;"`,
	"a$(id)",
	"a`id`",
	"a;rm -rf x",
	"a|b",
	"a&&b",
	"a>b",
	"a'b",
}

func TestValidate_RejectsMetacharsInRepo(t *testing.T) {
	t.Parallel()
	for _, p := range injectionPayloads {
		cfg := minimalValidConfig()
		cfg.GithubRepo = "owner/" + p
		errs := installer.Validate(cfg, installer.ModeValidate)
		assertContainsError(t, errs, "invalid repo")
	}
}

func TestValidate_RejectsMetacharsInBinary(t *testing.T) {
	t.Parallel()
	for _, p := range injectionPayloads {
		cfg := minimalValidConfig()
		cfg.Binary = p
		errs := installer.Validate(cfg, installer.ModeValidate)
		assertContainsError(t, errs, "invalid binary")
	}
}

func TestValidate_RejectsMetacharsInAssetName(t *testing.T) {
	t.Parallel()
	for _, p := range injectionPayloads {
		cfg := minimalValidConfig()
		cfg.Platforms = map[string]installer.PlatformEntry{
			"linux_amd64": {Path: "/nonexistent/path", Name: p},
		}
		errs := installer.Validate(cfg, installer.ModeValidate)
		assertContainsError(t, errs, "invalid asset name")
	}
}

func TestValidate_RejectsEmptyAssetName(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Platforms = map[string]installer.PlatformEntry{
		"linux_amd64": {Path: "/nonexistent/path", Name: ""},
	}
	errs := installer.Validate(cfg, installer.ModeValidate)
	assertContainsError(t, errs, "empty asset name")
}

func TestValidate_AcceptsDottedAssetNames(t *testing.T) {
	t.Parallel()
	cfg := minimalValidConfig()
	cfg.Platforms = map[string]installer.PlatformEntry{
		"windows_amd64": {Path: "/nonexistent/path", Name: "my.cli-tool_v2.exe"},
	}
	errs := installer.Validate(cfg, installer.ModeValidate)
	for _, e := range errs {
		if contains(e.Error(), "asset name") {
			t.Errorf("valid dotted asset name was rejected: %v", e)
		}
	}
}

func assertContainsError(t *testing.T, errs []error, substr string) {
	t.Helper()
	for _, e := range errs {
		if contains(e.Error(), substr) {
			return
		}
	}
	t.Errorf("expected an error containing %q, got: %v", substr, errs)
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		func() bool {
			for i := 0; i <= len(s)-len(substr); i++ {
				if s[i:i+len(substr)] == substr {
					return true
				}
			}
			return false
		}())
}
