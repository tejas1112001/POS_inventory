// Package receipts renders sale receipts as PDF (EMAIL_AND_RECEIPTS §5),
// stores them per sale version and serves the download and resend
// endpoints. Everything a receipt shows is read in the tenant's own
// transaction; Load takes a TenantTx and a receipt ID and nothing else.
package receipts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/tejas1112001/POS_inventory/backend/internal/gst"
	"github.com/tejas1112001/POS_inventory/backend/internal/qty"
	"github.com/tejas1112001/POS_inventory/backend/internal/settings"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Errors.
var (
	ErrNotFound   = errors.New("receipts: not found")
	ErrSuperseded = errors.New("receipts: the sale has a newer version")
)

// Line is one item, already formatted.
type Line struct {
	Name, Attributes, SKU, HSN                     string
	Batch                                          string // industry P3 item 3: "Batch B1 · Exp 03/2027 · MRP 45.00"
	MRP                                            string // one unit's MRP, when the shop shows MRP and Batch does not already
	Qty                                            qty.Q  // base units
	UnitPrice, Discount, TaxRate, TaxAmount, Total string
	HasDiscount                                    bool
	// The unit the line was sold in (H3), when not the base unit: its name
	// at sale time and the quantity in it.
	UnitName string
	UnitQty  qty.Q
}

// QtyText is the quantity as the receipt prints it: "24", or "2 Box (24)"
// for a line sold in another unit (the price stays per base unit).
func (l Line) QtyText() string {
	if l.UnitName == "" {
		return l.Qty.String()
	}
	return l.UnitQty.String() + " " + l.UnitName + " (" + l.Qty.String() + ")"
}

// TaxRow is one line of the tax summary ("CGST 9%").
type TaxRow struct {
	Label, Taxable, Amount string
}

// PaymentLine is one payment on a receipt. Method is the label, with
// " (recorded)" for every method except cash (industry P1 item 2, Q4).
type PaymentLine struct {
	Method, Amount, Reference string
	Recorded                  bool
}

// Recorded tells whether a payment by method is labelled "(recorded)"
// (Q4): every method, the shop's own included, except cash; the on-account
// part and points are not money taken.
func Recorded(method string) bool {
	return method != "cash" && method != "credit" && method != "points"
}

// RecordedNote is the legend printed under recorded payments.
const RecordedNote = "Payments are recorded by the cashier and are not verified by a bank or payment provider."

// MethodLabels name the payments stored without a name: those from before
// migration 00049, exchange and store credit.
var MethodLabels = map[string]string{"cash": "Cash", "upi": "UPI", "card": "Card", "credit": "On account",
	"cheque": "Cheque", "deposit": "Bank deposit", "points": "Points", "exchange": "Exchange", "store_credit": "Store credit"}

// View is everything a receipt (PDF or email) shows, formatted for the
// tenant's currency, number format and time zone.
type View struct {
	ReceiptID, SaleID int64
	Version           int
	Title             string

	BusinessName, LegalName, Phone, Email, TaxID string
	Address                                      []string
	LogoKey                                      string // storage key, read outside the transaction

	StoreName, StoreAddress, StorePhone string

	// M3 (docs/M3_GST_DESIGN.md §5), from the sale's copy: the place of
	// supply ("Karnataka (29)"), the buyer of a B2B invoice (name, GSTIN,
	// address, state), and the label of the second GST half (SGST or UTGST).
	PlaceOfSupply string
	BillTo        []string
	SecondHalf    string

	Reference, Date, Cashier, Customer, CustomerEmail string

	Lines   []Line
	TaxRows []TaxRow

	Subtotal, Discount, Tax, Shipping, Total, Paid, Tendered, Change, Due string
	HasDiscount, HasShipping, HasTendered, HasDue                         bool
	// Saving is what the customer saved against MRP (lines with an MRP
	// only), shown when the shop shows MRP and it is positive.
	Saving                       string
	HasSaving                    bool
	PaymentMethod, PaymentStatus string
	// S10 item 5: each payment of the sale ("Cash", "₹500.00"), and when
	// the balance is due.
	Payments []PaymentLine
	DueDate  string
	// PaymentsNote is RecordedNote when a payment is labelled recorded.
	PaymentsNote string

	Header, Footer []string

	Void       bool
	VoidedAt   string
	VoidReason string

	// CreditNote: a return's credit note (LoadCreditNote): "Refunded"
	// in place of "Paid", no thank-you line.
	CreditNote bool

	// Raw values for templates that need them.
	TotalAmount decimal.Decimal
	Currency    string
	ReceiptURL  string
}

