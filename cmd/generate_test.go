package cmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thomaslaurenson/gpipe/internal/installer"
)

// writeProject writes .gpipe.yml into dir, and the binaries it lists when
// built is set.
func writeProject(t *testing.T, dir string, built bool) {
	t.Helper()
	writeTestFile(t, dir, ".gpipe.yml", projectConfig)
	if built {
		writeTestFile(t, dir, filepath.Join("dist", "mycli-linux-x86_64"), "linux binary")
		writeTestFile(t, dir, filepath.Join("dist", "mycli-windows-x86_64.exe"), "windows binary")
	}
}

// gitRepo makes dir a git repository with origin set to remote and one commit
// tagged tag. It runs git without the user's config, so a signing or hook
// setting cannot get in the way.
func gitRepo(t *testing.T, dir, remote, tag string) {
	t.Helper()
	env := append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=gpipe", "GIT_AUTHOR_EMAIL=gpipe@example.com",
		"GIT_COMMITTER_NAME=gpipe", "GIT_COMMITTER_EMAIL=gpipe@example.com",
	)
	for _, args := range [][]string{
		{"init", "-q"},
		{"remote", "add", "origin", remote},
		{"commit", "-q", "--allow-empty", "-m", "release"},
		{"tag", tag},
	} {
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = env
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
}

// TestGenerate is the flag test for generate. generate writes its files into
// the working directory, so each row changes into a directory of its own, and
// neither the test nor its rows can run in parallel.
func TestGenerate(t *testing.T) {
	release := []string{"--repo", "owner/repo", "--version", "v1.2.3"}
	tests := []struct {
		name        string
		setup       func(t *testing.T, dir string)
		args        []string
		wantErr     bool
		wantErrIs   error
		wantInstall []string
		wantStderr  string
	}{
		{
			name:        "--repo and --version name the release",
			setup:       func(t *testing.T, dir string) { writeProject(t, dir, true) },
			args:        release,
			wantInstall: []string{`GITHUB_REPO="owner/repo"`, `VERSION="v1.2.3"`},
		},
		{
			name: "the repo and version come from git without them",
			setup: func(t *testing.T, dir string) {
				writeProject(t, dir, true)
				gitRepo(t, dir, "https://github.com/owner/detected.git", "v2.0.0")
			},
			wantInstall: []string{`GITHUB_REPO="owner/detected"`, `VERSION="v2.0.0"`},
			wantStderr:  "[*] Detected repo",
		},
		{
			name: "--config reads another file",
			setup: func(t *testing.T, dir string) {
				writeProject(t, dir, true)
				if err := os.Rename(filepath.Join(dir, ".gpipe.yml"), filepath.Join(dir, "gpipe.yml")); err != nil {
					t.Fatal(err)
				}
			},
			args:        append([]string{"--config", "gpipe.yml"}, release...),
			wantInstall: []string{`GITHUB_REPO="owner/repo"`},
		},
		{
			name:        "--dry-run needs no binaries",
			setup:       func(t *testing.T, dir string) { writeProject(t, dir, false) },
			args:        append([]string{"--dry-run"}, release...),
			wantInstall: []string{`GITHUB_REPO="owner/repo"`},
		},
		{
			name:    "missing binaries fail without --dry-run",
			setup:   func(t *testing.T, dir string) { writeProject(t, dir, false) },
			args:    release,
			wantErr: true,
		},
		{
			// With no cosign on PATH, reaching for it is what shows --sign
			// was read
			name: "--sign signs the checksums with cosign",
			setup: func(t *testing.T, dir string) {
				writeProject(t, dir, true)
				t.Setenv("PATH", t.TempDir())
			},
			args:      append([]string{"--sign"}, release...),
			wantErr:   true,
			wantErrIs: installer.ErrCosignNotFound,
		},
		{
			name:    "no repo given and none in git",
			setup:   func(t *testing.T, dir string) { writeProject(t, dir, true) },
			args:    []string{"--version", "v1.2.3"},
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tc.setup(t, dir)
			t.Chdir(dir)

			stdout, stderr, err := run(t, append([]string{"generate"}, tc.args...)...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("generate returned %v, want an error: %t\nstderr: %s", err, tc.wantErr, stderr)
			}
			if tc.wantErrIs != nil && !errors.Is(err, tc.wantErrIs) {
				t.Errorf("generate returned %v, want %v", err, tc.wantErrIs)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing", stdout)
			}
			if !strings.Contains(stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tc.wantStderr)
			}
			if tc.wantErr {
				return
			}
			for _, name := range []string{"install.sh", "install.ps1", "checksums.txt"} {
				if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
					t.Errorf("generate wrote no %s: %v", name, err)
				}
			}
			install, err := os.ReadFile(filepath.Join(dir, "install.sh"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.wantInstall {
				if !strings.Contains(string(install), want) {
					t.Errorf("install.sh does not contain %s", want)
				}
			}
		})
	}
}
