# 06 BOM 与轻生产

> 目标场景：采购/自产组件 → 组装 → **logo 激光加工** → 成品入库 → 销售出库。
> 定位：不是重型 MRP，而是「小公司可落地的 BOM + 工作单 + 工序报工 + 成本归集」。

---

## 1. 业务场景拆解

### 1.1 典型流程

```text
① 按库存生产（Make-to-Stock）
   采购组件 → 入库 → 创建 BOM → 工作单 → 领料 → 组装 → 激光 → 完工入库 → 销售出库

② 按订单生产（Make-to-Order）
   销售订单 → 转工作单（带客户 logo/文字要求）→ 领料 → 组装 → 激光 → 完工入库 → 按单发货

③ 无 BOM 快速组装
   选组件 → 组装单 → 成品入库（适合临时组合、无需标准配方）
```

### 1.2 logo 激光的两种建模

| 方式 | 适用 | 做法 |
|---|---|---|
| 作为工序（推荐） | 每个成品都要激光，成本需归集 | BOM 增加 `LASER` 工序；工作单报工记录工时/费用；上传 logo 文件 |
| 作为定制字段 | 仅部分订单定制，不影响标准成本 | 销售订单行/工作单 `custom_fields` 存 logo 文字/图片/位置；工序可选 |

> 建议：标准产品把激光作为 BOM 工序；客户定制信息作为订单/工作单的自定义字段，随单流转。

### 1.3 关键业务规则

1. 组件出库、成品入库必须在同一事务；要么都成功，要么都失败。
2. 领料数量不得超过 BOM 需求量（可配置允许超领）。
3. 完工数量不得超过计划数量（可配置允许超产）。
4. 成本 = 材料成本 + 工序成本；返工/报废单独记录。
5. 批次/序列号商品：组件按批次出，成品按批次/序列号入。
6. 销售订单转工作单时，客户 logo/文字要求必须带到工作单，并在完工前校验已上传。

---

## 2. 产品类型

| 类型 | 说明 | 是否可采购 | 是否可生产 | 是否可销售 |
|---|---|---|---|---|
| `RAW` 原料 | 采购的基础材料 | 是 | 否 | 可选 |
| `SEMI` 半成品 | 需要进一步加工 | 可选 | 是 | 可选 |
| `FINISHED` 成品 | 对外销售 | 可选 | 是 | 是 |
| `SERVICE` 服务 | 加工费、运费等 | 是 | 否 | 是 |

商品表增加 `product_type`；BOM 的成品必须是 `SEMI` 或 `FINISHED`。

---

## 3. BOM 模型

### 3.1 BOM 头

| 字段 | 说明 |
|---|---|
| `product_id` | 成品 |
| `version` | 版本，如 V1/V2 |
| `name` | 名称 |
| `base_qty` | 产出数量（默认 1） |
| `status` | DRAFT/ACTIVE/INACTIVE |
| `effective_from/to` | 生效区间 |
| `remark` | 备注 |

规则：
- 同一成品可有多个版本，但同一时间只有一个 `ACTIVE` 版本生效。
- 已被工作单引用的版本不可删除，只能停用。
- 修改 BOM 生成新版本，不覆盖历史。

### 3.2 BOM 组件行

| 字段 | 说明 |
|---|---|
| `component_product_id` | 组件 |
| `component_sku_id` | SKU（可选） |
| `unit_id` | 单位 |
| `qty_per` | 每 `base_qty` 成品用量 |
| `scrap_rate` | 损耗率（0.02 = 2%） |
| `is_optional` | 可选件 |
| `substitute_group` | 替代料组（同组可互替） |
| `remark` | 备注 |

用量计算：

```text
需求量 = qty_per × (计划数量 / base_qty) × (1 + scrap_rate)
```

### 3.3 BOM 工序

| 字段 | 说明 |
|---|---|
| `seq_no` | 顺序 |
| `operation_type` | ASSEMBLY / LASER / PACKING / QC / OTHER |
| `name` | 工序名 |
| `work_center` | 工作中心/设备（可选） |
| `setup_minutes` | 准备工时 |
| `run_minutes` | 单件工时 |
| `cost_rate` | 费率（元/分钟 或 元/件，按配置） |
| `remark` | 备注 |

激光工序额外信息：
- logo 文件、位置、尺寸、功率/速度等参数，建议放 `custom_fields`（JSON），不污染通用工序表。
- 若不同产品差异大，可建 `mfg_operation_template` 扩展表（后续）。

### 3.4 多层 BOM（可选）

- 首期支持单层；模型支持多层：BOM 的组件本身也可以是另一个 BOM 的成品。
- 展开用 MySQL 8 递归 CTE：

