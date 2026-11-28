-- +goose Up
-- Enforce one ACTIVE BOM version per tenant/product at the database level.
-- Generated column is NULL for non-active rows, so the unique key only
-- constrains ACTIVE rows.
--
-- Normalize any pre-existing duplicate ACTIVE rows first (keep the newest).
UPDATE mfg_bom b
JOIN (
  SELECT tenant_id, product_id, MAX(id) AS keep_id
  FROM mfg_bom
  WHERE status = 'ACTIVE' AND deleted_at IS NULL
  GROUP BY tenant_id, product_id
  HAVING COUNT(*) > 1
) d
  ON d.tenant_id = b.tenant_id AND d.product_id = b.product_id
SET b.status = 'INACTIVE', b.version_no = b.version_no + 1
WHERE b.status = 'ACTIVE' AND b.id <> d.keep_id;

ALTER TABLE mfg_bom
  ADD COLUMN active_product_id BIGINT
    GENERATED ALWAYS AS (CASE WHEN status = 'ACTIVE' THEN product_id ELSE NULL END) STORED,
  ADD UNIQUE KEY uk_bom_active (tenant_id, active_product_id);

-- Forward-only. Compensating rollback:
--   ALTER TABLE mfg_bom DROP INDEX uk_bom_active, DROP COLUMN active_product_id;
