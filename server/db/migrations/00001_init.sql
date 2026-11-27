-- +goose Up
-- StockForge M0 schema. Forward-only migration (docs/03, docs/08 §6.7).
-- Rollback is a compensating script, not a goose Down migration.

CREATE TABLE sys_tenant (
  id            BIGINT       NOT NULL,
  name          VARCHAR(64)  NOT NULL,
  status        TINYINT      NOT NULL DEFAULT 1,
  expire_at     DATETIME(3)  NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_user (
  id                   BIGINT       NOT NULL,
  tenant_id            BIGINT       NOT NULL,
  login_name           VARCHAR(64)  NOT NULL,
  password_hash        VARCHAR(255) NOT NULL,
  display_name         VARCHAR(64)  NOT NULL,
  department_id        BIGINT       NULL,
  phone                VARCHAR(32)  NULL,
  email                VARCHAR(128) NULL,
  status               TINYINT      NOT NULL DEFAULT 1 COMMENT '1 normal, 2 disabled',
  must_change_password TINYINT(1)   NOT NULL DEFAULT 0,
  last_login_at        DATETIME(3)  NULL,
  created_at           DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at           DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at           DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_user_login (tenant_id, login_name),
  KEY idx_user_dept (tenant_id, department_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_role (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  code          VARCHAR(64)  NOT NULL,
  name          VARCHAR(64)  NOT NULL,
  description   VARCHAR(255) NULL,
  is_system     TINYINT(1)   NOT NULL DEFAULT 0,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at    DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_role_code (tenant_id, code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_permission (
  code          VARCHAR(96)  NOT NULL,
  name          VARCHAR(64)  NOT NULL,
  type          VARCHAR(16)  NOT NULL COMMENT 'MENU / ACTION / DATA / FIELD',
  parent_code   VARCHAR(96)  NULL,
  route         VARCHAR(128) NULL,
  icon          VARCHAR(64)  NULL,
  sort_no       INT          NOT NULL DEFAULT 0,
  is_system     TINYINT(1)   NOT NULL DEFAULT 1,
  PRIMARY KEY (code),
  KEY idx_perm_parent (parent_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_role_permission (
  role_id       BIGINT      NOT NULL,
  permission    VARCHAR(96) NOT NULL,
  PRIMARY KEY (role_id, permission),
  CONSTRAINT fk_rp_role FOREIGN KEY (role_id) REFERENCES sys_role(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_user_role (
  user_id       BIGINT NOT NULL,
  role_id       BIGINT NOT NULL,
  PRIMARY KEY (user_id, role_id),
  CONSTRAINT fk_ur_user FOREIGN KEY (user_id) REFERENCES sys_user(id) ON DELETE CASCADE,
  CONSTRAINT fk_ur_role FOREIGN KEY (role_id) REFERENCES sys_role(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_role_data_scope (
  role_id       BIGINT      NOT NULL,
  resource      VARCHAR(96) NOT NULL,
  scope_type    VARCHAR(24) NOT NULL COMMENT 'ALL / DEPT / DEPT_AND_CHILD / SELF / CUSTOM',
  custom_ids    JSON        NULL,
  PRIMARY KEY (role_id, resource),
  CONSTRAINT fk_rds_role FOREIGN KEY (role_id) REFERENCES sys_role(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_role_field_policy (
  role_id       BIGINT      NOT NULL,
  resource      VARCHAR(96) NOT NULL,
  field_key     VARCHAR(64) NOT NULL,
  access        VARCHAR(16) NOT NULL COMMENT 'VISIBLE / MASKED / HIDDEN / READONLY',
  PRIMARY KEY (role_id, resource, field_key),
  CONSTRAINT fk_rfp_role FOREIGN KEY (role_id) REFERENCES sys_role(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_user_permission_override (
  user_id       BIGINT      NOT NULL,
  permission    VARCHAR(96) NOT NULL,
  effect        VARCHAR(8)  NOT NULL COMMENT 'ALLOW / DENY',
  PRIMARY KEY (user_id, permission),
  CONSTRAINT fk_upo_user FOREIGN KEY (user_id) REFERENCES sys_user(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_refresh_token (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  user_id       BIGINT       NOT NULL,
  token_hash    CHAR(64)     NOT NULL,
  device_id     VARCHAR(64)  NULL,
  device_name   VARCHAR(128) NULL,
  ip            VARCHAR(64)  NULL,
  expires_at    DATETIME(3)  NOT NULL,
  revoked_at    DATETIME(3)  NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_refresh_hash (token_hash),
  KEY idx_refresh_user (tenant_id, user_id, expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_idempotency (
  tenant_id       BIGINT       NOT NULL,
  idempotency_key VARCHAR(128) NOT NULL,
  user_id         BIGINT       NOT NULL,
  endpoint        VARCHAR(128) NOT NULL,
  request_hash    CHAR(64)     NOT NULL,
  status_code     INT          NULL,
  response_json   JSON         NULL,
  created_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  expires_at      DATETIME(3)  NOT NULL,
  PRIMARY KEY (tenant_id, idempotency_key),
  KEY idx_idem_expire (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_audit_log (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  user_id       BIGINT       NULL,
  action        VARCHAR(32)  NOT NULL COMMENT 'CREATE / UPDATE / APPROVE / VOID / LOGIN / PRINT / EXPORT',
  entity_type   VARCHAR(64)  NOT NULL,
  entity_id     BIGINT       NULL,
  before_json   JSON         NULL,
  after_json    JSON         NULL,
  ip            VARCHAR(64)  NULL,
  user_agent    VARCHAR(255) NULL,
  trace_id      VARCHAR(64)  NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_audit_entity (tenant_id, entity_type, entity_id, created_at),
  KEY idx_audit_user (tenant_id, user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_doc_sequence (
  tenant_id     BIGINT      NOT NULL,
  doc_type      VARCHAR(32) NOT NULL,
  period        CHAR(6)     NOT NULL,
  next_no       BIGINT      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, doc_type, period)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_config (
  tenant_id     BIGINT       NOT NULL,
  config_key    VARCHAR(96)  NOT NULL,
  config_value  JSON         NOT NULL,
  description   VARCHAR(255) NULL,
  updated_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (tenant_id, config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_company_profile (
  tenant_id         BIGINT       NOT NULL,
  name              VARCHAR(128) NOT NULL,
  short_name        VARCHAR(64)  NULL,
  logo_file_id      BIGINT       NULL,
  seal_file_id      BIGINT       NULL,
  signature_file_id BIGINT       NULL,
  address           VARCHAR(255) NULL,
  phone             VARCHAR(32)  NULL,
  email             VARCHAR(128) NULL,
  tax_no            VARCHAR(64)  NULL,
  bank_name         VARCHAR(128) NULL,
  bank_account      VARCHAR(64)  NULL,
  website           VARCHAR(128) NULL,
  updated_at        DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (tenant_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_category (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  parent_id     BIGINT       NULL,
  name          VARCHAR(64)  NOT NULL,
  sort_no       INT          NOT NULL DEFAULT 0,
  deleted_at    DATETIME(3)  NULL,
  PRIMARY KEY (id),
  KEY idx_cat_parent (tenant_id, parent_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_unit (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  name          VARCHAR(32)  NOT NULL,
  decimals      TINYINT      NOT NULL DEFAULT 0,
  deleted_at    DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_unit_name (tenant_id, name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_product (
  id              BIGINT        NOT NULL,
  tenant_id       BIGINT        NOT NULL,
  code            VARCHAR(64)   NOT NULL,
  name            VARCHAR(128)  NOT NULL,
  category_id     BIGINT        NULL,
  product_type    VARCHAR(16)   NOT NULL DEFAULT 'FINISHED' COMMENT 'RAW / SEMI / FINISHED / SERVICE',
  base_unit_id    BIGINT        NOT NULL,
  brand           VARCHAR(64)   NULL,
  model           VARCHAR(64)   NULL,
  spec            VARCHAR(128)  NULL,
  barcode_default VARCHAR(64)   NULL,
  track_batch     TINYINT(1)    NOT NULL DEFAULT 0,
  track_serial    TINYINT(1)    NOT NULL DEFAULT 0,
  shelf_life_days INT           NULL,
  low_safe_stock  DECIMAL(18,6) NOT NULL DEFAULT 0,
  high_safe_stock DECIMAL(18,6) NULL,
  enabled         TINYINT(1)    NOT NULL DEFAULT 1,
  custom_fields   JSON          NULL,
  created_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at      DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_product_code (tenant_id, code),
  KEY idx_product_name (tenant_id, name),
  KEY idx_product_cat (tenant_id, category_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_product_sku (
  id              BIGINT        NOT NULL,
  tenant_id       BIGINT        NOT NULL,
  product_id      BIGINT        NOT NULL,
  barcode         VARCHAR(64)   NULL,
  sku_attrs       JSON          NULL,
  unit_id         BIGINT        NOT NULL,
  purchase_price  DECIMAL(18,6) NOT NULL DEFAULT 0,
  retail_price    DECIMAL(18,6) NOT NULL DEFAULT 0,
  wholesale_price DECIMAL(18,6) NOT NULL DEFAULT 0,
  min_price       DECIMAL(18,6) NOT NULL DEFAULT 0,
  is_default      TINYINT(1)    NOT NULL DEFAULT 0,
  deleted_at      DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_sku_barcode (tenant_id, barcode),
  KEY idx_sku_product (tenant_id, product_id),
  CONSTRAINT fk_sku_product FOREIGN KEY (product_id) REFERENCES md_product(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_unit_conversion (
  id            BIGINT        NOT NULL,
  tenant_id     BIGINT        NOT NULL,
  product_id    BIGINT        NOT NULL,
  unit_id       BIGINT        NOT NULL,
  ratio_to_base DECIMAL(18,6) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_conv (tenant_id, product_id, unit_id),
  CONSTRAINT fk_conv_product FOREIGN KEY (product_id) REFERENCES md_product(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_warehouse (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  code          VARCHAR(32)  NOT NULL,
  name          VARCHAR(64)  NOT NULL,
  address       VARCHAR(255) NULL,
  is_default    TINYINT(1)   NOT NULL DEFAULT 0,
  enabled       TINYINT(1)   NOT NULL DEFAULT 1,
  deleted_at    DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_wh_code (tenant_id, code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_partner (
  id                  BIGINT        NOT NULL,
  tenant_id           BIGINT        NOT NULL,
  code                VARCHAR(64)   NOT NULL,
  name                VARCHAR(128)  NOT NULL,
  partner_type        VARCHAR(16)   NOT NULL COMMENT 'CUSTOMER / SUPPLIER / BOTH',
  contact             VARCHAR(64)   NULL,
  phone               VARCHAR(32)   NULL,
  address             VARCHAR(255)  NULL,
  tax_no              VARCHAR(64)   NULL,
  bank_name           VARCHAR(128)  NULL,
  bank_account        VARCHAR(64)   NULL,
  credit_limit        DECIMAL(18,4) NOT NULL DEFAULT 0,
  payment_days        INT           NOT NULL DEFAULT 0,
  default_template_id BIGINT        NULL,
  custom_fields       JSON          NULL,
  deleted_at          DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_partner_code (tenant_id, code),
  KEY idx_partner_name (tenant_id, name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE biz_document (
  id              BIGINT        NOT NULL,
  tenant_id       BIGINT        NOT NULL,
  doc_type        VARCHAR(32)   NOT NULL,
  doc_no          VARCHAR(64)   NOT NULL,
  doc_date        DATE          NOT NULL,
  partner_id      BIGINT        NULL,
  status          VARCHAR(16)   NOT NULL COMMENT 'DRAFT / SUBMITTED / APPROVED / COMPLETED / VOID',
  source_doc_id   BIGINT        NULL,
  source_doc_no   VARCHAR(64)   NULL,
  warehouse_id    BIGINT        NULL,
  total_qty       DECIMAL(18,6) NOT NULL DEFAULT 0,
  total_amount    DECIMAL(18,4) NOT NULL DEFAULT 0,
  discount_amount DECIMAL(18,4) NOT NULL DEFAULT 0,
  tax_amount      DECIMAL(18,4) NOT NULL DEFAULT 0,
  paid_amount     DECIMAL(18,4) NOT NULL DEFAULT 0,
  debt_amount     DECIMAL(18,4) NOT NULL DEFAULT 0,
  currency        CHAR(3)       NOT NULL DEFAULT 'CNY',
  remark          VARCHAR(1000) NULL,
  custom_fields   JSON          NULL,
  created_by      BIGINT        NOT NULL,
  approved_by     BIGINT        NULL,
  approved_at     DATETIME(3)   NULL,
  created_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  version         INT           NOT NULL DEFAULT 0,
  deleted_at      DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_doc_no (tenant_id, doc_no),
  KEY idx_doc_date (tenant_id, doc_type, doc_date),
  KEY idx_doc_partner (tenant_id, partner_id, status),
  KEY idx_doc_source (tenant_id, source_doc_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE biz_document_line (
  id                  BIGINT        NOT NULL,
  tenant_id           BIGINT        NOT NULL,
  document_id         BIGINT        NOT NULL,
  line_no             INT           NOT NULL,
  product_id          BIGINT        NOT NULL,
  sku_id              BIGINT        NULL,
  unit_id             BIGINT        NOT NULL,
  quantity            DECIMAL(18,6) NOT NULL,
  base_quantity       DECIMAL(18,6) NOT NULL,
  unit_price          DECIMAL(18,6) NOT NULL DEFAULT 0,
  tax_rate            DECIMAL(8,4)  NOT NULL DEFAULT 0,
  amount              DECIMAL(18,4) NOT NULL DEFAULT 0,
  warehouse_id        BIGINT        NOT NULL,
  target_warehouse_id BIGINT        NULL,
  batch_no            VARCHAR(64)   NULL,
  serial_nos          JSON          NULL,
  source_line_id      BIGINT        NULL,
  custom_fields       JSON          NULL,
  remark              VARCHAR(500)  NULL,
  PRIMARY KEY (id),
  KEY idx_line_doc (tenant_id, document_id),
  KEY idx_line_product (tenant_id, product_id),
  CONSTRAINT fk_line_doc FOREIGN KEY (document_id) REFERENCES biz_document(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE inv_stock_ledger (
  id               BIGINT        NOT NULL,
  tenant_id        BIGINT        NOT NULL,
  product_id       BIGINT        NOT NULL,
  sku_id           BIGINT        NOT NULL DEFAULT 0,
  warehouse_id     BIGINT        NOT NULL,
  batch_no         VARCHAR(64)   NOT NULL DEFAULT '',
  document_id      BIGINT        NOT NULL,
  document_line_id BIGINT        NOT NULL,
  biz_type         VARCHAR(32)   NOT NULL,
  direction        TINYINT       NOT NULL COMMENT '1 in, -1 out',
  quantity         DECIMAL(18,6) NOT NULL,
  unit_cost        DECIMAL(18,6) NOT NULL,
  amount           DECIMAL(18,4) NOT NULL,
  occurred_at      DATETIME(3)   NOT NULL,
  created_at       DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_ledger_stock (tenant_id, product_id, sku_id, warehouse_id, occurred_at),
  KEY idx_ledger_doc (tenant_id, document_id),
  CONSTRAINT fk_ledger_doc FOREIGN KEY (document_id) REFERENCES biz_document(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE inv_stock_balance (
  tenant_id     BIGINT        NOT NULL,
  product_id    BIGINT        NOT NULL,
  sku_id        BIGINT        NOT NULL DEFAULT 0,
  warehouse_id  BIGINT        NOT NULL,
  quantity      DECIMAL(18,6) NOT NULL DEFAULT 0,
  avg_cost      DECIMAL(18,6) NOT NULL DEFAULT 0,
  updated_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (tenant_id, product_id, sku_id, warehouse_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE inv_batch (
  id              BIGINT       NOT NULL,
  tenant_id       BIGINT       NOT NULL,
  product_id      BIGINT       NOT NULL,
  batch_no        VARCHAR(64)  NOT NULL,
  production_date DATE         NULL,
  expiry_date     DATE         NULL,
  remark          VARCHAR(255) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_batch (tenant_id, product_id, batch_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE inv_serial (
  id            BIGINT        NOT NULL,
  tenant_id     BIGINT        NOT NULL,
  product_id    BIGINT        NOT NULL,
  sku_id        BIGINT        NULL,
  serial_no     VARCHAR(128)  NOT NULL,
  warehouse_id  BIGINT        NULL,
  status        VARCHAR(16)   NOT NULL COMMENT 'IN_STOCK / SOLD / RETURNED / SCRAPPED',
  in_doc_id     BIGINT        NULL,
  out_doc_id    BIGINT        NULL,
  in_cost       DECIMAL(18,6) NULL,
  created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_serial (tenant_id, serial_no),
  KEY idx_serial_product (tenant_id, product_id, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE fin_account (
  id             BIGINT        NOT NULL,
  tenant_id      BIGINT        NOT NULL,
  name           VARCHAR(64)   NOT NULL,
  account_type   VARCHAR(16)   NOT NULL COMMENT 'CASH / BANK / WECHAT / ALIPAY / OTHER',
  initial_amount DECIMAL(18,4) NOT NULL DEFAULT 0,
  balance        DECIMAL(18,4) NOT NULL DEFAULT 0,
  enabled        TINYINT(1)    NOT NULL DEFAULT 1,
  deleted_at     DATETIME(3)   NULL,
  PRIMARY KEY (id),
  KEY idx_account_tenant (tenant_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE fin_payment (
  id                BIGINT        NOT NULL,
  tenant_id         BIGINT        NOT NULL,
  doc_no            VARCHAR(64)   NOT NULL,
  payment_type      VARCHAR(16)   NOT NULL COMMENT 'RECEIPT / PAYMENT / TRANSFER',
  partner_id        BIGINT        NULL,
  account_id        BIGINT        NOT NULL,
  target_account_id BIGINT        NULL,
  amount            DECIMAL(18,4) NOT NULL,
  doc_date          DATE          NOT NULL,
  status            VARCHAR(16)   NOT NULL COMMENT 'DRAFT / APPROVED / VOID',
  remark            VARCHAR(500)  NULL,
  created_by        BIGINT        NOT NULL,
  approved_by       BIGINT        NULL,
  approved_at       DATETIME(3)   NULL,
  created_at        DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  version           INT           NOT NULL DEFAULT 0,
  deleted_at        DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_payment_no (tenant_id, doc_no),
  KEY idx_payment_partner (tenant_id, partner_id, doc_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE fin_payment_allocation (
  id            BIGINT        NOT NULL,
  tenant_id     BIGINT        NOT NULL,
  payment_id    BIGINT        NOT NULL,
  bill_id       BIGINT        NULL,
  amount        DECIMAL(18,4) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_alloc_payment (tenant_id, payment_id),
  KEY idx_alloc_bill (tenant_id, bill_id),
  CONSTRAINT fk_alloc_payment FOREIGN KEY (payment_id) REFERENCES fin_payment(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
