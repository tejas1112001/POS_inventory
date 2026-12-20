package sales

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Payment methods of the shop (migration 00049): which ones the till
// offers, under which name and in which order. Routes:
//
//   - GET  /api/payment-methods (any signed-in user: the till, dues and
//     returns screens all need the list), in the shop's order, turned-off
//     ones included.
//   - POST /api/payment-methods, PUT /api/payment-methods/{id} and
//     PUT /api/payment-methods/order (settings:edit).
//
// The code never changes and nothing is deleted, so old sales always
// resolve. "credit" is the part of a sale put on the customer's account
// and keeps its own rules (creditCheck). Exchange and store credit are
// offered by the till itself and are not in the list.

// PaymentMethod is one row of payment_methods.
type PaymentMethod struct {
	ID           int64  `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	Icon         string `json:"icon"`
	Active       bool   `json:"active"`
	AskReference bool   `json:"askReference"`
	SortOrder    int    `json:"sortOrder"`
	BuiltIn      bool   `json:"builtIn"`
}

const (
	maxMethods       = 30
	maxMethodNameLen = 40
	maxMethodCodeLen = 20
)

// methodIcons are the pictures the till knows.
var methodIcons = []string{"cash", "upi", "card", "credit", "cheque", "bank", "points", "wallet", "qr", "gift"}

// methodSet is the shop's methods by code.
type methodSet map[string]PaymentMethod

const qMethods = `SELECT id, code, name, icon, active, ask_reference, sort_order FROM payment_methods ORDER BY sort_order, id`

func listMethods(ctx context.Context, tx tenancy.TenantTx) ([]PaymentMethod, error) {
	rows, err := tx.Query(ctx, qMethods)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PaymentMethod{}
	for rows.Next() {
		var m PaymentMethod
		if err := rows.Scan(&m.ID, &m.Code, &m.Name, &m.Icon, &m.Active, &m.AskReference, &m.SortOrder); err != nil {
			return nil, err
		}
		m.BuiltIn = saleMethods[m.Code]
		out = append(out, m)
	}
	return out, rows.Err()
}

func loadMethods(ctx context.Context, tx tenancy.TenantTx) (methodSet, error) {
	l, err := listMethods(ctx, tx)
	if err != nil {
		return nil, err
	}
	ms := make(methodSet, len(l))
	for _, m := range l {
		ms[m.Code] = m
	}
	return ms, nil
}

const unknownMethod = "Choose one of the shop's payment methods."

func (ms methodSet) offMessage(code string) string {
	return ms[code].Name + " is turned off in Settings, Payments. Choose another payment method."
}

// usable is the problem with taking a payment by code ("" = none). kept
// are the methods a sale being edited already has: they stay allowed.
func (ms methodSet) usable(code string, kept map[string]bool) string {
	m, ok := ms[code]
	switch {
	case !ok:
		return unknownMethod
	case !m.Active && !kept[code]:
		return ms.offMessage(code)
	}
	return ""
}

// check refuses payments by a method the shop does not have or has turned
// off, and resolves the old payment_method text (c.method). The on-account
// part is checked by creditOn, once what is due is known.
func (ms methodSet) check(c *cleanSale, kept map[string]bool) error {
	f := fieldErrs{}
	for i, p := range c.payments {
		if p.method == MethodCredit || p.method == MethodStoreCredit {
			continue
		}
		if msg := ms.usable(p.method, kept); msg != "" {
			f[fmt.Sprintf("payments[%d].method", i)] = msg
		}
	}
	if c.payments == nil {
		code, ok := ms.resolve(deref(c.paymentMethod))
		msg := unknownMethod
		if ok {
			msg = ms.usable(code, kept)
		}
		if msg != "" {
			f["payment_method"] = msg
		}
		c.method = code
	}
	return f.err()
}

// resolve turns the old free-text payment_method into a code: a code of
// the shop as it is ("credit" means card there, see MapMethod), else the
// built-in it names. Text that names no method is refused, not taken as
// cash.
func (ms methodSet) resolve(s string) (string, bool) {
	l := strings.ToLower(strings.TrimSpace(s))
	if l == "" {
		return MethodCash, true
	}
	if _, ok := ms[l]; ok && l != MethodCredit {
		return l, true
	}
	code := MapMethod(l)
	return code, code != MethodCash || strings.Contains(l, MethodCash)
}

// creditOn refuses a sale with something left on account while the shop
// has Credit turned off.
func (ms methodSet) creditOn() error {
	if ms[MethodCredit].Active {
		return nil
	}
	return apperr.Invalid("payments", ms[MethodCredit].Name+" is turned off in Settings, Payments. Take the full amount.")
}

// name fills in the name each payment is stored with.
func (ms methodSet) name(rows []payLine) {
	for i := range rows {
		if rows[i].name == "" {
			rows[i].name = ms[rows[i].method].Name
		}
	}
}

// ------------------------------------------------------------------ routes

func (a *API) getMethods(w http.ResponseWriter, r *http.Request) {
	var out []PaymentMethod
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		var err error
		out, err = listMethods(r.Context(), tx)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type methodIn struct {
	Name         *string `json:"name"`
	Icon         *string `json:"icon"`
	Active       *bool   `json:"active"`
	AskReference *bool   `json:"askReference"`
}

// apply puts the keys sent on m and validates the result against the
// shop's other methods.
func (in methodIn) apply(m *PaymentMethod, all []PaymentMethod) error {
	f := fieldErrs{}
	if in.Name != nil {
		m.Name = strings.Join(strings.Fields(*in.Name), " ")
	}
	switch n := len([]rune(m.Name)); {
	case n == 0:
		f["name"] = "Enter a name."
	case n > maxMethodNameLen:
		f["name"] = fmt.Sprintf("At most %d characters.", maxMethodNameLen)
	case strings.EqualFold(m.Name, "Store credit"), strings.EqualFold(m.Name, "Exchange"):
		f["name"] = "The till already uses this name. Choose another one."
	case slices.ContainsFunc(all, func(o PaymentMethod) bool { return o.ID != m.ID && strings.EqualFold(o.Name, m.Name) }):
		f["name"] = "There is already a payment method with this name."
	}
	if in.Icon != nil {
		m.Icon = *in.Icon
	}
	if !slices.Contains(methodIcons, m.Icon) {
		f["icon"] = "Choose one of the icons."
	}
	if in.Active != nil {
		m.Active = *in.Active
	}
	if m.Code == MethodCash && !m.Active {
		f["active"] = "Cash cannot be turned off."
	}
	if in.AskReference != nil {
		m.AskReference = *in.AskReference
	}
	if m.AskReference && (m.Code == MethodCash || m.Code == MethodCredit) {
		f["askReference"] = m.Name + " has no reference."
	}
	return f.err()
}

// methodCode makes the code of a new method from its name ("Paytm Wallet"
// is paytm_wallet), with a number when that code is taken.
func methodCode(name string, all []PaymentMethod) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9' && b.Len() > 0:
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	base := b.String()
	base = strings.Trim(base[:min(len(base), maxMethodCodeLen-3)], "_")
	if base == "" {
		base = "method"
	}
	taken := func(c string) bool {
		return c == MethodExchange || c == MethodStoreCredit || saleMethods[c] ||
			slices.ContainsFunc(all, func(m PaymentMethod) bool { return m.Code == c })
	}
	code := base
	for n := 2; taken(code); n++ {
		code = fmt.Sprintf("%s_%d", base, n)
	}
	return code
}

func methodMap(m PaymentMethod) map[string]any {
	return map[string]any{"code": m.Code, "name": m.Name, "icon": m.Icon, "active": m.Active, "askReference": m.AskReference}
}

// changeMethods runs fn with the shop's methods, one change at a time, and
// answers with the list after it.
func (a *API) changeMethods(w http.ResponseWriter, r *http.Request, status int,
	fn func(ctx context.Context, tx tenancy.TenantTx, all []PaymentMethod) (audit.Entry, error)) {
	var out []PaymentMethod
	err := a.rw(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		ctx := r.Context()
		if _, err := tx.Exec(ctx, `SELECT 1 FROM settings WHERE id = 1 FOR UPDATE`); err != nil {
			return err
		}
		all, err := listMethods(ctx, tx)
		if err != nil {
			return err
		}
		e, err := fn(ctx, tx, all)
		if err != nil {
			return err
		}
		e.ActorID, e.Entity, e.RequestID, e.UserAgent = principal(r).UserID, "payment_method", httpx.RequestID(ctx), r.UserAgent()
		if err := audit.Write(ctx, tx, e); err != nil {
			return err
		}
		out, err = listMethods(ctx, tx)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, status, out)
}

const qInsertMethod = `INSERT INTO payment_methods (code, name, icon, active, ask_reference, sort_order)
	VALUES ($1, $2, $3, $4, $5, (SELECT coalesce(max(sort_order), 0) + 1 FROM payment_methods)) RETURNING id`

func (a *API) createMethod(w http.ResponseWriter, r *http.Request) {
	var in methodIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.changeMethods(w, r, http.StatusCreated, func(ctx context.Context, tx tenancy.TenantTx, all []PaymentMethod) (audit.Entry, error) {
		if len(all) >= maxMethods {
			return audit.Entry{}, apperr.Invalid("name", fmt.Sprintf("A shop can have at most %d payment methods.", maxMethods))
		}
		m := PaymentMethod{Icon: "wallet", Active: true}
		if err := in.apply(&m, all); err != nil {
			return audit.Entry{}, err
		}
		m.Code = methodCode(m.Name, all)
		if err := tx.QueryRow(ctx, qInsertMethod, m.Code, m.Name, m.Icon, m.Active, m.AskReference).Scan(&m.ID); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{Action: "payment_method.create", EntityID: strconv.FormatInt(m.ID, 10), After: methodMap(m)}, nil
	})
}

// updateMethod changes the keys sent; the code stays.
func (a *API) updateMethod(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in methodIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.changeMethods(w, r, http.StatusOK, func(ctx context.Context, tx tenancy.TenantTx, all []PaymentMethod) (audit.Entry, error) {
		i := slices.IndexFunc(all, func(m PaymentMethod) bool { return m.ID == id })
		if i < 0 {
			return audit.Entry{}, apperr.NotFound()
		}
		m := all[i]
		if err := in.apply(&m, all); err != nil {
			return audit.Entry{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE payment_methods SET name = $2, icon = $3, active = $4, ask_reference = $5, updated_at = now() WHERE id = $1`,
			id, m.Name, m.Icon, m.Active, m.AskReference); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{Action: "payment_method.update", EntityID: strconv.FormatInt(id, 10), Before: methodMap(all[i]), After: methodMap(m)}, nil
	})
}

