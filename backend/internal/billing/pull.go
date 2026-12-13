package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Pull (BILLING_DESIGN §4, §5): the server asks the provider for a shop's
// subscription and applies the answer as an event, so a paid shop becomes
// active even when the webhook is late or lost. It runs right after a
// payment (POST /api/billing/confirm), before a new checkout, and in the
// hourly reconcile.
//
// Only good news is applied: a paid, active subscription, or a payment
// method set up during a trial. Anything else (halted, cancelled, paused)
// waits for its webhook, and the reconcile reports it as a difference.

// Provider subscription statuses (Razorpay's names).
const (
	provCreated       = "created"
	provAuthenticated = "authenticated"
	provActive        = "active"
	provExpired       = "expired"
)

// paid reports whether the provider has charged this subscription.
func (p Subscription) paid() bool { return p.Status == provActive && p.PaidCount > 0 }

// pullable reports whether a pull may apply this state.
func (p Subscription) pullable() bool { return p.paid() || p.Status == provAuthenticated }

// hasProviderSub reports whether a subscription is set up at the provider:
// the customer went through the payment, not only opened it.
func hasProviderSub(s Sub) bool {
	return s.ProviderSubID != "" && s.ProviderStatus != "" && s.ProviderStatus != provCreated && s.ProviderStatus != provExpired
}

// CanCheckout reports whether a shop may start a new subscription.
func CanCheckout(s Sub) bool {
	switch s.Status {
	case Suspended:
		return false
	case Active, PastDue, Grace, Trialing:
		return !hasProviderSub(s)
	}
	return true
}

// pullEvent turns the provider's state into the event that leads to it.
// newest is the newest paid invoice (nil: none known).
func pullEvent(cur Sub, p Subscription, newest *Invoice, at time.Time) Event {
	ev := Event{ID: fmt.Sprintf("pull:%s:%d", p.ID, at.Unix()), CreatedAt: at, SubscriptionID: p.ID, CustomerID: p.CustomerID,
		PlanID: p.PlanID, ProviderStatus: p.Status, CurrentStart: p.CurrentStart, CurrentEnd: p.CurrentEnd, PaidCount: p.PaidCount, Invoice: newest}
	renewed := cur.PeriodEnd != nil && p.CurrentEnd != nil && p.CurrentEnd.After(*cur.PeriodEnd)
	switch {
	case p.Status == provAuthenticated:
		ev.Type = EvAuthenticated
	case cur.Status != Active:
		ev.Type = EvActivated
	case renewed && newest != nil:
		ev.Type = EvCharged // the renewal notice is keyed by invoice, so a late webhook does not repeat it
	default:
		ev.Type = EvUpdated // keeps a cancellation scheduled for the period end
	}
	return ev
}

// sameState reports whether ours already matches the provider's answer.
func sameState(cur Sub, samePlan bool, p Subscription) bool {
	if cur.ProviderStatus != p.Status || !samePlan || (p.paid() && cur.Status != Active) {
		return false
	}
	return p.CurrentEnd == nil || (cur.PeriodEnd != nil && absDur(p.CurrentEnd.Sub(*cur.PeriodEnd)) <= time.Minute)
}

// Pull fetches the tenant's subscription from the provider and applies it.
// It returns the provider's answer; ok is false when the tenant has no
// provider subscription.
func (s *Service) Pull(ctx context.Context, tenantID string) (p Subscription, ok bool, err error) {
	var subID string
	var seen time.Time
	err = s.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		return tx.QueryRow(ctx, `SELECT coalesce(provider_subscription_id, ''), updated_at FROM platform.subscriptions WHERE tenant_id = $1`, tenantID).
			Scan(&subID, &seen)
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && subID == "") {
		return Subscription{}, false, nil
	}
	if err != nil {
		return Subscription{}, false, err
	}
	at := s.pullTime()
	if p, err = s.Provider.FetchSubscription(ctx, subID); err != nil {
		return Subscription{}, true, err
	}
	_, err = s.applyPull(ctx, tenantID, p, at, seen)
	return p, true, err
}

// pullTime is the time of a fetch that starts now, in whole seconds like
// the provider's own event times: a webhook for something that happens
// after it is never older.
func (s *Service) pullTime() time.Time { return s.now().UTC().Truncate(time.Second) }

// applyPull applies a fetched subscription and its paid invoices. It
// reports whether our subscription changed. at is when the fetch started,
// seen our row's updated_at before it: when a webhook or an operator (a
// cancellation, a plan change) changed the row meanwhile, the fetched
// state may be old and is dropped. The next check reads it again.
func (s *Service) applyPull(ctx context.Context, tenantID string, p Subscription, at, seen time.Time) (bool, error) {
	if !p.pullable() {
		return false, nil
	}
	var paid []Invoice
	var newest *Invoice
	if p.paid() {
		// Fetched after the subscription, so the payment it counts is here.
		all, err := s.Provider.SubscriptionInvoices(ctx, p.ID)
		if err != nil {
			return false, err
		}
		for _, inv := range all {
			if inv.ID == "" || inv.Status != "paid" {
				continue
			}
			paid = append(paid, inv)
			if newest == nil || (inv.PaidAt != nil && (newest.PaidAt == nil || inv.PaidAt.After(*newest.PaidAt))) {
				newest = &paid[len(paid)-1]
			}
		}
	}
	changed := false
	err := s.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		r, err := scanSub(tx.QueryRow(ctx, qLockSubByTenant, tenantID))
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.ProviderSubID != p.ID) {
			return nil // a newer checkout replaced it
		}
		if err != nil {
			return err
		}
		for i := range paid {
			if err := s.upsertInvoice(ctx, tx, r, &paid[i]); err != nil {
				return err
			}
		}
		// samePlan is also true for a provider plan we do not know: saving
		// cannot change it, the reconcile reports it.
		var unchanged, samePlan bool
		if err := tx.QueryRow(ctx, `SELECT s.updated_at = $2, NOT EXISTS (SELECT 1 FROM platform.plans p WHERE p.razorpay_plan_id = $3 AND p.id <> s.plan_id)
			FROM platform.subscriptions s WHERE s.tenant_id = $1`, tenantID, seen, p.PlanID).Scan(&unchanged, &samePlan); err != nil {
			return err
		}
		if !unchanged || sameState(r.Sub, samePlan, p) {
			return nil
		}
		ev := pullEvent(r.Sub, p, newest, at)
		res := Apply(r.Sub, ev, s.now(), s.Cfg)
		if res.Outcome != OutcomeApplied {
			return nil
		}
		changed = true
		return s.save(ctx, tx, r, res, ev)
	})
	if err != nil {
		return false, err
	}
	if changed {
		s.log(ctx, "billing pull applied", Event{ID: "pull:" + p.ID, Type: EventType("pull." + p.Status)}, OutcomeApplied, nil)
	}
	return changed, nil
}
