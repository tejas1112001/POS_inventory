package platformmail

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/mailer"
	"github.com/tejas1112001/POS_inventory/backend/internal/platform"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

const (
	testTimeout  = 25 * time.Second
	testsPerHour = 20
)

// HTTP is the console API of the email settings (a platform.ConsoleModule).
type HTTP struct {
	svc  *Service
	meta func(*http.Request) platform.Meta
}

// NewHTTP creates the handlers; meta gives the request data for audit rows.
func NewHTTP(s *Service, meta func(*http.Request) platform.Meta) *HTTP {
	return &HTTP{svc: s, meta: meta}
}

// MountConsole implements platform.ConsoleModule: super_admin only, with
// step-up for anything that changes the login.
func (h *HTTP) MountConsole(r chi.Router, g platform.ConsoleGuard) {
	need := g.Need(platform.PermEmailManage)
	r.With(need).Get("/email-settings", h.get)
	r.With(need, g.StepUp).Put("/email-settings", h.put)
	r.With(need, g.StepUp).Delete("/email-settings", h.remove)
	r.With(need).Post("/email-settings/test", h.test)
	r.With(need).Post("/email-settings/resend", h.resend)
}

// Health tells whether the platform's email is going out.
type Health struct {
	Failing    bool       `json:"failing"`
	Waiting    int        `json:"waiting"` // will be tried again
	NotSent    int        `json:"notSent"` // given up in the last 7 days; resend tries them again
	LastSentAt *time.Time `json:"lastSentAt"`
	Problem    string     `json:"problem,omitempty"`
}

// View is GET /email-settings. The password is write-only.
type View struct {
	Source     string     `json:"source"`
	Host       string     `json:"host"`
	Port       int        `json:"port"`
	Username   string     `json:"username"`
	FromEmail  string     `json:"fromEmail"`
	UpdatedBy  string     `json:"updatedBy,omitempty"`
	UpdatedAt  *time.Time `json:"updatedAt"`
	ServerSet  bool       `json:"serverSet"` // the server file has a login to go back to
	LastTestOK *time.Time `json:"lastTestOkAt"`
	Health     Health     `json:"health"`
}

// The rows a mail login problem holds up, and those it gave up on.
const (
	heldClasses = `last_error_class IN ('auth','transient','quota') AND created_at > now() - interval '7 days'`
	qHealth     = `SELECT
		(SELECT count(*) FROM platform.email_outbox WHERE status IN ('pending','failed')),
		(SELECT count(*) FROM platform.email_outbox WHERE status = 'dead' AND ` + heldClasses + `),
		(SELECT max(sent_at) FROM platform.email_outbox)`
	// A problem counts while nothing has gone out since the newest
	// held-up email was written. One slow try is not a problem yet.
	qProblem = `SELECT coalesce(last_error, '') FROM platform.email_outbox
		WHERE status IN ('failed','dead') AND ` + heldClasses + ` AND (last_error_class = 'auth' OR attempts >= 3)
		  AND created_at > coalesce($1::timestamptz, '-infinity') ORDER BY id DESC LIMIT 1`
	qResend = `UPDATE platform.email_outbox SET status = 'pending', attempts = 0, next_retry_at = now()
		WHERE (status = 'failed' OR (status = 'dead' AND ` + heldClasses + `))`
)

func (s *Service) view(ctx context.Context) (View, error) {
	r, err := s.load(ctx)
	if err != nil {
		return View{}, err
	}
	v := View{Source: SourceNone, Port: 587, ServerSet: s.cfg.Server.Host != ""}
	switch {
	case r != nil:
		v.Source, v.Host, v.Port, v.Username, v.FromEmail = SourceConsole, r.host, r.port, r.username, r.from
		v.UpdatedBy, v.UpdatedAt, v.LastTestOK = r.updatedBy, &r.updatedAt, r.lastSuccessAt
	case v.ServerSet:
		v.Source, v.Host, v.Port, v.Username, v.FromEmail = SourceServer, s.cfg.Server.Host, s.cfg.Server.Port, s.cfg.Server.Username, s.cfg.ServerFrom
	}
	err = s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		if err := tx.QueryRow(ctx, qHealth).Scan(&v.Health.Waiting, &v.Health.NotSent, &v.Health.LastSentAt); err != nil {
			return err
		}
		since := v.Health.LastSentAt
		if v.LastTestOK != nil && (since == nil || v.LastTestOK.After(*since)) {
			since = v.LastTestOK
		}
		rows, err := tx.Query(ctx, qProblem, since)
		if err != nil {
			return err
		}
		defer rows.Close()
		if rows.Next() {
			var last string
			if err := rows.Scan(&last); err != nil {
				return err
			}
			code, detail, _ := strings.Cut(last, ": ")
			v.Health.Failing = true
			_, v.Health.Problem = explain(code, detail)
		}
		return rows.Err()
	})
	return v, err
}