```sql
WITH RECURSIVE bom_tree AS (
  SELECT b.id, b.product_id, bl.component_product_id, bl.qty_per, 1 AS level
  FROM mfg_bom b
  JOIN mfg_bom_line bl ON bl.bom_id = b.id
  WHERE b.tenant_id = ? AND b.product_id = ? AND b.status = 'ACTIVE'
  UNION ALL
  SELECT b.id, b.product_id, bl.component_product_id, bl.qty_per, t.level + 1
  FROM bom_tree t
  JOIN mfg_bom b ON b.product_id = t.component_product_id AND b.status = 'ACTIVE'
  JOIN mfg_bom_line bl ON bl.bom_id = b.id
  WHERE t.level < 5
)
SELECT * FROM bom_tree;
```

- 限制展开层数（默认 5），防止环。
- 保存 BOM 时校验环。

### 3.5 BOM 成本模拟

```text
材料成本 = Σ(组件用量 × 组件当前均价)
工序成本 = Σ((setup_minutes + run_minutes × 数量) × cost_rate)
总成本   = 材料成本 + 工序成本
单位成本 = 总成本 / 产出数量
```

- 组件均价取 `inv_stock_balance.avg_cost`；无库存时取采购价。
- 模拟结果只读，不写库存。
- 支持「按最新采购价」「按当前均价」「按指定版本」三种口径。

---

## 4. 工作单

### 4.1 生命周期

```text
DRAFT ──下达──► RELEASED ──开始──► IN_PROGRESS ──完工──► COMPLETED ──关闭──► CLOSED
  │
  └──删除（草稿）
```

| 状态 | 允许操作 |
|---|---|
| DRAFT | 编辑、删除、下达 |
| RELEASED | 领料、报工、开始 |
| IN_PROGRESS | 领料、退料、报工、完工 |
| COMPLETED | 查看、关闭、补录（受权限） |
| CLOSED | 只读 |

### 4.2 来源

| 来源 | 说明 |
|---|---|
| 手工创建 | 按库存生产 |
| 销售订单 | 按单生产，带客户定制信息 |
| 补货建议 | 低库存触发（后续） |

### 4.3 工作单内容

- 成品、BOM 版本、计划数量、计划开始/结束。
- 组件需求（按 BOM 展开 + 损耗）。
- 工序列表（按 BOM 工序复制）。
- 客户定制信息（logo 文字/图片/位置）。
- 关联销售订单/客户。
- 备注、附件。

### 4.4 领料

```text
领料单（PRODUCTION_ISSUE）：
  - 组件出库，成本按当前均价
  - 记录工作单、组件、数量、仓库、批次
  - 更新 work_order_material.issued_qty
  - 生成 inv_stock_ledger（direction=-1）
```

规则：
- 领料数量 ≤ 需求量（可配置超领比例）。
- 批次商品必须指定批次；序列号商品必须指定序列号。
- 退料（PRODUCTION_RETURN）反向入库，成本按原领料成本。
- 领料/退料都要工作单状态为 RELEASED/IN_PROGRESS。

### 4.5 报工

```text
报工记录：
  - 工序、操作员、开始/结束时间
  - 合格数量、报废数量
  - 工序成本（按工时/费率或固定费用）
  - 备注、激光参数/文件
```

规则：
- 工序按 `seq_no` 顺序；可配置是否允许跳序。
- 报废数量单独记录，不进入成品库存。
- 返工：新建返工工作单或追加工序（后续）。
- 报工累计不得超过计划数量（可配置超产）。

### 4.6 完工入库

```text
完工入库（PRODUCTION_RECEIPT）：
  - 成品入库，数量 = 合格数量
  - 成本 = (材料成本 + 工序成本 + 其他费用) / 完工数量
  - 生成 inv_stock_ledger（direction=+1，unit_cost=归集成本）
  - 更新 inv_stock_balance（移动加权平均）
  - 工作单状态 → COMPLETED
```

规则：
- 材料成本按实际领料成本（含批次成本）汇总。
- 工序成本按报工记录汇总。
- 可分摊加工费/运费（`fin_payment` 或费用单），按数量/金额分摊。
- 部分完工：支持分批入库，剩余数量保留在工作单。

### 4.7 关闭

- 工作单关闭后不可再领料/报工/入库。
- 未完工数量可转入新工作单（后续）。
- 关闭前校验：无未审核领料/入库单。

---

## 5. logo 激光工序

### 5.1 数据

| 数据 | 存放 | 说明 |
|---|---|---|
| logo 文件 | `sys_attachment` | SVG/PNG/PDF；关联工作单/订单行 |
| 激光文字 | `mfg_work_order.custom_fields.laser_text` | 客户要求的文字/编号 |
| 位置/尺寸 | `custom_fields.laser_position/size` | 工艺参数 |
| 功率/速度 | `custom_fields.laser_power/speed` | 设备参数 |
| 操作员 | `mfg_work_order_operation.operator_id` | 报工记录 |
| 加工结果 | 报工 `good_qty/scrap_qty` | 合格/报废 |

