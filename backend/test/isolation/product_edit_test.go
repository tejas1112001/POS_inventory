//go:build integration

package isolation

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func variantIDs(t *testing.T, p resp) []float64 {
	t.Helper()
	var ids []float64
	for _, v := range p.Body["ProductVariants"].([]any) {
		ids = append(ids, v.(map[string]any)["id"].(float64))
	}
	return ids
}

func alertOf(t *testing.T, l string, store, vid float64) int {
	t.Helper()
	var a int
	require.NoError(t, admin(t).QueryRow(context.Background(),
		`SELECT quantity_alert FROM `+schema(l)+`.inventories WHERE store_id = $1 AND variant_id = $2`, int64(store), int64(vid)).Scan(&a))
	return a
}

// TestQuickAddVariableProduct is what Quick add sends for a variable
// product: every variant with its opening stock in one request, all or
// nothing.
func TestQuickAddVariableProduct(t *testing.T) {
	ctx := context.Background()
	tok, _ := ownerLogin(t, "a")
	store := storeIDs(t, "a", tok)[0]
	variant := func(sku, size, colour string, qty int) map[string]any {
		return map[string]any{"sku": sku, "itemBarcode": "", "price": 499, "cost": 250, "mrp": 599, "weight": 0,
			"attributes":  map[string]any{"Size": size, "Colour": colour},
			"inventories": []map[string]any{{"storeId": store, "qty": qty, "quantityAlert": 0}}}
	}
	p := createProduct(t, "a", tok, map[string]any{"name": "Quick Kurta", "productType": "variable", "manufacturer": "  Acme Mills ",
		"variants": []map[string]any{variant("QK-S-RED", "S", "Red", 5), variant("QK-M-RED", "M", "Red", 0), variant("QK-L-RED", "L", "Red", 2)}})
	require.Equal(t, 201, p.Code, p.Raw)
	require.Equal(t, "Acme Mills", p.Body["manufacturer"])
	require.EqualValues(t, 7, p.Body["qty"])
	ids := variantIDs(t, p)
	require.Len(t, ids, 3)
	v := p.Body["ProductVariants"].([]any)[0].(map[string]any)
	require.EqualValues(t, 250, v["cost"], "the purchase price is saved")
	require.Equal(t, map[string]any{"Size": "S", "Colour": "Red"}, v["attributes"])

	var rows, opening int
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT count(*) FROM `+schema("a")+`.inventories WHERE variant_id = ANY($1)`, toInt64s(ids)).Scan(&rows))
	require.Equal(t, 3, rows, "a stock row for every variant, 0 included")
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT count(*) FROM `+schema("a")+`.stock_movements WHERE reason = 'opening' AND variant_id = ANY($1)`, toInt64s(ids)).Scan(&opening))
	require.Equal(t, 2, opening, "opening stock is in the ledger (nothing moves for 0)")

	// One clashing SKU: nothing of the product is saved.
	dup := createProduct(t, "a", tok, map[string]any{"name": "Clash", "productType": "variable",
		"variants": []map[string]any{variant("QK-NEW-1", "S", "Blue", 1), variant("qk-s-red", "M", "Blue", 1)}})
	require.Equal(t, 409, dup.Code, dup.Raw)
	var left int
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT count(*) FROM `+schema("a")+`.product_variants WHERE sku = 'QK-NEW-1'`).Scan(&left))
	require.Zero(t, left)
	require.Empty(t, reconcile(t, "a"))
}

// TestProductEditKeepsStockAndHistory is what the Edit form sends: existing
// variants without stock (only the alert), so a sale made while the form
// was open is never undone; variants added with opening stock, others
// removed; past sale lines keep what was sold.
func TestProductEditKeepsStockAndHistory(t *testing.T) {
	ctx := context.Background()
	tok, _ := ownerLogin(t, "a")
	host := tenants["a"].Host
	store := storeIDs(t, "a", tok)[0]
	p := createProduct(t, "a", tok, map[string]any{"name": "Kurta", "productType": "variable", "manufacturer": "Acme Mills",
		"variants": []map[string]any{
			{"sku": "KUR-S-RED", "price": 499, "cost": 250, "attributes": map[string]any{"Size": "S", "Colour": "Red"}, "inventories": []map[string]any{{"storeId": store, "qty": 5, "quantityAlert": 2}}},
			{"sku": "KUR-M-RED", "price": 499, "cost": 250, "attributes": map[string]any{"Size": "M", "Colour": "Red"}, "inventories": []map[string]any{{"storeId": store, "qty": 0}}},
			{"sku": "KUR-L-RED", "price": 499, "cost": 250, "attributes": map[string]any{"Size": "L", "Colour": "Red"}, "inventories": []map[string]any{{"storeId": store, "qty": 2}}},
		}})
	require.Equal(t, 201, p.Code, p.Raw)
	pid := p.Body["id"].(float64)
	ids := variantIDs(t, p)
	v1, v2, v3 := ids[0], ids[1], ids[2]
	path := fmt.Sprintf("/api/products/%v", pid)

	// The form is open; meanwhile 2 of v1 are sold.
	sale := sell(t, "a", tok, posSale(store, map[string]any{"productId": pid, "variantId": v1, "quantity": 2, "unitPrice": 499, "total": 998}), nil)
	require.Equal(t, 201, sale.Code, sale.Raw)
	require.Equal(t, 3, stockOf(t, "a", store, v1))

	put := func(body map[string]any) resp {
		return do(t, rq{method: "PUT", host: host, path: path, token: tok, body: body})
	}
	// Removing a variant that still has stock is refused.
	r := put(map[string]any{"name": "Kurta", "productType": "variable", "variants": []map[string]any{
		{"id": v1, "sku": "KUR-S-RED", "price": 499, "cost": 250, "attributes": map[string]any{"Size": "S", "Colour": "Red"}}}})
	require.Equal(t, 409, r.Code, r.Raw)

	// Save: v1 renamed and repriced with a new alert, v2 (no stock)
	// removed, v3 recoloured, a new variant with opening stock. The
	// manufacturer is left out.
	r = put(map[string]any{"name": "Kurta Cotton", "productType": "variable", "variants": []map[string]any{
		{"id": v1, "sku": "KUR-S-RED-2", "price": 549, "cost": 260, "mrp": 599, "attributes": map[string]any{"Size": "S", "Colour": "Red"},
			"inventories": []map[string]any{{"storeId": store, "quantityAlert": 1}}},
		{"id": v3, "sku": "KUR-L-MAROON", "price": 499, "cost": 250, "attributes": map[string]any{"Size": "L", "Colour": "Maroon"}},
		{"sku": "KUR-XL-RED", "price": 529, "cost": 270, "attributes": map[string]any{"Size": "XL", "Colour": "Red"},
			"inventories": []map[string]any{{"storeId": store, "qty": 4, "quantityAlert": 1}}},
	}})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Len(t, r.Body["ProductVariants"], 3)
	require.Equal(t, "Acme Mills", r.Body["manufacturer"], "left out: kept")
	require.Equal(t, 3, stockOf(t, "a", store, v1), "the sale made meanwhile is not undone")
	require.Equal(t, 1, alertOf(t, "a", store, v1), "the alert changed")
	require.Equal(t, 2, stockOf(t, "a", store, v3))
	require.Zero(t, stockOf(t, "a", store, v2))
	var edits, added int
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT count(*) FROM `+schema("a")+`.stock_movements WHERE reason = 'product_edit' AND variant_id = ANY($1)`,
		[]int64{int64(v1), int64(v3)}).Scan(&edits))
	require.Zero(t, edits, "existing stock is not touched by the edit")
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT count(*) FROM `+schema("a")+`.stock_movements m JOIN `+schema("a")+`.product_variants v ON v.id = m.variant_id
		WHERE v.sku = 'KUR-XL-RED' AND m.delta = 4`).Scan(&added))
	require.Equal(t, 1, added, "the new variant's opening stock is in the ledger")
	var deleted bool
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM `+schema("a")+`.product_variants WHERE id = $1`, int64(v2)).Scan(&deleted))
	require.True(t, deleted, "removed variants are hidden, not deleted")
	v := r.Body["ProductVariants"].([]any)[0].(map[string]any)
	require.EqualValues(t, 260, v["cost"])

	// The sale line keeps the name, SKU and price it was sold with.
	var name, sku string
	var price float64
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT product_name, sku, unit_price::float8 FROM `+schema("a")+`.order_items WHERE variant_id = $1`,
		int64(v1)).Scan(&name, &sku, &price))
	require.Equal(t, "Kurta", name)
	require.Equal(t, "KUR-S-RED", sku)
	require.EqualValues(t, 499, price)

	// An old client that sends qty still sets the stock (ledger: product edit).
	r = put(map[string]any{"name": "Kurta Cotton", "productType": "variable", "manufacturer": "", "variants": []map[string]any{
		{"id": v1, "sku": "KUR-S-RED-2", "price": 549, "attributes": map[string]any{"Size": "S", "Colour": "Red"},
			"inventories": []map[string]any{{"storeId": store, "qty": 6, "quantityAlert": 1}}},
		{"id": v3, "sku": "KUR-L-MAROON", "price": 499, "attributes": map[string]any{"Size": "L", "Colour": "Maroon"}},
		{"id": variantIDs(t, r)[2], "sku": "KUR-XL-RED", "price": 529, "attributes": map[string]any{"Size": "XL", "Colour": "Red"}},
	}})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, 6, stockOf(t, "a", store, v1))
	require.Nil(t, r.Body["manufacturer"], `"" clears it`)
	require.Empty(t, reconcile(t, "a"))
}

func toInt64s(f []float64) []int64 {
	out := make([]int64, len(f))
	for i, x := range f {
		out[i] = int64(x)
	}
	return out
}
