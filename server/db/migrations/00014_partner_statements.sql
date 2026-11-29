-- +goose Up
-- Per-partner monthly statements: an immutable snapshot of a partner's ledger
-- for one calendar month, generated from approved business documents and
-- approved payments. Statements are chained per partner (opening = previous
-- closing) and can only move PENDING -> APPROVED; approval records the actor
-- and timestamp without changing the captured lines.
--
-- Forward-only migration. Compensating rollback (generated snapshots can be
-- regenerated from the source documents and payments):
--
--   DROP TABLE biz_partner_statement;

CREATE TABLE biz_partner_statement (
  id              BIGINT        NOT NULL,
  tenant_id       BIGINT        NOT NULL,
  partner_id      BIGINT        NOT NULL,
  partner_name    VARCHAR(128)  NOT NULL DEFAULT '',
  partner_code    VARCHAR(64)   NOT NULL DEFAULT '',
  partner_type    VARCHAR(16)   NOT NULL DEFAULT '',
  period          CHAR(7)       NOT NULL COMMENT 'YYYY-MM',
  period_start    DATE          NOT NULL,
  period_end      DATE          NOT NULL,
  opening_balance DECIMAL(18,4) NOT NULL DEFAULT 0,
  increase_total  DECIMAL(18,4) NOT NULL DEFAULT 0,
  decrease_total  DECIMAL(18,4) NOT NULL DEFAULT 0,
  closing_balance DECIMAL(18,4) NOT NULL DEFAULT 0,
  line_count      INT           NOT NULL DEFAULT 0,
  status          VARCHAR(16)   NOT NULL DEFAULT 'PENDING' COMMENT 'PENDING / APPROVED',
  lines_json      MEDIUMTEXT    NOT NULL,
  generated_at    DATETIME(3)   NOT NULL,
  approved_by     BIGINT        NULL,
  approved_at     DATETIME(3)   NULL,
  created_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_partner_statement (tenant_id, partner_id, period),
  KEY idx_partner_statement_period (tenant_id, period, status),
  KEY idx_partner_statement_partner (tenant_id, partner_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
