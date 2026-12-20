package sales

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"github.com/tejas1112001/POS_inventory/backend/internal/batches"
	"github.com/tejas1112001/POS_inventory/backend/internal/qty"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// NameRef is the {name} object the old API nested (customer, user, store,
// product).
type NameRef struct {
	Name string `json:"name"`
}

// VariantRef is the nested {sku, attributes} of an order line.
type VariantRef struct {
	SKU        *string         `json:"sku"`
	Attributes json.RawMessage `json:"attributes"`
}

// ItemJSON is one order line. quantity/qty and unit_price/unitPrice/price
// are the aliases the old receipt code reads.
type ItemJSON struct {
	ID           int64            `json:"id"`
	SaleID       int64            `json:"sale_id"`
	ProductID    *int64           `json:"product_id"`
	VariantID    *int64           `json:"variant_id"`
	Name         string           `json:"name"`
	ProductName  string           `json:"product_name"`
	SKU          *string          `json:"sku"`
	Quantity     qty.Q            `json:"quantity"`
	Qty          qty.Q            `json:"qty"`
	UnitPrice    decimal.Decimal  `json:"unit_price"`
	UnitPriceC   decimal.Decimal  `json:"unitPrice"`
	Price        decimal.Decimal  `json:"price"`
	CatalogPrice decimal.Decimal  `json:"catalog_price"`
	Discount     decimal.Decimal  `json:"discount"`
	TaxType      *string          `json:"tax_type"`
	TaxRate      decimal.Decimal  `json:"tax_rate"`
	TaxAmount    decimal.Decimal  `json:"tax_amount"`
	CGST         *decimal.Decimal `json:"cgst"`
	SGST         *decimal.Decimal `json:"sgst"`
	IGST         *decimal.Decimal `json:"igst"`
	Subtotal     decimal.Decimal  `json:"subtotal"`
	ReturnedQty  qty.Q            `json:"returnedQty"` // returned so far, over all returns of the sale
	CreatedAt    time.Time        `json:"createdAt"`
	Product      NameRef          `json:"product"`
	Variant      *VariantRef      `json:"variant"`
	// VariantLabel is the "M / Blue" snapshot taken at sale time (industry
	// P1 item 4); null for older lines and products without dimensions.
	VariantLabel *string `json:"variantLabel"`
	// HSN is the product's HSN code at sale time (industry P1 item 10;
	// null on older sales).
	HSN *string `json:"hsn_code"`
	// The unit the line was sold in (H3), when not the base unit: its name
	// and size at sale time, and the quantity in it. Quantity is in base
	// units either way. UnitID names the unit (a return in it sends it).
	UnitID     *int64  `json:"unitId"`
	UnitName   *string `json:"unitName"`
	UnitFactor *qty.Q  `json:"unitFactor"`
	UnitQty    *qty.Q  `json:"unitQty"`
	// Batches the line was sold from, with the details at sale time, and
	// its warnings (industry P3 item 3, A27). Empty for untracked lines.
	Batches  []ItemBatchJSON `json:"batches"`
	Warnings []string        `json:"warnings"`
	// MRP at sale time: one unit's (null when unknown or the batches
	// differ) and the line's; AboveMRP: the line was charged more.
	MRP       *decimal.Decimal `json:"mrp"`
	MRPPack   *decimal.Decimal `json:"mrpPack"` // base units MRP is printed for
	MRPAmount *decimal.Decimal `json:"mrpAmount"`
	AboveMRP  bool             `json:"aboveMrp"`
}

// ItemBatchJSON is one batch of a sale line (A27).
type ItemBatchJSON struct {
	BatchID  int64            `json:"batchId"`
	BatchNo  string           `json:"batchNo"`
	Expiry   *string          `json:"expiry"`
	MRP      *decimal.Decimal `json:"mrp"`
	MRPPack  *decimal.Decimal `json:"mrpPack"`
	Quantity qty.Q            `json:"quantity"`
	Chosen   bool             `json:"chosen"`
	Unknown  bool             `json:"unknown"`
}

