-- +goose Up
-- Delivery logistics, proof-of-shipment media and courier master data.
--
-- Forward-only migration. Compensating rollback:
--
--   ALTER TABLE biz_document
--     DROP COLUMN shipping_fee,
--     DROP COLUMN recipient_address,
--     DROP COLUMN recipient_company,
--     DROP COLUMN recipient_phone,
--     DROP COLUMN recipient_name,
--     DROP COLUMN logistics_no,
--     DROP COLUMN logistics_company;
--   DROP TABLE biz_document_media;
--   DROP TABLE md_courier;

CREATE TABLE md_courier (
  id          BIGINT       NOT NULL,
  tenant_id   BIGINT       NOT NULL,
  code        VARCHAR(32)  NOT NULL,
  name        VARCHAR(64)  NOT NULL,
  phone       VARCHAR(32)  NULL,
  enabled     TINYINT(1)   NOT NULL DEFAULT 1,
  created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at  DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_courier_code (tenant_id, code),
  KEY idx_courier_enabled (tenant_id, enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

ALTER TABLE biz_document
  ADD COLUMN logistics_company VARCHAR(64)  NULL AFTER remark,
  ADD COLUMN logistics_no      VARCHAR(64)  NULL AFTER logistics_company,
  ADD COLUMN recipient_name    VARCHAR(64)  NULL AFTER logistics_no,
  ADD COLUMN recipient_phone   VARCHAR(32)  NULL AFTER recipient_name,
  ADD COLUMN recipient_company VARCHAR(128) NULL AFTER recipient_phone,
  ADD COLUMN recipient_address VARCHAR(255) NULL AFTER recipient_company,
  ADD COLUMN shipping_fee      DECIMAL(18,4) NOT NULL DEFAULT 0 AFTER recipient_address;

CREATE TABLE biz_document_media (
  id           BIGINT       NOT NULL,
  tenant_id    BIGINT       NOT NULL,
  document_id  BIGINT       NOT NULL,
  file_id      BIGINT       NOT NULL,
  media_type   VARCHAR(16)  NOT NULL COMMENT 'IMAGE / VIDEO',
  title        VARCHAR(128) NULL,
  sort_order   INT          NOT NULL DEFAULT 0,
  created_at   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at   DATETIME(3)  NULL,
  PRIMARY KEY (id),
  KEY idx_document_media (tenant_id, document_id, sort_order),
  KEY idx_document_media_file (tenant_id, file_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