const (
	qReceipt = `SELECT sale_id, sale_version FROM receipts WHERE id = $1`
	qSale    = `SELECT s.reference, s.date, s.status, s.payment_status, s.payment_method, s.subtotal, s.discount, s.tax,
			s.shipping, s.total, s.paid, s.due, s.tendered, s.change_due, s.currency, s.version, s.receipt_email::text,
			s.voided_at, s.void_reason, st.name, st.address, st.phone, c.name, c.email::text, u.name,
			to_char(s.due_date, 'YYYY-MM-DD'), s.seller_gstin, s.seller_state, s.buyer_gstin, s.buyer_name, s.buyer_address,
			s.buyer_state, s.place_of_supply, s.tax_split, s.invoice_kind
		FROM sales s
		JOIN stores st ON st.id = s.store_id
		JOIN customers c ON c.id = s.customer_id
		JOIN users u ON u.id = s.user_id
		WHERE s.id = $1`
	qItems = `SELECT i.product_name, i.sku, i.quantity, i.unit_price, i.discount, i.tax_rate, i.tax_amount,
			i.cgst, i.sgst, i.igst, i.subtotal, v.attributes, i.variant_label, i.hsn_code,
			(SELECT string_agg(x.t || CASE WHEN x.n > 1 THEN ' × ' || x.quantity ELSE '' END, '; ' ORDER BY x.e NULLS LAST, x.b)
			 FROM (SELECT CASE WHEN ob.is_unknown THEN 'No batch' ELSE 'Batch ' || ob.batch_no END
					|| coalesce(' · Exp ' || to_char(ob.expiry_date, 'MM/YYYY'), '') || coalesce(' · MRP ' || to_char(ob.mrp, 'FM9999999990.00')
						|| CASE WHEN ob.mrp_pack IS NOT NULL AND ob.mrp_pack <> 1 THEN '/' || trim_scale(ob.mrp_pack) ELSE '' END, '') AS t,
					ob.quantity, ob.expiry_date AS e, ob.batch_id AS b, count(*) OVER () AS n
				FROM order_item_batches ob WHERE ob.order_item_id = i.id) x),
			i.mrp, i.mrp_amount, i.unit_name, i.unit_qty, i.mrp_pack
		FROM order_items i LEFT JOIN product_variants v ON v.id = i.variant_id
		WHERE i.sale_id = $1 ORDER BY i.id`
	qLogo = `SELECT storage_key FROM files WHERE id = $1`
)

type taxAcc struct {
	rate                          decimal.Decimal
	taxable, cgst, sgst, igst, tx decimal.Decimal
}

