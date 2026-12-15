package partners

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/mailtmpl"
	"github.com/tejas1112001/POS_inventory/backend/internal/security"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Policy values.
const (
	DefaultSessionMax  = 7 * 24 * time.Hour
	DefaultIdleTimeout = 24 * time.Hour
	SetupLinkTTL       = 7 * 24 * time.Hour
	ResetLinkTTL       = time.Hour
	LockoutAfter       = 10
	LockoutFor         = 15 * time.Minute
	MaxLeadsPerDay     = 50
	lastSeenEvery      = time.Minute
)

// Email templates handled by the mail worker (internal/worker).
const (
	// LinkTemplate emails a set-password or reset link; the worker issues
	// the token at send time, so no clear token is ever stored.
	LinkTemplate = "partner_link"
	// NoticeTemplate is a short notice to an applicant or partner.
	NoticeTemplate = "partner_notice"
)

// Config holds the service settings.
type Config struct {
	Sessions *tenancy.Sessions
	Hasher   *security.Hasher
	// BaseDomain, PublicScheme and PublicPort build referral and
	// set-password links on the main address.
	BaseDomain, PublicScheme, PublicPort string
	PlatformName                         string
	// InboxEmail gets a notice for each new application (empty: none).
	InboxEmail  string
	SessionMax  time.Duration
	IdleTimeout time.Duration
	// MailQueued runs after an email row commits so it goes out before the
	// next sweep. Optional.
	MailQueued func(context.Context)
	Log        *slog.Logger
	Now        func() time.Time
}

// Service implements the partner program.
type Service struct {
	cfg Config

	dummyOnce sync.Once
	dummy     string // hash compared when the email is unknown (same timing)
}

// NewService creates the service.
func NewService(c Config) *Service {
	if c.PublicScheme == "" {
		c.PublicScheme = "https"
	}
	if c.SessionMax <= 0 {
		c.SessionMax = DefaultSessionMax
	}
	if c.IdleTimeout <= 0 {
		c.IdleTimeout = DefaultIdleTimeout
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Log == nil {
		c.Log = slog.New(slog.DiscardHandler)
	}
	if c.PlatformName == "" {
		c.PlatformName = "MintoBill"
	}
	return &Service{cfg: c}
}

func (s *Service) now() time.Time { return s.cfg.Now() }

func (s *Service) rw(ctx context.Context, fn func(tenancy.PlatformTx) error) error {
	return s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, fn)
}

func (s *Service) ro(ctx context.Context, fn func(tenancy.PlatformTx) error) error {
	return s.cfg.Sessions.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadOnly}, fn)
}

func (s *Service) origin() string {
	return httpx.OriginURL(s.cfg.PublicScheme, s.cfg.BaseDomain, s.cfg.PublicPort)
}

// ReferralLink is the partner's link to the website.
func (s *Service) ReferralLink(code string) string { return s.origin() + "/?ref=" + code }

// LinkURL is the page that sets a password with token.
func LinkURL(scheme, baseDomain, port, token string) string {
	return httpx.OriginURL(scheme, baseDomain, port) + "/partners/set-password#token=" + token
}

func (s *Service) mailQueued(ctx context.Context) {
	if s.cfg.MailQueued != nil {
		s.cfg.MailQueued(ctx)
	}
}

// Meta is request metadata.
type Meta struct {
	IP        netip.Addr
	UserAgent string
	RequestID string
}

// queueMail adds a platform email row (sent by the mail worker).
func queueMail(ctx context.Context, tx tenancy.PlatformTx, key, to, toName, template string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.email_outbox (idempotency_key, kind, to_addr, to_name, template, template_data)
		VALUES ($1, 'platform_notice', $2, NULLIF($3, ''), $4, $5::text::jsonb) ON CONFLICT (idempotency_key) DO NOTHING`,
		key, to, toName, template, string(b))
	return err
}

// LinkMail is the data of a LinkTemplate row.
type LinkMail struct {
	PartnerID int64     `json:"partnerId"`
	Purpose   string    `json:"purpose"` // setup or reset
	ExpiresAt time.Time `json:"expiresAt"`
}

// NoticeMail is the data of a NoticeTemplate row.
type NoticeMail struct {
	Name    string   `json:"name"`
	Heading string   `json:"heading"`
	Lines   []string `json:"lines"`
}

func (s *Service) queueLink(ctx context.Context, tx tenancy.PlatformTx, partnerID int64, email, name, purpose string, expires time.Time) error {
	return queueMail(ctx, tx, fmt.Sprintf("partner-%s:%d:%s", purpose, partnerID, security.NewToken(9)), email, name, LinkTemplate,
		LinkMail{PartnerID: partnerID, Purpose: purpose, ExpiresAt: expires})
}

// IssueToken stores a new one-time token for a partner and returns it.
// The mail worker calls it when it sends a link (via "email").
func IssueToken(ctx context.Context, tx tenancy.PlatformTx, partnerID int64, purpose, via string, expires time.Time) (string, error) {
	tok := security.NewToken(32)
	_, err := tx.Exec(ctx, `INSERT INTO platform.partner_tokens (partner_id, purpose, via, token_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, partnerID, purpose, via, security.HashToken(tok), expires)
	return tok, err
}

