package products

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/attributes"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/auth"
	"github.com/tejas1112001/POS_inventory/backend/internal/files"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/inventory"
	"github.com/tejas1112001/POS_inventory/backend/internal/money"
	"github.com/tejas1112001/POS_inventory/backend/internal/plans"
	"github.com/tejas1112001/POS_inventory/backend/internal/qty"
	"github.com/tejas1112001/POS_inventory/backend/internal/rbac"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Deps are the products dependencies.
type Deps struct {
	Sessions *tenancy.Sessions
	Files    *files.Service
	Plans    *plans.Service
	MaxRows  int
}

// maxImportReports bounds the reports kept in memory (each is an Excel
// file of up to maxImportRows rows; ARCHITECTURE_REVIEW H4). The oldest
// unread report makes room; its user can run the import again.
const maxImportReports = 200

// API holds the handlers.
type API struct {
	d Deps
	// reports are failed imports' error reports (A14), one per user.
	reports *tenancy.TTLCache[string, importReport]
}

// New creates the API.
func New(d Deps) *API {
	return &API{d: d, reports: tenancy.NewTTLCache[string, importReport](maxImportReports)}
}

func tenant(r *http.Request) tenancy.Tenant {
	t, _ := tenancy.TenantFrom(r.Context())
	return t
}

func principal(r *http.Request) auth.Principal {
	p, _ := auth.PrincipalFrom(r.Context())
	return p
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.NotFound()
	}
	return id, nil
}

func (a *API) rw(ctx context.Context, t tenancy.Tenant, fn func(tenancy.TenantTx) error) error {
	return a.d.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadWrite}, fn)
}

func (a *API) ro(ctx context.Context, t tenancy.Tenant, fn func(tenancy.TenantTx) error) error {
	return a.d.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadOnly}, fn)
}

func queryInt(r *http.Request, name string) (int64, bool) {
	v, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get(name)), 10, 64)
	return v, err == nil && v > 0
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ----------------------------------------------------------------- list

const (
	qProductFilter = ` FROM products p WHERE p.deleted_at IS NULL
		AND ($1 = '' OR p.name ILIKE $1 OR p.article_no ILIKE $1 OR EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = p.id
		     AND v.deleted_at IS NULL AND (v.sku ILIKE $1 OR v.item_barcode ILIKE $1
		       OR EXISTS (SELECT 1 FROM variant_barcodes vb WHERE vb.variant_id = v.id AND vb.code ILIKE $1))))
		AND ($2 = 0 OR p.category_id = $2) AND ($3 = 0 OR p.brand_id = $3) AND ($4 = '' OR p.status = $4)`
	qProductCount = `SELECT count(*)` + qProductFilter
	qProductIDs   = `SELECT p.id` + qProductFilter + ` ORDER BY p.created_at DESC, p.id DESC LIMIT $5 OFFSET $6`
)

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	q := r.URL.Query()
	like := ""
	if s := strings.TrimSpace(q.Get("search")); s != "" {
		like = "%" + escapeLike(s) + "%"
	}
	cat, _ := queryInt(r, "categoryId")
	brand, _ := queryInt(r, "brandId")
	status := q.Get("status")
	if status != "Active" && status != "Inactive" {
		status = ""
	}
	var (
		out   []ProductJSON
		total int
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qProductCount, like, cat, brand, status).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qProductIDs, like, cat, brand, status, p.Limit, p.Offset)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		out, err = load(r.Context(), tx, ids, loadOpts{})
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

