# StockForge — 项目命名与中文描述

> 项目英文名：**StockForge**
> 产品全称：**StockForge ERP**
> 一句话定位：面向小企业的轻量进销存 + 轻生产系统
> 文档日期：2026-11-27

---

## 1. 名称

| 项 | 内容 |
|---|---|
| 英文项目名 | **StockForge** |
| 产品全称 | **StockForge ERP** |
| 英文标语 | **Forge your stock into flow.** |
| 中文标语 | **把库存，锻造成流动的生意。** |
| 英文一句话 | A lightweight inventory & light-manufacturing ERP for small businesses. |
| 中文一句话 | 面向小企业的轻量进销存与轻生产系统。 |

### 1.1 名称拆解

- **Stock**：库存、进销存、现货。
- **Forge**：锻造、组装、加工、轻制造；也指「打造、构建」。
- **合起来**：把原料与组件「锻造」成可销售的商品，并让库存流动起来。

### 1.2 为什么是这个名字

1. **贴合业务**：不是纯进销存，也不是重型 ERP；核心是「买进来、装起来、刻上 logo、卖出去」。
2. **好读好记**：两个常见英文单词组合，拼写简单，适合做仓库名、包名、域名前缀。
3. **有画面感**：砧铁 + 箱子 + 火花，天然适合做 logo。
4. **可扩展**：未来加生产、委外、质检，Forge 的语义仍然成立。
5. **不浮夸**：没有「Cloud / AI / Smart」等空泛词，传递务实的小企业工具气质。

---

## 2. 中文描述

### 2.1 一句话（≤30 字）

> **StockForge：面向小企业的轻量进销存与轻生产系统。**

### 2.2 简短介绍（≤80 字）

> StockForge 是一款面向 30 人以下中小企业的轻量级进销存与轻生产管理系统，覆盖采购、销售、库存、BOM 组装、logo 激光工序、合同与单据打印，以及可自定义的细粒度权限。

### 2.3 完整介绍（≤200 字）

> StockForge 是一款基于 Rust + Tauri + MySQL 构建的轻量级进销存与轻生产管理系统，面向 30 人以下的中小企业。系统覆盖采购、销售、零售、库存、往来款与对账，支持 BOM 组装、工作单、领料报工、logo 激光工序与成本归集；提供可视化合同/单据模板、系统变量绑定、批量打印与 PDF 归档；并通过可自定义角色、数据范围和字段级价格屏蔽，满足仓库等岗位的权限隔离需求。开单快、账目准、权限细、打印强。

### 2.4 应用商店 / 关于页

> **StockForge ERP**
> 为小企业打造的轻量进销存 + 轻生产系统。
> 采购、销售、库存、BOM 组装、激光加工、合同打印，一套搞定。
> Rust + Tauri + MySQL，桌面端流畅，局域网多人协作。

### 2.5 README 首段（中英）

> **中文**：StockForge 是一款面向 30 人以下中小企业的轻量级进销存与轻生产管理系统，基于 Rust + Tauri + MySQL 构建。
>
> **English**：StockForge is a lightweight inventory and light-manufacturing ERP for small businesses (under 30 people), built with Rust, Tauri and MySQL.

### 2.6 电梯演讲（30 秒）

> 小公司需要的不是一套复杂的 ERP，而是「开单快、库存准、能组装、能打合同、仓库看不到价格」。StockForge 用 Rust + Tauri 做桌面客户端，MySQL 存数据，把采购、销售、库存、BOM、激光工序、合同模板和细粒度权限装进一个轻量系统里，一台服务器、几个客户端就能跑起来。

---

## 3. 标识符约定

