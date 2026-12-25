-include .env
export

POSTGRES_SSLMODE ?= disable

.PHONY: up down logs psql run test test-short migrate-up migrate-down migrate-status migrate-create

GOOSE_DRIVER = postgres
GOOSE_MIGRATION_DIR = ./migrations
GOOSE_DBSTRING = postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@$(POSTGRES_HOST):$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=$(POSTGRES_SSLMODE)

up:
	docker compose up -d

down:
	docker compose down

logs:
	docker compose logs -f

psql:
	docker compose exec -it postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)

run:
	go build -o ./bin/shop ./cmd/shop
	./bin/shop

test:
	go test ./... -v -count=1

test-short:
	go test ./... -v -count=1 -short

migrate-up:
	goose up

migrate-down:
	goose down

migrate-status:
	goose status

migrate-create:
	@read -p "Migration name (ex: add_products): " name; \
	goose create $$name sql