// pos lists active products stocked in a store, with that store's
// inventory and lock state.
// posProduct is the slim POS list entry (Phase 3 performance work): only
// the fields the two checkout screens read. A 1,000-SKU list spent about
// half its CPU encoding the full product record; the lock endpoint still
// returns the full record, which is a superset.
type posProduct struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Image *string `json:"image"`
	// Images lists every picture, only when there are several (the checkout
	// shows a slider then).
	Images          []string         `json:"images,omitempty"`
	Category        string           `json:"category"`
	Price           decimal.Decimal  `json:"price"`
	Qty             qty.Q            `json:"qty"`
	AllowFraction   bool             `json:"allowFraction"`
	Units           []UnitJSON       `json:"units,omitempty"` // H3: units it is sold in besides the base unit
	Tax             *decimal.Decimal `json:"tax"`
	TaxType         *string          `json:"taxType"`
	IsLocked        bool             `json:"isLocked"`
	LockedAt        *time.Time       `json:"lockedAt"`
	LockedBy        *int64           `json:"locked_by"`
	ProductVariants []posVariant     `json:"ProductVariants"`
	// VariantDims are the product's variant dimensions in order (Size,
	// Colour), for the checkout's option dropdowns; left out without.
	VariantDims []posDim `json:"variantDims,omitempty"`
}

// posDim is one variant dimension: the attribute key the variants'
// attributes use, its label, its choices in the shop's order (values not
// listed come after, as found) and a prefix for its values ("UK" for
// footwear sizes, as in the variant label "UK 8 / Black").
type posDim struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Choices []string `json:"choices,omitempty"`
	Prefix  string   `json:"prefix,omitempty"`
}

type posVariant struct {
	ID          int64           `json:"id"`
	SKU         string          `json:"sku"`
	ItemBarcode *string         `json:"itemBarcode"`     // industry P1 item 3: scans match locally
	Label       string          `json:"label,omitempty"` // industry P1 item 4: "M / Blue"
	Price       decimal.Decimal `json:"price"`
	Attributes  map[string]any  `json:"attributes"`
	Inventories []posStock      `json:"Inventories"`
	// Barcodes: the variant's other codes (00043), matched locally too.
	Barcodes []posBarcode `json:"barcodes,omitempty"`
}

type posBarcode struct {
	Code   string `json:"code"`
	UnitID *int64 `json:"unitId,omitempty"`
}

type posStock struct {
	Qty           qty.Q `json:"qty"`
	QuantityAlert qty.Q `json:"quantityAlert"`
	StoreID       int64 `json:"store_id"`
}

// qPosDimDefs: labels and choices of the attribute definitions.
const qPosDimDefs = `SELECT key::text, label, choices FROM attribute_defs WHERE deleted_at IS NULL`

type dimDef struct {
	label   string
	choices []string
}

// posDims loads the definitions of the dimensions the products use.
func posDims(ctx context.Context, tx tenancy.TenantTx, list []ProductJSON) (map[string]dimDef, error) {
	used := false
	for _, p := range list {
		used = used || len(p.VariantDims) > 0
	}
	if !used {
		return nil, nil
	}
	rows, err := tx.Query(ctx, qPosDimDefs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]dimDef{}
	for rows.Next() {
		var key, label string
		var raw []byte
		if err := rows.Scan(&key, &label, &raw); err != nil {
			return nil, err
		}
		var d dimDef
		d.label = label
		_ = json.Unmarshal(raw, &d.choices)
		out[key] = d
	}
	return out, rows.Err()
}

func slimPOS(list []ProductJSON, defs map[string]dimDef) []posProduct {
	out := make([]posProduct, len(list))
	for i, p := range list {
		vs := make([]posVariant, len(p.ProductVariants))
		for j, v := range p.ProductVariants {
			inv := make([]posStock, len(v.Inventories))
			for k, x := range v.Inventories {
				inv[k] = posStock{Qty: x.Qty, QuantityAlert: x.QuantityAlert, StoreID: x.StoreID}
			}
			vs[j] = posVariant{ID: v.ID, SKU: v.SKU, ItemBarcode: v.ItemBarcode, Label: v.Label, Price: v.Price, Attributes: v.Attributes, Inventories: inv}
			for _, b := range v.Barcodes {
				vs[j].Barcodes = append(vs[j].Barcodes, posBarcode{Code: b.Code, UnitID: b.UnitID})
			}
		}
		out[i] = posProduct{ID: p.ID, Name: p.Name, Image: p.Image, Category: p.Category, Price: p.Price, Qty: p.Qty, AllowFraction: p.AllowFraction, Units: saleUnits(p.Units),
			Tax: p.Tax, TaxType: p.TaxType, IsLocked: p.IsLocked, LockedAt: p.LockedAt, LockedBy: p.LockedBy, ProductVariants: vs}
		if len(p.Images) > 1 {
			out[i].Images = p.Images
		}
		for _, k := range p.VariantDims {
			d := posDim{Key: k, Label: defs[k].label, Choices: defs[k].choices}
			if d.Label == "" {
				d.Label = k
			}
			if k == attributes.SizeKey {
				d.Prefix = p.Attributes[attributes.SizeSystemKey]
			}
			out[i].VariantDims = append(out[i].VariantDims, d)
		}
	}
	return out
}

