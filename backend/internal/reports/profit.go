package reports

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/auth"
	"github.com/tejas1112001/POS_inventory/backend/internal/docdate"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/money"
	"github.com/tejas1112001/POS_inventory/backend/internal/qty"
	"github.com/tejas1112001/POS_inventory/backend/internal/settings"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Profit & loss (docs/PROFIT_LOSS_REPORT.md): GET /api/reports/profit
// works out, for a period and a store, from what the shop already records:
//
//   - Net sales: sold lines without GST (subtotal - tax: the cart discount
//     is already shared out to the lines), less returns made in the period,
//     also without GST.
//   - Cost of goods sold: each sold unit at the cost of the batch it came
//     from when the product tracks batches and the batch has a cost, else
//     at the product option's cost price as it is now (sale lines do not
//     keep a copy). Returned units take their cost back off.
//   - Gross profit = net sales - cost of goods sold.
//   - Stock losses at cost: write-offs (not those returned to the
//     supplier), stock adjustments that took stock out and stock count
//     shortages. Stock added by adjustments or found by counts is shown
//     but not counted: it may be stock that was bought without a purchase.
//   - Expenses from the expenses table.
//   - Net profit = gross profit + delivery charges - stock losses - expenses.
//
// Purchases in the period are shown for reference; profit uses the cost
// of what was sold, not what was bought. It covers the whole shop, so it
// needs sales:view_all, and it shows costs, so purchases:view.

// ProfitRow is one line of a breakdown (an option, a product or a
// category). Money is without GST.
type ProfitRow struct {
	Key         string           `json:"key"`
	ProductID   *int64           `json:"productId,omitempty"`
	VariantID   *int64           `json:"variantId,omitempty"`
	Name        string           `json:"name"`
	Variant     string           `json:"variant,omitempty"`
	SKU         string           `json:"sku,omitempty"`
	Category    string           `json:"category"`
	Items       int              `json:"items,omitempty"` // products in a category row
	SoldQty     qty.Q            `json:"soldQty"`
	ReturnedQty qty.Q            `json:"returnedQty"`
	NetQty      qty.Q            `json:"netQty"`
	AvgPrice    decimal.Decimal  `json:"avgPrice"` // sold amount / sold quantity
	AvgCost     decimal.Decimal  `json:"avgCost"`  // cost of the sold units / sold quantity
	CostPrice   *decimal.Decimal `json:"costPrice,omitempty"`
	Revenue     decimal.Decimal  `json:"revenue"` // net of returns
	Cost        decimal.Decimal  `json:"cost"`    // net of returns
	Profit      decimal.Decimal  `json:"profit"`
	Margin      *decimal.Decimal `json:"margin"` // percent of revenue; null without revenue
	NoCost      bool             `json:"noCost"` // sold with no cost price: profit is too high

	soldRevenue, soldCost decimal.Decimal
}

// ProfitSummary is the statement.
type ProfitSummary struct {
	GrossSales   decimal.Decimal  `json:"grossSales"`
	Returns      decimal.Decimal  `json:"returns"`
	NetSales     decimal.Decimal  `json:"netSales"`
	COGS         decimal.Decimal  `json:"cogs"`
	GrossProfit  decimal.Decimal  `json:"grossProfit"`
	GrossMargin  *decimal.Decimal `json:"grossMargin"`
	Shipping     decimal.Decimal  `json:"shipping"`
	StockLosses  decimal.Decimal  `json:"stockLosses"`
	Expenses     decimal.Decimal  `json:"expenses"`
	NetProfit    decimal.Decimal  `json:"netProfit"`
	NetMargin    *decimal.Decimal `json:"netMargin"`
	Purchases    decimal.Decimal  `json:"purchases"`
	TaxCollected decimal.Decimal  `json:"taxCollected"` // GST on sales less returns: not income
	Orders       int              `json:"orders"`
	ItemsSold    qty.Q            `json:"itemsSold"`
}

