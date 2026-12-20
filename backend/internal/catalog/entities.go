package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/files"
	"github.com/tejas1112001/POS_inventory/backend/internal/gst"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// ================================================================ units

type unitJSON struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	Status    string `json:"status"`
	// UQC is the GST unit code for the HSN summary (GSTR-1); null: OTH.
	UQC *string `json:"uqc"`
	stamp
	// ProductCount: products (not deleted) whose unit or other unit it is.
	ProductCount int `json:"productCount"`
}

type unitIn struct {
	Name      string  `json:"name"`
	ShortName string  `json:"short_name"`
	Status    string  `json:"status"`
	UQC       *string `json:"uqc"` // missing keeps, "" clears
	ignored
}

const (
	qUnitCols = `x.id, x.name::text, x.short_name, x.status, x.created_by, coalesce(u.name, 'Unknown'), x.created_at, x.updated_at, x.uqc,
		(SELECT count(*) FROM products p WHERE p.deleted_at IS NULL AND (p.unit_id = x.id
			OR EXISTS (SELECT 1 FROM product_units pu WHERE pu.product_id = p.id AND pu.unit_id = x.id)))`
	qUnitCount  = `SELECT count(*) FROM units WHERE deleted_at IS NULL AND ($1 = '' OR name ILIKE $1 OR short_name ILIKE $1) AND ($2 = '' OR status = $2)`
	qUnitList   = `SELECT ` + qUnitCols + ` FROM units x LEFT JOIN users u ON u.id = x.created_by WHERE x.deleted_at IS NULL AND ($3 = '' OR x.name ILIKE $3 OR x.short_name ILIKE $3) AND ($4 = '' OR x.status = $4) ORDER BY x.created_at DESC, x.id DESC LIMIT $1 OFFSET $2`
	qUnitInsert = `WITH x AS (INSERT INTO units (name, short_name, status, created_by, uqc) VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, '')) RETURNING *) SELECT ` + qUnitCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qUnitUpdate = `WITH x AS (UPDATE units SET name = $2, short_name = $3, status = $4, uqc = CASE WHEN $5 THEN NULLIF($6, '') ELSE uqc END, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL RETURNING *) SELECT ` + qUnitCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qUnitGet    = `SELECT ` + qUnitCols + ` FROM units x LEFT JOIN users u ON u.id = x.created_by WHERE x.id = $1 AND x.deleted_at IS NULL`
	qUnitUsedBy = `p.deleted_at IS NULL AND (p.unit_id = $1 OR EXISTS (SELECT 1 FROM product_units pu WHERE pu.product_id = p.id AND pu.unit_id = $1))`
	qUnitDelete = `UPDATE units SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM products p WHERE ` + qUnitUsedBy + `)`
	qUnitInUse = `SELECT count(*) FROM products p WHERE ` + qUnitUsedBy + `
		AND EXISTS (SELECT 1 FROM units WHERE id = $1 AND deleted_at IS NULL)`
)

func scanUnit(row pgx.Row) (unitJSON, error) {
	var x unitJSON
	err := row.Scan(&x.ID, &x.Name, &x.ShortName, &x.Status, &x.CreatedBy, &x.CreatedByName, &x.CreatedAt, &x.UpdatedAt, &x.UQC, &x.ProductCount)
	return x, err
}

func (a *API) unitParse(r *http.Request) (unitIn, error) {
	var in unitIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return in, err
	}
	var err error
	if in.Name, err = requiredText("name", in.Name, 60, "Unit name is required."); err != nil {
		return in, err
	}
	if in.ShortName, err = optionalText("short_name", in.ShortName, 20); err != nil {
		return in, err
	}
	in.Status = normStatus(in.Status)
	if in.UQC != nil {
		u := strings.ToUpper(strings.TrimSpace(*in.UQC))
		if u != "" && !gst.IsUQC(u) {
			return in, apperr.Invalid("uqc", "Choose a GST unit code (UQC) from the list, such as NOS or KGS.")
		}
		in.UQC = &u
	}
	return in, nil
}

// uqcArgs are the insert/update arguments of a unit's UQC.
func (in unitIn) uqcArgs() (bool, string) {
	if in.UQC == nil {
		return false, ""
	}
	return true, *in.UQC
}