func lines(s *string) []string {
	if s == nil {
		return nil
	}
	var out []string
	for l := range strings.SplitSeq(*s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func attributes(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil || len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s: %v", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

// Load reads one receipt's data in the tenant's transaction.
func Load(ctx context.Context, tx tenancy.TenantTx, receiptID int64) (View, error) {
	v := View{ReceiptID: receiptID}
	if err := tx.QueryRow(ctx, qReceipt, receiptID).Scan(&v.SaleID, &v.Version); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return v, ErrNotFound
		}
		return v, err
	}
	b, err := settings.LoadBusiness(ctx, tx)
	if err != nil {
		return v, err
	}
	var (
		date                                   time.Time
		status, payStatus, currency            string
		method, receiptEmail, voidReason       *string
		storeAddr, storePhone, custEmail       *string
		sub, disc, tax, ship, total, paid, due decimal.Decimal
		tendered, change                       *decimal.Decimal
		version                                int
		voidedAt                               *time.Time
		dueDate                                *string
		g                                      saleGST
	)
	if err := tx.QueryRow(ctx, qSale, v.SaleID).Scan(&v.Reference, &date, &status, &payStatus, &method, &sub, &disc, &tax,
		&ship, &total, &paid, &due, &tendered, &change, &currency, &version, &receiptEmail, &voidedAt, &voidReason,
		&v.StoreName, &storeAddr, &storePhone, &v.Customer, &custEmail, &v.Cashier, &dueDate, &g.sellerGSTIN, &g.sellerState,
		&g.buyerGSTIN, &g.buyerName, &g.buyerAddress, &g.buyerState, &g.place, &g.split, &g.kind); err != nil {
		return v, err
	}
	if version != v.Version {
		return v, ErrSuperseded
	}
	f := NewFormatter(b.Locale, currency, b.Location())
	v.Currency, v.TotalAmount = currency, total
	v.BusinessName, v.LegalName, v.Phone, v.Email = b.Name, deref(b.LegalName), deref(b.Phone), deref(b.Email)
	v.Address, v.Header, v.Footer = lines(b.Address), lines(b.ReceiptHeader), lines(b.ReceiptFooter)
	v.Title = "Receipt"
	v.SecondHalf = "SGST"
	if g.sellerState != nil {
		// M3: the sale's own tax identity.
		g.apply(&v)
	} else if b.TaxRegistrationNo != nil {
		// Before M3, or a shop with no GST state: the shop's settings.
		v.TaxID = b.TaxLabel + " No: " + *b.TaxRegistrationNo
		if b.TaxLabel == "GST" {
			v.TaxID = "GSTIN: " + *b.TaxRegistrationNo
		}
		v.Title = "Tax Invoice"
	}
	v.StoreAddress, v.StorePhone = deref(storeAddr), deref(storePhone)
	v.Date = f.DateTime(date)
	v.CustomerEmail = deref(receiptEmail)
	if v.CustomerEmail == "" {
		v.CustomerEmail = deref(custEmail)
	}
	v.Subtotal, v.Discount, v.Tax, v.Shipping = f.Money(sub), f.Money(disc), f.Money(tax), f.Money(ship)
	v.Total, v.Paid, v.Due = f.Money(total), f.Money(paid), f.Money(due)
	v.HasDiscount, v.HasShipping, v.HasDue = disc.IsPositive(), ship.IsPositive(), due.IsPositive()
	if tendered != nil && tendered.IsPositive() {
		v.HasTendered, v.Tendered = true, f.Money(*tendered)
		if change != nil {
			v.Change = f.Money(*change)
		}
	}
	v.PaymentMethod, v.PaymentStatus = deref(method), payStatus
	if dueDate != nil && due.IsPositive() {
		// A calendar day: parsed at noon in the shop's zone, so the zone
		// conversion in Date cannot move it to another day.
		if d, err := time.ParseInLocation("2006-01-02", *dueDate, b.Location()); err == nil {
			v.DueDate = f.Date(d.Add(12 * time.Hour))
		}
	}
	prows, err := tx.Query(ctx, `SELECT method, coalesce(method_name, ''), amount, coalesce(reference, '') FROM sale_payments
		WHERE sale_id = $1 AND customer_payment_id IS NULL AND method <> 'credit' ORDER BY id`, v.SaleID)
	if err != nil {
		return v, err
	}
	for prows.Next() {
		var m, label, ref string
		var amt decimal.Decimal
		if err := prows.Scan(&m, &label, &amt, &ref); err != nil {
			prows.Close()
			return v, err
		}
		if label == "" {
			label = MethodLabels[m]
		}
		if label == "" {
			label = m
		}
		rec := Recorded(m)
		if rec {
			label += " (recorded)"
			v.PaymentsNote = RecordedNote
		}
		v.Payments = append(v.Payments, PaymentLine{Method: label, Amount: f.Money(amt), Reference: ref, Recorded: rec})
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return v, err
	}
	if status == "Void" {
		v.Void, v.VoidReason = true, deref(voidReason)
		if voidedAt != nil {
			v.VoidedAt = f.DateTime(*voidedAt)
		}
	}
	if b.LogoFileID != nil {
		err := tx.QueryRow(ctx, qLogo, *b.LogoFileID).Scan(&v.LogoKey)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return v, err
		}
	}

	rows, err := tx.Query(ctx, qItems, v.SaleID)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	accs := map[string]*taxAcc{}
	var order []string
	var mrpTotal, mrpPaid decimal.Decimal
	for rows.Next() {
		var (
			name                            string
			sku                             *string
			n                               qty.Q
			unit, ldisc, rate, ltax, ltotal decimal.Decimal
			cgst, sgst, igst                *decimal.Decimal
			attrs                           []byte
			label, hsn, batch               *string
			mrp, mrpAmount, mrpPack         *decimal.Decimal
			unitName                        *string
			unitQty                         *qty.Q
		)
		if err := rows.Scan(&name, &sku, &n, &unit, &ldisc, &rate, &ltax, &cgst, &sgst, &igst, &ltotal, &attrs, &label, &hsn, &batch,
			&mrp, &mrpAmount, &unitName, &unitQty, &mrpPack); err != nil {
			return v, err
		}
		// The sale-time label ("M / Blue", industry P1 item 4) wins over
		// the variant's current attributes; older lines have none.
		attrText := attributes(attrs)
		if label != nil && *label != "" {
			attrText = *label
		}
		ln := Line{Name: name, Attributes: attrText, SKU: deref(sku), HSN: deref(hsn), Batch: deref(batch), Qty: n,
			UnitPrice: f.Money(unit), Discount: f.Money(ldisc), HasDiscount: ldisc.IsPositive(),
			TaxRate: f.Percent(rate), TaxAmount: f.Money(ltax), Total: f.Money(ltotal)}
		if unitName != nil && unitQty != nil {
			ln.UnitName, ln.UnitQty = *unitName, *unitQty
		}
		if b.ShowMRPOnReceipt {
			// A batch line already names its batch's MRP.
			if mrp != nil && !strings.Contains(ln.Batch, "MRP") {
				ln.MRP = f.Money(*mrp)
				if mrpPack != nil && !mrpPack.Equal(decimal.NewFromInt(1)) {
					ln.MRP += "/" + mrpPack.String() // printed per pack: "₹35.00/10"
				}
			}
			if mrpAmount != nil {
				mrpTotal, mrpPaid = mrpTotal.Add(*mrpAmount), mrpPaid.Add(ltotal)
			}
		}
		v.Lines = append(v.Lines, ln)
		if !rate.IsPositive() {
			continue
		}
		k := rate.String()
		a := accs[k]
		if a == nil {
			a = &taxAcc{rate: rate}
			accs[k] = a
			order = append(order, k)
		}
		a.taxable = a.taxable.Add(ltotal.Sub(ltax))
		a.tx = a.tx.Add(ltax)
		if cgst != nil {
			a.cgst = a.cgst.Add(*cgst)
		}
		if sgst != nil {
			a.sgst = a.sgst.Add(*sgst)
		}
		if igst != nil {
			a.igst = a.igst.Add(*igst)
		}
	}
	if err := rows.Err(); err != nil {
		return v, err
	}
	if s := mrpTotal.Sub(mrpPaid); s.IsPositive() {
		v.Saving, v.HasSaving = f.Money(s), true
	}
	v.TaxRows = taxRows(accs, order, f, b.TaxLabel, v.SecondHalf)
	return v, nil
}

