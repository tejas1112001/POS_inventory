//go:build integration

package isolation

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Profit & loss (docs/PROFIT_LOSS_REPORT.md). Shop A is shared with other
// tests, so the summary is checked by how much it moves; the option's own
// row is checked exactly.

func profitOf(t *testing.T, l, tok, qs string) map[string]any {
	t.Helper()
	r := get(t, tenants[l].Host, "/api/reports/profit"+qs, tok)
	require.Equal(t, 200, r.Code, r.Raw)
	return r.Body
}

func summaryOf(rep map[string]any) map[string]float64 {
	out := map[string]float64{}
	for k, v := range rep["summary"].(map[string]any) {
		if v != nil {
			if f, ok := v.(float64); ok {
				out[k] = f
			} else {
				out[k] = num(v)
			}
		}
	}
	return out
}

func rowOf(t *testing.T, rep map[string]any, list, sku string) map[string]any {
	t.Helper()
	for _, x := range rep[list].([]any) {
		r := x.(map[string]any)
		if r["sku"] == sku {
			return r
		}
	}
	t.Fatalf("no %s row for %s", list, sku)
	return nil
}

func TestProfitLossFiguresAndExpenses(t *testing.T) {
	tok, _ := ownerLogin(t, "a")
	host := tenants["a"].Host
	store := storeIDs(t, "a", tok)[0]
	qs := fmt.Sprintf("?storeId=%s", jsonID(store))
	before := summaryOf(profitOf(t, "a", tok, qs))

	body := addFormSingle("PNL-1", store, 20)
	body["variants"].([]map[string]any)[0]["cost"] = 50
	cp := createProduct(t, "a", tok, body)
	require.Equal(t, 201, cp.Code, cp.Raw)
	p := stocked{pid: cp.Body["id"].(float64), vid: cp.Body["ProductVariants"].([]any)[0].(map[string]any)["id"].(float64), sku: "PNL-1"}

	// 4 at 120.50 + 18 % GST (exclusive): 482.00 without GST, cost 4 × 50.
	sale := sell(t, "a", tok, posSale(store, line(p, 4)), nil)
	require.Equal(t, 201, sale.Code, sale.Raw)
	ret := postReturn(t, "a", tok, retBody(sale.Body["id"], store, retItem(p, 1)), nil)
	require.Equal(t, 201, ret.Code, ret.Raw)
	adj := postAdjustment(t, "a", tok, adjust(p.vid, store, "Subtraction", 2), nil)
	require.Equal(t, 201, adj.Code, adj.Raw)
	today := time.Now().UTC().Format("2006-01-02")
	ex := do(t, rq{method: "POST", host: host, path: "/api/expenses", token: tok,
		body: map[string]any{"date": today, "category": "  Shop   rent ", "amount": 300, "storeId": store, "note": "December"}})
	require.Equal(t, 201, ex.Code, ex.Raw)
	require.Equal(t, "Shop rent", ex.Body["category"])
	shopWide := do(t, rq{method: "POST", host: host, path: "/api/expenses", token: tok,
		body: map[string]any{"date": today, "category": "Accountant", "amount": 1000}})
	require.Equal(t, 201, shopWide.Code, shopWide.Raw)

	rep := profitOf(t, "a", tok, qs)
	after := summaryOf(rep)
	d := func(k string) float64 { return after[k] - before[k] }
	require.InDelta(t, 482.0, d("grossSales"), 0.001)
	require.InDelta(t, 120.5, d("returns"), 0.001)
	require.InDelta(t, 361.5, d("netSales"), 0.001)
	require.InDelta(t, 150.0, d("cogs"), 0.001)
	require.InDelta(t, 211.5, d("grossProfit"), 0.001)
	require.InDelta(t, 100.0, d("stockLosses"), 0.001, "2 taken out at cost 50")
	require.InDelta(t, 300.0, d("expenses"), 0.001, "the store's expense only, not the shop-wide one")
	require.InDelta(t, 211.5-100-300, d("netProfit"), 0.001)
	require.InDelta(t, after["grossProfit"]+after["shipping"]-after["stockLosses"]-after["expenses"], after["netProfit"], 0.001)

	v := rowOf(t, rep, "variants", "PNL-1")
	require.Equal(t, 4.0, num(v["soldQty"]))
	require.Equal(t, 1.0, num(v["returnedQty"]))
	require.Equal(t, 3.0, num(v["netQty"]))
	require.Equal(t, 361.5, num(v["revenue"]))
	require.Equal(t, 150.0, num(v["cost"]))
	require.Equal(t, 211.5, num(v["profit"]))
	require.Equal(t, 58.5, num(v["margin"]))
	require.Equal(t, 120.5, num(v["avgPrice"]))
	require.Equal(t, 50.0, num(v["avgCost"]))
	require.Equal(t, false, v["noCost"])
	require.Equal(t, "Product PNL-1", v["name"])
	require.Equal(t, "Uncategorized", v["category"])

	// All stores: the shop-wide expense counts too.
	all := summaryOf(profitOf(t, "a", tok, ""))
	require.GreaterOrEqual(t, all["expenses"], after["expenses"]+1000)

	// A product sold without a cost price is flagged.
	nc := stockedProduct(t, "a", tok, "PNL-NOCOST", store, 5)
	require.Equal(t, 201, sell(t, "a", tok, posSale(store, line(nc, 1)), nil).Code)
	rep = profitOf(t, "a", tok, qs)
	require.Equal(t, true, rowOf(t, rep, "variants", "PNL-NOCOST")["noCost"])
	require.GreaterOrEqual(t, num(rep["noCost"]), 1.0)
	require.NotEmpty(t, rep["warnings"])

	// Expenses: list, validation, edit, delete.
	id := jsonID(ex.Body["id"].(float64))
	list := get(t, host, fmt.Sprintf("/api/expenses?startDate=%s&endDate=%s&storeId=%s", today, today, jsonID(store)), tok)
	require.Equal(t, 200, list.Code, list.Raw)
	require.Contains(t, list.Raw, `"Shop rent"`)
	require.NotContains(t, list.Raw, `"Accountant"`, "storeId lists that store's expenses")
	bad := do(t, rq{method: "POST", host: host, path: "/api/expenses", token: tok, body: map[string]any{"date": "21-12-2026", "category": "", "amount": 0}})
	require.Equal(t, 400, bad.Code)
	for _, f := range []string{"date", "category", "amount"} {
		require.Contains(t, bad.Raw, `"`+f+`"`)
	}
	up := do(t, rq{method: "PUT", host: host, path: "/api/expenses/" + id, token: tok,
		body: map[string]any{"date": today, "category": "Shop rent", "amount": 350.255, "storeId": store}})
	require.Equal(t, 200, up.Code, up.Raw)
	require.Equal(t, 350.26, num(up.Body["amount"]))
	require.InDelta(t, 50.26, summaryOf(profitOf(t, "a", tok, qs))["expenses"]-after["expenses"], 0.001)
	require.Equal(t, 204, do(t, rq{method: "DELETE", host: host, path: "/api/expenses/" + id, token: tok}).Code)
	require.Equal(t, 404, do(t, rq{method: "DELETE", host: host, path: "/api/expenses/" + id, token: tok}).Code)
	require.InDelta(t, -300.0, summaryOf(profitOf(t, "a", tok, qs))["expenses"]-after["expenses"], 0.001)

	// Exports.
	x := get(t, host, "/api/reports/profit/export?format=xlsx"+strings.Replace(qs, "?", "&", 1), tok)
	require.Equal(t, 200, x.Code, x.Raw)
	sheet := xlsxRows(t, x.Raw)
	require.Equal(t, "Profit & loss", sheet[1][0])
	var labels []string
	for _, r := range sheet {
		if len(r) > 0 {
			labels = append(labels, r[0])
		}
	}
	require.Contains(t, labels, "Net profit")
	require.Contains(t, labels, "Gross profit")
	pdf := get(t, host, "/api/reports/profit/export?format=pdf&view=variant"+strings.Replace(qs, "?", "&", 1), tok)
	require.Equal(t, 200, pdf.Code, pdf.Raw)
	require.True(t, strings.HasPrefix(pdf.Raw, "%PDF"))
	require.Equal(t, 400, get(t, host, "/api/reports/profit/export?format=pdf&view=nope", tok).Code)
}