### 5.2 流程

```text
销售订单行填写定制信息（logo 文件、文字、位置）
  → 转工作单时复制到工作单
  → BOM 工序包含 LASER
  → 生产页面显示 logo 预览与参数
  → 操作员报工：合格/报废、耗时、备注
  → 完工入库
```

### 5.3 校验

- 工作单含 LASER 工序时，完工前必须已上传 logo 文件（可配置）。
- logo 文件格式/大小校验；预览缩略图。
- 同一订单多个成品可共用 logo，也可每行不同。
- 报废数量不计入成品库存；可记录报废原因。

### 5.4 激光费用

三种计费方式（按 BOM 工序配置）：

| 方式 | 公式 |
|---|---|
| 按件 | `good_qty × unit_price` |
| 按工时 | `(setup_minutes + run_minutes × qty) × cost_rate` |
| 固定 | 每工作单固定费用 |

费用进入工序成本，最终归集到成品成本。

---

## 6. 成本归集

### 6.1 成本构成

```text
成品总成本 = 材料成本 + 工序成本 + 分摊费用 - 退料冲减 - 报废残值
单位成本   = 成品总成本 / 合格完工数量
```

| 成本项 | 来源 |
|---|---|
| 材料成本 | 领料流水 `Σ(quantity × unit_cost)` |
| 工序成本 | 报工记录 `Σ(cost)` |
| 分摊费用 | 运费、外协、水电（按数量/金额/工时） |
| 退料冲减 | 退料流水成本 |
| 报废残值 | 可选，按废料价 |

### 6.2 归集时点

- 领料时记录材料成本（流水快照）。
- 报工时记录工序成本。
- 完工入库时汇总，写入成品 `ledger.unit_cost`。
- 部分完工按已发生成本 / 已完工数量分摊；剩余成本留在工作单。

### 6.3 与库存成本的关系

- 成品入库按归集成本写入流水。
- `inv_stock_balance.avg_cost` 按移动加权平均更新。
- 后续销售出库按成品均价。
- BOM 成本模拟与工作实际成本分开；差异分析可用于报价优化。

### 6.4 差异分析

| 差异 | 计算 |
|---|---|
| 材料用量差异 | (实际领料 - 标准用量) × 标准价 |
| 材料价格差异 | (实际单价 - 标准价) × 实际用量 |
| 工时差异 | (实际工时 - 标准工时) × 标准费率 |
| 报废差异 | 报废数量 × 单位成本 |

首期可只提供「实际 vs 模拟」总额对比，后续细化。

---

## 7. 库存联动

| 动作 | 流水方向 | 成本 |
|---|---|---|
| 生产领料 | 组件 - | 组件当前均价 |
| 生产退料 | 组件 + | 原领料成本 |
| 完工入库 | 成品 + | 归集成本 |
| 报废 | 组件/成品 - | 按当前均价（可选） |
| 返工领料 | 组件 - | 当前均价 |
| 返工入库 | 成品 + | 返工成本 |

- 所有动作在同一个库存记账服务中完成，统一加锁/事务。
- 生产相关单据也进入 `biz_document`，`doc_type=PRODUCTION_ISSUE/RETURN/RECEIPT`，复用审核/打印/审计。
- `mfg_work_order` 与生产单据通过 `source_doc_id`/`work_order_id` 关联。

---

## 8. 销售订单 → 工作单 → 发货

```text
销售订单（含定制信息）
  │ 审核
  ├─ 有库存 → 直接生成销售出库
  └─ 无库存/按单生产 → 生成工作单
        ↓
     领料 → 组装 → 激光 → 完工入库
        ↓
     销售出库（关联订单/工作单）
        ↓
     收款 → 合同/送货单打印
```

规则：
- 工作单数量 = 订单数量 - 已入库数量。
- 工作单完成后回写销售订单履约进度。
- 发货时校验成品库存；可按工作单指定批次/序列号。
- 客户定制信息从订单行带到工作单，再带到发货单/合同。

---

## 9. 缺料分析

```text
需求 = Σ(未完工工作单需求量) + 安全库存 - 当前可用库存
```

- 按组件汇总，列出：需求、可用、缺口、建议采购量。
- 考虑在途采购（已审核未入库）。
- 支持按工作单/交期排序。
- 可一键生成采购订单（后续）。

---

## 10. 报表

