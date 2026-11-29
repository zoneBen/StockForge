-- +goose Up
-- Named company image assets for print templates and other documents.
--
-- Each row points at an uploaded image in sys_file and exposes a stable,
-- lowercase code that templates reference as `company.asset.<code>`. The
-- tenant-scoped code is unique even after a soft delete so an old template can
-- never silently resolve to a different image that reused the code.
--
-- Forward-only migration. Compensating rollback (the uploaded files live
-- outside the database and are never deleted by this script):
--
--   DROP TABLE sys_company_asset;

CREATE TABLE sys_company_asset (
  id         BIGINT      NOT NULL,
  tenant_id  BIGINT      NOT NULL,
  code       VARCHAR(32) NOT NULL COMMENT 'lowercase letters, digits and underscore',
  name       VARCHAR(64) NOT NULL,
  file_id    BIGINT      NOT NULL,
  sort_order INT         NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_company_asset_code (tenant_id, code),
  KEY idx_company_asset_order (tenant_id, sort_order, id),
  KEY idx_company_asset_file (tenant_id, file_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
