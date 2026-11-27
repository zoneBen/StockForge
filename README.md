# StockForge

StockForge 是面向 30 人以下中小企业（3–20 个日常用户）的轻量 ERP：采购 → 入库 → 组装/BOM/激光加工 → 成品入库 → 销售/零售 → 收款 → 合同与单据打印。

交付形态为 **Go 服务端 + Tauri 桌面端 + Flutter 移动端 + MySQL 8**。客户端不直连数据库，认证、权限、数据范围、字段脱敏、事务、审计与迁移全部由服务端负责。

> **当前状态：M0 工程骨架（skeleton）**。仓库结构、部署编排、打包与 CI 已就位；`server/` 已有配置、迁移（MySQL 8.4.13 实测）、认证、能力集与单据元数据骨架，`server/api/openapi.json` 已生成并同步到 `contracts/`，`desktop/src/api/schema.d.ts` 已生成。Docker 镜像尚未在本机构建（无 Docker）；deb/rpm/tar/zip 已通过 GoReleaser 快照构建，Tauri 与 Flutter 安装包需在具备 Rust/Android SDK 的机器或 CI 验证。

## 仓库结构

```text
StockForge/
├── README.md
├── Makefile                  # 统一开发入口
├── .editorconfig / .gitignore
├── .goreleaser.yaml          # 服务端跨平台打包
├── docs/                     # 设计与规范（只读参考）
├── server/                   # Go 服务端（另见 docs/08 §5）
├── desktop/                  # Tauri 2 + Vue 3 桌面端
├── mobile/                   # Flutter 3 移动端
├── contracts/                # OpenAPI / 错误码 / 单据元数据契约
├── deploy/                   # Docker Compose、systemd、deb/rpm/tar 打包、运维脚本
└── .github/workflows/        # CI 与发版流水线
```

目录职责边界见 [docs/08-多端工程架构.md](docs/08-多端工程架构.md) §4.1。

## 环境要求

| 工具 | 版本 | 用途 |
|---|---|---|
| Go | 1.26+（`server/go.mod` 要求 1.26.10；本机验证 1.27.1） | 服务端、契约生成 |
| Node.js | 22 LTS | 桌面端 |
| pnpm | 12+（本机验证 12.4.1） | 桌面端包管理（`corepack enable`） |
| Flutter | 3.44+ / Dart 3.12+（本机验证 3.44.5） | 移动端 |
| Rust | stable 1.90+ | **仅桌面端** Tauri 核心；需要 WebView2/WebKitGTK 系统依赖 |
| Docker | 24+，Compose v2 | 本地 MySQL 与 headless Chromium（PDF 渲染） |
| MySQL | 8.0.36+（已用 8.4.13 验证迁移） | 服务端数据库 |
| Chromium/Edge | 任意近期版本 | 本机开发时可替代 Chromium sidecar |

Windows 桌面端使用 WebView2；Linux 桌面端需要 `libwebkit2gtk-4.1-dev` 等 Tauri 依赖；macOS 需要 Xcode Command Line Tools。Docker 未安装时仍可运行单元测试与前端构建，但无法启动 MySQL/Chromium。

> Windows 下若 Git Bash 没有 `make`，可使用 `mingw32-make`（本机已验证）或安装 GNU make；Makefile 的 recipe 均为单行命令，兼容两者。

## 快速开始

### 1. 启动基础服务（MySQL + Chromium）

```bash
cp deploy/env/.env.example deploy/env/.env   # 按需修改开发密码
docker compose --env-file deploy/env/.env -f deploy/docker-compose.dev.yml up -d
# 或：make dev（缺少 Docker 时只打印说明，不会失败）
```

### 2. 服务端（自动迁移）

```bash
cd server
go run ./cmd/stockforge-server --config ../deploy/env/config.dev.yaml
# 或：make server-run
```

服务启动后：`GET http://127.0.0.1:8080/healthz`、`/readyz`。默认开发账号为 `admin / Admin@12345`；`must_change_password` 已标记，强制改密接口在 M1 接入。

### 3. 桌面端

```bash
pnpm -C desktop install
pnpm -C desktop tauri dev
# 或：make desktop-install && make desktop-dev
```

### 4. 移动端

```bash
cd mobile
flutter pub get
flutter run
# 或：make mobile-get
```

### 5. 测试与契约

```bash
make server-test
make contracts-check
```

## 常用命令

`make help` 列出全部目标。

| 目标 | 说明 |
|---|---|
| `make dev` | 启动开发用 MySQL + Chromium（缺 Docker 时提示） |
| `make server-run` / `server-build` / `server-test` / `server-lint` | 服务端运行、静态编译、测试、lint |
| `make openapi` | 由服务端生成 `server/api/openapi.json` |
| `make contracts` | 同步 OpenAPI 到 `contracts/`，生成 TS/Dart 客户端（工具缺失时跳过） |
| `make contracts-check` | CI 校验：无漂移、错误码唯一、元数据样例符合 JSON Schema |
| `make desktop-install` / `desktop-dev` / `desktop-build` | 桌面端依赖、开发、打包 |
| `make mobile-get` / `mobile-analyze` / `mobile-test` | 移动端依赖、静态检查、测试 |
| `make package-check` | 校验 GoReleaser/nfpm 配置与打包工具链 |

## 部署与打包

```bash
# 生产：MySQL + server + Chromium + nginx(HTTPS) + backup
cp deploy/env/.env.example deploy/env/.env
# 将证书放到 deploy/nginx/certs/{fullchain.pem,privkey.pem}
docker compose --env-file deploy/env/.env -f deploy/docker-compose.yml up -d --build
```

服务端产物：deb（amd64/arm64/armv7）、rpm（amd64/arm64）、tar.gz（含 `install.sh`/`uninstall.sh`）、Windows zip。Linux 安装布局固定为 `/opt/apps/stockforge/`，systemd 开机自启。详见 [docs/打包规范.txt](docs/打包规范.txt) 与 [docs/08-多端工程架构.md](docs/08-多端工程架构.md) §12。

> Docker 镜像未在当前环境构建（本机无 Docker）；脚本与编排已通过语法/配置校验。字体（Noto Sans CJK）未随仓库分发，生产环境需放入 `deploy/fonts/`，否则中文 PDF 可能缺字。

## 文档

- [文档索引](docs/README.md)
- [08 多端工程架构](docs/08-多端工程架构.md)（目录、API、契约、部署、发版矩阵）
- [09 开发规范](docs/09-开发规范.md)（编码、SQL、门禁、版本）
- [07 部署测试与路线图](docs/07-部署测试与路线图.md)
- [打包规范](docs/打包规范.txt)

## 许可

私有项目，版权归项目所有者所有（许可证待定）。
