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
// Bad news is applied the same way: a renewal that failed (pending while
// the provider retries it, then halted), a cancelled, completed or paused
// subscription. So a shop whose payment fails gets its notice and its grace
// period without the webhook too.

// Provider subscription statuses (Razorpay's names).
const (
	provCreated       = "created"
	provAuthenticated = "authenticated"
	provActive        = "active"
	provExpired       = "expired"
	provPending       = "pending" // a renewal failed, the provider retries it (once a day for 3 days)
	provHalted        = "halted"  // every retry failed; it does not come back by itself
	provCancelled     = "cancelled"
	provCompleted     = "completed"
	provPaused        = "paused"
)

// paid reports whether the provider has charged this subscription.
func (p Subscription) paid() bool { return p.Status == provActive && p.PaidCount > 0 }

// pullEvents are the events the other provider states stand for.
var pullEvents = map[string]EventType{provAuthenticated: EvAuthenticated, provPending: EvPending, provHalted: EvHalted,
	provCancelled: EvCancelled, provCompleted: EvCompleted, provPaused: EvPaused}

// pullable reports whether a pull may apply this state: not a checkout
// nobody has paid (created, expired).
func (p Subscription) pullable() bool { return p.paid() || pullEvents[p.Status] != "" }

// chargeWait is how long an issued renewal invoice may stay unpaid before
// the shop counts as overdue although the provider still says active: a UPI
// debit can take a day.
const chargeWait = 24 * time.Hour

// settle replaces the period of a charged subscription by the one the shop
// has paid for, and corrects an "active" answer whose renewal failed.
// Razorpay moves current_start and current_end on when it makes the next
// invoice, paid or not, and can keep saying active after the charge failed
// (seen in test mode 2026-12-14). So the shop has paid until the end of its
// newest paid invoice. While a later one is open, an overdue shop stays
// overdue, and after chargeWait the renewal counts as given up (halted):
// the provider is not retrying it, and neither a new card nor its invoice
// can pay it, so the shop starts the plan again (CanCheckout).
func settle(p Subscription, invs []Invoice, cur Sub, now time.Time) Subscription {
	if p.PaidCount == 0 {
		return p
	}
	var last, open *Invoice
	for i, inv := range invs {
		if inv.Status == "paid" && inv.PeriodEnd != nil && (last == nil || inv.PeriodEnd.After(*last.PeriodEnd)) {
			last = &invs[i]
		}
	}
	if last == nil {
		if p.Status == provPending || p.Status == provHalted {
			p.CurrentStart, p.CurrentEnd = nil, nil // the month that is not paid
		}
		return p
	}
	// The oldest open invoice after it. Older ones are missed months the
	// provider does not charge any more.
	for i, inv := range invs {
		if (inv.Status == "issued" || inv.Status == "partially_paid") && inv.PeriodEnd != nil && inv.PeriodEnd.After(*last.PeriodEnd) &&
			(open == nil || inv.PeriodEnd.Before(*open.PeriodEnd)) {
			open = &invs[i]
		}
	}
	if open == nil {
		return p
	}
	p.CurrentStart, p.CurrentEnd = last.PeriodStart, last.PeriodEnd
	paidSince := cur.PeriodEnd != nil && last.PeriodEnd.After(cur.PeriodEnd.Add(time.Minute))
	if p.Status == provActive {
		switch {
		case open.IssuedAt != nil && now.Sub(*open.IssuedAt) > chargeWait:
			p.Status = provHalted
		case cur.Status.overdue() && !paidSince:
			p.Status = provPending
		}
	}
	return p
}

// overdue reports a shop whose payment has failed.
func (s Status) overdue() bool { return s == PastDue || s == Grace || s == Suspended }

// hasProviderSub reports whether a subscription is set up at the provider:
// the customer went through the payment, not only opened it, and it is not
// over.
func hasProviderSub(s Sub) bool {
	switch s.ProviderStatus {
	case "", provCreated, provExpired, provCancelled, provCompleted:
		return false
	}
	return s.ProviderSubID != ""
}

// CanCheckout reports whether a shop may start a new subscription. An
// overdue shop may once the provider has given up on the old one; before
// that a second subscription could be charged next to a retry (see
// canUpdateCard).
func CanCheckout(s Sub) bool {
	switch s.Status {
	case Suspended:
		return false
	case PastDue, Grace:
		return !hasProviderSub(s) || s.ProviderStatus == provHalted
	case Active, Trialing:
		return !hasProviderSub(s)
	}
	return true
}

// canUpdateCard reports whether the popup may ask for another card: while
// the provider still retries a failed renewal. It charges the overdue
// amount to the new card at once.
func canUpdateCard(s Sub) bool {
	return (s.Status == PastDue || s.Status == Grace) && s.ProviderSubID != "" && s.ProviderStatus == provPending
}

