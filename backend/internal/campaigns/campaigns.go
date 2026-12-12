// Package campaigns lets a shop email offers and greetings to its own
// customers (docs/EMAIL_CAMPAIGNS.md). Only customers who agreed to offers
// get them, only through the shop's own mail server (never the platform's),
// a few at a time so receipts are not held up, and every email carries an
// unsubscribe link. Everything lives in the shop's own schema: the shop's
// session can neither see another shop's customers nor its mail settings.
package campaigns

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/outbox"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Limits.
const (
	// MaxRecipients is the most customers one campaign goes to.
	MaxRecipients = 5000
	// BatchSize is the most campaign emails of a shop waiting in the
	// outbox at once; the rest are queued as these go (every minute).
	BatchSize = 25
	// MaxPerDay is the most campaigns a shop can start in 24 hours.
	MaxPerDay = 10
	// TestsPerHour is the most test emails a shop can send in an hour.
	TestsPerHour = 10
	// MaxAhead is how far ahead a campaign can be scheduled.
	MaxAhead = 90 * 24 * time.Hour
	// MaxHTML is the most HTML a campaign or template holds.
	MaxHTML = 200000
)

// Template is the outbox template of every campaign email (and test).
const Template = "campaign"

// RecipientStatuses are the email_campaign_recipients.status values.
var RecipientStatuses = []string{"pending", "queued", "sent", "failed", "bounced", "skipped"}

// Stats counts a campaign's customers by what happened to their email.
// Waiting is pending plus queued.
type Stats struct {
	Total   int `json:"total"`
	Waiting int `json:"waiting"`
	Sent    int `json:"sent"`
	Failed  int `json:"failed"`
	Bounced int `json:"bounced"`
	Skipped int `json:"skipped"`
}