// ---------------------------------------------------------------- apply

// Application is the public registration form.
type Application struct {
	Name        string   `json:"name"`
	Phone       string   `json:"phone"`
	Email       string   `json:"email"`
	City        string   `json:"city"`
	State       string   `json:"state"`
	PartnerType string   `json:"partnerType"`
	Experience  string   `json:"experience"`
	Company     string   `json:"company"`
	Categories  []string `json:"categories"`
	SocialURL   string   `json:"socialUrl"`
	Approach    string   `json:"approach"`
}

func (a *Application) validate() error {
	f := map[string]string{}
	var ok bool
	if a.Name, ok = cleanLine(a.Name, 2, 120); !ok {
		f["name"] = "Enter your full name (2 to 120 characters)."
	}
	if a.Phone, ok = NormalizeMobile(a.Phone); !ok {
		f["phone"] = "Enter a 10-digit mobile number, like 98xxxxxxxx."
	}
	if a.Email, ok = cleanEmail(a.Email); !ok {
		f["email"] = "Enter an email address, like name@example.com."
	}
	if a.City, ok = cleanLine(a.City, 2, 80); !ok {
		f["city"] = "Enter your city."
	}
	if a.State, ok = cleanLine(a.State, 2, 60); !ok {
		f["state"] = "Choose your state."
	}
	if !slices.Contains(PartnerTypes, a.PartnerType) {
		f["partnerType"] = "Choose the kind of partner you are."
	}
	if !slices.Contains(ExperienceLevels, a.Experience) {
		f["experience"] = "Choose your marketing experience."
	}
	if a.Company, ok = cleanLine(a.Company, 0, 120); !ok {
		f["company"] = "Use up to 120 characters."
	}
	if a.Categories, ok = cleanCategories(a.Categories); !ok {
		f["categories"] = "Choose at least one type of business you can reach."
	}
	if a.SocialURL, ok = cleanURL(a.SocialURL); !ok {
		f["socialUrl"] = "Enter a web address, like https://instagram.com/yourname."
	}
	// The website no longer asks this; the column still needs an answer.
	if a.Approach, ok = cleanText(a.Approach, 0, 2000); !ok {
		f["approach"] = "Use up to 2,000 characters."
	} else if len(a.Approach) < 10 {
		a.Approach = approachNotAsked
	}
	return apperr.Fields(f)
}

