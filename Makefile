.PHONY: dev dev-frontend dev-backend build build-frontend build-backend check backend-check deps-up deps-down deps-status docker-deps-up docker-deps-down db-init db-migrate db-seed sync sync-trending sync-top100 generate-daily import-projects generate generate-api project-tasks

dev: dev-frontend

dev-frontend:
	npm run dev

dev-backend:
	cd backend && go run ./cmd/api

build: build-frontend build-backend

build-frontend:
	npm run build

build-backend:
	cd backend && go build -o bin/api ./cmd/api

check:
	npm run typecheck
	npm test
	$(MAKE) backend-check

backend-check:
	cd backend && go test ./... && go vet ./...

deps-up:
	bash deploy/local-services.sh up

deps-down:
	bash deploy/local-services.sh down

deps-status:
	bash deploy/local-services.sh status

docker-deps-up:
	docker compose -f deploy/compose.yaml up -d

docker-deps-down:
	docker compose -f deploy/compose.yaml down

db-init:
	cd backend && go run ./cmd/db init

db-migrate:
	cd backend && go run ./cmd/db migrate

db-seed:
	cd backend && go run ./cmd/db seed

sync:
	cd backend && go run ./cmd/api --sync-once

sync-trending:
	cd backend && go run ./cmd/api --sync-trending-once

sync-top100:
	cd backend && go run ./cmd/api --sync-top100-once

generate-daily:
	cd backend && go run ./cmd/api --generate-daily-once

import-projects:
	cd backend && go run ./cmd/import-projects -limit 1000

generate: generate-api

generate-api:
	npm run generate:api

.PHONY: index-search
index-search:
	cd backend && go run ./cmd/index-search

.PHONY: project-tasks
project-tasks:
	cd backend && go run ./cmd/project-tasks $(ARGS)
