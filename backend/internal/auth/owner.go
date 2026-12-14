package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// OwnerLogin is what the console shows about the sign-in of a shop's owner.
type OwnerLogin struct {
	Email, Name string
	HasPassword bool
	LastLoginAt *time.Time
	// The newest password reset email to the owner (nil: none).
	Reset *OwnerMail
}

// OwnerMail is the state of one email in an outbox.
type OwnerMail struct {
	Status    string // pending, sending, sent, failed (will retry), dead, cancelled
	QueuedAt  time.Time
	SentAt    *time.Time
	NextTryAt time.Time
	Error     string
}

// qOwner is the shop's owner: the first active user with the owner role.
const qOwner = `SELECT u.id, u.email::text, u.name, u.password_hash IS NOT NULL, u.last_login_at FROM users u
	JOIN roles r ON r.id = u.role_id
	WHERE r.system_key = 'owner' AND u.deleted_at IS NULL AND u.status = 'Active'
	ORDER BY u.id LIMIT 1`

func ownerOf(ctx context.Context, tx tenancy.TenantTx) (int64, OwnerLogin, error) {
	var id int64
	var o OwnerLogin
	err := tx.QueryRow(ctx, qOwner).Scan(&id, &o.Email, &o.Name, &o.HasPassword, &o.LastLoginAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.Conflict(apperr.CodeInvalidState, "Tenant has no active owner")
	}
	return id, o, err
}

// OwnerLogin reports the owner's sign-in state.
func (s *Service) OwnerLogin(ctx context.Context, t tenancy.Tenant) (OwnerLogin, error) {
	var o OwnerLogin
	err := s.cfg.Sessions.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.TenantTx) error {
		var err error
		if _, o, err = ownerOf(ctx, tx); err != nil {
			return err
		}
		var m OwnerMail
		err = tx.QueryRow(ctx, `SELECT status, created_at, sent_at, next_retry_at, coalesce(last_error, '') FROM email_outbox
			WHERE template = 'password_reset' AND to_addr = $1 ORDER BY id DESC LIMIT 1`, o.Email).
			Scan(&m.Status, &m.QueuedAt, &m.SentAt, &m.NextTryAt, &m.Error)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		o.Reset = &m
		return err
	})
	return o, err
}

// SendOwnerReset emails the owner a password reset link. Earlier reset
// links stop working.
func (s *Service) SendOwnerReset(ctx context.Context, t tenancy.Tenant, m Meta) error {
	return s.tx(ctx, t, func(tx tenancy.TenantTx) error {
		id, o, err := ownerOf(ctx, tx)
		if err != nil {
			return err
		}
		_, err = s.IssueToken(ctx, tx, t, id, o.Email, o.Name, "reset", ResetTokenTTL, "password_reset", true, m)
		return err
	})
}
