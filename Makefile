# All tools run in containers with fixed versions. The machine needs only Docker and make.
SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := help

export GO_IMAGE := golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93
export POSTGRES_IMAGE := postgres:18.7@sha256:6ffe8a1f493d046f17c6ba72238347d9b9c63bf90d1dd385ecee394942eaf8bc
SHELLCHECK_IMAGE := koalaman/shellcheck:v0.12.0@sha256:58f379f5dc85dd049c9795f66706745f7cf9c8638f5149f4a5b87c0d42de4149
YQ_IMAGE := mikefarah/yq:4.55.1@sha256:fa87b3ad7c976c0bed64906caf15d7038da29b47d70259a613aa7694de6dc71b
SQLFLUFF_IMAGE := sqlfluff/sqlfluff:4.6.1@sha256:dba138a63e21e1aaf8e9bf6e33d5e35d500c19272e81f5959c16bbf824e5a8dd

.PHONY: help check check-all check-go check-shell check-sql mutation-check

help:
	@echo "Targets: check, mutation-check"

# All checks run at the same time. The output of each one stays together.
check:
	@$(MAKE) --no-print-directory --jobs=3 --keep-going --output-sync=target check-all
	@echo "All checks passed."

check-all: check-go check-shell check-sql

check-go:
	@tools/run.sh tools/check.sh

# yq copies each script of a workflow into its own file. GitHub runs it with "bash -e", and with "bash -eo pipefail" if the step names
# this shell. ShellCheck reads these options from "set". Without a script, it fails because no file has the name "*.sh".
check-shell:
	@echo "== ShellCheck"
	@rm -rf .cache/workflows
	@docker run --rm -u $(shell id -u):$(shell id -g) -v $(CURDIR):/src -w /src $(YQ_IMAGE) --no-doc --split-exp '".cache/workflows/" + $$index + ".sh"' \
		'.jobs[].steps[] | select(.run) | .shell as $$shell | "#!/bin/" + ($$shell // "bash") + "\nset " + ({"bash": "-eo pipefail"} | .[$$shell // ""] // "-e") + "\n" + .run' .github/workflows/*
	@docker run --rm -v $(CURDIR):/mnt:ro $(SHELLCHECK_IMAGE) --enable=all tools/*.sh .cache/workflows/*.sh

# The rules are in .sqlfluff. It reads the syntax of PostgreSQL 18, but no text between $$, see there.
# "== " starts a step in the log, so the name of a file must not have it.
check-sql:
	@echo "== SQLFluff"
	@find . -name .cache -prune -o -name '*.sql' -print0 | xargs -0 docker run --rm -v $(CURDIR):/sql:ro $(SQLFLUFF_IMAGE) lint --disable-progress-bar --nocolor | sed 's/^== //'

# Changes one condition of the code at a time: the tests must see it.
mutation-check:
	@tools/run.sh tools/check-mutations.sh
