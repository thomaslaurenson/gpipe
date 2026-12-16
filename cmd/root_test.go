package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// projectConfig is a .gpipe.yml for a project built for two platforms.
const projectConfig = `binary: mycli

platforms:
  linux_amd64:
    path: ./dist/mycli-linux-x86_64
    name: mycli-linux-x86_64
  windows_amd64:
    path: ./dist/mycli-windows-x86_64.exe
    name: mycli-windows-x86_64.exe
`

// templateDir is the repository's templates directory. It is resolved once,
// before any test changes the working directory, because os.DirFS resolves a
// relative path afresh on every open.
var templateDir = func() string {
	dir, err := filepath.Abs(filepath.Join("..", "templates"))
	if err != nil {
		panic("resolve the templates directory: " + err.Error())
	}
	return dir
}()

// run executes gpipe with the repository's templates, and returns what it
// wrote to each stream.
func run(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := NewRootCmd(os.DirFS(templateDir), &out, &errOut)
	root.SetArgs(args)
	err = root.ExecuteContext(t.Context())
	return out.String(), errOut.String(), err
}

// writeTestFile writes content to name beneath dir, and returns its path.
func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRoot(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		args       []string
		wantStdout string
		wantStderr string
		wantCode   int
	}{
		{name: "bare gpipe prints usage and fails", wantStderr: "Usage:", wantCode: 1},
		{name: "version prints the version", args: []string{"version"}, wantStdout: "gpipe "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			stdout, stderr, err := run(t, tc.args...)
			var ec *ExitCodeError
			switch {
			case tc.wantCode == 0 && err != nil:
				t.Fatalf("gpipe returned %v", err)
			case tc.wantCode != 0 && (!errors.As(err, &ec) || ec.Code != tc.wantCode):
				t.Fatalf("gpipe returned %v, want exit code %d", err, tc.wantCode)
			}
			if !strings.HasPrefix(stdout, tc.wantStdout) || (tc.wantStdout == "" && stdout != "") {
				t.Errorf("stdout = %q, want it to start with %q", stdout, tc.wantStdout)
			}
			if !strings.Contains(stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, tc.wantStderr)
			}
		})
	}
}