| 报表 | 内容 |
|---|---|
| BOM 列表 | 成品、版本、状态、生效期 |
| BOM 成本 | 材料/工序/合计/单位成本 |
| BOM 反查 | 某组件被哪些成品使用 |
| 工作单进度 | 计划/领料/报工/完工/差异 |
| 领料明细 | 工作单、组件、数量、成本 |
| 报工明细 | 工序、操作员、工时、合格/报废 |
| 完工入库 | 成品、数量、成本 |
| 缺料分析 | 需求、可用、缺口 |
| 生产成本 | 材料/工序/分摊/单位成本 |
| 差异分析 | 实际 vs 标准 |

---

## 11. 权限

| 权限码 | 说明 |
|---|---|
| `manufacturing.bom.view` | 查看 BOM |
| `manufacturing.bom.edit` | 编辑 BOM |
| `manufacturing.bom.activate` | 启用/停用版本 |
| `manufacturing.bom.view_cost` | 查看 BOM 成本 |
| `manufacturing.work_order.view` | 查看工作单 |
| `manufacturing.work_order.create` | 创建工作单 |
| `manufacturing.work_order.release` | 下达 |
| `manufacturing.work_order.issue` | 领料/退料 |
| `manufacturing.work_order.report` | 报工 |
| `manufacturing.work_order.complete` | 完工入库 |
| `manufacturing.work_order.close` | 关闭 |
| `manufacturing.laser.manage` | 管理 logo/激光参数 |

数据范围：
- 生产员：指定车间/仓库。
- 仓库：领料/入库仓库。
- 销售：只读工作单进度。

字段策略：
- 生产员可看材料成本，不可看售价。
- 仓库不可看成本。
- 销售不可看 BOM 成本。

---

## 12. 边界与后续

### 12.1 首期不做

- 高级排程（APS）、产能负荷。
- 工序委外。
- 联产品/副产品复杂分摊。
- 质量检验（IQC/IPQC/FQC）完整流程。
- 设备联网/激光机直连。

### 12.2 后续扩展

| 能力 | 说明 |
|---|---|
| 委外加工 | 委外工作单、发料、回货、加工费 |
| 质检 | 检验单、合格/不合格、让步接收 |
| 批次追溯 | 成品 → 组件批次 → 供应商 |
| 序列号追溯 | 成品序列号 → 组件序列号 |
| 设备集成 | 激光机参数下发、加工日志回传 |
| 报价联动 | BOM 成本 → 报价建议 |
| 补货建议 | 缺料/低库存 → 采购建议 |

---

## 13. 完整示例

**产品**：金属书签（成品 `FIN-BM-001`）

**BOM V1（base_qty=1）**

| 组件 | 用量 | 损耗 |
|---|---|---|
| 金属片 | 1 片 | 2% |
| 包装盒 | 1 个 | 0% |
| 说明书 | 1 张 | 0% |

**工序**

| 顺序 | 工序 | 工时 | 费率 |
|---|---|---|---|
| 10 | 组装 | 2 分钟/件 | 0.5 元/分钟 |
| 20 | 激光 | 1 分钟/件 | 2 元/分钟 |
| 30 | 包装 | 1 分钟/件 | 0.3 元/分钟 |

**订单**：客户 A 订 500 个，要求激光刻「A 公司 logo」。

**流程**：
1. 销售订单 500 个，行自定义字段：`laser_text=A公司`、`logo_file=attachment:123`。
2. 转工作单 500 个，复制定制信息；BOM V1。
3. 领料：金属片 510 片（含 2% 损耗）、包装盒 500、说明书 500。
4. 报工：组装 500、激光 500（报废 2）、包装 498。
5. 完工入库：498 个，成本 = 材料 + 工序（含激光）。
6. 销售出库 498 个，关联订单；打印送货单/合同。
7. 差异：计划 500，完工 498，报废 2；记录报废原因。

---

## 14. DDL

见 [03-数据模型与核心流程.md](03-数据模型与核心流程.md) 第 7 节：
- `mfg_bom`
- `mfg_bom_line`
- `mfg_bom_operation`
- `mfg_work_order`
- `mfg_work_order_material`
- `mfg_work_order_operation`

补充建议（后续）：

```sql
-- 工作单与生产单据关联
ALTER TABLE mfg_work_order
  ADD COLUMN issue_doc_id BIGINT NULL,
  ADD COLUMN receipt_doc_id BIGINT NULL;

-- 工作单附件（logo/图纸）
CREATE TABLE mfg_work_order_attachment (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  work_order_id BIGINT NOT NULL,
  attachment_id BIGINT NOT NULL,
  attachment_type VARCHAR(24) NOT NULL,  -- LOGO/DRAWING/OTHER
  PRIMARY KEY (id),
  KEY idx_woa (tenant_id, work_order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```
