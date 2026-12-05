// Package apperr defines the typed errors that services return. httpx maps
// them to HTTP status codes and the {"error","code","fields"} body once.
package apperr

import (
	"errors"
	"fmt"
	"time"
)

// Kind groups errors by the HTTP status they map to.
type Kind int

// Kinds.
const (
	KindInternal Kind = iota
	KindValidation
	KindUnauthenticated
	KindForbidden
	KindNotFound
	KindConflict
	KindTooLarge
	KindUnsupportedMedia
	KindRateLimited
	KindUnavailable
	KindMisdirected
)

// Error is a typed application error. Message is safe to show to clients;
// Cause is only logged.
type Error struct {
	Kind       Kind
	Code       string
	Message    string
	Fields     map[string]string
	Details    any // extra client data, e.g. current prices on PRICE_CHANGED
	RetryAfter time.Duration
	Cause      error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.Cause }

// As extracts an *Error from err.
func As(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// Codes (API_CONTRACT §1.1).
const (
	CodeInvalidJSON        = "INVALID_JSON"
	CodeValidationFailed   = "VALIDATION_FAILED"
	CodeUnauthenticated    = "UNAUTHENTICATED"
	CodeInvalidCredentials = "INVALID_CREDENTIALS" //nolint:gosec // error code, not a credential
	CodeTokenExpired       = "TOKEN_EXPIRED"
	CodeMFARequired        = "MFA_REQUIRED"
	CodeForbidden          = "FORBIDDEN"
	CodeStepUpRequired     = "STEP_UP_REQUIRED"
	CodeTenantSuspended    = "TENANT_SUSPENDED"
	CodeTenantReadOnly     = "TENANT_READ_ONLY"
	CodeImpersonationRO    = "IMPERSONATION_READ_ONLY"
	CodePlanLimit          = "PLAN_LIMIT_REACHED"
	CodeFeatureNotInPlan   = "FEATURE_NOT_IN_PLAN"
	CodeInsufficientStock  = "INSUFFICIENT_STOCK"
	CodePriceChanged       = "PRICE_CHANGED"
	CodeReturnExceedsSold  = "RETURN_EXCEEDS_SOLD"
	CodeProductLocked      = "PRODUCT_LOCKED"
	CodeNotFound           = "NOT_FOUND"
	CodeConflict           = "CONFLICT"
	CodeInvalidState       = "INVALID_STATE"
	CodeBodyTooLarge       = "BODY_TOO_LARGE"
	CodeUnsupportedMedia   = "UNSUPPORTED_MEDIA_TYPE"
	CodeRateLimited        = "RATE_LIMITED"
	CodeAccountLocked      = "ACCOUNT_LOCKED"
	CodeInternal           = "INTERNAL"
	CodeUnavailable        = "UNAVAILABLE"
	CodeMisdirected        = "MISDIRECTED_REQUEST"
	CodeModuleOff          = "MODULE_OFF"         // industry P1 item 1: module not entitled or not switched on
	CodeNearExpiry         = "NEAR_EXPIRY"        // industry P3 item 2: receiving a batch close to expiry needs a confirmation
	CodeBatchNotSellable   = "BATCH_NOT_SELLABLE" // industry P3 item 3: expired, recalled or too close to expiry
	CodeBatchRequired      = "BATCH_REQUIRED"     // a stock count scan of a batch-tracked product needs its batch
	CodeAboveMRP           = "ABOVE_MRP"          // a sale line or a price costs more than its MRP (pharmacy plan §6.2)
	CodeMRPRequired        = "MRP_REQUIRED"       // a pharmacy shop's batch-tracked product has no MRP
	CodeInUse              = "IN_USE"             // a category, brand or unit still used by products cannot be deleted
)

// Validation reports field errors.
func Validation(fields map[string]string) *Error {
	return &Error{Kind: KindValidation, Code: CodeValidationFailed, Message: "Validation failed", Fields: fields}
}

// Fields reports collected field errors: nil when there are none, Invalid
// for exactly one (its message becomes the error text), else Validation.
func Fields(f map[string]string) error {
	switch len(f) {
	case 0:
		return nil
	case 1:
		for k, v := range f {
			return Invalid(k, v)
		}
	}
	return Validation(f)
}

// Invalid reports one field error and uses it as the message, so clients
// that show only "error" still say what is wrong.
func Invalid(field, msg string) *Error {
	return &Error{Kind: KindValidation, Code: CodeValidationFailed, Message: msg, Fields: map[string]string{field: msg}}
}

// NULText reports a NUL character in request text. Postgres cannot store
// one, so it is refused before any handler runs.
func NULText() *Error {
	return &Error{Kind: KindValidation, Code: CodeValidationFailed, Message: "Text must not contain NUL characters"}
}

// InvalidJSON reports a malformed body.
func InvalidJSON(msg string) *Error {
	return &Error{Kind: KindValidation, Code: CodeInvalidJSON, Message: msg}
}

// Unauthenticated reports a missing or invalid credential.
func Unauthenticated(code, msg string) *Error {
	return &Error{Kind: KindUnauthenticated, Code: code, Message: msg}
}

// Forbidden reports a permission or state denial.
func Forbidden(code, msg string) *Error {
	return &Error{Kind: KindForbidden, Code: code, Message: msg}
}

// NotFound is the single generic not-found error. It never says whether the
// thing exists elsewhere (another tenant, deleted, provisioning).
func NotFound() *Error {
	return &Error{Kind: KindNotFound, Code: CodeNotFound, Message: "Not found"}
}

// Conflict reports a uniqueness or state conflict.
func Conflict(code, msg string) *Error {
	return &Error{Kind: KindConflict, Code: code, Message: msg}
}

// WithDetails returns a copy of e that carries client-safe details.
func (e *Error) WithDetails(d any) *Error {
	c := *e
	c.Details = d
	return &c
}

// TooLarge reports a body over the cap.
func TooLarge() *Error {
	return &Error{Kind: KindTooLarge, Code: CodeBodyTooLarge, Message: "Request body too large"}
}

// UnsupportedMedia reports a wrong content type.
func UnsupportedMedia() *Error {
	return &Error{Kind: KindUnsupportedMedia, Code: CodeUnsupportedMedia, Message: "Content-Type must be application/json"}
}

// RateLimited reports a rate limit or lockout.
func RateLimited(code string, retryAfter time.Duration) *Error {
	msg := "Too many requests"
	if code == CodeAccountLocked {
		msg = "Account temporarily locked"
	}
	return &Error{Kind: KindRateLimited, Code: code, Message: msg, RetryAfter: retryAfter}
}

// Unavailable reports draining or a dependency outage.
func Unavailable() *Error {
	return &Error{Kind: KindUnavailable, Code: CodeUnavailable, Message: "Service unavailable"}
}

// Misdirected reports a request for a host this server does not serve.
func Misdirected() *Error {
	return &Error{Kind: KindMisdirected, Code: CodeMisdirected, Message: "Misdirected request"}
}

// Internal wraps an unexpected error. The cause is logged, never returned.
func Internal(cause error) *Error {
	return &Error{Kind: KindInternal, Code: CodeInternal, Message: "Internal server error", Cause: cause}
}