// taxRows is the tax summary from the per-rate totals: CGST and SGST (or
// UTGST) halves, IGST, or one row under the shop's tax label.
func taxRows(accs map[string]*taxAcc, order []string, f Formatter, taxLabel, secondHalf string) []TaxRow {
	var out []TaxRow
	half := decimal.NewFromInt(2)
	for _, k := range order {
		a := accs[k]
		switch {
		case a.cgst.IsPositive() || a.sgst.IsPositive():
			hr := f.Percent(a.rate.Div(half))
			out = append(out,
				TaxRow{Label: "CGST " + hr, Taxable: f.Money(a.taxable), Amount: f.Money(a.cgst)},
				TaxRow{Label: secondHalf + " " + hr, Taxable: f.Money(a.taxable), Amount: f.Money(a.sgst)})
		case a.igst.IsPositive():
			out = append(out, TaxRow{Label: "IGST " + f.Percent(a.rate), Taxable: f.Money(a.taxable), Amount: f.Money(a.igst)})
		default:
			out = append(out, TaxRow{Label: taxLabel + " " + f.Percent(a.rate), Taxable: f.Money(a.taxable), Amount: f.Money(a.tx)})
		}
	}
	return out
}

// saleGST is the sale's M3 copy (all nil before M3).
type saleGST struct {
	sellerGSTIN, sellerState, buyerGSTIN, buyerName, buyerAddress, buyerState, place, split, kind *string
}

// stateName is "Karnataka (29)".
func stateName(code string) string {
	if s, ok := gst.StateOf(code); ok {
		return s.Name + " (" + code + ")"
	}
	return code
}

// apply sets the receipt's seller, title, buyer and place of supply from
// the copy: a tax invoice only under a GSTIN; Bill to on a B2B invoice.
func (g saleGST) apply(v *View) {
	if g.sellerGSTIN != nil {
		v.TaxID, v.Title = "GSTIN: "+*g.sellerGSTIN, "Tax Invoice"
	}
	if g.place != nil {
		v.PlaceOfSupply = stateName(*g.place)
	}
	if deref(g.split) == "cgst_utgst" {
		v.SecondHalf = "UTGST"
	}
	if deref(g.kind) == "b2b" {
		v.BillTo = append(v.BillTo, deref(g.buyerName))
		if g.buyerGSTIN != nil {
			v.BillTo = append(v.BillTo, "GSTIN: "+*g.buyerGSTIN)
		}
		if g.buyerAddress != nil {
			v.BillTo = append(v.BillTo, *g.buyerAddress)
		}
		if g.buyerState != nil {
			v.BillTo = append(v.BillTo, "State: "+stateName(*g.buyerState))
		}
	}
}