// orderMethods sets the order the till shows: every method's ID, once.
func (a *API) orderMethods(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.changeMethods(w, r, http.StatusOK, func(ctx context.Context, tx tenancy.TenantTx, all []PaymentMethod) (audit.Entry, error) {
		codes := make(map[int64]string, len(all))
		before := make([]string, 0, len(all))
		for _, m := range all {
			codes[m.ID] = m.Code
			before = append(before, m.Code)
		}
		after := make([]string, 0, len(all))
		for _, id := range in.IDs {
			if c, ok := codes[id]; ok {
				after = append(after, c)
				delete(codes, id)
			}
		}
		if len(codes) > 0 || len(after) != len(in.IDs) {
			return audit.Entry{}, apperr.Invalid("ids", "The list of payment methods has changed. Reload the page and try again.")
		}
		if _, err := tx.Exec(ctx, `UPDATE payment_methods m SET sort_order = o.n, updated_at = now()
			FROM unnest($1::bigint[]) WITH ORDINALITY AS o(id, n) WHERE m.id = o.id AND m.sort_order <> o.n`, in.IDs); err != nil {
			return audit.Entry{}, err
		}
		return audit.Entry{Action: "payment_method.order", EntityID: "all", Before: map[string]any{"order": before}, After: map[string]any{"order": after}}, nil
	})
}
