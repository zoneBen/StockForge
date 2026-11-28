-- +goose Up
-- M4-C: customer-specific prices. One row per partner/product/SKU/tier; the
-- resolution query picks the highest min_qty <= requested quantity whose
-- validity window contains the document date.

CREATE TABLE md_partner_price (
  id            BIGINT        NOT NULL,
  tenant_id     BIGINT        NOT NULL,
  partner_id    BIGINT        NOT NULL,
  product_id    BIGINT        NOT NULL,
  sku_id        BIGINT        NOT NULL DEFAULT 0,
  min_qty       DECIMAL(18,6) NOT NULL DEFAULT 0,
  price         DECIMAL(18,6) NOT NULL,
  valid_from    DATE          NULL,
  valid_to      DATE          NULL,
  enabled       TINYINT(1)    NOT NULL DEFAULT 1,
  created_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at    DATETIME(3)   NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_partner_price (tenant_id, partner_id, product_id, sku_id, min_qty)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
