package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/auth"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/rbac"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// TenantAPI serves the tenant side of billing (API_CONTRACT §5.1):
// subscription view, checkout and the billing banner. Everything is read
// for the tenant of the host only.
type TenantAPI struct {
	Svc *Service
}

// Mount registers the routes. Checkout passes the read-only gate so a
// read-only tenant can pay to come back (C-21).
func (a *TenantAPI) Mount(rt *rbac.Router) {
	perUser := httprate.NewRateLimiter(10, time.Minute, httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
		p, _ := auth.PrincipalFrom(r.Context())
		t, _ := tenancy.TenantFrom(r.Context())
		return "checkout:" + t.ID + ":" + strconv.FormatInt(p.UserID, 10), nil
	}), httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.RateLimited(apperr.CodeRateLimited, time.Minute))
	})).Handler
	rt.Handle(http.MethodGet, "/billing/subscription", rbac.Require("billing", "view"), a.subscription)
	rt.Handle(http.MethodPost, "/billing/checkout", rbac.Require("billing", "manage").ReadOnlyOK(), perUser(http.HandlerFunc(a.checkout)).ServeHTTP)
	rt.Handle(http.MethodPost, "/billing/update-card", rbac.Require("billing", "manage"), perUser(http.HandlerFunc(a.updateCard)).ServeHTTP)
	perUserConfirm := httprate.NewRateLimiter(30, time.Minute, httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
		p, _ := auth.PrincipalFrom(r.Context())
		t, _ := tenancy.TenantFrom(r.Context())
		return "confirm:" + t.ID + ":" + strconv.FormatInt(p.UserID, 10), nil
	}), httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.RateLimited(apperr.CodeRateLimited, time.Minute))
	})).Handler
	rt.Handle(http.MethodPost, "/billing/confirm", rbac.Require("billing", "manage").ReadOnlyOK(), perUserConfirm(http.HandlerFunc(a.confirm)).ServeHTTP)
	rt.Handle(http.MethodGet, "/notifications/banners", rbac.Authenticated(), a.banners)
	// Plan changes (S10 item 2).
	rt.Handle(http.MethodGet, "/billing/plan-change", rbac.Require("billing", "manage"), a.previewChange)
	rt.Handle(http.MethodPost, "/billing/plan-change", rbac.Require("billing", "manage"), perUser(http.HandlerFunc(a.changePlan)).ServeHTTP)
	rt.Handle(http.MethodPost, "/billing/plan-change/cancel", rbac.Require("billing", "manage"), perUser(http.HandlerFunc(a.cancelChange)).ServeHTTP)
}

func tenantOf(r *http.Request) tenancy.Tenant {
	t, _ := tenancy.TenantFrom(r.Context())
	return t
}

// PlanJSON is a plan as tenants see it (no provider IDs).
type PlanJSON struct {
	Code       string          `json:"code"`
	Name       string          `json:"name"`
	PriceMinor int64           `json:"priceMinor"`
	Currency   string          `json:"currency"`
	Interval   string          `json:"interval"`
	TrialDays  int             `json:"trialDays"`
	Limits     json.RawMessage `json:"limits"`
	Features   json.RawMessage `json:"features"`
}

// InvoiceJSON is one SaaS invoice.
type InvoiceJSON struct {
	ID              string     `json:"id"`
	AmountMinor     int64      `json:"amountMinor"`
	AmountPaidMinor int64      `json:"amountPaidMinor"`
	Currency        string     `json:"currency"`
	Status          string     `json:"status"`
	IssuedAt        *time.Time `json:"issuedAt"`
	PaidAt          *time.Time `json:"paidAt"`
	URL             *string    `json:"url"`
}

// Usage is the tenant's use of its plan limits.
type Usage struct {
	Stores      int   `json:"stores"`
	Users       int   `json:"users"`
	Products    int   `json:"products"`
	StorageMB   int64 `json:"storageMb"`
	EmailsToday int   `json:"emailsToday"`
}

