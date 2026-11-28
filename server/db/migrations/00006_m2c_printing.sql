-- +goose Up
-- M2-C printing schema (docs/05 §8, docs/08 §8). TemplateModel JSON is the
-- single source of truth; version 1 of every template is snapshotted in
-- doc_template_version so a print log can be tied to the exact model used.
--
-- Forward-only migration (docs/09 §6). Compensating rollback (take a backup
-- first; doc_print_log is audit data and should normally be retained):
--
--   DROP TABLE doc_print_log;
--   DROP TABLE doc_template_binding;
--   DROP TABLE doc_template_version;
--   DROP TABLE doc_template;
--
-- FKs are dropped with the child tables, so the order above is safe.

CREATE TABLE doc_template (
  id              BIGINT       NOT NULL,
  tenant_id       BIGINT       NOT NULL,
  code            VARCHAR(64)  NOT NULL,
  name            VARCHAR(128) NOT NULL,
  doc_type        VARCHAR(32)  NOT NULL COMMENT 'SALES_ORDER / SALES_DELIVERY / PURCHASE_RECEIPT / ...',
  engine          VARCHAR(16)  NOT NULL DEFAULT 'HTML' COMMENT 'HTML only for M2-C',
  model_json      JSON         NOT NULL COMMENT 'TemplateModel v1',
  page_size       VARCHAR(16)  NOT NULL DEFAULT 'A4',
  orientation     VARCHAR(16)  NOT NULL DEFAULT 'PORTRAIT',
  status          VARCHAR(16)  NOT NULL DEFAULT 'DRAFT' COMMENT 'DRAFT / ACTIVE / INACTIVE',
  current_version INT          NOT NULL DEFAULT 1,
  is_default      TINYINT(1)   NOT NULL DEFAULT 0,
  created_by      BIGINT       NOT NULL,
  created_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at      DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_template_code (tenant_id, code),
  KEY idx_template_type (tenant_id, doc_type, status),
  KEY idx_template_default (tenant_id, doc_type, is_default, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_template_version (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  template_id   BIGINT       NOT NULL,
  version_no    INT          NOT NULL,
  model_json    JSON         NOT NULL,
  change_note   VARCHAR(500) NULL,
  created_by    BIGINT       NOT NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_tv (template_id, version_no),
  KEY idx_tv_tenant (tenant_id, template_id, version_no),
  CONSTRAINT fk_tv_template FOREIGN KEY (template_id) REFERENCES doc_template(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_template_binding (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  template_id   BIGINT       NOT NULL,
  doc_type      VARCHAR(32)  NOT NULL,
  partner_id    BIGINT       NULL,
  partner_type  VARCHAR(16)  NULL COMMENT 'CUSTOMER / SUPPLIER / BOTH',
  priority      INT          NOT NULL DEFAULT 100 COMMENT 'smaller wins',
  is_default    TINYINT(1)   NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  KEY idx_binding (tenant_id, doc_type, partner_id, priority),
  KEY idx_binding_default (tenant_id, doc_type, is_default, priority),
  KEY idx_binding_template (tenant_id, template_id),
  CONSTRAINT fk_binding_template FOREIGN KEY (template_id) REFERENCES doc_template(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE doc_print_log (
  id               BIGINT       NOT NULL,
  tenant_id        BIGINT       NOT NULL,
  user_id          BIGINT       NOT NULL,
  template_id      BIGINT       NOT NULL,
  template_version INT          NOT NULL,
  doc_type         VARCHAR(32)  NOT NULL,
  doc_id           BIGINT       NOT NULL,
  doc_no           VARCHAR(64)  NOT NULL,
  copies           INT          NOT NULL DEFAULT 1,
  page_count       INT          NULL,
  result           VARCHAR(16)  NOT NULL COMMENT 'SUCCESS / FAILED',
  error_message    VARCHAR(500) NULL,
  ip               VARCHAR(64)  NULL,
  device           VARCHAR(128) NULL,
  created_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_print_doc (tenant_id, doc_type, doc_id, created_at),
  KEY idx_print_user (tenant_id, user_id, created_at),
  KEY idx_print_template (tenant_id, template_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
