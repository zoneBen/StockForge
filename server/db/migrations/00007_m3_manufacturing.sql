-- +goose Up
-- M3-A BOM and light manufacturing (docs/06, docs/03 §7).
--
-- Work orders snapshot BOM components and operations when they are released,
-- so later BOM edits never change an in-flight order. Production issue, return
-- and receipt documents reuse biz_document so inventory posting, ledger and
-- audit stay in one place.
--
-- Forward-only migration (docs/09 §6). Compensating rollback (back up first;
-- production documents reference biz_document and ledger rows):
--
--   ALTER TABLE mfg_work_order DROP COLUMN receipt_doc_id,
--     DROP COLUMN return_doc_id, DROP COLUMN issue_doc_id;
--   DROP TABLE mfg_work_order_operation;
--   DROP TABLE mfg_work_order_material;
--   DROP TABLE mfg_work_order;
--   DROP TABLE mfg_bom_operation;
--   DROP TABLE mfg_bom_line;
--   DROP TABLE mfg_bom;

CREATE TABLE mfg_bom (
  id             BIGINT        NOT NULL,
  tenant_id      BIGINT        NOT NULL,
  product_id     BIGINT        NOT NULL COMMENT 'finished or semi-finished product',
  version        VARCHAR(16)   NOT NULL DEFAULT 'V1',
  name           VARCHAR(128)  NOT NULL,
  base_qty       DECIMAL(18,6) NOT NULL DEFAULT 1 COMMENT 'output quantity of this BOM',
  status         VARCHAR(16)   NOT NULL DEFAULT 'DRAFT' COMMENT 'DRAFT / ACTIVE / INACTIVE',
  effective_from DATE          NULL,
  effective_to   DATE          NULL,
  remark         VARCHAR(500)  NULL,
  created_by     BIGINT        NOT NULL DEFAULT 0,
  created_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  version_no     INT           NOT NULL DEFAULT 0 COMMENT 'optimistic lock counter',
  deleted_at     DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_bom_version (tenant_id, product_id, version),
  KEY idx_bom_product (tenant_id, product_id, status),
  KEY idx_bom_status (tenant_id, status, updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE mfg_bom_line (
  id                   BIGINT        NOT NULL,
  tenant_id            BIGINT        NOT NULL,
  bom_id               BIGINT        NOT NULL,
  line_no              INT           NOT NULL DEFAULT 1,
  component_product_id BIGINT        NOT NULL,
  component_sku_id     BIGINT        NULL,
  unit_id              BIGINT        NOT NULL,
  qty_per              DECIMAL(18,6) NOT NULL,
  scrap_rate           DECIMAL(8,4)  NOT NULL DEFAULT 0 COMMENT '0.02 = 2%',
  is_optional          TINYINT(1)    NOT NULL DEFAULT 0,
  substitute_group     VARCHAR(32)   NULL,
  remark               VARCHAR(255)  NULL,
  PRIMARY KEY (id),
  KEY idx_bom_line (tenant_id, bom_id, line_no),
  KEY idx_bom_line_component (tenant_id, component_product_id),
  CONSTRAINT fk_bom_line FOREIGN KEY (bom_id) REFERENCES mfg_bom(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE mfg_bom_operation (
  id             BIGINT        NOT NULL,
  tenant_id      BIGINT        NOT NULL,
  bom_id         BIGINT        NOT NULL,
  seq_no         INT           NOT NULL,
  operation_type VARCHAR(24)   NOT NULL COMMENT 'ASSEMBLY / LASER / PACKING / QC / OTHER',
  name           VARCHAR(64)   NOT NULL,
  work_center    VARCHAR(64)   NULL,
  setup_minutes  DECIMAL(10,2) NOT NULL DEFAULT 0,
  run_minutes    DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT 'minutes per unit',
  cost_mode      VARCHAR(16)   NOT NULL DEFAULT 'TIME' COMMENT 'TIME / PIECE / FIXED',
  cost_rate      DECIMAL(18,4) NOT NULL DEFAULT 0 COMMENT 'per minute (TIME), per unit (PIECE) or fixed (FIXED)',
  remark         VARCHAR(255)  NULL,
  PRIMARY KEY (id),
  KEY idx_bom_op (tenant_id, bom_id, seq_no),
  CONSTRAINT fk_bom_op FOREIGN KEY (bom_id) REFERENCES mfg_bom(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE mfg_work_order (
  id             BIGINT        NOT NULL,
  tenant_id      BIGINT        NOT NULL,
  doc_no         VARCHAR(64)   NOT NULL,
  product_id     BIGINT        NOT NULL,
  bom_id         BIGINT        NULL,
  bom_version    VARCHAR(16)   NULL,
  source_doc_id  BIGINT        NULL COMMENT 'sales order id',
  source_doc_no  VARCHAR(64)   NULL,
  partner_id     BIGINT        NULL,
  planned_qty    DECIMAL(18,6) NOT NULL,
  completed_qty  DECIMAL(18,6) NOT NULL DEFAULT 0,
  status         VARCHAR(16)   NOT NULL COMMENT 'DRAFT / RELEASED / IN_PROGRESS / COMPLETED / CLOSED',
  planned_start  DATE          NULL,
  planned_end    DATE          NULL,
  actual_start   DATETIME(3)   NULL,
  actual_end     DATETIME(3)   NULL,
  custom_fields  JSON          NULL COMMENT 'laser text/logo/position/power/speed',
  remark         VARCHAR(500)  NULL,
  issue_doc_id   BIGINT        NULL,
  return_doc_id  BIGINT        NULL,
  receipt_doc_id BIGINT        NULL,
  created_by     BIGINT        NOT NULL DEFAULT 0,
  created_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  version        INT           NOT NULL DEFAULT 0,
  deleted_at     DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_wo_no (tenant_id, doc_no),
  KEY idx_wo_product (tenant_id, product_id, status),
  KEY idx_wo_source (tenant_id, source_doc_id),
  KEY idx_wo_status (tenant_id, status, planned_start)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE mfg_work_order_material (
  id                 BIGINT        NOT NULL,
  tenant_id          BIGINT        NOT NULL,
  work_order_id      BIGINT        NOT NULL,
  bom_line_id        BIGINT        NULL,
  component_product_id BIGINT      NOT NULL,
  component_sku_id   BIGINT        NOT NULL DEFAULT 0,
  unit_id            BIGINT        NOT NULL,
  required_qty       DECIMAL(18,6) NOT NULL,
  issued_qty         DECIMAL(18,6) NOT NULL DEFAULT 0,
  issued_amount      DECIMAL(18,4) NOT NULL DEFAULT 0 COMMENT 'sum of actual issue cost minus returns',
  warehouse_id       BIGINT        NOT NULL,
  line_no            INT           NOT NULL DEFAULT 1,
  remark             VARCHAR(255)  NULL,
  PRIMARY KEY (id),
  KEY idx_wom (tenant_id, work_order_id, line_no),
  KEY idx_wom_component (tenant_id, component_product_id),
  CONSTRAINT fk_wom_wo FOREIGN KEY (work_order_id) REFERENCES mfg_work_order(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE mfg_work_order_operation (
  id             BIGINT        NOT NULL,
  tenant_id      BIGINT        NOT NULL,
  work_order_id  BIGINT        NOT NULL,
  seq_no         INT           NOT NULL,
  operation_type VARCHAR(24)   NOT NULL,
  name           VARCHAR(64)   NOT NULL,
  work_center    VARCHAR(64)   NULL,
  status         VARCHAR(16)   NOT NULL DEFAULT 'PENDING' COMMENT 'PENDING / RUNNING / DONE',
  operator_id    BIGINT        NULL,
  started_at     DATETIME(3)   NULL,
  finished_at    DATETIME(3)   NULL,
  good_qty       DECIMAL(18,6) NOT NULL DEFAULT 0,
  scrap_qty      DECIMAL(18,6) NOT NULL DEFAULT 0,
  setup_minutes  DECIMAL(10,2) NOT NULL DEFAULT 0,
  run_minutes    DECIMAL(10,2) NOT NULL DEFAULT 0,
  cost_mode      VARCHAR(16)   NOT NULL DEFAULT 'TIME',
  cost_rate      DECIMAL(18,4) NOT NULL DEFAULT 0,
  setup_charged  TINYINT(1)    NOT NULL DEFAULT 0,
  cost           DECIMAL(18,4) NOT NULL DEFAULT 0,
  custom_fields  JSON          NULL COMMENT 'laser parameters/result',
  remark         VARCHAR(500)  NULL,
  PRIMARY KEY (id),
  KEY idx_woo (tenant_id, work_order_id, seq_no),
  CONSTRAINT fk_woo_wo FOREIGN KEY (work_order_id) REFERENCES mfg_work_order(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
