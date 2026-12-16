package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/thomaslaurenson/gpipe/internal/installer"
)

type generateOptions struct {
	repo       string
	version    string
	configPath string
	dryRun     bool
	sign       bool
}

func (a *App) newGenerateCmd() *cobra.Command {
	var opts generateOptions
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate install scripts and checksums",
		Long: `Generate install.sh, install.ps1, and checksums.txt in the current directory.
Reads configuration from .gpipe.yml and computes SHA256 checksums for each platform binary.

--repo and --version are required. If not provided via flags, they are auto-detected
from the git remote origin URL and the nearest git tag respectively.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runGenerate(cmd, opts)
		},
	}
	cmd.Flags().StringVar(&opts.repo, "repo", "", "GitHub repo in owner/repo format (auto-detected from git remote if not set)")
	cmd.Flags().StringVar(&opts.version, "version", "", "Release version tag, e.g. v1.2.3 (auto-detected from git tags if not set)")
	cmd.Flags().StringVar(&opts.configPath, "config", ".gpipe.yml", "Path to config file")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "Generate scripts without requiring all binaries to be present")
	cmd.Flags().BoolVar(&opts.sign, "sign", false, "Sign checksums.txt with cosign after generation; the installers then verify that signature")
	return cmd
}

func (a *App) runGenerate(cmd *cobra.Command, opts generateOptions) error {
	cfg, err := installer.LoadConfig(opts.configPath)
	if err != nil {
		return err
	}

	installer.MergeFlags(cfg, installer.FlagValues{
		GithubRepo: opts.repo,
		Version:    opts.version,
	})

	cfg.GpipeVersion = Version
	cfg.Sign = opts.sign

	if cfg.GithubRepo == "" {
		detected, err := installer.DetectRepo(cmd.Context())
		if err != nil {
			return fmt.Errorf("--repo not provided and auto-detection failed: %w", err)
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "[*] Detected repo: %s\n", detected)
		cfg.GithubRepo = detected
	}

	if cfg.Version == "" {
		detected, err := installer.DetectVersion(cmd.Context())
		if err != nil {
			return fmt.Errorf("--version not provided and auto-detection failed: %w", err)
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "[*] Detected version: %s\n", detected)
		cfg.Version = detected
	}

	mode := installer.ModeNormal
	if opts.dryRun {
		mode = installer.ModeDryRun
	}

	if errs := installer.Validate(cfg, mode); len(errs) > 0 {
		return fmt.Errorf("validation failed:\n%s", joinErrors(errs))
	}

	out, err := installer.Generate(cmd.Context(), cfg, a.templates, mode, cmd.ErrOrStderr())
	if err != nil {
		return err
	}

	if err := os.WriteFile("install.sh", []byte(out.InstallSh), 0o644); err != nil {
		return fmt.Errorf("writing install.sh: %w", err)
	}
	if err := os.WriteFile("install.ps1", []byte(out.InstallPs1), 0o644); err != nil {
		return fmt.Errorf("writing install.ps1: %w", err)
	}
	if err := os.WriteFile("checksums.txt", []byte(out.Checksums), 0o644); err != nil {
		return fmt.Errorf("writing checksums.txt: %w", err)
	}

	if opts.sign {
		if err := installer.SignChecksums(cmd.Context(), "checksums.txt"); err != nil {
			return err
		}
	}

	fmt.Fprintln(cmd.ErrOrStderr(), "[+] Generated install.sh, install.ps1, checksums.txt")
	return nil
}

func joinErrors(errs []error) string {
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = "  - " + e.Error()
	}
	return strings.Join(msgs, "\n")
}
