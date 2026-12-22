package reports

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/johnfercher/maroto/v2"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/consts/orientation"
	"github.com/johnfercher/maroto/v2/pkg/consts/pagesize"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
	"github.com/shopspring/decimal"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/pdffonts"
	"github.com/tejas1112001/POS_inventory/backend/internal/plans"
	"github.com/tejas1112001/POS_inventory/backend/internal/receipts"
	"github.com/tejas1112001/POS_inventory/backend/internal/settings"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
	"github.com/tejas1112001/POS_inventory/backend/internal/xlsx"
)

// GET /api/reports/profit/export?format=xlsx|pdf&view=category|product|variant
// with the report's filters. Excel is a workbook: the statement, then one
// sheet per breakdown and the expenses. PDF is the statement and the
// breakdown named by view (category when absent). Audited like the other
// exports.

// stmtLine is one line of the statement; amount nil is a heading or a
// note, pct a percentage line.
type stmtLine struct {
	label  string
	amount *decimal.Decimal
	pct    *decimal.Decimal
	bold   bool
	gap    bool // an empty line before it
}

func dec(d decimal.Decimal) *decimal.Decimal { return &d }

// statement is the report as lines, shared by Excel and PDF.
func statement(rep ProfitReport) []stmtLine {
	s, l := rep.Summary, rep.Losses
	out := []stmtLine{
		{label: "Sales (without GST)", amount: dec(s.GrossSales)},
		{label: "Less: returns", amount: dec(s.Returns.Neg())},
		{label: "Net sales", amount: dec(s.NetSales), bold: true},
		{label: "Less: purchase cost of the items sold", amount: dec(s.COGS.Neg())},
		{label: "Gross profit", amount: dec(s.GrossProfit), bold: true},
		{label: "Add: delivery charges", amount: dec(s.Shipping)},
		{label: "Less: stock losses", amount: dec(s.StockLosses.Neg())},
		{label: "Less: expenses", amount: dec(s.Expenses.Neg())},
		{label: "Net profit", amount: dec(s.NetProfit), bold: true},
	}
	if s.GrossMargin != nil {
		out = append(out, stmtLine{label: "Gross margin", pct: s.GrossMargin, gap: true}, stmtLine{label: "Net margin", pct: s.NetMargin})
	}
	out = append(out,
		stmtLine{label: "Stock losses (at cost)", bold: true, gap: true},
		stmtLine{label: "Write-offs (expired, damaged, recalled, other)", amount: dec(l.WriteOffs)},
		stmtLine{label: "Stock adjustments that took stock out", amount: dec(l.Adjustments)},
		stmtLine{label: "Stock count shortages", amount: dec(l.CountShortages)},
		stmtLine{label: "Not counted: stock added by adjustments", amount: dec(l.AdjustmentsAdded)},
		stmtLine{label: "Not counted: stock found by counts", amount: dec(l.CountSurplus)},
		stmtLine{label: "Not counted: written off as returned to the supplier", amount: dec(l.ReturnedToSupplier)},
	)
	if len(rep.Expenses) > 0 {
		out = append(out, stmtLine{label: "Expenses by category", bold: true, gap: true})
		for _, g := range rep.Expenses {
			out = append(out, stmtLine{label: fmt.Sprintf("%s (%d)", g.Category, g.Count), amount: dec(g.Amount)})
		}
	}
	out = append(out,
		stmtLine{label: "For reference (not in the profit)", bold: true, gap: true},
		stmtLine{label: "Purchases made in the period", amount: dec(s.Purchases)},
		stmtLine{label: "GST collected, less returns", amount: dec(s.TaxCollected)},
	)
	for i, w := range rep.Warnings {
		out = append(out, stmtLine{label: "Note: " + w, gap: i == 0})
	}
	out = append(out, stmtLine{label: "Costs are each product's cost price as it is now, or the batch cost for products that track batches. Amounts are without GST.", gap: len(rep.Warnings) == 0})
	return out
}

type profitView struct {
	key, title, sheet string
	rows              func(ProfitReport) []ProfitRow
	variant           bool // has Option and SKU columns
	items             bool // has a Products column
}