// approachNotAsked is stored (and shown in the console) when the website
// sent no answer.
const approachNotAsked = "Not asked on the form."

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Apply stores a new application as pending and emails the applicant (and
// the platform inbox). proof is the code from RequestEmailCode.
func (s *Service) Apply(ctx context.Context, in Application, proof EmailProof) error {
	if err := in.validate(); err != nil {
		return err
	}
	var ok bool
	if proof.Code, ok = cleanEmailCode(proof.Code); !ok {
		return apperr.Invalid("code", "Enter the 6-digit code from the email.")
	}
	var refused error
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		var err error
		if refused, err = s.useEmailCode(ctx, tx, in.Email, proof); err != nil || refused != nil {
			return err // a refusal commits, so the try counts
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO platform.partners
			(name, phone, email, city, state, partner_type, experience, company, categories, social_url, approach, email_verified_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now()) RETURNING id`,
			in.Name, in.Phone, in.Email, in.City, in.State, in.PartnerType, in.Experience,
			nullIfEmpty(in.Company), in.Categories, nullIfEmpty(in.SocialURL), in.Approach).Scan(&id); err != nil {
			return err
		}
		if err := queueMail(ctx, tx, fmt.Sprintf("partner-applied:%d", id), in.Email, in.Name, NoticeTemplate, NoticeMail{
			Name: in.Name, Heading: "We received your partner application",
			Lines: []string{
				"Thank you for applying to the " + s.cfg.PlatformName + " partner program.",
				"Our team reviews every application, usually within 2 working days. We may call you on " + in.Phone + " to know you better.",
				"Once you are approved, you get an email with a link to set your password and open your partner dashboard.",
			},
		}); err != nil {
			return err
		}
		if s.cfg.InboxEmail != "" {
			return queueMail(ctx, tx, fmt.Sprintf("partner-applied-inbox:%d", id), s.cfg.InboxEmail, "", mailtmpl.OpsAlertTemplate, NoticeMail{
				Heading: "New partner application",
				Lines: []string{
					"Name: " + in.Name + " (" + in.City + ", " + in.State + ")",
					"Type: " + in.PartnerType + ", experience: " + in.Experience,
					"Review it in the console: Partners, Applications.",
				},
			})
		}
		return nil
	})
	if isUnique(err, "") {
		return errAlreadyApplied()
	}
	if err != nil {
		return err
	}
	if refused != nil {
		return refused
	}
	s.mailQueued(ctx)
	return nil
}

// ---------------------------------------------------------------- sign-in

// Principal is the signed-in partner of a portal request.
type Principal struct {
	PartnerID int64
	SessionID int64
}

func errInvalidCredentials() error {
	return apperr.Unauthenticated(apperr.CodeInvalidCredentials, "Invalid email or password")
}

func errNotSignedIn() error {
	return apperr.Unauthenticated(apperr.CodeUnauthenticated, "Please sign in again")
}

func (s *Service) dummyHash(ctx context.Context) string {
	s.dummyOnce.Do(func() {
		h, err := s.cfg.Hasher.Hash(ctx, security.NewToken(16))
		if err == nil {
			s.dummy = h
		}
	})
	return s.dummy
}

// newSession starts a portal session and returns its cookie value.
func (s *Service) newSession(ctx context.Context, tx tenancy.PlatformTx, partnerID int64, m Meta) (string, error) {
	tok := security.NewToken(32)
	var ip *string
	if m.IP.IsValid() {
		v := m.IP.String()
		ip = &v
	}
	ua := m.UserAgent
	if len(ua) > 400 {
		ua = ua[:400]
	}
	_, err := tx.Exec(ctx, `INSERT INTO platform.partner_sessions (partner_id, token_hash, expires_at, ip, user_agent)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''))`, partnerID, security.HashToken(tok), s.now().Add(s.cfg.SessionMax), ip, ua)
	return tok, err
}

// Login checks the email and password of an approved partner and starts a
// session. After LockoutAfter wrong passwords the account is locked for
// LockoutFor.
func (s *Service) Login(ctx context.Context, email, password string, m Meta) (string, error) {
	email, _ = cleanEmail(email)
	if email == "" || password == "" || len(password) > 256 {
		return "", errInvalidCredentials()
	}
	var (
		id                   int64
		status               string
		hash                 *string
		failed               int
		lockedUntil          *time.Time
		token                string
		wrong, locked, found bool
	)
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		err := tx.QueryRow(ctx, `SELECT id, status, password_hash, failed_logins, locked_until FROM platform.partners
			WHERE email = $1 AND status IN ('approved','suspended') FOR UPDATE`, email).Scan(&id, &status, &hash, &failed, &lockedUntil)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		if lockedUntil != nil && lockedUntil.After(s.now()) {
			locked = true
			return nil
		}
		phc := s.dummyHash(ctx)
		if hash != nil {
			phc = *hash
		}
		if s.cfg.Hasher.Verify(ctx, password, phc) != nil || hash == nil {
			wrong = true
			failed++
			var until *time.Time
			if failed >= LockoutAfter {
				t := s.now().Add(LockoutFor)
				until, failed = &t, 0
			}
			_, err := tx.Exec(ctx, `UPDATE platform.partners SET failed_logins = $2, locked_until = $3 WHERE id = $1`, id, failed, until)
			return err
		}
		if status != StatusApproved {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partners SET failed_logins = 0, locked_until = NULL, last_login_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		token, err = s.newSession(ctx, tx, id, m)
		return err
	})
	switch {
	case err != nil:
		return "", err
	case !found:
		_ = s.cfg.Hasher.Verify(ctx, password, s.dummyHash(ctx)) // same timing as a known email
		return "", errInvalidCredentials()
	case locked:
		return "", apperr.RateLimited(apperr.CodeAccountLocked, time.Until(*lockedUntil))
	case wrong:
		return "", errInvalidCredentials()
	case token == "":
		return "", apperr.Forbidden(apperr.CodeForbidden, "Your partner account is paused. Please contact the "+s.cfg.PlatformName+" team.")
	}
	return token, nil
}

// Authenticate resolves a session cookie. Sessions end after SessionMax,
// after IdleTimeout without use, on sign-out, on a password change, and
// when the partner is no longer approved.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if token == "" || len(token) > 200 {
		return Principal{}, errNotSignedIn()
	}
	var (
		p                 Principal
		lastSeen, expires time.Time
		status            string
	)
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		return tx.QueryRow(ctx, `SELECT s.id, s.partner_id, s.last_seen_at, s.expires_at, p.status
			FROM platform.partner_sessions s JOIN platform.partners p ON p.id = s.partner_id
			WHERE s.token_hash = $1 AND s.revoked_at IS NULL`, security.HashToken(token)).Scan(&p.SessionID, &p.PartnerID, &lastSeen, &expires, &status)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, errNotSignedIn()
	}
	if err != nil {
		return Principal{}, err
	}
	now := s.now()
	if !now.Before(expires) || !now.Before(lastSeen.Add(s.cfg.IdleTimeout)) || status != StatusApproved {
		return Principal{}, errNotSignedIn()
	}
	if now.Sub(lastSeen) > lastSeenEvery {
		if err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
			_, err := tx.Exec(ctx, `UPDATE platform.partner_sessions SET last_seen_at = $2 WHERE id = $1`, p.SessionID, now)
			return err
		}); err != nil {
			s.cfg.Log.WarnContext(ctx, "partner session last_seen not saved", slog.Any("err", err))
		}
	}
	return p, nil
}

// Logout ends the session of token (no error when it is unknown).
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" || len(token) > 200 {
		return nil
	}
	return s.rw(ctx, func(tx tenancy.PlatformTx) error {
		_, err := tx.Exec(ctx, `UPDATE platform.partner_sessions SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, security.HashToken(token))
		return err
	})
}