| 用途 | 建议值 |
|---|---|
| GitHub 仓库 | `stockforge` |
| 产品名 | `StockForge ERP` |
| 应用 Bundle ID | `com.stockforge.erp` |
| 数据库名 | `stockforge` |
| 服务端二进制 | `stockforge-server` |
| 桌面端二进制 | `stockforge-desktop` |
| Rust crate 前缀 | `stockforge-`（如 `stockforge-domain`、`stockforge-server`） |
| 环境变量前缀 | `STOCKFORGE_`（如 `STOCKFORGE_DATABASE_URL`） |
| Docker Compose 项目 | `stockforge` |
| 数据目录 | `/var/lib/stockforge` |
| 默认管理员 | `admin` |
| 建议域名 | `stockforge.app` / `stockforge.cn`（需检索可用性） |
| npm 包（如需） | `@stockforge/ui` |

> 设计文档中的 `erp-*` crate 名是架构示意；正式落地时统一改为 `stockforge-*`，保持品牌一致。

---

## 4. 备选名称

| 名称 | 优点 | 缺点 |
|---|---|---|
| **TradeForge** | 贸易 + 制造，语义直白 | 容易被理解为纯贸易平台 |
| **ForgeFlow** | 强调流程流转 | 库存/进销存指向不够明确 |
| **CraftStock** | 手作 + 库存，气质温暖 | 容易被认为只适合手工艺品 |
| **FabriStock** | fabrication + stock | 拼写略长，不够自然 |
| **AtelierERP** | 工作室/工坊气质 | 对仓库/进销存不够直观 |
| **WerkFlow** | 工厂 + 流程 | 德语词，中文用户不易读 |

> 如果 `StockForge` 的商标/域名已被占用，优先备选 **TradeForge** 或 **ForgeFlow**。

---

## 5. 商标与域名检查（商业化前必做）

- 中国商标网（CNIPA）：检索第 9 类（软件）、第 35 类（商业管理）、第 42 类（SaaS/技术服务）。
- 国际商标：USPTO / EUIPO（如出海）。
- 域名：`stockforge.com` / `.cn` / `.app` / `.io`。
- GitHub Organization、crates.io、npm、应用商店名称。
- 若存在冲突：
  1. 保留 `StockForge` 作为内部项目代号；
  2. 对外产品名改用备选名；
  3. 或采用「StockForge + 副标」形式，并设计差异化 logo。

> 本文只做命名建议，不构成商标可用性结论。

---

## 6. 品牌视觉建议

| 项 | 建议 |
|---|---|
| 主色 | Forge Orange `#E4572E`（锻造/火花） |
| 辅色 | Steel `#2F3A45`（工业/稳重） |
| 背景 | Paper `#F7F3EA`（纸张/单据） |
| 强调 | Flow Blue `#1A5FB4`（流动/数据） |
| Logo 意象 | 砧铁 + 箱子 + 火花；或「箱子上溅起火花」 |
| 字体 | Inter（英文）+ Noto Sans SC（中文） |
| 气质 | 务实、温暖、可靠，不浮夸 |

### 6.1 文案语气

- 说人话：不说「赋能」「闭环」「生态」。
- 讲结果：少录一次、少算一次、少跑一趟。
- 有边界：不承诺「全能 ERP」，强调「小公司够用」。

---

## 7. 使用示例

### 7.1 GitHub 仓库描述

> Lightweight inventory & light-manufacturing ERP for small businesses. Rust + Tauri + MySQL.

### 7.2 软件关于页

> **StockForge ERP v1.0**
> 轻量进销存 + 轻生产
> © 2026 StockForge

### 7.3 合同/单据页脚

> 由 StockForge 生成 · `https://stockforge.app`

### 7.4 邮件签名

> StockForge ERP — Forge your stock into flow.

---

## 8. 命名检查清单

- [ ] 商标初检（第 9/35/42 类）
- [ ] 域名可用性
- [ ] GitHub / crates.io / npm 名称
- [ ] 应用商店名称
- [ ] 中文语境无歧义、无负面谐音
- [ ] 英文发音对中文用户友好
- [ ] Logo 可图形化
- [ ] 不与现有 ERP 产品混淆