// SubscriptionJSON is GET /api/billing/subscription.
type SubscriptionJSON struct {
	Status            string        `json:"status"`
	TenantStatus      string        `json:"tenantStatus"`
	Plan              PlanJSON      `json:"plan"`
	TrialEnd          *time.Time    `json:"trialEnd"`
	CurrentPeriodEnd  *time.Time    `json:"currentPeriodEnd"`
	GraceEnd          *time.Time    `json:"graceEnd"`
	CancelAtPeriodEnd bool          `json:"cancelAtPeriodEnd"`
	CancelledAt       *time.Time    `json:"cancelledAt"`
	Subscribed        bool          `json:"subscribed"`    // a checkout was started at least once
	CanSubscribe      bool          `json:"canSubscribe"`  // checkout would be accepted now
	CanUpdateCard     bool          `json:"canUpdateCard"` // a renewal failed and is being retried: POST /billing/update-card
	PaymentReady      bool          `json:"paymentReady"`  // in trial, payment set up: the plan starts at trial end
	CheckoutURL       *string       `json:"checkoutUrl"`
	BillingEnabled    bool          `json:"billingEnabled"`
	Usage             Usage         `json:"usage"`
	Invoices          []InvoiceJSON `json:"invoices"`
	Plans             []PlanJSON    `json:"plans"`
	PendingChange     *PendingJSON  `json:"pendingChange"`
}

const (
	planCols = `p.code, p.name, p.price_minor, p.currency, p.billing_interval, p.trial_days, p.limits, p.features`
	qMySub   = `SELECT s.status, t.status, ` + planCols + `, s.trial_end, s.current_period_end, s.grace_end,
			s.cancel_at_period_end, s.cancelled_at, coalesce(s.provider_subscription_id, ''), coalesce(s.provider_status, ''), s.checkout_short_url,
			t.storage_bytes
		FROM platform.subscriptions s JOIN platform.plans p ON p.id = s.plan_id JOIN platform.tenants t ON t.id = s.tenant_id
		WHERE s.tenant_id = $1`
	qMyInvoices = `SELECT provider_invoice_id, amount_minor, amount_paid_minor, currency, status, issued_at, paid_at, short_url
		FROM platform.invoices WHERE tenant_id = $1 ORDER BY created_at DESC, id DESC LIMIT 24`
	qBuyable = `SELECT ` + planCols + ` FROM platform.plans p
		WHERE p.is_public AND p.is_active AND p.razorpay_plan_id IS NOT NULL ORDER BY p.price_minor, p.code`
	qUsage = `SELECT (SELECT count(*) FROM stores WHERE deleted_at IS NULL), (SELECT count(*) FROM users WHERE deleted_at IS NULL),
		(SELECT count(*) FROM products WHERE deleted_at IS NULL),
		(SELECT count(*) FROM email_outbox WHERE status = 'sent' AND sent_at > now() - interval '24 hours')`
)

func scanPlan(row interface{ Scan(...any) error }, p *PlanJSON) error {
	var limits, features []byte
	if err := row.Scan(&p.Code, &p.Name, &p.PriceMinor, &p.Currency, &p.Interval, &p.TrialDays, &limits, &features); err != nil {
		return err
	}
	p.Limits, p.Features = limits, features
	return nil
}

// subscription is GET /api/billing/subscription.
func (a *TenantAPI) subscription(w http.ResponseWriter, r *http.Request) {
	t := tenantOf(r)
	ctx := r.Context()
	out := SubscriptionJSON{Invoices: []InvoiceJSON{}, Plans: []PlanJSON{}, BillingEnabled: a.Svc.Provider != nil}
	err := a.Svc.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		var limits, features []byte
		var storage int64
		var sub Sub
		p := &out.Plan
		err := tx.QueryRow(ctx, qMySub, t.ID).Scan(&out.Status, &out.TenantStatus, &p.Code, &p.Name, &p.PriceMinor, &p.Currency,
			&p.Interval, &p.TrialDays, &limits, &features, &out.TrialEnd, &out.CurrentPeriodEnd, &out.GraceEnd,
			&out.CancelAtPeriodEnd, &out.CancelledAt, &sub.ProviderSubID, &sub.ProviderStatus, &out.CheckoutURL, &storage)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		p.Limits, p.Features = limits, features
		sub.Status = Status(out.Status)
		out.Subscribed = sub.ProviderSubID != ""
		out.CanSubscribe = out.BillingEnabled && CanCheckout(sub)
		if out.BillingEnabled && a.Svc.Provider.CheckoutKey() != "" {
			out.CanUpdateCard = canUpdateCard(sub)
			out.CheckoutURL = nil // everything is paid in the popup
		}
		out.PaymentReady = sub.Status == Trialing && sub.ProviderStatus == provAuthenticated
		out.Usage.StorageMB = (storage + (1<<20 - 1)) >> 20
		rows, err := tx.Query(ctx, qMyInvoices, t.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var i InvoiceJSON
			if err := rows.Scan(&i.ID, &i.AmountMinor, &i.AmountPaidMinor, &i.Currency, &i.Status, &i.IssuedAt, &i.PaidAt, &i.URL); err != nil {
				rows.Close()
				return err
			}
			out.Invoices = append(out.Invoices, i)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if out.PendingChange, err = PendingFor(ctx, tx, t.ID); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, qBuyable)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var pl PlanJSON
			if err := scanPlan(rows, &pl); err != nil {
				return err
			}
			out.Plans = append(out.Plans, pl)
		}
		return rows.Err()
	})
	if err == nil {
		err = a.Svc.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.TenantTx) error {
			return tx.QueryRow(ctx, qUsage).Scan(&out.Usage.Stores, &out.Usage.Users, &out.Usage.Products, &out.Usage.EmailsToday)
		})
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

