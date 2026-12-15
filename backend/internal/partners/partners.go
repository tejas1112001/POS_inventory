// Package partners is the marketing partner program (docs/PARTNER_PROGRAM.md):
// public applications, the partner portal on the main address
// (/api/partners/*, its own cookie session), the businesses partners refer,
// and the Super Admin side (applications, leads, commission rules,
// commissions on verified subscription payments, payouts and reports),
// mounted into the console as a platform.ConsoleModule.
package partners

import (
	"crypto/rand"
	"errors"
	"math/big"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/tejas1112001/POS_inventory/backend/internal/mailer"
)

// Categories are the kinds of shop a partner can approach and a lead can
// be. They are the business types MintoBill serves today (retail, clothing,
// footwear and pharmacy modules; shops that sell loose or packed goods use
// the general and batch tools). Keep in step with
// landing/src/content/partners.js and the console's lib/partners.js.
var Categories = []string{"pharmacy", "grocery", "clothing", "footwear", "electronics", "cosmetics",
	"hardware", "stationery", "gifts", "bakery", "sports", "general"}

// PartnerTypes are the kinds of partner. The form offers the first seven;
// the last three were offered before and stay valid for the partners that
// have them. Keep in step with landing/src/content/partners.js and the
// console's lib/partners.js.
var PartnerTypes = []string{"student", "professional", "freelancer", "agency", "accountant", "consultant", "distributor",
	"individual", "it_reseller", "other"}

// ExperienceLevels are the marketing experience choices.
var ExperienceLevels = []string{"none", "lt1", "1to3", "3to5", "gt5"}

// LeadStatuses in the order a lead moves through them.
var LeadStatuses = []string{"new", "contacted", "demo_scheduled", "demo_done", "trial", "subscribed", "lost", "rejected", "expired"}

// openLeadStatuses are leads still being worked on.
var openLeadStatuses = []string{"new", "contacted", "demo_scheduled", "demo_done", "trial"}

// LeadWindow is the referral tracking period: a lead must become a shop
// within it (the shop created after the lead and at most this long after),
// and a lead without a shop by then expires.
const LeadWindow = 30 * 24 * time.Hour

// MinPayoutMinor is the smallest payout: ₹500.
const MinPayoutMinor = 50000

// DemoChoices answer "would the business like a demo?".
var DemoChoices = []string{"yes", "later", "no"}

// Partner statuses.
const (
	StatusPending   = "pending"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusSuspended = "suspended"
)

// Commission statuses.
const (
	CommissionPending   = "pending"
	CommissionApproved  = "approved"
	CommissionPaid      = "paid"
	CommissionCancelled = "cancelled"
)

// PayoutMethods are the ways a payout was made.
var PayoutMethods = []string{"upi", "bank_transfer", "cheque", "cash", "other"}

// MinPasswordLen is the partner password minimum.
const MinPasswordLen = 10

var codePattern = regexp.MustCompile(`^MBP[0-9A-Z]{6}$`)

// ValidCode reports whether s looks like a partner code (MBP + 6).
func ValidCode(s string) bool { return codePattern.MatchString(s) }

// codeAlphabet leaves out 0/O and 1/I so codes read clearly aloud.
const codeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

func newCode() string {
	b := make([]byte, 6)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeAlphabet))))
		if err != nil {
			panic(err) // crypto/rand never fails on supported platforms
		}
		b[i] = codeAlphabet[n.Int64()]
	}
	return "MBP" + string(b)
}

// cleanLine trims s and reports whether it is one line of printable text
// of at most max characters (min after trimming).
func cleanLine(s string, minLen, maxLen int) (string, bool) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return s, false
	}
	n := utf8.RuneCountInString(s)
	if n < minLen || n > maxLen {
		return s, false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return s, false
		}
	}
	return s, true
}

// cleanText is cleanLine for multi-line text (newlines and tabs allowed).
func cleanText(s string, minLen, maxLen int) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if !utf8.ValidString(s) {
		return s, false
	}
	n := utf8.RuneCountInString(s)
	if n < minLen || n > maxLen {
		return s, false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return s, false
		}
	}
	return s, true
}

