-- +goose Up
-- M1: md_partner needs an explicit enabled flag (docs/03 §4 predates it).
-- Forward-only migration; rollback is a compensating ALTER TABLE DROP COLUMN.

ALTER TABLE md_partner
  ADD COLUMN enabled TINYINT(1) NOT NULL DEFAULT 1 AFTER partner_type;
