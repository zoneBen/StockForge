# StockForge 设计（Go + Tauri + Flutter + MySQL）

> 目标客户：30 人以下中小企业（3–20 个日常用户）
> 交付形态：Tauri 桌面客户端 + Flutter 移动端 + Go 服务端 + MySQL 8
> 核心场景：采购 → 入库 → 组装/BOM/激光加工 → 成品入库 → 销售/零售 → 收款 → 合同/单据打印
> 文档版本：v1.1（2026-11-27，服务端改为 Go，新增 Flutter 移动端，打印改为 HTML → PDF）

---

## 1. 设计目标

1. **开单快**：键盘优先、扫码录入、复制上张单、批量导入。
2. **账目准**：库存流水 + 余额双账，成本可追溯，单据不物理删除。
3. **权限细**：角色可自定义，数据范围可配，价格/成本可按角色屏蔽。
4. **打印强**：合同、订单、送货单、对账单等模板可自定义，引用系统变量，批量生成 PDF。
5. **能生产**：支持 BOM、组装、logo 激光工序、成品入库与成本归集。
6. **部署简单**：一台服务器 + MySQL，客户端安装即用；小规模可单机一体。

## 2. 技术栈

| 层 | 选型 |
|---|---|
| 桌面客户端 | Tauri 2 + Rust + WebView2/WebKit |
| 桌面前端 | Vue 3 + TypeScript + Vite + Ant Design Vue 4 + Pinia + Vue Router |
| 移动端 | Flutter 3 + Dart 3 + Riverpod + go_router + dio |
| 表格/编辑器 | vxe-table（桌面大数据量）+ 自研元数据驱动单据编辑器 + CodeMirror（模板高级模式） |
| 服务端 | Go 1.26+ + chi v5 + huma v2 |
| 数据库 | MySQL 8.0（InnoDB、utf8mb4、JSON、窗口函数、递归 CTE） |
| 数据访问 | sqlc（固定 SQL）+ squirrel（动态查询）+ goose（迁移） |
| 认证 | Argon2id + JWT（Access/Refresh）+ 系统钥匙串 / 安全存储 |
| 打印/PDF | TemplateModel → HTML/CSS → headless Chromium（PDF）+ PDF.js（客户端预览） |
| Excel | excelize（读/写） |
| 条码/二维码 | boombuler/barcode + go-qrcode |
| 日志/追踪 | log/slog（JSON）+ trace_id + OpenTelemetry（可选） |
| 测试 | go test + testcontainers-go + httptest + Playwright + Flutter test |
| 部署 | Docker Compose（server + chromium + mysql + backup）；deb/rpm/tar.gz + Tauri 安装包 + Flutter 安装包 |

## 3. 部署形态

```text
┌──────────────────────┐   ┌──────────────────────┐
│ Tauri 桌面客户端       │   │ Flutter 移动端        │
│  Vue3 + TS (WebView)  │   │  Dart + Riverpod     │
│      ↕ invoke (IPC)   │   │      HTTPS/JSON      │
│  Rust client core     │   │  · 查询/扫码/审批     │
│   · 登录/令牌（Keychain）│  │  · 全单据编辑        │
│   · API 代理          │   │  · 本地草稿          │
│   · 打印预览/PDF      │   │                      │
│   · 文件/扫码/更新    │   │                      │
└──────────┬───────────┘   └──────────┬───────────┘
           │ HTTPS / JSON（REST）      │
┌──────────▼──────────────────────────▼───────────┐
│ Go 服务端（chi + huma）                          │
│  认证 / 权限 / 数据范围 / 字段投影 / 审计          │
│  应用用例 / 领域服务 / 事务                       │
│  sqlc Repository                                │
│  打印渲染（TemplateModel → HTML → Chromium PDF）  │
└──────────┬──────────────────────────┬────────────┘
           │ SQL（连接池/事务）          │ 文件 / 进程
┌──────────▼───────────┐   ┌──────────▼────────────┐
│ MySQL 8               │   │ 附件磁盘 + Chromium   │
│  业务表 + 流水 + 权限  │   │ + 内置 CJK 字体       │
└───────────────────────┘   └───────────────────────┘
```

支持三种部署模式：

| 模式 | 适用 | 说明 |
|---|---|---|
| A. 局域网服务器 + 多客户端 | 推荐，3–20 人 | 一台 4C8G 机器跑 server + MySQL；客户端连内网 HTTPS |
| B. 云服务器 + 客户端 | 多地办公 | 公网 HTTPS + 强密码/限流；可选 VPN |
| C. 单机一体 | 1–3 人 | Tauri 客户端以 sidecar 启动 Go server（127.0.0.1），连本机 MySQL |

> **关键决策：客户端不直连 MySQL。** 数据库凭据、权限校验、事务、审计、迁移都必须在服务端。客户端直连会导致任何人都能绕过权限、连接池耗尽、Schema 强耦合。单机模式下也由 sidecar 启动的 server 访问 MySQL，客户端仍走 API。

## 4. 文档目录