var profitViews = []profitView{
	{key: "category", title: "By category", sheet: "Categories", rows: func(r ProfitReport) []ProfitRow { return r.Categories }, items: true},
	{key: "product", title: "By product", sheet: "Products", rows: func(r ProfitReport) []ProfitRow { return r.Products }},
	{key: "variant", title: "By option (variant)", sheet: "Options", rows: func(r ProfitReport) []ProfitRow { return r.Variants }, variant: true},
}

func viewOf(r *http.Request) (profitView, error) {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("view")))
	if v == "" {
		return profitViews[0], nil
	}
	for _, pv := range profitViews {
		if pv.key == v {
			return pv, nil
		}
	}
	return profitView{}, apperr.Invalid("view", "view must be category, product or variant.")
}

// table is the view as an export table (header, rows and totals).
func (pv profitView) table(rep ProfitReport) table {
	nameW := 5
	if pv.variant {
		nameW = 4 // the PDF grid is 24 wide
	}
	cols := []column{{header: "Name", kind: kindText, width: nameW, xlsx: 34}}
	if pv.variant {
		cols = append(cols, column{header: "Option", kind: kindText, width: 3, xlsx: 20}, column{header: "SKU", kind: kindText, width: 2, xlsx: 16})
	}
	if !pv.items {
		cols = append(cols, column{header: "Category", kind: kindText, width: 2, xlsx: 18})
	} else {
		cols = append(cols, column{header: "Products", kind: kindInt, width: 1, xlsx: 10})
	}
	cols = append(cols,
		column{header: "Sold", kind: kindInt, width: 1, xlsx: 9, total: true},
		column{header: "Returned", kind: kindInt, width: 1, xlsx: 9, total: true},
		column{header: "Avg selling price", kind: kindMoney, width: 2, xlsx: 14},
		column{header: "Avg purchase price", kind: kindMoney, width: 2, xlsx: 14},
		column{header: "Revenue", kind: kindMoney, width: 2, xlsx: 14, total: true},
		column{header: "Cost", kind: kindMoney, width: 2, xlsx: 14, total: true},
		column{header: "Profit", kind: kindMoney, width: 2, xlsx: 14, total: true},
		column{header: "Margin %", kind: kindText, width: 1, xlsx: 10},
	)
	t := table{title: "Profit & loss: " + strings.ToLower(pv.title), columns: cols}
	for _, x := range pv.rows(rep) {
		row := []any{x.Name}
		if pv.variant {
			row = append(row, x.Variant, x.SKU)
		}
		if pv.items {
			row = append(row, x.Items)
		} else {
			row = append(row, x.Category)
		}
		m := ""
		if x.Margin != nil {
			m = x.Margin.StringFixed(1)
		}
		row = append(row, x.SoldQty, x.ReturnedQty, x.AvgPrice, x.AvgCost, x.Revenue, x.Cost, x.Profit, m)
		t.rows = append(t.rows, row)
	}
	return t
}

