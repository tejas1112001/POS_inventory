-- Up to 5 pictures per product. products.image_file_id stays the main
-- picture (every list, report and the checkout read it); product_images
-- holds the others in the order they are shown, from position 1. Nothing is
-- copied: a product of today simply has no other pictures.
--
-- Product pictures are now stored as WebP.

-- +goose Up
ALTER TABLE files DROP CONSTRAINT files_content_type_check,
  ADD CONSTRAINT files_content_type_check CHECK (content_type IN ('image/png','image/jpeg','image/webp','application/pdf','application/octet-stream'));
CREATE TABLE product_images (
  product_id bigint NOT NULL REFERENCES products(id),
  position smallint NOT NULL CHECK (position BETWEEN 1 AND 4),
  file_id uuid NOT NULL UNIQUE REFERENCES files(id),
  PRIMARY KEY (product_id, position)
);

-- +goose Down
-- The other pictures are lost; their files are marked deleted.
UPDATE files SET deleted_at = now() WHERE deleted_at IS NULL AND id IN (SELECT file_id FROM product_images);
DROP TABLE product_images;
ALTER TABLE files DROP CONSTRAINT files_content_type_check,
  ADD CONSTRAINT files_content_type_check CHECK (content_type IN ('image/png','image/jpeg','application/pdf','application/octet-stream')) NOT VALID;
