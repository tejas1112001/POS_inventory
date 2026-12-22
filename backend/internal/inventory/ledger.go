// Package inventory owns stock changes. Every change goes through Move or
// Set, which update inventories conditionally (stock never goes below zero,
// P0-4) and append one stock_movements row (S1).
package inventory

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/qty"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Reasons (stock_movements.reason).
const (
	ReasonOpening     = "opening"
	ReasonSale        = "sale"
	ReasonSaleEdit    = "sale_edit"
	ReasonSaleVoid    = "sale_void"
	ReasonReturn      = "return"
	ReasonPurchase    = "purchase_receive"
	ReasonAdjustment  = "adjustment"
	ReasonManualSet   = "manual_set"
	ReasonProductEdit = "product_edit"
	ReasonImport      = "import"
	ReasonStockCount  = "stock_count" // industry P1 item 7
	// Industry P3 item 4 (DB33): units moved between sellable stock and a
	// batch's quarantine.
	ReasonQuarantine        = "quarantine"
	ReasonQuarantineRelease = "quarantine_release"
	// ReasonWriteOff: units of batches leaving the shop for good (item 5).
	ReasonWriteOff = "write_off"
)

// ErrInsufficient means a decrement would take stock below zero.
var ErrInsufficient = errors.New("inventory: insufficient stock")

// Ref links a movement to its cause (sale 12, purchase 3, ...).
type Ref struct {
	Type string
	ID   int64
}

const (
	qMoveExisting = `UPDATE inventories SET qty = qty + $3, updated_at = now()
		WHERE store_id = $1 AND variant_id = $2 AND qty + $3 >= 0 RETURNING qty`
	qMoveInsert = `INSERT INTO inventories (store_id, variant_id, qty) VALUES ($1, $2, $3)
		ON CONFLICT (store_id, variant_id) DO UPDATE SET qty = inventories.qty + EXCLUDED.qty, updated_at = now()
		RETURNING qty`
	qLedger = `INSERT INTO stock_movements (store_id, variant_id, delta, qty_after, reason, ref_type, ref_id, user_id)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, 0), NULLIF($8, 0))`
	qLockQty = `SELECT qty FROM inventories WHERE store_id = $1 AND variant_id = $2 FOR UPDATE`
	// qMoveAndLedger is qMoveExisting and qLedger in one statement (for
	// batches): no row is moved or recorded when stock would go below zero
	// or the row does not exist.
	qMoveAndLedger = `WITH m AS (UPDATE inventories SET qty = qty + $3, updated_at = now()
			WHERE store_id = $1 AND variant_id = $2 AND qty + $3 >= 0 RETURNING qty)
		INSERT INTO stock_movements (store_id, variant_id, delta, qty_after, reason, ref_type, ref_id, user_id)
		SELECT $1, $2, $3, m.qty, $4, NULLIF($5, ''), NULLIF($6, 0), NULLIF($7, 0) FROM m
		RETURNING qty_after`
)

// Move adds delta (negative to remove) and records the movement. A
// decrement that would go below zero returns ErrInsufficient and changes
// nothing. Callers that move several items lock them in variant order first
// (see LockRows) so concurrent sales cannot deadlock.
func Move(ctx context.Context, tx tenancy.TenantTx, storeID, variantID int64, delta qty.Q, reason string, ref Ref, userID int64) (qty.Q, error) {
	after, err := moveStock(ctx, tx, storeID, variantID, delta, reason, ref, userID)
	if err != nil || delta.IsZero() {
		return after, err
	}
	k := Key{Store: storeID, Variant: variantID}
	return after, follow(ctx, tx, []Key{k}, map[Key]qty.Q{k: delta}, nil, reason, ref, userID)
}