// pullEvent turns the provider's state into the event that leads to it.
// newest is the newest paid invoice (nil: none known).
func pullEvent(cur Sub, p Subscription, newest *Invoice, at time.Time) Event {
	ev := Event{ID: fmt.Sprintf("pull:%s:%d", p.ID, at.Unix()), CreatedAt: at, SubscriptionID: p.ID, CustomerID: p.CustomerID,
		PlanID: p.PlanID, ProviderStatus: p.Status, CurrentStart: p.CurrentStart, CurrentEnd: p.CurrentEnd, PaidCount: p.PaidCount, Invoice: newest, PeriodPaid: true}
	renewed := cur.PeriodEnd != nil && p.CurrentEnd != nil && p.CurrentEnd.After(*cur.PeriodEnd)
	switch {
	case !p.paid():
		ev.Type = pullEvents[p.Status]
	case cur.Status != Active:
		ev.Type = EvActivated
	case renewed && newest != nil:
		ev.Type = EvCharged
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
	var cur Sub
	err = s.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		return tx.QueryRow(ctx, `SELECT coalesce(provider_subscription_id, ''), updated_at, status, current_period_end FROM platform.subscriptions WHERE tenant_id = $1`, tenantID).
			Scan(&subID, &seen, &cur.Status, &cur.PeriodEnd)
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
	p, invs, err := s.withInvoices(ctx, p, cur)
	if err != nil {
		return p, true, err
	}
	_, err = s.applyPull(ctx, tenantID, p, invs, at, seen)
	return p, true, err
}

// withInvoices fetches the invoices of a subscription that was charged and
// returns what they say about it (settle). They are fetched
// after the subscription, so the payment it counts is among them.
func (s *Service) withInvoices(ctx context.Context, p Subscription, cur Sub) (Subscription, []Invoice, error) {
	if p.PaidCount == 0 {
		return p, nil, nil
	}
	invs, err := s.Provider.SubscriptionInvoices(ctx, p.ID)
	if err != nil {
		return p, nil, err
	}
	return settle(p, invs, cur, s.now()), invs, nil
}

// pullTime is the time of a fetch that starts now, in whole seconds like
// the provider's own event times: a webhook for something that happens
// after it is never older.
func (s *Service) pullTime() time.Time { return s.now().UTC().Truncate(time.Second) }

// applyPull applies a fetched subscription and its paid invoices (both from
// withInvoices). It
// reports whether our subscription changed. at is when the fetch started,
// seen our row's updated_at before it: when a webhook or an operator (a
// cancellation, a plan change) changed the row meanwhile, the fetched
// state may be old and is dropped. The next check reads it again.
func (s *Service) applyPull(ctx context.Context, tenantID string, p Subscription, invs []Invoice, at, seen time.Time) (bool, error) {
	if !p.pullable() {
		return false, nil
	}
	var paid []Invoice
	var newest *Invoice
	for _, inv := range invs {
		if inv.ID == "" || inv.Status != "paid" {
			continue
		}
		paid = append(paid, inv)
		if newest == nil || (inv.PaidAt != nil && (newest.PaidAt == nil || inv.PaidAt.After(*newest.PaidAt))) {
			newest = &paid[len(paid)-1]
		}
	}
	changed := false
	var fresh []Invoice // paid invoices we did not know
	err := s.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		r, err := scanSub(tx.QueryRow(ctx, qLockSubByTenant, tenantID))
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.ProviderSubID != p.ID) {
			return nil // a newer checkout replaced it
		}
		if err != nil {
			return err
		}
		fresh = fresh[:0]
		for i := range paid {
			isNew, err := s.newlyPaid(ctx, tx, &paid[i])
			if err != nil {
				return err
			}
			if isNew {
				fresh = append(fresh, paid[i])
			}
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
			return s.receipts(ctx, tx, tenantID, fresh)
		}
		ev := pullEvent(r.Sub, p, newest, at)
		res := Apply(r.Sub, ev, s.now(), s.Cfg)
		if res.Outcome != OutcomeApplied {
			return s.receipts(ctx, tx, tenantID, fresh)
		}
		changed = true
		if err := s.save(ctx, tx, r, res, ev); err != nil {
			return err
		}
		return s.receipts(ctx, tx, tenantID, fresh)
	})
	if err != nil {
		return false, err
	}
	if len(fresh) > 0 {
		s.mailQueued(ctx)
	}
	if changed {
		s.log(ctx, "billing pull applied", Event{ID: "pull:" + p.ID, Type: EventType("pull." + p.Status)}, OutcomeApplied, nil)
	}
	return changed, nil
}
