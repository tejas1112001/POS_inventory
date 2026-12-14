package billing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPullEvent(t *testing.T) {
	end := t0.Add(30 * 24 * time.Hour)
	next := end.Add(30 * 24 * time.Hour)
	inv := &Invoice{ID: "inv_9", Status: "paid"}
	active := Subscription{ID: "sub_1", Status: "active", PlanID: "plan_pro", CurrentStart: tp(t0), CurrentEnd: &end, PaidCount: 1}

	// First payment, from every status that can pay.
	for _, from := range []Status{Trialing, PastDue, Grace, Suspended, Cancelled, Expired, ReadOnly} {
		cur := Sub{Status: from, ProviderSubID: "sub_1", ProviderStatus: "created"}
		res := Apply(cur, pullEvent(cur, active, inv, t0), t0, DefaultConfig)
		require.Equal(t, Active, res.Sub.Status, from)
		require.Equal(t, end, *res.Sub.PeriodEnd)
		require.Nil(t, res.Sub.GraceEnd)
	}

	// A renewal.
	cur := Sub{Status: Active, ProviderSubID: "sub_1", ProviderStatus: "active", PeriodEnd: &end}
	renewed := active
	renewed.CurrentEnd, renewed.PaidCount = &next, 2
	res := Apply(cur, pullEvent(cur, renewed, inv, t0), t0, DefaultConfig)
	require.Equal(t, EvCharged, pullEvent(cur, renewed, inv, t0).Type)
	require.Equal(t, next, *res.Sub.PeriodEnd)

	// Other fixes of an active shop keep a cancellation at the period end.
	cur.CancelAtPeriodEnd = true
	cur.ProviderStatus = "authenticated"
	res = Apply(cur, pullEvent(cur, active, inv, t0), t0, DefaultConfig)
	require.True(t, res.Sub.CancelAtPeriodEnd)
	require.Empty(t, res.Notices)
	require.Equal(t, "active", res.Sub.ProviderStatus)

	// Payment set up in a trial: the trial goes on.
	cur = Sub{Status: Trialing, ProviderSubID: "sub_1", ProviderStatus: "created"}
	res = Apply(cur, pullEvent(cur, Subscription{ID: "sub_1", Status: "authenticated"}, nil, t0), t0, DefaultConfig)
	require.Equal(t, Trialing, res.Sub.Status)
	require.Equal(t, "authenticated", res.Sub.ProviderStatus)

	// A newer webhook wins over an older fetch.
	cur.LastEventAt = tp(t0.Add(time.Second))
	require.Equal(t, OutcomeStaleIgnored, Apply(cur, pullEvent(cur, active, inv, t0), t0, DefaultConfig).Outcome)
}

func TestPullableOnlyGoodNews(t *testing.T) {
	require.True(t, Subscription{Status: "active", PaidCount: 1}.pullable())
	require.True(t, Subscription{Status: "authenticated"}.pullable())
	require.False(t, Subscription{Status: "active"}.pullable(), "nothing charged")
	for _, st := range []string{"created", "expired", "", "something_new"} {
		require.False(t, Subscription{Status: st, PaidCount: 3}.pullable(), st)
	}
}

// A renewal that fails, without any webhook: the shop keeps what it paid
// for, gets one grace period, and is suspended when that is over.
func TestPullFailedRenewal(t *testing.T) {
	end := t0.Add(-time.Hour)
	next := end.Add(30 * 24 * time.Hour)
	cur := Sub{Status: Active, ProviderSubID: "sub_1", ProviderStatus: "active", PeriodEnd: &end}
	p := Subscription{ID: "sub_1", Status: "pending", PaidCount: 1, CurrentStart: &end, CurrentEnd: &next}
	p = settle(p, nil, cur, t0)
	require.False(t, sameState(cur, true, p))
	res := Apply(cur, pullEvent(cur, p, nil, t0), t0, DefaultConfig)
	require.Equal(t, PastDue, res.Sub.Status)
	require.Equal(t, []Notice{{NoticePaymentFailed, "2026-10-24"}}, res.Notices)
	require.Equal(t, t0.Add(7*24*time.Hour), *res.Sub.GraceEnd)
	require.Equal(t, end, *res.Sub.PeriodEnd, "the new period is not paid")
	require.True(t, sameState(res.Sub, true, p), "applied once")
	require.True(t, canUpdateCard(res.Sub))
	require.False(t, CanCheckout(res.Sub), "a retry could charge next to a second subscription")

	// The provider gives up 3 days later: same grace period, and the shop
	// may start a new subscription.
	at := t0.Add(3 * 24 * time.Hour)
	p.Status = "halted"
	gone := Apply(res.Sub, pullEvent(res.Sub, p, nil, at), at, DefaultConfig)
	require.Equal(t, Grace, gone.Sub.Status)
	require.Equal(t, *res.Sub.GraceEnd, *gone.Sub.GraceEnd)
	require.Empty(t, gone.Notices)
	require.False(t, canUpdateCard(gone.Sub))
	require.True(t, CanCheckout(gone.Sub))
	after, notices, ok := Tick(gone.Sub, gone.Sub.GraceEnd.Add(time.Minute), DefaultConfig)
	require.True(t, ok)
	require.Equal(t, Suspended, after.Status)
	require.Equal(t, NoticeSuspended, notices[0].Kind)

	// Or a retry works: paid again, with the new period.
	p.Status, p.PaidCount, p.CurrentStart, p.CurrentEnd = "active", 2, &end, &next
	paid := Apply(res.Sub, pullEvent(res.Sub, p, &Invoice{ID: "inv_2", Status: "paid"}, at), at, DefaultConfig)
	require.Equal(t, Active, paid.Sub.Status)
	require.Nil(t, paid.Sub.GraceEnd)
	require.Equal(t, next, *paid.Sub.PeriodEnd)
}

