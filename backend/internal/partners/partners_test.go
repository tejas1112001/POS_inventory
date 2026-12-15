package partners

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
)

func ptr[T any](v T) *T { return &v }

func TestNormalizeMobile(t *testing.T) {
	for in, want := range map[string]string{
		"9876543210":       "9876543210",
		"+91 98765 43210":  "9876543210",
		"91-98765-43210":   "9876543210",
		"098765 43210":     "9876543210",
		"(+91) 6123456789": "6123456789",
	} {
		got, ok := NormalizeMobile(in)
		require.True(t, ok, in)
		require.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "12345", "5876543210", "98765432101", "98765abc10", "+1 415 555 0100", "9876543210; drop"} {
		_, ok := NormalizeMobile(in)
		require.False(t, ok, in)
	}
}

func TestCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c := newCode()
		require.True(t, ValidCode(c), c)
		require.NotContains(t, c[3:], "0")
		require.NotContains(t, c[3:], "O")
		seen[c] = true
	}
	require.Greater(t, len(seen), 195, "codes are random")
	require.False(t, ValidCode("MBP12345"))
	require.False(t, ValidCode("mbp234567"))
	require.False(t, ValidCode("XBP234567"))
}

func TestCommissionFor(t *testing.T) {
	pay := func(no int, paid int64) Payment { return Payment{No: no, PaidMinor: paid} }
	fixed := Rule{Kind: "fixed", FixedMinor: ptr(int64(50000)), Payments: "first"}
	require.Equal(t, int64(50000), CommissionFor(fixed, pay(1, 49900)).Amount)
	require.Zero(t, CommissionFor(fixed, pay(2, 49900)).Amount, "first payment only")
	require.Zero(t, CommissionFor(fixed, pay(1, 0)).Amount, "nothing paid")

	pct := Rule{Kind: "percent", PercentBP: ptr(1250), Payments: "first_n", MaxPayments: ptr(3)}
	require.Equal(t, int64(6237), CommissionFor(pct, pay(1, 49900)).Amount, "12.5% of ₹499 (no GST set), rounded down to the paisa")
	require.Equal(t, int64(6237), CommissionFor(pct, pay(3, 49900)).Amount)
	require.Zero(t, CommissionFor(pct, pay(4, 49900)).Amount)

	every := Rule{Kind: "percent", PercentBP: ptr(10000), Payments: "every"}
	require.Equal(t, int64(79900), CommissionFor(every, pay(24, 79900)).Amount)

	require.Zero(t, CommissionFor(Rule{Kind: "fixed", Payments: "first"}, pay(1, 100)).Amount, "broken rule pays nothing")
	require.Zero(t, CommissionFor(Rule{Kind: "percent", PercentBP: ptr(100), Payments: "weekly"}, pay(1, 100)).Amount)
	require.Zero(t, CommissionFor(fixed, pay(0, 100)).Amount)
}

