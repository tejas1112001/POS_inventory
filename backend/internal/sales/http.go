// Package sales implements checkout, sale edit, void, the sales list and
// invoices (PHASE1_DESIGN step 8; API_CONTRACT C-04, C-10, C-11, S2).
package sales

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/auth"
	"github.com/tejas1112001/POS_inventory/backend/internal/docdate"
	"github.com/tejas1112001/POS_inventory/backend/internal/files"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/idempotency"
	"github.com/tejas1112001/POS_inventory/backend/internal/inventory"
	"github.com/tejas1112001/POS_inventory/backend/internal/mailer"
	"github.com/tejas1112001/POS_inventory/backend/internal/outbox"
	"github.com/tejas1112001/POS_inventory/backend/internal/qty"
	"github.com/tejas1112001/POS_inventory/backend/internal/rbac"
	"github.com/tejas1112001/POS_inventory/backend/internal/receipts"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Deps are the sales dependencies.
type Deps struct {
	Sessions *tenancy.Sessions
	MaxRows  int
	Now      func() time.Time // tests; default time.Now
	// OnReceipt runs after a sale change commits, with the new receipt
	// (the worker renders it ahead of time). Optional.
	OnReceipt func(ctx context.Context, t tenancy.Tenant, receiptID int64)
}

// API holds the handlers.
type API struct{ d Deps }

// New creates the API.
func New(d Deps) *API {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &API{d: d}
}

func tenant(r *http.Request) tenancy.Tenant {
	t, _ := tenancy.TenantFrom(r.Context())
	return t
}

func principal(r *http.Request) auth.Principal {
	p, _ := auth.PrincipalFrom(r.Context())
	return p
}