// SaleJSON keeps the old field names (snake_case columns, camelCase
// timestamps, nested customer/user/items).
type SaleJSON struct {
	// GST is the sale's tax identity as made (M3); null before M3.
	GST           *GSTJSON         `json:"gst"`
	ID            int64            `json:"id"`
	Reference     string           `json:"reference"`
	Date          time.Time        `json:"date"`
	Status        string           `json:"status"`
	PaymentStatus string           `json:"payment_status"`
	PaymentMethod *string          `json:"payment_method"`
	PaymentNote   *string          `json:"payment_note"`
	Note          *string          `json:"note"`
	Subtotal      decimal.Decimal  `json:"subtotal"`
	Discount      decimal.Decimal  `json:"discount"`
	Tax           decimal.Decimal  `json:"tax"`
	Shipping      decimal.Decimal  `json:"shipping"`
	Total         decimal.Decimal  `json:"total"`
	Paid          decimal.Decimal  `json:"paid"`
	Due           decimal.Decimal  `json:"due"`
	Tendered      *decimal.Decimal `json:"tendered"`
	Change        *decimal.Decimal `json:"change"`
	Currency      string           `json:"currency"`
	CustomerID    int64            `json:"customer_id"`
	StoreID       int64            `json:"store_id"`
	UserID        int64            `json:"user_id"`
	UpdatedBy     *int64           `json:"updated_by"`
	ReceiptEmail  *string          `json:"receipt_email"`
	VoidedAt      *time.Time       `json:"voided_at"`
	VoidedBy      *int64           `json:"voided_by"`
	VoidReason    *string          `json:"void_reason"`
	Version       int              `json:"version"`
	CreatedAt     time.Time        `json:"createdAt"`
	UpdatedAt     time.Time        `json:"updatedAt"`
	Customer      *NameRef         `json:"customer"`
	User          *NameRef         `json:"user"`
	Store         *NameRef         `json:"Store"`
	Items         []ItemJSON       `json:"items"`
	ReceiptURL    string           `json:"receiptUrl"`
	// S10 item 5: how the sale was paid, when the rest is due (YYYY-MM-DD)
	// and whether it is overdue (payment_status is then "Overdue").
	Payments []PaymentJSON `json:"payments"`
	DueDate  *string       `json:"dueDate"`
	Overdue  bool          `json:"overdue"`
	// Industry P1 item 9: the return an exchange came from, and the named
	// customer's store credit now (receipts show "Store credit left").
	ExchangeReturnID *int64          `json:"exchangeReturnId"`
	StoreCreditLeft  decimal.Decimal `json:"storeCreditLeft"`
}

// sqlToday is today's date in the shop's time zone.
const sqlToday = `(now() AT TIME ZONE (SELECT timezone FROM settings WHERE id = 1))::date`

// sqlOverdue is true for a sale with something due past its due date.
const sqlOverdue = `(s.due > 0 AND s.due_date IS NOT NULL AND s.due_date < ` + sqlToday + `)`

const (
	qLoadSales = `SELECT s.id, s.reference, s.date, s.status, s.payment_status, s.payment_method, s.payment_note, s.note,
			s.subtotal, s.discount, s.tax, s.shipping, s.total, s.paid, s.due, s.tendered, s.change_due, s.currency,
			s.customer_id, s.store_id, s.user_id, s.updated_by, s.receipt_email::text, s.voided_at, s.voided_by, s.void_reason,
			s.version, s.created_at, s.updated_at, c.name, u.name, st.name,
			to_char(s.due_date, 'YYYY-MM-DD'), ` + sqlOverdue + `, s.exchange_return_id,
			(SELECT coalesce(sum(e.amount), 0) FROM customer_credit_entries e WHERE e.customer_id = s.customer_id),
			` + gstColsS + `
		FROM sales s
		LEFT JOIN customers c ON c.id = s.customer_id
		LEFT JOIN users u ON u.id = s.user_id
		LEFT JOIN stores st ON st.id = s.store_id
		WHERE s.id = ANY($1)`
	qLoadItems = `SELECT i.id, i.sale_id, i.product_id, i.variant_id, i.product_name, i.sku, i.quantity, i.unit_price,
			i.catalog_price, i.discount, i.tax_type, i.tax_rate, i.tax_amount, i.cgst, i.sgst, i.igst, i.subtotal,
			i.created_at, v.attributes, i.mrp, i.mrp_pack, i.mrp_amount,
			coalesce((SELECT sum(r.quantity) FROM return_items r WHERE r.order_item_id = i.id), 0), i.variant_label, i.hsn_code,
			i.unit_name, i.unit_factor, i.unit_qty, i.unit_id,
			coalesce((SELECT jsonb_agg(jsonb_build_object('batchId', ob.batch_id, 'batchNo', ob.batch_no, 'expiry', to_char(ob.expiry_date, 'YYYY-MM-DD'),
				'mrp', ob.mrp, 'mrpPack', ob.mrp_pack, 'quantity', ob.quantity, 'chosen', ob.chosen, 'unknown', ob.is_unknown) ORDER BY ob.expiry_date NULLS LAST, ob.batch_id)
				FROM order_item_batches ob WHERE ob.order_item_id = i.id), '[]'::jsonb)
		FROM order_items i LEFT JOIN product_variants v ON v.id = i.variant_id
		WHERE i.sale_id = ANY($1) ORDER BY i.sale_id, i.id`
)

