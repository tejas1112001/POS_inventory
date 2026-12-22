-- The product's manufacturer (the maker's name, such as a drug company).
-- The Add Product form always asked for it but had nowhere to keep it.
-- Existing products get none (null).

-- +goose Up
ALTER TABLE products
  ADD COLUMN manufacturer text CONSTRAINT products_manufacturer_check CHECK (length(manufacturer) <= 200);

-- +goose Down
ALTER TABLE products DROP COLUMN manufacturer;
