SHELL := /bin/bash

DATABASE_URL ?= postgres://localhost:5432/iam_dev?sslmode=disable
TEST_DATABASE_URL ?= postgres://localhost:5432/iam_test?sslmode=disable
COMPOSE := docker compose -f deployment/docker/docker-compose.yml

.PHONY: help build seed server dev test test-fresh check layout docs-check audit fmt-check vet fmt smoke db-up db-create db-reset compose-up compose-down deploy-stage api-surface walkthrough acceptance admin-commands-check e2e

help:
	@echo "IAM Platform (API only)"
	@echo ""
	@echo "  make db-up        启动本地 PostgreSQL (brew services)"
	@echo "  make db-create    创建 iam_dev / iam_test 数据库"
	@echo "  make seed         迁移并载入演示数据"
	@echo "  make server       启动 IAM API (:8080)"
	@echo "  make dev          载入演示数据并启动 API"
	@echo "  make test         运行全部测试（需要 iam_test 数据库）"
	@echo "  make test-fresh   重建 iam_test_check 后跑 Go 测试（并行安全）"
	@echo "  make check        提交前全套门禁：gofmt/build/vet/arch/测试/前端构建"
	@echo "  make fmt-check    只检查 gofmt（不自动改写）"
	@echo "  make smoke        对运行中的 API 执行冒烟检查"
	@echo "  make api-surface  由 openapi.yaml 重新生成 docs/reference/api-surface.md"
	@echo "  make admin-commands  由 internal/iamctl/catalog.json 生成 docs 副本"
	@echo "  make admin-commands-check  校验命令目录与规范一致"
	@echo "  make walkthrough  按 runbook 跑一遍端到端演练（需 dev 服务在跑）"
	@echo "  make acceptance   验收套件（需服务在跑；IAM_BASE 可指向 生产）"
	@echo "  make e2e          浏览器端到端测试（Playwright，需 .env.e2e）"
	@echo "  make deploy-stage 生成 生产 部署包"
	@echo "  make compose-up   使用 Docker Compose 启动后端开发栈"

build:
	mkdir -p bin
	go build -o bin/iam-server ./cmd/iam-server
	go build -o bin/iamctl ./cmd/iamctl
	go build -o bin/iam-seed ./cmd/iam-seed
	go build -o bin/iam-sync ./cmd/iam-sync
	go build -o bin/iam-outbox ./cmd/iam-outbox
	go build -o bin/iam-reconcile ./cmd/iam-reconcile
	go build -o bin/iam-maintenance ./cmd/iam-maintenance

seed: build
	DATABASE_URL='$(DATABASE_URL)' ./bin/iam-seed

server: build
	DATABASE_URL='$(DATABASE_URL)' ./bin/iam-server

dev: build
	DATABASE_URL='$(DATABASE_URL)' ./scripts/dev/dev.sh

test:
	TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test ./... -count=1 -p 1

test-fresh:
	dropdb --if-exists iam_test_check
	createdb iam_test_check
	TEST_DATABASE_URL='postgres://localhost:5432/iam_test_check?sslmode=disable' go test ./internal/... -count=1 -p 1

check:
	./scripts/check.sh

# Network-dependent security gates. Run before a release; they are not part of
# `check` because CI-less offline environments cannot reach the advisory feeds.
layout:
	python3 scripts/check-layout.py

docs-check:
	python3 scripts/check-docs.py

audit:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...
	cd web/auth-portal && npm audit --omit=dev --audit-level=high

fmt-check:
	@out="$$(gofmt -l ./cmd ./internal ./database)"; \
	if [ -n "$$out" ]; then echo "unformatted files:"; echo "$$out"; exit 1; fi
	@echo "gofmt clean"

vet:
	go vet ./...

fmt:
	gofmt -w $$(find . -name '*.go')

deploy-stage:
	./deployment/prod/build-and-stage.sh

smoke:
	./scripts/test/smoke.sh

walkthrough:
	python3 scripts/test/runbook-walkthrough.py

acceptance:
	python3 scripts/test/acceptance.py --base $${IAM_BASE:-http://localhost:8080}

admin-commands:
	python3 scripts/docs/render-admin-catalog.py

e2e:
	./scripts/e2e.sh

admin-commands-check:
	python3 scripts/docs/check-admin-commands.py
	python3 scripts/docs/check-catalog-coverage.py
	python3 scripts/docs/render-admin-catalog.py --check

api-surface:
	python3 scripts/docs/render-api-surface.py

api-surface-check:
	python3 scripts/docs/render-api-surface.py --check

db-up:
	brew services start postgresql@16

db-create:
	createdb iam_dev 2>/dev/null || true
	createdb iam_test 2>/dev/null || true

db-reset:
	dropdb --if-exists iam_dev
	createdb iam_dev

compose-up:
	$(COMPOSE) up --build

compose-down:
	$(COMPOSE) down
