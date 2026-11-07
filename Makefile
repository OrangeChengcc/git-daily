.PHONY: dev dev-frontend dev-backend dev-web dev-api build build-frontend build-backend build-web build-api check deps-up deps-down deps-status docker-deps-up docker-deps-down db-init db-migrate db-seed sync sync-trending sync-top100 generate-daily generate-descriptions render-readmes sync-readmes initialize-readmes import-projects generate generate-api project-tasks

dev: dev-frontend

dev-frontend:
	npm run dev

dev-backend:
	cd backend && go run ./cmd/api

dev-web: dev-frontend

dev-api: dev-backend

build: build-frontend build-backend

build-frontend:
	npm run build

build-backend:
	cd backend && go build -o bin/api ./cmd/api

build-web: build-frontend

build-api: build-backend

check:
	npm run typecheck
	npm test
	cd backend && go test ./...
	cd backend && go vet ./...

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

generate-descriptions:
	cd backend && go run ./cmd/api --generate-descriptions-once

render-readmes:
	cd backend && go run ./cmd/api --render-readmes-once

sync-readmes:
	cd backend && go run ./cmd/api --sync-readmes-once

initialize-readmes:
	cd backend && go run ./cmd/api --initialize-readmes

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