// SetPassword uses a one-time link to set the password, ends the partner's
// other sessions and starts a new one.
func (s *Service) SetPassword(ctx context.Context, token, password string, m Meta) (string, error) {
	if token == "" || len(token) > 200 {
		return "", apperr.Invalid("token", "This link is not valid. Ask for a new one.")
	}
	var session string
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		var (
			tokID, pid  int64
			email, name string
		)
		err := tx.QueryRow(ctx, `SELECT t.id, p.id, p.email, p.name FROM platform.partner_tokens t
			JOIN platform.partners p ON p.id = t.partner_id
			WHERE t.token_hash = $1 AND t.used_at IS NULL AND t.revoked_at IS NULL AND t.expires_at > $2 AND p.status = 'approved'
			FOR UPDATE OF t, p`, security.HashToken(token), s.now()).Scan(&tokID, &pid, &email, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Invalid("token", "This link has expired or was already used. Ask for a new one.")
		}
		if err != nil {
			return err
		}
		if err := security.CheckPassword(password, MinPasswordLen, email, name); err != nil {
			return apperr.Invalid("password", err.Error())
		}
		hash, err := s.cfg.Hasher.Hash(ctx, password)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partners SET password_hash = $2, password_changed_at = now(), failed_logins = 0,
			locked_until = NULL, updated_at = now() WHERE id = $1`, pid, hash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partner_tokens SET used_at = CASE WHEN id = $2 THEN now() ELSE used_at END,
			revoked_at = CASE WHEN id = $2 THEN revoked_at ELSE now() END
			WHERE partner_id = $1 AND used_at IS NULL AND revoked_at IS NULL`, pid, tokID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partner_sessions SET revoked_at = now() WHERE partner_id = $1 AND revoked_at IS NULL`, pid); err != nil {
			return err
		}
		session, err = s.newSession(ctx, tx, pid, m)
		return err
	})
	return session, err
}

// ForgotPassword emails a reset link when email belongs to an approved
// partner. The caller always answers the same way.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	email, ok := cleanEmail(email)
	if !ok {
		return nil
	}
	queued := false
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		var (
			id   int64
			name string
		)
		err := tx.QueryRow(ctx, `SELECT id, name FROM platform.partners WHERE email = $1 AND status = 'approved'`, email).Scan(&id, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// At most 3 reset emails an hour per partner.
		var recent int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM platform.email_outbox WHERE template = 'partner_link' AND to_addr = $1
			AND created_at > now() - interval '1 hour'`, email).Scan(&recent); err != nil {
			return err
		}
		if recent >= 3 {
			return nil
		}
		queued = true
		return s.queueLink(ctx, tx, id, email, name, "reset", s.now().Add(ResetLinkTTL))
	})
	if err == nil && queued {
		s.mailQueued(ctx)
	}
	return err
}

// ---------------------------------------------------------------- portal