// ownerScope is the user a principal is limited to: 0 with sales:view_all,
// otherwise the principal (C-10).
func ownerScope(p auth.Principal) int64 {
	if p.Has("sales:view_all") {
		return 0
	}
	return p.UserID
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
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

func queryInt(r *http.Request, name string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get(name)), 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ------------------------------------------------------------------- read

const (
	qSaleFilter = ` FROM sales s WHERE ($1 = 0 OR s.user_id = $1) AND ($2 OR s.status <> 'Void')
		AND ($3 = '' OR s.reference ILIKE $3 OR EXISTS (SELECT 1 FROM customers c WHERE c.id = s.customer_id AND c.name ILIKE $3))
		AND ($4::timestamptz IS NULL OR s.date >= $4) AND ($5::timestamptz IS NULL OR s.date < $5)
		AND ($6 = 0 OR s.store_id = $6) AND ($7 = 0 OR s.customer_id = $7)
		AND ($8 = '' OR ($8 = 'Overdue' AND ` + sqlOverdue + `) OR ($8 <> 'Overdue' AND s.payment_status = $8 AND NOT ` + sqlOverdue + `))
		AND ($9 = '' OR s.status = $9)`
	qSaleCount = `SELECT count(*)` + qSaleFilter
	qSaleIDs   = `SELECT s.id` + qSaleFilter + ` ORDER BY s.date DESC, s.id DESC LIMIT $10 OFFSET $11`
)

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	q := r.URL.Query()
	like := ""
	if s := strings.TrimSpace(q.Get("search")); s != "" {
		like = "%" + escapeLike(s) + "%"
	}
	voided := q.Get("includeVoided") == "true"
	// ?paymentStatus= (Paid, Partial, Unpaid, Overdue) and ?status=
	// (Completed, Pending, Void; Void implies includeVoided). Unknown
	// values are ignored (UI S8).
	payStatus := q.Get("paymentStatus")
	switch payStatus {
	case "Paid", "Partial", "Unpaid", "Overdue":
	default:
		payStatus = ""
	}
	status := q.Get("status")
	switch status {
	case "Void":
		voided = true
	case "Completed", "Pending":
	default:
		status = ""
	}
	scope := ownerScope(principal(r))
	var (
		out   []SaleJSON
		total int
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		s, err := loadSettings(r.Context(), tx)
		if err != nil {
			return err
		}
		from, err := docdate.Bound(q.Get("startDate"), s.loc, false)
		if err != nil {
			return err
		}
		to, err := docdate.Bound(q.Get("endDate"), s.loc, true)
		if err != nil {
			return err
		}
		args := []any{scope, voided, like, from, to, queryInt(r, "storeId"), queryInt(r, "customerId"), payStatus, status}
		if err := tx.QueryRow(r.Context(), qSaleCount, args...).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qSaleIDs, append(args, p.Limit, p.Offset)...)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		out, err = load(r.Context(), tx, ids)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	scope := ownerScope(principal(r))
	var (
		out   SaleJSON
		found bool
	)
	err = a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var err error
		out, found, err = loadOne(r.Context(), tx, id)
		return err
	})
	if err == nil && (!found || (scope != 0 && out.UserID != scope)) {
		err = apperr.NotFound()
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// InvoiceJSON is the old /api/invoices row.
type InvoiceJSON struct {
	ID        int64           `json:"id"`
	InvoiceNo string          `json:"invoiceNo"`
	Customer  invoiceCustomer `json:"customer"`
	DueDate   string          `json:"dueDate"`
	Amount    decimal.Decimal `json:"amount"`
	Paid      decimal.Decimal `json:"paid"`
	AmountDue decimal.Decimal `json:"amountDue"`
	Status    string          `json:"status"`
}

type invoiceCustomer struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

const (
	qInvoiceFilter = ` FROM sales s WHERE s.status <> 'Void' AND ($1 = 0 OR s.user_id = $1)`
	qInvoices      = `SELECT s.id, s.reference, s.date, s.due_date, s.total, s.paid, s.due,
			CASE WHEN ` + sqlOverdue + ` THEN 'Overdue' ELSE s.payment_status END, c.name, c.image_file_id, s.customer_id
		FROM sales s LEFT JOIN customers c ON c.id = s.customer_id
		WHERE s.status <> 'Void' AND ($1 = 0 OR s.user_id = $1)
		ORDER BY s.date DESC, s.id DESC LIMIT $2 OFFSET $3`
)

// invoices lists non-void sales as invoices, own-only without
// sales:view_all (C-10).
func (a *API) invoices(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	scope := ownerScope(principal(r))
	var (
		out   []InvoiceJSON
		total int
	)
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		s, err := loadSettings(r.Context(), tx)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `SELECT count(*)`+qInvoiceFilter, scope).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qInvoices, scope, p.Limit, p.Offset)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var (
				inv    InvoiceJSON
				date   time.Time
				due    *time.Time
				name   *string
				custID int64
				img    *uuid.UUID
			)
			if err := rows.Scan(&inv.ID, &inv.InvoiceNo, &date, &due, &inv.Amount, &inv.Paid, &inv.AmountDue, &inv.Status, &name, &img, &custID); err != nil {
				return err
			}
			inv.DueDate = date.In(s.loc).Format("02 Jan 2006")
			if due != nil {
				inv.DueDate = due.UTC().Format("02 Jan 2006")
			}
			inv.Customer = invoiceCustomer{ID: custID, Name: "N/A"}
			if name != nil {
				inv.Customer.Name = *name
				if img != nil {
					inv.Customer.Avatar = files.URL(*img, files.PurposeCustomerImage)
				}
			}
			out = append(out, inv)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

// ----------------------------------------------------------------- create

const qInsertSale = `INSERT INTO sales (reference, date, status, payment_status, payment_method, payment_note, note,
		subtotal, discount, tax, shipping, total, paid, due, tendered, change_due, currency,
		customer_id, store_id, user_id, receipt_email, due_date, ` + gstCols + `)
	VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8, $9, $10, $11, $12, $13, $14, $15, $16, $17,
		$18, $19, $20, NULLIF($21, ''), $22, $23, $24, $25, $26, $27, $28, $29, $30, $31)
	RETURNING id`