// NewToken returns an unsubscribe token and its stored hash.
func NewToken() (token string, hash []byte) {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken is the stored form of an unsubscribe token.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// ------------------------------------------------------------------ tick

const (
	// qSync copies what the mailer did into the recipients: sent; dead
	// after a permanent refusal is bounced, otherwise failed; cancelled
	// (unsubscribed or stopped meanwhile) is skipped.
	qSync = `UPDATE email_campaign_recipients r SET
		status = CASE o.status WHEN 'sent' THEN 'sent' WHEN 'cancelled' THEN 'skipped'
			ELSE CASE WHEN o.last_error_class = 'permanent' THEN 'bounced' ELSE 'failed' END END,
		error = CASE WHEN o.status = 'sent' THEN NULL ELSE left(coalesce(o.last_error, 'Not sent'), 500) END,
		done_at = coalesce(o.sent_at, now())
		FROM email_outbox o
		WHERE r.status = 'queued' AND o.idempotency_key = 'campaign:' || r.campaign_id || ':' || r.customer_id
		  AND o.status IN ('sent','dead','cancelled')`
	qDue = `SELECT id, audience, selected FROM email_campaigns WHERE status = 'scheduled' AND scheduled_at <= $1
		ORDER BY scheduled_at, id FOR UPDATE SKIP LOCKED`
	// eligible: a customer who can get campaign email now.
	eligible = `c.marketing_consent AND c.unsubscribed_at IS NULL AND c.email IS NOT NULL AND c.deleted_at IS NULL
		AND c.status = 'Active' AND c.id IS DISTINCT FROM (SELECT default_customer_id FROM settings WHERE id = 1)`
	qAudience = `($1 = 'all' OR c.id = ANY($2::bigint[]))`
	qFill     = `INSERT INTO email_campaign_recipients (campaign_id, customer_id, email, name)
		SELECT $3::bigint, c.id, c.email, c.name FROM customers c WHERE ` + eligible + ` AND ` + qAudience + `
		ORDER BY c.id LIMIT $4 ON CONFLICT DO NOTHING`
	qStart     = `UPDATE email_campaigns SET status = 'sending', started_at = $2, updated_at = now() WHERE id = $1`
	qInflight  = `SELECT count(*) FROM email_campaign_recipients WHERE status = 'queued'`
	qNextBatch = `SELECT r.campaign_id, r.customer_id, r.email::text, r.name, coalesce(` + eligible + `, false)
		FROM email_campaign_recipients r
		JOIN email_campaigns k ON k.id = r.campaign_id AND k.status = 'sending'
		JOIN customers c ON c.id = r.customer_id
		WHERE r.status = 'pending' ORDER BY k.started_at, r.campaign_id, r.customer_id LIMIT $1 FOR UPDATE OF r SKIP LOCKED`
	qSkip = `UPDATE email_campaign_recipients SET status = 'skipped', error = $3, done_at = now()
		WHERE campaign_id = $1 AND customer_id = $2`
	qFailOne = `UPDATE email_campaign_recipients SET status = 'failed', error = $3, done_at = now()
		WHERE campaign_id = $1 AND customer_id = $2`
	qQueued = `UPDATE email_campaign_recipients SET status = 'queued', token_hash = coalesce(token_hash, $3), queued_at = now()
		WHERE campaign_id = $1 AND customer_id = $2`
	qFinish = `UPDATE email_campaigns k SET status = 'sent', finished_at = $1, updated_at = now()
		WHERE k.status = 'sending' AND NOT EXISTS (SELECT 1 FROM email_campaign_recipients r
			WHERE r.campaign_id = k.id AND r.status IN ('pending','queued'))`
	qNext = `SELECT EXISTS (SELECT 1 FROM email_campaigns WHERE status = 'sending')
			OR EXISTS (SELECT 1 FROM email_campaign_recipients WHERE status = 'queued'),
		(SELECT min(scheduled_at) FROM email_campaigns WHERE status = 'scheduled')`
)

// TickResult is what one tick did.
type TickResult struct {
	Started, Queued, Finished int
	// Next is when the shop needs the next tick (nil: nothing waiting).
	Next *time.Time
}

// Tick moves a shop's campaigns along: it records what the mailer did,
// starts the campaigns that are due (the customers are chosen now, so a
// customer who unsubscribed meanwhile is left out), queues the next few
// emails and closes the campaigns that are done. Run it in the shop's
// session, at most once a minute per shop is enough.
func Tick(ctx context.Context, tx tenancy.TenantTx, now time.Time) (TickResult, error) {
	var res TickResult
	if _, err := tx.Exec(ctx, qSync); err != nil {
		return res, err
	}
	// Due campaigns start.
	rows, err := tx.Query(ctx, qDue, now)
	if err != nil {
		return res, err
	}
	type due struct {
		id       int64
		audience string
		selected []int64
	}
	var start []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.audience, &d.selected); err != nil {
			rows.Close()
			return res, err
		}
		start = append(start, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	for _, d := range start {
		if _, err := tx.Exec(ctx, qFill, d.audience, d.selected, d.id, MaxRecipients); err != nil {
			return res, err
		}
		if _, err := tx.Exec(ctx, qStart, d.id, now); err != nil {
			return res, err
		}
		res.Started++
	}
	// The next few emails.
	var inflight int
	if err := tx.QueryRow(ctx, qInflight).Scan(&inflight); err != nil {
		return res, err
	}
	if room := BatchSize - inflight; room > 0 {
		n, err := queueBatch(ctx, tx, room)
		if err != nil {
			return res, err
		}
		res.Queued = n
	}
	tag, err := tx.Exec(ctx, qFinish, now)
	if err != nil {
		return res, err
	}
	res.Finished = int(tag.RowsAffected())
	var active bool
	var scheduled *time.Time
	if err := tx.QueryRow(ctx, qNext).Scan(&active, &scheduled); err != nil {
		return res, err
	}
	switch {
	case active:
		next := now.Add(time.Minute)
		res.Next = &next
	case scheduled != nil:
		res.Next = scheduled
	}
	return res, nil
}

func queueBatch(ctx context.Context, tx tenancy.TenantTx, room int) (int, error) {
	rows, err := tx.Query(ctx, qNextBatch, room)
	if err != nil {
		return 0, err
	}
	type pick struct {
		campaign, customer int64
		email, name        string
		ok                 bool
	}
	var picks []pick
	for rows.Next() {
		var p pick
		if err := rows.Scan(&p.campaign, &p.customer, &p.email, &p.name, &p.ok); err != nil {
			rows.Close()
			return 0, err
		}
		picks = append(picks, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, p := range picks {
		if !p.ok {
			if _, err := tx.Exec(ctx, qSkip, p.campaign, p.customer, "No longer agrees to offers by email"); err != nil {
				return n, err
			}
			continue
		}
		token, hash := NewToken()
		_, err := outbox.Enqueue(ctx, tx, outbox.Item{Key: fmt.Sprintf("campaign:%d:%d", p.campaign, p.customer),
			Kind: outbox.KindCampaign, To: p.email, ToName: p.name, Template: Template, Policy: outbox.PolicyTenantOnly,
			Data: map[string]any{"campaign_id": p.campaign, "customer_id": p.customer, "token": token}})
		if errors.Is(err, outbox.ErrInvalid) {
			if _, err := tx.Exec(ctx, qFailOne, p.campaign, p.customer, "Not a valid email address"); err != nil {
				return n, err
			}
			continue
		}
		if err != nil {
			return n, err
		}
		if _, err := tx.Exec(ctx, qQueued, p.campaign, p.customer, hash); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ----------------------------------------------------------- the email

// EmailData is a campaign email's outbox data.
type EmailData struct {
	CampaignID int64  `json:"campaign_id"`
	CustomerID int64  `json:"customer_id"`
	Token      string `json:"token"`
	Test       bool   `json:"test"`
}

// ErrNotNeeded means the email should not go: the campaign was stopped or
// deleted, or the customer no longer agrees.
var ErrNotNeeded = errors.New("campaigns: email no longer needed")

const qForEmail = `SELECT k.subject, k.html, k.status,
	coalesce((SELECT ` + eligible + ` FROM customers c WHERE c.id = $2), false)
	FROM email_campaigns k WHERE k.id = $1`

// ForEmail loads a campaign for one queued email (the mail worker, in the
// shop's session).
func ForEmail(ctx context.Context, tx tenancy.TenantTx, d EmailData) (subject, html string, err error) {
	var status string
	var ok bool
	err = tx.QueryRow(ctx, qForEmail, d.CampaignID, d.CustomerID).Scan(&subject, &html, &status, &ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotNeeded
	}
	if err != nil {
		return "", "", err
	}
	if !d.Test && (status != "sending" || !ok) {
		return "", "", ErrNotNeeded
	}
	return subject, html, nil
}

// --------------------------------------------------------- unsubscribe

const (
	qUnsubLookup = `SELECT r.customer_id, r.email::text, (c.unsubscribed_at IS NOT NULL OR NOT c.marketing_consent)
		FROM email_campaign_recipients r JOIN customers c ON c.id = r.customer_id WHERE r.token_hash = $1`
	qUnsub = `UPDATE customers SET marketing_consent = false, marketing_consent_at = now(), unsubscribed_at = now(), updated_at = now()
		WHERE id = $1 AND (marketing_consent OR unsubscribed_at IS NULL)`
	qUnsubPending = `UPDATE email_campaign_recipients SET status = 'skipped', error = 'Unsubscribed', done_at = now()
		WHERE customer_id = $1 AND status = 'pending'`
)

// Unsubscribed is what the unsubscribe page shows.
type Unsubscribed struct {
	Email string `json:"email"` // masked
	Done  bool   `json:"unsubscribed"`
}

// LookupToken finds the customer an unsubscribe token belongs to.
func LookupToken(ctx context.Context, tx tenancy.TenantTx, token string) (int64, Unsubscribed, error) {
	var id int64
	var u Unsubscribed
	if token == "" || len(token) > 100 {
		return 0, u, apperr.NotFound()
	}
	err := tx.QueryRow(ctx, qUnsubLookup, HashToken(token)).Scan(&id, &u.Email, &u.Done)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, u, apperr.NotFound()
	}
	u.Email = maskEmail(u.Email)
	return id, u, err
}

// Unsubscribe turns off the customer's consent and skips the campaign
// emails not yet queued for them.
func Unsubscribe(ctx context.Context, tx tenancy.TenantTx, token string, meta audit.Entry) (Unsubscribed, error) {
	id, u, err := LookupToken(ctx, tx, token)
	if err != nil {
		return u, err
	}
	tag, err := tx.Exec(ctx, qUnsub, id)
	if err != nil {
		return u, err
	}
	if _, err := tx.Exec(ctx, qUnsubPending, id); err != nil {
		return u, err
	}
	u.Done = true
	if tag.RowsAffected() == 0 {
		return u, nil
	}
	meta.ActorType, meta.Action, meta.Entity, meta.EntityID = audit.ActorSystem, "customer.unsubscribe", "customer", fmt.Sprint(id)
	meta.After = map[string]any{"marketingConsent": false, "via": "email link"}
	return u, audit.Write(ctx, tx, meta)
}

// maskEmail shows enough of an address to recognise it: "ra***@gmail.com".
func maskEmail(e string) string {
	local, domain, ok := strings.Cut(e, "@")
	if !ok {
		return ""
	}
	r := []rune(local)
	keep := min(2, len(r))
	if len(r) <= 2 {
		keep = 1
	}
	return string(r[:keep]) + "***@" + domain
}