// ProfitLosses splits the stock losses.
type ProfitLosses struct {
	WriteOffs          decimal.Decimal `json:"writeOffs"`
	Adjustments        decimal.Decimal `json:"adjustments"`
	CountShortages     decimal.Decimal `json:"countShortages"`
	Total              decimal.Decimal `json:"total"`
	AdjustmentsAdded   decimal.Decimal `json:"adjustmentsAdded"`   // not counted
	CountSurplus       decimal.Decimal `json:"countSurplus"`       // not counted
	ReturnedToSupplier decimal.Decimal `json:"returnedToSupplier"` // not counted
}

// ExpenseGroup is the expenses of one category.
type ExpenseGroup struct {
	Category string          `json:"category"`
	Amount   decimal.Decimal `json:"amount"`
	Count    int             `json:"count"`
}

// ProfitReport is the answer of GET /api/reports/profit.
type ProfitReport struct {
	StartDate  *string        `json:"startDate"`
	EndDate    *string        `json:"endDate"`
	StoreID    int64          `json:"storeId"`
	Summary    ProfitSummary  `json:"summary"`
	Losses     ProfitLosses   `json:"losses"`
	Expenses   []ExpenseGroup `json:"expenses"`
	Categories []ProfitRow    `json:"categories"`
	Products   []ProfitRow    `json:"products"`
	Variants   []ProfitRow    `json:"variants"`
	NoCost     int            `json:"noCost"` // options sold with no cost price
	Warnings   []string       `json:"warnings"`
}

// profitFilter is the period and store of the report.
type profitFilter struct {
	from, to       *time.Time // sales, returns, stock: [from, to)
	fromDay, toDay *string    // expenses: calendar days, both included
	storeID        int64
}

func (f profitFilter) args() []any { return []any{f.from, f.to, f.storeID} }

func profitFilterOf(r *http.Request, b settings.Business) (profitFilter, error) {
	q := r.URL.Query()
	loc := location(b)
	from, err := docdate.Bound(q.Get("startDate"), loc, false)
	if err != nil {
		return profitFilter{}, err
	}
	to, err := docdate.Bound(q.Get("endDate"), loc, true)
	if err != nil {
		return profitFilter{}, err
	}
	fd, td, err := dayRange(r, loc)
	if err != nil {
		return profitFilter{}, err
	}
	return profitFilter{from: from, to: to, fromDay: fd, toDay: td, storeID: queryID(r, "storeId")}, nil
}

var (
	errProfitAll  = apperr.Forbidden(apperr.CodeForbidden, "Profit & loss covers the whole shop: it needs permission to see all sales.")
	errProfitCost = apperr.Forbidden(apperr.CodeForbidden, "Profit & loss shows cost prices: it needs permission to see purchases.")
)

func profitAllowed(p auth.Principal) error {
	if ownerScope(p) != 0 {
		return errProfitAll
	}
	if !p.Has("purchases:view") {
		return errProfitCost
	}
	return nil
}

