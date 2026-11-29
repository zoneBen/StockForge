-- +goose Up
-- Product media (multiple images/videos), product attachments (manuals and
-- instructions) and the tenant-scoped file store that backs both.
--
-- sys_file is the authoritative metadata row for every uploaded byte. The
-- actual file lives under storage.dir in the layout
-- {tenant_id}/{yyyy}/{mm}/{snowflake}{ext}; storage_key stores that relative
-- path with forward slashes. md_product_media and md_product_attachment are
-- soft-deleted join rows, so the underlying file is retained for auditing.
--
-- Forward-only migration. Compensating rollback (the uploaded files live
-- outside the database and are never deleted by this script):
--
--   DROP TABLE md_product_attachment;
--   DROP TABLE md_product_media;
--   DROP TABLE sys_file;

CREATE TABLE sys_file (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  original_name VARCHAR(255) NOT NULL,
  content_type  VARCHAR(128) NOT NULL,
  size_bytes    BIGINT       NOT NULL,
  sha256        CHAR(64)     NOT NULL,
  storage_key   VARCHAR(500) NOT NULL,
  created_by    BIGINT       NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at    DATETIME(3)  NULL,
  PRIMARY KEY (id),
  KEY idx_file_tenant (tenant_id, created_at),
  KEY idx_file_tenant_sha (tenant_id, sha256)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_product_media (
  id          BIGINT       NOT NULL,
  tenant_id   BIGINT       NOT NULL,
  product_id  BIGINT       NOT NULL,
  file_id     BIGINT       NOT NULL,
  media_type  VARCHAR(16)  NOT NULL COMMENT 'IMAGE / VIDEO',
  title       VARCHAR(128) NULL,
  sort_order  INT          NOT NULL DEFAULT 0,
  is_primary  TINYINT(1)   NOT NULL DEFAULT 0,
  created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at  DATETIME(3)  NULL,
  PRIMARY KEY (id),
  KEY idx_media_product (tenant_id, product_id, sort_order),
  KEY idx_media_file (tenant_id, file_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE md_product_attachment (
  id          BIGINT       NOT NULL,
  tenant_id   BIGINT       NOT NULL,
  product_id  BIGINT       NOT NULL,
  file_id     BIGINT       NOT NULL,
  title       VARCHAR(128) NOT NULL,
  remark      VARCHAR(500) NULL,
  created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at  DATETIME(3)  NULL,
  PRIMARY KEY (id),
  KEY idx_attachment_product (tenant_id, product_id),
  KEY idx_attachment_file (tenant_id, file_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