func (h *HTTP) get(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.view(r.Context())
	respond(w, r, v, err)
}

type input struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Username  string `json:"username"`
	Password  string `json:"password"` // "": keep the saved one
	FromEmail string `json:"fromEmail"`
}

var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// clean validates the form. cur is the saved login (nil: none); its
// password is kept only for the same server and username, so it can never
// be sent to another server.
func (s *Service) clean(in *input, cur *saved) error {
	f := map[string]string{}
	in.Host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(in.Host)), ".")
	in.Username = strings.TrimSpace(in.Username)
	in.FromEmail = strings.TrimSpace(in.FromEmail)
	if len(in.Host) > 253 || !hostPattern.MatchString(in.Host) {
		f["host"] = "Enter a mail server name, for example smtp.gmail.com"
	}
	if in.Port != 465 && in.Port != 587 {
		f["port"] = "Use port 587 or 465."
	}
	if in.Username == "" || len(in.Username) > 254 || hasControl(in.Username) {
		f["username"] = "Enter the username, usually the full email address."
	}
	if !mailer.ValidEmail(in.FromEmail) {
		f["fromEmail"] = "Enter a valid email address."
	}
	if isGmail(in.Host) {
		// Google shows app passwords in groups of four letters.
		in.Password = strings.Join(strings.Fields(in.Password), "")
		// Gmail rewrites a From address that is not the signed-in mailbox.
		if f["fromEmail"] == "" && strings.Contains(in.Username, "@") && !strings.EqualFold(in.Username, in.FromEmail) {
			f["fromEmail"] = "With Gmail, the sender address must be the same as the username."
		}
	}
	switch {
	case len(in.Password) > 500 || hasControl(in.Password):
		f["password"] = "This password cannot be used."
	case in.Password != "":
	case cur == nil:
		f["password"] = "Enter the password."
	case cur.host != in.Host || cur.username != in.Username:
		f["password"] = "Enter the password again, because the mail server or username changed."
	default:
		pw, err := s.cfg.Envelope.Open(cur.sealed, binding)
		if err != nil {
			f["password"] = "The saved password cannot be read. Enter it again."
		}
		in.Password = string(pw)
	}
	if len(f) > 0 {
		return apperr.Validation(f)
	}
	return nil
}

// sendTest sends one email with l and audits it. The error is in words for
// the console.
func (s *Service) sendTest(ctx context.Context, a platform.Actor, m platform.Meta, l login, to string) error {
	var recent int
	if err := s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM platform.platform_audit_log WHERE action = 'platform_email.test' AND at > now() - interval '1 hour'`).Scan(&recent)
	}); err != nil {
		return err
	}
	if recent >= testsPerHour {
		return apperr.RateLimited(apperr.CodeRateLimited, time.Hour)
	}
	sctx, cancel := context.WithTimeout(ctx, testTimeout)
	_, sendErr := s.send(sctx, l, testTimeout, mailer.Message{
		From:      mailer.Address{Name: mailer.SanitizeName(s.cfg.PlatformName)},
		To:        []mailer.Address{{Email: to}},
		Subject:   "Test email from " + mailer.SanitizeName(s.cfg.PlatformName),
		TextBody:  "This is a test email. The email settings work, so codes, invites and password resets can be sent.\n",
		MessageID: "platform-test." + uuid.NewString() + "@" + s.cfg.MailDomain,
	})
	cancel()
	_, domain, _ := strings.Cut(to, "@")
	after := map[string]any{"ok": sendErr == nil, "host": l.server.Host, "to_domain": domain}
	var out error
	if sendErr != nil {
		code, field, msg := explainErr(sendErr)
		after["error_code"] = code
		if field == "" {
			field = "email"
		}
		out = apperr.Invalid(field, msg)
	}
	ctx = context.WithoutCancel(ctx)
	if err := s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		return platform.WriteAudit(ctx, tx, entry(a, m, "platform_email.test", nil, after))
	}); err != nil {
		return err
	}
	return out
}

func entry(a platform.Actor, m platform.Meta, action string, before, after map[string]any) platform.AuditEntry {
	return platform.AuditEntry{ActorID: a.UserID, ActorEmail: a.Email, Action: action, Target: "email_settings",
		Before: before, After: after, IP: m.IP, UserAgent: m.UserAgent, RequestID: m.RequestID}
}

func auditView(r *saved) map[string]any {
	if r == nil {
		return map[string]any{"source": SourceServer}
	}
	return map[string]any{"source": SourceConsole, "host": r.host, "port": r.port, "username": r.username, "from": r.from}
}

// put checks the login with a real email to the signed-in admin and saves
// it only when that went out, so a typing mistake never stops the mail.
func (h *HTTP) put(w http.ResponseWriter, r *http.Request) {
	var in input
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ctx, s := r.Context(), h.svc
	a, m := platform.ActorFrom(ctx), h.meta(r)
	cur, err := s.load(ctx)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	newPassword := strings.TrimSpace(in.Password) != ""
	if err := s.clean(&in, cur); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := s.sendTest(ctx, a, m, s.consoleLogin(in.Host, in.Port, in.Username, in.Password, in.FromEmail), a.Email); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	sealed, err := s.cfg.Envelope.Seal([]byte(in.Password), binding)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	next := &saved{host: in.Host, port: in.Port, username: in.Username, from: in.FromEmail}
	after := auditView(next)
	after["password_changed"] = newPassword
	err = s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO platform.email_settings (id, host, port, username, password_ciphertext, password_dek_wrapped, key_id,
				from_email, last_success_at, updated_by, updated_at)
			VALUES (1, $1, $2, $3, $4, $5, $6, $7, now(), $8, now())
			ON CONFLICT (id) DO UPDATE SET host = EXCLUDED.host, port = EXCLUDED.port, username = EXCLUDED.username,
				password_ciphertext = EXCLUDED.password_ciphertext, password_dek_wrapped = EXCLUDED.password_dek_wrapped,
				key_id = EXCLUDED.key_id, from_email = EXCLUDED.from_email, last_success_at = now(),
				updated_by = EXCLUDED.updated_by, updated_at = now()`,
			in.Host, in.Port, in.Username, sealed.Ciphertext, sealed.WrappedDEK, sealed.KeyID, in.FromEmail, a.Email); err != nil {
			return err
		}
		return platform.WriteAudit(ctx, tx, entry(a, m, "platform_email.updated", auditView(cur), after))
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.get(w, r)
}

