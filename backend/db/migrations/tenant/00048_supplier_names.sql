-- One supplier per name: "ABC Traders", "abc traders" and " ABC  Traders "
-- are the same supplier. name_key is the name as it is compared (trimmed,
-- runs of spaces as one, lower case).
--
-- Suppliers that already share a name are kept as they are, with their
-- products and purchases: all but the oldest are marked name_repeats, which
-- leaves them out of the unique index. The app clears the mark when such a
-- supplier is given a name of its own. New suppliers are never marked.

-- +goose Up
ALTER TABLE suppliers
  ADD COLUMN name_key text GENERATED ALWAYS AS (lower(btrim(regexp_replace(name, '\s+', ' ', 'g')))) STORED,
  ADD COLUMN name_repeats boolean NOT NULL DEFAULT false;
UPDATE suppliers s SET name_repeats = true
  WHERE s.deleted_at IS NULL
    AND EXISTS (SELECT 1 FROM suppliers o WHERE o.name_key = s.name_key AND o.deleted_at IS NULL AND o.id < s.id);
CREATE UNIQUE INDEX suppliers_name_uq ON suppliers (name_key) WHERE deleted_at IS NULL AND NOT name_repeats;

-- +goose Down
DROP INDEX suppliers_name_uq;
ALTER TABLE suppliers DROP COLUMN name_repeats, DROP COLUMN name_key;
