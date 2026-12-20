//go:build integration

package isolation

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPaymentMethods (migration 00049): each shop's own payment methods.
// The defaults, adding, renaming, ordering and turning off; what the till
// and dues accept; names kept on old sales; permissions; nothing leaks to
// another shop.
func TestPaymentMethods(t *testing.T) {
	ctx := context.Background()
	const l = "c"
	host := tenants[l].Host
	tok, _ := ownerLogin(t, l)
	store := storeIDs(t, l, tok)[0]
	p := stockedProduct(t, l, tok, "PAY-METHODS", store, 100)
	const path = "/api/payment-methods"
	send := func(tk, method, path string, body any) resp {
		return do(t, rq{method: method, host: host, path: path, token: tk, body: body})
	}
	byCode := func(r resp) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, m := range list(t, r) {
			out[m["code"].(string)] = m
		}
		return out
	}
	set := func(code string, body map[string]any) resp {
		return send(tok, "PUT", fmt.Sprintf("%s/%v", path, byCode(get(t, host, path, tok))[code]["id"]), body)
	}
	sale := func(payments ...map[string]any) resp {
		return sell(t, l, tok, map[string]any{"orderItems": []map[string]any{line(p, 1)}, "storeId": store, "payments": payments}, nil)
	}
	pay := func(method string) map[string]any { return map[string]any{"method": method, "amount": 142.19} }

	// The defaults, in order.
	var codes, on []string
	for _, m := range list(t, get(t, host, path, tok)) {
		codes = append(codes, m["code"].(string))
		if m["active"].(bool) {
			on = append(on, m["name"].(string))
		}
		require.Equal(t, true, m["builtIn"])
	}
	require.Equal(t, []string{"cash", "upi", "card", "credit", "cheque", "deposit", "points"}, codes)
	require.Equal(t, []string{"Cash", "UPI", "Card", "Credit"}, on)

	// A turned-off method is refused, in payments[] and in the old field.
	off := sale(pay("cheque"))
	require.Equal(t, 400, off.Code, off.Raw)
	require.Contains(t, off.Raw, "Cheque is turned off")
	old := sell(t, l, tok, map[string]any{"orderItems": []map[string]any{line(p, 1)}, "storeId": store, "payment_method": "Cheque"}, nil)
	require.Equal(t, 400, old.Code, old.Raw)
	// The old field still works: "credit" from the old till is a card payment.
	old = sell(t, l, tok, map[string]any{"orderItems": []map[string]any{line(p, 1)}, "storeId": store, "method": "credit", "amountTendered": 0}, nil)
	require.Equal(t, 201, old.Code, old.Raw)
	require.Equal(t, "card", old.Body["payment_method"])

	// Add one; the code comes from the name and the till can use it.
	add := send(tok, "POST", path, map[string]any{"name": " Paytm  Wallet ", "icon": "wallet", "askReference": true})
	require.Equal(t, 201, add.Code, add.Raw)
	m := byCode(add)["paytm_wallet"]
	require.Equal(t, "Paytm Wallet", m["name"])
	require.Equal(t, true, m["active"])
	require.Equal(t, false, m["builtIn"])
	s1 := sale(map[string]any{"method": "cash", "amount": 100}, map[string]any{"method": "paytm_wallet", "amount": 42.19, "reference": "ptm-1"})
	require.Equal(t, 201, s1.Code, s1.Raw)
	require.Equal(t, "cash+paytm_wallet", s1.Body["payment_method"])
	require.Equal(t, "Paytm Wallet", s1.Body["payments"].([]any)[1].(map[string]any)["methodName"])

	// What is refused.
	for name, body := range map[string]map[string]any{
		"empty name": {"name": " "}, "same name": {"name": "paytm wallet"}, "the till's own name": {"name": "store credit"},
		"long name": {"name": "12345678901234567890123456789012345678901"}, "unknown icon": {"name": "X", "icon": "rocket"},
	} {
		require.Equal(t, 400, send(tok, "POST", path, body).Code, name)
	}
	require.Equal(t, 400, set("cash", map[string]any{"active": false}).Code, "cash stays on")
	require.Equal(t, 400, set("credit", map[string]any{"askReference": true}).Code)
	require.Equal(t, 400, set("upi", map[string]any{"code": "x"}).Code, "the code cannot change")
	require.Equal(t, 404, send(tok, "PUT", path+"/999999", map[string]any{"name": "X"}).Code)

	// Renamed and turned off: the old sale keeps its name and can be edited.
	r := set("paytm_wallet", map[string]any{"name": "Wallet", "active": false})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, 400, sale(pay("paytm_wallet")).Code)
	salePath := fmt.Sprintf("/api/sales/%v", s1.Body["id"])
	edit := send(tok, "PUT", salePath, map[string]any{"orderItems": []map[string]any{line(p, 1)}, "storeId": store, "note": "edited"})
	require.Equal(t, 200, edit.Code, edit.Raw)
	require.Equal(t, "Paytm Wallet", edit.Body["payments"].([]any)[1].(map[string]any)["methodName"])
	edit = send(tok, "PUT", salePath, map[string]any{"orderItems": []map[string]any{line(p, 1)}, "storeId": store, "payments": []map[string]any{pay("paytm_wallet")}})
	require.Equal(t, 200, edit.Code, edit.Raw)
	edit = send(tok, "PUT", salePath, map[string]any{"orderItems": []map[string]any{line(p, 1)}, "storeId": store, "payments": []map[string]any{pay("cheque")}})
	require.Equal(t, 400, edit.Code, "a turned-off method the sale does not have")
	rep := get(t, host, "/api/sales/report/payment-methods", tok)
	require.Contains(t, rep.Raw, `"name":"Wallet"`)

	// Order: every method once.
	var ids []any
	for _, m := range list(t, get(t, host, path, tok)) {
		ids = append([]any{m["id"]}, ids...)
	}
	require.Equal(t, 400, send(tok, "PUT", path+"/order", map[string]any{"ids": ids[1:]}).Code)
	require.Equal(t, 400, send(tok, "PUT", path+"/order", map[string]any{"ids": append(append([]any{}, ids[1:]...), ids[1])}).Code)
	o := send(tok, "PUT", path+"/order", map[string]any{"ids": ids})
	require.Equal(t, 200, o.Code, o.Raw)
	require.Equal(t, "paytm_wallet", list(t, o)[0]["code"])
	require.Equal(t, "cash", list(t, o)[len(ids)-1]["code"])

	// Credit: on account needs the method on; dues are collected with money.
	cu := send(tok, "POST", "/api/customers", map[string]any{"phone": "9800000049", "name": "Method Meera"})
	require.Equal(t, 201, cu.Code, cu.Raw)
	setCreditLimit(t, l, cu.Body["id"], "1000")
	onAccount := map[string]any{"orderItems": []map[string]any{line(p, 1)}, "storeId": store, "customerId": cu.Body["id"],
		"payments": []map[string]any{{"method": "credit"}}}
	c := sell(t, l, tok, onAccount, nil)
	require.Equal(t, 201, c.Code, c.Raw)
	require.Equal(t, 142.19, num(c.Body["due"]))
	require.Equal(t, 200, set("credit", map[string]any{"active": false}).Code)
	c = sell(t, l, tok, onAccount, nil)
	require.Equal(t, 400, c.Code, c.Raw)
	require.Contains(t, c.Raw, "Credit is turned off")
	dues := fmt.Sprintf("/api/customers/%v/payments", cu.Body["id"])
	for _, m := range []string{"credit", "points", "cheque", "paytm_wallet", "bitcoin", ""} {
		require.Equal(t, 400, send(tok, "POST", dues, map[string]any{"amount": 10, "method": m}).Code, m)
	}
	require.Equal(t, 200, set("paytm_wallet", map[string]any{"active": true}).Code)
	col := send(tok, "POST", dues, map[string]any{"amount": 10, "method": "paytm_wallet"})
	require.Equal(t, 201, col.Code, col.Raw)
	require.Equal(t, "Wallet", col.Body["methodName"])
	rev := send(tok, "POST", fmt.Sprintf("/api/customer-payments/%v/reverse", col.Body["id"]), map[string]any{"reason": "wrong customer"})
	require.Equal(t, 201, rev.Code, rev.Raw)

	// A biller reads the list and changes nothing; every change is audited.
	createUser(t, l, tok, "methods-biller@iso-c.test", "biller", "methods-biller-pass-1")
	btok, _ := login(t, l, "methods-biller@iso-c.test", "methods-biller-pass-1")
	require.Equal(t, 200, get(t, host, path, btok).Code)
	require.Equal(t, 403, send(btok, "POST", path, map[string]any{"name": "Mine"}).Code)
	require.Equal(t, 403, send(btok, "PUT", path+"/order", map[string]any{"ids": ids}).Code)
	var n int
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT count(*) FROM `+schema(l)+`.audit_log WHERE entity = 'payment_method'`).Scan(&n))
	require.Equal(t, 5, n, "one add, one rename, one order, credit off, wallet on")

	// Another shop has its own list.
	btk, _ := ownerLogin(t, "b")
	require.NotContains(t, get(t, tenants["b"].Host, path, btk).Raw, "paytm_wallet")
	require.Equal(t, 401, get(t, tenants["b"].Host, path, tok).Code)

	// Leave the shop as the other tests expect it.
	require.Equal(t, 200, set("credit", map[string]any{"active": true}).Code)
}
