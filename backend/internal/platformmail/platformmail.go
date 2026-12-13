// Package platformmail is the platform's own email login (partner codes,
// invites, password resets, billing notices). It starts with the server's
// environment (SMTP_*, MAIL_FROM_ADDRESS); a login saved on the console's
// Email settings page takes its place without a restart. The password is
// envelope-encrypted and never returned.
package platformmail

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/mailer"
	"github.com/tejas1112001/POS_inventory/backend/internal/secrets"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

const binding = "platform|smtp_password"

// Where the login in use comes from.
const (
	SourceConsole = "console" // saved on the Email settings page
	SourceServer  = "server"  // the server's environment
	SourceNone    = "none"
)

// Config wires the service.
type Config struct {
	Sessions *tenancy.Sessions
	Envelope *secrets.Envelope
	// Server is the environment's login (Host "": none). Its host may be
	// private (an internal relay), because only the operator can set it.
	Server     mailer.Server
	ServerFrom string
	// Guard refuses internal addresses for a login saved in the console.
	Guard        mailer.Guard
	RootCAs      *x509.CertPool
	MailDomain   string // EHLO and Message-ID domain
	PlatformName string
	// MailQueued wakes the mail worker (optional).
	MailQueued func(context.Context)
	Log        *slog.Logger
}

// Service reads and changes the login, and sends with it.
type Service struct{ cfg Config }

// New creates the service.
func New(c Config) *Service {
	if c.Log == nil {
		c.Log = slog.New(slog.DiscardHandler)
	}
	return &Service{cfg: c}
}

// saved is the platform.email_settings row.
type saved struct {
	host, username, from, updatedBy string
	port                            int
	sealed                          secrets.Sealed
	lastSuccessAt                   *time.Time
	updatedAt                       time.Time
}

func tlsFor(port int) mailer.TLSMode {
	if port == 465 {
		return mailer.TLSImplicit
	}
	return mailer.TLSStartTLS
}

func (s *Service) load(ctx context.Context) (*saved, error) {
	var r saved
	err := s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.PlatformTx) error {
		return tx.QueryRow(ctx, `SELECT host, port, username, password_ciphertext, password_dek_wrapped, key_id, from_email::text,
			last_success_at, updated_by, updated_at FROM platform.email_settings WHERE id = 1`).
			Scan(&r.host, &r.port, &r.username, &r.sealed.Ciphertext, &r.sealed.WrappedDEK, &r.sealed.KeyID, &r.from,
				&r.lastSuccessAt, &r.updatedBy, &r.updatedAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// login is a server, its sender address and how to reach it.
type login struct {
	server mailer.Server
	from   string
	source string
	guard  mailer.Guard
	roots  *x509.CertPool
}

// current returns the login in use; source is SourceNone when there is none.
func (s *Service) current(ctx context.Context) (login, error) {
	r, err := s.load(ctx)
	if err != nil {
		return login{}, &mailer.Error{Class: mailer.ErrTransient, Code: "settings", Detail: "the email settings could not be read"}
	}
	if r == nil {
		if s.cfg.Server.Host == "" {
			return login{source: SourceNone}, nil
		}
		return login{server: s.cfg.Server, from: s.cfg.ServerFrom, source: SourceServer, guard: mailer.Guard{AllowPrivate: true}}, nil
	}
	pw, err := s.cfg.Envelope.Open(r.sealed, binding)
	if err != nil {
		return login{}, &mailer.Error{Class: mailer.ErrAuth, Code: "password_unreadable", Detail: "the saved password cannot be read; save the email settings again"}
	}
	return s.consoleLogin(r.host, r.port, r.username, string(pw), r.from), nil
}

func (s *Service) consoleLogin(host string, port int, username, password, from string) login {
	return login{source: SourceConsole, from: from, guard: s.cfg.Guard, roots: s.cfg.RootCAs,
		server: mailer.Server{Host: host, Port: port, TLS: tlsFor(port), Username: username, Password: secrets.Secret(password)}}
}

func (s *Service) send(ctx context.Context, l login, timeout time.Duration, m mailer.Message) (string, error) {
	m.From.Email = l.from
	return mailer.NewSMTP(l.server, mailer.Options{Guard: l.guard, RootCAs: l.roots, HELO: s.cfg.MailDomain, SendTimeout: timeout}).Send(ctx, m)
}

// Ready reports whether any login is set (the worker keeps mail queued
// otherwise). A read error counts as ready: Send then reports it.
func (s *Service) Ready(ctx context.Context) bool {
	l, err := s.current(ctx)
	return err != nil || l.source != SourceNone
}

// Send implements mailer.Sender with the login in use now. The From
// address is the login's own.
func (s *Service) Send(ctx context.Context, m mailer.Message) (string, error) {
	l, err := s.current(ctx)
	if err != nil {
		return "", err
	}
	if l.source == SourceNone {
		return "", &mailer.Error{Class: mailer.ErrTransient, Code: "not_configured", Detail: "no email login is set"}
	}
	return s.send(ctx, l, 0, m)
}

// explain turns a send error into words for the console. field is the form
// field to correct ("": none in particular).
func explain(code, detail string) (field, msg string) {
	switch code {
	case "smtp_535", "smtp_534", "smtp_530", "smtp_538", "smtp_454":
		return "password", "The mail server refused this username or password. For Gmail, create a new app password; the normal Gmail password does not work."
	case "password_unreadable":
		return "password", "The saved password cannot be read. Enter it again."
	case "dns_not_found", "blocked_address":
		return "host", "This mail server was not found or is not allowed. Check the name."
	case "dns", "network", "timeout", "tls_verify", "tls_handshake", "starttls_unavailable", "auth_unsupported":
		return "host", "The mail server could not be reached safely (" + detail + "). Check the server and port."
	}
	if detail == "" {
		detail = code
	}
	return "", "The mail server did not accept the email: " + detail
}

func explainErr(err error) (code, field, msg string) {
	var me *mailer.Error
	if errors.As(err, &me) {
		field, msg = explain(me.Code, me.Detail)
		return me.Code, field, msg
	}
	return "invalid_message", "fromEmail", "The email could not be built from these settings."
}

func isGmail(host string) bool { return host == "smtp.gmail.com" || host == "smtp.googlemail.com" }

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || (r >= 0x7f && r < 0xa0) })
}
