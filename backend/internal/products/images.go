package products

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/files"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// A product's pictures (00052): products.image_file_id is the main picture,
// product_images the others in order. A product with others always has a
// main picture.

const (
	qOtherImages  = `SELECT file_id FROM product_images WHERE product_id = $1 ORDER BY position`
	qLoadImages   = `SELECT product_id, file_id FROM product_images WHERE product_id = ANY($1) ORDER BY product_id, position`
	qClearImages  = `DELETE FROM product_images WHERE product_id = $1`
	qInsertImages = `INSERT INTO product_images (product_id, position, file_id)
		SELECT $1, u.n, u.id FROM unnest($2::text[]::uuid[]) WITH ORDINALITY AS u(id, n)`
)

// imageIDs lists a product's pictures: main, then the others.
func imageIDs(ctx context.Context, tx tenancy.TenantTx, productID int64, primary *uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, qOtherImages, productID)
	if err != nil {
		return nil, err
	}
	others, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || primary == nil {
		return others, err
	}
	return append([]uuid.UUID{*primary}, others...), nil
}

// setOtherImages replaces the pictures after the main one.
func setOtherImages(ctx context.Context, tx tenancy.TenantTx, productID int64, ids []uuid.UUID) error {
	if _, err := tx.Exec(ctx, qClearImages, productID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	text := make([]string, len(ids)) // pgx sends uuid.UUID slices only for known types
	for i, id := range ids {
		text[i] = id.String()
	}
	_, err := tx.Exec(ctx, qInsertImages, productID, text)
	return err
}

// split separates the main picture from the others.
func split(ids []uuid.UUID) (*uuid.UUID, []uuid.UUID) {
	if len(ids) == 0 {
		return nil, nil
	}
	return &ids[0], ids[1:]
}

// pictures is what a create or update asks for: the whole list (images), or
// only the main picture (image: older clients, the import and the seed).
type pictures struct {
	one *files.Change
	all *files.Gallery
}

func (a *API) preparePictures(ctx context.Context, t tenancy.Tenant, in productIn, current []uuid.UUID) (pictures, error) {
	if in.Images != nil {
		g, err := a.d.Files.PrepareGallery(ctx, t, *in.Images, current)
		return pictures{all: g}, err
	}
	main, _ := split(current)
	ch, err := a.d.Files.Prepare(ctx, t, "image", in.Image, main, files.PurposeProductImage)
	return pictures{one: ch}, err
}

// apply returns the product's pictures after the change, main first.
// current was read under the product's row lock.
func (p pictures) apply(ctx context.Context, tx tenancy.TenantTx, current []uuid.UUID, userID int64) ([]uuid.UUID, error) {
	if p.all != nil {
		return p.all.Apply(ctx, tx, current, userID)
	}
	if p.one.Keep() {
		return current, nil
	}
	main, others := split(current)
	next, err := p.one.Apply(ctx, tx, main, userID)
	if err != nil {
		return nil, err
	}
	if next == nil { // main picture removed: the next one takes its place
		return others, nil
	}
	return append([]uuid.UUID{*next}, others...), nil
}

func (p pictures) done(ctx context.Context, txErr error) {
	p.one.Done(ctx, txErr)
	p.all.Done(ctx, txErr)
}

// loadImages fills the picture URLs of the loaded products.
func loadImages(ctx context.Context, tx tenancy.TenantTx, ids []int64, byID map[int64]*ProductJSON) error {
	rows, err := tx.Query(ctx, qLoadImages, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var id uuid.UUID
		if err := rows.Scan(&pid, &id); err != nil {
			return err
		}
		if p := byID[pid]; p != nil {
			p.Images = append(p.Images, *imageURL(&id, p.anyPublished))
		}
	}
	return rows.Err()
}