func (a *API) pos(w http.ResponseWriter, r *http.Request) {
	storeID, ok := queryInt(r, "storeId")
	if !ok {
		httpx.WriteError(w, r, apperr.Invalid("storeId", "storeId query parameter is required."))
		return
	}
	var (
		out  []ProductJSON
		defs map[string]dimDef
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		rows, err := tx.Query(r.Context(), `SELECT p.id FROM products p
			WHERE p.deleted_at IS NULL AND p.status = 'Active' AND EXISTS (
				SELECT 1 FROM product_variants v JOIN inventories i ON i.variant_id = v.id AND i.store_id = $1
				WHERE v.product_id = p.id AND v.deleted_at IS NULL)
			ORDER BY p.name, p.id LIMIT $2`, storeID, a.d.MaxRows)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if out, err = load(r.Context(), tx, ids, loadOpts{storeID: storeID}); err != nil {
			return err
		}
		defs, err = posDims(r.Context(), tx, out)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, slimPOS(out, defs))
}

// barcode finds the product of a barcode or SKU (both unique per tenant).
// barcodeJSON is the product of a scanned code plus the variant it matched
// (industry P1 A5), so a scan adds that exact variant.
type barcodeJSON struct {
	ProductJSON
	VariantID int64 `json:"variantId"`
	// UnitID: the scanned code is another code of the variant naming one
	// of the product's units (a case code, 00043).
	UnitID *int64 `json:"unitId"`
	// Quantity: a weighing scale's label (00044) gave the quantity in base
	// units (its weight, or its price at the store's price); Scale says
	// which ("weight" or "price") and ScaleValue is the printed value.
	Quantity   *qty.Q           `json:"quantity,omitempty"`
	Scale      string           `json:"scale,omitempty"`
	ScaleValue *decimal.Decimal `json:"scaleValue,omitempty"`
}

