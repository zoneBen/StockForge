-- +goose Up
-- Document people fields and inventory lot/source traceability (v1.12.0).
--
-- biz_document gains salesperson_id / handler_id (operator stays created_by and
-- approver stays approved_by). inv_stock_lot records one remaining quantity per
-- inbound event (or one opening snapshot per stock key). inv_lot_consumption
-- records which inbound lot each outbound line consumed, so a sale can be traced
-- back to its purchase receipt. These tables have no foreign keys: existing
-- integration tests delete documents and ledger rows directly, and the trace
-- chain is joined by logical ids only.
--
-- The opening snapshot creates one OPENING lot per current positive balance so
-- the invariant SUM(inv_stock_lot.remaining_qty) = inv_stock_balance.quantity
-- holds immediately after the upgrade. Opening lots have no batch number and no
-- source document; batch-managed products must adjust/stocktake before they can
-- issue old stock under a batch.
--
-- Before deploying, verify there are no negative balances:
--
--   SELECT COUNT(*) FROM inv_stock_balance WHERE quantity < 0;
--
-- After deploying, verify the invariant:
--
--   SELECT COUNT(*) FROM (
--     SELECT b.tenant_id, b.product_id, b.sku_id, b.warehouse_id,
--            b.quantity,
--            COALESCE((SELECT SUM(l.remaining_qty) FROM inv_stock_lot l
--                       WHERE l.tenant_id = b.tenant_id
--                         AND l.product_id = b.product_id
--                         AND l.sku_id = b.sku_id
--                         AND l.warehouse_id = b.warehouse_id), 0) AS lot_qty
--     FROM inv_stock_balance b
--   ) x WHERE x.quantity <> x.lot_qty;
--
-- Forward-only migration. Compensating rollback (this destroys all lot/source
-- history, so export the two tables first):
--
--   DELETE FROM inv_stock_lot WHERE origin_type = 'OPENING';
--   DROP TABLE inv_lot_consumption;
--   DROP TABLE inv_stock_lot;
--   ALTER TABLE inv_stock_ledger
--     DROP KEY idx_ledger_reversal,
--     DROP KEY idx_ledger_fifo,
--     DROP COLUMN reversal_of_id;
--   ALTER TABLE biz_document
--     DROP KEY idx_doc_salesperson,
--     DROP KEY idx_doc_handler,
--     DROP COLUMN handler_id,
--     DROP COLUMN salesperson_id;

ALTER TABLE biz_document
  ADD COLUMN salesperson_id BIGINT NULL AFTER approved_at,
  ADD COLUMN handler_id     BIGINT NULL AFTER salesperson_id,
  ADD KEY idx_doc_salesperson (tenant_id, salesperson_id),
  ADD KEY idx_doc_handler     (tenant_id, handler_id);

ALTER TABLE inv_stock_ledger
  ADD COLUMN reversal_of_id BIGINT NULL AFTER posting_id,
  ADD KEY idx_ledger_reversal (tenant_id, reversal_of_id),
  ADD KEY idx_ledger_fifo     (tenant_id, product_id, direction, occurred_at);

CREATE TABLE inv_stock_lot (
  id                 BIGINT        NOT NULL,
  tenant_id          BIGINT        NOT NULL,
  product_id         BIGINT        NOT NULL,
  sku_id             BIGINT        NOT NULL DEFAULT 0,
  warehouse_id       BIGINT        NOT NULL,
  batch_no           VARCHAR(64)   NOT NULL DEFAULT '',
  received_qty       DECIMAL(18,6) NOT NULL,
  remaining_qty      DECIMAL(18,6) NOT NULL,
  unit_cost          DECIMAL(18,6) NOT NULL DEFAULT 0,
  in_ledger_id       BIGINT        NULL COMMENT 'inbound ledger row that created the lot (NULL for OPENING)',
  in_document_id     BIGINT        NULL,
  in_document_line_id BIGINT       NULL,
  origin_lot_id      BIGINT        NULL COMMENT 'source lot for transfer inbound / reversal restore',
  origin_type        VARCHAR(32)   NOT NULL DEFAULT 'RECEIPT'
    COMMENT 'OPENING / doc type / TRANSFER / ADJUSTMENT_GAIN / REVERSAL_RESTORE',
  created_at         DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_lot_fifo (tenant_id, product_id, sku_id, warehouse_id, batch_no, created_at, id),
  KEY idx_lot_in_ledger (tenant_id, in_ledger_id),
  KEY idx_lot_in_doc (tenant_id, in_document_id, in_document_line_id),
  KEY idx_lot_origin (tenant_id, origin_lot_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE inv_lot_consumption (
  id                  BIGINT        NOT NULL,
  tenant_id           BIGINT        NOT NULL,
  lot_id              BIGINT        NOT NULL,
  out_ledger_id       BIGINT        NOT NULL,
  in_ledger_id        BIGINT        NULL COMMENT 'inbound ledger of the consumed lot',
  quantity            DECIMAL(18,6) NOT NULL,
  source_unit_cost    DECIMAL(18,6) NOT NULL DEFAULT 0,
  source_amount       DECIMAL(18,4) NOT NULL DEFAULT 0,
  allocated_unit_cost DECIMAL(18,6) NOT NULL DEFAULT 0,
  allocated_amount    DECIMAL(18,4) NOT NULL DEFAULT 0,
  out_document_id     BIGINT        NOT NULL,
  out_document_line_id BIGINT       NOT NULL,
  in_document_id      BIGINT        NULL,
  in_document_line_id BIGINT        NULL,
  reversed_at         DATETIME(3)   NULL,
  created_at          DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_consumption_out_ledger (tenant_id, out_ledger_id),
  KEY idx_consumption_out_doc (tenant_id, out_document_id, out_document_line_id),
  KEY idx_consumption_in_doc (tenant_id, in_document_id, in_document_line_id),
  KEY idx_consumption_lot (tenant_id, lot_id, reversed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT INTO inv_stock_lot
    (id, tenant_id, product_id, sku_id, warehouse_id, batch_no,
     received_qty, remaining_qty, unit_cost, in_ledger_id,
     in_document_id, in_document_line_id, origin_lot_id, origin_type)
SELECT -CAST(ROW_NUMBER() OVER (
           ORDER BY b.tenant_id, b.product_id, b.sku_id, b.warehouse_id
       ) AS SIGNED),
       b.tenant_id, b.product_id, b.sku_id, b.warehouse_id, '',
       b.quantity, b.quantity, b.avg_cost, NULL,
       NULL, NULL, NULL, 'OPENING'
FROM inv_stock_balance b
WHERE b.quantity > 0;
