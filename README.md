# StockForge

StockForge 是面向 30 人以下中小企业（3–20 个日常用户）的轻量 ERP：采购 → 入库 → 组装/BOM/激光加工 → 成品入库 → 销售/零售 → 收款 → 合同与单据打印。

交付形态为 **Go 服务端 + Tauri 桌面端 + Flutter 移动端 + MySQL 8**。客户端不直连数据库，认证、权限、数据范围、字段脱敏、事务、审计与迁移全部由服务端负责。

> **当前状态：v1.25.0 已发布**。已实现主数据、商品图片/视频与说明书附件、采购/销售/调拨/盘点、财务收付款/应收应付/总账与零售资金入账、往来流水与月度对账单及其打印/PDF 留存、商品/资金账户流水与余额修正、经营看板全部指标下钻、打印模板/内置条款/打印存档/批量打印/服务端打印队列、往来对账单内置模板与条款、公司 Logo 与电子签章、PDF 叠加图层（签章/条形码/二维码/图片，支持旋转角度）、单位/分类编辑、BOM/工作单/轻生产、零售收银与 58/80mm 小票、收银台分仓库存校验、客户专属价/信用额度/金额审批、可细调的角色/用户权限管理、单据操作人/审核人/销售人员/出库人员、库存批次与采购→生产→销售多来源追溯、反审核可用性控制、商品详情分仓库存与入库流水、销售合同生成、打印模板可视化拖拽编辑器（区块库/纸张画布/属性面板/图层直接操作/撤销重做，保留 JSON 高级模式）、桌面/移动 i18n、服务端统一打印队列、定时备份、缺料分析、链式总账、商品主图、公司打印图片、全量中文错误提示与 i18n 接口、全部单据/流水时间倒序、数据库/文件分离备份与策略/跳过未变更/还原重启/客户端自动保存、审计事件与可配置通知中心（站内+WebSocket+渠道抽象）、241/381 型针式连续纸与针式高对比输出、销售订单针式二等分/三等分预置模板、针式驱动自定义纸张与网络打印机 GDI 名称适配、按 Windows 纸张规格名称匹配避免针式打印旋转、模板默认纸张与打印时实时纸张选择（纸张被删除/改名时提示）、模板级打印缩放/XY 偏移校正（激光与针式共用、图层与签章同步变换）、销售订单履约状态与“生成出库”引导、商品生命周期文档、全宽工作区、图标化可折叠侧边栏（常用功能收藏、通知/待办徽标、深浅色切换）、销售出库物流信息与快递公司维护、发货图片/视频留证、单据关联与逐行履约明细、模板化商品标签批量打印（销售订单/销售出库/采购入库/商品详情四套独立模板，支持 40×30 至 100×150mm 等常用标签尺寸，模板可设置默认打印机与纸张，按单据数量逐张打印且打印前可调整、预览每商品一页）、模板文本过滤器（限制字数/补零/替换/首行/大小写等，适配小标签防溢出）、标签打印机驱动专用纸张读取（如 HPRT D35PBT）、出库物流信息折叠与界面偏好、局域网 UDP 自动发现服务器地址，以及 Sigil 软件授权、客户端授信与独立 Tauri 授权签发工具（默认参数/客户档案/到期提醒/文件加密）、退货抵扣自动带出与收付款净额结算、收付款流水号与多张图片/PDF 凭据附件、收款单/付款单打印模板（打印机与纸张可选）、快递运费自动生成供应商应付、出库单明细可用库存红绿提示、发货留证审核前后均可上传。服务端、桌面端、移动端测试通过；发行包由 GitHub Actions 构建，Android 产物文件名带版本号。

## 发布与打包（v1.25.0）

触发：推送 `v*` 标签，或手动运行 `.github/workflows/release.yml`（输入已存在的 tag）。

| 产物 | 架构 | 说明 |
|---|---|---|
| deb | amd64 / arm64 / armv7 | Ubuntu 18+，安装到 `/opt/apps/stockforge`，systemd 默认开机自启 |
| rpm | amd64 / arm64 | CentOS 7+，同样目录与 systemd 服务 |
| tar.gz | amd64 / arm64 | 含 `install.sh` / `uninstall.sh`，安装后启用 `stockforge-server.service` |
| Windows exe | x64 | 服务端一体安装版：内嵌 MySQL 8.4 + NSSM，自定义端口 3307，自动安装 `StockForgeMySQL`/`StockForgeServer` 服务并设为开机自启；桌面端与 API 一并安装 |
| Windows 绿色版 zip | x64 | 解压即用：`bin/` + 内嵌 MySQL + `start-stockforge.bat` / `stop-stockforge.bat`；配置、数据、日志全部位于解压目录，不安装服务、不写注册表 |
| Windows 单客户端安装版 | x64 | 仅安装 `StockForge.exe` + 运行库到 `C:\Program Files\StockForge Client\bin`；不含 MySQL/服务端/服务/防火墙规则，连接局域网内已有服务端（登录页扫描局域网或手动填写 `http://<服务器IP>:8080`） |
| Android APK | arm64-v8a / armeabi-v7a / x86_64 | 每次 Release 附带的 Flutter 分 ABI APK（`.apk`，另附可选 `.aab`）；未配置签名时使用调试签名，仅用于内部测试 |

