package main

// The extra steps for -kind veluno, the full demo shop. Each step checks
// what is already there first, so running the seed again is safe.
//
// The shop was called Minto Mart from 2026-12-20 to 2026-12-24. Its
// internal codes keep that name: the SD-MM SKUs, the SEED-MI-* purchase
// references and the seed-minto-mart-* idempotency keys. The live shop's
// records were made with them, and new codes would make a re-run add
// everything again.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	mainStoreName   = "Veluno Koramangala"
	branchStoreName = "Veluno Indiranagar"
)

// ------------------------------------------------------------- pictures

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func fileSlug(name string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// picture finds <images>/<folder>/<slug of name>.png|jpg|jpeg|webp.
func (s *seeder) picture(folder, name string) string {
	if s.images == "" {
		return ""
	}
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp"} {
		p := filepath.Join(s.images, folder, fileSlug(name)+ext)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

var purposes = map[string]string{"products": "product_image", "categories": "category_image", "brands": "brand_image",
	"logo": "tenant_logo", "store_logo": "store_logo", "store_banner": "store_banner", "campaign": "campaign_image"}

// upload sends a picture to POST /api/files and returns its URL ("" when
// there is no picture or the shop refuses it).
func (s *seeder) upload(path, purpose string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path) //nolint:gosec // a picture from the folder given with -images
	if err != nil {
		fmt.Fprintf(os.Stdout, "  picture %s skipped: %v\n", path, err)
		return ""
	}
	if len(data) > 2<<20 {
		fmt.Fprintf(os.Stdout, "  picture %s skipped: over 2 MB\n", path)
		return ""
	}
	for try := 0; try < 3; try++ {
		if s.c.token == "" {
			if err := s.c.login(); err != nil {
				fail("%v", err)
			}
		}
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("purpose", purpose)
		fw, _ := w.CreateFormFile("file", filepath.Base(path))
		_, _ = fw.Write(data)
		_ = w.Close()
		req, _ := http.NewRequestWithContext(context.Background(), "POST", s.c.base+"/api/files", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+s.c.token)
		res, err := s.c.http.Do(req)
		if err != nil {
			fail("upload %s: %v", path, err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		switch res.StatusCode {
		case 401:
			s.c.token = ""
			continue
		case 429:
			time.Sleep(20 * time.Second)
			continue
		}
		r := resp{code: res.StatusCode, raw: string(raw)}
		_ = json.Unmarshal(raw, &r.body)
		if r.code != 201 {
			fmt.Fprintf(os.Stdout, "  picture %s skipped: %d %s\n", path, r.code, r.raw)
			return ""
		}
		s.made["pictures"]++
		return str(r.obj()["url"])
	}
	return ""
}

// withImage adds "image" to a new record's body when its picture exists.
func (s *seeder) withImage(body map[string]any, folder, name string) map[string]any {
	if s.kind != "veluno" {
		return body
	}
	if u := s.upload(s.picture(folder, name), purposes[folder]); u != "" {
		body["image"] = u
	}
	return body
}

// ------------------------------------------------------------ shop setup

// setupShop runs before the catalogue: shop details, modules, attributes,
// return and batch rules, a label layout and the two stores.
func (s *seeder) setupShop() {
	set := s.c.do("GET", "/api/settings", nil, nil).obj()
	body := map[string]any{
		"businessName": "Veluno", "legalName": "Veluno Lifestyle Pvt Ltd",
		"address": "80 Feet Road, Koramangala 4th Block\nBengaluru, Karnataka 560034",
		"phone":   "+91 98450 00100", "email": "store@mintobill.com",
		"currency": "INR", "locale": "en-IN", "timezone": "Asia/Kolkata",
		"taxLabel": "GST", "stateCode": "29", "taxRegistrationNo": gstin("29AAAAA0000A1Z"), "taxSplit": "cgst_sgst",
		"pricesIncludeTax": true, "maxDiscountPct": 15, "invoicePrefix": "VEL",
		"receiptHeader":    "Thank you for shopping at Veluno!",
		"receiptFooter":    "Exchanges within 15 days with this receipt.\nShop online: veluno.mintobill.com",
		"showMrpOnReceipt": true, "lowStockEmail": false, "receiptPaper": "80mm",
	}
	if str(set["logo"]) == "" {
		if u := s.upload(s.picture("shop", "logo"), "tenant_logo"); u != "" {
			body["logo"] = u
		}
	}
	if r := s.c.do("PUT", "/api/settings", body, nil); r.code != 200 {
		fail("shop settings: %d %s", r.code, r.raw)
	}
	fmt.Fprintln(os.Stdout, "shop settings: Veluno, GSTIN", gstin("29AAAAA0000A1Z"))

	all := []string{"product_attributes", "barcode_labels", "stock_counts", "batch_expiry"}
	if r := s.c.do("PUT", "/api/settings/business", map[string]any{"modules": all}, nil); r.code != 200 {
		fail("switch on modules: %d %s", r.code, r.raw)
	}
	fmt.Fprintln(os.Stdout, "modules on:", strings.Join(all, ", "))

	s.attributes()

	ret := map[string]any{"refund": true, "storeCredit": true, "exchange": true, "timeLimitDays": 15,
		"requireLinkedSale": false, "conditions": true, "restockConditions": []string{"resellable"}}
	if r := s.c.do("PUT", "/api/settings/returns", ret, nil); r.code != 200 {
		fail("return rules: %d %s", r.code, r.raw)
	}
	if r := s.c.do("PUT", "/api/settings/batches", map[string]any{"nearExpiryDays": 90, "minDaysToSell": 15, "expiryDigest": false}, nil); r.code != 200 {
		fail("batch rules: %d %s", r.code, r.raw)
	}
	lay := map[string]any{"layouts": []any{map[string]any{"id": "veluno-tag", "name": "Veluno tag 50 x 30",
		"pageWidth": 50, "pageHeight": 30, "marginTop": 0, "marginLeft": 0, "labelWidth": 50, "labelHeight": 30,
		"columns": 1, "rows": 1, "gapX": 0, "gapY": 0, "fields": []string{"name", "variant", "price", "mrp", "barcode", "barcodeText"}}}}
	if r := s.c.do("PUT", "/api/settings/labels", lay, nil); r.code != 200 {
		fmt.Fprintf(os.Stdout, "  label layout skipped: %d %s\n", r.code, r.raw)
	}
	s.stores()
}

// attributes makes the size, colour and product attributes the fashion
// products use, adding any missing choices.
func (s *seeder) attributes() {
	sizes, colours := []string{}, []string{}
	for _, p := range s.d.products {
		for _, v := range p.sizes {
			if !slices.Contains(sizes, v) {
				sizes = append(sizes, v)
			}
		}
		for _, v := range p.colours {
			if !slices.Contains(colours, v) {
				colours = append(colours, v)
			}
		}
	}
	want := []map[string]any{
		{"key": "size", "label": "Size", "level": "variant", "kind": "choice", "choices": sizes, "sort": 1},
		{"key": "colour", "label": "Colour", "level": "variant", "kind": "choice", "choices": colours, "sort": 2},
		{"key": "department", "label": "Department", "level": "product", "kind": "choice", "choices": []string{"Men", "Women", "Kids", "Unisex"}, "sort": 3},
		{"key": "season", "label": "Season", "level": "product", "kind": "choice", "choices": []string{"All season", "Spring/Summer", "Autumn/Winter"}, "sort": 4},
		{"key": "fabric", "label": "Fabric", "level": "product", "kind": "text", "sort": 5},
		{"key": "size_system", "label": "Size system", "level": "product", "kind": "choice", "choices": []string{"UK", "US", "EU", "India"}, "sort": 6},
	}
	have := map[string]map[string]any{}
	for _, it := range s.c.do("GET", "/api/attributes", nil, nil).list() {
		m := it.(map[string]any)
		have[str(m["key"])] = m
	}
	for _, w := range want {
		w["status"] = "Active"
		old, ok := have[str(w["key"])]
		if !ok {
			if r := s.c.do("POST", "/api/attributes", w, nil); r.code != 201 {
				fail("attribute %s: %d %s", w["key"], r.code, r.raw)
			}
			s.made["attributes"]++
			continue
		}
		if w["kind"] != "choice" {
			continue
		}
		cur := []string{}
		for _, c := range old["choices"].([]any) {
			cur = append(cur, str(c))
		}
		missing := false
		for _, c := range w["choices"].([]string) {
			if !slices.ContainsFunc(cur, func(x string) bool { return strings.EqualFold(x, c) }) {
				cur, missing = append(cur, c), true
			}
		}
		if missing {
			w["choices"] = cur
			if r := s.c.do("PUT", fmt.Sprintf("/api/attributes/%v", old["id"]), w, nil); r.code != 200 {
				fail("attribute %s: %d %s", w["key"], r.code, r.raw)
			}
		}
	}
	fmt.Fprintf(os.Stdout, "attributes: %d\n", len(want))
}

// stores names the first store and adds the second (branch).
func (s *seeder) stores() {
	list := s.c.do("GET", "/api/stores", nil, nil).list()
	main := list[0].(map[string]any)
	s.store = num(main["id"])
	if str(main["name"]) != mainStoreName {
		r := s.c.do("PUT", fmt.Sprintf("/api/stores/%v", main["id"]), map[string]any{"name": mainStoreName,
			"address": "80 Feet Road, Koramangala 4th Block, Bengaluru 560034", "phone": "+91 98450 00100", "stateCode": "29"}, nil)
		if r.code != 200 {
			fail("rename the main store: %d %s", r.code, r.raw)
		}
	}
	for _, it := range list {
		if m := it.(map[string]any); str(m["name"]) == branchStoreName {
			s.branch = num(m["id"])
		}
	}
	if s.branch == 0 {
		r := s.c.do("POST", "/api/stores", map[string]any{"name": branchStoreName, "status": "Active",
			"address": "12th Main, HAL 2nd Stage, Indiranagar, Bengaluru 560038", "phone": "+91 98450 00101", "stateCode": "29"}, nil)
		if r.code != 201 && r.code != 200 {
			fmt.Fprintf(os.Stdout, "  second store skipped (plan limit?): %d %s\n", r.code, r.raw)
		} else {
			s.branch = num(r.obj()["id"])
			s.made["stores"]++
		}
	}
	fmt.Fprintf(os.Stdout, "stores: %s (%v), %s (%v)\n", mainStoreName, s.store, branchStoreName, s.branch)
}

// ---------------------------------------------------------------- extras

// demoExtras runs after the seed sales.
func (s *seeder) demoExtras() {
	s.staff()
	s.morePurchases()
	s.branchStock()
	s.creditAndStoreCredit()
	s.heldCart()
	s.stockWork()
	s.batchWork()
	s.onlineShop()
	s.campaign()
}

func (s *seeder) varByName(name string) *variant {
	for _, v := range s.vars {
		if v.p.name == name {
			return v
		}
	}
	fail("no product %q", name)
	return nil
}

func (s *seeder) notes(path, prefix string) map[string]bool {
	out := map[string]bool{}
	for _, it := range s.c.all(path) {
		if n := str(it.(map[string]any)["note"]); strings.HasPrefix(n, prefix) {
			out[n] = true
		}
	}
	return out
}

// staff adds a Store Manager role, a manager and a cashier (Biller).
func (s *seeder) staff() {
	roles := map[string]float64{}
	for _, it := range s.c.do("GET", "/api/roles", nil, nil).list() {
		m := it.(map[string]any)
		roles[str(m["name"])] = num(m["id"])
	}
	if _, ok := roles["Store Manager"]; !ok {
		skip := map[string]bool{"users": true, "roles": true, "settings": true, "billing": true, "audit": true,
			"modules": true, "stores": true, "campaigns": true}
		ids := []float64{}
		for _, it := range s.c.do("GET", "/api/roles/permissions", nil, nil).list() {
			m := it.(map[string]any)
			if !skip[str(m["module"])] && str(m["action"]) != "delete" {
				ids = append(ids, num(m["id"]))
			}
		}
		r := s.c.do("POST", "/api/roles", map[string]any{"name": "Store Manager", "color": "#0f766e",
			"description": "Runs a store: selling, stock, purchases and reports. No settings or staff.", "permissionIds": ids}, nil)
		if r.code != 201 {
			fail("role Store Manager: %d %s", r.code, r.raw)
		}
		roles["Store Manager"] = num(r.obj()["id"])
		s.made["roles"]++
	}
	pw := os.Getenv("SEED_STAFF_PASSWORD") // 12+ characters; never in the repo
	if pw == "" {
		fmt.Fprintln(os.Stdout, "staff: skipped (set SEED_STAFF_PASSWORD to add the manager and the cashier)")
		return
	}
	users := map[string]bool{}
	for _, it := range s.c.do("GET", "/api/users", nil, nil).list() {
		users[strings.ToLower(str(it.(map[string]any)["email"]))] = true
	}
	for _, u := range []struct{ name, email, role string }{
		{"Ritika Bhat", "manager@mintobill.com", "Store Manager"},
		{"Manoj Gowda", "cashier@mintobill.com", "Biller"},
	} {
		if users[u.email] || roles[u.role] == 0 {
			continue
		}
		r := s.c.do("POST", "/api/users", map[string]any{"name": u.name, "email": u.email, "role_id": roles[u.role],
			"password": pw, "status": "Active"}, nil)
		if r.code != 201 {
			fmt.Fprintf(os.Stdout, "  user %s skipped: %d %s\n", u.email, r.code, r.raw)
			continue
		}
		s.made["users"]++
	}
	fmt.Fprintln(os.Stdout, "staff: manager@mintobill.com (Store Manager), cashier@mintobill.com (Biller)")
}

// morePurchases: one order received in part and one still on order.
func (s *seeder) morePurchases() {
	have := map[string]bool{}
	for _, it := range s.c.all("/api/purchases") {
		have[str(it.(map[string]any)["reference"])] = true
	}
	sup := s.ids["suppliers"][s.d.suppliers[3].name]
	items := []string{"Lavender Soy Candle", "Ceramic Coffee Mug 350ml", "Bamboo Cutting Board", "Cotton Bath Towel"}
	line := func(n string, q float64) map[string]any {
		v := s.varByName(n)
		return map[string]any{"productId": v.pid, "variantId": v.vid, "storeId": s.store, "quantity": q, "unitPrice": round2(v.price * 0.78)}
	}
	if !have["SEED-MI-P05"] {
		lines := []map[string]any{}
		for _, n := range items {
			lines = append(lines, line(n, 12))
		}
		r := s.c.do("POST", "/api/purchases", map[string]any{"reference": "SEED-MI-P05", "date": day(-6), "status": "Ordered",
			"paid": 0, "supplierId": sup, "note": "Seed data: half delivered", "purchaseItems": lines},
			map[string]string{"Idempotency-Key": "seed-seed-ve-p05"})
		if r.code != 201 {
			fail("purchase SEED-MI-P05: %d %s", r.code, r.raw)
		}
		s.made["purchases"]++
		rec := []map[string]any{}
		for _, it := range r.obj()["items"].([]any) {
			rec = append(rec, map[string]any{"purchaseItemId": it.(map[string]any)["id"], "quantity": 6})
		}
		if x := s.c.do("POST", fmt.Sprintf("/api/purchases/%v/receipts", r.obj()["id"]), map[string]any{"lines": rec, "note": "First half"},
			map[string]string{"Idempotency-Key": fmt.Sprintf("seed-receipt-%v", r.obj()["id"])}); x.code != 201 {
			fmt.Fprintf(os.Stdout, "  part receipt skipped: %d %s\n", x.code, x.raw)
		}
	}
	if !have["SEED-MI-P06"] {
		r := s.c.do("POST", "/api/purchases", map[string]any{"reference": "SEED-MI-P06", "date": day(-1), "status": "Ordered",
			"paid": 0, "supplierId": s.ids["suppliers"][s.d.suppliers[2].name], "note": "Seed data: on order",
			"purchaseItems": []map[string]any{line("Leather Wallet", 10), line("Cotton Socks (3 pairs)", 20)}},
			map[string]string{"Idempotency-Key": "seed-seed-ve-p06"})
		if r.code != 201 {
			fail("purchase SEED-MI-P06: %d %s", r.code, r.raw)
		}
		s.made["purchases"]++
	}
	fmt.Fprintln(os.Stdout, "purchases: SEED-MI-P05 (part received), SEED-MI-P06 (on order)")
}

// branchStockNames are the only products the second store has in stock.
var branchStockNames = []string{"Premium Almonds 250g", "Rolled Oats 1kg", "70% Dark Chocolate 100g", "Assam Gold Tea 250g",
	"Arabica Filter Coffee 500g", "Herbal Hand Wash 250ml", "Ceramic Coffee Mug 350ml", "Lavender Soy Candle",
	"Canvas Tote Bag", "Copper Water Bottle 1L"}

// branchFeatured are the second store's featured products. All come from
// branchStockNames, so none shows "Out of Stock" in its online shop.
var branchFeatured = []string{"Copper Water Bottle 1L", "Lavender Soy Candle", "Arabica Filter Coffee 500g", "70% Dark Chocolate 100g",
	"Canvas Tote Bag", "Herbal Hand Wash 250ml", "Assam Gold Tea 250g", "Premium Almonds 250g"}

// branchStock stocks the second store, gives one item a store price
// there, and makes a few sales in it.
func (s *seeder) branchStock() {
	if s.branch == 0 {
		return
	}
	names := branchStockNames
	have := false
	for _, it := range s.c.all("/api/purchases") {
		if str(it.(map[string]any)["reference"]) == "SEED-MI-B01" {
			have = true
		}
	}
	stock := map[*variant]float64{}
	if !have {
		lines := []map[string]any{}
		for _, n := range names {
			v := s.varByName(n)
			lines = append(lines, map[string]any{"productId": v.pid, "variantId": v.vid, "storeId": s.branch, "quantity": 15, "unitPrice": round2(v.price * 0.78)})
			stock[v] = 15
		}
		r := s.c.do("POST", "/api/purchases", map[string]any{"reference": "SEED-MI-B01", "date": day(-25), "status": "Received",
			"paid": 0, "supplierId": s.ids["suppliers"][s.d.suppliers[0].name], "note": "Seed data: Indiranagar opening stock", "purchaseItems": lines},
			map[string]string{"Idempotency-Key": "seed-seed-ve-b01"})
		if r.code != 201 {
			fail("purchase SEED-MI-B01: %d %s", r.code, r.raw)
		}
		s.made["purchases"]++
		// Paid in part later (supplier payment).
		total := 0.0
		for _, l := range lines {
			total += num(l["quantity"]) * num(l["unitPrice"])
		}
		s.c.do("PUT", fmt.Sprintf("/api/purchases/%v", r.obj()["id"]), map[string]any{"paid": math.Round(total * 0.6), "note": "Seed data: 60% paid by NEFT"}, nil)
	}
	// The mug costs a little less in Indiranagar.
	mug := s.varByName("Ceramic Coffee Mug 350ml")
	branchPrice := 329.0
	if r := s.c.do("PUT", fmt.Sprintf("/api/products/%v/store-prices", mug.pid), map[string]any{"prices": []any{
		map[string]any{"variantId": mug.vid, "storeId": s.branch, "price": branchPrice}}}, nil); r.code != 200 {
		fmt.Fprintf(os.Stdout, "  store price skipped: %d %s\n", r.code, r.raw)
	}
	done := s.notes("/api/sales", "Demo branch sale")
	if len(done) > 0 || len(stock) == 0 {
		return
	}
	loc := ist()
	now := time.Now().In(loc)
	vs := []*variant{}
	for _, n := range names {
		vs = append(vs, s.varByName(n))
	}
	for n := 1; n <= 12; n++ {
		at := time.Date(now.Year(), now.Month(), now.Day(), 11+n%9, (n*7)%60, 0, 0, loc).AddDate(0, 0, -(24 - 2*n))
		if at.After(now) {
			at = now.Add(-time.Duration(13-n) * time.Hour)
		}
		lines := []map[string]any{}
		for k := 0; k < 1+n%3; k++ {
			v := vs[(n*3+k*5)%len(vs)]
			if stock[v] < 4 {
				continue
			}
			price := v.price
			if v == mug {
				price = branchPrice
			}
			stock[v]--
			lines = append(lines, map[string]any{"productId": v.pid, "variantId": v.vid, "quantity": 1, "unitPrice": price})
		}
		if len(lines) == 0 {
			continue
		}
		method := []string{"cash", "upi", "card"}[n%3]
		s.sale(fmt.Sprintf("Demo branch sale %02d", n), map[string]any{"storeId": s.branch, "orderItems": lines, "date": at.Format(time.RFC3339)},
			func(total float64) []any { return []any{payment(method, total, n)} })
	}
	fmt.Fprintln(os.Stdout, "branch: stock, a store price and 12 sales")
}

func ist() *time.Location {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	if loc == nil {
		loc = time.FixedZone("IST", 5*3600+1800)
	}
	return loc
}

func payment(method string, amount float64, n int) map[string]any {
	p := map[string]any{"method": method, "amount": amount}
	if method == "cash" {
		p["tendered"] = math.Ceil(amount/100) * 100
	} else if method != "credit" && method != "store_credit" {
		p["reference"] = fmt.Sprintf("DEMO%06d", 200000+n*41)
	}
	return p
}

// sale quotes a sale, then makes it with the payments pay builds from the
// total. It reports and skips a refused sale.
func (s *seeder) sale(note string, body map[string]any, pay func(total float64) []any) bool {
	q := s.c.do("POST", "/api/sales/quote", body, nil)
	if q.code != 200 {
		fmt.Fprintf(os.Stdout, "  %s skipped (quote): %d %s\n", note, q.code, q.raw)
		return false
	}
	body["payments"] = pay(num(q.obj()["total"]))
	body["note"] = note
	r := s.c.do("POST", "/api/sales", body, map[string]string{"Idempotency-Key": "seed-minto-mart-" + fileSlug(note)})
	if r.code != 201 {
		fmt.Fprintf(os.Stdout, "  %s skipped: %d %s\n", note, r.code, r.raw)
		return false
	}
	s.made["sales"]++
	return true
}

// creditAndStoreCredit: credit limits, sales on credit (one overdue), a
// dues collection, a split payment with a discount, a store credit top-up
// and a sale paid partly with it, and a pending order.
func (s *seeder) creditAndStoreCredit() {
	cust := func(n string) float64 { return s.ids["customers"][n] }
	for _, n := range []string{"Brightside Cafe LLP", "Rohan Desai", "Meera Iyer"} {
		lim := 25000
		if n == "Brightside Cafe LLP" {
			lim = 50000
		}
		if r := s.c.do("PUT", fmt.Sprintf("/api/customers/%v/credit-limit", cust(n)), map[string]any{"creditLimit": lim}, nil); r.code != 200 {
			fmt.Fprintf(os.Stdout, "  credit limit %s skipped: %d %s\n", n, r.code, r.raw)
		}
	}
	done := s.notes("/api/sales", "Demo ")
	line := func(n string, q float64) map[string]any {
		v := s.varByName(n)
		return map[string]any{"productId": v.pid, "variantId": v.vid, "quantity": q, "unitPrice": v.price}
	}
	loc := ist()
	ago := func(d, h int) string {
		now := time.Now().In(loc)
		return time.Date(now.Year(), now.Month(), now.Day(), h, 15, 0, 0, loc).AddDate(0, 0, -d).Format(time.RFC3339)
	}
	type plan struct {
		note string
		body map[string]any
		pay  func(float64) []any
	}
	plans := []plan{
		{"Demo credit sale 01", map[string]any{"customerId": cust("Brightside Cafe LLP"), "date": ago(45, 11),
			"orderItems": []map[string]any{line("Arabica Filter Coffee 500g", 4), line("Ceramic Coffee Mug 350ml", 6), line("Organic Jaggery Powder 500g", 3)}},
			func(float64) []any { return []any{map[string]any{"method": "credit"}} }},
		{"Demo credit sale 02", map[string]any{"customerId": cust("Rohan Desai"), "date": ago(12, 18),
			"orderItems": []map[string]any{line("Copper Water Bottle 1L", 1), line("Cotton Bath Towel", 2)}},
			func(t float64) []any { return []any{payment("cash", math.Round(t/2), 1)} }},
		{"Demo credit sale 03", map[string]any{"customerId": cust("Meera Iyer"), "date": ago(3, 17),
			"orderItems": []map[string]any{line("Lavender Soy Candle", 2), line("Bamboo Cutting Board", 1)}},
			func(float64) []any { return []any{map[string]any{"method": "credit"}} }},
		{"Demo split payment 01", map[string]any{"customerId": cust("Kavya Reddy"), "date": ago(2, 13), "discount": 100,
			"orderItems": []map[string]any{line("Women's Cotton Kurta", 1), line("Canvas Tote Bag", 1)}},
			func(t float64) []any { return []any{payment("cash", 1000, 2), payment("upi", round2(t-1000), 2)} }},
		{"Demo pending order 01", map[string]any{"customerId": cust("Vikram Hegde"), "date": ago(0, 10), "status": "Pending",
			"orderItems": []map[string]any{line("Premium Almonds 250g", 2), line("Rolled Oats 1kg", 1)}},
			func(float64) []any { return []any{map[string]any{"method": "credit"}} }},
	}
	// The kurta is a variable product: sell its first size.
	for _, v := range s.vars {
		if v.p.name == "Women's Cotton Kurta" && v.attrs["size"] == "M" {
			plans[3].body["orderItems"].([]map[string]any)[0]["variantId"] = v.vid
			break
		}
	}
	for _, p := range plans {
		if done[p.note] {
			continue
		}
		p.body["storeId"] = s.store
		s.sale(p.note, p.body, p.pay)
	}
	// A part payment of the cafe's dues.
	cafe := cust("Brightside Cafe LLP")
	if pays := s.c.do("GET", fmt.Sprintf("/api/customers/%v/payments", cafe), nil, nil).list(); len(pays) == 0 {
		r := s.c.do("POST", fmt.Sprintf("/api/customers/%v/payments", cafe), map[string]any{"amount": 1000, "method": "upi",
			"reference": "UPI-DEMO-7781", "note": "Part payment of the monthly bill", "storeId": s.store},
			map[string]string{"Idempotency-Key": "seed-minto-mart-dues-1"})
		if r.code != 201 {
			fmt.Fprintf(os.Stdout, "  dues collection skipped: %d %s\n", r.code, r.raw)
		} else {
			s.made["dues payments"]++
		}
	}
	// Store credit: a goodwill top-up, then a sale paid partly with it.
	sc := cust("Ananya Krishnan")
	bal := s.c.do("GET", fmt.Sprintf("/api/customers/%v/store-credit", sc), nil, nil).obj()
	if entries, _ := bal["entries"].([]any); len(entries) == 0 {
		r := s.c.do("POST", fmt.Sprintf("/api/customers/%v/store-credit/adjust", sc), map[string]any{"amount": 500,
			"reason": "Goodwill credit: late alteration"}, map[string]string{"Idempotency-Key": "seed-minto-mart-store-credit-1"})
		if r.code != 200 && r.code != 201 {
			fmt.Fprintf(os.Stdout, "  store credit skipped: %d %s\n", r.code, r.raw)
		}
	}
	if !done["Demo store-credit sale 01"] {
		s.sale("Demo store-credit sale 01", map[string]any{"storeId": s.store, "customerId": sc, "date": ago(1, 16),
			"orderItems": []map[string]any{line("Multivitamin Gummies (30)", 1)}},
			func(t float64) []any {
				return []any{map[string]any{"method": "store_credit", "amount": 300}, payment("upi", round2(t-300), 3)}
			})
	}
	fmt.Fprintln(os.Stdout, "credit: limits, 3 credit sales (1 overdue), a dues payment, store credit, a split payment, a pending order")
}

// heldCart parks one cart at the till.
func (s *seeder) heldCart() {
	if len(s.c.do("GET", fmt.Sprintf("/api/held-carts?storeId=%v", s.store), nil, nil).list()) > 0 {
		return
	}
	var shirt *variant
	for _, v := range s.vars {
		if v.p.name == "Men's Linen Shirt" && v.attrs["size"] == "L" {
			shirt = v
			break
		}
	}
	candle := s.varByName("Lavender Soy Candle")
	lines := []map[string]any{{"productId": candle.pid, "variantId": candle.vid, "quantity": 2, "unitPrice": candle.price, "name": candle.p.name}}
	if shirt != nil {
		lines = append(lines, map[string]any{"productId": shirt.pid, "variantId": shirt.vid, "quantity": 1, "unitPrice": shirt.price,
			"name": shirt.p.name, "label": shirt.attrs["size"] + " / " + shirt.attrs["colour"]})
	}
	r := s.c.do("POST", "/api/held-carts", map[string]any{"storeId": s.store, "customerId": s.ids["customers"]["Siddharth Rao"],
		"label": "Trying the shirt on", "lines": lines}, nil)
	if r.code != 201 {
		fmt.Fprintf(os.Stdout, "  held cart skipped: %d %s\n", r.code, r.raw)
		return
	}
	s.made["held carts"]++
}

// stockWork: a manual adjustment, one finished stock count with a
// difference and one count still open.
func (s *seeder) stockWork() {
	adj := false
	for _, it := range s.c.all("/api/stock-adjustments") {
		if strings.HasPrefix(str(it.(map[string]any)["note"]), "Demo") {
			adj = true
		}
	}
	if !adj {
		mug := s.varByName("Ceramic Coffee Mug 350ml")
		r := s.c.do("POST", "/api/stock-adjustments", map[string]any{"variantId": mug.vid, "productId": mug.pid, "storeId": s.store,
			"type": "Subtraction", "quantity": 1, "reason": "Broken on the shelf", "note": "Demo: dropped while restocking"},
			map[string]string{"Idempotency-Key": "seed-minto-mart-adjust-1"})
		if r.code != 201 && r.code != 200 {
			fmt.Fprintf(os.Stdout, "  stock adjustment skipped: %d %s\n", r.code, r.raw)
		} else {
			s.made["adjustments"]++
		}
	}
	counts := map[string]bool{}
	for _, it := range s.c.do("GET", "/api/stock-counts", nil, nil).list() {
		counts[str(it.(map[string]any)["note"])] = true
	}
	count := func(note, cat string, finish bool) {
		if counts[note] {
			return
		}
		r := s.c.do("POST", "/api/stock-counts", map[string]any{"storeId": s.store, "scope": map[string]any{"categoryId": s.ids["categories"][cat]}, "note": note}, nil)
		if r.code != 201 && r.code != 200 {
			fmt.Fprintf(os.Stdout, "  stock count skipped: %d %s\n", r.code, r.raw)
			return
		}
		id := r.obj()["id"]
		lines := []map[string]any{}
		for _, v := range s.vars {
			if v.p.cat != cat {
				continue
			}
			q := s.stock(v)
			if len(lines) == 0 && finish && q > 0 {
				q-- // one item short
			}
			lines = append(lines, map[string]any{"variantId": v.vid, "qty": q})
			if !finish && len(lines) == 4 {
				break
			}
		}
		if u := s.c.do("PUT", fmt.Sprintf("/api/stock-counts/%v", id), map[string]any{"lines": lines}, nil); u.code != 200 {
			fmt.Fprintf(os.Stdout, "  stock count lines skipped: %d %s\n", u.code, u.raw)
			return
		}
		if finish {
			if c := s.c.do("POST", fmt.Sprintf("/api/stock-counts/%v/complete", id), map[string]any{}, nil); c.code != 200 {
				fmt.Fprintf(os.Stdout, "  stock count complete skipped: %d %s\n", c.code, c.raw)
				return
			}
		}
		s.made["stock counts"]++
	}
	count("Demo count: Home & Kitchen", "Home & Kitchen", true)
	count("Demo count: Footwear (in progress)", "Footwear", false)
	fmt.Fprintln(os.Stdout, "stock: 1 adjustment, 1 finished count, 1 open count")
}

// batchWork: a few units on hold (quarantine), a recalled batch and a
// damaged write-off.
func (s *seeder) batchWork() {
	pre, _ := s.prefix()
	r := s.c.do("GET", "/api/batches?limit=500", nil, nil)
	items, _ := r.obj()["items"].([]any)
	var live []map[string]any
	quarantined, recalled := false, false
	for _, it := range items {
		b := it.(map[string]any)
		if !strings.HasPrefix(str(b["sku"]), pre+"-") {
			continue
		}
		if num(b["totalQuarantined"]) > 0 {
			quarantined = true
		}
		if str(b["status"]) == "recalled" {
			recalled = true
		}
		if b["expired"] != true && str(b["status"]) == "available" && num(b["totalQty"]) >= 6 && num(b["daysToExpiry"]) > 90 {
			live = append(live, b)
		}
	}
	sort.Slice(live, func(i, j int) bool { return num(live[i]["id"]) < num(live[j]["id"]) })
	// One batch per product, so each action shows on a different product.
	seen := map[string]bool{}
	uniq := live[:0]
	for _, b := range live {
		if !seen[str(b["productName"])] {
			seen[str(b["productName"])] = true
			uniq = append(uniq, b)
		}
	}
	live = uniq
	if len(live) < 3 {
		return
	}
	if !quarantined {
		b := live[0]
		if x := s.c.do("POST", fmt.Sprintf("/api/batches/%v/quarantine", b["id"]), map[string]any{"storeId": s.store, "quantity": 2,
			"reason": "Seal looks broken, checking with supplier"}, nil); x.code != 200 && x.code != 201 {
			fmt.Fprintf(os.Stdout, "  quarantine skipped: %d %s\n", x.code, x.raw)
		} else {
			fmt.Fprintf(os.Stdout, "  on hold: 2 of %s batch %s\n", str(b["productName"]), str(b["batchNo"]))
		}
	}
	if !recalled {
		b := live[1]
		if x := s.c.do("POST", fmt.Sprintf("/api/batches/%v/recall", b["id"]), map[string]any{"reason": "Maker's recall notice (demo)"}, nil); x.code != 200 && x.code != 201 {
			fmt.Fprintf(os.Stdout, "  recall skipped: %d %s\n", x.code, x.raw)
		} else {
			fmt.Fprintf(os.Stdout, "  recalled: %s batch %s\n", str(b["productName"]), str(b["batchNo"]))
		}
	}
	b := live[2]
	d := s.c.do("GET", fmt.Sprintf("/api/batches/%v", b["id"]), nil, nil).obj()
	mv, _ := d["movements"].([]any)
	for _, m := range mv {
		if strings.Contains(str(m.(map[string]any)["refType"]), "write") || strings.Contains(strings.ToLower(str(m.(map[string]any)["reason"])), "write") {
			return
		}
	}
	if x := s.c.do("POST", "/api/write-offs", map[string]any{"storeId": s.store, "reason": "damaged", "note": "Demo: bottle cracked in delivery",
		"lines": []any{map[string]any{"batchId": b["id"], "quantity": 1, "from": "stock"}}},
		map[string]string{"Idempotency-Key": "seed-minto-mart-writeoff-1"}); x.code == 409 && strings.Contains(x.raw, "Idempotency-Key") {
		return // made by an earlier run
	} else if x.code != 201 && x.code != 200 {
		fmt.Fprintf(os.Stdout, "  write-off skipped: %d %s\n", x.code, x.raw)
	} else {
		s.made["write-offs"]++
	}
}

// onlineShop turns on the public shop for both stores, publishes every
// product and features a few.
func (s *seeder) onlineShop() {
	type st struct {
		id                 float64
		desc, hours, phone string
		logo, banner       string
	}
	shops := []st{{s.store, "Veluno is a neighbourhood lifestyle store in Koramangala: organic pantry staples, wellness, linen and cotton clothing, shoes and slow-living home goods.",
		"Mon-Sun 10:00-21:30", "+91 98450 00100", "store-logo", "banner"}}
	if s.branch != 0 {
		shops = append(shops, st{s.branch, "Our Indiranagar corner: coffee, chocolate and gifts to take home.",
			"Mon-Sun 11:00-22:00", "+91 98450 00101", "store-logo", "branch-banner"})
	}
	for _, sh := range shops {
		cur := s.c.do("GET", fmt.Sprintf("/api/stores/%v/showcase", sh.id), nil, nil).obj()
		store, _ := cur["store"].(map[string]any)
		body := map[string]any{"description": sh.desc, "phone": sh.phone, "openingHours": sh.hours, "isPublicEnabled": true}
		if store != nil && str(store["logo"]) == "" {
			if u := s.upload(s.picture("shop", sh.logo), "store_logo"); u != "" {
				body["logo"] = u
			}
		}
		if store != nil && str(store["banner"]) == "" {
			if u := s.upload(s.picture("shop", sh.banner), "store_banner"); u != "" {
				body["banner"] = u
			}
		}
		if r := s.c.do("PUT", fmt.Sprintf("/api/stores/%v/showcase", sh.id), body, nil); r.code != 200 {
			fmt.Fprintf(os.Stdout, "  online shop skipped (plan?): %d %s\n", r.code, r.raw)
			return
		}
		s.c.do("POST", fmt.Sprintf("/api/stores/%v/showcase/batch-publish", sh.id), map[string]any{"publishAll": true}, nil)
		feature := func(pid float64) {
			s.c.do("POST", fmt.Sprintf("/api/stores/%v/showcase/toggle-product", sh.id),
				map[string]any{"productId": pid, "field": "isFeatured", "value": true}, nil)
		}
		switch sh.id {
		case s.store:
			seen := map[float64]bool{}
			for _, v := range s.vars {
				if v.p.featured && !seen[v.pid] {
					seen[v.pid] = true
					feature(v.pid)
				}
			}
		case s.branch:
			for _, n := range branchFeatured {
				feature(s.varByName(n).pid)
			}
		}
	}
	s.c.do("POST", fmt.Sprintf("/api/stores/%v/showcase/default", s.store), nil, nil)
	fmt.Fprintln(os.Stdout, "online shop: on for both stores, all products published, featured picks set")
}

// campaign saves an email campaign as a draft. It is never sent.
func (s *seeder) campaign() {
	for _, it := range s.c.do("GET", "/api/campaigns", nil, nil).list() {
		if strings.HasPrefix(str(it.(map[string]any)["name"]), "New Year at Veluno") {
			return
		}
	}
	ids := []float64{}
	for _, c := range s.d.customers {
		if c.email != "" {
			ids = append(ids, s.ids["customers"][c.name])
		}
	}
	html := `<h1>New Year at Veluno</h1><p>Start 2027 slow and easy: 15% off linen, candles and wellness from 26 December to 5 January.</p>` +
		`<p>Visit us in Koramangala or Indiranagar, or browse the online shop.</p><p>See you soon,<br>Team Veluno</p>`
	r := s.c.do("POST", "/api/campaigns", map[string]any{"name": "New Year at Veluno (draft)", "subject": "15% off to start 2027 at Veluno",
		"html": html, "audience": "selected", "customerIds": ids}, nil)
	if r.code != 201 && r.code != 200 {
		fmt.Fprintf(os.Stdout, "  campaign draft skipped: %d %s\n", r.code, r.raw)
		return
	}
	s.made["campaign drafts"]++
}

// printImageList prints every picture path the veluno seed looks for.
func printImageList() {
	d := velunoData()
	for _, f := range []string{"logo", "store-logo", "banner", "branch-banner"} {
		fmt.Fprintln(os.Stdout, "shop/"+f+".png")
	}
	for _, c := range d.categories {
		fmt.Fprintln(os.Stdout, "categories/"+fileSlug(c)+".png")
	}
	for _, b := range d.brands {
		fmt.Fprintln(os.Stdout, "brands/"+fileSlug(b)+".png")
	}
	for _, p := range d.products {
		fmt.Fprintln(os.Stdout, "products/"+fileSlug(p.name)+".png")
	}
}
