package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/security"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// The owner's sign-in on the tenant page: has the owner set a password, did
// the email with the link go out, and sending it again.

// ownerMailEvery is the shortest time between two emails to one owner.
const ownerMailEvery = time.Minute

// OwnerAccess is the state the shop side reports (auth.Service.OwnerLogin).
type OwnerAccess struct {
	Email, Name string
	PasswordSet bool
	LastLoginAt *time.Time
	Reset       *OwnerMail // the newest password reset email
}

// OwnerMail is the newest sign-in email to the owner.
type OwnerMail struct {
	Kind      string     `json:"kind"`   // "invite" (set a password) or "reset"
	Status    string     `json:"status"` // pending, sending, sent, failed (will retry), dead, cancelled
	QueuedAt  time.Time  `json:"queuedAt"`
	SentAt    *time.Time `json:"sentAt"`
	NextTryAt *time.Time `json:"nextTryAt"` // when it is still to be sent
	Error     string     `json:"error"`     // why the last try failed
}

// OwnerLoginView is GET /tenants/{id}/owner-login.
type OwnerLoginView struct {
	Email       string     `json:"email"`
	PasswordSet bool       `json:"passwordSet"`
	LastLoginAt *time.Time `json:"lastLoginAt"`
	Mail        *OwnerMail `json:"mail"`
}

func waiting(status string) bool { return status == "pending" || status == "failed" }

const qWelcomeMail = `SELECT id, status, created_at, sent_at, next_retry_at, coalesce(last_error, '') FROM platform.email_outbox
	WHERE template = 'tenant_welcome' AND template_data->>'tenant_id' = $1 ORDER BY id DESC LIMIT 1`

// welcomeMail is the newest email with the owner's set-password link.
func welcomeMail(ctx context.Context, tx tenancy.PlatformTx, tenantID string) (int64, *OwnerMail, error) {
	var id int64
	var next time.Time
	m := OwnerMail{Kind: "invite"}
	err := tx.QueryRow(ctx, qWelcomeMail, tenantID).Scan(&id, &m.Status, &m.QueuedAt, &m.SentAt, &next, &m.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil
	}
	if waiting(m.Status) {
		m.NextTryAt = &next
	}
	return id, &m, err
}

func (s *Service) ownerAccess(ctx context.Context, id string) (OwnerAccess, error) {
	if !tenancy.ValidTenantID(id) {
		return OwnerAccess{}, apperr.NotFound()
	}
	if s.cfg.OwnerAccess == nil {
		return OwnerAccess{}, apperr.Unavailable()
	}
	return s.cfg.OwnerAccess(ctx, id)
}

// OwnerLogin returns the owner's sign-in state and the newest email.
func (s *Service) OwnerLogin(ctx context.Context, id string) (OwnerLoginView, error) {
	o, err := s.ownerAccess(ctx, id)
	if err != nil {
		return OwnerLoginView{}, err
	}
	v := OwnerLoginView{Email: o.Email, PasswordSet: o.PasswordSet, LastLoginAt: o.LastLoginAt}
	if err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		_, v.Mail, err = welcomeMail(ctx, tx, id)
		return err
	}); err != nil {
		return OwnerLoginView{}, err
	}
	if o.Reset != nil && (v.Mail == nil || o.Reset.QueuedAt.After(v.Mail.QueuedAt)) {
		v.Mail = o.Reset
	}
	return v, nil
}

// ResendOwnerLogin emails the owner a fresh link: to set the first password,
// or to reset it when one is set. The link goes only to the owner's own
// address; earlier links stop working. An email that is still waiting is
// sent now instead of a second one.
func (s *Service) ResendOwnerLogin(ctx context.Context, a Actor, id string, m Meta) (OwnerLoginView, error) {
	o, err := s.ownerAccess(ctx, id)
	if err != nil {
		return OwnerLoginView{}, err
	}
	if o.PasswordSet && s.cfg.SendOwnerReset == nil {
		return OwnerLoginView{}, apperr.Unavailable()
	}
	kind := "invite"
	if o.PasswordSet {
		kind = "reset"
	}
	err = s.rw(ctx, func(tx tenancy.PlatformTx) error {
		// The tenant's row lock makes two clicks at once take turns.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM platform.tenants WHERE id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		var again bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM platform.platform_audit_log
			WHERE target_tenant = $1 AND action = 'tenant.owner_login_resend' AND at > now() - $2::interval)`, id, ownerMailEvery).Scan(&again); err != nil {
			return err
		}
		mailID, last, err := welcomeMail(ctx, tx, id)
		if err != nil {
			return err
		}
		if again || (!o.PasswordSet && last != nil && (last.Status == "sending" || (last.SentAt != nil && s.now().Sub(*last.SentAt) < ownerMailEvery))) {
			e := apperr.RateLimited(apperr.CodeRateLimited, ownerMailEvery)
			e.Message = "An email was sent just now. Wait a minute, then try again."
			return e
		}
		switch {
		case o.PasswordSet: // queued below, in the shop's own outbox
		case last != nil && waiting(last.Status):
			if _, err := tx.Exec(ctx, `UPDATE platform.email_outbox SET next_retry_at = now() WHERE id = $1 AND status IN ('pending','failed')`, mailID); err != nil {
				return err
			}
		default:
			data, _ := json.Marshal(map[string]any{"tenant_id": id})
			if _, err := tx.Exec(ctx, `INSERT INTO platform.email_outbox (idempotency_key, kind, to_addr, to_name, template, template_data)
				VALUES ($1, 'platform_notice', $2, $3, 'tenant_welcome', $4::text::jsonb)`,
				"tenant:"+id+":welcome:"+security.NewToken(9), o.Email, o.Name, string(data)); err != nil {
				return err
			}
		}
		return writeAudit(ctx, tx, AuditEntry{ActorID: a.UserID, ActorEmail: a.Email, Action: "tenant.owner_login_resend", TargetTenant: id,
			After: map[string]any{"email": kind}, IP: m.IP, UserAgent: m.UserAgent, RequestID: m.RequestID})
	})
	if err != nil {
		return OwnerLoginView{}, err
	}
	if o.PasswordSet {
		if err := s.cfg.SendOwnerReset(ctx, id, m); err != nil {
			return OwnerLoginView{}, err
		}
	} else {
		s.mailQueued(ctx)
	}
	return s.OwnerLogin(ctx, id)
}

// mailQueued wakes the mail worker after a commit that queued platform mail.
func (s *Service) mailQueued(ctx context.Context) {
	if s.cfg.MailQueued != nil {
		s.cfg.MailQueued(context.WithoutCancel(ctx))
	}
}

func (h *HTTP) ownerLogin(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.OwnerLogin(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (h *HTTP) resendOwnerLogin(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ResendOwnerLogin(r.Context(), actorFrom(r.Context()), chi.URLParam(r, "id"), h.meta(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}
