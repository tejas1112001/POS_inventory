//go:build integration

package isolation

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Catalog rules of the December 2026 batch: a category, brand or unit
// used by products cannot be deleted (counts, View, moving a category's
// products), product dates, HSN kept on an edit, Generate barcode,
// discount None, specific image messages, phone rules and the checkout's
// variant dimensions.

func TestCategoryBrandUnitInUse(t *testing.T) {
	l := billingTenant(t, "inuse-shop")
	tok, _ := ownerLogin(t, l)
	host := tenants[l].Host
	store := storeIDs(t, l, tok)[0]
	call := func(tk, method, path string, body any) resp {
		return do(t, rq{method: method, host: host, path: path, token: tk, body: body})
	}
	mk := func(path string, body map[string]any) float64 {
		r := call(tok, "POST", path, body)
		require.Equal(t, 201, r.Code, r.Raw)
		require.Equal(t, float64(0), r.Body["productCount"], path)
		return r.Body["id"].(float64)
	}
	snacks := mk("/api/categories", map[string]any{"name": "Snacks"})
	sweets := mk("/api/categories", map[string]any{"name": "Sweets"})
	empty := mk("/api/categories", map[string]any{"name": "Empty shelf"})
	brand := mk("/api/brands", map[string]any{"name": "Crunchy"})
	unit := mk("/api/units", map[string]any{"name": "Packet", "short_name": "pkt"})
	box := mk("/api/units", map[string]any{"name": "Carton", "short_name": "ctn"})
	sub := call(tok, "POST", "/api/sub-categories", map[string]any{"name": "Chips", "categoryId": snacks})
	require.Equal(t, 201, sub.Code, sub.Raw)

	body := addFormSingle("INUSE-1", store, 0) // no stock: it can be deleted at the end
	body["categoryId"], body["subCategoryId"], body["brandId"], body["unitId"] = snacks, sub.Body["id"], brand, unit
	body["units"] = []map[string]any{{"unitId": box, "factor": 12}}
	p := createProduct(t, l, tok, body)
	require.Equal(t, 201, p.Code, p.Raw)
	pid := jsonID(p.Body["id"].(float64))

	// Counts on the list and on the single-record read (View). The carton
	// counts: it is one of the product's other units.
	for _, c := range []struct {
		path string
		id   float64
		want float64
	}{{"/api/categories", snacks, 1}, {"/api/categories", sweets, 0}, {"/api/brands", brand, 1}, {"/api/units", unit, 1}, {"/api/units", box, 1}} {
		one := get(t, host, c.path+"/"+jsonID(c.id), tok)
		require.Equal(t, 200, one.Code, one.Raw)
		require.Equal(t, c.want, one.Body["productCount"], c.path)
		found := false
		for _, it := range list(t, get(t, host, c.path, tok)) {
			if it["id"] == c.id {
				found = true
				require.Equal(t, c.want, it["productCount"], c.path)
			}
		}
		require.True(t, found, c.path)
	}
	require.Equal(t, 404, get(t, host, "/api/categories/999999", tok).Code)
	require.Equal(t, 404, get(t, host, "/api/units/999999", tok).Code)

	// In use: 409 IN_USE with the count; nothing is deleted.
	for _, c := range []struct {
		path string
		id   float64
	}{{"/api/categories", snacks}, {"/api/brands", brand}, {"/api/units", unit}, {"/api/units", box}} {
		r := call(tok, "DELETE", c.path+"/"+jsonID(c.id), nil)
		require.Equal(t, 409, r.Code, r.Raw)
		require.Equal(t, "IN_USE", codeOf(r))
		require.Equal(t, float64(1), r.Body["details"].(map[string]any)["productCount"], c.path)
		require.Contains(t, r.Body["error"], "1 product uses this")
		require.Equal(t, 200, get(t, host, c.path+"/"+jsonID(c.id), tok).Code, "still there: "+c.path)
	}
	// Not in use: deleted; again: 404.
	require.Equal(t, 204, call(tok, "DELETE", "/api/categories/"+jsonID(empty), nil).Code)
	require.Equal(t, 404, call(tok, "DELETE", "/api/categories/"+jsonID(empty), nil).Code)

	// Moving a category's products needs products:edit as well.
	mover := userWithPerms(t, l, tok, "mover@inuse-shop.test", "categories:view", "categories:delete")
	r := call(mover, "POST", "/api/categories/"+jsonID(snacks)+"/move-products", map[string]any{"toCategoryId": sweets, "delete": true})
	require.Equal(t, 403, r.Code, r.Raw)
	// Bad targets.
	require.Equal(t, 400, call(tok, "POST", "/api/categories/"+jsonID(snacks)+"/move-products", map[string]any{"toCategoryId": snacks}).Code)
	require.Equal(t, 400, call(tok, "POST", "/api/categories/"+jsonID(snacks)+"/move-products", map[string]any{"toCategoryId": empty}).Code, "a deleted category")
	require.Equal(t, 400, call(tok, "POST", "/api/categories/"+jsonID(snacks)+"/move-products", map[string]any{}).Code)

	// Move and delete in one step: the sub-category (of the old category) is cleared.
	r = call(tok, "POST", "/api/categories/"+jsonID(snacks)+"/move-products", map[string]any{"toCategoryId": sweets, "delete": true})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, float64(1), r.Body["moved"])
	require.Equal(t, true, r.Body["deleted"])
	got := get(t, host, "/api/products/"+pid, tok)
	require.Equal(t, 200, got.Code, got.Raw)
	require.Equal(t, sweets, got.Body["categoryId"])
	require.Nil(t, got.Body["subCategoryId"])
	require.Equal(t, 404, get(t, host, "/api/categories/"+jsonID(snacks), tok).Code)
	var audits int
	require.NoError(t, admin(t).QueryRow(context.Background(), `SELECT count(*) FROM `+schema(l)+`.audit_log WHERE action = 'category.move_products'`).Scan(&audits))
	require.Equal(t, 1, audits)

	// The product still saves after the move (its references all exist).
	up := got.Body
	upd := map[string]any{"name": up["name"], "productType": "single", "categoryId": sweets, "brandId": brand, "unitId": unit,
		"variants": []map[string]any{{"id": up["ProductVariants"].([]any)[0].(map[string]any)["id"], "sku": "INUSE-1", "price": 120.5}}}
	require.Equal(t, 200, call(tok, "PUT", "/api/products/"+pid, upd).Code)

	// Once the product is deleted, the brand and units can go.
	require.Equal(t, 204, call(tok, "DELETE", "/api/products/"+pid, nil).Code)
	require.Equal(t, 204, call(tok, "DELETE", "/api/brands/"+jsonID(brand), nil).Code)
	require.Equal(t, 204, call(tok, "DELETE", "/api/units/"+jsonID(unit), nil).Code)
	require.Equal(t, 204, call(tok, "DELETE", "/api/units/"+jsonID(box), nil).Code)
}

