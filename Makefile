SHELL := /bin/bash

BINARY    := gpipe
MODULE    := github.com/thomaslaurenson/gpipe
VERSION   := $(shell git describe --tags --always --dirty --match 'v*' 2>/dev/null || echo dev)
LDFLAGS   := -s -w -X $(MODULE)/cmd.Version=$(VERSION)
GOIMPORTS := go run golang.org/x/tools/cmd/goimports@latest -local $(MODULE)

# Both renders are linted: the unsigned one is where a variable or function
# left outside its {{if .Signed}} block shows up as unused or undefined
SH_FIXTURES := test/fixtures/install_rendered.sh test/fixtures/install_unsigned.sh
PS_FIXTURES := test/fixtures/install_rendered.ps1 test/fixtures/install_unsigned.ps1

##@ BUILD

.PHONY: help
help: ## Show this help message
	@awk 'BEGIN {FS = ":.*?## "} /^##@ / {printf "\n%s\n", substr($$0, 5)} \
		/^[a-zA-Z_-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: build
build: ## Build the gpipe binary into dist/
	@go build -ldflags="$(LDFLAGS)" -o dist/$(BINARY) .
	@printf '[*] built dist/%s (version %s)\n' "$(BINARY)" "$(VERSION)"

.PHONY: install
install: ## Install to GOPATH/bin
	@go install -ldflags="$(LDFLAGS)" .

.PHONY: snapshot
snapshot: ## Build snapshot binaries with goreleaser, as release.yml would
	@goreleaser build --snapshot --clean

##@ TEST

# The install scripts are what gpipe produces, so their bats and Pester suites
# are part of its everyday test run rather than a separate layer.
.PHONY: test
test: ## Run all tests (Go + bats + Pester)
	@go test -race -count=1 ./...
	@$(MAKE) --no-print-directory test_bash
	@$(MAKE) --no-print-directory test_ps

.PHONY: test_verbose
test_verbose: ## Run all tests with verbose output
	@go test -race -count=1 -v ./...
	@$(MAKE) --no-print-directory test_bash_verbose
	@$(MAKE) --no-print-directory test_ps_verbose

.PHONY: test_coverage
test_coverage: ## Run tests with a coverage report (internal/ only; cmd/ is wiring)
	@go test -race -count=1 -tags=integration -coverpkg=./internal/... -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out
	@rm coverage.out

.PHONY: generate_test_fixtures
generate_test_fixtures: ## Regenerate test/fixtures from current templates
	@go run ./test/cmd/generate_fixtures

.PHONY: test_bash
test_bash: generate_test_fixtures ## Run bats tests for the install.sh template
	@test/extern/bats/bin/bats test/install_sh.bats

.PHONY: test_bash_verbose
test_bash_verbose: generate_test_fixtures ## Run bats tests with verbose output
	@test/extern/bats/bin/bats --verbose-run test/install_sh.bats

.PHONY: test_ps
test_ps: generate_test_fixtures ## Run Pester tests for install.ps1 (needs pwsh + Pester 5)
	@pwsh -NoProfile -NonInteractive -Command \
	  "Import-Module Pester -MinimumVersion 5.0; \
	   \$$cfg = New-PesterConfiguration; \
	   \$$cfg.Run.Path = 'test/install_ps1.Tests.ps1'; \
	   \$$cfg.Output.Verbosity = 'Detailed'; \
	   \$$cfg.Run.Exit = \$$true; \
	   Invoke-Pester -Configuration \$$cfg"

.PHONY: test_ps_verbose
test_ps_verbose: generate_test_fixtures ## Run Pester tests with diagnostic output
	@pwsh -NoProfile -NonInteractive -Command \
	  "Import-Module Pester -MinimumVersion 5.0; \
	   \$$cfg = New-PesterConfiguration; \
	   \$$cfg.Run.Path = 'test/install_ps1.Tests.ps1'; \
	   \$$cfg.Output.Verbosity = 'Diagnostic'; \
	   \$$cfg.Run.Exit = \$$true; \
	   Invoke-Pester -Configuration \$$cfg"

##@ LINT

.PHONY: format
format: ## Format all Go source and group imports
	@$(GOIMPORTS) -w .

