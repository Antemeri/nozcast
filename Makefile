VERSION ?= dev

.PHONY: help dev run test check screens build hooks hooks-test scan

help: ## List the commands
	@grep -E '^[a-z-]+:.*##' Makefile | sed 's/:.*## /\t/'

dev: run ## Start the server with .env (Ctrl-C to stop)

run: .env ## Run a command with .env: make run ARGS="podcasts"
	@mkdir -p dev-data/downloads
	@set -a; . ./.env; set +a; exec go run ./cmd/nozcast $(ARGS)

.env:
	cp .env.example .env

test: ## Run the tests
	go test ./...

check: ## Formatting, go vet and tests: run it at the end of each step
	@fmt="$$(gofmt -l cmd internal)"; test -z "$$fmt" || { echo "gofmt needed on:"; echo "$$fmt"; exit 1; }
	go vet ./...
	go vet -tags screens ./internal/web
	go test ./...

screens: ## Open every page in Chrome, on a phone and on a computer (SCREENS_DIR=dir keeps the pictures)
	SCREENS_DIR="$(if $(SCREENS_DIR),$(abspath $(SCREENS_DIR)))" go test -tags screens -run TestScreens -count=1 ./internal/web

build: ## Build the binary into bin/nozcast (VERSION=x.y.z for the number)
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/nozcast ./cmd/nozcast

hooks: ## Enable the Git guard of this repository (once per copy)
	git config core.hooksPath .githooks

hooks-test: ## Test the Git guard
	sh .githooks/test.sh

scan: ## Look for secrets and personal data in all the tracked files
	sh .githooks/scan.sh all
