-include .env
export

.PHONY: up down logs psql run test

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
