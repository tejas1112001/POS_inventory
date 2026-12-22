package reports

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/money"
	"github.com/tejas1112001/POS_inventory/backend/internal/settings"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Expenses (tenant migration 00050, docs/PROFIT_LOSS_REPORT.md): what the
// shop spends besides the goods it sells (rent, salaries, electricity).
// The Profit & loss report takes them off the gross profit. Routes:
//
//   - GET    /api/expenses?startDate=&endDate=&storeId= (expenses:view)
//   - POST   /api/expenses, PUT /api/expenses/{id} and
//     DELETE /api/expenses/{id} (expenses:manage), each audited.
//
// storeId 0 or absent is an expense of the whole shop.

// Expense is one row of expenses.
type Expense struct {
	ID        int64           `json:"id"`
	Date      string          `json:"date"` // YYYY-MM-DD, shop calendar
	Category  string          `json:"category"`
	Amount    decimal.Decimal `json:"amount"`
	StoreID   *int64          `json:"storeId"`
	StoreName string          `json:"storeName"` // "" for the whole shop
	Note      string          `json:"note"`
	CreatedBy string          `json:"createdBy"`
	CreatedAt time.Time       `json:"createdAt"`
}

const (
	maxExpenseCategory = 60
	maxExpenseNote     = 500
)

// maxExpenseAmount keeps an amount inside numeric(18,4) with room to sum.
var maxExpenseAmount = decimal.New(1, 12)

const qExpenses = `SELECT e.id, to_char(e.spent_on, 'YYYY-MM-DD'), e.category, e.amount, e.store_id, coalesce(st.name, ''),
		coalesce(e.note, ''), coalesce(u.name, ''), e.created_at
	FROM expenses e
	LEFT JOIN stores st ON st.id = e.store_id
	LEFT JOIN users u ON u.id = e.created_by
	WHERE e.deleted_at IS NULL AND ($1::date IS NULL OR e.spent_on >= $1) AND ($2::date IS NULL OR e.spent_on <= $2)
		AND ($3 = 0 OR e.store_id = $3)
	ORDER BY e.spent_on DESC, e.id DESC
	LIMIT $4`

// dayRange reads startDate and endDate as calendar days (both included);
// nil is open. Timestamps are cut to their day in the shop's time zone.
func dayRange(r *http.Request, loc *time.Location) (from, to *string, err error) {
	q := r.URL.Query()
	day := func(field string) (*string, error) {
		v := strings.TrimSpace(q.Get(field))
		if v == "" {
			return nil, nil
		}
		if d, err := time.Parse("2006-01-02", v); err == nil {
			s := d.Format("2006-01-02")
			return &s, nil
		}
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			s := t.In(loc).Format("2006-01-02")
			return &s, nil
		}
		return nil, apperr.Invalid(field, "Dates must be YYYY-MM-DD.")
	}
	if from, err = day("startDate"); err != nil {
		return nil, nil, err
	}
	if to, err = day("endDate"); err != nil {
		return nil, nil, err
	}
	return from, to, nil
}