func TestLaunchTerms(t *testing.T) {
	// Bronze 20%, Silver 25% from 10 customers, Gold 30% from 25; 12 months;
	// worked out on the full payment (no GST in the prices).
	r := Rule{Kind: "percent", PercentBP: ptr(2000), Payments: "months", Months: ptr(12), GSTBP: DefaultGSTBP,
		Tiers: []Tier{{"Bronze", 0, 2000}, {"Silver", 10, 2500}, {"Gold", 25, 3000}}}
	first := time.Date(2027, 1, 15, 10, 0, 0, 0, time.UTC)
	at := func(months, customers int) Payment {
		return Payment{No: months + 1, PaidMinor: 49900, PaidAt: first.AddDate(0, months, 0), FirstPaid: first, Customers: customers}
	}

	e := CommissionFor(r, at(0, 0))
	require.Equal(t, int64(49900), e.Base, "no GST is taken off")
	require.Equal(t, int64(9980), e.Amount, "20% of ₹499")
	require.Equal(t, "Bronze", e.Tier)
	require.Equal(t, 2000, *e.PercentBP)

	require.Equal(t, "Bronze", CommissionFor(r, at(1, 9)).Tier)
	require.Equal(t, "Silver", CommissionFor(r, at(1, 10)).Tier)
	require.Equal(t, int64(12475), CommissionFor(r, at(1, 10)).Amount, "25%")
	require.Equal(t, "Gold", CommissionFor(r, at(1, 25)).Tier)
	require.Equal(t, int64(14970), CommissionFor(r, at(1, 40)).Amount, "30%")

	require.Positive(t, CommissionFor(r, at(11, 0)).Amount, "month 12 still earns")
	require.Zero(t, CommissionFor(r, at(12, 0)).Amount, "12 months after the first payment: no more")
	yearly := Payment{No: 1, PaidMinor: 599900, PaidAt: first, FirstPaid: first}
	require.Equal(t, int64(119980), CommissionFor(r, yearly).Amount, "a yearly payment earns once, on ₹5,999")
	withGST := r
	withGST.GSTBP = 1800
	require.Equal(t, int64(8457), CommissionFor(withGST, at(0, 0)).Amount, "a rule can still take GST off: 20% of ₹422.88")
	require.Zero(t, CommissionFor(r, Payment{No: 1, PaidMinor: 49900, PaidAt: first}).Amount, "no first payment known")

	require.Equal(t, "Silver", r.NextTier(3).Name)
	require.Equal(t, "Gold", r.NextTier(10).Name)
	require.Nil(t, r.NextTier(25))
	require.Nil(t, Rule{}.TierFor(5))
}

func TestRefundsAndMoney(t *testing.T) {
	require.Equal(t, int64(42288), WithoutGST(49900, 1800))
	require.Equal(t, int64(49900), WithoutGST(49900, 0))
	require.Zero(t, WithoutGST(0, 1800))

	pct := ptr(2000)
	require.Equal(t, int64(8457), AfterRefund("percent", nil, pct, 1800, 49900, 0))
	require.Equal(t, int64(4228), AfterRefund("percent", nil, pct, 1800, 49900, 24950), "half refunded")
	require.Zero(t, AfterRefund("percent", nil, pct, 1800, 49900, 49900))
	require.Equal(t, int64(50000), AfterRefund("fixed", ptr(int64(50000)), nil, 1800, 49900, 100), "fixed stays until refunded in full")
	require.Zero(t, AfterRefund("fixed", ptr(int64(50000)), nil, 1800, 49900, 49900))

	require.Equal(t, "₹500.00", rupees(50000))
	require.Equal(t, "₹1,23,456.07", rupees(12345607))
	require.Equal(t, "₹0.05", rupees(5))
}

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	e, ok := apperr.As(err)
	require.True(t, ok, err)
	return e.Fields
}

func TestApplicationValidation(t *testing.T) {
	good := func() Application {
		return Application{Name: "  Asha Patil ", Phone: "+91 98765 43210", Email: "Asha@Example.com", City: "Pune", State: "Maharashtra",
			PartnerType: "consultant", Experience: "1to3", Categories: []string{"pharmacy", "grocery", "pharmacy"},
			SocialURL: "instagram.com/asha", Approach: "I visit medical shops in Pune every week."}
	}
	a := good()
	require.NoError(t, a.validate())
	require.Equal(t, "Asha Patil", a.Name)
	require.Equal(t, "9876543210", a.Phone)
	require.Equal(t, "asha@example.com", a.Email)
	require.Equal(t, []string{"pharmacy", "grocery"}, a.Categories)
	require.Equal(t, "https://instagram.com/asha", a.SocialURL)

	bad := Application{Name: "A", Phone: "123", Email: "x", PartnerType: "boss", Experience: "lots",
		Categories: []string{"jewellery"}, SocialURL: "javascript:alert(1)", Approach: strings.Repeat("x", 2001)}
	f := fieldsOf(t, bad.validate())
	for _, k := range []string{"name", "phone", "email", "city", "state", "partnerType", "experience", "categories", "socialUrl", "approach"} {
		require.Contains(t, f, k)
	}

	for _, v := range PartnerTypes {
		a = good()
		a.PartnerType = v
		require.NoError(t, a.validate(), v)
	}

	a = good()
	a.Approach = ""
	require.NoError(t, a.validate(), "the website does not ask it any more")
	require.Equal(t, approachNotAsked, a.Approach)

	a = good()
	a.Company = "Line one\x00"
	require.Contains(t, fieldsOf(t, a.validate()), "company")
}

