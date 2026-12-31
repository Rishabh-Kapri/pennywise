.DEFAULT_GOAL := help
MODULES := shared go-pennywise-api ingest cipher
GO_PACKAGES := $(MODULES:%=./%/...)
WEB_TEST ?= test
.PHONY: check-race check-integration test-web help setup dev stop check check-go check-web lint-web typecheck-web build-web smoke status logs
help:
	@echo "setup | dev | stop | check | smoke | status | logs (see docs/development.md)"
setup:
	@command -v go >/dev/null && command -v node >/dev/null && command -v docker >/dev/null
	npm --prefix react-frontend ci
	cd react-frontend && npx playwright install chromium
	@for module in $(MODULES); do (cd backend/$$module && go mod download) || exit $$?; done
dev:
	./scripts/dev.sh up
stop:
	./scripts/dev.sh down
status:
	./scripts/dev.sh ps
logs:
	./scripts/dev.sh logs --tail=100
check: check-go check-web
check-go:
	cd backend && go vet $(GO_PACKAGES)
	cd backend && go test -timeout 120s $(GO_TEST_FLAGS) $(GO_PACKAGES)
check-race:
	cd backend && go test -race -timeout 180s $(GO_PACKAGES)
# Migrations create cluster-wide roles, so only one package can initialize at once.
check-integration:
	@test -n "$$PENNYWISE_TEST_DATABASE_URL" && test -n "$$PENNYWISE_TEST_REDIS_URL" || { echo "Set both disposable database and Redis test URLs"; exit 1; }
	cd backend && go test -p 1 -count=1 -timeout 120s ./shared/adapters/postgres ./shared/adapters/redis ./cipher/internal/memory ./go-pennywise-api/cmd/migrations
check-web: test-web lint-web typecheck-web build-web
test-web:
	npm --prefix react-frontend run $(WEB_TEST)
lint-web:
	npm --prefix react-frontend run lint
typecheck-web:
	cd react-frontend && npx tsc -b
build-web:
	cd react-frontend && npx vite build
smoke:
	./scripts/smoke.sh
