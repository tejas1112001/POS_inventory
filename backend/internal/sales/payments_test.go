package sales

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestMapMethod(t *testing.T) {
	for in, want := range map[string]string{"": "cash", "Cash": "cash", "UPI": "upi", "GPay UPI": "upi", "Credit Card": "card",
		"card": "card", "Cheque": "cheque", "Bank Transfer": "deposit", "NEFT": "deposit", "Points": "points", "credit": "card", "Other": "cash"} {
		require.Equal(t, want, MapMethod(in), in)
	}
}

func TestSettle(t *testing.T) {
	total := dec("1000")
	// Old fields: missing paid = paid in full, one row.
	st, err := settle(total, cleanSale{}, "INR")
	require.NoError(t, err)
	require.Equal(t, "Paid", st.status)
	require.Len(t, st.rows, 1)
	require.Equal(t, "cash", st.rows[0].method)

	// Split: cash with change, UPI, rest on account.
	ten := dec("700")
	c := cleanSale{payments: []payLine{{method: "cash", amount: dec("500"), tendered: &ten}, {method: "upi", amount: dec("300"), reference: "txn"}, {method: "credit"}}}
	st, err = settle(total, c, "INR")
	require.NoError(t, err)
	require.True(t, st.paid.Equal(dec("800")))
	require.True(t, st.due.Equal(dec("200")))
	require.Equal(t, "Partial", st.status)
	require.Equal(t, []string{"cash", "upi", "credit"}, []string{st.rows[0].method, st.rows[1].method, st.rows[2].method})
	require.True(t, st.rows[0].change.Equal(dec("200")))
	require.True(t, st.rows[2].amount.Equal(dec("200")))
	require.Equal(t, "cash+upi+credit", st.methodLabel(nil))
	require.True(t, st.chg.Equal(dec("200")))

	// Nothing paid: all on account.
	st, err = settle(total, cleanSale{payments: []payLine{}}, "INR")
	require.NoError(t, err)
	require.Equal(t, "Unpaid", st.status)
	require.Len(t, st.rows, 1)

	// Refused: more than the total, cash tendered below the cash amount.
	_, err = settle(total, cleanSale{payments: []payLine{{method: "card", amount: dec("1000.01")}}}, "INR")
	require.Error(t, err)
	low := dec("100")
	_, err = settle(total, cleanSale{payments: []payLine{{method: "cash", amount: dec("500"), tendered: &low}}}, "INR")
	require.Error(t, err)
}

func TestValidatePayments(t *testing.T) {
	f := fieldErrs{}
	validatePayments([]paymentIn{{Method: "exchange"}, {Method: " "}}, f)
	require.Contains(t, f, "payments[0].method")
	require.Contains(t, f, "payments[1].method")
	f = fieldErrs{}
	validatePayments([]paymentIn{{Method: "upi"}}, f)
	require.Contains(t, f, "payments[0].amount")
}

func testMethods() methodSet {
	return methodSet{"cash": {Code: "cash", Name: "Cash", Active: true}, "upi": {Code: "upi", Name: "UPI", Active: true},
		"card": {Code: "card", Name: "Card", Active: true}, "credit": {Code: "credit", Name: "Credit"},
		"cheque": {Code: "cheque", Name: "Cheque"}, "paytm": {Code: "paytm", Name: "Paytm", Active: true}}
}

func TestMethodsCheck(t *testing.T) {
	ms := testMethods()
	// Unknown and turned-off methods are refused; store credit and the
	// on-account part have their own checks.
	c := cleanSale{payments: []payLine{{method: "paytm"}, {method: "cheque"}, {method: "bitcoin"}, {method: "credit"}, {method: "store_credit"}}}
	ae, ok := apperr.As(ms.check(&c, nil))
	require.True(t, ok)
	require.Len(t, ae.Fields, 2)
	require.Contains(t, ae.Fields["payments[1].method"], "Cheque is turned off")
	require.Equal(t, unknownMethod, ae.Fields["payments[2].method"])
	// An edit keeps a method the sale already has.
	c = cleanSale{payments: []payLine{{method: "cheque"}}}
	require.NoError(t, ms.check(&c, map[string]bool{"cheque": true}))
	require.Error(t, ms.creditOn())

	// The old payment_method text.
	for in, want := range map[string]string{"": "cash", "Cash": "cash", "credit": "card", "Paytm": "paytm", "GPay UPI": "upi"} {
		c := cleanSale{paymentMethod: &in}
		require.NoError(t, ms.check(&c, nil), in)
		require.Equal(t, want, c.method, in)
	}
	for _, in := range []string{"Other", "cheque", "points"} {
		c := cleanSale{paymentMethod: &in}
		require.Error(t, ms.check(&c, nil), in)
	}

	rows := []payLine{{method: "upi"}, {method: "card", name: "Old card"}, {method: "exchange"}}
	ms.name(rows)
	require.Equal(t, []string{"UPI", "Old card", ""}, []string{rows[0].name, rows[1].name, rows[2].name})
}

func TestMethodCode(t *testing.T) {
	all := []PaymentMethod{{Code: "paytm"}}
	for in, want := range map[string]string{"Paytm": "paytm_2", "Paytm Wallet": "paytm_wallet", "  HDFC -- Bank  ": "hdfc_bank", "\u092a\u0947\u091f\u0940\u090f\u092e": "method",
		"Cash!": "cash_2", "Exchange.": "exchange_2", "123 Pay": "pay", "A very long payment method name": "a_very_long_payme"} {
		got := methodCode(in, all)
		require.Equal(t, want, got, in)
		require.Regexp(t, `^[a-z][a-z0-9_]{0,19}$`, got)
	}
}
