-- +goose Up
-- M3: track the cost already posted to completion receipts. Partial receipts
-- allocate material + operation cost, but the accumulated total can change
-- between receipts (extra issues/returns or operation reports). Persisting the
-- posted amount lets the final receipt absorb any remainder so the sum of
-- receipt ledger amounts always equals the work order's final total cost.
-- Forward-only migration; rollback is a compensating ALTER TABLE DROP COLUMN.

ALTER TABLE mfg_work_order
  ADD COLUMN cost_posted DECIMAL(18,4) NOT NULL DEFAULT 0
    COMMENT 'accumulated cost posted to PRODUCTION_RECEIPT documents'
    AFTER receipt_doc_id;
