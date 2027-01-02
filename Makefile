.PHONY: help build test vet speed snapshot docs docs-serve

help: ## Show this help
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: ## Build goedit in this folder
	go build

test: ## Run the tests
	go test -race ./...

vet: ## Look for mistakes the compiler doesn't catch
	go vet ./...

speed: ## Compare goedit's speed with that of Vim, Neovim, and Helix; needs all three
	GOEDIT_SPEED=vim,nvim,hx go test -count 1 -run 'TestSpeed$$' -v ./test/terminal

snapshot: ## Build what a release would hold into dist/, without publishing; needs GoReleaser
	goreleaser release --snapshot --clean

MKDOCS := .docs-venv/bin/mkdocs

# MkDocs gets its own environment, since Homebrew's Python refuses pip install. Needs Python 3.11.
$(MKDOCS): docs-requirements.txt
	python3 -m venv --clear .docs-venv
	.docs-venv/bin/pip install -q --disable-pip-version-check -r docs-requirements.txt
	@touch $@

docs: $(MKDOCS) ## Build the docs site, failing on a broken link
	$(MKDOCS) build --strict

docs-serve: $(MKDOCS) ## Serve the docs site locally
	$(MKDOCS) serve