// sqlBatchCost is a sold line's cost per unit from the batches it was sold
// from (NULL when it has none); a batch without a cost counts at the
// option's cost price.
const (
	sqlSaleScope = `s.status <> 'Void' AND ($1::timestamptz IS NULL OR s.date >= $1) AND ($2::timestamptz IS NULL OR s.date < $2)
		AND ($3 = 0 OR s.store_id = $3)`
	sqlReturnScope = `($1::timestamptz IS NULL OR r.date >= $1) AND ($2::timestamptz IS NULL OR r.date < $2) AND ($3 = 0 OR r.store_id = $3)`

	qProfitLines = `WITH sold AS (
		SELECT coalesce(i.variant_id, 0) AS vid, coalesce(i.product_id, 0) AS pid, max(i.product_name) AS name,
			max(i.variant_label) AS label, max(i.sku) AS sku,
			sum(i.quantity) AS qty, sum(i.subtotal - i.tax_amount) AS revenue,
			sum(i.quantity * coalesce(bc.unit_cost, v.cost, 0)) AS cost
		FROM order_items i
		JOIN sales s ON s.id = i.sale_id
		LEFT JOIN product_variants v ON v.id = i.variant_id
		LEFT JOIN LATERAL (SELECT sum(ob.quantity * coalesce(b.cost, v.cost, 0)) / nullif(sum(ob.quantity), 0) AS unit_cost
			FROM order_item_batches ob JOIN batches b ON b.id = ob.batch_id WHERE ob.order_item_id = i.id) bc ON true
		WHERE ` + sqlSaleScope + `
		GROUP BY 1, 2
	), returned AS (
		SELECT ri.variant_id AS vid, coalesce(ri.product_id, 0) AS pid, max(ri.product_name) AS name, max(ri.sku) AS sku,
			sum(ri.quantity) AS qty, sum(ri.subtotal - ri.tax_amount) AS revenue,
			sum(ri.quantity * coalesce(rb.unit_cost, sb.unit_cost, v.cost, 0)) AS cost
		FROM return_items ri
		JOIN sale_returns r ON r.id = ri.sale_return_id
		LEFT JOIN product_variants v ON v.id = ri.variant_id
		LEFT JOIN LATERAL (SELECT sum(x.quantity * coalesce(b.cost, v.cost, 0)) / nullif(sum(x.quantity), 0) AS unit_cost
			FROM return_item_batches x JOIN batches b ON b.id = x.batch_id WHERE x.return_item_id = ri.id) rb ON true
		LEFT JOIN LATERAL (SELECT sum(ob.quantity * coalesce(b.cost, v.cost, 0)) / nullif(sum(ob.quantity), 0) AS unit_cost
			FROM order_item_batches ob JOIN batches b ON b.id = ob.batch_id WHERE ob.order_item_id = ri.order_item_id) sb ON true
		WHERE ` + sqlReturnScope + `
		GROUP BY 1, 2
	)
	SELECT coalesce(s.vid, r.vid), coalesce(s.pid, r.pid), coalesce(p.name, s.name, r.name, ''),
		coalesce(s.label, ''), coalesce(v.sku::text, s.sku, r.sku, ''), coalesce(p.category_id, 0), coalesce(cat.name, 'Uncategorized'),
		v.cost, coalesce(s.qty, 0), coalesce(s.revenue, 0), coalesce(s.cost, 0),
		coalesce(r.qty, 0), coalesce(r.revenue, 0), coalesce(r.cost, 0)
	FROM sold s
	FULL JOIN returned r ON r.vid = s.vid AND r.pid = s.pid
	LEFT JOIN product_variants v ON v.id = coalesce(s.vid, r.vid)
	LEFT JOIN products p ON p.id = coalesce(s.pid, r.pid)
	LEFT JOIN categories cat ON cat.id = p.category_id`

	qProfitSales = `SELECT count(*), coalesce(sum(s.shipping), 0), coalesce(sum(s.tax), 0),
			coalesce((SELECT sum(i.quantity) FROM order_items i JOIN sales s ON s.id = i.sale_id WHERE ` + sqlSaleScope + `), 0),
			coalesce((SELECT sum(r.tax) FROM sale_returns r WHERE ` + sqlReturnScope + `), 0)
		FROM sales s WHERE ` + sqlSaleScope

	qProfitLosses = `SELECT
		coalesce((SELECT sum(l.quantity * coalesce(b.cost, v.cost, 0)) FROM write_off_lines l
			JOIN write_offs w ON w.id = l.write_off_id JOIN batches b ON b.id = l.batch_id JOIN product_variants v ON v.id = l.variant_id
			WHERE w.reason <> 'returned_to_supplier' AND ($1::timestamptz IS NULL OR w.created_at >= $1)
				AND ($2::timestamptz IS NULL OR w.created_at < $2) AND ($3 = 0 OR w.store_id = $3)), 0),
		coalesce((SELECT sum(l.quantity * coalesce(b.cost, v.cost, 0)) FROM write_off_lines l
			JOIN write_offs w ON w.id = l.write_off_id JOIN batches b ON b.id = l.batch_id JOIN product_variants v ON v.id = l.variant_id
			WHERE w.reason = 'returned_to_supplier' AND ($1::timestamptz IS NULL OR w.created_at >= $1)
				AND ($2::timestamptz IS NULL OR w.created_at < $2) AND ($3 = 0 OR w.store_id = $3)), 0),
		coalesce((SELECT sum(a.quantity * v.cost) FROM stock_adjustments a JOIN product_variants v ON v.id = a.variant_id
			WHERE a.type = 'Subtraction' AND ($1::timestamptz IS NULL OR a.created_at >= $1)
				AND ($2::timestamptz IS NULL OR a.created_at < $2) AND ($3 = 0 OR a.store_id = $3)), 0),
		coalesce((SELECT sum(a.quantity * v.cost) FROM stock_adjustments a JOIN product_variants v ON v.id = a.variant_id
			WHERE a.type = 'Addition' AND ($1::timestamptz IS NULL OR a.created_at >= $1)
				AND ($2::timestamptz IS NULL OR a.created_at < $2) AND ($3 = 0 OR a.store_id = $3)), 0),
		coalesce((SELECT sum(-l.delta * v.cost) FROM stock_count_lines l
			JOIN stock_counts c ON c.id = l.count_id JOIN product_variants v ON v.id = l.variant_id
			WHERE c.status = 'Completed' AND l.delta < 0 AND ($1::timestamptz IS NULL OR c.completed_at >= $1)
				AND ($2::timestamptz IS NULL OR c.completed_at < $2) AND ($3 = 0 OR c.store_id = $3)), 0),
		coalesce((SELECT sum(l.delta * v.cost) FROM stock_count_lines l
			JOIN stock_counts c ON c.id = l.count_id JOIN product_variants v ON v.id = l.variant_id
			WHERE c.status = 'Completed' AND l.delta > 0 AND ($1::timestamptz IS NULL OR c.completed_at >= $1)
				AND ($2::timestamptz IS NULL OR c.completed_at < $2) AND ($3 = 0 OR c.store_id = $3)), 0)`

	qProfitPurchases = `SELECT coalesce(sum(pi.subtotal), 0) FROM purchase_items pi JOIN purchases p ON p.id = pi.purchase_id
		WHERE p.status <> 'Cancelled' AND ($1::timestamptz IS NULL OR p.date >= $1) AND ($2::timestamptz IS NULL OR p.date < $2)
			AND ($3 = 0 OR pi.store_id = $3)`

	qProfitExpenses = `SELECT category, sum(amount), count(*) FROM expenses
		WHERE deleted_at IS NULL AND ($1::date IS NULL OR spent_on >= $1) AND ($2::date IS NULL OR spent_on <= $2)
			AND ($3 = 0 OR store_id = $3)
		GROUP BY category ORDER BY sum(amount) DESC, category`
)