func (a *API) barcode(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(chi.URLParam(r, "barcode"))
	storeID, _ := queryInt(r, "storeId")
	var (
		out   barcodeJSON
		found bool
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var pid int64
		// An exact barcode wins over a SKU (coalesce: a NULL barcode would
		// otherwise sort first under DESC).
		// The main barcode, then another code of the variant (00043, with
		// its unit), then a SKU.
		err := tx.QueryRow(r.Context(), `SELECT v.product_id, v.id, vb.unit_id FROM product_variants v JOIN products p ON p.id = v.product_id
			LEFT JOIN variant_barcodes vb ON vb.variant_id = v.id AND vb.code = $1
			WHERE v.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'Active'
				AND (v.item_barcode = $1 OR vb.code IS NOT NULL OR v.sku = $1::citext)
			ORDER BY coalesce(v.item_barcode = $1, false) DESC, (vb.code IS NOT NULL) DESC, v.id LIMIT 1`, code).Scan(&pid, &out.VariantID, &out.UnitID)
		if errors.Is(err, pgx.ErrNoRows) {
			// Not a product's code: a weighing scale's label?
			if pid, err = scaleLookup(r.Context(), tx, code, storeID, &out); err != nil || pid == 0 {
				return err
			}
		} else if err != nil {
			return err
		}
		out.ProductJSON, found, err = loadOne(r.Context(), tx, pid, loadOpts{storeID: storeID})
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !found {
		httpx.WriteError(w, r, apperr.NotFound())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ---------------------------------------------------------------- write

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var in productIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := validate(in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	pics, err := a.preparePictures(r.Context(), tenant(r), in, nil)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out ProductJSON
	uid := principal(r).UserID
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := a.d.Plans.Check(r.Context(), tx, plans.Products); err != nil {
			return err
		}
		if err := checkRefs(r.Context(), tx, c); err != nil {
			return err
		}
		if err := checkDates(r.Context(), tx, c, 0); err != nil {
			return err
		}
		imgs, err := pics.apply(r.Context(), tx, nil, uid)
		if err != nil {
			return err
		}
		img, others := split(imgs)
		id, err := createProduct(r.Context(), tx, c, img, uid)
		if err != nil {
			return err
		}
		if err := setOtherImages(r.Context(), tx, id, others); err != nil {
			return err
		}
		if in.GenerateBarcode {
			if err := generateMissingBarcodes(r.Context(), tx, id, uid); err != nil {
				return err
			}
		}
		if err := trackingFor(r.Context(), tx, principal(r), id, in.TracksBatches, true, r.UserAgent()); err != nil {
			return err
		}
		if err := fractionFor(r.Context(), tx, id, in.AllowFraction); err != nil {
			return err
		}
		if err := unitsFor(r.Context(), tx, id, in.Units); err != nil {
			return err
		}
		out, _, err = loadOne(r.Context(), tx, id, loadOpts{})
		return err
	})
	pics.done(r.Context(), err)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (a *API) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in productIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if in.Variants == nil {
		httpx.WriteError(w, r, apperr.Invalid("variants", "Variants must be provided as an array."))
		return
	}
	c, err := validate(in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var before []uuid.UUID
	if err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var main *uuid.UUID
		err := tx.QueryRow(r.Context(), `SELECT image_file_id FROM products WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&main)
		if err != nil {
			return err
		}
		before, err = imageIDs(r.Context(), tx, id, main)
		return err
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = apperr.NotFound()
		}
		httpx.WriteError(w, r, err)
		return
	}
	pics, err := a.preparePictures(r.Context(), tenant(r), in, before)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out ProductJSON
	uid := principal(r).UserID
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := checkRefs(r.Context(), tx, c); err != nil {
			return err
		}
		if err := checkDates(r.Context(), tx, c, id); err != nil {
			return err
		}
		var main *uuid.UUID
		if err := tx.QueryRow(r.Context(), `SELECT image_file_id FROM products WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&main); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound()
			}
			return err
		}
		cur, err := imageIDs(r.Context(), tx, id, main)
		if err != nil {
			return err
		}
		imgs, err := pics.apply(r.Context(), tx, cur, uid)
		if err != nil {
			return err
		}
		img, others := split(imgs)
		if err := setOtherImages(r.Context(), tx, id, others); err != nil {
			return err
		}
		if err := updateProduct(r.Context(), tx, id, c, img, uid); err != nil {
			return err
		}
		if err := trackingFor(r.Context(), tx, principal(r), id, in.TracksBatches, false, r.UserAgent()); err != nil {
			return err
		}
		if err := fractionFor(r.Context(), tx, id, in.AllowFraction); err != nil {
			return err
		}
		if err := unitsFor(r.Context(), tx, id, in.Units); err != nil {
			return err
		}
		out, _, err = loadOne(r.Context(), tx, id, loadOpts{})
		return err
	})
	pics.done(r.Context(), err)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// remove soft-deletes a product (C-12). It is refused while any variant