func TestProductDatesHSNDiscountAndBarcode(t *testing.T) {
	l := billingTenant(t, "pdates-shop")
	tok, _ := ownerLogin(t, l)
	host := tenants[l].Host
	store := storeIDs(t, l, tok)[0]
	var today string
	require.NoError(t, admin(t).QueryRow(context.Background(),
		`SELECT to_char((now() AT TIME ZONE (SELECT timezone FROM `+schema(l)+`.settings WHERE id = 1))::date, 'YYYY-MM-DD')`).Scan(&today))
	day := func(offset int) string {
		var s string
		require.NoError(t, admin(t).QueryRow(context.Background(), `SELECT to_char($1::date + $2::int, 'YYYY-MM-DD')`, today, offset).Scan(&s))
		return s
	}
	withDates := func(sku, mfg, exp string) map[string]any {
		b := addFormSingle(sku, store, 3)
		v := b["variants"].([]map[string]any)[0]
		v["manufacturedDate"], v["expiryDate"] = mfg, exp
		return b
	}
	field := func(r resp) string { return errField(r) }

	r := createProduct(t, l, tok, withDates("PD-FUT", day(1), day(400)))
	require.Equal(t, 400, r.Code, r.Raw)
	require.Equal(t, "variants[0].manufacturedDate", field(r))
	require.Contains(t, r.Raw, "cannot be in the future")
	r = createProduct(t, l, tok, withDates("PD-ORDER", day(-10), day(-10)))
	require.Equal(t, 400, r.Code, r.Raw)
	require.Equal(t, "variants[0].expiryDate", field(r))
	require.Contains(t, r.Raw, "after the manufacturing date")
	r = createProduct(t, l, tok, withDates("PD-PAST", day(-100), day(-1)))
	require.Equal(t, 400, r.Code, r.Raw)
	require.Contains(t, r.Raw, "already passed")

	// Valid: made today, expires today (not expired yet), with an HSN code.
	b := withDates("PD-OK", today, today)
	b["hsnCode"] = "0902"
	b["discountType"], b["discountValue"] = "", "5" // None: the value is dropped
	ok := createProduct(t, l, tok, b)
	require.Equal(t, 400, ok.Code, "expiry on the manufacturing day is not after it")
	b = withDates("PD-OK", day(-30), today)
	b["hsnCode"] = "0902"
	b["discountType"], b["discountValue"] = "", "5"
	ok = createProduct(t, l, tok, b)
	require.Equal(t, 201, ok.Code, ok.Raw)
	require.Equal(t, "0902", ok.Body["hsnCode"])
	require.Nil(t, ok.Body["discountType"])
	require.Nil(t, ok.Body["discountValue"])
	pid := jsonID(ok.Body["id"].(float64))
	v0 := ok.Body["ProductVariants"].([]any)[0].(map[string]any)

	// An edit may keep or set a past expiry date (old stock) and keeps a
	// manufacturing date saved earlier; it may not move it into the future.
	edit := func(mfg, exp any, hsn any) resp {
		return do(t, rq{method: "PUT", host: host, path: "/api/products/" + pid, token: tok, body: map[string]any{
			"name": "Product PD-OK", "productType": "single", "hsnCode": hsn,
			"variants": []map[string]any{{"id": v0["id"], "sku": "PD-OK", "price": 120.5, "manufacturedDate": mfg, "expiryDate": exp}}}})
	}
	e := edit(day(-30), day(-2), "0902")
	require.Equal(t, 200, e.Code, e.Raw)
	ev := e.Body["ProductVariants"].([]any)[0].(map[string]any)
	require.Equal(t, day(-2), ev["expiryDate"])
	require.Equal(t, "0902", e.Body["hsnCode"], "the edit sheet now sends the HSN code back")
	require.Equal(t, 400, edit(day(3), day(10), "0902").Code, "manufacturing date in the future")
	require.Equal(t, 400, edit(day(-30), day(-31), "0902").Code, "expiry before manufacturing")
	require.Equal(t, 400, edit(day(-30), day(10), "12345678901").Code, "HSN is 2 to 8 digits")

	// Generate barcode: refused while the Barcode labels module is off.
	g := addFormSingle("PD-GEN", store, 1)
	g["variants"].([]map[string]any)[0]["itemBarcode"] = ""
	g["itemBarcode"] = ""
	g["generateBarcode"] = true
	off := createProduct(t, l, tok, g)
	require.Equal(t, 403, off.Code, off.Raw)
	require.Equal(t, "MODULE_OFF", codeOf(off))
	setModules(t, l, "clothing")
	tok, _ = ownerLogin(t, l)
	on := createProduct(t, l, tok, g)
	require.Equal(t, 201, on.Code, on.Raw)
	code, _ := on.Body["ProductVariants"].([]any)[0].(map[string]any)["itemBarcode"].(string)
	require.Len(t, code, 13)
	require.True(t, strings.HasPrefix(code, "2"), code)
	// A typed barcode is kept even with the flag.
	g2 := addFormSingle("PD-GEN2", store, 1)
	g2["generateBarcode"] = true
	kept := createProduct(t, l, tok, g2)
	require.Equal(t, 201, kept.Code, kept.Raw)
	require.Equal(t, "BCPD-GEN2", kept.Body["ProductVariants"].([]any)[0].(map[string]any)["itemBarcode"])
}

