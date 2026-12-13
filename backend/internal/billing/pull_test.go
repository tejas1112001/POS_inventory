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

	// A renewal: the notice is keyed by the invoice, like the webhook's.
	cur := Sub{Status: Active, ProviderSubID: "sub_1", ProviderStatus: "active", PeriodEnd: &end}
	renewed := active
	renewed.CurrentEnd, renewed.PaidCount = &next, 2
	res := Apply(cur, pullEvent(cur, renewed, inv, t0), t0, DefaultConfig)
	require.Equal(t, []Notice{{NoticeRenewal, "inv_9"}}, res.Notices)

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
	for _, st := range []string{"created", "pending", "halted", "cancelled", "completed", "expired", "paused", ""} {
		require.False(t, Subscription{Status: st, PaidCount: 3}.pullable(), st)
	}
}

func TestCanCheckout(t *testing.T) {
	for _, st := range AllStatuses {
		for _, prov := range []string{"", "created", "expired"} {
			require.Equal(t, st != Suspended, CanCheckout(Sub{Status: st, ProviderSubID: "sub_1", ProviderStatus: prov}), "%s %s", st, prov)
		}
		again := st == Cancelled || st == Expired || st == ReadOnly
		require.Equal(t, again, CanCheckout(Sub{Status: st, ProviderSubID: "sub_1", ProviderStatus: "active"}), st)
	}
}
