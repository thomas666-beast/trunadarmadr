include .env
export

PG = docker exec -i $(POSTGRES_CONTAINER) psql -U $(POSTGRES_USER) -d postgres -v ON_ERROR_STOP=1

.PHONY: db-create db-drop db-list

db-create:
	@for db in $(TRUNA_DB_NAME) $(TRUNA_TEST_DB_NAME) $(TRUNA_TEST_DB_NAME_B); do \
	  echo "SELECT 'CREATE DATABASE $$db' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='$$db')\gexec" | $(PG); \
	done
	@echo "databases ready"

db-drop:
	@for db in $(TRUNA_DB_NAME) $(TRUNA_TEST_DB_NAME) $(TRUNA_TEST_DB_NAME_B); do \
	  echo "DROP DATABASE IF EXISTS $$db;" | $(PG); \
	done

db-list:
	@echo "\l" | $(PG)

migrate:
	go run ./cmd/trunadarmadr migrate

test:
	go test ./... -p 1 -count=1 -v

keys:
	go run ./cmd/trunadarmadr keys

.PHONY: web release
web:
	cd web && npm ci && npm run build
	touch internal/webui/dist/.gitkeep

release: web
	go build -trimpath -ldflags "-s -w" -o bin/trunadarmadr ./cmd/trunadarmadr


include demo.mk
include product.mk
