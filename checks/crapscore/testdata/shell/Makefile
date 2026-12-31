# Recipes. Each recipe is one script, with all its lines. Its line is the one of its first line, and not the one of its target.
# "$$" is a "$" of the shell. Each value of make, e.g. $(NAMES), is a word without a decision. "@" and "-" before a command are not part of it.
SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c
IMAGE := example/tools
NAMES := one two

.PHONY: all help start tools list clean

# No recipe, so there is no script.
all: help start

# <script 1>, complexity 1.
help:
	@echo "Targets: start, tools, list, clean"

# <script 2>, complexity 5: if, for, :-, ||.
start: | folder
	@if [[ -f settings ]]; then \
		echo "with settings"; \
	else echo "without settings"; fi
	@for name in $(NAMES); do \
		echo "$$name: $${STATE:-unknown}"; \
	done
	# This line is a comment of the shell.
	@ls $(CURDIR) || echo "empty"

# <script 3>, complexity 1.
folder:
	@mkdir -p $@

# <script 4>, complexity 1. <script 5>, complexity 3: &&, ||. Both have the same line.
tools:
	@docker run --rm -u $(shell id -u) $(IMAGE) sh -c 'mkdir -p /out && cp /tool /out/ || exit 1'

# <script 6>, complexity 1. <script 7>, complexity 2: the pattern.
list:
	@echo "files"
	@ls | \
		awk '$$1 != "" { print $$1 }'

# <script 8>, complexity 1.
clean:
	-@rm -r out

# <script 9>, complexity 2: &&. A rule for several targets has one recipe.
check-one check-two: check-%:
	@cd $* && ls
