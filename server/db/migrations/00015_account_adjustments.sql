-- +goose Up
-- Immutable signed cash-account corrections. An incorrect balance is never
-- edited in place: each correction appends a row with the before/after balance
-- and a mandatory reason, and a reversal appends the opposite row.

CREATE TABLE fin_account_adjustment (
  id             BIGINT        NOT NULL,
  tenant_id      BIGINT        NOT NULL,
  doc_no         VARCHAR(64)   NOT NULL,
  account_id     BIGINT        NOT NULL,
  amount         DECIMAL(18,4) NOT NULL COMMENT 'signed: + increases the balance, - decreases',
  balance_before DECIMAL(18,4) NOT NULL,
  balance_after  DECIMAL(18,4) NOT NULL,
  reason         VARCHAR(500)  NOT NULL,
  status         VARCHAR(16)   NOT NULL DEFAULT 'APPROVED' COMMENT 'APPROVED / REVERSED',
  reverses_id    BIGINT        NULL COMMENT 'original adjustment when this row is a reversal',
  reversed_by    BIGINT        NULL COMMENT 'reversal adjustment id when this row was reversed',
  created_by     BIGINT        NOT NULL,
  created_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_account_adjust_no (tenant_id, doc_no),
  KEY idx_account_adjust (tenant_id, account_id, created_at),
  KEY idx_account_adjust_reverses (tenant_id, reverses_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Compensating rollback: DROP TABLE fin_account_adjustment; (take a backup
-- first; account balances already include the applied corrections).
