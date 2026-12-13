package partners

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/security"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Email codes: an applicant proves their email address with a 6-digit code
// before the application is stored.
const (
	EmailCodeTTL     = 10 * time.Minute
	EmailCodeTries   = 5           // wrong codes per request
	EmailCodeResend  = time.Minute // between two codes for one address
	EmailCodesPerHr  = 5           // codes an hour for one address
	emailCodeKeep    = 24 * time.Hour
	emailCodeDigits  = 6
	msgEmailCodeGone = "This code has expired. Ask for a new one."
)

// CodeTemplate emails an email code; the worker issues the code at send
// time, so no clear code is ever stored.
const CodeTemplate = "partner_code"

// CodeMail is the data of a CodeTemplate row.
type CodeMail struct {
	CodeID int64 `json:"codeId"`
}

// CodeRequest is the answer to a request for an email code. The browser
// sends RequestID back with the code.
type CodeRequest struct {
	RequestID      string `json:"requestId"`
	ExpiresMinutes int    `json:"expiresMinutes"`
	ResendSeconds  int    `json:"resendSeconds"`
}

func newCodeRequest() CodeRequest {
	return CodeRequest{RequestID: security.NewToken(32), ExpiresMinutes: int(EmailCodeTTL.Minutes()), ResendSeconds: int(EmailCodeResend.Seconds())}
}

// EmailProof is the code an applicant entered.
type EmailProof struct {
	RequestID string `json:"requestId"`
	Code      string `json:"code"`
}

func errAlreadyApplied() error {
	return apperr.Conflict(apperr.CodeConflict, "We already have an application with this email or mobile number. Our team will contact you, or write to us if you need help.")
}

func hashEmailCode(id int64, code string) []byte {
	return security.HashToken(strconv.FormatInt(id, 10) + ":" + code)
}

// RequestEmailCode checks an application and emails a code to its address.
// Nothing of the application is stored yet, and the email carries none of
// its text: the address may belong to someone else.
func (s *Service) RequestEmailCode(ctx context.Context, in Application) (CodeRequest, error) {
	if err := in.validate(); err != nil {
		return CodeRequest{}, err
	}
	out := newCodeRequest()
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		// One request at a time per address, so the limits below hold.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('partner_email_code:' || $1::text, 0))`, in.Email); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM platform.partners WHERE (email = $1 OR phone = $2) AND status <> 'rejected')`,
			in.Email, in.Phone).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return errAlreadyApplied()
		}
		now := s.now()
		var (
			recent        int
			first, newest *time.Time
		)
		if err := tx.QueryRow(ctx, `SELECT count(*), min(created_at), max(created_at) FROM platform.partner_email_codes
			WHERE email = $1 AND created_at > $2`, in.Email, now.Add(-time.Hour)).Scan(&recent, &first, &newest); err != nil {
			return err
		}
		if recent >= EmailCodesPerHr {
			return apperr.RateLimited(apperr.CodeRateLimited, first.Add(time.Hour).Sub(now))
		}
		if newest != nil && now.Before(newest.Add(EmailCodeResend)) {
			return apperr.RateLimited(apperr.CodeRateLimited, newest.Add(EmailCodeResend).Sub(now))
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO platform.partner_email_codes (email, request_hash, expires_at, created_at)
			VALUES ($1, $2, $3, $4) RETURNING id`, in.Email, security.HashToken(out.RequestID), now.Add(EmailCodeTTL), now).Scan(&id); err != nil {
			return err
		}
		return queueMail(ctx, tx, fmt.Sprintf("partner-code:%d", id), in.Email, "", CodeTemplate, CodeMail{CodeID: id})
	})
	if err != nil {
		return CodeRequest{}, err
	}
	s.mailQueued(ctx)
	return out, nil
}

// IssueEmailCode makes the code of a request and returns it with its
// expiry. The mail worker calls it when it sends the email; a repeated send
// replaces the code. pgx.ErrNoRows: the request has expired or was used.
func IssueEmailCode(ctx context.Context, tx tenancy.PlatformTx, id int64, now time.Time) (string, time.Time, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", time.Time{}, err
	}
	code := fmt.Sprintf("%0*d", emailCodeDigits, n.Int64())
	var expires time.Time
	err = tx.QueryRow(ctx, `UPDATE platform.partner_email_codes SET code_hash = $2
		WHERE id = $1 AND used_at IS NULL AND expires_at > $3 RETURNING expires_at`, id, hashEmailCode(id, code), now).Scan(&expires)
	return code, expires, err
}

// cleanEmailCode drops spaces and reports whether s is a 6-digit code.
func cleanEmailCode(s string) (string, bool) {
	s = strings.Join(strings.Fields(s), "")
	if len(s) != emailCodeDigits {
		return "", false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return s, true
}

// useEmailCode checks the code for email and marks it used. A refusal is
// returned as refused, not err, so the caller can commit the counted try.
func (s *Service) useEmailCode(ctx context.Context, tx tenancy.PlatformTx, email string, p EmailProof) (refused, err error) {
	var (
		id       int64
		hash     []byte
		attempts int
	)
	err = tx.QueryRow(ctx, `SELECT id, code_hash, attempts FROM platform.partner_email_codes
		WHERE request_hash = $1 AND email = $2 AND used_at IS NULL AND expires_at > $3 FOR UPDATE`,
		security.HashToken(p.RequestID), email, s.now()).Scan(&id, &hash, &attempts)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && attempts >= EmailCodeTries) {
		return apperr.Invalid("code", msgEmailCodeGone), nil
	}
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(hash, hashEmailCode(id, p.Code)) != 1 {
		if _, err := tx.Exec(ctx, `UPDATE platform.partner_email_codes SET attempts = attempts + 1 WHERE id = $1`, id); err != nil {
			return nil, err
		}
		if attempts+1 >= EmailCodeTries {
			return apperr.Invalid("code", "Too many wrong codes. Ask for a new one."), nil
		}
		return apperr.Invalid("code", "That code is not right. Check the newest email from us and try again."), nil
	}
	_, err = tx.Exec(ctx, `UPDATE platform.partner_email_codes SET used_at = now() WHERE id = $1`, id)
	return nil, err
}
