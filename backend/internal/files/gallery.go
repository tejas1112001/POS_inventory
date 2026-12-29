package files

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// MaxProductImages is how many pictures one product can have, the main one
// included.
const MaxProductImages = 5

const galleryField = "images"

// Gallery is a change to a product's pictures: the whole list as it should
// be, main picture first. Use it like Change: Prepare outside the
// transaction, Apply inside, Done after.
type Gallery struct {
	svc      *Service
	tenantID string
	items    []galleryItem
	released int64 // bytes freed by the pictures left out
}

// galleryItem is a picture the product has already (keep) or a new one.
type galleryItem struct {
	keep uuid.UUID
	ch   *Change
}

// PrepareGallery reads the wanted list. Each entry is the URL of a picture
// the product has, the URL of an upload (POST /api/files) or a data URI.
func (s *Service) PrepareGallery(ctx context.Context, t tenancy.Tenant, want []string, current []uuid.UUID) (g *Gallery, err error) {
	if len(want) > MaxProductImages {
		return nil, apperr.Validation(map[string]string{galleryField: fmt.Sprintf("A product can have at most %d pictures.", MaxProductImages)})
	}
	seen := map[uuid.UUID]bool{}
	for _, v := range want {
		if v == "" {
			return nil, apperr.Validation(map[string]string{galleryField: "a picture is empty"})
		}
		if id, ok := parseFileURL(v, ""); ok {
			if seen[id] {
				return nil, apperr.Validation(map[string]string{galleryField: "The same picture is in the list twice."})
			}
			seen[id] = true
		}
	}
	g = &Gallery{svc: s, tenantID: t.ID}
	defer func() {
		if err != nil {
			g.Done(ctx, err) // uploads made before the one that failed
		}
	}()
	for _, v := range want {
		if id, ok := parseFileURL(v, ""); ok && slices.Contains(current, id) {
			g.items = append(g.items, galleryItem{keep: id})
			continue
		}
		ch, err := s.Prepare(ctx, t, galleryField, &v, nil, PurposeProductImage)
		if err != nil {
			return g, err
		}
		ch.field = galleryField
		g.items = append(g.items, galleryItem{ch: ch})
	}
	return g, nil
}

// Apply records the new pictures, soft-deletes the files left out of
// current (read under the product's row lock) and returns the file IDs in
// order.
func (g *Gallery) Apply(ctx context.Context, tx tenancy.TenantTx, current []uuid.UUID, userID int64) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(g.items))
	for _, it := range g.items {
		if it.ch == nil {
			if !slices.Contains(current, it.keep) {
				return nil, apperr.Conflict(apperr.CodeConflict, "Someone else changed this product's pictures. Open it again and retry.")
			}
			out = append(out, it.keep)
			continue
		}
		id, err := it.ch.Apply(ctx, tx, nil, userID)
		if err != nil {
			return nil, err
		}
		out = append(out, *id)
	}
	g.released = 0
	for _, id := range current {
		if slices.Contains(out, id) {
			continue
		}
		size, err := release(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		g.released += size
	}
	return out, nil
}

// Done finishes the change after the transaction (see Change.Done).
func (g *Gallery) Done(ctx context.Context, txErr error) {
	if g == nil {
		return
	}
	for _, it := range g.items {
		it.ch.Done(ctx, txErr)
	}
	if txErr == nil && g.released > 0 {
		if err := g.svc.plans.AddStorage(context.WithoutCancel(ctx), g.tenantID, -g.released); err != nil {
			g.svc.log.WarnContext(ctx, "storage usage not updated", slog.Any("err", err))
		}
	}
}

// ---------------------------------------------------------- unused uploads

const (
	qStaleUploads = `SELECT f.id FROM files f
		WHERE f.purpose = 'product_image' AND f.deleted_at IS NULL AND f.created_at < $1
			AND NOT EXISTS (SELECT 1 FROM products p WHERE p.image_file_id = f.id)
			AND NOT EXISTS (SELECT 1 FROM product_images i WHERE i.file_id = f.id)
		ORDER BY f.created_at LIMIT 200`
	qLockUpload   = `SELECT storage_key, size_bytes FROM files WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`
	qDeleteUpload = `DELETE FROM files WHERE id = $1`
)

// SweepUnattached removes product pictures that were uploaded before a time
// and never saved with a product (the form was closed, or saving failed),
// and gives their storage back.
func (s *Service) SweepUnattached(ctx context.Context, t tenancy.Tenant, before time.Time) (int64, error) {
	var ids []uuid.UUID
	err := s.sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.TenantTx) error {
		rows, err := tx.Query(ctx, qStaleUploads, before)
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return 0, err
	}
	var n int64
	for _, id := range ids {
		var key string
		var size int64
		var used bool
		err := s.sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.TenantTx) error {
			// Lock first, then look: a product may be taking it right now
			// (Change.Apply locks the same row).
			if err := tx.QueryRow(ctx, qLockUpload, id).Scan(&key, &size); err != nil {
				return err
			}
			var err error
			if used, err = fileInUse(ctx, tx, id); err != nil || used {
				return err
			}
			_, err = tx.Exec(ctx, qDeleteUpload, id)
			return err
		})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && used) {
			continue
		}
		if err != nil {
			return n, err
		}
		n++
		if err := s.store.Delete(ctx, key); err != nil {
			s.log.WarnContext(ctx, "unused upload not deleted from storage", slog.String("key", key), slog.Any("err", err))
		}
		if err := s.plans.AddStorage(ctx, t.ID, -size); err != nil {
			return n, err
		}
	}
	return n, nil
}