var hundredPct = decimal.NewFromInt(100)

// margin is profit as a percent of revenue, one decimal; nil without
// revenue.
func margin(profit, revenue decimal.Decimal) *decimal.Decimal {
	if !revenue.IsPositive() {
		return nil
	}
	m := profit.Mul(hundredPct).Div(revenue).Round(1)
	return &m
}

// finish fills the figures worked out from the sums of a row.
func (x *ProfitRow) finish() {
	x.NetQty = x.SoldQty.Sub(x.ReturnedQty)
	x.Profit = x.Revenue.Sub(x.Cost)
	x.Margin = margin(x.Profit, x.Revenue)
	if x.SoldQty.IsPositive() {
		d := x.SoldQty.Decimal()
		x.AvgPrice = x.soldRevenue.Div(d).Round(2)
		x.AvgCost = x.soldCost.Div(d).Round(2)
	}
}

// add sums o into x (products and categories).
func (x *ProfitRow) add(o ProfitRow) {
	x.SoldQty = x.SoldQty.Add(o.SoldQty)
	x.ReturnedQty = x.ReturnedQty.Add(o.ReturnedQty)
	x.Revenue = x.Revenue.Add(o.Revenue)
	x.Cost = x.Cost.Add(o.Cost)
	x.soldRevenue = x.soldRevenue.Add(o.soldRevenue)
	x.soldCost = x.soldCost.Add(o.soldCost)
	x.NoCost = x.NoCost || o.NoCost
}