// Profile is the signed-in partner.
type Profile struct {
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	Phone        string     `json:"phone"`
	City         string     `json:"city"`
	State        string     `json:"state"`
	Company      *string    `json:"company"`
	Categories   []string   `json:"categories"`
	ReferralLink string     `json:"referralLink"`
	ApprovedAt   *time.Time `json:"approvedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// Me returns the partner's profile.
func (s *Service) Me(ctx context.Context, p Principal) (Profile, error) {
	var out Profile
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		return tx.QueryRow(ctx, `SELECT code, name, email, phone, city, state, company, categories, reviewed_at, created_at
			FROM platform.partners WHERE id = $1`, p.PartnerID).Scan(&out.Code, &out.Name, &out.Email, &out.Phone, &out.City,
			&out.State, &out.Company, &out.Categories, &out.ApprovedAt, &out.CreatedAt)
	})
	if err != nil {
		return out, err
	}
	out.ReferralLink = s.ReferralLink(out.Code)
	return out, nil
}

// Money totals in paise.
type Money struct {
	Earned     int64 `json:"earned"`   // every commission not cancelled
	Pending    int64 `json:"pending"`  // waiting for a check
	OnHold     int64 `json:"onHold"`   // pending and still in the refund hold
	Approved   int64 `json:"approved"` // checked, waiting for payout
	Paid       int64 `json:"paid"`
	Deductions int64 `json:"deductions"` // refunds of paid commissions, taken from the next payout
}

// TierStatus is where a partner stands on a tiered rule.
type TierStatus struct {
	Name      string `json:"name"`
	PercentBP int    `json:"percentBp"`
	Next      *Tier  `json:"next"`   // nil at the top tier
	ToNext    int    `json:"toNext"` // successful customers still needed for Next
}

func tierStatus(r *Rule, customers int) *TierStatus {
	if r == nil {
		return nil
	}
	t := r.TierFor(customers)
	if t == nil {
		return nil
	}
	out := &TierStatus{Name: t.Name, PercentBP: t.PercentBP, Next: r.NextTier(customers)}
	if out.Next != nil {
		out.ToNext = out.Next.MinCustomers - customers
	}
	return out
}

// MonthRow is one month of a performance report.
type MonthRow struct {
	Month     string `json:"month"` // YYYY-MM
	Leads     int    `json:"leads"`
	Converted int    `json:"converted"`
	Earned    int64  `json:"earned"`
}

// Dashboard is the partner's summary.
type Dashboard struct {
	Leads     int        `json:"leads"`
	Open      int        `json:"open"`
	Demos     int        `json:"demos"`
	Trials    int        `json:"trials"`
	Converted int        `json:"converted"`
	Lost      int        `json:"lost"`
	Money     Money      `json:"money"`
	Currency  string     `json:"currency"`
	Months    []MonthRow `json:"months"`
	Rule      *Rule      `json:"rule"` // the rule that applies now; nil: not set yet
	// Customers are the partner's successful customers now: referred shops
	// with a paid, not fully refunded commission past its hold.
	Customers int         `json:"customers"`
	Tier      *TierStatus `json:"tier"` // nil without a tiered rule
	MinPayout int64       `json:"minPayout"`
	LeadDays  int         `json:"leadDays"` // the referral tracking period
}

const qLeadCounts = `SELECT count(*),
	count(*) FILTER (WHERE status IN ('new','contacted','demo_scheduled','demo_done','trial')),
	count(*) FILTER (WHERE status IN ('demo_scheduled','demo_done')),
	count(*) FILTER (WHERE status = 'trial'),
	count(*) FILTER (WHERE status = 'subscribed'),
	count(*) FILTER (WHERE status IN ('lost','rejected','expired'))
	FROM platform.partner_leads WHERE partner_id = $1`

// qMoney: $1 the partner, $2 now.
const qMoney = `SELECT
	coalesce(sum(amount_minor) FILTER (WHERE status <> 'cancelled'), 0),
	coalesce(sum(amount_minor) FILTER (WHERE status = 'pending'), 0),
	coalesce(sum(amount_minor) FILTER (WHERE status = 'pending' AND hold_until > $2), 0),
	coalesce(sum(amount_minor) FILTER (WHERE status = 'approved'), 0),
	coalesce(sum(amount_minor) FILTER (WHERE status = 'paid'), 0),
	(SELECT coalesce(sum(amount_minor), 0) FROM platform.partner_adjustments WHERE partner_id = $1 AND payout_id IS NULL)
	FROM platform.partner_commissions WHERE partner_id = $1`

func scanMoney(row pgx.Row, m *Money) error {
	return row.Scan(&m.Earned, &m.Pending, &m.OnHold, &m.Approved, &m.Paid, &m.Deductions)
}

// qMonths: the last 6 months (this one included) of leads, conversions
// (leads that reached subscribed, by the month they were created) and
// commissions earned.
const qMonths = `WITH m AS (
	SELECT generate_series(date_trunc('month', $2::timestamptz) - interval '5 months', date_trunc('month', $2::timestamptz), interval '1 month') AS month)
	SELECT to_char(m.month, 'YYYY-MM'),
	  (SELECT count(*) FROM platform.partner_leads l WHERE l.partner_id = $1 AND date_trunc('month', l.created_at) = m.month),
	  (SELECT count(*) FROM platform.partner_leads l WHERE l.partner_id = $1 AND l.status = 'subscribed' AND date_trunc('month', l.created_at) = m.month),
	  (SELECT coalesce(sum(c.amount_minor), 0) FROM platform.partner_commissions c WHERE c.partner_id = $1 AND c.status <> 'cancelled'
	     AND date_trunc('month', c.created_at) = m.month)
	FROM m ORDER BY m.month`

func scanMonths(rows pgx.Rows) ([]MonthRow, error) {
	out := []MonthRow{}
	for rows.Next() {
		var r MonthRow
		if err := rows.Scan(&r.Month, &r.Leads, &r.Converted, &r.Earned); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Dashboard returns the partner's numbers.
func (s *Service) Dashboard(ctx context.Context, p Principal) (Dashboard, error) {
	out := Dashboard{Currency: "INR", MinPayout: MinPayoutMinor, LeadDays: int(LeadWindow / (24 * time.Hour))}
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		if err := tx.QueryRow(ctx, qLeadCounts, p.PartnerID).Scan(&out.Leads, &out.Open, &out.Demos, &out.Trials, &out.Converted, &out.Lost); err != nil {
			return err
		}
		if err := scanMoney(tx.QueryRow(ctx, qMoney, p.PartnerID, s.now()), &out.Money); err != nil {
			return err
		}
		var err error
		if out.Customers, err = customersAt(ctx, tx, p.PartnerID, s.now()); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, qMonths, p.PartnerID, s.now())
		if err != nil {
			return err
		}
		defer rows.Close()
		if out.Months, err = scanMonths(rows); err != nil {
			return err
		}
		rows.Close()
		r, err := ruleFor(ctx, tx, p.PartnerID)
		if err != nil {
			return err
		}
		out.Rule, out.Tier = r, tierStatus(r, out.Customers)
		return nil
	})
	return out, err
}

// LeadInput is a business referred by a partner.
type LeadInput struct {
	BusinessName string `json:"businessName"`
	OwnerName    string `json:"ownerName"`
	Phone        string `json:"phone"`
	Email        string `json:"email"`
	City         string `json:"city"`
	Category     string `json:"category"`
	Outlets      int    `json:"outlets"`
	Demo         string `json:"demo"`
	Notes        string `json:"notes"`
}

func (in *LeadInput) validate() error {
	f := map[string]string{}
	var ok bool
	if in.BusinessName, ok = cleanLine(in.BusinessName, 2, 120); !ok {
		f["businessName"] = "Enter the business name (2 to 120 characters)."
	}
	if in.OwnerName, ok = cleanLine(in.OwnerName, 2, 120); !ok {
		f["ownerName"] = "Enter the owner's name."
	}
	if in.Phone, ok = NormalizeMobile(in.Phone); !ok {
		f["phone"] = "Enter the owner's 10-digit mobile number."
	}
	if strings.TrimSpace(in.Email) != "" {
		if in.Email, ok = cleanEmail(in.Email); !ok {
			f["email"] = "Enter an email address, like name@example.com, or leave it empty."
		}
	} else {
		in.Email = ""
	}
	if in.City, ok = cleanLine(in.City, 2, 80); !ok {
		f["city"] = "Enter the city."
	}
	if !slices.Contains(Categories, in.Category) {
		f["category"] = "Choose the type of business."
	}
	if in.Outlets < 1 || in.Outlets > 500 {
		f["outlets"] = "Enter the number of outlets (1 to 500)."
	}
	if !slices.Contains(DemoChoices, in.Demo) {
		f["demo"] = "Tell us if they would like a demo."
	}
	if in.Notes, ok = cleanText(in.Notes, 0, 1000); !ok {
		f["notes"] = "Use up to 1,000 characters."
	}
	return apperr.Fields(f)
}

// partnerContact reports whether a mobile number or email belongs to a
// partner (any account or application not rejected), and whether it is
// partnerID's own.
func partnerContact(ctx context.Context, tx tenancy.PlatformTx, partnerID int64, phone, email string) (own, anyPartner bool, err error) {
	err = tx.QueryRow(ctx, `SELECT coalesce(bool_or(id = $1), false), count(*) > 0 FROM platform.partners
		WHERE status <> 'rejected' AND (phone = $2 OR ($3 <> '' AND email = $3::text::extensions.citext))`, partnerID, phone, email).Scan(&own, &anyPartner)
	return own, anyPartner, err
}

func errOwnBusiness() error {
	return apperr.Conflict(apperr.CodeInvalidState, "You cannot refer your own business. Refer other shop owners you know.")
}

func errDuplicateLead() error {
	return apperr.Conflict(apperr.CodeConflict, "This business has already been referred, so it cannot be added again. If you think this is a mistake, contact the partner team.")
}

// CreateLead adds a lead for the partner. A mobile number or email that is
// already an open lead (of any partner) is refused.
func (s *Service) CreateLead(ctx context.Context, p Principal, in LeadInput) (Lead, error) {
	if err := in.validate(); err != nil {
		return Lead{}, err
	}
	var out Lead
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		var today int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM platform.partner_leads WHERE partner_id = $1 AND created_at > now() - interval '1 day'`,
			p.PartnerID).Scan(&today); err != nil {
			return err
		}
		if today >= MaxLeadsPerDay {
			return apperr.Conflict(apperr.CodeInvalidState, fmt.Sprintf("You can add up to %d businesses a day. Please continue tomorrow.", MaxLeadsPerDay))
		}
		own, anyPartner, err := partnerContact(ctx, tx, p.PartnerID, in.Phone, in.Email)
		if err != nil {
			return err
		}
		if own {
			return errOwnBusiness()
		}
		if anyPartner {
			// Another partner's own number: answered like any business
			// already referred, so it does not reveal who is a partner.
			return errDuplicateLead()
		}
		var id int64
		if err = tx.QueryRow(ctx, `INSERT INTO platform.partner_leads
			(partner_id, source, business_name, owner_name, phone, email, city, category, outlets, demo, notes)
			VALUES ($1, 'form', $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, NULLIF($10, '')) RETURNING id`,
			p.PartnerID, in.BusinessName, in.OwnerName, in.Phone, in.Email, in.City, in.Category, in.Outlets, in.Demo, in.Notes).Scan(&id); err != nil {
			return err
		}
		out, err = scanLead(tx.QueryRow(ctx, qLeads+` WHERE l.id = $1`, id))
		return err
	})
	if isUnique(err, "") {
		return Lead{}, errDuplicateLead()
	}
	return out, err
}