// load returns sales in the order of ids, with their lines.
func load(ctx context.Context, tx tenancy.TenantTx, ids []int64) ([]SaleJSON, error) {
	if len(ids) == 0 {
		return []SaleJSON{}, nil
	}
	byID := make(map[int64]*SaleJSON, len(ids))
	rows, err := tx.Query(ctx, qLoadSales, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		s := &SaleJSON{Items: []ItemJSON{}}
		var cust, user, store *string
		var g gstScan
		if err := rows.Scan(append([]any{&s.ID, &s.Reference, &s.Date, &s.Status, &s.PaymentStatus, &s.PaymentMethod, &s.PaymentNote, &s.Note,
			&s.Subtotal, &s.Discount, &s.Tax, &s.Shipping, &s.Total, &s.Paid, &s.Due, &s.Tendered, &s.Change, &s.Currency,
			&s.CustomerID, &s.StoreID, &s.UserID, &s.UpdatedBy, &s.ReceiptEmail, &s.VoidedAt, &s.VoidedBy, &s.VoidReason,
			&s.Version, &s.CreatedAt, &s.UpdatedAt, &cust, &user, &store, &s.DueDate, &s.Overdue, &s.ExchangeReturnID,
			&s.StoreCreditLeft}, g.dest()...)...); err != nil {
			rows.Close()
			return nil, err
		}
		s.GST = g.json()
		s.Payments = []PaymentJSON{}
		if s.Overdue && s.Status != "Void" {
			s.PaymentStatus = "Overdue"
		}
		s.Customer, s.User, s.Store = ref(cust), ref(user), ref(store)
		s.ReceiptURL = "/api/sales/" + strconv.FormatInt(s.ID, 10) + "/receipt"
		byID[s.ID] = s
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx, qLoadItems, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it ItemJSON
		var attrs []byte
		if err := rows.Scan(&it.ID, &it.SaleID, &it.ProductID, &it.VariantID, &it.ProductName, &it.SKU, &it.Quantity, &it.UnitPrice,
			&it.CatalogPrice, &it.Discount, &it.TaxType, &it.TaxRate, &it.TaxAmount, &it.CGST, &it.SGST, &it.IGST, &it.Subtotal,
			&it.CreatedAt, &attrs, &it.MRP, &it.MRPPack, &it.MRPAmount, &it.ReturnedQty, &it.VariantLabel, &it.HSN,
			&it.UnitName, &it.UnitFactor, &it.UnitQty, &it.UnitID, &it.Batches); err != nil {
			rows.Close()
			return nil, err
		}
		it.Warnings = []string{}
		for _, b := range it.Batches {
			if b.Unknown {
				it.Warnings = append(it.Warnings, batches.UnbatchedWarning)
				break
			}
		}
		if it.AboveMRP = aboveMRP(it.Subtotal, it.MRPAmount); it.AboveMRP {
			it.Warnings = append(it.Warnings, mrpWarning(it.Subtotal, *it.MRPAmount))
		}
		it.Name, it.Product = it.ProductName, NameRef{Name: it.ProductName}
		it.Qty, it.UnitPriceC, it.Price = it.Quantity, it.UnitPrice, it.UnitPrice
		if it.VariantID != nil {
			if attrs == nil {
				attrs = []byte("{}")
			}
			it.Variant = &VariantRef{SKU: it.SKU, Attributes: attrs}
		}
		if s := byID[it.SaleID]; s != nil {
			s.Items = append(s.Items, it)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx, `SELECT id, sale_id, method, method_name, amount, tendered, change_due, reference, customer_payment_id, created_at,
			verification, sale_return_id
		FROM sale_payments WHERE sale_id = ANY($1) ORDER BY sale_id, id`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p PaymentJSON
		var saleID int64
		if err := rows.Scan(&p.ID, &saleID, &p.Method, &p.MethodName, &p.Amount, &p.Tendered, &p.Change, &p.Reference, &p.CustomerPaymentID, &p.CreatedAt,
			&p.Verification, &p.SaleReturnID); err != nil {
			rows.Close()
			return nil, err
		}
		if s := byID[saleID]; s != nil {
			s.Payments = append(s.Payments, p)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]SaleJSON, 0, len(ids))
	for _, id := range ids {
		if s := byID[id]; s != nil {
			out = append(out, *s)
		}
	}
	return out, nil
}

func loadOne(ctx context.Context, tx tenancy.TenantTx, id int64) (SaleJSON, bool, error) {
	l, err := load(ctx, tx, []int64{id})
	if err != nil || len(l) == 0 {
		return SaleJSON{}, false, err
	}
	return l[0], true, nil
}

func ref(name *string) *NameRef {
	if name == nil {
		return nil
	}
	return &NameRef{Name: *name}
}