func sortRows(rows []ProfitRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if !rows[i].Revenue.Equal(rows[j].Revenue) {
			return rows[i].Revenue.GreaterThan(rows[j].Revenue)
		}
		return rows[i].Name < rows[j].Name
	})
}

// BuildProfit works the report out in tx (read-only).
func BuildProfit(ctx context.Context, tx tenancy.TenantTx, f profitFilter, currency string) (ProfitReport, error) {
	exp := money.Exponent(currency)
	rep := ProfitReport{StartDate: f.fromDay, EndDate: f.toDay, StoreID: f.storeID, Expenses: []ExpenseGroup{},
		Categories: []ProfitRow{}, Products: []ProfitRow{}, Variants: []ProfitRow{}, Warnings: []string{}}

	rows, err := tx.Query(ctx, qProfitLines, f.args()...)
	if err != nil {
		return rep, err
	}
	type catKey struct {
		id   int64
		name string
	}
	products := map[int64]*ProfitRow{}
	var productOrder []int64
	cats := map[catKey]*ProfitRow{}
	var catOrder []catKey
	catProducts := map[catKey]map[int64]bool{}
	for rows.Next() {
		var (
			x                        ProfitRow
			vid, pid, catID          int64
			cost                     *decimal.Decimal
			sRev, sCost, rRev, rCost decimal.Decimal
			soldQty, returnedQty     qty.Q
		)
		if err := rows.Scan(&vid, &pid, &x.Name, &x.Variant, &x.SKU, &catID, &x.Category, &cost,
			&soldQty, &sRev, &sCost, &returnedQty, &rRev, &rCost); err != nil {
			rows.Close()
			return rep, err
		}
		x.SoldQty, x.ReturnedQty = soldQty, returnedQty
		x.soldRevenue, x.soldCost = sRev.Round(exp), sCost.Round(exp)
		x.Revenue = x.soldRevenue.Sub(rRev.Round(exp))
		x.Cost = x.soldCost.Sub(rCost.Round(exp))
		x.CostPrice = cost
		x.NoCost = x.SoldQty.IsPositive() && !x.soldCost.IsPositive()
		x.Key = "v" + itoa(vid) + "-" + itoa(pid)
		if vid != 0 {
			id := vid
			x.VariantID = &id
		}
		if pid != 0 {
			id := pid
			x.ProductID = &id
		}
		x.finish()
		rep.Variants = append(rep.Variants, x)

		p := products[pid]
		if p == nil {
			p = &ProfitRow{Key: "p" + itoa(pid), ProductID: x.ProductID, Name: x.Name, Category: x.Category}
			products[pid] = p
			productOrder = append(productOrder, pid)
		}
		p.add(x)
		if p.CostPrice == nil && cost != nil {
			c := *cost
			p.CostPrice = &c
		}
		ck := catKey{catID, x.Category}
		c := cats[ck]
		if c == nil {
			c = &ProfitRow{Key: "c" + itoa(catID), Name: x.Category, Category: x.Category}
			cats[ck] = c
			catOrder = append(catOrder, ck)
			catProducts[ck] = map[int64]bool{}
		}
		c.add(x)
		catProducts[ck][pid] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, err
	}
	for _, pid := range productOrder {
		p := products[pid]
		p.finish()
		rep.Products = append(rep.Products, *p)
	}
	for _, ck := range catOrder {
		c := cats[ck]
		c.Items = len(catProducts[ck])
		c.finish()
		rep.Categories = append(rep.Categories, *c)
	}
	sortRows(rep.Variants)
	sortRows(rep.Products)
	sortRows(rep.Categories)

	s := &rep.Summary
	for _, v := range rep.Variants {
		s.GrossSales = s.GrossSales.Add(v.soldRevenue)
		s.Returns = s.Returns.Add(v.soldRevenue.Sub(v.Revenue))
		s.COGS = s.COGS.Add(v.Cost)
		if v.NoCost && v.NetQty.IsPositive() {
			rep.NoCost++
		}
	}
	s.NetSales = s.GrossSales.Sub(s.Returns)
	s.GrossProfit = s.NetSales.Sub(s.COGS)
	s.GrossMargin = margin(s.GrossProfit, s.NetSales)

	var saleTax, returnTax decimal.Decimal
	if err := tx.QueryRow(ctx, qProfitSales, f.args()...).Scan(&s.Orders, &s.Shipping, &saleTax, &s.ItemsSold, &returnTax); err != nil {
		return rep, err
	}
	s.Shipping = s.Shipping.Round(exp)
	s.TaxCollected = saleTax.Sub(returnTax).Round(exp)

	l := &rep.Losses
	if err := tx.QueryRow(ctx, qProfitLosses, f.args()...).Scan(&l.WriteOffs, &l.ReturnedToSupplier, &l.Adjustments,
		&l.AdjustmentsAdded, &l.CountShortages, &l.CountSurplus); err != nil {
		return rep, err
	}
	for _, d := range []*decimal.Decimal{&l.WriteOffs, &l.ReturnedToSupplier, &l.Adjustments, &l.AdjustmentsAdded, &l.CountShortages, &l.CountSurplus} {
		*d = d.Round(exp)
	}
	l.Total = l.WriteOffs.Add(l.Adjustments).Add(l.CountShortages)
	s.StockLosses = l.Total

	if err := tx.QueryRow(ctx, qProfitPurchases, f.args()...).Scan(&s.Purchases); err != nil {
		return rep, err
	}
	s.Purchases = s.Purchases.Round(exp)

	erows, err := tx.Query(ctx, qProfitExpenses, f.fromDay, f.toDay, f.storeID)
	if err != nil {
		return rep, err
	}
	for erows.Next() {
		var g ExpenseGroup
		if err := erows.Scan(&g.Category, &g.Amount, &g.Count); err != nil {
			erows.Close()
			return rep, err
		}
		g.Amount = g.Amount.Round(exp)
		s.Expenses = s.Expenses.Add(g.Amount)
		rep.Expenses = append(rep.Expenses, g)
	}
	erows.Close()
	if err := erows.Err(); err != nil {
		return rep, err
	}

	s.NetProfit = s.GrossProfit.Add(s.Shipping).Sub(s.StockLosses).Sub(s.Expenses)
	s.NetMargin = margin(s.NetProfit, s.NetSales)

	if rep.NoCost > 0 {
		word := "options were"
		if rep.NoCost == 1 {
			word = "option was"
		}
		rep.Warnings = append(rep.Warnings, itoa(int64(rep.NoCost))+" product "+word+
			" sold without a cost price, so their cost counts as zero and the profit shown is too high. Add the cost price on the product.")
	}
	return rep, nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// profitReport is GET /api/reports/profit?startDate=&endDate=&storeId=.
func (a *API) profitReport(w http.ResponseWriter, r *http.Request) {
	if err := profitAllowed(principal(r)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var out ProfitReport
	err := a.ro(r.Context(), tenant(r), func(tx tenancy.TenantTx) error {
		b, err := settings.LoadBusiness(r.Context(), tx)
		if err != nil {
			return err
		}
		f, err := profitFilterOf(r, b)
		if err != nil {
			return err
		}
		out, err = BuildProfit(r.Context(), tx, f, b.Currency)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