// still holds stock, so stock never disappears silently (P0-9).
func (a *API) remove(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	uid := principal(r).UserID
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var name string
		if err := tx.QueryRow(r.Context(), `SELECT name FROM products WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&name); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound()
			}
			return err
		}
		var stock qty.Q
		if err := tx.QueryRow(r.Context(), `SELECT coalesce(sum(i.qty), 0) FROM inventories i JOIN product_variants v ON v.id = i.variant_id
			WHERE v.product_id = $1 AND v.deleted_at IS NULL`, id).Scan(&stock); err != nil {
			return err
		}
		if stock.IsPositive() {
			return apperr.Conflict(apperr.CodeInvalidState, "A product that still has stock cannot be deleted. Set its stock to 0 first.")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE products SET deleted_at = now(), status = 'Inactive' WHERE id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE product_variants SET deleted_at = now() WHERE product_id = $1 AND deleted_at IS NULL`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE store_products SET is_published = false, is_featured = false, updated_at = now() WHERE product_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM pos_locks WHERE product_id = $1`, id); err != nil {
			return err
		}
		return audit.Write(r.Context(), tx, audit.Entry{ActorID: uid, Action: "product.delete", Entity: "product",
			EntityID: strconv.FormatInt(id, 10), Before: map[string]any{"name": name}})
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --------------------------------------------------------------- locks

type lockIn struct {
	Lock    bool      `json:"lock"`
	StoreID money.Int `json:"storeId"`
}

const (
	// Atomic: takes a free or expired lock, refreshes our own, or returns
	// no row when someone else holds it (C-15).
	qTakeLock = `INSERT INTO pos_locks (store_id, product_id, user_id, locked_at, expires_at)
		VALUES ($1, $2, $3, now(), now() + interval '2 minutes')
		ON CONFLICT (store_id, product_id) DO UPDATE
		SET user_id = EXCLUDED.user_id, locked_at = now(), expires_at = EXCLUDED.expires_at
		WHERE pos_locks.expires_at < now() OR pos_locks.user_id = EXCLUDED.user_id
		RETURNING user_id`
	qReleaseLock = `DELETE FROM pos_locks WHERE store_id = $1 AND product_id = $2 AND (user_id = $3 OR expires_at < now())`
	qLockHolder  = `SELECT EXISTS (SELECT 1 FROM pos_locks WHERE store_id = $1 AND product_id = $2 AND expires_at >= now())`
)

func (a *API) lock(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in lockIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !in.StoreID.Valid || in.StoreID.V <= 0 {
		httpx.WriteError(w, r, apperr.Invalid("storeId", "storeId is required."))
		return
	}
	store := in.StoreID.V
	uid := principal(r).UserID
	var out ProductJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var ok bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1 AND deleted_at IS NULL)
			AND EXISTS (SELECT 1 FROM stores WHERE id = $2 AND deleted_at IS NULL)`, id, store).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apperr.NotFound()
		}
		if in.Lock {
			var holder int64
			err := tx.QueryRow(r.Context(), qTakeLock, store, id, uid).Scan(&holder)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Conflict(apperr.CodeProductLocked, "Product is currently locked by another user.")
			}
			if err != nil {
				return err
			}
		} else {
			tag, err := tx.Exec(r.Context(), qReleaseLock, store, id, uid)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				var held bool
				if err := tx.QueryRow(r.Context(), qLockHolder, store, id).Scan(&held); err != nil {
					return err
				}
				if held {
					return apperr.Forbidden(apperr.CodeForbidden, "You cannot unlock a product locked by another user.")
				}
			}
		}
		var err error
		out, _, err = loadOne(r.Context(), tx, id, loadOpts{storeID: store})
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ------------------------------------------------------------- variants

type addVariantIn struct {
	ProductID money.Int `json:"productId"`
	variantIn
}

