COMPOSE := docker compose
TI_DB_URL ?= postgres://xdr:xdr@localhost:5432/ti?sslmode=disable

.PHONY: up down reset logs migrate-ti migrate-incident build test lint run-ti run-incident

## Infrastructure
up:            ## Start Postgres, Redis and apply migrations
	$(COMPOSE) up -d

down:          ## Stop containers (data is kept)
	$(COMPOSE) down

reset:         ## Stop containers and wipe volumes (re-runs init.sql)
	$(COMPOSE) down -v

logs:
	$(COMPOSE) logs -f

migrate-ti:    ## Re-run TI migrations
	$(COMPOSE) run --rm migrate-ti

migrate-incident:
	$(COMPOSE) run --rm migrate-incident

## Go
build:
	go build -o bin/ti-service ./cmd/ti-service
	go build -o bin/incident-service ./cmd/incident-service

run-ti:
	@if [ -z "$${URLHAUS_AUTH_KEY:-}" ] && [ -f .env ]; then \
		URLHAUS_AUTH_KEY=$$(. ./.env && printf '%s' "$${URLHAUS_AUTH_KEY:-}") || exit $$?; \
		export URLHAUS_AUTH_KEY; \
	fi; \
	exec go run ./cmd/ti-service

run-incident:
	go run ./cmd/incident-service

test:
	go test -race -count=1 ./...

lint:
	golangci-lint run ./...
