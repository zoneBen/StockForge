-- +goose Up
-- M2-B finance query indexes (docs/03 §6, docs/01 财务管理).
-- fin_account, fin_payment and fin_payment_allocation already exist in 00001;
-- this migration only adds lookup paths used by receipts/payments, AR/AP and
-- the account ledger. No column semantics change.
--
-- Forward-only migration (docs/09 §6). Compensating rollback:
--   ALTER TABLE biz_document DROP KEY idx_doc_arap;
--   ALTER TABLE fin_payment_allocation DROP KEY idx_alloc_payment_bill;
--   ALTER TABLE fin_payment DROP KEY idx_payment_filter;

ALTER TABLE fin_payment
  ADD KEY idx_payment_filter (tenant_id, payment_type, status, doc_date);

ALTER TABLE fin_payment_allocation
  ADD KEY idx_alloc_payment_bill (tenant_id, payment_id, bill_id);

ALTER TABLE biz_document
  ADD KEY idx_doc_arap (tenant_id, doc_type, status, doc_date, partner_id);
