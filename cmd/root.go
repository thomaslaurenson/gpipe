// Package cmd implements the gpipe command line interface.
package cmd

import (
	"fmt"
	"io"
	"io/fs"

	"github.com/spf13/cobra"
)

// ExitCodeError is returned by a command that has already produced its output
// and needs to set the process exit code itself.
type ExitCodeError struct{ Code int }

func (e *ExitCodeError) Error() string { return "" }

// App holds the dependencies shared by every subcommand.
type App struct {
	templates fs.FS
}

// NewRootCmd builds gpipe's command tree, rendering install scripts from the
// templates in fsys and writing output to out and errw.
func NewRootCmd(fsys fs.FS, out, errw io.Writer) *cobra.Command {
	a := &App{templates: fsys}

	// SilenceErrors and SilenceUsage both matter here: without them cobra prints
	// the error and a full usage dump, and main.go then prints the same error
	// again. Reporting is the entry point's job alone.
	root := &cobra.Command{
		Use:   "gpipe",
		Short: "Install script generator for GitHub releases",
		Long: `gpipe generates install.sh, install.ps1, and checksums.txt from base templates,
injecting project-specific configuration and SHA256 checksums at generation time.`,
		SilenceErrors: true,
		SilenceUsage:  true,
		Version:       Version,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprint(cmd.ErrOrStderr(), cmd.UsageString())
			return &ExitCodeError{Code: 1}
		},
	}
	root.SetOut(out)
	root.SetErr(errw)

	root.AddCommand(
		a.newGenerateCmd(),
		newValidateCmd(),
		newVersionCmd(),
	)
	return root
}
