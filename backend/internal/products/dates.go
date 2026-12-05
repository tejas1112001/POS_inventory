package products

import (
	"context"
	"fmt"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Date rules for a variant's manufacturing and expiry dates, against the
// shop's today (its time zone). validateVariant checks their order.
//   - A manufacturing date may not be in the future.
//   - A new product may not be saved already expired (an expiry date
//     before today). An edit may keep or set a past expiry date (the
//     form warns): old stock must stay correctable.
//
// On an edit only dates that changed are checked, so screens that send
// the product back as it is never fail on dates saved before these rules.

const (
	qShopToday       = `SELECT to_char(` + sqlShopToday + `, 'YYYY-MM-DD')`
	qVariantDatesNow = `SELECT id, coalesce(to_char(manufactured_date, 'YYYY-MM-DD'), '') FROM product_variants
		WHERE product_id = $1 AND deleted_at IS NULL`
)

// checkDates applies the rules; productID is 0 for a new product.
func checkDates(ctx context.Context, tx tenancy.TenantTx, c clean, productID int64) error {
	has := false
	for _, v := range c.variants {
		if v.expiry != nil || v.manufactured != nil {
			has = true
			break
		}
	}
	if !has {
		return nil
	}
	var today string
	if err := tx.QueryRow(ctx, qShopToday).Scan(&today); err != nil {
		return err
	}
	saved := map[int64]string{} // variant id → stored manufacturing date
	if productID > 0 {
		rows, err := tx.Query(ctx, qVariantDatesNow, productID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var mfg string
			if err := rows.Scan(&id, &mfg); err != nil {
				rows.Close()
				return err
			}
			saved[id] = mfg
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	f := fieldErrs{}
	for i, v := range c.variants {
		prefix := fmt.Sprintf("variants[%d]", i)
		// Dates are YYYY-MM-DD, so text order is date order.
		if m := v.manufactured; m != nil && *m > today {
			if old, ok := saved[v.id]; !ok || old != *m {
				f.add(prefix+".manufacturedDate", "The manufacturing date cannot be in the future.")
			}
		}
		if e := v.expiry; e != nil && *e < today && productID == 0 {
			f.add(prefix+".expiryDate", "The expiry date has already passed. A new product cannot be added expired.")
		}
	}
	return f.err()
}

const qVariantsNoBarcode = `SELECT id FROM product_variants WHERE product_id = $1 AND deleted_at IS NULL
	AND coalesce(item_barcode, '') = '' ORDER BY id`

// generateMissingBarcodes is the add form's "Generate" barcode: every
// variant of the new product without a barcode gets the next in-store
// EAN-13 (GenerateBarcodes refuses when the Barcode labels module is off).
func generateMissingBarcodes(ctx context.Context, tx tenancy.TenantTx, productID, userID int64) error {
	if GenerateBarcodes == nil {
		return apperr.Invalid("generateBarcode", "Barcode generation needs the Barcode labels module.")
	}
	rows, err := tx.Query(ctx, qVariantsNoBarcode, productID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	return GenerateBarcodes(ctx, tx, ids, userID)
}