// NormalizeMobile returns the 10-digit Indian mobile number in s, with
// spaces, dashes and a +91, 91 or 0 prefix removed; ok is false when it is
// not a mobile number (10 digits starting 6 to 9).
func NormalizeMobile(s string) (string, bool) {
	var d strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			d.WriteRune(r)
		case r == '+' || r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
		default:
			return "", false
		}
	}
	n := d.String()
	switch {
	case len(n) == 12 && strings.HasPrefix(n, "91"):
		n = n[2:]
	case len(n) == 11 && strings.HasPrefix(n, "0"):
		n = n[1:]
	}
	if len(n) != 10 || n[0] < '6' {
		return "", false
	}
	return n, true
}

// cleanEmail lowercases and checks an email address.
func cleanEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	return s, len(s) <= 254 && mailer.ValidEmail(s)
}

// cleanURL accepts an http(s) address with a host, up to 300 characters.
func cleanURL(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	if len(s) > 300 {
		return s, false
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || strings.ContainsAny(s, " <>\"'") {
		return s, false
	}
	return s, true
}

// cleanCategories de-duplicates and checks a category list.
func cleanCategories(in []string) ([]string, bool) {
	out := make([]string, 0, len(in))
	for _, c := range in {
		c = strings.TrimSpace(c)
		if !slices.Contains(Categories, c) {
			return nil, false
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, len(out) > 0
}

// Payment is one paid subscription invoice of a referred shop, as the
// commission run sees it.
type Payment struct {
	No        int       // its place among the shop's paid invoices (1 = the first)
	PaidMinor int64     // amount paid, any GST included
	PaidAt    time.Time // when it was paid
	FirstPaid time.Time // the shop's first payment after the referral
	Customers int       // the partner's successful customers when it was paid
}

// Earning is what one payment earns under a rule.
type Earning struct {
	Amount    int64  // 0: the rule does not pay for this payment
	Base      int64  // the payment without the rule's GST (all of it at rate 0)
	PercentBP *int   // the rate used (percentage rules)
	Tier      string // the tier used ("" without tiers)
}

// WithoutGST is the part of an amount that includes GST at gstBP basis
// points (1800 = 18%) that is not tax, rounded down to the paisa.
func WithoutGST(amount int64, gstBP int) int64 {
	if amount <= 0 {
		return 0
	}
	return amount * 10000 / int64(10000+gstBP)
}

// CommissionFor is the commission on one payment under a rule: a fixed
// amount, or a percentage (the partner's tier rate when the rule has
// tiers) of the payment without GST, rounded down to the paisa. Amount is
// 0 when the rule does not pay for this payment.
func CommissionFor(r Rule, p Payment) Earning {
	e := Earning{Base: WithoutGST(p.PaidMinor, r.GSTBP)}
	if p.No < 1 || p.PaidMinor <= 0 {
		return e
	}
	switch r.Payments {
	case "first":
		if p.No != 1 {
			return e
		}
	case "first_n":
		if r.MaxPayments == nil || p.No > *r.MaxPayments {
			return e
		}
	case "months":
		if r.Months == nil || p.FirstPaid.IsZero() || !p.PaidAt.Before(p.FirstPaid.AddDate(0, *r.Months, 0)) {
			return e
		}
	case "every":
	default:
		return e
	}
	switch r.Kind {
	case "fixed":
		if r.FixedMinor != nil {
			e.Amount = *r.FixedMinor
		}
	case "percent":
		bp := r.PercentBP
		if t := r.TierFor(p.Customers); t != nil {
			bp, e.Tier = &t.PercentBP, t.Name
		}
		if bp != nil {
			e.PercentBP = bp
			// Base is at most ~1e12 paise and bp at most 1e4: no overflow.
			e.Amount = e.Base * int64(*bp) / 10000
		}
	}
	return e
}

// AfterRefund is what a commission is worth once `refunded` paise of its
// payment (GST included) went back to the shop: its percentage of what is
// left without GST, or the fixed amount until the payment is refunded in
// full.
func AfterRefund(kind string, fixed *int64, percentBP *int, gstBP int, gross, refunded int64) int64 {
	left := gross - refunded
	if left <= 0 {
		return 0
	}
	if kind == "fixed" {
		if fixed == nil {
			return 0
		}
		return *fixed
	}
	if percentBP == nil {
		return 0
	}
	return WithoutGST(left, gstBP) * int64(*percentBP) / 10000
}

func isUnique(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && (constraint == "" || pgErr.ConstraintName == constraint)
}