.PHONY: check_format
check_format: ## Fail if any file needs formatting
	@out="$$($(GOIMPORTS) -l .)"; \
	test -z "$$out" || { printf 'Unformatted Go files:\n%s\n' "$$out" >&2; exit 1; }

.PHONY: check_mod
check_mod: ## Fail if go.mod/go.sum are not tidy
	@go mod tidy
	@git diff --exit-code -- go.mod go.sum || \
	  { printf 'go.mod/go.sum not tidy; commit the diff\n' >&2; exit 1; }

.PHONY: vet
vet: ## Run go vet, including the integration-tagged files
	@go vet ./...
	@go vet -tags=integration ./...

.PHONY: check_cross
check_cross: ## Type-check the windows and darwin builds
	@GOOS=windows go vet ./...
	@GOOS=darwin go vet ./...

.PHONY: check_bash
check_bash: generate_test_fixtures ## Run shellcheck on the rendered install.sh fixtures
	@for f in $(SH_FIXTURES); do \
	  printf 'bash -n  %s ... ' "$$f"; \
	  bash -n "$$f" && printf 'ok\n' || { printf 'fail\n'; exit 1; }; \
	  printf 'shellcheck  %s ... ' "$$f"; \
	  shellcheck "$$f" && printf 'ok\n' || { printf 'fail\n'; exit 1; }; \
	done

.PHONY: check_ps
check_ps: generate_test_fixtures ## Run PSScriptAnalyzer on the rendered install.ps1 fixtures
	@for f in $(PS_FIXTURES); do \
	  printf 'PSScriptAnalyzer  %s ... ' "$$f"; \
	  pwsh -NoProfile -NonInteractive -Command \
	    "Import-Module PSScriptAnalyzer; \
	     \$$r = Invoke-ScriptAnalyzer -Path '$$f' \
	       -Severity Warning,Error \
	       -ExcludeRule 'PSAvoidUsingWriteHost','PSUseShouldProcessForStateChangingFunctions'; \
	     if (\$$r) { \$$r | Format-Table -AutoSize; exit 1 }" \
	    && printf 'ok\n' \
	    || { printf 'fail\n'; exit 1; }; \
	done

# The binary embeds templates/, so "validate the embedded content" means
# rendering it and running the real shell linters over the result.
.PHONY: check_embed
check_embed: check_bash check_ps ## Validate the embedded install templates

.PHONY: check_release
check_release: ## Validate the goreleaser configs without building
	@goreleaser check .goreleaser.yml .goreleaser.prerelease.yml

.PHONY: check_all
check_all: check_format check_mod vet check_cross check_embed ## Run all static checks

.PHONY: vuln
vuln: ## Scan for known vulnerabilities reachable from this code
	@go run golang.org/x/vuln/cmd/govulncheck@latest ./...

##@ GET

.PHONY: get_changelog
get_changelog: ## Print release notes for TAG to stdout (TAG=v1.0.0)
	@tag="$(TAG)"; tag="$${tag#v}"; \
	if [[ -z "$$tag" ]]; then \
	  printf 'get_changelog: TAG is empty; pass TAG=v1.0.0\n' >&2; \
	  exit 1; \
	fi; \
	notes="$$(awk -v tag="$$tag" ' \
	  /^## / { if (found) exit; if (index($$0,"## "tag" ")==1 || $$0=="## "tag) found=1; next } \
	  found { lines[n++]=$$0 } \
	  END { \
	    s=0; while (s<n && lines[s]~/^[[:space:]]*$$/) s++; \
	    e=n-1; while (e>=s && lines[e]~/^[[:space:]]*$$/) e--; \
	    for (i=s;i<=e;i++) print lines[i] \
	  }' CHANGELOG.md)"; \
	if [[ -z "$$notes" ]]; then \
	  printf 'get_changelog: no CHANGELOG entry for %s\n' "$$tag" >&2; \
	  exit 1; \
	fi; \
	printf '%s\n' "$$notes"

.PHONY: get_version
get_version: ## Print the version that would be baked into the binary
	@echo "$(VERSION)"

##@ CI

.PHONY: ci
ci: check_all test ## Run everything CI runs

.PHONY: clean
clean: ## Remove the binary and generated release artefacts
	@rm -rf dist install.sh install.ps1 checksums.txt checksums.txt.sigstore.json coverage.out
	@printf '[*] cleaned\n'