// addVariant is POST /api/product-variants (now products:edit, C-08).
func (a *API) addVariant(w http.ResponseWriter, r *http.Request) {
	var in addVariantIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !in.ProductID.Valid || in.ProductID.V <= 0 {
		httpx.WriteError(w, r, apperr.Invalid("productId", "productId is required."))
		return
	}
	f := fieldErrs{}
	in.ID, in.IDAlt = money.Int{}, money.Int{}
	cv, verr := validateVariant(f, "variant", in.variantIn)
	if verr != nil {
		httpx.WriteError(w, r, f.err())
		return
	}
	uid := principal(r).UserID
	var out VariantJSON
	err := a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var ptype string
		if err := tx.QueryRow(r.Context(), `SELECT product_type FROM products WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, in.ProductID.V).Scan(&ptype); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Invalid("productId", "Product not found.")
			}
			return err
		}
		if ptype == "single" {
			return apperr.Invalid("productId", "A single product has exactly one variant.")
		}
		if err := checkRefs(r.Context(), tx, clean{variants: []cleanVariant{cv}}); err != nil {
			return err
		}
		vid, err := insertVariant(r.Context(), tx, in.ProductID.V, cv, uid, inventory.ReasonOpening)
		if err != nil {
			return err
		}
		p, _, err := loadOne(r.Context(), tx, in.ProductID.V, loadOpts{})
		if err != nil {
			return err
		}
		for _, v := range p.ProductVariants {
			if v.ID == vid {
				out = v
			}
		}
		return nil
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// ---------------------------------------------------------------- mount

// Mount registers the product, inventory and showcase routes.
func (a *API) Mount(rt *rbac.Router) {
	req := rbac.Require
	rt.Handle(http.MethodGet, "/products", req("products", "view"), a.list)
	rt.Handle(http.MethodGet, "/products/pos", req("pos", "view"), a.pos)
	rt.Handle(http.MethodGet, "/products/above-mrp", req("products", "edit"), a.aboveMRP) // pharmacy plan §6.2
	rt.Handle(http.MethodGet, "/products/{id}", req("products", "view"), a.getOne)
	rt.Handle(http.MethodGet, "/products/barcode/{barcode}", req("pos", "view"), a.barcode)
	rt.Handle(http.MethodPost, "/products", req("products", "create").Uploads(), a.create)
	rt.Handle(http.MethodPut, "/products/{id}", req("products", "edit").Uploads(), a.update)
	rt.Handle(http.MethodDelete, "/products/{id}", req("products", "delete"), a.remove)
	rt.Handle(http.MethodPut, "/products/{id}/lock", req("pos", "create"), a.lock)
	rt.Handle(http.MethodPut, "/products/{id}/store-prices", req("products", "edit"), a.putStorePrices)
	rt.Handle(http.MethodPut, "/products/{id}/barcodes", req("products", "edit"), a.putBarcodes)
	rt.Handle(http.MethodPost, "/product-variants", req("products", "edit"), a.addVariant)
	rt.Handle(http.MethodPost, "/products/{id}/variants/matrix", req("products", "edit").InModule(attributes.Module), a.matrix)

	rt.Handle(http.MethodGet, "/inventory", req("inventory", "view"), a.listInventory)
	rt.Handle(http.MethodPost, "/inventory", req("inventory", "edit"), a.setInventory)
	rt.Handle(http.MethodGet, "/stock-movements", req("inventory", "view"), a.listMovements)

	rt.Handle(http.MethodPost, "/stores/{id}/showcase/toggle-product", req("products", "edit"), a.toggleShowcase)
	rt.Handle(http.MethodPost, "/stores/{id}/showcase/batch-publish", req("products", "edit"), a.batchPublish)

	rt.Handle(http.MethodPost, "/products/import", rbac.Requirement{Kind: rbac.KindPermission, Perm: "products:import", BodyLimit: importBodyLimit}, a.importCSV)
	rt.Handle(http.MethodGet, "/products/import/template", req("products", "import"), a.importTemplate)
	rt.Handle(http.MethodGet, "/products/import/errors/{token}", req("products", "import"), a.importErrors)
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// getOne is GET /api/products/{id} (UI S8 product page): one product with
// its variants and their stock in every store.
func (a *API) getOne(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out ProductJSON
	err = a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		p, ok, err := loadOne(r.Context(), tx, id, loadOpts{})
		if err != nil {
			return err
		}
		if !ok {
			return apperr.NotFound()
		}
		out = p
		return nil
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
