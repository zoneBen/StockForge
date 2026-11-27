-- +goose Up
-- M2-A: document fulfillment/return/count tracking and order fulfillment state.
-- Forward-only migration (docs/09 §6). Rollback is a compensating script, not a
-- goose Down migration:
--
--   ALTER TABLE biz_document_line
--     DROP COLUMN fulfilled_quantity,
--     DROP COLUMN returned_quantity,
--     DROP COLUMN counted_quantity;
--   ALTER TABLE biz_document
--     DROP KEY idx_doc_source_type,
--     DROP KEY idx_doc_type_status,
--     DROP COLUMN fulfillment_status;
--
-- Only run the rollback after taking a backup; dropping the columns discards
-- fulfillment progress recorded by M2 documents.

ALTER TABLE biz_document_line
  ADD COLUMN fulfilled_quantity DECIMAL(18,6) NOT NULL DEFAULT 0
    COMMENT 'base qty fulfilled by downstream delivery' AFTER amount,
  ADD COLUMN returned_quantity DECIMAL(18,6) NOT NULL DEFAULT 0
    COMMENT 'base qty returned by downstream return' AFTER fulfilled_quantity,
  ADD COLUMN counted_quantity DECIMAL(18,6) NULL
    COMMENT 'stocktake counted base qty' AFTER returned_quantity;

ALTER TABLE biz_document
  ADD COLUMN fulfillment_status VARCHAR(16) NOT NULL DEFAULT 'NONE'
    COMMENT 'NONE / PARTIAL / COMPLETE (order types)' AFTER status,
  ADD KEY idx_doc_source_type (tenant_id, source_doc_id, doc_type),
  ADD KEY idx_doc_type_status (tenant_id, doc_type, status);
