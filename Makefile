# All tools run in containers with fixed versions. The machine needs only Docker and make.
SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := help

export GO_IMAGE := golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93
export POSTGRES_IMAGE := postgres:18.7@sha256:6ffe8a1f493d046f17c6ba72238347d9b9c63bf90d1dd385ecee394942eaf8bc
SHELLCHECK_IMAGE := koalaman/shellcheck:v0.12.0@sha256:58f379f5dc85dd049c9795f66706745f7cf9c8638f5149f4a5b87c0d42de4149

.PHONY: help check check-all check-go check-shell mutation-check

help:
	@echo "Targets: check, mutation-check"

# All checks run at the same time. The output of each one stays together.
check:
	@$(MAKE) --no-print-directory --jobs=2 --keep-going --output-sync=target check-all
	@echo "All checks passed."

check-all: check-go check-shell

check-go:
	@tools/run.sh tools/check.sh

check-shell:
	@echo "== ShellCheck"
	@docker run --rm -v $(CURDIR):/mnt:ro $(SHELLCHECK_IMAGE) --enable=all tools/*.sh

# Changes one condition of the code at a time: the tests must see it.
mutation-check:
	@tools/run.sh tools/check-mutations.sh