func TestPullCancelled(t *testing.T) {
	end := t0.Add(10 * 24 * time.Hour)
	p := Subscription{ID: "sub_1", Status: "cancelled", PaidCount: 1, CurrentEnd: &end}
	cur := Sub{Status: Active, ProviderSubID: "sub_1", ProviderStatus: "active", PeriodEnd: &end}
	res := Apply(cur, pullEvent(cur, p, nil, t0), t0, DefaultConfig)
	require.Equal(t, Cancelled, res.Sub.Status)
	require.Equal(t, end, *res.Sub.PeriodEnd, "the paid days stay")

	// Cancelled in a trial: the trial goes on and another plan can be chosen.
	cur = Sub{Status: Trialing, TrialEnd: &end, ProviderSubID: "sub_1", ProviderStatus: "authenticated"}
	p.PaidCount, p.CurrentEnd = 0, nil
	res = Apply(cur, pullEvent(cur, p, nil, t0), t0, DefaultConfig)
	require.Equal(t, Trialing, res.Sub.Status)
	require.True(t, CanCheckout(res.Sub))
}

func TestCanCheckout(t *testing.T) {
	for _, st := range AllStatuses {
		for _, prov := range []string{"", "created", "expired", "cancelled", "completed"} {
			require.Equal(t, st != Suspended, CanCheckout(Sub{Status: st, ProviderSubID: "sub_1", ProviderStatus: prov}), "%s %s", st, prov)
		}
		again := st == Cancelled || st == Expired || st == ReadOnly
		require.Equal(t, again, CanCheckout(Sub{Status: st, ProviderSubID: "sub_1", ProviderStatus: "active"}), st)
	}
}

// What Razorpay answered after a charge had failed (test mode, 2026-12-14):
// still active, with the period moved on to a month nobody has paid.
func TestSettleUnpaidRenewal(t *testing.T) {
	month := 30 * 24 * time.Hour
	start, end := t0.Add(-month), t0
	paidInv := Invoice{ID: "inv_1", Status: "paid", PeriodStart: &start, PeriodEnd: &end}
	open := func(id string, n int) Invoice {
		return Invoice{ID: id, Status: "issued", IssuedAt: &end, PeriodStart: tp(end.Add(time.Duration(n-1) * month)), PeriodEnd: tp(end.Add(time.Duration(n) * month))}
	}
	p := Subscription{ID: "sub_1", Status: "active", PaidCount: 1, CurrentStart: tp(end.Add(month)), CurrentEnd: tp(end.Add(2 * month))}
	invs := []Invoice{open("inv_3", 2), open("inv_2", 1), paidInv}

	cur := Sub{Status: Active, ProviderSubID: "sub_1", ProviderStatus: "active", PeriodEnd: &end}
	got := settle(p, invs, cur, t0.Add(time.Hour))
	require.Equal(t, "active", got.Status, "the charge may still be on its way")
	require.Equal(t, end, *got.CurrentEnd, "paid until here, not two months more")
	require.True(t, sameState(cur, true, got))

	got = settle(p, invs, cur, t0.Add(25*time.Hour))
	require.Equal(t, "halted", got.Status)
	res := Apply(cur, pullEvent(cur, got, &paidInv, t0.Add(25*time.Hour)), t0.Add(25*time.Hour), DefaultConfig)
	require.Equal(t, Grace, res.Sub.Status)
	require.Equal(t, NoticePaymentFailed, res.Notices[0].Kind)
	require.True(t, CanCheckout(res.Sub), "the plan is started again")
	require.Equal(t, end, *res.Sub.PeriodEnd)
	require.True(t, sameState(res.Sub, true, settle(p, invs, res.Sub, t0.Add(26*time.Hour))), "told once")
	require.Equal(t, "pending", settle(p, invs, res.Sub, t0.Add(time.Hour)).Status, "an overdue shop is not reopened by an unpaid month")

	// Paid: the period is the one the provider says, missed months or not.
	now := open("inv_3", 2)
	now.Status = "paid"
	require.Equal(t, p, settle(p, []Invoice{now, open("inv_2", 1), paidInv}, res.Sub, t0.Add(48*time.Hour)))
	require.Equal(t, p, settle(p, []Invoice{paidInv}, cur, t0), "no open invoice")
	require.Equal(t, p, settle(p, nil, res.Sub, t0))

	// Two months open, one of them paid later: open again until the end of
	// that month, and the other one has its own 24 hours.
	first := open("inv_2", 1)
	first.Status = "paid"
	late := open("inv_3", 2)
	late.IssuedAt = tp(t0.Add(20 * time.Hour))
	got = settle(p, []Invoice{late, first, paidInv}, res.Sub, t0.Add(26*time.Hour))
	require.Equal(t, "active", got.Status)
	require.Equal(t, *first.PeriodEnd, *got.CurrentEnd)
	open2 := Apply(res.Sub, pullEvent(res.Sub, got, &first, t0.Add(26*time.Hour)), t0.Add(26*time.Hour), DefaultConfig)
	require.Equal(t, Active, open2.Sub.Status)
	require.Equal(t, *first.PeriodEnd, *open2.Sub.PeriodEnd)
	got = settle(p, []Invoice{late, first, paidInv}, open2.Sub, t0.Add(45*time.Hour))
	require.Equal(t, "halted", got.Status)

	// pending and halted carry the unpaid month's dates too.
	p.Status = "halted"
	require.Equal(t, end, *settle(p, invs, cur, t0).CurrentEnd)
	require.Nil(t, settle(p, nil, cur, t0).CurrentEnd)
}