// remove goes back to the login in the server's environment.
func (h *HTTP) remove(w http.ResponseWriter, r *http.Request) {
	ctx, s := r.Context(), h.svc
	cur, err := s.load(ctx)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if cur != nil {
		if s.cfg.Server.Host == "" {
			httpx.WriteError(w, r, apperr.Conflict(apperr.CodeInvalidState, "The server file has no email login to go back to."))
			return
		}
		err = s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
			if _, err := tx.Exec(ctx, `DELETE FROM platform.email_settings WHERE id = 1`); err != nil {
				return err
			}
			return platform.WriteAudit(ctx, tx, entry(platform.ActorFrom(ctx), h.meta(r), "platform_email.removed", auditView(cur), auditView(nil)))
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	h.get(w, r)
}

// test sends an email with the login in use ("to" empty: to yourself).
func (h *HTTP) test(w http.ResponseWriter, r *http.Request) {
	var in struct {
		To string `json:"to"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ctx, s := r.Context(), h.svc
	a := platform.ActorFrom(ctx)
	to := strings.TrimSpace(in.To)
	if to == "" {
		to = a.Email
	}
	if !mailer.ValidEmail(to) {
		httpx.WriteError(w, r, apperr.Invalid("to", "Enter a valid email address."))
		return
	}
	l, err := s.current(ctx)
	if err != nil {
		_, _, msg := explainErr(err)
		httpx.WriteError(w, r, apperr.Invalid("email", msg))
		return
	}
	if l.source == SourceNone {
		httpx.WriteError(w, r, apperr.Conflict(apperr.CodeInvalidState, "Save an email login first."))
		return
	}
	if err := s.sendTest(ctx, a, h.meta(r), l, to); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if l.source == SourceConsole {
		if err := s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
			_, err := tx.Exec(ctx, `UPDATE platform.email_settings SET last_success_at = now() WHERE id = 1`)
			return err
		}); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"to": to})
}

// resend tries the held-up emails now, including those given up in the
// last 7 days. Expired codes and links are not sent: the worker drops them.
func (h *HTTP) resend(w http.ResponseWriter, r *http.Request) {
	ctx, s := r.Context(), h.svc
	var n int64
	err := s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		tag, err := tx.Exec(ctx, qResend)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return platform.WriteAudit(ctx, tx, entry(platform.ActorFrom(ctx), h.meta(r), "platform_email.resend", nil, map[string]any{"emails": n}))
	})
	if err == nil && s.cfg.MailQueued != nil {
		s.cfg.MailQueued(ctx)
	}
	respond(w, r, map[string]int64{"emails": n}, err)
}

func respond(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}
