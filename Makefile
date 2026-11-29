# Node local (instalado em ~/.local/node) entra no PATH se existir.
export PATH := $(HOME)/.local/node/bin:$(PATH)
VERSAO := $(shell git describe --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.versao=$(VERSAO)
DEV_CONFIG := dev/config.env

.PHONY: web build build-arm64 test test-web dev-api dev-web init-dev deploy

web:
	cd web && npm ci --no-fund --no-audit && npm run build

build: web
	go build -trimpath -ldflags="$(LDFLAGS)" -o dist/financas-server ./cmd/financas-server

# Binário estático para o Galaxy S10+ / Termux (ADR-004)
build-arm64: web
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/financas-server-arm64 ./cmd/financas-server

test:
	go test ./...

test-web:
	cd web && npm test

# Desenvolvimento: banco em ./dev, API em :8080 e Vite em :5173 (com proxy para /api)
dev/config.env:
	mkdir -p dev && printf 'FIN_ENDERECO=127.0.0.1:8080\nFIN_DB=./dev/financas.db\nFIN_BACKUP_DIR=./dev/backups\nFIN_MODO=desenvolvimento\n' > $@

init-dev: dev/config.env
	go run ./cmd/financas-server init --config $(DEV_CONFIG)

dev-api: dev/config.env
	go run ./cmd/financas-server serve --config $(DEV_CONFIG)

dev-web:
	cd web && npm run dev

# Deploy no aparelho: defina APARELHO=usuario@ip (porta SSH do Termux: 8022)
deploy: build-arm64
	@test -n "$(APARELHO)" || (echo "defina APARELHO=usuario@ip" && exit 1)
	scp -P 8022 dist/financas-server-arm64 $(APARELHO):financas/financas-server.novo
	ssh -p 8022 $(APARELHO) 'cd financas && mv financas-server.novo financas-server && chmod +x financas-server && sv restart financas'
