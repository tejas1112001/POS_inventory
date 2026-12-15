package partners

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/platform"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Tier is one level of a tiered percentage rule.
type Tier struct {
	Name         string `json:"name"`
	MinCustomers int    `json:"minCustomers"` // successful customers needed
	PercentBP    int    `json:"percentBp"`
}

// Rule is a commission rule.
type Rule struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"` // fixed or percent
	FixedMinor  *int64    `json:"fixedMinor"`
	PercentBP   *int      `json:"percentBp"` // percent rules; with tiers, the first tier's rate
	Tiers       []Tier    `json:"tiers"`     // nil: one rate
	Payments    string    `json:"payments"`  // first, first_n, every or months
	MaxPayments *int      `json:"maxPayments"`
	Months      *int      `json:"months"`
	HoldDays    int       `json:"holdDays"`
	GSTBP       int       `json:"gstBp"`
	Active      bool      `json:"active"`
	IsDefault   bool      `json:"isDefault"`
	Note        *string   `json:"note"`
	Partners    int       `json:"partners"`    // partners with this rule set on them
	Commissions int       `json:"commissions"` // commissions made with it
	CreatedAt   time.Time `json:"createdAt"`
}

// TierFor is the tier for a number of successful customers: the highest
// one reached. nil when the rule has no tiers.
func (r Rule) TierFor(customers int) *Tier {
	var out *Tier
	for i := range r.Tiers {
		if customers >= r.Tiers[i].MinCustomers {
			out = &r.Tiers[i]
		}
	}
	return out
}

// NextTier is the tier after the one for customers, or nil at the top.
func (r Rule) NextTier(customers int) *Tier {
	for i := range r.Tiers {
		if customers < r.Tiers[i].MinCustomers {
			return &r.Tiers[i]
		}
	}
	return nil
}

const qRules = `SELECT r.id, r.name, r.kind, r.fixed_minor, r.percent_bp, r.tiers::text, r.payments, r.max_payments, r.months, r.hold_days, r.gst_bp,
	r.active, r.is_default, r.note,
	(SELECT count(*) FROM platform.partners p WHERE p.rule_id = r.id),
	(SELECT count(*) FROM platform.partner_commissions c WHERE c.rule_id = r.id), r.created_at
	FROM platform.partner_commission_rules r`

func scanRule(row pgx.Row) (Rule, error) {
	var r Rule
	var tiers *string
	err := row.Scan(&r.ID, &r.Name, &r.Kind, &r.FixedMinor, &r.PercentBP, &tiers, &r.Payments, &r.MaxPayments, &r.Months, &r.HoldDays, &r.GSTBP,
		&r.Active, &r.IsDefault, &r.Note, &r.Partners, &r.Commissions, &r.CreatedAt)
	if err == nil && tiers != nil {
		err = json.Unmarshal([]byte(*tiers), &r.Tiers)
	}
	return r, err
}

