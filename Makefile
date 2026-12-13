# Shortcuts for the commands in README.md. Run `make` to list them.
#
# dev-*  : local stack (compose.yaml + compose.dev.yaml, no caddy / backup)
# others : production stack on the home server (compose.yaml + .env)

SHELL := /bin/bash
.DEFAULT_GOAL := help

COMPOSE     := docker compose
DEV_COMPOSE := docker compose -f compose.yaml -f compose.dev.yaml

# PUBLIC_HOSTNAME for `make health`. .env is optional.
-include .env

# Port of the throwaway PostgreSQL used by `make test-api`.
TEST_PG_PORT ?= 55432

.PHONY: help secrets \
	dev-up dev-down dev-clean dev-ps dev-logs dev-health dev-admin \
	up down ps logs health admin backup restore \
	test test-api lint-api test-extension

help: ## Show this list
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

# ---------------------------------------------------------------- setup

secrets: ## Create secrets/db_password and secrets/jwt_signing_key.pem (existing files are kept)
	@install -d -m 700 secrets
	@if [ -e secrets/db_password ]; then \
		echo "secrets/db_password exists, kept"; \
	else \
		openssl rand -base64 32 | tr -d '\n' > secrets/db_password && echo "created secrets/db_password"; \
	fi
	@if [ -e secrets/jwt_signing_key.pem ]; then \
		echo "secrets/jwt_signing_key.pem exists, kept"; \
	else \
		openssl genpkey -algorithm ed25519 -out secrets/jwt_signing_key.pem && echo "created secrets/jwt_signing_key.pem"; \
	fi
	@# Containers run as non-root; the directory mode (700) protects the files on the host.
	@chmod 644 secrets/db_password secrets/jwt_signing_key.pem

# ---------------------------------------------------------------- local

dev-up: secrets ## Build and start postgres / api / fetcher locally (api on 127.0.0.1:8080)
	$(DEV_COMPOSE) up -d --build

dev-down: ## Stop the local stack (data is kept)
	$(DEV_COMPOSE) down

dev-clean: ## Stop the local stack and DELETE its database volume
	$(DEV_COMPOSE) down -v

dev-ps: ## Show local containers
	$(DEV_COMPOSE) ps

dev-logs: ## Follow local logs (SERVICE=api to narrow)
	$(DEV_COMPOSE) logs -f $(SERVICE)

dev-health: ## Call the local healthz endpoint
	curl -i http://127.0.0.1:8080/api/v1/healthz

dev-admin: ## Create an administrator locally: make dev-admin EMAIL=you@example.com
	@test -n "$(EMAIL)" || { echo "usage: make dev-admin EMAIL=you@example.com" >&2; exit 2; }
	$(DEV_COMPOSE) exec api trackingfob-server admin create --email "$(EMAIL)"

# ---------------------------------------------------------------- production

up: secrets ## Build and start the production stack (needs .env)
	@test -f .env || { echo ".env is missing; see README.md (本番起動)" >&2; exit 2; }
	$(COMPOSE) up -d --build

down: ## Stop the production stack (data is kept)
	$(COMPOSE) down

ps: ## Show production containers
	$(COMPOSE) ps

logs: ## Follow production logs (SERVICE=caddy to narrow)
	$(COMPOSE) logs -f $(SERVICE)

health: ## Call healthz through caddy at https://$PUBLIC_HOSTNAME
	@test -n "$(PUBLIC_HOSTNAME)" || { echo "PUBLIC_HOSTNAME is not set in .env" >&2; exit 2; }
	curl -I https://$(PUBLIC_HOSTNAME)/api/v1/healthz

admin: ## Create an administrator: make admin EMAIL=you@example.com
	@test -n "$(EMAIL)" || { echo "usage: make admin EMAIL=you@example.com" >&2; exit 2; }
	$(COMPOSE) exec api trackingfob-server admin create --email "$(EMAIL)"

backup: ## Take one backup now into BACKUP_DIR
	$(COMPOSE) run --rm --entrypoint sh backup /backup.sh --once

restore: ## OVERWRITE the database from a dump: make restore FILE=backups/trackingfob-<date>.dump
	@test -f "$(FILE)" || { echo "usage: make restore FILE=<path to .dump>" >&2; exit 2; }
	@read -r -p "Replace the trackingfob database with $(FILE)? [y/N] " a && [ "$$a" = y ] || { echo aborted; exit 1; }
	$(COMPOSE) exec -T postgres pg_restore -U trackingfob -d trackingfob --clean --if-exists < "$(FILE)"

# ---------------------------------------------------------------- tests

test: test-api test-extension ## Run api and extension tests

test-api: ## go test -race with a throwaway postgres:19 (TEST_PG_PORT, default 55432)
	@set -e; \
	docker run -d --rm --name trackingfob-test-pg -e POSTGRES_PASSWORD=test \
		-p 127.0.0.1:$(TEST_PG_PORT):5432 postgres:19 >/dev/null; \
	trap 'docker stop trackingfob-test-pg >/dev/null' EXIT; \
	until docker exec trackingfob-test-pg pg_isready -U postgres -h 127.0.0.1 >/dev/null 2>&1; do sleep 1; done; \
	cd api && TEST_DATABASE_URL='postgres://postgres:test@127.0.0.1:$(TEST_PG_PORT)/postgres?sslmode=disable' \
		go test -race ./...

lint-api: ## gofmt, go vet and golangci-lint for api
	cd api && test -z "$$(gofmt -l . | tee /dev/stderr)"
	cd api && go vet ./...
	cd api && golangci-lint run ./...

test-extension: ## npm ci, typecheck, lint and test for extension
	cd extension && npm ci && npm run typecheck && npm run lint && npm test