func listExpenses(ctx context.Context, tx tenancy.TenantTx, from, to *string, storeID int64, limit int) ([]Expense, error) {
	rows, err := tx.Query(ctx, qExpenses, from, to, storeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Expense{}
	for rows.Next() {
		var e Expense
		if err := rows.Scan(&e.ID, &e.Date, &e.Category, &e.Amount, &e.StoreID, &e.StoreName, &e.Note, &e.CreatedBy, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// maxExpenseRows caps one expense list; a longer period asks for a
// narrower one.
const maxExpenseRows = 5000

func (a *API) getExpenses(w http.ResponseWriter, r *http.Request) {
	var out []Expense
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		b, err := settings.LoadBusiness(r.Context(), tx)
		if err != nil {
			return err
		}
		from, to, err := dayRange(r, location(b))
		if err != nil {
			return err
		}
		out, err = listExpenses(r.Context(), tx, from, to, queryID(r, "storeId"), maxExpenseRows+1)
		if err != nil {
			return err
		}
		if len(out) > maxExpenseRows {
			return apperr.Invalid("startDate", "There are more than 5000 expenses in this period. Choose a shorter date range.")
		}
		return nil
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type expenseIn struct {
	Date     string          `json:"date"`
	Category string          `json:"category"`
	Amount   decimal.Decimal `json:"amount"`
	StoreID  *int64          `json:"storeId"`
	Note     string          `json:"note"`
}

type cleanExpense struct {
	date     string
	category string
	amount   decimal.Decimal
	storeID  *int64
	note     *string
}

// clean validates the input. The store must exist; the amount is rounded
// to the currency's minor unit.
func (in expenseIn) clean(ctx context.Context, tx tenancy.TenantTx, currency string) (cleanExpense, error) {
	f := map[string]string{}
	c := cleanExpense{category: strings.Join(strings.Fields(in.Category), " ")}
	if d, err := time.Parse("2006-01-02", strings.TrimSpace(in.Date)); err != nil {
		f["date"] = "Choose the day of the expense."
	} else if d.Year() < 2000 || d.Year() > 2100 {
		f["date"] = "Choose a day between 2000 and 2100."
	} else {
		c.date = d.Format("2006-01-02")
	}
	switch n := len([]rune(c.category)); {
	case n == 0:
		f["category"] = "Choose or type a category."
	case n > maxExpenseCategory:
		f["category"] = "At most 60 characters."
	}
	c.amount = in.Amount.Round(money.Exponent(currency))
	switch {
	case !c.amount.IsPositive():
		f["amount"] = "Enter an amount above zero."
	case c.amount.GreaterThanOrEqual(maxExpenseAmount):
		f["amount"] = "The amount is too large."
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > maxExpenseNote {
		f["note"] = "At most 500 characters."
	} else if note != "" {
		c.note = &note
	}
	if in.StoreID != nil && *in.StoreID > 0 {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stores WHERE id = $1 AND deleted_at IS NULL)`, *in.StoreID).Scan(&ok); err != nil {
			return c, err
		}
		if !ok {
			f["storeId"] = "Choose one of the shop's stores."
		}
		c.storeID = in.StoreID
	}
	return c, apperr.Fields(f)
}

func (c cleanExpense) audit() map[string]any {
	m := map[string]any{"date": c.date, "category": c.category, "amount": c.amount, "store_id": c.storeID}
	if c.note != nil {
		m["note"] = *c.note
	}
	return m
}

func (a *API) rw(ctx context.Context, t tenancy.Tenant, fn func(tenancy.TenantTx) error) error {
	return a.d.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadWrite}, fn)
}

func expenseID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.NotFound()
	}
	return id, nil
}

// changeExpense runs fn in a write transaction, writes its audit entry
// and answers with the expense as stored (204 when fn returns id 0).
func (a *API) changeExpense(w http.ResponseWriter, r *http.Request, status int,
	fn func(ctx context.Context, tx tenancy.TenantTx, b settings.Business) (int64, audit.Entry, error)) {
	var out *Expense
	err := a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		ctx := r.Context()
		b, err := settings.LoadBusiness(ctx, tx)
		if err != nil {
			return err
		}
		id, e, err := fn(ctx, tx, b)
		if err != nil {
			return err
		}
		e.ActorID, e.Entity, e.EntityID = principal(r).UserID, "expense", strconv.FormatInt(id, 10)
		e.RequestID, e.UserAgent = httpx.RequestID(ctx), r.UserAgent()
		if err := audit.Write(ctx, tx, e); err != nil {
			return err
		}
		if status == http.StatusNoContent {
			return nil
		}
		var x Expense
		err = tx.QueryRow(ctx, `SELECT e.id, to_char(e.spent_on, 'YYYY-MM-DD'), e.category, e.amount, e.store_id, coalesce(st.name, ''),
				coalesce(e.note, ''), coalesce(u.name, ''), e.created_at
			FROM expenses e LEFT JOIN stores st ON st.id = e.store_id LEFT JOIN users u ON u.id = e.created_by
			WHERE e.id = $1`, id).
			Scan(&x.ID, &x.Date, &x.Category, &x.Amount, &x.StoreID, &x.StoreName, &x.Note, &x.CreatedBy, &x.CreatedAt)
		out = &x
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if out == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	httpx.WriteJSON(w, status, out)
}

func (a *API) createExpense(w http.ResponseWriter, r *http.Request) {
	var in expenseIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.changeExpense(w, r, http.StatusCreated, func(ctx context.Context, tx tenancy.TenantTx, b settings.Business) (int64, audit.Entry, error) {
		c, err := in.clean(ctx, tx, b.Currency)
		if err != nil {
			return 0, audit.Entry{}, err
		}
		var id int64
		uid := principal(r).UserID
		if err := tx.QueryRow(ctx, `INSERT INTO expenses (spent_on, category, amount, store_id, note, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $6) RETURNING id`, c.date, c.category, c.amount, c.storeID, c.note, uid).Scan(&id); err != nil {
			return 0, audit.Entry{}, err
		}
		return id, audit.Entry{Action: "expense.create", After: c.audit()}, nil
	})
}

// loadExpense is the live expense for the audit's "before", locked.
func loadExpense(ctx context.Context, tx tenancy.TenantTx, id int64) (map[string]any, error) {
	var (
		date, category string
		amount         decimal.Decimal
		storeID        *int64
		note           *string
	)
	err := tx.QueryRow(ctx, `SELECT to_char(spent_on, 'YYYY-MM-DD'), category, amount, store_id, note FROM expenses
		WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&date, &category, &amount, &storeID, &note)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound()
	}
	if err != nil {
		return nil, err
	}
	m := map[string]any{"date": date, "category": category, "amount": amount, "store_id": storeID}
	if note != nil {
		m["note"] = *note
	}
	return m, nil
}

func (a *API) updateExpense(w http.ResponseWriter, r *http.Request) {
	id, err := expenseID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in expenseIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.changeExpense(w, r, http.StatusOK, func(ctx context.Context, tx tenancy.TenantTx, b settings.Business) (int64, audit.Entry, error) {
		before, err := loadExpense(ctx, tx, id)
		if err != nil {
			return 0, audit.Entry{}, err
		}
		c, err := in.clean(ctx, tx, b.Currency)
		if err != nil {
			return 0, audit.Entry{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE expenses SET spent_on = $2, category = $3, amount = $4, store_id = $5, note = $6,
			updated_by = $7, updated_at = now() WHERE id = $1`, id, c.date, c.category, c.amount, c.storeID, c.note, principal(r).UserID); err != nil {
			return 0, audit.Entry{}, err
		}
		return id, audit.Entry{Action: "expense.update", Before: before, After: c.audit()}, nil
	})
}

func (a *API) deleteExpense(w http.ResponseWriter, r *http.Request) {
	id, err := expenseID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.changeExpense(w, r, http.StatusNoContent, func(ctx context.Context, tx tenancy.TenantTx, _ settings.Business) (int64, audit.Entry, error) {
		before, err := loadExpense(ctx, tx, id)
		if err != nil {
			return 0, audit.Entry{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE expenses SET deleted_at = now(), updated_by = $2, updated_at = now() WHERE id = $1`,
			id, principal(r).UserID); err != nil {
			return 0, audit.Entry{}, err
		}
		return id, audit.Entry{Action: "expense.delete", Before: before}, nil
	})
}
