-- +goose Up
-- Print archive metadata, the reusable terms/clauses library, and the
-- optional template -> terms link.
--
-- Every successful render now archives the PDF and records its path plus
-- fingerprint columns on doc_print_log. doc_terms is a tenant-scoped library
-- of plain-text clauses that templates can attach to a document type.
--
-- Forward-only migration. Compensating rollback (take a backup first; the
-- archived PDF files live outside the database and are never deleted by the
-- server):
--
--   ALTER TABLE doc_template DROP FOREIGN KEY fk_template_terms;
--   ALTER TABLE doc_template DROP KEY idx_template_terms, DROP COLUMN terms_id;
--   DROP TABLE doc_terms;
--   ALTER TABLE doc_print_log
--     DROP KEY idx_print_created, DROP KEY idx_print_trigger,
--     DROP COLUMN file_name, DROP COLUMN file_path, DROP COLUMN trigger_source,
--     DROP COLUMN sha256, DROP COLUMN size_bytes;

ALTER TABLE doc_print_log
  ADD COLUMN file_name      VARCHAR(255)  NULL AFTER page_count,
  ADD COLUMN file_path      VARCHAR(1000) NULL AFTER file_name,
  ADD COLUMN trigger_source VARCHAR(32)   NULL AFTER file_path,
  ADD COLUMN sha256         CHAR(64)      NULL AFTER trigger_source,
  ADD COLUMN size_bytes     BIGINT        NULL AFTER sha256;

ALTER TABLE doc_print_log
  ADD KEY idx_print_created (tenant_id, created_at),
  ADD KEY idx_print_trigger (tenant_id, trigger_source, created_at);

CREATE TABLE doc_terms (
  id          BIGINT       NOT NULL,
  tenant_id   BIGINT       NOT NULL,
  code        VARCHAR(64)  NOT NULL,
  name        VARCHAR(128) NOT NULL,
  content     TEXT         NOT NULL,
  enabled     TINYINT(1)   NOT NULL DEFAULT 1,
  created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at  DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_terms_code (tenant_id, code),
  KEY idx_terms_enabled (tenant_id, enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

ALTER TABLE doc_template
  ADD COLUMN terms_id BIGINT NULL AFTER is_default,
  ADD KEY idx_template_terms (tenant_id, terms_id),
  ADD CONSTRAINT fk_template_terms FOREIGN KEY (terms_id)
    REFERENCES doc_terms(id) ON DELETE SET NULL;
