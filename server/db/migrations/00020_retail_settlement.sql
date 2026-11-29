-- +goose Up
-- Retail settlement: link a retail counter document to the finance account it
-- was settled into, and link the auto-created fin_payment back to its source
-- document. A retail sale/return is paid at the counter, so approving it must
-- move cash into (sale) or out of (return) a real account and appear in the
-- account/general ledger atomically with the stock posting.
--
-- Forward-only migration. Compensating rollback (payment rows created by retail
-- settlement stay in fin_payment; export/delete them separately if a downgrade
-- must remove their ledger effect):
--
--   ALTER TABLE fin_payment
--     DROP KEY idx_payment_source,
--     DROP COLUMN source_doc_type,
--     DROP COLUMN source_doc_id;
--   ALTER TABLE biz_document
--     DROP KEY idx_doc_fin_account,
--     DROP COLUMN fin_account_id;

ALTER TABLE biz_document
  ADD COLUMN fin_account_id BIGINT NULL AFTER handler_id,
  ADD KEY idx_doc_fin_account (tenant_id, fin_account_id);

ALTER TABLE fin_payment
  ADD COLUMN source_doc_id BIGINT NULL AFTER target_account_id,
  ADD COLUMN source_doc_type VARCHAR(32) NULL AFTER source_doc_id,
  ADD KEY idx_payment_source (tenant_id, source_doc_id, source_doc_type);
