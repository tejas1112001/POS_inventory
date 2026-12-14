package mailtmpl

import (
	"fmt"
	"strings"
)

// BillingNotice is a billing email to a tenant's owner or billing contact
// (BILLING_DESIGN §6). Dates are already formatted; PayURL is the
// provider's payment link when there is one, TenantURL the shop's sign-in.
type BillingNotice struct {
	Kind         string // trial_ending_7, payment_failed, suspended, ...
	TenantName   string
	PlatformName string
	Date         string // the end date the notice is about
	PayURL       string
	TenantURL    string
	Receipt      *PaymentReceipt // payment_receipt only
	// renewal_upcoming only: what is taken on Date, and whether it is the
	// first payment after a trial.
	Plan, Amount string
	FirstPayment bool
}

// PaymentReceipt is what a shop paid for. Amounts and dates are already
// formatted; empty fields are left out of the email.
type PaymentReceipt struct {
	Plan, Amount, PaidOn string
	PeriodStart          string
	ValidUntil           string
	AutoRenews           bool
	PaymentID, InvoiceID string
}

// Fact is one labelled line of a receipt.
type Fact struct{ Label, Value string }

type billingView struct {
	page
	Heading, Action, Link string
	Lines                 []string
	Facts                 []Fact
	After                 []string // below the facts
}

func plural(n string) string {
	if n == "1" {
		return "1 day"
	}
	return n + " days"
}

