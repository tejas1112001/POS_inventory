-- The website's partner types changed (students, working professionals and
-- freelancers are new). The list is validated in the code
-- (internal/partners, PartnerTypes); as in 00016 the database keeps a
-- format check under the same name. Existing rows are not changed.

-- +goose Up
ALTER TABLE platform.partners DROP CONSTRAINT partners_partner_type_check,
  ADD CONSTRAINT partners_partner_type_check CHECK (partner_type ~ '^[a-z][a-z0-9_]{0,39}$');

-- +goose Down
-- Fails if a value outside the old list has been written since.
ALTER TABLE platform.partners DROP CONSTRAINT partners_partner_type_check,
  ADD CONSTRAINT partners_partner_type_check CHECK (partner_type IN ('individual','agency','consultant','accountant','it_reseller','distributor','other'));
