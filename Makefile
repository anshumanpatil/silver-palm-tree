COMPOSE ?= docker compose

.DEFAULT_GOAL := help
.PHONY: help env start up mysql backend frontend dev-backend dev-frontend stop status logs

help:
	@printf '%s\n' \
		'Environment:' \
		'  make env           Copy missing .env files without overwriting existing files' \
		'  Set MYSQL_PASSWORD in root .env and DB_PASSWORD in backend/.env before starting.' \
		'' \
		'Docker services:' \
		'  make start         Build and start the entire stack' \
		'  make mysql         Start MySQL only' \
		'  make backend       Build and start the backend and its MySQL dependency' \
		'  make frontend      Build and start the frontend and its dependencies' \
		'  make stop          Stop the stack without deleting data' \
		'  make status        Show service status' \
		'  make logs          Follow service logs' \
		'' \
		'Local processes:' \
		'  make dev-backend   Run the Go API locally (MySQL must already be running)' \
		'  make dev-frontend  Run the Vite frontend locally (npm ci required first)'

env:
	@umask 077; \
	for file in .env backend/.env; do \
		if [ -e "$$file" ]; then \
			printf 'Keeping existing %s\n' "$$file"; \
		else \
			cp -n "$$file.example" "$$file" || exit 1; \
			printf 'Created %s\n' "$$file"; \
		fi; \
	done
	@printf '%s\n' 'Set MYSQL_PASSWORD in .env and the matching DB_PASSWORD in backend/.env.'

start up: env
	$(COMPOSE) up --build --wait

mysql: env
	$(COMPOSE) up -d --wait mysql

backend: env
	$(COMPOSE) up -d --build --wait jyotish_api_go

frontend: env
	$(COMPOSE) up -d --build --wait frontend

dev-backend: env
	cd backend && go run ./cmd/api

dev-frontend:
	cd frontend && npm start

stop:
	$(COMPOSE) stop

status:
	$(COMPOSE) ps

logs:
	$(COMPOSE) logs --follow