// RenderBillingNotice renders one billing notice. Unknown kinds are an
// error (the worker dead-letters them).
func RenderBillingNotice(d BillingNotice) (Rendered, error) {
	shop, platform := oneLine(d.TenantName, 120), oneLine(d.PlatformName, 60)
	d.PayURL, d.TenantURL = webLink(d.PayURL), webLink(d.TenantURL)
	date := oneLine(d.Date, 40)
	v := billingView{page: page{Footnote: "Sent by " + platform + " about the account of " + shop + "."}}
	signIn := func(action string) { v.Action, v.Link = action, d.TenantURL }
	pay := func() {
		if d.PayURL != "" {
			v.Action, v.Link = "Pay now", d.PayURL
		} else {
			signIn("Sign in to pay")
		}
	}
	var subj string
	kind := d.Kind
	days := ""
	for _, p := range []string{"trial_ending_", "subscription_ending_", "deletion_warning_"} {
		if strings.HasPrefix(kind, p) {
			days, kind = strings.TrimPrefix(kind, p), strings.TrimSuffix(p, "_")
		}
	}
	switch kind {
	case "trial_ending":
		subj = fmt.Sprintf("Your %s trial for %s ends in %s", platform, shop, plural(days))
		v.Heading = "Your trial ends in " + plural(days)
		v.Lines = []string{"The free trial of " + shop + " ends on " + date + ".",
			"Choose a plan before then to keep selling without interruption. After the trial your data stays, but the shop becomes read-only until you subscribe."}
		signIn("Choose a plan")
	case "subscription_ending":
		subj = fmt.Sprintf("Your %s subscription for %s ends in %s", platform, shop, plural(days))
		v.Heading = "Your subscription ends in " + plural(days)
		v.Lines = []string{"The subscription of " + shop + " was cancelled and ends on " + date + ".",
			"After that the shop becomes read-only. Subscribe again at any time to continue."}
		signIn("Subscribe again")
	case "renewal_upcoming":
		plan, amount := oneLine(d.Plan, 80), oneLine(d.Amount, 40)
		subj = fmt.Sprintf("Your %s plan renews on %s", plan, date)
		v.Heading = "Your plan renews on " + date
		v.Lines = []string{"The " + plan + " plan of " + shop + " on " + platform + " renews on " + date + "."}
		if d.FirstPayment {
			subj = fmt.Sprintf("Your %s plan starts on %s", plan, date)
			v.Heading = "Your plan starts on " + date
			v.Lines = []string{"The free trial of " + shop + " on " + platform + " ends on " + date + ". Your " + plan + " plan starts then."}
		}
		v.Lines = append(v.Lines, amount+" will be taken automatically, so you do not need to do anything. Please keep enough balance in your account.",
			"You can see your plan on the Billing page of your shop.")
		signIn("Open your shop")
	case "payment_failed":
		subj = "Payment failed for " + shop
		v.Heading = "We could not take your payment"
		v.Lines = []string{"The latest payment for " + shop + " on " + platform + " did not go through.",
			"The same card or UPI may be tried again in the next 3 days, so please keep enough balance. To pay now, sign in and open Billing.",
			"Please pay by " + date + ". After that the shop is suspended until payment is made."}
		pay()
	case "grace_ending":
		subj = "Last day to pay for " + shop
		v.Heading = "Your shop will be suspended soon"
		v.Lines = []string{"The payment for " + shop + " is still due. Without payment the shop is suspended on " + date + "."}
		pay()
	case "suspended":
		subj = shop + " is suspended"
		v.Heading = "Your shop is suspended"
		v.Lines = []string{"Because the payment for " + shop + " is overdue, the shop is suspended and nobody can sign in.",
			"Your data is kept. As soon as payment is made, the shop is active again."}
		if d.PayURL != "" {
			v.Action, v.Link = "Pay now", d.PayURL
		} else {
			v.Lines = append(v.Lines, "Reply to this email and we will help you pay and reopen your shop.")
		}
	case "pending_deletion":
		subj = shop + " is scheduled for deletion"
		v.Heading = "Your shop is scheduled for deletion"
		v.Lines = []string{"The payment for " + shop + " has been overdue for a long time, so the shop is closed and nobody can sign in.",
			"Your data is kept until " + date + ". After that it may be deleted for good.",
			"To keep your shop, reply to this email before then and we will help you pay and reopen it."}
	case "deletion_warning":
		subj = fmt.Sprintf("%s will be deleted in %s", shop, plural(days))
		v.Heading = "Your shop will be deleted on " + date
		v.Lines = []string{"The account of " + shop + " on " + platform + " is closed and its data is scheduled for deletion on " + date + ".",
			"A final copy of the data is kept by us. To keep your shop, reply to this email before then and we will help you reopen it."}
	case "reactivated":
		subj = shop + " is active again"
		v.Heading = "Welcome back"
		v.Lines = []string{"Thank you. " + shop + " is active again and everyone can sign in and sell as usual."}
		signIn("Open your shop")
	case "payment_receipt":
		if d.Receipt == nil {
			return Rendered{}, fmt.Errorf("mailtmpl: %s without a receipt", d.Kind)
		}
		subj = "Payment received for " + shop
		v.Heading = "Payment received"
		v.Lines = []string{"Thank you. We received your payment for " + shop + " on " + platform + "."}
		v.Facts, v.After = receiptFacts(shop, *d.Receipt)
		signIn("Open your shop")
	default:
		return Rendered{}, fmt.Errorf("mailtmpl: unknown billing notice %q", d.Kind)
	}
	v.Title = subject(subj)
	text, html, err := render("billing", v)
	return Rendered{Subject: subject(subj), Text: text, HTML: html}, err
}

func receiptFacts(shop string, r PaymentReceipt) (facts []Fact, after []string) {
	add := func(label, value string) {
		if value = oneLine(value, 120); value != "" {
			facts = append(facts, Fact{label, value})
		}
	}
	add("Shop", shop)
	add("Plan", r.Plan)
	add("Amount paid", r.Amount)
	add("Paid on", r.PaidOn)
	add("Plan starts", r.PeriodStart)
	add("Valid until", r.ValidUntil)
	if r.AutoRenews {
		add("Next payment", r.ValidUntil)
	}
	add("Payment ID", r.PaymentID)
	add("Invoice ID", r.InvoiceID)
	if until := oneLine(r.ValidUntil, 40); until != "" {
		if r.AutoRenews {
			after = append(after, "The plan renews by itself on "+until+". You do not need to do anything.")
		} else {
			after = append(after, "The plan ends on "+until+" and does not renew by itself.")
		}
	}
	return facts, append(after, "Keep this email as your payment receipt. It is not a GST tax invoice.")
}

// webLink keeps only plain http(s) links on one line.
func webLink(u string) string {
	u = strings.TrimSpace(u)
	l := strings.ToLower(u)
	if (!strings.HasPrefix(l, "https://") && !strings.HasPrefix(l, "http://")) || strings.ContainsAny(u, " \t\r\n\"<>") {
		return ""
	}
	return u
}
