package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// NoticeReceipt is the payment receipt: one email to the shop for every
// paid invoice (the first payment, renewals, plan changes), whether the
// webhook or a pull found the payment. The period key is the invoice ID.
const NoticeReceipt = "payment_receipt"

// IST is the time zone of billing dates: the provider's periods start and
// end at midnight in India, which is the day before in UTC.
var IST = time.FixedZone("IST", 5*3600+30*60)

// Day formats a billing date as "14 Jan 2027".
func Day(t time.Time) string { return t.In(IST).Format("02 Jan 2006") }

// newlyPaid reports whether storing inv is what makes it paid: it was not
// stored as paid before. Call it before upsertInvoice, with the
// subscription locked.
func (s *Service) newlyPaid(ctx context.Context, tx tenancy.PlatformTx, inv *Invoice) (bool, error) {
	if inv.Status != "paid" || inv.AmountPaidMinor <= 0 {
		return false, nil
	}
	var before string
	err := tx.QueryRow(ctx, `SELECT status FROM platform.invoices WHERE provider = $1 AND provider_invoice_id = $2`,
		s.Provider.Name(), clip(inv.ID, 100)).Scan(&before)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	return err == nil && before != "paid", err
}

// receipt queues the two emails about a payment: the shop's receipt and a
// line to the platform inbox. Call it after the subscription is saved: the
// plan and the period come from there when the invoice does not say.
func (s *Service) receipt(ctx context.Context, tx tenancy.PlatformTx, tenantID string, inv Invoice) error {
	var (
		shop, slug, owner, plan, interval string
		start, end                        *time.Time
		ends                              bool
	)
	if err := tx.QueryRow(ctx, `SELECT t.name, t.slug::text, coalesce(t.billing_email, t.owner_email)::text, p.name, p.billing_interval,
			s.current_period_start, s.current_period_end, s.cancel_at_period_end OR s.status IN ('cancelled','expired')
		FROM platform.subscriptions s JOIN platform.tenants t ON t.id = s.tenant_id JOIN platform.plans p ON p.id = s.plan_id
		WHERE s.tenant_id = $1`, tenantID).Scan(&shop, &slug, &owner, &plan, &interval, &start, &end, &ends); err != nil {
		return err
	}
	if inv.PeriodStart != nil && inv.PeriodEnd != nil {
		start, end = inv.PeriodStart, inv.PeriodEnd
	}
	paidAt := s.now()
	if inv.PaidAt != nil {
		paidAt = *inv.PaidAt
	}
	cur := inv.Currency
	if cur == "" {
		cur = "INR"
	}
	cycle := "Monthly"
	if interval == "yearly" {
		cycle = "Yearly"
	}
	amount := money(inv.AmountPaidMinor, cur)
	data := map[string]any{"plan": plan + " (" + cycle + ")", "amount": amount, "paid_on": Day(paidAt), "invoice_id": inv.ID,
		"payment_id": inv.PaymentID, "auto_renews": !ends}
	lines := []string{"Shop: " + shop + " (" + slug + ")", "Email: " + owner, "Plan: " + plan + " (" + cycle + ")",
		"Amount: " + amount, "Paid on: " + Day(paidAt)}
	if start != nil && end != nil {
		data["period_start"], data["period_end"] = start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339)
		lines = append(lines, "Valid until: "+Day(*end))
	}
	if inv.PaymentID != "" {
		lines = append(lines, "Payment ID: "+inv.PaymentID)
	}
	lines = append(lines, "Invoice ID: "+inv.ID)
	isNew, err := Notify(ctx, tx, tenantID, Notice{NoticeReceipt, inv.ID}, data)
	if err != nil || !isNew {
		return err
	}
	return s.inboxMail(ctx, tx, clip("billing-paid:"+s.Provider.Name()+":"+inv.ID, 200),
		fmt.Sprintf("Payment received: %s from %s", amount, shop), lines)
}

func (s *Service) receipts(ctx context.Context, tx tenancy.PlatformTx, tenantID string, invs []Invoice) error {
	for _, inv := range invs {
		if err := s.receipt(ctx, tx, tenantID, inv); err != nil {
			return err
		}
	}
	return nil
}

// tellInbox tells the platform inbox about a shop whose payment failed or
// that is suspended for it, once per notice.
func (s *Service) tellInbox(ctx context.Context, tx tenancy.PlatformTx, tenantID string, n Notice, sub Sub) error {
	if n.Kind != NoticePaymentFailed && n.Kind != NoticeSuspended {
		return nil
	}
	var shop, slug, email, plan, currency string
	var price int64
	if err := tx.QueryRow(ctx, `SELECT t.name, t.slug::text, coalesce(t.billing_email, t.owner_email)::text, p.name, p.price_minor, p.currency
		FROM platform.subscriptions s JOIN platform.tenants t ON t.id = s.tenant_id JOIN platform.plans p ON p.id = s.plan_id
		WHERE s.tenant_id = $1`, tenantID).Scan(&shop, &slug, &email, &plan, &price, &currency); err != nil {
		return err
	}
	lines := []string{"Shop: " + shop + " (" + slug + ")", "Email: " + email, "Plan: " + plan, "Amount due: " + money(price, currency)}
	heading := "Payment failed: " + shop
	switch {
	case n.Kind == NoticeSuspended:
		heading = "Shop suspended: " + shop
		lines = append(lines, "The payment is overdue, so nobody can sign in. To let the owner sign in and pay, apply a grace period on the shop's Billing tab in the console.")
	case sub.GraceEnd != nil:
		lines = append(lines, "The shop keeps working until "+Day(*sub.GraceEnd)+". If it is not paid by then it is suspended.")
	}
	return s.inboxMail(ctx, tx, clip("billing-"+n.Kind+":"+tenantID+":"+n.PeriodKey, 200), heading, lines)
}

// mailQueued wakes the mail worker after a commit that queued emails.
func (s *Service) mailQueued(ctx context.Context) {
	if s.MailQueued != nil {
		s.MailQueued(context.WithoutCancel(ctx))
	}
}
