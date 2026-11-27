-- +goose Up
-- M1: track each inventory posting cycle so re-approval never reverses prior
-- reversals. Ledger rows are append-only and carry the posting cycle id.
-- Forward-only migration; rollback is a compensating drop of the column/table.

CREATE TABLE inv_stock_posting (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  document_id   BIGINT       NOT NULL,
  posted_at     DATETIME(3)  NOT NULL,
  reversed_at   DATETIME(3)  NULL,
  reversed_by   BIGINT       NULL,
  PRIMARY KEY (id),
  KEY idx_posting_doc (tenant_id, document_id, reversed_at),
  CONSTRAINT fk_posting_doc FOREIGN KEY (document_id)
    REFERENCES biz_document(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

ALTER TABLE inv_stock_ledger
  ADD COLUMN posting_id BIGINT NULL AFTER document_line_id,
  ADD KEY idx_ledger_posting (tenant_id, document_id, posting_id);