| 文档 | 内容 |
|---|---|
| [01-产品与功能目录.md](01-产品与功能目录.md) | 角色画像、完整功能树、单据/合同清单、菜单、报表、非功能需求 |
| [02-程序架构.md](02-程序架构.md) | 部署、分层、模块边界、Tauri IPC、REST API、前端架构（服务端实现见 08） |
| [03-数据模型与核心流程.md](03-数据模型与核心流程.md) | ER、核心 DDL、单据状态机、库存流水/余额、成本、单号、事务与并发 |
| [04-权限与价格屏蔽.md](04-权限与价格屏蔽.md) | 自定义角色、权限码、数据范围、字段策略、仓库角色价格屏蔽、防泄漏 |
| [05-单据合同与打印模板.md](05-单据合同与打印模板.md) | 模板模型、可视化设计器、系统变量、模板绑定、HTML → PDF、合同版本/签署/归档 |
| [06-BOM与轻生产.md](06-BOM与轻生产.md) | BOM、工作单、领料/完工、logo 激光工序、按单/按库存生产、成本归集 |
| [07-部署测试与路线图.md](07-部署测试与路线图.md) | 部署、迁移、备份、测试策略、CI/CD、分期路线图、风险与验收 |
| [08-多端工程架构.md](08-多端工程架构.md) | **Go 服务端**、Tauri 桌面端、Flutter 移动端、目录结构、API 契约、HTML→PDF、打包 |
| [09-开发规范.md](09-开发规范.md) | Go/Vue/Rust/Flutter 编码规范、SQL 与迁移、测试与 PR 门禁 |
| [10-当前不足与改进清单.md](10-当前不足与改进清单.md) | v1.1.0 现状差距：身份安全、质量门禁、交付运维、业务深度与路线图 |
| [11-i18n规范.md](11-i18n规范.md) | 桌面/移动 i18n 运行时、键命名、覆盖矩阵、服务端 code 策略与迁移计划 |
| [StockForge-项目命名.md](StockForge-项目命名.md) | 英文名 StockForge、中文描述、标识符约定、备选名 |

## 5. 关键架构决策

| # | 决策 | 理由 |
|---|---|---|
| 1 | Tauri 桌面 + Flutter 移动 + Go 服务端 + MySQL | 桌面/移动体验 + 多用户并发 + 服务端鉴权/事务/审计 |
| 2 | 模块化单体，Go 服务端按业务模块分层 | 小团队可维护；领域边界清晰；不引入分布式复杂度 |
| 3 | 统一单据模型 + 类型策略 | 采购/销售/零售/调拨/盘点/生产共用单据骨架，减少重复 |
| 4 | 库存 = 不可变流水 + 可重建余额 | 账实可追溯；查询 O(1)；便于对账和审计 |
| 5 | 成本 = 移动加权平均 + 成本快照 | 小公司易理解；报表不再重算历史；BOM 可归集加工费 |
| 6 | 权限三层：功能 + 数据范围 + 字段策略 | 角色可自定义；仓库可屏蔽价格；服务端强制 |
| 7 | 模板 = 结构化模型（JSON）→ HTML → PDF | 可视化排版 + 系统变量 + 统一 PDF；避免两套模板漂移 |
| 8 | BOM 单层优先，模型支持多层 | 组装 + 激光场景以单层为主；保留扩展 |
| 9 | MySQL 单库，goose 迁移 | 小规模足够；迁移可版本化；备份简单 |
| 10 | 桌面优先，不承诺离线写 | 小公司网络稳定；离线写会引入同步复杂度，首期不做 |

## 6. 术语

| 术语 | 含义 |
|---|---|
| 单据（Document） | 采购入库、销售出库、调拨、盘点、生产领料/完工等业务凭证 |
| 明细（Line） | 单据中的一行商品/物料 |
| 流水（Ledger） | 不可变的库存变动记录，带方向、数量、成本快照 |
| 余额（Balance） | 按「商品 + SKU + 仓库」聚合的当前数量与均价 |
| BOM | 物料清单，描述成品由哪些组件、多少用量、经过哪些工序构成 |
| 工作单（Work Order） | 一次生产/组装任务，消耗组件、经过工序、产出成品 |
| 模板（Template） | 合同/单据的排版与变量绑定定义 |
| 数据范围（Data Scope） | 用户能看到哪些仓库/客户/部门/本人数据 |
| 字段策略（Field Policy） | 某角色对某字段的可见/脱敏/隐藏/只读规则 |
| 价格屏蔽 | 字段策略的典型场景：仓库角色看不到采购价、成本价、售价、毛利 |

## 7. 快速开始（开发）

```bash
# 1. 启动 MySQL 与 PDF 渲染器
docker compose -f deploy/docker-compose.dev.yml up -d mysql chromium

# 2. 启动 Go 服务端（自动迁移）
cd server && go run ./cmd/stockforge-server --config ../deploy/env/config.dev.yaml

# 3. 启动 Tauri 桌面端（前端热更新）
pnpm -C desktop tauri dev

# 4. 启动 Flutter 移动端
cd mobile && flutter run

# 5. 运行测试与契约校验
make server-test && make contracts-check
```

默认开发账号：`admin / Admin@12345`（首次启动强制修改）。

---

> 阅读建议：产品/实施先看 01、04、05、06；研发先看 02、03、08、09；运维看 07、08。