func TestProfitLossPermissionsAndIsolation(t *testing.T) {
	tok, _ := ownerLogin(t, "a")
	host := tenants["a"].Host
	ex := do(t, rq{method: "POST", host: host, path: "/api/expenses", token: tok,
		body: map[string]any{"date": time.Now().UTC().Format("2006-01-02"), "category": "Secret expense A", "amount": 10}})
	require.Equal(t, 201, ex.Code, ex.Raw)

	// Billers see reports but not the whole shop's costs, nor expenses.
	createUser(t, "a", tok, "pnl-biller@iso-a.test", "biller", "pnl-biller-pass-1")
	btok, _ := login(t, "a", "pnl-biller@iso-a.test", "pnl-biller-pass-1")
	require.Equal(t, 403, get(t, host, "/api/reports/profit", btok).Code)
	require.Equal(t, 403, get(t, host, "/api/reports/profit/export?format=xlsx", btok).Code)
	require.Equal(t, 403, get(t, host, "/api/expenses", btok).Code)
	require.Equal(t, 403, do(t, rq{method: "POST", host: host, path: "/api/expenses", token: btok,
		body: map[string]any{"date": "2026-12-01", "category": "x", "amount": 1}}).Code)

	// Another shop sees nothing of shop A.
	cTok, _ := ownerLogin(t, "c")
	setStatus(t, "c", "trialing")
	ch := tenants["c"].Host
	l := get(t, ch, "/api/expenses", cTok)
	require.Equal(t, 200, l.Code, l.Raw)
	require.NotContains(t, l.Raw, "Secret expense A")
	require.NotContains(t, get(t, ch, "/api/reports/profit", cTok).Raw, "Secret expense A")
	require.Equal(t, 404, do(t, rq{method: "DELETE", host: ch, path: "/api/expenses/" + jsonID(ex.Body["id"].(float64)), token: cTok}).Code)
	require.Equal(t, 401, get(t, ch, "/api/reports/profit", tok).Code)
}
