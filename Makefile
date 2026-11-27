# StockForge 开发与构建入口
# 约定：所有命令均在仓库根目录执行；服务端命令先 cd server。
# 依赖 POSIX sh（Linux/macOS 默认；Windows 请在 Git Bash 中运行 make）。
.DEFAULT_GOAL := help

SERVER_DIR   := server
DESKTOP_DIR  := desktop
MOBILE_DIR   := mobile
COMPOSE_ENV  ?= deploy/env/.env
COMPOSE_DEV  := docker compose --env-file $(COMPOSE_ENV) -f deploy/docker-compose.dev.yml
COMPOSE_PROD := docker compose --env-file $(COMPOSE_ENV) -f deploy/docker-compose.yml

# 服务端 OpenAPI 生成命令（--dump-openapi 写入 server/api/openapi.json）；
# 服务端参数变化时用 make openapi OPENAPI_CMD='...' 覆盖。
OPENAPI_CMD ?= go run ./cmd/stockforge-server --dump-openapi

ifeq ($(OS),Windows_NT)
SERVER_BIN := stockforge-server.exe
else
SERVER_BIN := stockforge-server
endif

.PHONY: help dev server-run server-build server-test server-lint openapi \
        contracts contracts-check desktop-install desktop-dev desktop-build \
        mobile-get mobile-analyze mobile-test package-check

help: ## 显示帮助
	@awk 'BEGIN {FS = ":.*##"; printf "\nStockForge targets:\n\n"} /^[a-zA-Z0-9_.-]+:.*##/ {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@printf "\nExamples: make dev / make server-run / make contracts-check\n\n"

dev: ## 启动开发用 MySQL + Chromium（缺 Docker 时仅提示）
	@if ! command -v docker >/dev/null 2>&1; then echo "[dev] Docker not found; skipping MySQL/Chromium."; echo "  - Install Docker Desktop or Docker Engine + Compose v2, or"; echo "  - Use a local MySQL 8 (127.0.0.1:3306) and Chrome/Edge for PDF."; echo "  - Then run: make server-run"; exit 0; fi; if [ ! -f "$(COMPOSE_ENV)" ]; then echo "[dev] Missing $(COMPOSE_ENV)"; echo "  Run: cp deploy/env/.env.example $(COMPOSE_ENV)"; exit 1; fi; $(COMPOSE_DEV) up -d; $(COMPOSE_DEV) ps

server-run: ## 启动 Go 服务端（自动迁移）
	cd $(SERVER_DIR) && go run ./cmd/stockforge-server --config ../deploy/env/config.dev.yaml

server-build: ## 静态编译服务端到 dist/
	@mkdir -p dist
	cd $(SERVER_DIR) && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o ../dist/$(SERVER_BIN) ./cmd/stockforge-server

server-test: ## 运行服务端单元测试（集成测试需 MySQL，见 CI）
	cd $(SERVER_DIR) && go test ./...

server-lint: ## gofumpt/gofmt + go vet + golangci-lint（存在时）
	@cd $(SERVER_DIR) && if command -v gofumpt >/dev/null 2>&1; then files=$$(gofumpt -l .); else files=$$(gofmt -l .); fi; if [ -n "$$files" ]; then echo "[lint] gofmt needed:"; echo "$$files"; exit 1; fi
	cd $(SERVER_DIR) && go vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then cd $(SERVER_DIR) && golangci-lint run; else echo "[lint] golangci-lint not installed; skipped (CI runs it)."; fi

openapi: ## 由服务端生成 server/api/openapi.json
	cd $(SERVER_DIR) && $(OPENAPI_CMD)

contracts: ## 同步 OpenAPI 并生成桌面/移动客户端（缺失工具时跳过）
	bash contracts/scripts/gen-contracts.sh

contracts-check: ## 校验契约生成物无漂移、错误码与元数据样例
	bash contracts/scripts/check-contracts.sh

desktop-install: ## 安装桌面端依赖
	pnpm -C $(DESKTOP_DIR) install

desktop-dev: ## 启动 Tauri 桌面端开发模式
	pnpm -C $(DESKTOP_DIR) tauri dev

desktop-build: ## 构建桌面端安装包
	pnpm -C $(DESKTOP_DIR) tauri build

mobile-get: ## 获取 Flutter 依赖
	cd $(MOBILE_DIR) && flutter pub get

mobile-analyze: ## Flutter 静态检查
	cd $(MOBILE_DIR) && flutter analyze

mobile-test: ## Flutter 单元/组件测试
	cd $(MOBILE_DIR) && flutter test

package-check: ## 检查打包工具链与配置
	@if command -v goreleaser >/dev/null 2>&1; then goreleaser check; else echo "[package] goreleaser not installed; skipped."; fi
	@if command -v nfpm >/dev/null 2>&1; then echo "[package] nfpm installed: $$(nfpm --version 2>/dev/null | awk '/GitVersion/{print $$2}')"; else echo "[package] nfpm not installed; deb/rpm are built by CI."; fi
	@if command -v cargo >/dev/null 2>&1 && [ -f $(DESKTOP_DIR)/src-tauri/Cargo.toml ]; then cargo metadata --manifest-path $(DESKTOP_DIR)/src-tauri/Cargo.toml --no-deps --format-version 1 >/dev/null && echo "[package] desktop/src-tauri Cargo.toml OK"; else echo "[package] Rust/desktop not ready; skipped."; fi
	@if command -v flutter >/dev/null 2>&1; then flutter --version >/dev/null && echo "[package] Flutter toolchain OK"; else echo "[package] Flutter not installed; skipped."; fi