type checkoutIn struct {
	PlanCode string `json:"planCode"`
}

// CheckoutJSON is the answer to a checkout: what the payment popup needs,
// or (keyId empty) the page to go to.
type CheckoutJSON struct {
	URL            string `json:"url"`
	KeyID          string `json:"keyId"` // public
	SubscriptionID string `json:"subscriptionId"`
	Email          string `json:"email"`
	UpdateCard     bool   `json:"updateCard,omitempty"` // open the popup to change the card of this subscription
}

// sameStart reports whether two first-charge times are the same.
func sameStart(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return absDur(a.Sub(*b)) < time.Minute
}

// totalCount is the number of billing cycles a mandate covers.
func totalCount(interval string) int {
	if interval == "yearly" {
		return 10
	}
	return 120
}

// checkout is POST /api/billing/checkout {planCode}: it creates the
// provider customer if missing and a provider subscription for the plan,
// stores its ID and link, and returns the link. It never changes the
// subscription status: only a verified webhook does (BILLING_DESIGN §5).
// A trial keeps running; the first charge is at its end. A checkout that
// was started and not paid is used again when it still fits.
func (a *TenantAPI) checkout(w http.ResponseWriter, r *http.Request) {
	if a.Svc.Provider == nil {
		httpx.WriteError(w, r, apperr.Unavailable())
		return
	}
	var in checkoutIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	code := strings.TrimSpace(in.PlanCode)
	t := tenantOf(r)
	p, _ := auth.PrincipalFrom(r.Context())
	ctx := r.Context()
	now := a.Svc.now()
	var out CheckoutJSON
	var providerSub string
	// An earlier checkout may have been paid without us hearing of it: ask
	// first, so nobody pays twice.
	prev, _, err := a.Svc.Pull(ctx, t.ID)
	var apiErr *APIError
	if err != nil && (!errors.As(err, &apiErr) || apiErr.Status >= 500) {
		httpx.WriteError(w, r, a.providerErr(ctx, err))
		return
	}
	var unused string // an unpaid or halted subscription the new one replaces
	err = a.Svc.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		var planID int64
		var providerPlan, interval string
		err := tx.QueryRow(ctx, `SELECT id, razorpay_plan_id, billing_interval FROM platform.plans
			WHERE code = $1 AND is_public AND is_active AND razorpay_plan_id IS NOT NULL`, code).Scan(&planID, &providerPlan, &interval)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Invalid("planCode", "Choose one of the available plans.")
		}
		if err != nil {
			return err
		}
		r, err := scanSub(tx.QueryRow(ctx, qLockSubByTenant, t.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		switch {
		case r.Status == Suspended:
			return apperr.Conflict(apperr.CodeInvalidState, "This account is suspended. Use the payment link in the email.")
		case !CanCheckout(r.Sub):
			return apperr.Conflict(apperr.CodeInvalidState, "You already have a subscription. Use Change plan.")
		}
		var email, name string
		if err := tx.QueryRow(ctx, `SELECT coalesce(billing_email, owner_email)::text, name FROM platform.tenants WHERE id = $1`, t.ID).
			Scan(&email, &name); err != nil {
			return err
		}
		customer := r.ProviderCustomerID
		if customer == "" {
			if customer, err = a.Svc.Provider.CreateCustomer(ctx, TenantRef{ID: t.ID, Name: name, Email: email}); err != nil {
				return a.providerErr(ctx, err)
			}
		}
		req := CreateSubscriptionReq{TenantID: t.ID, CustomerID: customer, PlanID: providerPlan, TotalCount: totalCount(interval)}
		if r.Status == Trialing && r.TrialEnd != nil && r.TrialEnd.After(now.Add(time.Hour)) {
			start := *r.TrialEnd
			req.StartAt = &start
		}
		out.KeyID, out.Email = a.Svc.Provider.CheckoutKey(), email
		if prev.ID != "" && prev.ID == r.ProviderSubID && prev.Status == provCreated {
			if prev.PlanID == providerPlan && sameStart(prev.StartAt, req.StartAt) {
				out.URL, out.SubscriptionID = prev.ShortURL, prev.ID
				return nil
			}
			unused = prev.ID
		}
		if prev.ID != "" && prev.ID == r.ProviderSubID && prev.Status == provHalted {
			unused = prev.ID // the provider gave up on it: the new one takes over
		}
		sub, err := a.Svc.Provider.CreateSubscription(ctx, req)
		if err != nil {
			return a.providerErr(ctx, err)
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.subscriptions SET provider = $2, provider_customer_id = $3,
				provider_subscription_id = $4, provider_status = 'created', checkout_short_url = NULLIF($5, ''), updated_at = now()
			WHERE id = $1`, r.id, a.Svc.Provider.Name(), customer, sub.ID, sub.ShortURL); err != nil {
			return err
		}
		out.URL, out.SubscriptionID, providerSub = sub.ShortURL, sub.ID, sub.ID
		return Audit(ctx, tx, AuditEntry{Actor: "tenant_user:" + strconv.FormatInt(p.UserID, 10), Action: "billing.checkout", Tenant: t.ID, Target: sub.ID,
			After: map[string]any{"plan": code, "plan_id": planID, "start_at": req.StartAt}})
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if providerSub == "" { // the started checkout, again
		httpx.WriteJSON(w, http.StatusOK, out)
		return
	}
	if unused != "" {
		// Best effort, so its link cannot be paid by mistake later.
		if err := a.Svc.Provider.CancelSubscription(ctx, unused, false); err != nil && a.Svc.Log != nil {
			a.Svc.Log.WarnContext(ctx, "replaced subscription not cancelled at the provider", slog.String("subscription", unused), slog.Any("err", err))
		}
	}
	_ = a.Svc.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.TenantTx) error {
		return audit.Write(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "billing.checkout", Entity: "subscription",
			EntityID: providerSub, After: map[string]any{"plan": code}, RequestID: httpx.RequestID(ctx), UserAgent: r.UserAgent()})
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}

// updateCard is POST /api/billing/update-card: what the popup needs to take
// an overdue renewal from another card. The browser then calls confirm.
func (a *TenantAPI) updateCard(w http.ResponseWriter, r *http.Request) {
	if a.Svc.Provider == nil || a.Svc.Provider.CheckoutKey() == "" {
		httpx.WriteError(w, r, apperr.Unavailable())
		return
	}
	ctx, t := r.Context(), tenantOf(r)
	// A retry may have worked, or been the last one, since the page opened.
	if _, _, err := a.Svc.Pull(ctx, t.ID); err != nil {
		httpx.WriteError(w, r, a.providerErr(ctx, err))
		return
	}
	out := CheckoutJSON{KeyID: a.Svc.Provider.CheckoutKey(), UpdateCard: true}
	err := a.Svc.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		s, err := scanSub(tx.QueryRow(ctx, `SELECT `+subCols+` FROM platform.subscriptions WHERE tenant_id = $1`, t.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if !canUpdateCard(s.Sub) {
			return apperr.Conflict(apperr.CodeInvalidState, "The payment status has changed. Look at your plan again.")
		}
		out.SubscriptionID = s.ProviderSubID
		return tx.QueryRow(ctx, `SELECT coalesce(billing_email, owner_email)::text FROM platform.tenants WHERE id = $1`, t.ID).Scan(&out.Email)
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Payment states of ConfirmJSON.
const (
	payActive    = "active"    // paid: the plan is on
	payScheduled = "scheduled" // payment set up, first charge at trial end
	payWaiting   = "waiting"   // the provider has no payment yet
)

// ConfirmJSON is the answer to POST /api/billing/confirm.
type ConfirmJSON struct {
	State string `json:"state"`
}

// confirm is POST /api/billing/confirm: the browser calls it after the
// payment popup. Nothing the browser says is trusted (it sends nothing):
// the server asks the provider about the shop's own subscription.
func (a *TenantAPI) confirm(w http.ResponseWriter, r *http.Request) {
	if a.Svc.Provider == nil {
		httpx.WriteError(w, r, apperr.Unavailable())
		return
	}
	p, ok, err := a.Svc.Pull(r.Context(), tenantOf(r).ID)
	if err != nil {
		httpx.WriteError(w, r, a.providerErr(r.Context(), err))
		return
	}
	out := ConfirmJSON{State: payWaiting}
	switch {
	case ok && p.paid():
		out.State = payActive
	case ok && p.Status == provAuthenticated && p.StartAt != nil && p.StartAt.After(a.Svc.now()):
		out.State = payScheduled
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// providerErr logs the provider's answer and hides it from the client.
func (a *TenantAPI) providerErr(ctx context.Context, err error) error {
	if a.Svc.Log != nil {
		a.Svc.Log.ErrorContext(ctx, "billing provider call failed", slog.Any("err", err))
	}
	return apperr.Unavailable()
}

// Banner is one in-app banner.
type Banner struct {
	ID          string        `json:"id"`
	Kind        string        `json:"kind"`  // billing
	Level       string        `json:"level"` // info, warning, critical
	Message     string        `json:"message"`
	Action      *BannerAction `json:"action"`
	Dismissible bool          `json:"dismissible"`
}

// BannerAction is the banner's button.
type BannerAction struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

// BannerFor derives the billing banner from the subscription state
// (BILLING_DESIGN §6); nil when there is nothing to say.
func BannerFor(s Sub, now time.Time) *Banner {
	date := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return Day(*t)
	}
	b := &Banner{ID: "billing", Kind: "billing"}
	switch {
	case s.Status == Trialing && s.TrialEnd != nil && s.TrialEnd.After(now) && s.TrialEnd.Sub(now) <= 7*24*time.Hour:
		b.Level, b.Message, b.Dismissible = "info", "Your trial ends on "+date(s.TrialEnd)+". Choose a plan to keep selling.", true
		b.Action = &BannerAction{Label: "Choose a plan", Path: "/billing"}
	case s.Status == PastDue || s.Status == Grace:
		b.Level, b.Message = "critical", "Your last payment failed. Pay by "+date(s.GraceEnd)+" to avoid suspension."
		b.Action = &BannerAction{Label: "Pay now", Path: "/billing"}
	case s.Status == Cancelled || (s.Status == Active && s.CancelAtPeriodEnd):
		b.Level, b.Message = "warning", "Your subscription ends on "+date(s.PeriodEnd)+"."
		b.Action = &BannerAction{Label: "Subscribe again", Path: "/billing"}
	case s.Status == ReadOnly || s.Status == Expired:
		b.Level, b.Message = "critical", "Your shop is read-only. Choose a plan to continue selling."
		b.Action = &BannerAction{Label: "Choose a plan", Path: "/billing"}
	default:
		return nil
	}
	return b
}

// banners is GET /api/notifications/banners. The action is only offered
// to users who may manage billing.
func (a *TenantAPI) banners(w http.ResponseWriter, r *http.Request) {
	t := tenantOf(r)
	p, _ := auth.PrincipalFrom(r.Context())
	out := []Banner{}
	err := a.Svc.Sessions.InPlatformTx(r.Context(), tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		s, err := scanSub(tx.QueryRow(r.Context(), `SELECT `+subCols+` FROM platform.subscriptions WHERE tenant_id = $1`, t.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// Only the people who handle the bill hear about a coming payment;
		// a warning is for everyone.
		if at, _, ok := nextCharge(s.Sub, a.Svc.now()); ok {
			if !p.Has("billing:manage") || at.Sub(a.Svc.now()) > RenewalBannerAhead {
				return nil
			}
			plan, amount, err := nextPrice(r.Context(), tx, t.ID)
			if err != nil {
				return err
			}
			out = append(out, *renewalBanner(s.Sub, a.Svc.now(), plan, amount))
			return nil
		}
		if b := BannerFor(s.Sub, a.Svc.now()); b != nil {
			if !p.Has("billing:manage") {
				b.Action = nil
			}
			out = append(out, *b)
		}
		return nil
	})
	if err == nil && p.Has("inventory:view") {
		err = a.Svc.Sessions.InTenantTx(r.Context(), t, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.TenantTx) error {
			var low int
			if err := tx.QueryRow(r.Context(), qLowStockCount).Scan(&low); err != nil {
				return err
			}
			if low > 0 {
				out = append(out, lowStockBanner(low, a.Svc.now()))
			}
			return nil
		})
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

// qLowStockCount counts stock rows at or below their alert level (out of
// stock included), as the dashboard and the daily email do (S10 item 6).
const qLowStockCount = `SELECT count(*) FROM inventories i
	JOIN product_variants v ON v.id = i.variant_id AND v.deleted_at IS NULL
	JOIN products p ON p.id = v.product_id AND p.deleted_at IS NULL
	JOIN stores st ON st.id = i.store_id AND st.deleted_at IS NULL AND st.status = 'Active'
	WHERE i.qty <= i.quantity_alert`

// lowStockBanner is the in-app low-stock notice for users who can see
// stock. Its ID changes with the day and the count, so a dismissed banner
// comes back when more items run low.
func lowStockBanner(n int, now time.Time) Banner {
	msg := fmt.Sprintf("%d items are at or below their low-stock level.", n)
	if n == 1 {
		msg = "1 item is at or below its low-stock level."
	}
	return Banner{ID: fmt.Sprintf("low-stock-%s-%d", now.UTC().Format("20060102"), n), Kind: "stock", Level: "warning",
		Message: msg, Action: &BannerAction{Label: "View stock", Path: "/inventory"}, Dismissible: true}
}

// liveUsage counts the shop's own use of its limits (owner changes).
func (a *TenantAPI) liveUsage(ctx context.Context, t tenancy.Tenant) (UsageCounts, error) {
	u := UsageCounts{Known: true}
	var storage int64
	err := a.Svc.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		return tx.QueryRow(ctx, `SELECT storage_bytes FROM platform.tenants WHERE id = $1`, t.ID).Scan(&storage)
	})
	if err != nil {
		return u, err
	}
	u.StorageMB = (storage + (1<<20 - 1)) >> 20
	var emails int
	err = a.Svc.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.TenantTx) error {
		return tx.QueryRow(ctx, qUsage).Scan(&u.Stores, &u.Users, &u.Products, &emails)
	})
	return u, err
}

// previewChange is GET /api/billing/plan-change?planCode=: what a change
// to that plan would do (price, when, what blocks it). Read-only.
func (a *TenantAPI) previewChange(w http.ResponseWriter, r *http.Request) {
	t := tenantOf(r)
	ctx := r.Context()
	u, err := a.liveUsage(ctx, t)
	var out PlanChangeJSON
	if err == nil {
		err = a.Svc.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
			var err error
			out, err = PreviewPlanChange(ctx, tx, t.ID, r.URL.Query().Get("planCode"), true, u)
			return err
		})
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

// changePlan is POST /api/billing/plan-change {planCode} (B1-B3).
func (a *TenantAPI) changePlan(w http.ResponseWriter, r *http.Request) {
	var in checkoutIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t := tenantOf(r)
	p, _ := auth.PrincipalFrom(r.Context())
	ctx := r.Context()
	u, err := a.liveUsage(ctx, t)
	var out PlanChangeJSON
	if err == nil {
		err = a.Svc.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
			var err error
			out, err = a.Svc.ChangePlanTx(ctx, tx, t.ID, in.PlanCode, true, u, "tenant_user:"+strconv.FormatInt(p.UserID, 10), 0, "")
			return err
		})
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	_ = a.Svc.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.TenantTx) error {
		return audit.Write(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "billing.plan_change", Entity: "subscription",
			Before: map[string]any{"plan": out.From.Code}, After: map[string]any{"plan": out.To.Code, "when": out.When},
			RequestID: httpx.RequestID(ctx), UserAgent: r.UserAgent()})
	})
	httpx.WriteJSON(w, http.StatusOK, out)
}

// cancelChange is POST /api/billing/plan-change/cancel (B3).
func (a *TenantAPI) cancelChange(w http.ResponseWriter, r *http.Request) {
	t := tenantOf(r)
	p, _ := auth.PrincipalFrom(r.Context())
	ctx := r.Context()
	var pl PlanJSON
	err := a.Svc.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		var err error
		pl, err = a.Svc.CancelScheduledTx(ctx, tx, t.ID, "tenant_user:"+strconv.FormatInt(p.UserID, 10), 0, "")
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	_ = a.Svc.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.TenantTx) error {
		return audit.Write(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "billing.plan_change_cancelled", Entity: "subscription",
			After: map[string]any{"cancelled_plan": pl.Code}, RequestID: httpx.RequestID(ctx), UserAgent: r.UserAgent()})
	})
	w.WriteHeader(http.StatusNoContent)
}
