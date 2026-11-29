-- +goose Up
-- Long-form product detail note shown on product detail pages.
--
-- Forward-only migration. Compensating rollback:
--
--   ALTER TABLE md_product DROP COLUMN detail_note;

ALTER TABLE md_product
  ADD COLUMN detail_note TEXT NULL AFTER spec;