func TestImageMessagesAndPhoneRules(t *testing.T) {
	l := billingTenant(t, "phone-shop")
	tok, _ := ownerLogin(t, l)
	host := tenants[l].Host
	call := func(method, path string, body any) resp {
		return do(t, rq{method: method, host: host, path: path, token: tok, body: body})
	}

	// A GIF picture: the message says which rule failed.
	var gb bytes.Buffer
	require.NoError(t, gif.Encode(&gb, image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White}), nil))
	r := call("POST", "/api/categories", map[string]any{"name": "Gif cat", "image": "data:image/gif;base64," + base64.StdEncoding.EncodeToString(gb.Bytes())})
	require.Equal(t, 400, r.Code, r.Raw)
	require.Contains(t, r.Body["fields"].(map[string]any)["image"], "PNG, JPEG or WebP")

	// Customers: a 10-digit mobile number is required and saved as the digits.
	r = call("POST", "/api/customers", map[string]any{"name": "No phone"})
	require.Equal(t, 400, r.Code, r.Raw)
	require.Equal(t, "phone", errField(r))
	r = call("POST", "/api/customers", map[string]any{"name": "Bad phone", "phone": "12345"})
	require.Equal(t, 400, r.Code, r.Raw)
	require.Contains(t, r.Raw, "10-digit mobile")
	r = call("POST", "/api/customers", map[string]any{"name": "Good phone", "phone": "+91 98765-43210"})
	require.Equal(t, 201, r.Code, r.Raw)
	require.Equal(t, "9876543210", r.Body["phone"])
	cid := jsonID(r.Body["id"].(float64))
	require.Equal(t, 400, call("PUT", "/api/customers/"+cid, map[string]any{"name": "Good phone"}).Code, "an edit needs the phone too")

	// The walk-in customer needs none.
	var walkIn int64
	require.NoError(t, admin(t).QueryRow(context.Background(), `SELECT default_customer_id FROM `+schema(l)+`.settings`).Scan(&walkIn))
	w := call("PUT", fmt.Sprintf("/api/customers/%d", walkIn), map[string]any{"name": "Walk-in Customer"})
	require.Equal(t, 200, w.Code, w.Raw)

	// Suppliers: 10 to 15 digits, saved as typed (landlines too).
	require.Equal(t, 400, call("POST", "/api/suppliers", map[string]any{"name": "No phone co"}).Code)
	require.Equal(t, 400, call("POST", "/api/suppliers", map[string]any{"name": "Short co", "phone": "12345"}).Code)
	s := call("POST", "/api/suppliers", map[string]any{"name": "Landline co", "phone": "020 2345 6789"})
	require.Equal(t, 201, s.Code, s.Raw)
	require.Equal(t, "020 2345 6789", s.Body["phone"])
}