// ruleFor is the rule that applies to a partner now: the partner's own
// rule when it is active, else the default rule; nil when neither exists.
func ruleFor(ctx context.Context, tx tenancy.PlatformTx, partnerID int64) (*Rule, error) {
	r, err := scanRule(tx.QueryRow(ctx, qRules+` WHERE r.active AND (r.id = (SELECT rule_id FROM platform.partners WHERE id = $1) OR r.is_default)
		ORDER BY r.is_default LIMIT 1`, partnerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// Rule defaults.
const (
	DefaultHoldDays = 30
	DefaultGSTBP    = 0 // subscription prices do not include GST
	maxTiers        = 5
)

// RuleInput creates a rule. Amounts are in paise; percentages in basis
// points (1000 = 10%). With Tiers, PercentBP is taken from the first tier.
// HoldDays and GSTBP default to DefaultHoldDays and DefaultGSTBP.
type RuleInput struct {
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	FixedMinor  *int64  `json:"fixedMinor"`
	PercentBP   *int    `json:"percentBp"`
	Tiers       []Tier  `json:"tiers"`
	Payments    string  `json:"payments"`
	MaxPayments *int    `json:"maxPayments"`
	Months      *int    `json:"months"`
	HoldDays    *int    `json:"holdDays"`
	GSTBP       *int    `json:"gstBp"`
	IsDefault   bool    `json:"isDefault"`
	Note        *string `json:"note"`
}

func validTiers(tiers []Tier) bool {
	if len(tiers) < 2 || len(tiers) > maxTiers || tiers[0].MinCustomers != 0 {
		return false
	}
	names := map[string]bool{}
	for i := range tiers {
		t := &tiers[i]
		name, ok := cleanLine(t.Name, 1, 20)
		if !ok || names[strings.ToLower(name)] || t.PercentBP < 1 || t.PercentBP > 10000 || t.MinCustomers < 0 || t.MinCustomers > 100000 {
			return false
		}
		if i > 0 && t.MinCustomers <= tiers[i-1].MinCustomers {
			return false
		}
		t.Name, names[strings.ToLower(name)] = name, true
	}
	return true
}

func (in *RuleInput) validate() error {
	f := map[string]string{}
	var ok bool
	if in.Name, ok = cleanLine(in.Name, 1, 80); !ok {
		f["name"] = "Enter a name (up to 80 characters)."
	}
	switch in.Kind {
	case "fixed":
		in.PercentBP, in.Tiers = nil, nil
		if in.FixedMinor == nil || *in.FixedMinor < 1 || *in.FixedMinor > 100000000 {
			f["fixedMinor"] = "Enter an amount between ₹0.01 and ₹10,00,000."
		}
	case "percent":
		in.FixedMinor = nil
		if len(in.Tiers) > 0 {
			if !validTiers(in.Tiers) {
				f["tiers"] = fmt.Sprintf("Give 2 to %d tiers with different names, the first from 0 customers, each needing more customers than the one before, and a percentage between 0.01 and 100.", maxTiers)
			} else {
				in.PercentBP = &in.Tiers[0].PercentBP
			}
		} else {
			in.Tiers = nil
			if in.PercentBP == nil || *in.PercentBP < 1 || *in.PercentBP > 10000 {
				f["percentBp"] = "Enter a percentage between 0.01 and 100."
			}
		}
	default:
		f["kind"] = "Choose a fixed amount or a percentage."
	}
	switch in.Payments {
	case "first", "every":
		in.MaxPayments, in.Months = nil, nil
	case "first_n":
		in.Months = nil
		if in.MaxPayments == nil || *in.MaxPayments < 2 || *in.MaxPayments > 120 {
			f["maxPayments"] = "Enter the number of payments (2 to 120)."
		}
	case "months":
		in.MaxPayments = nil
		if in.Months == nil || *in.Months < 1 || *in.Months > 60 {
			f["months"] = "Enter the number of months (1 to 60)."
		}
	default:
		f["payments"] = "Choose which payments earn a commission."
	}
	if in.HoldDays == nil {
		in.HoldDays = ptrTo(DefaultHoldDays)
	} else if *in.HoldDays < 0 || *in.HoldDays > 180 {
		f["holdDays"] = "Enter 0 to 180 days."
	}
	if in.GSTBP == nil {
		in.GSTBP = ptrTo(DefaultGSTBP)
	} else if *in.GSTBP < 0 || *in.GSTBP > 2800 {
		f["gstBp"] = "Enter a GST rate between 0 and 28%."
	}
	if in.Note != nil {
		n, ok := cleanText(*in.Note, 0, 500)
		if !ok {
			f["note"] = "Use up to 500 characters."
		}
		in.Note = nullIfEmpty(n)
	}
	return apperr.Fields(f)
}

func ptrTo[T any](v T) *T { return &v }

// Rules lists every rule, the default first.
func (s *Service) Rules(ctx context.Context) ([]Rule, error) {
	out := []Rule{}
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		rows, err := tx.Query(ctx, qRules+` ORDER BY r.is_default DESC, r.active DESC, r.id DESC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanRule(rows)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// CreateRule adds a rule (and makes it the default when asked).
func (s *Service) CreateRule(ctx context.Context, a platform.Actor, in RuleInput, m Meta) (Rule, error) {
	if err := in.validate(); err != nil {
		return Rule{}, err
	}
	var out Rule
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		if in.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE platform.partner_commission_rules SET is_default = false, updated_at = now() WHERE is_default`); err != nil {
				return err
			}
		}
		var tiers *string
		if in.Tiers != nil {
			b, err := json.Marshal(in.Tiers)
			if err != nil {
				return err
			}
			tiers = ptrTo(string(b))
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO platform.partner_commission_rules
			(name, kind, fixed_minor, percent_bp, tiers, payments, max_payments, months, hold_days, gst_bp, is_default, note, created_by)
			VALUES ($1, $2, $3, $4, $5::text::jsonb, $6, $7, $8, $9, $10, $11, $12, $13) RETURNING id`,
			in.Name, in.Kind, in.FixedMinor, in.PercentBP, tiers, in.Payments, in.MaxPayments, in.Months, *in.HoldDays, *in.GSTBP,
			in.IsDefault, in.Note, a.UserID).Scan(&id); err != nil {
			return err
		}
		var err error
		if out, err = scanRule(tx.QueryRow(ctx, qRules+` WHERE r.id = $1`, id)); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.rule_create", fmt.Sprintf("partner_rule:%d", id), nil, ruleAudit(out))
	})
	return out, err
}

func ruleAudit(r Rule) map[string]any {
	return map[string]any{"name": r.Name, "kind": r.Kind, "fixedMinor": r.FixedMinor, "percentBp": r.PercentBP, "tiers": r.Tiers,
		"payments": r.Payments, "maxPayments": r.MaxPayments, "months": r.Months, "holdDays": r.HoldDays, "gstBp": r.GSTBP,
		"active": r.Active, "isDefault": r.IsDefault}
}

// RulePatch changes a rule's name, note, active flag or default flag. The
// amount never changes: create a new rule instead.
type RulePatch struct {
	Name      *string `json:"name"`
	Note      *string `json:"note"`
	Active    *bool   `json:"active"`
	IsDefault *bool   `json:"isDefault"`
}

// UpdateRule applies a patch.
func (s *Service) UpdateRule(ctx context.Context, a platform.Actor, id int64, in RulePatch, m Meta) (Rule, error) {
	var out Rule
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		before, err := scanRule(tx.QueryRow(ctx, qRules+` WHERE r.id = $1 FOR UPDATE OF r`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		name, note, active, def := before.Name, before.Note, before.Active, before.IsDefault
		if in.Name != nil {
			v, ok := cleanLine(*in.Name, 1, 80)
			if !ok {
				return apperr.Invalid("name", "Enter a name (up to 80 characters).")
			}
			name = v
		}
		if in.Note != nil {
			v, ok := cleanText(*in.Note, 0, 500)
			if !ok {
				return apperr.Invalid("note", "Use up to 500 characters.")
			}
			note = nullIfEmpty(v)
		}
		if in.Active != nil {
			active = *in.Active
		}
		if in.IsDefault != nil {
			def = *in.IsDefault
		}
		if def && !active {
			return apperr.Invalid("active", "The default rule must be active.")
		}
		if def && !before.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE platform.partner_commission_rules SET is_default = false, updated_at = now() WHERE is_default`); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partner_commission_rules SET name = $2, note = $3, active = $4, is_default = $5, updated_at = now()
			WHERE id = $1`, id, name, note, active, def); err != nil {
			return err
		}
		if out, err = scanRule(tx.QueryRow(ctx, qRules+` WHERE r.id = $1`, id)); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.rule_update", fmt.Sprintf("partner_rule:%d", id), ruleAudit(before), ruleAudit(out))
	})
	return out, err
}

// SyncResult says what a commission run did.
type SyncResult struct {
	Created    int `json:"created"`
	Subscribed int `json:"subscribed"` // leads moved to subscribed
	Expired    int `json:"expired"`    // leads without a shop after the tracking period
	NoRule     int `json:"noRule"`     // payments skipped: no rule applies
}

// qEligible lists paid invoices of shops linked to a lead (not rejected)
// of an approved partner that have no commission yet. payment_no counts
// every paid invoice of the shop (so a payment made before the referral
// still counts as a payment), but only invoices paid after the lead was
// added earn; first_paid is the shop's first payment after the lead.
// Invoices are "paid" only from a signature-checked provider webhook or the
// reconcile against the provider (internal/billing).
const qEligible = `SELECT x.id, x.tenant_id, x.amount_paid_minor, x.currency, x.payment_no, x.paid_at, l.id, l.partner_id,
	(SELECT min(f.paid_at) FROM platform.invoices f WHERE f.tenant_id = x.tenant_id AND f.status = 'paid'
	   AND f.amount_paid_minor > 0 AND f.paid_at >= l.created_at)
	FROM (SELECT i.id, i.tenant_id, i.amount_paid_minor, i.currency, i.paid_at,
	        row_number() OVER (PARTITION BY i.tenant_id ORDER BY i.paid_at, i.id) AS payment_no
	      FROM platform.invoices i
	      WHERE i.status = 'paid' AND i.amount_paid_minor > 0 AND i.paid_at IS NOT NULL
	        AND i.tenant_id IN (SELECT tenant_id FROM platform.partner_leads WHERE tenant_id IS NOT NULL)) x
	JOIN platform.partner_leads l ON l.tenant_id = x.tenant_id AND l.status <> 'rejected'
	JOIN platform.partners p ON p.id = l.partner_id AND p.status = 'approved'
	WHERE x.paid_at >= l.created_at
	  AND NOT EXISTS (SELECT 1 FROM platform.partner_commissions c WHERE c.invoice_id = x.id)
	ORDER BY x.paid_at, x.id`

// qCustomers counts a partner's successful customers at a moment: referred
// shops with a commission that is not cancelled, not refunded in full and
// past its hold.
const qCustomers = `SELECT count(DISTINCT tenant_id) FROM platform.partner_commissions
	WHERE partner_id = $1 AND status <> 'cancelled' AND refunded_minor < gross_minor AND hold_until <= $2`

func customersAt(ctx context.Context, tx tenancy.PlatformTx, partnerID int64, at time.Time) (int, error) {
	var n int
	err := tx.QueryRow(ctx, qCustomers, partnerID, at).Scan(&n)
	return n, err
}

// SyncCommissions turns verified subscription payments of referred shops
// into pending commissions, marks those leads subscribed and expires leads
// that got no shop within the tracking period. It is safe to run at any
// time and in parallel (one commission per invoice). The worker runs it
// every hour; the console can run it at once.
func (s *Service) SyncCommissions(ctx context.Context) (SyncResult, error) {
	var res SyncResult
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		tag, err := tx.Exec(ctx, `UPDATE platform.partner_leads SET status = 'expired', updated_at = now()
			WHERE tenant_id IS NULL AND status = ANY($1) AND created_at < $2`, openLeadStatuses, s.now().Add(-LeadWindow))
		if err != nil {
			return err
		}
		res.Expired = int(tag.RowsAffected())
		if _, err := tx.Exec(ctx, `DELETE FROM platform.partner_email_codes WHERE created_at < $1`, s.now().Add(-emailCodeKeep)); err != nil {
			return err
		}
		tag, err = tx.Exec(ctx, `UPDATE platform.partner_leads l SET status = 'subscribed', updated_at = now()
			WHERE l.tenant_id IS NOT NULL AND l.status NOT IN ('subscribed','rejected')
			  AND EXISTS (SELECT 1 FROM platform.invoices i WHERE i.tenant_id = l.tenant_id AND i.status = 'paid' AND i.amount_paid_minor > 0)`)
		if err != nil {
			return err
		}
		res.Subscribed = int(tag.RowsAffected())

		type cand struct {
			invoice, lead, partner int64
			tenant, currency       string
			paid                   int64
			no                     int
			paidAt                 time.Time
			firstPaid              *time.Time
		}
		rows, err := tx.Query(ctx, qEligible)
		if err != nil {
			return err
		}
		var cands []cand
		for rows.Next() {
			var c cand
			if err := rows.Scan(&c.invoice, &c.tenant, &c.paid, &c.currency, &c.no, &c.paidAt, &c.lead, &c.partner, &c.firstPaid); err != nil {
				rows.Close()
				return err
			}
			cands = append(cands, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		rules := map[int64]*Rule{}
		for _, c := range cands {
			r, seen := rules[c.partner]
			if !seen {
				if r, err = ruleFor(ctx, tx, c.partner); err != nil {
					return err
				}
				rules[c.partner] = r
			}
			if r == nil {
				res.NoRule++
				continue
			}
			p := Payment{No: c.no, PaidMinor: c.paid, PaidAt: c.paidAt}
			if c.firstPaid != nil {
				p.FirstPaid = *c.firstPaid
			}
			var customers *int
			if r.Tiers != nil {
				// Commissions made earlier in this run are counted too.
				n, err := customersAt(ctx, tx, c.partner, c.paidAt)
				if err != nil {
					return err
				}
				p.Customers, customers = n, &n
			}
			e := CommissionFor(*r, p)
			if e.Amount <= 0 {
				continue
			}
			var tier *string
			if e.Tier != "" {
				tier = &e.Tier
			}
			tag, err := tx.Exec(ctx, `INSERT INTO platform.partner_commissions
				(partner_id, lead_id, tenant_id, invoice_id, rule_id, kind, fixed_minor, percent_bp, gst_bp, tier, customers, payment_no,
				 gross_minor, base_minor, amount_minor, currency, hold_until)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17) ON CONFLICT (invoice_id) DO NOTHING`,
				c.partner, c.lead, c.tenant, c.invoice, r.ID, r.Kind, r.FixedMinor, e.PercentBP, r.GSTBP, tier, customers, c.no,
				c.paid, e.Base, e.Amount, c.currency, c.paidAt.AddDate(0, 0, r.HoldDays))
			if err != nil {
				return err
			}
			res.Created += int(tag.RowsAffected())
		}
		return nil
	})
	return res, err
}

// RefundInput records money the shop got back on a commission's payment.
type RefundInput struct {
	AmountMinor int64  `json:"amountMinor"` // refunded to the shop, any GST included
	Note        string `json:"note"`        // shown to the partner
}

// RefundResult says what a refund did to the commission.
type RefundResult struct {
	Status      string `json:"status"`       // the commission's status after it
	AmountMinor int64  `json:"amountMinor"`  // the commission after it
	Recover     int64  `json:"recoverMinor"` // taken from the next payout (paid commissions)
}

// RecordRefund records a refund of a commission's payment. A commission not
// paid yet is lowered (or cancelled when nothing is left); a paid one keeps
// its amount, and the difference is taken from the partner's next payout.
func (s *Service) RecordRefund(ctx context.Context, a platform.Actor, id int64, in RefundInput, m Meta) (RefundResult, error) {
	note, ok := cleanText(in.Note, 1, 300)
	if !ok {
		return RefundResult{}, apperr.Invalid("note", "Give a short reason (up to 300 characters).")
	}
	var out RefundResult
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		var (
			partnerID               int64
			kind, status, currency  string
			fixed                   *int64
			pct                     *int
			gst                     int
			gross, refunded, amount int64
		)
		err := tx.QueryRow(ctx, `SELECT partner_id, kind, fixed_minor, percent_bp, gst_bp, gross_minor, refunded_minor, amount_minor, status, currency
			FROM platform.partner_commissions WHERE id = $1 FOR UPDATE`, id).Scan(&partnerID, &kind, &fixed, &pct, &gst, &gross, &refunded, &amount, &status, &currency)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if status == CommissionCancelled {
			return apperr.Conflict(apperr.CodeInvalidState, "This commission is cancelled already.")
		}
		if in.AmountMinor < 1 || in.AmountMinor > gross-refunded {
			return apperr.Invalid("amountMinor", fmt.Sprintf("Enter an amount between ₹0.01 and %s, what is left of the payment.", rupees(gross-refunded)))
		}
		refunded += in.AmountMinor
		worth := AfterRefund(kind, fixed, pct, gst, gross, refunded)
		out.Status, out.AmountMinor = status, amount
		switch {
		case status == CommissionPaid:
			// What was paid less what it is worth now, less what earlier
			// refunds of it already set to be recovered.
			var prev int64
			if err := tx.QueryRow(ctx, `SELECT coalesce(sum(amount_minor), 0) FROM platform.partner_adjustments WHERE commission_id = $1`, id).Scan(&prev); err != nil {
				return err
			}
			out.Recover = amount - worth - prev
			if out.Recover > 0 {
				if _, err := tx.Exec(ctx, `INSERT INTO platform.partner_adjustments (partner_id, commission_id, amount_minor, currency, reason, created_by)
					VALUES ($1, $2, $3, $4, $5, $6)`, partnerID, id, out.Recover, currency, note, a.UserID); err != nil {
					return err
				}
			}
			_, err = tx.Exec(ctx, `UPDATE platform.partner_commissions SET refunded_minor = $2, updated_at = now() WHERE id = $1`, id, refunded)
		case worth <= 0:
			out.Status, out.AmountMinor = CommissionCancelled, 0
			_, err = tx.Exec(ctx, `UPDATE platform.partner_commissions SET refunded_minor = $2, status = 'cancelled', cancel_reason = $3, updated_at = now()
				WHERE id = $1`, id, refunded, "Refunded: "+truncate(note, 290))
		default:
			out.AmountMinor = worth
			_, err = tx.Exec(ctx, `UPDATE platform.partner_commissions SET refunded_minor = $2, amount_minor = $3, updated_at = now() WHERE id = $1`,
				id, refunded, worth)
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.commission_refund", fmt.Sprintf("partner_commission:%d", id),
			map[string]any{"status": status, "amountMinor": amount, "refundedMinor": refunded - in.AmountMinor},
			map[string]any{"status": out.Status, "amountMinor": out.AmountMinor, "refundedMinor": refunded, "recoverMinor": out.Recover, "reason": note})
	})
	return out, err
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// rupees formats paise as ₹1,234.56 for messages.
func rupees(minor int64) string {
	whole, paise := minor/100, minor%100
	digits := strconv.FormatInt(whole, 10)
	// Indian grouping: last three digits, then pairs.
	if len(digits) > 3 {
		head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		digits = strings.Join(parts, ",") + "," + tail
	}
	return fmt.Sprintf("₹%s.%02d", digits, paise)
}
