package cmd

import (
	"path/filepath"
	"strings"
	"testing"
)

// Every row names the config, repo and version, so validate never looks at
// the working directory or the git repository the test runs in.
func TestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		config  string
		repo    string
		version string
		wantErr bool
	}{
		{name: "a valid config", config: projectConfig, repo: "owner/repo", version: "v1.2.3"},
		{name: "--repo is checked", config: projectConfig, repo: "no-owner", version: "v1.2.3", wantErr: true},
		{name: "--version is checked", config: projectConfig, repo: "owner/repo", version: "latest", wantErr: true},
		{name: "--config is the file checked", config: "binary: mycli\n", repo: "owner/repo", version: "v1.2.3", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			config := writeTestFile(t, t.TempDir(), filepath.Join("release", "gpipe.yml"), tc.config)
			stdout, stderr, err := run(t, "validate", "--config", config, "--repo", tc.repo, "--version", tc.version)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validate returned %v, want an error: %t\nstderr: %s", err, tc.wantErr, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want nothing", stdout)
			}
			if !tc.wantErr && !strings.Contains(stderr, "[*] Config is valid") {
				t.Errorf("stderr = %q, want the config reported valid", stderr)
			}
		})
	}
}