// Referral is a demo request that came through a partner's referral link.
type Referral struct {
	Code, Name, Business, Phone, Email, Message string
}

// RecordReferral stores a website demo request as a lead of the partner
// whose code it carries. It reports whether a lead was added: an unknown
// or inactive code, a number that is not an Indian mobile, a business that
// is already an open lead, or a partner's own number or email adds nothing.
func (s *Service) RecordReferral(ctx context.Context, r Referral) (bool, error) {
	if !ValidCode(r.Code) {
		return false, nil
	}
	phone, ok := NormalizeMobile(r.Phone)
	if !ok {
		return false, nil
	}
	name, _ := cleanLine(r.Name, 0, 120)
	business, _ := cleanLine(r.Business, 0, 120)
	if business == "" {
		business = name
	}
	if name == "" || business == "" {
		return false, nil
	}
	email, ok := cleanEmail(r.Email)
	if !ok {
		email = ""
	}
	notes, ok := cleanText(r.Message, 0, 1000)
	if !ok {
		notes = ""
	}
	city := ""
	for _, line := range strings.Split(notes, "\n") {
		if v, ok := strings.CutPrefix(line, "City: "); ok {
			city, _ = cleanLine(v, 0, 80)
		}
	}
	added := false
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		var pid int64
		err := tx.QueryRow(ctx, `SELECT id FROM platform.partners WHERE code = $1 AND status = 'approved'`, r.Code).Scan(&pid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// A partner's own number or email is never a referral.
		if _, anyPartner, err := partnerContact(ctx, tx, pid, phone, email); err != nil || anyPartner {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO platform.partner_leads (partner_id, source, business_name, owner_name, phone, email, city, demo, notes)
			VALUES ($1, 'link', $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), 'yes', NULLIF($7, '')) ON CONFLICT DO NOTHING`,
			pid, business, name, phone, email, city, notes)
		added = err == nil && tag.RowsAffected() == 1
		return err
	})
	return added, err
}

// Lead is a referred business as the partner sees it.
type Lead struct {
	ID           int64      `json:"id"`
	Source       string     `json:"source"`
	BusinessName string     `json:"businessName"`
	OwnerName    string     `json:"ownerName"`
	Phone        string     `json:"phone"`
	Email        *string    `json:"email"`
	City         *string    `json:"city"`
	Category     *string    `json:"category"`
	Outlets      *int       `json:"outlets"`
	Demo         string     `json:"demo"`
	Notes        *string    `json:"notes"`
	Status       string     `json:"status"`
	StatusNote   *string    `json:"statusNote"`
	DemoAt       *time.Time `json:"demoAt"`
	ShopStatus   *string    `json:"shopStatus"` // the linked shop's status (trialing, active, ...)
	Earned       int64      `json:"earned"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

const qLeads = `SELECT l.id, l.source, l.business_name, l.owner_name, l.phone, l.email, l.city, l.category, l.outlets, l.demo,
	l.notes, l.status, l.status_note, l.demo_at, t.status,
	(SELECT coalesce(sum(c.amount_minor), 0) FROM platform.partner_commissions c WHERE c.lead_id = l.id AND c.status <> 'cancelled'),
	l.created_at, l.updated_at
	FROM platform.partner_leads l LEFT JOIN platform.tenants t ON t.id = l.tenant_id`

func scanLead(row pgx.Row) (Lead, error) {
	var l Lead
	err := row.Scan(&l.ID, &l.Source, &l.BusinessName, &l.OwnerName, &l.Phone, &l.Email, &l.City, &l.Category, &l.Outlets, &l.Demo,
		&l.Notes, &l.Status, &l.StatusNote, &l.DemoAt, &l.ShopStatus, &l.Earned, &l.CreatedAt, &l.UpdatedAt)
	return l, err
}

// Leads lists the partner's leads, newest first.
func (s *Service) Leads(ctx context.Context, p Principal) ([]Lead, error) {
	out := []Lead{}
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		rows, err := tx.Query(ctx, qLeads+` WHERE l.partner_id = $1 ORDER BY l.created_at DESC, l.id DESC LIMIT 1000`, p.PartnerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			l, err := scanLead(rows)
			if err != nil {
				return err
			}
			out = append(out, l)
		}
		return rows.Err()
	})
	return out, err
}

