-- +goose Up
-- M4 print dispatch queue: mobile clients enqueue a print job, the server
-- renders the PDF once and a background dispatcher sends it to the printer.
--
-- Forward-only migration. Compensating rollback:
--   DROP TABLE doc_print_job;
-- Remove spooled PDFs under print.spool_dir separately.

CREATE TABLE doc_print_job (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  user_id       BIGINT       NOT NULL,
  doc_type      VARCHAR(32)  NOT NULL,
  doc_id        BIGINT       NOT NULL,
  doc_no        VARCHAR(64)  NOT NULL,
  template_id   BIGINT       NULL,
  copies        INT          NOT NULL DEFAULT 1,
  printer_name  VARCHAR(128) NULL,
  status        VARCHAR(16)  NOT NULL DEFAULT 'PENDING' COMMENT 'PENDING / PRINTING / SUCCESS / FAILED / CANCELED',
  attempts      INT          NOT NULL DEFAULT 0,
  error_message VARCHAR(500) NULL,
  file_path     VARCHAR(500) NOT NULL,
  sha256        CHAR(64)     NOT NULL,
  size_bytes    BIGINT       NOT NULL DEFAULT 0,
  device        VARCHAR(128) NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  started_at    DATETIME(3)  NULL,
  finished_at   DATETIME(3)  NULL,
  PRIMARY KEY (id),
  KEY idx_print_job_status (tenant_id, status, created_at),
  KEY idx_print_job_user (tenant_id, user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
