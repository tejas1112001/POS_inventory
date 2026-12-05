package catalog

import (
	"regexp"
	"strings"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
)

// Phone rules (owner decision 2026-12-05).
//   - Customers: a phone number is required and must be a 10-digit Indian
//     mobile number (starting 6 to 9). A +91, 91 or 0 prefix, spaces,
//     dashes, dots and brackets are accepted and removed: it is saved as
//     the 10 digits, so searches and the duplicate check match. The shop's
//     walk-in customer is exempt (it has no phone).
//   - Suppliers: a phone number is required, 10 to 15 digits (landlines
//     with their STD code too), saved as typed. Only digits, spaces, + at
//     the start, dashes, dots and brackets are allowed.
//
// Records saved before these rules still load; they need a valid phone
// only when edited.

var (
	phoneSeparators = strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "", "\u00a0", "")
	indianMobile    = regexp.MustCompile(`^[6-9][0-9]{9}$`)
	supplierPhoneRe = regexp.MustCompile(`^\+?[0-9 ().-]+$`)
)

const (
	msgCustomerPhone = "Enter a 10-digit mobile number, such as 98765 43210."
	msgSupplierPhone = "Enter a phone number of 10 to 15 digits, such as 98765 43210 or 020 2345 6789."
)

// customerPhone checks and normalises a customer's phone (see above).
func customerPhone(v string, walkIn bool) (string, error) {
	v = strings.TrimSpace(v)
	if walkIn {
		return optionalText("phone", v, 40)
	}
	if v == "" {
		return "", apperr.Invalid("phone", "Phone number is required.")
	}
	d := phoneSeparators.Replace(v)
	switch {
	case strings.HasPrefix(d, "+91"):
		d = d[3:]
	case len(d) == 12 && strings.HasPrefix(d, "91"):
		d = d[2:]
	case len(d) == 11 && strings.HasPrefix(d, "0"):
		d = d[1:]
	}
	if !indianMobile.MatchString(d) {
		return "", apperr.Invalid("phone", msgCustomerPhone)
	}
	return d, nil
}

// supplierPhone checks a supplier's phone (see above).
func supplierPhone(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", apperr.Invalid("phone", "Phone number is required.")
	}
	if len(v) > 40 || !supplierPhoneRe.MatchString(v) {
		return "", apperr.Invalid("phone", msgSupplierPhone)
	}
	digits := 0
	for _, c := range v {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits < 10 || digits > 15 {
		return "", apperr.Invalid("phone", msgSupplierPhone)
	}
	return v, nil
}