// moveStock is Move without the batches.
func moveStock(ctx context.Context, tx tenancy.TenantTx, storeID, variantID int64, delta qty.Q, reason string, ref Ref, userID int64) (qty.Q, error) {
	if delta.IsZero() {
		var q qty.Q
		err := tx.QueryRow(ctx, `SELECT coalesce((SELECT qty FROM inventories WHERE store_id = $1 AND variant_id = $2), 0)`, storeID, variantID).Scan(&q)
		return q, err
	}
	var after qty.Q
	err := tx.QueryRow(ctx, qMoveExisting, storeID, variantID, delta).Scan(&after)
	if errors.Is(err, pgx.ErrNoRows) {
		if delta.IsNegative() {
			return qty.Zero, ErrInsufficient
		}
		err = tx.QueryRow(ctx, qMoveInsert, storeID, variantID, delta).Scan(&after)
	}
	if err != nil {
		return qty.Zero, err
	}
	_, err = tx.Exec(ctx, qLedger, storeID, variantID, delta, after, reason, ref.Type, ref.ID, userID)
	return after, err
}

// SetAlert changes only the low-stock alert of a (store, variant) and
// leaves the stock as it is (no ledger row: nothing moved). A store
// without a stock row gets one at 0.
func SetAlert(ctx context.Context, tx tenancy.TenantTx, storeID, variantID int64, alert qty.Q) error {
	if alert.IsNegative() {
		return errors.New("inventory: negative alert")
	}
	_, err := tx.Exec(ctx, `INSERT INTO inventories (store_id, variant_id, qty, quantity_alert) VALUES ($1, $2, 0, $3)
		ON CONFLICT (store_id, variant_id) DO UPDATE SET quantity_alert = EXCLUDED.quantity_alert, updated_at = now()
		WHERE inventories.quantity_alert IS DISTINCT FROM EXCLUDED.quantity_alert`, storeID, variantID, alert)
	return err
}