// saleExtra is what an exchange (A20) hands insertSale: the new goods
// already priced, the stock rows already locked (with the return's), and
// the exchange payment linked to the return.
type saleExtra struct {
	priced   *priced
	keys     []inventory.Key
	deltas   map[inventory.Key]qty.Q
	exchange *payLine
}

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	key, err := idempotency.Key(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	hash := idempotency.Hash(r, "")
	var in saleIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	sum := hash()
	c, err := validate(in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p := principal(r)
	now := a.d.Now()
	var (
		out       SaleJSON
		again     *idempotency.Replay
		receiptID int64
	)
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		ctx := r.Context()
		if key != "" {
			var err error
			if again, err = idempotency.Claim(ctx, tx, p.UserID, key, sum); err != nil || again != nil {
				return err
			}
		}
		s, err := loadSettings(ctx, tx)
		if err != nil {
			return err
		}
		id, rid, _, err := a.insertSale(r, tx, p, c, s, now, saleExtra{})
		if err != nil {
			return err
		}
		receiptID = rid
		var found bool
		if out, found, err = loadOne(ctx, tx, id); err != nil || !found {
			return orInternal(err)
		}
		if key != "" {
			return idempotency.Store(ctx, tx, p.UserID, key, http.StatusCreated, out)
		}
		return nil
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if again != nil {
		idempotency.Write(w, again)
		return
	}
	a.afterCommit(r, receiptID)
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// insertSale records a sale in the caller's transaction: lines, payments
// (store credit is taken off the customer's balance), stock out, receipt
// and receipt email. It returns the sale's ID, its receipt's ID and its
// reference.
func (a *API) insertSale(r *http.Request, tx tenancy.TenantTx, p auth.Principal, c cleanSale, s settings, now time.Time, x saleExtra) (int64, int64, string, error) {
	ctx := r.Context()
	ms, err := loadMethods(ctx, tx)
	if err != nil {
		return 0, 0, "", err
	}
	if err := ms.check(&c, nil); err != nil {
		return 0, 0, "", err
	}
	date, err := docdate.Parse(c.date, s.loc, now)
	if err != nil {
		return 0, 0, "", err
	}
	cust, err := checkParties(ctx, tx, c, s)
	if err != nil {
		return 0, 0, "", err
	}
	// M3: the sale's tax identity decides its split (an exchange priced
	// its new goods with the same one).
	tc, err := taxContext(ctx, tx, c.storeID, cust, c.place, s)
	if err != nil {
		return 0, 0, "", err
	}
	s.split = tc.split
	var pr priced
	if x.priced != nil {
		pr = *x.priced
	} else {
		byID, err := resolve(ctx, tx, c.lines, c.storeID)
		if err != nil {
			return 0, 0, "", err
		}
		if pr, err = price(c, byID, s, p, nil); err != nil {
			return 0, 0, "", err
		}
	}
	keys, deltas := x.keys, x.deltas
	if keys == nil {
		deltas = map[inventory.Key]qty.Q{}
		for _, l := range pr.lines {
			k := inventory.Key{Store: c.storeID, Variant: l.v.id}
			deltas[k] = deltas[k].Sub(l.qty)
		}
		// Lock stock first, then the counter: the counter row serialises
		// checkouts, so it is held for the shortest time.
		if keys, _, err = inventory.Lock(ctx, tx, deltas, skuMap(pr)); err != nil {
			return 0, 0, "", err
		}
	}
	// Industry P3 item 3: tracked lines are filled from batches, earliest
	// expiry first; the batch rows are locked after the stock rows.
	sb, err := allocateBatches(ctx, tx, c.storeID, pr, true)
	if err != nil {
		return 0, 0, "", err
	}
	ref, err := saleReference(ctx, tx, s, c.storeID, date)
	if err != nil {
		return 0, 0, "", err
	}
	status := c.status
	if status == "" {
		status = "Completed"
	}
	var custName string
	var custEmail *string
	if err := tx.QueryRow(ctx, `SELECT name, email::text FROM customers WHERE id = $1`, cust).Scan(&custName, &custEmail); err != nil {
		return 0, 0, "", err
	}
	// Receipt email: the address the cashier typed, else the customer's.
	receiptTo := deref(c.receiptEmail)
	if receiptTo == "" && custEmail != nil && mailer.ValidEmail(*custEmail) {
		receiptTo = *custEmail
	}
	if x.exchange != nil {
		c.payments = append([]payLine{*x.exchange}, c.payments...)
	}
	if msg := tc.interStateProblem(pr.quote.Total, s.currency); msg != "" {
		return 0, 0, "", apperr.Invalid("customerId", msg)
	}
	st, err := settle(pr.quote.Total, c, s.currency)
	if err != nil {
		return 0, 0, "", err
	}
	// Credit applies to completed sales: a pending order is not handed
	// over yet, so it is neither checked nor given a due date.
	var due *time.Time
	if st.due.IsPositive() && status == "Completed" {
		if err := ms.creditOn(); err != nil {
			return 0, 0, "", err
		}
		if err := creditCheck(ctx, tx, p, s, cust, 0, c.customerID != 0, st.due); err != nil {
			return 0, 0, "", err
		}
		if due, err = dueDate(c.dueDate, date, s.loc); err != nil {
			return 0, 0, "", err
		}
	}
	ms.name(st.rows)
	var id int64
	args := append([]any{ref, date, status, st.status, st.methodLabel(c.paymentMethod), deref(c.paymentNote),
		deref(c.note), pr.quote.Subtotal, pr.quote.Discount, pr.quote.Tax, pr.quote.Shipping, pr.quote.Total,
		st.paid, st.due, st.tendered, st.chg, s.currency, cust, c.storeID, p.UserID, receiptTo, due}, tc.values()...)
	if err := tx.QueryRow(ctx, qInsertSale, args...).Scan(&id); err != nil {
		return 0, 0, "", err
	}
	if err := writePayments(ctx, tx, id, p.UserID, date, st.rows); err != nil {
		return 0, 0, "", err
	}
	if err := spendCredit(ctx, tx, s, cust, id, p.UserID, creditPayments(st.rows)); err != nil {
		return 0, 0, "", err
	}
	itemIDs, err := insertItems(ctx, tx, id, pr, sb)
	if err != nil {
		return 0, 0, "", err
	}
	if err := insertSoldBatches(ctx, tx, itemIDs, sb); err != nil {
		return 0, 0, "", err
	}
	if err := inventory.ApplyBatched(ctx, tx, keys, deltas, sb.alloc, inventory.ReasonSale, inventory.Ref{Type: "sale", ID: id}, p.UserID); err != nil {
		return 0, 0, "", err
	}
	receiptID, err := receipts.Create(ctx, tx, id, 1)
	if err != nil {
		return 0, 0, "", err
	}
	if receiptTo != "" {
		if _, err := outbox.Enqueue(ctx, tx, outbox.Item{Key: fmt.Sprintf("sale:%d:receipt", id), Kind: outbox.KindReceipt,
			To: receiptTo, ToName: custName, Template: "receipt", ReceiptID: receiptID,
			Data: map[string]any{"sale_id": id, "receipt_id": receiptID}}); err != nil {
			return 0, 0, "", err
		}
	}
	if len(pr.overrides) > 0 {
		if err := audit.Write(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "sale.price_override", Entity: "sale",
			EntityID: strconv.FormatInt(id, 10), After: map[string]any{"reference": ref, "lines": pr.overrides},
			RequestID: httpx.RequestID(ctx), UserAgent: r.UserAgent()}); err != nil {
			return 0, 0, "", err
		}
	}
	return id, receiptID, ref, nil
}

func (a *API) afterCommit(r *http.Request, receiptID int64) {
	if a.d.OnReceipt != nil && receiptID > 0 {
		a.d.OnReceipt(context.WithoutCancel(r.Context()), tenant(r), receiptID)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func orInternal(err error) error {
	if err != nil {
		return err
	}
	return apperr.Internal(nil)
}

// ------------------------------------------------------------------- edit

type saleRow struct {
	userID, storeID     int64
	status              string
	paid                decimal.Decimal
	tendered            *decimal.Decimal
	date                time.Time
	method, pnote, note *string
	email               *string
	total, due          decimal.Decimal
	dueDate             *time.Time
}

const qLockSale = `SELECT user_id, store_id, status, paid, tendered, date, payment_method, payment_note, note,
		receipt_email::text, total, due, due_date FROM sales WHERE id = $1 FOR UPDATE`

// lockSale locks a sale the principal may change (own-only without
// sales:view_all; others' sales are reported as not found).
func lockSale(ctx context.Context, tx tenancy.TenantTx, id int64, p auth.Principal) (saleRow, error) {
	var s saleRow
	err := tx.QueryRow(ctx, qLockSale, id).Scan(&s.userID, &s.storeID, &s.status, &s.paid, &s.tendered, &s.date,
		&s.method, &s.pnote, &s.note, &s.email, &s.total, &s.due, &s.dueDate)
	if isNoRows(err) {
		return s, apperr.NotFound()
	}
	if err != nil {
		return s, err
	}
	if scope := ownerScope(p); scope != 0 && s.userID != scope {
		return s, apperr.NotFound()
	}
	return s, nil
}

type oldItem struct {
	variantID     *int64
	qty           qty.Q
	unit, catalog decimal.Decimal
}

func oldItems(ctx context.Context, tx tenancy.TenantTx, saleID int64) ([]oldItem, error) {
	rows, err := tx.Query(ctx, `SELECT variant_id, quantity, unit_price, catalog_price FROM order_items WHERE sale_id = $1 ORDER BY id`, saleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []oldItem
	for rows.Next() {
		var o oldItem
		if err := rows.Scan(&o.variantID, &o.qty, &o.unit, &o.catalog); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func keepPtr(v, old *string) *string {
	if v != nil {
		return v
	}
	return old
}

func keep(v, old *string) string {
	if v != nil {
		return *v
	}
	return deref(old)
}

const qUpdateSale = `UPDATE sales SET date = $2, status = $3, payment_status = $4, payment_method = NULLIF($5, ''),
		payment_note = NULLIF($6, ''), note = NULLIF($7, ''), subtotal = $8, discount = $9, tax = $10, shipping = $11,
		total = $12, paid = $13, due = $14, tendered = $15, change_due = $16, customer_id = $17, store_id = $18,
		receipt_email = NULLIF($19, ''), updated_by = $20, due_date = $21, version = version + 1, updated_at = now()
	WHERE id = $1 RETURNING version`

// update replaces a sale's lines and recomputes it. The original biller
// stays on the sale and the editor is recorded in updated_by (Q-10).
func (a *API) update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in saleIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	c, err := validate(in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p := principal(r)
	now := a.d.Now()
	var (
		out       SaleJSON
		receiptID int64
	)
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		ctx := r.Context()
		old, err := lockSale(ctx, tx, id, p)
		if err != nil {
			return err
		}
		if old.status == "Void" {
			return apperr.Conflict(apperr.CodeInvalidState, "A voided sale cannot be edited.")
		}
		if err := refuseIfReturned(ctx, tx, id, "edited"); err != nil {
			return err
		}
		if err := refuseIfCollected(ctx, tx, id, "edited"); err != nil {
			return err
		}
		if err := refuseIfExchanged(ctx, tx, id, "edited"); err != nil {
			return err
		}
		for _, pl := range c.payments {
			if pl.method == MethodStoreCredit {
				return apperr.Invalid("payments", "Store credit can be used only when the sale is made.")
			}
		}
		s, err := loadSettings(ctx, tx)
		if err != nil {
			return err
		}
		date := old.date
		if c.date != "" {
			if date, err = docdate.Parse(c.date, s.loc, now); err != nil {
				return err
			}
		}
		cust, err := checkParties(ctx, tx, c, s)
		if err != nil {
			return err
		}
		// M3: an edit keeps the sale's place of supply unless it names one.
		place := c.place
		if place == "" {
			var old *string
			if err := tx.QueryRow(ctx, `SELECT place_of_supply FROM sales WHERE id = $1`, id).Scan(&old); err != nil {
				return err
			}
			place = deref(old)
		}
		tc, err := taxContext(ctx, tx, c.storeID, cust, place, s)
		if err != nil {
			return err
		}
		s.split = tc.split
		items, err := oldItems(ctx, tx, id)
		if err != nil {
			return err
		}
		prior := map[priorPrice]decimal.Decimal{}
		deltas := map[inventory.Key]qty.Q{}
		for _, o := range items {
			if o.variantID != nil {
				prior[priorPrice{*o.variantID, o.unit.String()}] = o.catalog
				k := inventory.Key{Store: old.storeID, Variant: *o.variantID}
				deltas[k] = deltas[k].Add(o.qty)
			}
		}
		byID, err := resolve(ctx, tx, c.lines, c.storeID)
		if err != nil {
			return err
		}
		pr, err := price(c, byID, s, p, prior)
		if err != nil {
			return err
		}
		if err := refuseIfBatched(ctx, tx, id, items, pr); err != nil {
			return err
		}
		for _, l := range pr.lines {
			k := inventory.Key{Store: c.storeID, Variant: l.v.id}
			deltas[k] = deltas[k].Sub(l.qty)
		}
		if err := inventory.LockAndApply(ctx, tx, deltas, skuMap(pr), inventory.ReasonSaleEdit, inventory.Ref{Type: "sale", ID: id}, p.UserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM order_items WHERE sale_id = $1`, id); err != nil {
			return err
		}
		// An edit never has tracked lines (refuseIfBatched): the MRP is the variant's.
		if _, err := insertItems(ctx, tx, id, pr, saleBatches{}); err != nil {
			return err
		}
		if msg := tc.interStateProblem(pr.quote.Total, s.currency); msg != "" {
			return apperr.Invalid("customerId", msg)
		}
		if _, err := tx.Exec(ctx, `UPDATE sales SET (`+gstCols+`) = ($2, $3, $4, $5, $6, $7, $8, $9, $10) WHERE id = $1`,
			append([]any{id}, tc.values()...)...); err != nil {
			return err
		}
		status := c.status
		if status == "" {
			status = old.status
		}
		// Without new payment fields the old payments stay (split kept) as
		// long as they still fit the new total.
		kept, err := ownPayments(ctx, tx, id)
		if err != nil {
			return err
		}
		if c.payments == nil && c.paid == nil {
			if old.paid.LessThanOrEqual(pr.quote.Total) {
				c.payments = kept
			} else {
				v := pr.quote.Total
				c.paid = &v
				if len(kept) > 0 && c.paymentMethod == nil {
					m := kept[0].method
					c.paymentMethod = &m
				}
			}
		}
		if c.tendered == nil && c.payments == nil {
			c.tendered = old.tendered
		}
		// A method the sale already has stays allowed after it is turned off.
		ms, err := loadMethods(ctx, tx)
		if err != nil {
			return err
		}
		had := map[string]bool{}
		for _, l := range kept {
			had[l.method] = true
		}
		if err := ms.check(&c, had); err != nil {
			return err
		}
		st, err := settle(pr.quote.Total, c, s.currency)
		if err != nil {
			return err
		}
		due := old.dueDate
		if st.due.IsPositive() && status == "Completed" {
			if st.due.GreaterThan(old.due) || old.status != "Completed" {
				if err := ms.creditOn(); err != nil {
					return err
				}
				if err := creditCheck(ctx, tx, p, s, cust, id, c.customerID != 0, st.due); err != nil {
					return err
				}
			}
			if c.dueDate != "" || due == nil {
				if due, err = dueDate(c.dueDate, date, s.loc); err != nil {
					return err
				}
			}
		} else {
			due = nil
		}
		var version int
		if err := tx.QueryRow(ctx, qUpdateSale, id, date, status, st.status, st.methodLabel(keepPtr(c.paymentMethod, old.method)),
			keep(c.paymentNote, old.pnote), keep(c.note, old.note), pr.quote.Subtotal, pr.quote.Discount, pr.quote.Tax,
			pr.quote.Shipping, pr.quote.Total, st.paid, st.due, st.tendered, st.chg, cust, c.storeID,
			keep(c.receiptEmail, old.email), p.UserID, due).Scan(&version); err != nil {
			return err
		}
		ms.name(st.rows)
		if err := writePayments(ctx, tx, id, p.UserID, date, st.rows); err != nil {
			return err
		}
		if receiptID, err = receipts.Create(ctx, tx, id, version); err != nil {
			return err
		}
		meta := audit.Entry{ActorID: p.UserID, Entity: "sale", EntityID: strconv.FormatInt(id, 10),
			RequestID: httpx.RequestID(ctx), UserAgent: r.UserAgent()}
		e := meta
		e.Action = "sale.update"
		e.Before = map[string]any{"total": old.total, "paid": old.paid, "store_id": old.storeID, "lines": len(items)}
		e.After = map[string]any{"total": pr.quote.Total, "paid": st.paid, "store_id": c.storeID, "lines": len(pr.lines)}
		if err := audit.Write(ctx, tx, e); err != nil {
			return err
		}
		if len(pr.overrides) > 0 {
			e := meta
			e.Action, e.After = "sale.price_override", map[string]any{"lines": pr.overrides}
			if err := audit.Write(ctx, tx, e); err != nil {
				return err
			}
		}
		var found bool
		out, found, err = loadOne(ctx, tx, id)
		if err != nil || !found {
			return orInternal(err)
		}
		return nil
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.afterCommit(r, receiptID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

// refuseIfReturned stops an edit or void of a sale with returns: an edit
// would replace the lines the returns point to, and a void would restock
// goods that already came back. The caller holds the sale's row lock,
// which every return takes first.
func refuseIfReturned(ctx context.Context, tx tenancy.TenantTx, saleID int64, action string) error {
	var returned bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sale_returns WHERE sale_id = $1)`, saleID).Scan(&returned); err != nil {
		return err
	}
	if returned {
		return apperr.Conflict(apperr.CodeInvalidState, "This sale has returns and cannot be "+action+".")
	}
	return nil
}

// ------------------------------------------------------------------- void

// void is DELETE /api/sales/{id}: the sale is kept with status Void and its
// stock goes back (C-11). Voiding twice is a no-op.
func (a *API) void(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if len([]rune(reason)) > 500 {
		httpx.WriteError(w, r, apperr.Invalid("reason", "Reason must be at most 500 characters."))
		return
	}
	p := principal(r)
	var receiptID int64
	err = a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		ctx := r.Context()
		old, err := lockSale(ctx, tx, id, p)
		if err != nil || old.status == "Void" {
			return err
		}
		if err := refuseIfReturned(ctx, tx, id, "voided"); err != nil {
			return err
		}
		if err := refuseIfCollected(ctx, tx, id, "voided"); err != nil {
			return err
		}
		if err := refuseIfExchanged(ctx, tx, id, "voided"); err != nil {
			return err
		}
		items, err := oldItems(ctx, tx, id)
		if err != nil {
			return err
		}
		deltas := map[inventory.Key]qty.Q{}
		for _, o := range items {
			if o.variantID != nil {
				k := inventory.Key{Store: old.storeID, Variant: *o.variantID}
				deltas[k] = deltas[k].Add(o.qty)
			}
		}
		// Industry P3 item 3: each unit goes back to the batch it came from.
		alloc, err := voidBatches(ctx, tx, id, old.storeID)
		if err != nil {
			return err
		}
		keys, _, err := inventory.Lock(ctx, tx, deltas, nil)
		if err != nil {
			return err
		}
		if err := inventory.ApplyBatched(ctx, tx, keys, deltas, alloc, inventory.ReasonSaleVoid, inventory.Ref{Type: "sale", ID: id}, p.UserID); err != nil {
			return err
		}
		var version int
		if err := tx.QueryRow(ctx, `UPDATE sales SET status = 'Void', voided_at = now(), voided_by = $2, void_reason = NULLIF($3, ''),
			updated_by = $2, version = version + 1, updated_at = now() WHERE id = $1 RETURNING version`, id, p.UserID, reason).Scan(&version); err != nil {
			return err
		}
		// The void gets its own receipt version, rendered with a VOID mark.
		if receiptID, err = receipts.Create(ctx, tx, id, version); err != nil {
			return err
		}
		return audit.Write(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "sale.void", Entity: "sale",
			EntityID: strconv.FormatInt(id, 10), Before: map[string]any{"total": old.total, "status": old.status},
			After: map[string]any{"reason": reason}, RequestID: httpx.RequestID(ctx), UserAgent: r.UserAgent()})
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.afterCommit(r, receiptID)
	w.WriteHeader(http.StatusNoContent)
}

// ------------------------------------------------------------------ mount

// Mount registers the sales, returns and invoice routes.
func (a *API) Mount(rt *rbac.Router) {
	req := rbac.Require
	rt.Handle(http.MethodGet, "/sales", req("sales", "view"), a.list)
	rt.Handle(http.MethodGet, "/sales/returns", req("sales_returns", "view"), a.listReturns)
	rt.Handle(http.MethodPost, "/sales/returns", req("sales_returns", "create"), a.createReturn)
	rt.Handle(http.MethodPost, "/sales/exchanges", req("sales_returns", "create"), a.exchange) // industry P1 item 9 (A20)
	rt.Handle(http.MethodGet, "/sales/returns/{id}", req("sales_returns", "view"), a.getReturn)
	rt.Handle(http.MethodGet, "/sales/{id}", req("sales", "view"), a.get)
	rt.Handle(http.MethodPost, "/sales", req("sales", "create"), a.create)
	rt.Handle(http.MethodPost, "/sales/quote", req("sales", "create"), a.quote)
	rt.Handle(http.MethodPut, "/sales/{id}", req("sales", "edit"), a.update)
	rt.Handle(http.MethodDelete, "/sales/{id}", req("sales", "delete"), a.void)
	rt.Handle(http.MethodGet, "/invoices", req("invoices", "view"), a.invoices)
	// Customer dues (S10 item 5).
	rt.Handle(http.MethodGet, "/customers/{id}/dues", req("customers", "view"), a.dues)
	rt.Handle(http.MethodGet, "/customers/{id}/payments", req("customers", "view"), a.customerPayments)
	rt.Handle(http.MethodPost, "/customers/{id}/payments", req("customers", "collect"), a.collect)
	rt.Handle(http.MethodGet, "/customers/{id}/statement", req("customers", "view"), a.statement)
	rt.Handle(http.MethodPut, "/customers/{id}/credit-limit", req("customers", "credit_limit"), a.setCreditLimit)
	// Industry P1 item 9: store credit (A21) and the return policy (A18).
	rt.Handle(http.MethodGet, "/customers/{id}/store-credit", req("customers", "view"), a.storeCredit)
	rt.Handle(http.MethodPost, "/customers/{id}/store-credit/adjust", req("customers", "store_credit"), a.adjustCredit)
	rt.Handle(http.MethodGet, "/settings/returns", req("settings", "view"), a.getPolicy)
	rt.Handle(http.MethodPut, "/settings/returns", req("settings", "edit"), a.putPolicy)
	rt.Handle(http.MethodPost, "/customer-payments/{id}/reverse", req("customers", "collect"), a.reverse)
	// The shop's payment methods (methods.go).
	rt.Handle(http.MethodGet, "/payment-methods", rbac.Authenticated(), a.getMethods)
	rt.Handle(http.MethodPost, "/payment-methods", req("settings", "edit"), a.createMethod)
	rt.Handle(http.MethodPut, "/payment-methods/order", req("settings", "edit"), a.orderMethods)
	rt.Handle(http.MethodPut, "/payment-methods/{id}", req("settings", "edit"), a.updateMethod)
	// Held bills (S10 item 7).
	rt.Handle(http.MethodGet, "/held-carts", req("pos", "create"), a.listHeld)
	rt.Handle(http.MethodPost, "/held-carts", req("pos", "create"), a.hold)
	rt.Handle(http.MethodPost, "/held-carts/{id}/recall", req("pos", "create"), a.take("recall"))
	rt.Handle(http.MethodDelete, "/held-carts/{id}", req("pos", "create"), a.take("discard"))
}
