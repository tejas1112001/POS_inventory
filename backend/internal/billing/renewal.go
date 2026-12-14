package billing

import (
	"context"
	"time"

	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// NoticeRenewalSoon tells a paying shop that the next payment is taken
// automatically, RenewalEmailAhead before it. The in-app banner shows the
// same from RenewalBannerAhead before it.
const NoticeRenewalSoon = "renewal_upcoming"

// How long before an automatic payment the shop hears about it.
const (
	RenewalBannerAhead = 7 * 24 * time.Hour
	RenewalEmailAhead  = 3 * 24 * time.Hour
)

// nextCharge is when the provider takes the next payment by itself: the
// end of the paid period, or the end of a trial whose payment is set up
// (first). ok is false when nothing will be taken.
func nextCharge(s Sub, now time.Time) (at time.Time, first, ok bool) {
	if s.ProviderSubID == "" || s.CancelAtPeriodEnd || (s.ProviderStatus != provActive && s.ProviderStatus != provAuthenticated) {
		return time.Time{}, false, false
	}
	end := s.PeriodEnd
	switch s.Status {
	case Active:
	case Trialing:
		end, first = s.TrialEnd, true
	default:
		return time.Time{}, false, false
	}
	if end == nil || !end.After(now) {
		return time.Time{}, false, false
	}
	return *end, first, true
}

// nextPrice is what the next payment is for: the plan, or the one a
// scheduled change brings.
func nextPrice(ctx context.Context, tx tenancy.PlatformTx, tenantID string) (plan, amount string, err error) {
	var minor int64
	var cur string
	err = tx.QueryRow(ctx, `SELECT p.name, p.price_minor, p.currency FROM platform.subscriptions s
		JOIN platform.plans p ON p.id = coalesce(s.pending_plan_id, s.plan_id) WHERE s.tenant_id = $1`, tenantID).Scan(&plan, &minor, &cur)
	return plan, money(minor, cur), err
}

// renewalBanner is the in-app notice before an automatic payment, nil when
// none is near. Its ID carries the date, so one that was closed comes back
// for the next payment.
func renewalBanner(s Sub, now time.Time, plan, amount string) *Banner {
	at, first, ok := nextCharge(s, now)
	if !ok || at.Sub(now) > RenewalBannerAhead {
		return nil
	}
	msg := "Your " + plan + " plan renews on " + Day(at) + ". " + amount + " will be taken automatically."
	if first {
		msg = "Your trial ends on " + Day(at) + ". Your " + plan + " plan then starts and " + amount + " will be taken automatically."
	}
	return &Banner{ID: "renewal-" + day(at), Kind: "billing", Level: "info", Message: msg,
		Action: &BannerAction{Label: "View plan", Path: "/billing"}, Dismissible: true}
}