// Set makes qty an absolute value (manual set, product edit) and records
// the difference. qty must be >= 0.
func Set(ctx context.Context, tx tenancy.TenantTx, storeID, variantID int64, q, alert qty.Q, reason string, ref Ref, userID int64) (int64, error) {
	if q.IsNegative() || alert.IsNegative() {
		return 0, errors.New("inventory: negative quantity")
	}
	var before qty.Q
	err := tx.QueryRow(ctx, qLockQty, storeID, variantID).Scan(&before)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO inventories (store_id, variant_id, qty, quantity_alert) VALUES ($1, $2, $3, $4)
		ON CONFLICT (store_id, variant_id) DO UPDATE SET qty = EXCLUDED.qty, quantity_alert = EXCLUDED.quantity_alert, updated_at = now()
		RETURNING id`, storeID, variantID, q, alert).Scan(&id); err != nil {
		return 0, err
	}
	if delta := q.Sub(before); !delta.IsZero() {
		if _, err := tx.Exec(ctx, qLedger, storeID, variantID, delta, q, reason, ref.Type, ref.ID, userID); err != nil {
			return 0, err
		}
		k := Key{Store: storeID, Variant: variantID}
		if err := follow(ctx, tx, []Key{k}, map[Key]qty.Q{k: delta}, nil, reason, ref, userID); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// Item is one (store, variant) pair.
type Item struct {
	StoreID   int64
	VariantID int64
}

// LockRows locks inventory rows of one store in variant_id order and returns
// current quantities (missing rows = 0). Deterministic order prevents
// deadlocks between concurrent checkouts (PHASE1_DESIGN §4.4).
func LockRows(ctx context.Context, tx tenancy.TenantTx, storeID int64, variantIDs []int64) (map[int64]qty.Q, error) {
	rows, err := tx.Query(ctx, `SELECT variant_id, qty FROM inventories
		WHERE store_id = $1 AND variant_id = ANY($2) ORDER BY variant_id FOR UPDATE`, storeID, variantIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]qty.Q, len(variantIDs))
	for _, v := range variantIDs {
		out[v] = qty.Zero
	}
	for rows.Next() {
		var v int64
		var q qty.Q
		if err := rows.Scan(&v, &q); err != nil {
			return nil, err
		}
		out[v] = q
	}
	return out, rows.Err()
}

// Mismatch is a ledger/stock disagreement found by Reconcile.
type Mismatch struct {
	StoreID, VariantID int64
	Qty, LedgerSum     qty.Q
	// Industry P3 item 1: "" for the stock ledger; "batch_total" when a
	// tracked product's stock differs from its batches' sum (LedgerSum is
	// the batch sum); "batch_ledger" when a batch's stock differs from its
	// movements (BatchID set).
	Kind    string
	BatchID int64
}

// Reconcile compares every inventory row with the sum of its movements
// (the nightly S1 check), and tracked products' batches with their stock
// and their own ledger (industry P3 §1.4).
func Reconcile(ctx context.Context, tx tenancy.TenantTx) ([]Mismatch, error) {
	out, err := reconcileStock(ctx, tx)
	if err != nil {
		return nil, err
	}
	b, err := reconcileBatches(ctx, tx)
	return append(out, b...), err
}

// reconcileBatches: for tracked products (module on), stock = batch sum;
// for every batch row, stock = sum of its movements (stock bucket), and
// quarantine = sum of its quarantine movements.
func reconcileBatches(ctx context.Context, tx tenancy.TenantTx) ([]Mismatch, error) {
	rows, err := tx.Query(ctx, `SELECT i.store_id, i.variant_id, i.qty, coalesce(bs.total, 0), 'batch_total', 0::bigint
		FROM inventories i
		JOIN product_variants v ON v.id = i.variant_id
		JOIN products p ON p.id = v.product_id AND p.tracks_batches
		LEFT JOIN (SELECT s.store_id, b.variant_id, sum(s.qty) AS total FROM batch_stock s JOIN batches b ON b.id = s.batch_id
		           GROUP BY s.store_id, b.variant_id) bs ON bs.store_id = i.store_id AND bs.variant_id = i.variant_id
		WHERE EXISTS (SELECT 1 FROM settings WHERE id = 1 AND 'batch_expiry' = ANY(modules)) AND i.qty <> coalesce(bs.total, 0)
		UNION ALL
		SELECT s.store_id, b.variant_id, s.qty, coalesce(m.total, 0), 'batch_ledger', s.batch_id
		FROM batch_stock s JOIN batches b ON b.id = s.batch_id
		LEFT JOIN (SELECT store_id, batch_id, sum(delta) AS total FROM batch_movements WHERE bucket = 'stock'
		           GROUP BY store_id, batch_id) m ON m.store_id = s.store_id AND m.batch_id = s.batch_id
		WHERE s.qty <> coalesce(m.total, 0)
		UNION ALL
		SELECT s.store_id, b.variant_id, s.quarantined_qty, coalesce(m.total, 0), 'batch_quarantine', s.batch_id
		FROM batch_stock s JOIN batches b ON b.id = s.batch_id
		LEFT JOIN (SELECT store_id, batch_id, sum(delta) AS total FROM batch_movements WHERE bucket = 'quarantine'
		           GROUP BY store_id, batch_id) m ON m.store_id = s.store_id AND m.batch_id = s.batch_id
		WHERE s.quarantined_qty <> coalesce(m.total, 0)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mismatch
	for rows.Next() {
		var m Mismatch
		if err := rows.Scan(&m.StoreID, &m.VariantID, &m.Qty, &m.LedgerSum, &m.Kind, &m.BatchID); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func reconcileStock(ctx context.Context, tx tenancy.TenantTx) ([]Mismatch, error) {
	rows, err := tx.Query(ctx, `SELECT coalesce(i.store_id, m.store_id), coalesce(i.variant_id, m.variant_id),
			coalesce(i.qty, 0), coalesce(m.total, 0)
		FROM inventories i
		FULL JOIN (SELECT store_id, variant_id, sum(delta) AS total FROM stock_movements GROUP BY store_id, variant_id) m
		  ON m.store_id = i.store_id AND m.variant_id = i.variant_id
		WHERE coalesce(i.qty, 0) <> coalesce(m.total, 0)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mismatch
	for rows.Next() {
		var m Mismatch
		if err := rows.Scan(&m.StoreID, &m.VariantID, &m.Qty, &m.LedgerSum); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