func TestPOSVariantDimensions(t *testing.T) {
	l := billingTenant(t, "posdims-shop")
	setModules(t, l, "clothing")
	tok, _ := ownerLogin(t, l)
	host := tenants[l].Host
	store := storeIDs(t, l, tok)[0]
	p := createProduct(t, l, tok, variableProduct("Dims tee", "", store, []string{"size", "colour"}, nil,
		map[string]any{"sku": "DIM-M-RED", "attributes": map[string]any{"size": "M", "colour": "Red"}},
		map[string]any{"sku": "DIM-S-RED", "attributes": map[string]any{"size": "S", "colour": "Red"}}))
	require.Equal(t, 201, p.Code, p.Raw)
	plain := createProduct(t, l, tok, addFormSingle("DIM-PLAIN", store, 2))
	require.Equal(t, 201, plain.Code, plain.Raw)

	r := get(t, host, "/api/products/pos?storeId="+jsonID(store), tok)
	require.Equal(t, 200, r.Code, r.Raw)
	seen := 0
	for _, it := range list(t, r) {
		switch it["name"] {
		case "Dims tee":
			seen++
			dims := it["variantDims"].([]any)
			require.Len(t, dims, 2)
			size := dims[0].(map[string]any)
			require.Equal(t, "size", size["key"])
			require.Equal(t, "Size", size["label"])
			require.NotEmpty(t, size["choices"], "the shop's order of sizes")
			require.Equal(t, "colour", dims[1].(map[string]any)["key"])
		case "Product DIM-PLAIN":
			seen++
			require.Nil(t, it["variantDims"], "left out without dimensions")
		}
	}
	require.Equal(t, 2, seen)
}