// Commission is one commission row.
type Commission struct {
	ID            int64      `json:"id"`
	PartnerID     int64      `json:"partnerId,omitempty"`
	PartnerCode   string     `json:"partnerCode,omitempty"`
	PartnerName   string     `json:"partnerName,omitempty"`
	LeadID        int64      `json:"leadId"`
	BusinessName  string     `json:"businessName"`
	TenantSlug    string     `json:"tenantSlug,omitempty"`
	PaymentNo     int        `json:"paymentNo"`
	Kind          string     `json:"kind"`
	FixedMinor    *int64     `json:"fixedMinor"`
	PercentBP     *int       `json:"percentBp"`
	Tier          *string    `json:"tier"`
	GSTBP         int        `json:"gstBp"`
	GrossMinor    int64      `json:"grossMinor"`    // the payment, any GST included
	BaseMinor     int64      `json:"baseMinor"`     // the payment without the rule's GST (all of it at rate 0)
	RefundedMinor int64      `json:"refundedMinor"` // refunded to the shop
	AmountMinor   int64      `json:"amountMinor"`
	HoldUntil     time.Time  `json:"holdUntil"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"`
	CancelReason  *string    `json:"cancelReason"`
	PayoutID      *int64     `json:"payoutId"`
	PaidAt        *time.Time `json:"invoicePaidAt"`
	ApprovedAt    *time.Time `json:"approvedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

const qCommissions = `SELECT c.id, c.partner_id, p.code, p.name, c.lead_id, l.business_name, t.slug::text, c.payment_no, c.kind,
	c.fixed_minor, c.percent_bp, c.tier, c.gst_bp, c.gross_minor, c.base_minor, c.refunded_minor, c.amount_minor, c.hold_until,
	c.currency, c.status, c.cancel_reason, c.payout_id, i.paid_at, c.approved_at, c.created_at
	FROM platform.partner_commissions c
	JOIN platform.partners p ON p.id = c.partner_id
	JOIN platform.partner_leads l ON l.id = c.lead_id
	JOIN platform.tenants t ON t.id = c.tenant_id
	JOIN platform.invoices i ON i.id = c.invoice_id`

func scanCommission(row pgx.Row) (Commission, error) {
	var c Commission
	err := row.Scan(&c.ID, &c.PartnerID, &c.PartnerCode, &c.PartnerName, &c.LeadID, &c.BusinessName, &c.TenantSlug, &c.PaymentNo, &c.Kind,
		&c.FixedMinor, &c.PercentBP, &c.Tier, &c.GSTBP, &c.GrossMinor, &c.BaseMinor, &c.RefundedMinor, &c.AmountMinor, &c.HoldUntil,
		&c.Currency, &c.Status, &c.CancelReason, &c.PayoutID, &c.PaidAt, &c.ApprovedAt, &c.CreatedAt)
	return c, err
}

func collectCommissions(rows pgx.Rows, partnerView bool) ([]Commission, error) {
	defer rows.Close()
	out := []Commission{}
	for rows.Next() {
		c, err := scanCommission(rows)
		if err != nil {
			return nil, err
		}
		if partnerView {
			// A partner sees the business, not the shop's address or IDs.
			c.PartnerID, c.PartnerCode, c.PartnerName, c.TenantSlug = 0, "", "", ""
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Commissions lists the partner's commissions, newest first.
func (s *Service) Commissions(ctx context.Context, p Principal) ([]Commission, error) {
	var out []Commission
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		rows, err := tx.Query(ctx, qCommissions+` WHERE c.partner_id = $1 ORDER BY c.created_at DESC, c.id DESC LIMIT 1000`, p.PartnerID)
		if err != nil {
			return err
		}
		out, err = collectCommissions(rows, true)
		return err
	})
	return out, err
}

// Payout is one payment to a partner.
type Payout struct {
	ID          int64     `json:"id"`
	PartnerID   int64     `json:"partnerId,omitempty"`
	PartnerCode string    `json:"partnerCode,omitempty"`
	PartnerName string    `json:"partnerName,omitempty"`
	AmountMinor int64     `json:"amountMinor"`   // paid
	Deducted    int64     `json:"deductedMinor"` // refund recoveries taken from it
	Currency    string    `json:"currency"`
	Method      string    `json:"method"`
	Reference   string    `json:"reference"`
	Note        *string   `json:"note"`
	PaidOn      string    `json:"paidOn"`
	Count       int       `json:"commissions"`
	CreatedAt   time.Time `json:"createdAt"`
}

const qPayouts = `SELECT o.id, o.partner_id, p.code, p.name, o.amount_minor, o.deducted_minor, o.currency, o.method, o.reference, o.note,
	to_char(o.paid_on, 'YYYY-MM-DD'), (SELECT count(*) FROM platform.partner_commissions c WHERE c.payout_id = o.id), o.created_at
	FROM platform.partner_payouts o JOIN platform.partners p ON p.id = o.partner_id`

func collectPayouts(rows pgx.Rows, partnerView bool) ([]Payout, error) {
	defer rows.Close()
	out := []Payout{}
	for rows.Next() {
		var o Payout
		if err := rows.Scan(&o.ID, &o.PartnerID, &o.PartnerCode, &o.PartnerName, &o.AmountMinor, &o.Deducted, &o.Currency, &o.Method, &o.Reference,
			&o.Note, &o.PaidOn, &o.Count, &o.CreatedAt); err != nil {
			return nil, err
		}
		if partnerView {
			o.PartnerID, o.PartnerCode, o.PartnerName, o.Note = 0, "", "", nil
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Payouts lists the partner's payouts, newest first.
func (s *Service) Payouts(ctx context.Context, p Principal) ([]Payout, error) {
	var out []Payout
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		rows, err := tx.Query(ctx, qPayouts+` WHERE o.partner_id = $1 ORDER BY o.paid_on DESC, o.id DESC LIMIT 500`, p.PartnerID)
		if err != nil {
			return err
		}
		out, err = collectPayouts(rows, true)
		return err
	})
	return out, err
}