func (a *API) profitExport(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if err := profitAllowed(p); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	format, max, err := exportFormat(r, false)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	view, err := viewOf(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t := tenant(r)
	if err := a.d.Plans.RequireFeatureFor(r.Context(), t, plans.FeatureReportsExport, "report exports"); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var (
		file []byte
		f    profitFilter
	)
	err = a.ro(r.Context(), t, func(tx tenancy.TenantTx) error {
		ctx := r.Context()
		b, err := settings.LoadBusiness(ctx, tx)
		if err != nil {
			return err
		}
		if f, err = profitFilterOf(r, b); err != nil {
			return err
		}
		rep, err := BuildProfit(ctx, tx, f, b.Currency)
		if err != nil {
			return err
		}
		n := len(view.rows(rep))
		if format == "xlsx" {
			n = len(rep.Variants)
		}
		if n > max {
			return tooMany(n, max, format)
		}
		store := "All stores"
		if f.storeID != 0 {
			if err := tx.QueryRow(ctx, `SELECT name FROM stores WHERE id = $1`, f.storeID).Scan(&store); err != nil {
				return apperr.Invalid("storeId", "Choose one of the shop's stores.")
			}
		}
		fm := receipts.NewFormatter(b.Locale, b.Currency, location(b))
		head := profitHead{business: b.Name, subtitle: period(fm, f.from, f.to) + " · " + store + " · generated " + fm.DateTime(a.d.Now())}
		if format == "xlsx" {
			file, err = writeProfitXLSX(rep, head, b.Currency)
		} else {
			file, err = writeProfitPDF(rep, head, view, fm)
		}
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	filters := map[string]any{"startDate": r.URL.Query().Get("startDate"), "endDate": r.URL.Query().Get("endDate"),
		"store_id": f.storeID, "view": view.key}
	err = a.d.Sessions.InTenantTx(r.Context(), t, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.TenantTx) error {
		return audit.Write(r.Context(), tx, audit.Entry{ActorID: p.UserID, Action: "report.export", Entity: "report", EntityID: "profit-loss",
			After: map[string]any{"format": format, "filters": filters}, RequestID: httpx.RequestID(r.Context()), UserAgent: r.UserAgent()})
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ct := contentXLSX
	if format == "pdf" {
		ct = contentPDF
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="profit-loss-%s.%s"`, a.d.Now().UTC().Format("2006-01-02"), format))
	h.Set("Content-Length", strconv.Itoa(len(file)))
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file)
}

type profitHead struct{ business, subtitle string }

func writeProfitXLSX(rep ProfitReport, head profitHead, currency string) ([]byte, error) {
	var buf bytes.Buffer
	w, err := xlsx.NewBook(&buf, xlsxMoneyFormat(currency))
	if err != nil {
		return nil, err
	}
	if err := w.Sheet("Profit and loss", []xlsx.Col{{Width: 58}, {Width: 18}}); err != nil {
		return nil, err
	}
	rows := [][]xlsx.Cell{
		{xlsx.Text(SafeText(head.business), xlsx.Bold)},
		{xlsx.Text("Profit & loss", xlsx.Bold)},
		{xlsx.Text(SafeText(head.subtitle), xlsx.Plain)},
		{},
	}
	for _, l := range statement(rep) {
		if l.gap {
			rows = append(rows, []xlsx.Cell{})
		}
		st, ms := xlsx.Plain, xlsx.Money
		if l.bold {
			st, ms = xlsx.Bold, xlsx.BoldMoney
		}
		row := []xlsx.Cell{xlsx.Text(SafeText(l.label), st)}
		switch {
		case l.amount != nil:
			row = append(row, xlsx.Num(l.amount.InexactFloat64(), ms))
		case l.pct != nil:
			row = append(row, xlsx.Text(l.pct.StringFixed(1)+" %", st))
		}
		rows = append(rows, row)
	}
	for _, r := range rows {
		if err := w.Row(r...); err != nil {
			return nil, err
		}
	}
	cell := func(v any, bold bool) xlsx.Cell {
		st, ms := xlsx.Plain, xlsx.Money
		if bold {
			st, ms = xlsx.Bold, xlsx.BoldMoney
		}
		switch x := v.(type) {
		case string:
			return xlsx.Text(SafeText(x), st)
		case int:
			return xlsx.Num(float64(x), st)
		case interface{ Float() float64 }:
			return xlsx.Num(x.Float(), st)
		case decimal.Decimal:
			return xlsx.Num(x.InexactFloat64(), ms)
		}
		return xlsx.Cell{}
	}
	for _, pv := range profitViews {
		t := pv.table(rep)
		cols := make([]xlsx.Col, len(t.columns))
		header := make([]xlsx.Cell, len(t.columns))
		for i, c := range t.columns {
			cols[i] = xlsx.Col{Width: c.xlsx}
			header[i] = xlsx.Text(c.header, xlsx.Header)
		}
		if err := w.Sheet(pv.sheet, cols); err != nil {
			return nil, err
		}
		if err := w.Row(header...); err != nil {
			return nil, err
		}
		all := append(append([][]any{}, t.rows...), t.totals())
		for n, row := range all {
			cells := make([]xlsx.Cell, len(row))
			for i, v := range row {
				cells[i] = cell(v, n == len(all)-1)
			}
			if err := w.Row(cells...); err != nil {
				return nil, err
			}
		}
	}
	if err := w.Sheet("Expenses", []xlsx.Col{{Width: 30}, {Width: 10}, {Width: 16}}); err != nil {
		return nil, err
	}
	if err := w.Row(xlsx.Text("Category", xlsx.Header), xlsx.Text("Entries", xlsx.Header), xlsx.Text("Amount", xlsx.Header)); err != nil {
		return nil, err
	}
	for _, g := range rep.Expenses {
		if err := w.Row(xlsx.Text(SafeText(g.Category), xlsx.Plain), xlsx.Num(float64(g.Count), xlsx.Plain), xlsx.Num(g.Amount.InexactFloat64(), xlsx.Money)); err != nil {
			return nil, err
		}
	}
	if err := w.Row(xlsx.Text("Total", xlsx.Bold), xlsx.Cell{}, xlsx.Num(rep.Summary.Expenses.InexactFloat64(), xlsx.BoldMoney)); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeProfitPDF(rep ProfitReport, head profitHead, pv profitView, f receipts.Formatter) ([]byte, error) {
	fonts, err := pdffonts.Load()
	if err != nil {
		return nil, err
	}
	cfg := config.NewBuilder().
		WithPageSize(pagesize.A4).WithOrientation(orientation.Horizontal).WithMaxGridSize(pdfGrid).
		WithLeftMargin(10).WithRightMargin(10).WithTopMargin(10).
		WithCustomFonts(fonts).
		WithDefaultFont(&props.Font{Family: pdffonts.Family, Size: 7.5}).
		WithPageNumber(props.PageNumber{Pattern: "Page {current} of {total}", Place: props.RightBottom,
			Family: pdffonts.Family, Size: 7, Color: grey}).
		WithTitle("Profit & loss", true).
		WithCreator(head.business, true).
		Build()
	m := maroto.New(cfg)
	m.AddAutoRow(text.NewCol(pdfGrid, head.business, props.Text{Size: 13, Style: fontstyle.Bold}))
	m.AddAutoRow(text.NewCol(pdfGrid, "Profit & loss", props.Text{Size: 11, Style: fontstyle.Bold, Top: 1}))
	m.AddAutoRow(text.NewCol(pdfGrid, head.subtitle, props.Text{Size: 8, Color: grey, Top: 1, Bottom: 3}))

	for _, l := range statement(rep) {
		p := props.Text{Size: 8.5, Top: 0.8, Bottom: 0.8}
		if l.gap {
			p.Top = 3
		}
		if l.bold {
			p.Style = fontstyle.Bold
		}
		right := p
		right.Align = align.Right
		val := ""
		switch {
		case l.amount != nil:
			val = f.Money(*l.amount)
		case l.pct != nil:
			val = l.pct.StringFixed(1) + " %"
		}
		if l.amount == nil && l.pct == nil {
			m.AddAutoRow(text.NewCol(pdfGrid, l.label, p))
			continue
		}
		m.AddAutoRow(text.NewCol(12, l.label, p), text.NewCol(4, val, right), text.NewCol(8, "", p))
	}

	t := pv.table(rep)
	m.AddAutoRow(text.NewCol(pdfGrid, t.title, props.Text{Size: 10, Style: fontstyle.Bold, Top: 5, Bottom: 2}))
	cellText := func(v any) string {
		switch x := v.(type) {
		case string:
			return x
		case int:
			return strconv.Itoa(x)
		case fmt.Stringer:
			if d, ok := v.(decimal.Decimal); ok {
				return f.Money(d)
			}
			return x.String()
		}
		return ""
	}
	row := func(values []any, bold bool) []core.Col {
		cols := make([]core.Col, len(t.columns))
		for i, c := range t.columns {
			p := props.Text{Size: 7.5, Top: 0.8, Bottom: 0.8}
			if c.kind == kindInt || c.kind == kindMoney || c.header == "Margin %" {
				p.Align = align.Right
			}
			if bold {
				p.Style = fontstyle.Bold
			}
			var v any
			if i < len(values) {
				v = values[i]
			}
			cols[i] = text.NewCol(c.width, cellText(v), p)
		}
		return cols
	}
	headers := make([]any, len(t.columns))
	for i, c := range t.columns {
		headers[i] = c.header
	}
	m.AddAutoRow(row(headers, true)...).WithStyle(shade)
	for _, r := range t.rows {
		m.AddAutoRow(row(r, false)...)
	}
	m.AddAutoRow(row(t.totals(), true)...).WithStyle(shade)
	if len(t.rows) == 0 {
		m.AddAutoRow(text.NewCol(pdfGrid, "Nothing was sold in this period.", props.Text{Size: 8, Color: grey, Top: 2}))
	}
	doc, err := m.Generate()
	if err != nil {
		return nil, err
	}
	return doc.GetBytes(), nil
}
