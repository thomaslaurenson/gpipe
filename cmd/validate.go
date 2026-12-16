package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/thomaslaurenson/gpipe/internal/installer"
)

type validateOptions struct {
	configPath string
	repo       string
	version    string
}

func newValidateCmd() *cobra.Command {
	var opts validateOptions
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate config and hooks without generating files",
		Long: `Validate .gpipe.yml structure, platform identifiers, hook file names and
existence, and version format. No files are generated.

--repo and --version are optional for validate. If not provided, auto-detection
from git is attempted. Validation proceeds even if detection fails for these fields.

Suitable as a pre-commit hook or CI lint step.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runValidate(cmd, opts)
		},
	}
	cmd.Flags().StringVar(&opts.configPath, "config", ".gpipe.yml", "path to the config file")
	cmd.Flags().StringVar(&opts.repo, "repo", "", "repository on GitHub as owner/repo, detected from the origin remote when not given")
	cmd.Flags().StringVar(&opts.version, "version", "", "version to check the format of, detected from the nearest git tag when not given")
	return cmd
}

func runValidate(cmd *cobra.Command, opts validateOptions) error {
	cfg, err := installer.LoadConfig(opts.configPath)
	if err != nil {
		return err
	}

	installer.MergeFlags(cfg, installer.FlagValues{
		GithubRepo: opts.repo,
		Version:    opts.version,
	})

	// Attempt auto-detection for repo and version if not supplied.
	// Validation mode: detection failures are warnings, not hard errors,
	// since validate is primarily for checking config file structure.
	if cfg.GithubRepo == "" {
		if detected, err := installer.DetectRepo(cmd.Context()); err == nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "[*] Detected repo: %s\n", detected)
			cfg.GithubRepo = detected
		}
	}
	if cfg.Version == "" {
		if detected, err := installer.DetectVersion(cmd.Context()); err == nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "[*] Detected version: %s\n", detected)
			cfg.Version = detected
		}
	}

	if errs := installer.Validate(cfg, installer.ModeValidate); len(errs) > 0 {
		return fmt.Errorf("validation failed:\n%s", joinErrors(errs))
	}

	fmt.Fprintln(cmd.ErrOrStderr(), "[*] Config is valid")
	return nil
}