func TestLeadValidation(t *testing.T) {
	in := LeadInput{BusinessName: "Shree Medical", OwnerName: "Ravi", Phone: "98200 12345", City: "Nashik", Category: "pharmacy", Outlets: 2, Demo: "yes"}
	require.NoError(t, in.validate())
	require.Equal(t, "9820012345", in.Phone)

	f := fieldsOf(t, (&LeadInput{Outlets: 0, Demo: "maybe", Category: "jewellery", Email: "nope"}).validate())
	for _, k := range []string{"businessName", "ownerName", "phone", "city", "category", "outlets", "demo", "email"} {
		require.Contains(t, f, k)
	}
}

func TestRuleValidation(t *testing.T) {
	r := RuleInput{Name: "Launch", Kind: "fixed", FixedMinor: ptr(int64(100000)), PercentBP: ptr(500), Payments: "first", MaxPayments: ptr(3)}
	require.NoError(t, r.validate())
	require.Nil(t, r.PercentBP, "a fixed rule drops the percentage")
	require.Nil(t, r.MaxPayments, "first payment only drops the count")
	require.Equal(t, DefaultHoldDays, *r.HoldDays)
	require.Equal(t, DefaultGSTBP, *r.GSTBP)

	f := fieldsOf(t, (&RuleInput{Name: "", Kind: "percent", PercentBP: ptr(0), Payments: "first_n", HoldDays: ptr(400), GSTBP: ptr(5000)}).validate())
	for _, k := range []string{"name", "percentBp", "maxPayments", "holdDays", "gstBp"} {
		require.Contains(t, f, k)
	}
	require.Contains(t, fieldsOf(t, (&RuleInput{Name: "x", Kind: "bonus", Payments: "every"}).validate()), "kind")
	require.Contains(t, fieldsOf(t, (&RuleInput{Name: "x", Kind: "fixed", FixedMinor: ptr(int64(1)), Payments: "months"}).validate()), "months")

	tiered := RuleInput{Name: "Tiers", Kind: "percent", Payments: "months", Months: ptr(12),
		Tiers: []Tier{{" Bronze ", 0, 2000}, {"Silver", 10, 2500}, {"Gold", 25, 3000}}}
	require.NoError(t, tiered.validate())
	require.Equal(t, 2000, *tiered.PercentBP, "the first tier's rate")
	require.Equal(t, "Bronze", tiered.Tiers[0].Name)
	for _, bad := range [][]Tier{
		{{"Only", 0, 2000}},               // one tier
		{{"A", 5, 2000}, {"B", 10, 2500}}, // first not at 0
		{{"A", 0, 2000}, {"B", 0, 2500}},  // not increasing
		{{"A", 0, 2000}, {"a", 10, 2500}}, // same name
		{{"A", 0, 2000}, {"B", 10, 0}},    // no rate
		{{"A", 0, 2000}, {"", 10, 2500}},  // no name
	} {
		in := RuleInput{Name: "x", Kind: "percent", Payments: "every", Tiers: bad}
		require.Contains(t, fieldsOf(t, in.validate()), "tiers", bad)
	}
}

func TestCleanURLAndLike(t *testing.T) {
	for _, bad := range []string{"ftp://x.com", "https://", "https://user:pw@x.com", "https://x.com/<script>"} {
		_, ok := cleanURL(bad)
		require.False(t, ok, bad)
	}
	require.Equal(t, `%50\%\_x%`, likePattern(" 50%_x "))
	require.Empty(t, likePattern("  "))
}

func TestCleanEmailCode(t *testing.T) {
	for in, want := range map[string]string{"042917": "042917", " 042 917 ": "042917"} {
		got, ok := cleanEmailCode(in)
		require.True(t, ok, in)
		require.Equal(t, want, got)
	}
	for _, in := range []string{"", "12345", "1234567", "12a456", "１２３４５６"} {
		_, ok := cleanEmailCode(in)
		require.False(t, ok, in)
	}
}