// A supplier's name is taken once, whatever its capitals and spaces
// (migration 00048), also when two requests save it at the same moment.
func TestSupplierNameTaken(t *testing.T) {
	l := billingTenant(t, "supname-shop")
	tok, _ := ownerLogin(t, l)
	host := tenants[l].Host
	call := func(method, path string, body any) resp {
		return do(t, rq{method: method, host: host, path: path, token: tok, body: body})
	}
	body := func(name string) map[string]any { return map[string]any{"name": name, "phone": "9800000002"} }
	first := call("POST", "/api/suppliers", body("  ABC   Traders "))
	require.Equal(t, 201, first.Code, first.Raw)
	require.Equal(t, "ABC Traders", first.Body["name"])
	firstPath := "/api/suppliers/" + jsonID(first.Body["id"].(float64))

	refused := func(r resp) {
		t.Helper()
		require.Equal(t, 409, r.Code, r.Raw)
		require.Equal(t, `A supplier named "ABC Traders" already exists.`, r.Body["error"])
		require.Equal(t, r.Body["error"], r.Body["fields"].(map[string]any)["name"])
	}
	for _, n := range []string{"ABC Traders", "abc traders", " ABC Traders ", "Abc\tTRADERS", "ABC\u00a0Traders"} {
		refused(call("POST", "/api/suppliers", body(n)))
	}
	other := call("POST", "/api/suppliers", body("ABC Traders Pune"))
	require.Equal(t, 201, other.Code, other.Raw)
	otherPath := "/api/suppliers/" + jsonID(other.Body["id"].(float64))
	refused(call("PUT", otherPath, body("abc TRADERS")))

	// A supplier keeps its own name on an edit, in other capitals too.
	own := call("PUT", firstPath, body("Abc Traders"))
	require.Equal(t, 200, own.Code, own.Raw)
	require.Equal(t, "Abc Traders", own.Body["name"])

	// Inactive suppliers still hold their name; deleted ones do not.
	in := body("Abc Traders")
	in["status"] = "Inactive"
	require.Equal(t, 200, call("PUT", firstPath, in).Code)
	require.Contains(t, call("POST", "/api/suppliers", body("ABC traders")).Body["error"], "(it is inactive)")
	require.Equal(t, 204, call("DELETE", firstPath, nil).Code)
	require.Equal(t, 201, call("POST", "/api/suppliers", body("ABC traders")).Code)

	// Another shop has its own names.
	tokA, _ := ownerLogin(t, "a")
	r := do(t, rq{method: "POST", host: tenants["a"].Host, path: "/api/suppliers", token: tokA, body: body("ABC Traders Pune")})
	require.Equal(t, 201, r.Code, r.Raw)

	codes := make(chan int, 6)
	for range cap(codes) {
		go func() { codes <- call("POST", "/api/suppliers", body("Race Supplies")).Code }()
	}
	n := map[int]int{}
	for range cap(codes) {
		n[<-codes]++
	}
	require.Equal(t, map[int]int{201: 1, 409: 5}, n)
}