func (a *API) listUnits(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	f := filterOf(r)
	var (
		out   []unitJSON
		total int
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qUnitCount, f.like, f.status).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qUnitList, p.Limit, p.Offset, f.like, f.status)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scanUnit(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

func (a *API) createUnit(w http.ResponseWriter, r *http.Request) {
	in, err := a.unitParse(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out unitJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var err error
		_, uqc := in.uqcArgs()
		out, err = scanUnit(tx.QueryRow(r.Context(), qUnitInsert, in.Name, in.ShortName, in.Status, principal(r).UserID, uqc))
		return err
	})
	if err != nil {
		writeErr(w, r, err, "Unit")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (a *API) updateUnit(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	in, err := a.unitParse(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out unitJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var err error
		set, uqc := in.uqcArgs()
		out, err = scanUnit(tx.QueryRow(r.Context(), qUnitUpdate, id, in.Name, in.ShortName, in.Status, set, uqc))
		return notFound(err)
	})
	if err != nil {
		writeErr(w, r, err, "Unit")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (a *API) getUnit(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out unitJSON
	err = a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var err error
		out, err = scanUnit(tx.QueryRow(r.Context(), qUnitGet, id))
		return notFound(err)
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// deleteUnit refuses a unit that products still use, as their unit or one
// of their other units (409 IN_USE).
func (a *API) deleteUnit(w http.ResponseWriter, r *http.Request) {
	a.softDelete(w, r, func(tx tenancy.TenantTx, id int64) (bool, error) {
		tag, err := tx.Exec(r.Context(), qUnitDelete, id)
		if err != nil || tag.RowsAffected() == 1 {
			return err == nil, err
		}
		return false, inUseErr(r.Context(), tx, id, "Unit", func(ctx context.Context, tx tenancy.TenantTx, id int64) (int, error) {
			var n int
			err := tx.QueryRow(ctx, qUnitInUse, id).Scan(&n)
			return n, err
		})
	})
}

// softDelete runs a delete closure and answers 204 / 404.
func (a *API) softDelete(w http.ResponseWriter, r *http.Request, del func(tenancy.TenantTx, int64) (bool, error)) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		ok, err := del(tx, id)
		if err == nil && !ok {
			return apperr.NotFound()
		}
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ============================================================ suppliers

type supplierJSON struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Phone   string  `json:"phone"`
	Address string  `json:"address"`
	Image   *string `json:"image"`
	Status  string  `json:"status"`
	taxOut          // M3: GSTIN and state (purchase tax is a later module)
	stamp
	imageID *uuid.UUID
}

type supplierIn struct {
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Phone   string  `json:"phone"`
	Address string  `json:"address"`
	Image   *string `json:"image"`
	Status  string  `json:"status"`
	taxIn           // missing keeps, "" clears
	ignored
}

// supNameKey is $2, a supplier's name, as names are compared: the same
// expression as the column suppliers.name_key (migration 00048).
const supNameKey = `lower(btrim(regexp_replace($2::text, '\s+', ' ', 'g')))`

const (
	// The live supplier that already has the name $2, for supplier $1 (0: a
	// new one). An edit that leaves the name as it was is never refused, so
	// suppliers that shared a name before 00048 can still be edited.
	qSupSameName = `SELECT s.name, s.status FROM suppliers s
		WHERE s.deleted_at IS NULL AND s.id <> $1 AND s.name_key = ` + supNameKey + `
			AND NOT EXISTS (SELECT 1 FROM suppliers me WHERE me.id = $1 AND me.name_key = s.name_key)
		ORDER BY s.name_repeats, s.id LIMIT 1`
	qSupCols   = `x.id, x.name, coalesce(x.email::text, ''), coalesce(x.phone, ''), coalesce(x.address, ''), x.image_file_id, x.status, x.created_by, coalesce(u.name, 'Unknown'), x.created_at, x.updated_at, x.gstin, x.state_code`
	qSupCount  = `SELECT count(*) FROM suppliers WHERE deleted_at IS NULL AND ($1 = '' OR name ILIKE $1 OR phone ILIKE $1 OR email::text ILIKE $1) AND ($2 = '' OR status = $2)`
	qSupList   = `SELECT ` + qSupCols + ` FROM suppliers x LEFT JOIN users u ON u.id = x.created_by WHERE x.deleted_at IS NULL AND ($3 = '' OR x.name ILIKE $3 OR x.phone ILIKE $3 OR x.email::text ILIKE $3) AND ($4 = '' OR x.status = $4) ORDER BY x.created_at DESC, x.id DESC LIMIT $1 OFFSET $2`
	qSupInsert = `WITH x AS (INSERT INTO suppliers (name, email, phone, address, image_file_id, status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, 0)) RETURNING *) SELECT ` + qSupCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qSupCurrent = `SELECT image_file_id FROM suppliers WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`
	// A supplier that shared its name from before names were unique
	// (name_repeats, 00048) loses the mark once it is renamed.
	qSupUpdate = `WITH x AS (UPDATE suppliers SET name = $2, email = $3, phone = $4, address = $5, image_file_id = $6, status = $7, updated_at = now(),
		name_repeats = name_repeats AND name_key = ` + supNameKey + `
		WHERE id = $1 RETURNING *) SELECT ` + qSupCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qSupDelete = `UPDATE suppliers SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`
	qSupTax    = `WITH x AS (UPDATE suppliers SET gstin = $2, state_code = $3, updated_at = now() WHERE id = $1 RETURNING *)
		SELECT ` + qSupCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
)

// setSupplierTax applies a request's GSTIN and state (M3) to the supplier
// as saved, if the request names either.
func setSupplierTax(ctx context.Context, tx tenancy.TenantTx, in taxIn, cur supplierJSON) (supplierJSON, error) {
	if in.GSTIN == nil && in.StateCode == nil {
		return cur, nil
	}
	t, err := resolveTax(in, cur.taxOut)
	if err != nil {
		return cur, err
	}
	return scanSupplier(tx.QueryRow(ctx, qSupTax, cur.ID, t.GSTIN, t.StateCode))
}

// supplierExists refuses a name another supplier has, under the name field.
func supplierExists(name, status string) error {
	msg := fmt.Sprintf("A supplier named \"%s\" already exists.", name)
	if status == "Inactive" {
		msg = fmt.Sprintf("A supplier named \"%s\" already exists (it is inactive).", name)
	}
	e := apperr.Conflict(apperr.CodeConflict, msg)
	e.Fields = map[string]string{"name": msg}
	return e
}

// checkSupplierName returns supplierExists when another supplier has name.
func checkSupplierName(ctx context.Context, tx tenancy.TenantTx, id int64, name string) error {
	var other, status string
	err := tx.QueryRow(ctx, qSupSameName, id, name).Scan(&other, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return supplierExists(other, status)
}

// writeSupplierErr is writeErr for a save. A unique error here is the name,
// taken by another request between the check and the save (the only other
// unique column is the id).
func writeSupplierErr(w http.ResponseWriter, r *http.Request, err error, name string) {
	if isUnique(err) {
		err = supplierExists(name, "Active")
	}
	writeErr(w, r, err, "Supplier")
}

func scanSupplier(row pgx.Row) (supplierJSON, error) {
	var x supplierJSON
	err := row.Scan(&x.ID, &x.Name, &x.Email, &x.Phone, &x.Address, &x.imageID, &x.Status, &x.CreatedBy, &x.CreatedByName, &x.CreatedAt, &x.UpdatedAt,
		&x.GSTIN, &x.StateCode)
	x.Image = files.URLPtr(x.imageID, files.PurposeSupplierImage)
	return x, err
}

func parseSupplier(r *http.Request) (supplierIn, error) {
	var in supplierIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return in, err
	}
	var err error
	if in.Name, err = requiredText("name", in.Name, 120, "Supplier name is required."); err != nil {
		return in, err
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ") // "ABC  Traders" is "ABC Traders"
	if in.Email, err = optionalEmail(in.Email); err != nil {
		return in, err
	}
	if in.Phone, err = supplierPhone(in.Phone); err != nil {
		return in, err
	}
	if in.Address, err = optionalText("address", in.Address, 500); err != nil {
		return in, err
	}
	in.Status = normStatus(in.Status)
	return in, nil
}

func (a *API) listSuppliers(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	f := filterOf(r)
	var (
		out   []supplierJSON
		total int
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qSupCount, f.like, f.status).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qSupList, p.Limit, p.Offset, f.like, f.status)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scanSupplier(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

func (a *API) createSupplier(w http.ResponseWriter, r *http.Request) {
	in, err := parseSupplier(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ch, err := a.imageOp(r, "image", in.Image, nil, files.PurposeSupplierImage)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out supplierJSON
	uid := principal(r).UserID
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := checkSupplierName(r.Context(), tx, 0, in.Name); err != nil {
			return err
		}
		var img *uuid.UUID
		if !ch.Keep() {
			var err error
			if img, err = ch.Apply(r.Context(), tx, nil, uid); err != nil {
				return err
			}
		}
		var err error
		if out, err = scanSupplier(tx.QueryRow(r.Context(), qSupInsert, in.Name, nullIfEmpty(in.Email), nullIfEmpty(in.Phone), nullIfEmpty(in.Address), img, in.Status, uid)); err != nil {
			return err
		}
		out, err = setSupplierTax(r.Context(), tx, in.taxIn, out)
		return err
	})
	ch.Done(r.Context(), err)
	if err != nil {
		writeSupplierErr(w, r, err, in.Name)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (a *API) updateSupplier(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	// Not found comes before the field checks (an old record may have no
	// phone yet; another shop's id is a 404 whatever the body).
	var before *uuid.UUID
	if err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		return tx.QueryRow(r.Context(), `SELECT image_file_id FROM suppliers WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&before)
	}); err != nil {
		httpx.WriteError(w, r, notFound(err))
		return
	}
	in, err := parseSupplier(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ch, err := a.imageOp(r, "image", in.Image, before, files.PurposeSupplierImage)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out supplierJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var cur *uuid.UUID
		if err := tx.QueryRow(r.Context(), qSupCurrent, id).Scan(&cur); err != nil {
			return notFound(err)
		}
		if err := checkSupplierName(r.Context(), tx, id, in.Name); err != nil {
			return err
		}
		img := cur
		if !ch.Keep() {
			var err error
			if img, err = ch.Apply(r.Context(), tx, cur, principal(r).UserID); err != nil {
				return err
			}
		}
		var err error
		if out, err = scanSupplier(tx.QueryRow(r.Context(), qSupUpdate, id, in.Name, nullIfEmpty(in.Email), nullIfEmpty(in.Phone), nullIfEmpty(in.Address), img, in.Status)); err != nil {
			return err
		}
		out, err = setSupplierTax(r.Context(), tx, in.taxIn, out)
		return err
	})
	ch.Done(r.Context(), err)
	if err != nil {
		writeSupplierErr(w, r, err, in.Name)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (a *API) deleteSupplier(w http.ResponseWriter, r *http.Request) {
	a.softDelete(w, r, func(tx tenancy.TenantTx, id int64) (bool, error) {
		tag, err := tx.Exec(r.Context(), qSupDelete, id)
		return tag.RowsAffected() == 1, err
	})
}

// ============================================================ customers

type customerJSON struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Phone   string  `json:"phone"`
	Address string  `json:"address"`
	City    string  `json:"city"`
	Country string  `json:"country"`
	Image   *string `json:"image"`
	Status  string  `json:"status"`
	// S10 item 5: the credit limit (null: no credit) and what is owed now.
	CreditLimit *decimal.Decimal `json:"creditLimit"`
	Due         decimal.Decimal  `json:"due"`
	// M3: a registered (B2B) buyer's GSTIN, state, registered name and
	// billing address; a state alone for an unregistered buyer.
	taxOut
	LegalName      *string `json:"legalName"`
	BillingAddress *string `json:"billingAddress"`
	// Email campaigns (00047): the customer agreed to offers by email,
	// and whether they have since unsubscribed from an email.
	MarketingConsent bool `json:"marketingConsent"`
	Unsubscribed     bool `json:"unsubscribed"`
	stamp
	imageID *uuid.UUID
}

type customerIn struct {
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Phone   string  `json:"phone"`
	Address string  `json:"address"`
	City    string  `json:"city"`
	Country string  `json:"country"`
	Image   *string `json:"image"`
	Status  string  `json:"status"`
	// M3: missing keeps, "" clears.
	taxIn
	LegalName      *string `json:"legalName"`
	BillingAddress *string `json:"billingAddress"`
	// Agrees to receive offers by email; missing keeps.
	MarketingConsent *bool `json:"marketingConsent"`
	ignored
}

const (
	qCusCols = `x.id, x.name, coalesce(x.email::text, ''), coalesce(x.phone, ''), coalesce(x.address, ''), coalesce(x.city, ''), coalesce(x.country, ''), x.image_file_id, x.status, x.created_by, coalesce(u.name, 'Unknown'), x.created_at, x.updated_at,
		x.credit_limit, (SELECT coalesce(sum(s.due), 0) FROM sales s WHERE s.customer_id = x.id AND s.status <> 'Void' AND s.due > 0),
		x.gstin, x.state_code, x.legal_name, x.billing_address, x.marketing_consent, x.unsubscribed_at IS NOT NULL`
	qCusCount = `SELECT count(*) FROM customers WHERE deleted_at IS NULL AND ($1 = '' OR name ILIKE $1 OR phone ILIKE $1 OR email::text ILIKE $1) AND ($2 = '' OR status = $2)`
	qCusList  = `SELECT ` + qCusCols + ` FROM customers x LEFT JOIN users u ON u.id = x.created_by
		WHERE x.deleted_at IS NULL AND ($3 = '' OR x.name ILIKE $3 OR x.phone ILIKE $3 OR x.email::text ILIKE $3) AND ($4 = '' OR x.status = $4)
		ORDER BY x.created_at DESC, x.id DESC LIMIT $1 OFFSET $2`
	qCusInsert = `WITH x AS (INSERT INTO customers (name, email, phone, address, city, country, image_file_id, status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, 0)) RETURNING *) SELECT ` + qCusCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qCusCurrent = `SELECT image_file_id FROM customers WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`
	// qCusBefore: the picture, and whether it is the walk-in customer.
	qCusBefore = `SELECT image_file_id, coalesce(id = (SELECT default_customer_id FROM settings WHERE id = 1), false)
		FROM customers WHERE id = $1 AND deleted_at IS NULL`
	qCusUpdate = `WITH x AS (UPDATE customers SET name = $2, email = $3, phone = $4, address = $5, city = $6, country = $7, image_file_id = $8, status = $9, updated_at = now()
		WHERE id = $1 RETURNING *) SELECT ` + qCusCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qCusDelete = `UPDATE customers SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL
		AND id IS DISTINCT FROM (SELECT default_customer_id FROM settings WHERE id = 1)`
	// A consent change is dated; giving it again clears an unsubscribe.
	qCusConsent = `WITH x AS (UPDATE customers SET marketing_consent = $2, marketing_consent_at = now(),
		unsubscribed_at = CASE WHEN $2 THEN NULL ELSE unsubscribed_at END, updated_at = now()
		WHERE id = $1 AND marketing_consent IS DISTINCT FROM $2 RETURNING *) SELECT ` + qCusCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qCusTax = `WITH x AS (UPDATE customers SET gstin = $2, state_code = $3, legal_name = $4, billing_address = $5, updated_at = now()
		WHERE id = $1 RETURNING *) SELECT ` + qCusCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
)

// setCustomerTax applies a request's GSTIN, state, legal name and billing
// address (M3) to the customer as saved, if the request names any.
func setCustomerTax(ctx context.Context, tx tenancy.TenantTx, in customerIn, cur customerJSON) (customerJSON, error) {
	if in.GSTIN == nil && in.StateCode == nil && in.LegalName == nil && in.BillingAddress == nil {
		return cur, nil
	}
	t, err := resolveTax(in.taxIn, cur.taxOut)
	if err != nil {
		return cur, err
	}
	legal, err := optionalText("legalName", strOr(in.LegalName, cur.LegalName), 200)
	if err != nil {
		return cur, err
	}
	billing, err := optionalText("billingAddress", strOr(in.BillingAddress, cur.BillingAddress), 500)
	if err != nil {
		return cur, err
	}
	return scanCustomer(tx.QueryRow(ctx, qCusTax, cur.ID, t.GSTIN, t.StateCode, ptr(legal), ptr(billing)))
}

// setCustomerConsent applies a request's marketing consent, if it names
// one and it changes. The walk-in customer is no one in particular.
func setCustomerConsent(ctx context.Context, tx tenancy.TenantTx, in customerIn, cur customerJSON, walkIn bool) (customerJSON, error) {
	if in.MarketingConsent == nil || *in.MarketingConsent == cur.MarketingConsent {
		return cur, nil
	}
	if walkIn && *in.MarketingConsent {
		return cur, apperr.Invalid("marketingConsent", "The walk-in customer cannot receive offers by email.")
	}
	return scanCustomer(tx.QueryRow(ctx, qCusConsent, cur.ID, *in.MarketingConsent))
}

func scanCustomer(row pgx.Row) (customerJSON, error) {
	var x customerJSON
	err := row.Scan(&x.ID, &x.Name, &x.Email, &x.Phone, &x.Address, &x.City, &x.Country, &x.imageID, &x.Status, &x.CreatedBy, &x.CreatedByName,
		&x.CreatedAt, &x.UpdatedAt, &x.CreditLimit, &x.Due, &x.GSTIN, &x.StateCode, &x.LegalName, &x.BillingAddress,
		&x.MarketingConsent, &x.Unsubscribed)
	x.Image = files.URLPtr(x.imageID, files.PurposeCustomerImage)
	return x, err
}

// parseCustomer reads and checks a customer. walkIn: the shop's walk-in
// customer, which needs no phone number (phone.go).
func parseCustomer(r *http.Request, walkIn bool) (customerIn, error) {
	var in customerIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return in, err
	}
	var err error
	if in.Name, err = requiredText("name", in.Name, 120, "Customer name is required."); err != nil {
		return in, err
	}
	if in.Email, err = optionalEmail(in.Email); err != nil {
		return in, err
	}
	for _, f := range []struct {
		name string
		v    *string
		max  int
	}{{"address", &in.Address, 500}, {"city", &in.City, 120}, {"country", &in.Country, 120}} {
		if *f.v, err = optionalText(f.name, *f.v, f.max); err != nil {
			return in, err
		}
	}
	if in.Phone, err = customerPhone(in.Phone, walkIn); err != nil {
		return in, err
	}
	in.Status = normStatus(in.Status)
	return in, nil
}

// listFilter is the optional ?search= and ?status= of a list. search
// matches anywhere (case-insensitive); status is Active, Inactive or empty.
type listFilter struct{ like, status string }

func filterOf(r *http.Request) listFilter {
	q := r.URL.Query()
	status := q.Get("status")
	if status != "Active" && status != "Inactive" {
		status = ""
	}
	return listFilter{like: likePattern(strings.TrimSpace(q.Get("search"))), status: status}
}

func likePattern(q string) string {
	if q == "" {
		return ""
	}
	return "%" + escapeLike(q) + "%"
}

func escapeLike(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '\\' || r == '%' || r == '_' {
			out = append(out, '\\')
		}
		out = append(out, r)
	}
	return string(out)
}

func (a *API) listCustomers(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	f := filterOf(r)
	var (
		out   []customerJSON
		total int
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qCusCount, f.like, f.status).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qCusList, p.Limit, p.Offset, f.like, f.status)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scanCustomer(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

func (a *API) createCustomer(w http.ResponseWriter, r *http.Request) {
	in, err := parseCustomer(r, false)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ch, err := a.imageOp(r, "image", in.Image, nil, files.PurposeCustomerImage)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out customerJSON
	uid := principal(r).UserID
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var img *uuid.UUID
		if !ch.Keep() {
			var err error
			if img, err = ch.Apply(r.Context(), tx, nil, uid); err != nil {
				return err
			}
		}
		var err error
		if out, err = scanCustomer(tx.QueryRow(r.Context(), qCusInsert, in.Name, nullIfEmpty(in.Email), nullIfEmpty(in.Phone),
			nullIfEmpty(in.Address), nullIfEmpty(in.City), nullIfEmpty(in.Country), img, in.Status, uid)); err != nil {
			return err
		}
		if out, err = setCustomerTax(r.Context(), tx, in, out); err != nil {
			return err
		}
		out, err = setCustomerConsent(r.Context(), tx, in, out, false)
		return err
	})
	ch.Done(r.Context(), err)
	if err != nil {
		writeErr(w, r, err, "Customer")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (a *API) updateCustomer(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var (
		before *uuid.UUID
		walkIn bool
	)
	if err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		return tx.QueryRow(r.Context(), qCusBefore, id).Scan(&before, &walkIn)
	}); err != nil {
		httpx.WriteError(w, r, notFound(err))
		return
	}
	in, err := parseCustomer(r, walkIn)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ch, err := a.imageOp(r, "image", in.Image, before, files.PurposeCustomerImage)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out customerJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var cur *uuid.UUID
		if err := tx.QueryRow(r.Context(), qCusCurrent, id).Scan(&cur); err != nil {
			return notFound(err)
		}
		img := cur
		if !ch.Keep() {
			var err error
			if img, err = ch.Apply(r.Context(), tx, cur, principal(r).UserID); err != nil {
				return err
			}
		}
		var err error
		if out, err = scanCustomer(tx.QueryRow(r.Context(), qCusUpdate, id, in.Name, nullIfEmpty(in.Email), nullIfEmpty(in.Phone),
			nullIfEmpty(in.Address), nullIfEmpty(in.City), nullIfEmpty(in.Country), img, in.Status)); err != nil {
			return err
		}
		if out, err = setCustomerTax(r.Context(), tx, in, out); err != nil {
			return err
		}
		out, err = setCustomerConsent(r.Context(), tx, in, out, walkIn)
		return err
	})
	ch.Done(r.Context(), err)
	if err != nil {
		writeErr(w, r, err, "Customer")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (a *API) deleteCustomer(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		tag, err := tx.Exec(r.Context(), qCusDelete, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			return nil
		}
		var isDefault bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM settings WHERE id = 1 AND default_customer_id = $1)`, id).Scan(&isDefault); err != nil {
			return err
		}
		if isDefault {
			return apperr.Conflict(apperr.CodeInvalidState, "The walk-in customer cannot be deleted.")
		}
		return apperr.NotFound()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// =========================================================== warehouses

type warehouseJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Status  string `json:"status"`
	stamp
}

type warehouseIn struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Status  string `json:"status"`
	ignored
}

const (
	qWhCols   = `x.id, x.name, coalesce(x.address, ''), x.status, x.created_by, coalesce(u.name, 'Unknown'), x.created_at, x.updated_at`
	qWhCount  = `SELECT count(*) FROM warehouses WHERE deleted_at IS NULL AND status = 'Active'`
	qWhList   = `SELECT ` + qWhCols + ` FROM warehouses x LEFT JOIN users u ON u.id = x.created_by WHERE x.deleted_at IS NULL AND x.status = 'Active' ORDER BY x.id LIMIT $1 OFFSET $2`
	qWhInsert = `WITH x AS (INSERT INTO warehouses (name, address, status, created_by) VALUES ($1, $2, $3, NULLIF($4, 0)) RETURNING *) SELECT ` + qWhCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qWhUpdate = `WITH x AS (UPDATE warehouses SET name = $2, address = $3, status = $4, updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING *) SELECT ` + qWhCols + ` FROM x LEFT JOIN users u ON u.id = x.created_by`
	qWhDelete = `UPDATE warehouses SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`
)

func scanWarehouse(row pgx.Row) (warehouseJSON, error) {
	var x warehouseJSON
	err := row.Scan(&x.ID, &x.Name, &x.Address, &x.Status, &x.CreatedBy, &x.CreatedByName, &x.CreatedAt, &x.UpdatedAt)
	return x, err
}

func parseWarehouse(r *http.Request) (warehouseIn, error) {
	var in warehouseIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return in, err
	}
	var err error
	if in.Name, err = requiredText("name", in.Name, 120, "Warehouse name is required."); err != nil {
		return in, err
	}
	if in.Address, err = optionalText("address", in.Address, 500); err != nil {
		return in, err
	}
	in.Status = normStatus(in.Status)
	return in, nil
}

func (a *API) listWarehouses(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	var (
		out   []warehouseJSON
		total int
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qWhCount).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qWhList, p.Limit, p.Offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scanWarehouse(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

func (a *API) createWarehouse(w http.ResponseWriter, r *http.Request) {
	in, err := parseWarehouse(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out warehouseJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var err error
		out, err = scanWarehouse(tx.QueryRow(r.Context(), qWhInsert, in.Name, nullIfEmpty(in.Address), in.Status, principal(r).UserID))
		return err
	})
	if err != nil {
		writeErr(w, r, err, "Warehouse")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (a *API) updateWarehouse(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	in, err := parseWarehouse(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out warehouseJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var err error
		out, err = scanWarehouse(tx.QueryRow(r.Context(), qWhUpdate, id, in.Name, nullIfEmpty(in.Address), in.Status))
		return notFound(err)
	})
	if err != nil {
		writeErr(w, r, err, "Warehouse")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (a *API) deleteWarehouse(w http.ResponseWriter, r *http.Request) {
	a.softDelete(w, r, func(tx tenancy.TenantTx, id int64) (bool, error) {
		tag, err := tx.Exec(r.Context(), qWhDelete, id)
		return tag.RowsAffected() == 1, err
	})
}

// ======================================================= sub-categories

type subCategoryJSON struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	CategoryID int64  `json:"category_id"`
	stamp
	Category struct {
		Name string `json:"name"`
	} `json:"Category"`
}

type subCategoryIn struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	CategoryID any    `json:"categoryId"` // the old form sends a string from a <select>
	ignored
}

const (
	qSubCols  = `x.id, x.name::text, x.status, x.category_id, x.created_by, coalesce(u.name, 'Unknown'), x.created_at, x.updated_at, c.name::text`
	qSubCount = `SELECT count(*) FROM sub_categories x JOIN categories c ON c.id = x.category_id AND c.deleted_at IS NULL WHERE x.deleted_at IS NULL`
	qSubList  = `SELECT ` + qSubCols + ` FROM sub_categories x JOIN categories c ON c.id = x.category_id AND c.deleted_at IS NULL
		LEFT JOIN users u ON u.id = x.created_by WHERE x.deleted_at IS NULL ORDER BY c.name, x.name LIMIT $1 OFFSET $2`
	qSubInsert = `WITH x AS (INSERT INTO sub_categories (name, status, category_id, created_by)
		SELECT $1, $2, c.id, NULLIF($4, 0) FROM categories c WHERE c.id = $3 AND c.deleted_at IS NULL RETURNING *)
		SELECT ` + qSubCols + ` FROM x JOIN categories c ON c.id = x.category_id LEFT JOIN users u ON u.id = x.created_by`
)

func scanSub(row pgx.Row) (subCategoryJSON, error) {
	var x subCategoryJSON
	err := row.Scan(&x.ID, &x.Name, &x.Status, &x.CategoryID, &x.CreatedBy, &x.CreatedByName, &x.CreatedAt, &x.UpdatedAt, &x.Category.Name)
	return x, err
}

func (a *API) listSubCategories(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	var (
		out   []subCategoryJSON
		total int
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qSubCount).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qSubList, p.Limit, p.Offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scanSub(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

func (a *API) createSubCategory(w http.ResponseWriter, r *http.Request) {
	var in subCategoryIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	name, err := requiredText("name", in.Name, 120, "Sub-category name is required.")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	catID, ok := toID(in.CategoryID)
	if !ok {
		httpx.WriteError(w, r, apperr.Invalid("categoryId", "Category is required."))
		return
	}
	var out subCategoryJSON
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var err error
		out, err = scanSub(tx.QueryRow(r.Context(), qSubInsert, name, normStatus(in.Status), catID, principal(r).UserID))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Invalid("categoryId", "Category not found.")
		}
		return err
	})
	if err != nil {
		writeErr(w, r, err, "Sub-category")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}