局域网客户端可在登录页点击“扫描局域网”自动填写服务器地址（UDP 47777 广播探测，服务端单播应答）；外网映射、端口转发或反向代理用户仍可手动填写地址。启用发现需放行 UDP 47777，桌面/移动客户端还需能访问 TCP 8080；Windows 安装版会自动添加域/专用网络防火墙规则，绿色版首次运行如弹出防火墙提示请允许专用网络。

移动端 release 包声明了 Android `INTERNET` 权限并允许局域网明文 HTTP（发现返回的地址为 `http://<LAN-IP>:8080`）；外网部署仍建议使用 HTTPS 反向代理。iOS 通过 `NSAllowsLocalNetworking` 仅放行本地网络。

Linux 默认目录：`/opt/apps/stockforge/{bin,etc,data,logs,share,scripts}`；配置 `/opt/apps/stockforge/etc/config.yaml`，敏感变量可由 `/opt/apps/stockforge/etc/stockforge.env` 注入。Windows 默认安装目录 `C:\Program Files\StockForge`，数据/日志保留在该目录，卸载保留 `data`/`logs`/`etc`。

发布前本地检查：

```bash
make server-test
pnpm -C desktop test && pnpm -C desktop build
cd mobile && flutter analyze && flutter test
bash deploy/packaging/tar/install.sh --help   # 语法检查
make package-check
```

## 演示数据

服务端运行后，可用脚本生成一套电子元器件厂的示例账目（主数据、BOM、采购/生产/销售/零售/调拨/盘点、收付款、客户价与用户）：

```bash
python scripts/seed_demo_business.py
# 自定义地址/密码：
STOCKFORGE_URL=http://127.0.0.1:8080 STOCKFORGE_ADMIN_PASSWORD=Admin@12345   python scripts/seed_demo_business.py
```

脚本只调用公开 API，重复运行会复用主数据和带备注的单据，不会重复建 BOM。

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
├── license-issuer/           # Tauri 2 + Vue 3 独立授权签发工具（客户档案/到期提醒）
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
go run ./cmd/stockforge-server --config ../deploy/env/config.dev.yaml --seed-demo
# 或：make server-run（不带 demo 数据）
```

服务启动后：`GET http://127.0.0.1:8080/healthz`、`/readyz`。

`--seed-demo` 会幂等创建演示主数据（单位、分类、主仓、供应商、4 个商品）和两个账号：

| 账号 | 密码 | 权限 |
|---|---|---|
| `admin` | `Admin@12345` | 全部权限，可见全部价格 |
| `wh` | `Warehouse@12345` | 仓库角色：可查看/开采购入库，价格与成本全屏蔽，不能审核 |

`must_change_password` 已标记，强制改密接口待后续接入。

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

服务端产物：deb（amd64/arm64/armv7）、rpm（amd64/arm64）、tar.gz（含 `install.sh`/`uninstall.sh`）、Windows 服务端一体安装版 exe、Windows 绿色版 zip 与 Windows 单客户端安装版 exe；Android APK/AAB 随 Release 一并上传。Linux 安装布局固定为 `/opt/apps/stockforge/`，systemd 开机自启。详见 [docs/打包规范.txt](docs/打包规范.txt)、[deploy/windows/README.md](deploy/windows/README.md) 与 [docs/08-多端工程架构.md](docs/08-多端工程架构.md) §12。

> Docker 镜像未在当前环境构建（本机无 Docker）；脚本与编排已通过语法/配置校验。字体（Noto Sans CJK）未随仓库分发，生产环境需放入 `deploy/fonts/`，否则中文 PDF 可能缺字。

## 软件授权

- 服务端用 Sigil Core（SM2/SM3）校验 `.sigil` 授权；未授权时只放行管理员登录与「系统设置 → 授权管理」。
- 桌面端和手机端携带稳定客户端 ID 连接：首次登记为待授信，管理员授信后才能登录；移除的客户端保留黑名单记录。
- 授权可限制单机/多机、桌面客户端数、手机 APP 与手机客户端数。
- 独立签发工具位于 [license-issuer/](license-issuer/)（Tauri，与桌面端同技术栈），支持默认参数、客户档案、30 天到期提醒、加密授权文件与加密机器码文件，详见 [docs/licensing.md](docs/licensing.md)。

## 文档

- [文档索引](docs/README.md)
- [软件授权](docs/licensing.md)（Sigil、签发工具、客户端授信、到期提醒）
- [08 多端工程架构](docs/08-多端工程架构.md)（目录、API、契约、部署、发版矩阵）
- [09 开发规范](docs/09-开发规范.md)（编码、SQL、门禁、版本）
- [07 部署测试与路线图](docs/07-部署测试与路线图.md)
- [打包规范](docs/打包规范.txt)

## 许可

私有项目，版权归项目所有者所有（许可证待定）。
