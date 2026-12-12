package campaigns

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/audit"
	"github.com/tejas1112001/POS_inventory/backend/internal/auth"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/outbox"
	"github.com/tejas1112001/POS_inventory/backend/internal/rbac"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Deps are the campaign API's dependencies.
type Deps struct {
	Sessions *tenancy.Sessions
	Network  httpx.Network
	MaxRows  int
	// Kick asks for a tick of the shop's campaigns at the given time (the
	// job runner). Missing or failing, the hourly sweep catches up.
	Kick func(ctx context.Context, t tenancy.Tenant, at time.Time)
	// Now is the clock (tests); nil is time.Now.
	Now func() time.Time
}

// API holds the handlers.
type API struct{ d Deps }

// New creates the API.
func New(d Deps) *API { return &API{d: d} }

func (a *API) now() time.Time {
	if a.d.Now != nil {
		return a.d.Now()
	}
	return time.Now()
}

// Mount registers the routes.
func (a *API) Mount(rt *rbac.Router) {
	view, manage, send := rbac.Require("campaigns", "view"), rbac.Require("campaigns", "manage"), rbac.Require("campaigns", "send")
	rt.Handle(http.MethodGet, "/campaigns", view, a.list)
	rt.Handle(http.MethodPost, "/campaigns", manage, a.create)
	rt.Handle(http.MethodGet, "/campaigns/overview", view, a.overview)
	rt.Handle(http.MethodGet, "/campaigns/audience", view, a.audience)
	rt.Handle(http.MethodPost, "/campaigns/preview", view, a.preview)
	rt.Handle(http.MethodGet, "/campaigns/{id}", view, a.get)
	rt.Handle(http.MethodPut, "/campaigns/{id}", manage, a.update)
	rt.Handle(http.MethodDelete, "/campaigns/{id}", manage, a.remove)
	rt.Handle(http.MethodGet, "/campaigns/{id}/recipients", view, a.recipients)
	rt.Handle(http.MethodPost, "/campaigns/{id}/send", send, a.send)
	rt.Handle(http.MethodPost, "/campaigns/{id}/cancel", send, a.cancel)
	rt.Handle(http.MethodPost, "/campaigns/{id}/test", send, a.test)
	rt.Handle(http.MethodGet, "/campaign-templates", view, a.templates)
	rt.Handle(http.MethodPost, "/campaign-templates", manage, a.createTemplate)
	rt.Handle(http.MethodPut, "/campaign-templates/{id}", manage, a.updateTemplate)
	rt.Handle(http.MethodDelete, "/campaign-templates/{id}", manage, a.deleteTemplate)

	// The unsubscribe link (public: the customer has no login). GET shows
	// the page's details, POST unsubscribes (also RFC 8058 one-click).
	byIP := httprate.LimitBy(30, time.Minute, func(r *http.Request) (string, error) {
		return "unsub:" + a.d.Network.ClientIP(r).String(), nil
	}, httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.RateLimited(apperr.CodeRateLimited, time.Minute))
	}))
	rt.Handle(http.MethodGet, "/public/unsubscribe", rbac.Public(), byIP(http.HandlerFunc(a.unsubscribeInfo)).ServeHTTP)
	rt.Handle(http.MethodPost, "/public/unsubscribe", rbac.Public().ReadOnlyOK(), byIP(http.HandlerFunc(a.unsubscribe)).ServeHTTP)
}

// ------------------------------------------------------------- helpers

func tenant(r *http.Request) tenancy.Tenant {
	t, _ := tenancy.TenantFrom(r.Context())
	return t
}

func principal(r *http.Request) auth.Principal {
	p, _ := auth.PrincipalFrom(r.Context())
	return p
}

func idParam(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.NotFound()
	}
	return id, nil
}

func (a *API) rw(r *http.Request, fn func(tenancy.TenantTx) error) error {
	return a.d.Sessions.InTenantTx(r.Context(), tenant(r), tenancy.TxOptions{Access: tenancy.ReadWrite}, fn)
}

func (a *API) ro(r *http.Request, fn func(tenancy.TenantTx) error) error {
	return a.d.Sessions.InTenantTx(r.Context(), tenant(r), tenancy.TxOptions{Access: tenancy.ReadOnly}, fn)
}

func (a *API) meta(r *http.Request, action, entity string, id int64) audit.Entry {
	return audit.Entry{ActorID: principal(r).UserID, Action: action, Entity: entity, EntityID: fmt.Sprint(id),
		IP: a.d.Network.ClientIP(r), UserAgent: r.UserAgent(), RequestID: httpx.RequestID(r.Context())}
}

func (a *API) kick(r *http.Request, at time.Time) {
	if a.d.Kick != nil {
		a.d.Kick(context.WithoutCancel(r.Context()), tenant(r), at)
	}
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound()
	}
	return err
}

func oneLine(field, v string, maxRunes int, required string) (string, error) {
	v = strings.TrimSpace(v)
	switch {
	case v == "" && required != "":
		return "", apperr.Invalid(field, required)
	case utf8.RuneCountInString(v) > maxRunes:
		return "", apperr.Invalid(field, fmt.Sprintf("Use at most %d characters.", maxRunes))
	case strings.ContainsAny(v, "\r\n\x00") || !utf8.ValidString(v):
		return "", apperr.Invalid(field, "Use a single line of text.")
	}
	return v, nil
}

// cleanHTML checks and cleans a shop's HTML.
func cleanHTML(v string) (string, error) {
	if len(v) > MaxHTML {
		return "", apperr.Invalid("html", "The email is too large (at most 200 KB of HTML).")
	}
	if !utf8.ValidString(v) {
		return "", apperr.Invalid("html", "The email is not valid text.")
	}
	out, empty := Sanitize(v)
	if empty {
		return "", apperr.Invalid("html", "Write the email's content.")
	}
	if len(out) > MaxHTML {
		return "", apperr.Invalid("html", "The email is too large (at most 200 KB of HTML).")
	}
	return out, nil
}

// ------------------------------------------------------------ campaigns

// Campaign is one campaign as the app shows it.
type Campaign struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Subject     string     `json:"subject"`
	HTML        string     `json:"html,omitempty"`
	Status      string     `json:"status"`
	Audience    string     `json:"audience"`
	CustomerIDs []int64    `json:"customerIds"`
	ScheduledAt *time.Time `json:"scheduledAt"`
	StartedAt   *time.Time `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
	CreatedBy   string     `json:"createdBy"`
	SentBy      *string    `json:"sentBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Stats       Stats      `json:"stats"`
	// Customers are the chosen customers (one campaign's detail only).
	Customers []AudienceRow `json:"customers,omitempty"`
}

const (
	qCols = `k.id, k.name, k.subject, k.status, k.audience, k.selected, k.scheduled_at, k.started_at, k.finished_at,
		coalesce(cu.name, 'Unknown'), su.name, k.created_at, k.updated_at,
		count(r.campaign_id), count(*) FILTER (WHERE r.status IN ('pending','queued')), count(*) FILTER (WHERE r.status = 'sent'),
		count(*) FILTER (WHERE r.status = 'failed'), count(*) FILTER (WHERE r.status = 'bounced'),
		count(*) FILTER (WHERE r.status = 'skipped')`
	qFrom = ` FROM email_campaigns k LEFT JOIN users cu ON cu.id = k.created_by LEFT JOIN users su ON su.id = k.sent_by
		LEFT JOIN email_campaign_recipients r ON r.campaign_id = k.id`
	qGroup  = ` GROUP BY k.id, cu.name, su.name`
	qCount  = `SELECT count(*) FROM email_campaigns WHERE ($1 = '' OR status = $1)`
	qList   = `SELECT ` + qCols + qFrom + ` WHERE ($3 = '' OR k.status = $3)` + qGroup + ` ORDER BY k.created_at DESC, k.id DESC LIMIT $1 OFFSET $2`
	qOne    = `SELECT ` + qCols + `, k.html` + qFrom + ` WHERE k.id = $1` + qGroup
	qInsert = `INSERT INTO email_campaigns (name, subject, html, audience, selected, created_by)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, 0)) RETURNING id`
	qLock   = `SELECT status FROM email_campaigns WHERE id = $1 FOR UPDATE`
	qUpdate = `UPDATE email_campaigns SET name = $2, subject = $3, html = $4, audience = $5, selected = $6, updated_at = now() WHERE id = $1`
	qDelete = `DELETE FROM email_campaigns WHERE id = $1 AND status IN ('draft','cancelled')
		AND NOT EXISTS (SELECT 1 FROM email_campaign_recipients WHERE campaign_id = $1)`
	qSchedule   = `UPDATE email_campaigns SET status = 'scheduled', scheduled_at = $2, sent_by = NULLIF($3, 0), updated_at = now() WHERE id = $1`
	qUnschedule = `UPDATE email_campaigns SET status = 'draft', scheduled_at = NULL, updated_at = now() WHERE id = $1`
	qStop       = `UPDATE email_campaigns SET status = 'cancelled', finished_at = now(), updated_at = now() WHERE id = $1`
	qStopRecips = `UPDATE email_campaign_recipients SET status = 'skipped', error = 'Campaign stopped', done_at = now()
		WHERE campaign_id = $1 AND status = 'pending'`
	// qStopOutbox cancels the stopped campaign's emails the mailer has
	// not picked up yet (rows being sent finish; the mailer itself skips
	// a stopped campaign's next ones).
	qStopOutbox = `UPDATE email_outbox SET status = 'cancelled', last_error = 'Campaign stopped'
		WHERE kind = 'campaign' AND status IN ('pending','failed') AND idempotency_key LIKE $1`
	qStartedToday = `SELECT count(*) FROM email_campaigns WHERE started_at > $1::timestamptz - interval '24 hours'
		OR (status = 'scheduled' AND scheduled_at BETWEEN $1::timestamptz - interval '24 hours' AND $1::timestamptz + interval '24 hours')`
	qSelectedRows = `SELECT c.id, c.name, coalesce(c.email::text, ''), coalesce(c.phone, ''), coalesce(` + eligible + `, false)
		FROM customers c WHERE c.id = ANY($1::bigint[]) AND c.deleted_at IS NULL ORDER BY c.name, c.id`
	qAudienceCount = `SELECT count(*) FROM customers c WHERE ` + eligible + ` AND ` + qAudience
)

func scanCampaign(row pgx.Row, withHTML bool) (Campaign, error) {
	var c Campaign
	dest := []any{&c.ID, &c.Name, &c.Subject, &c.Status, &c.Audience, &c.CustomerIDs, &c.ScheduledAt, &c.StartedAt, &c.FinishedAt,
		&c.CreatedBy, &c.SentBy, &c.CreatedAt, &c.UpdatedAt,
		&c.Stats.Total, &c.Stats.Waiting, &c.Stats.Sent, &c.Stats.Failed, &c.Stats.Bounced, &c.Stats.Skipped}
	if withHTML {
		dest = append(dest, &c.HTML)
	}
	err := row.Scan(dest...)
	if c.CustomerIDs == nil {
		c.CustomerIDs = []int64{}
	}
	return c, err
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	status := r.URL.Query().Get("status")
	if !slices.Contains([]string{"draft", "scheduled", "sending", "sent", "cancelled"}, status) {
		status = ""
	}
	var out []Campaign
	var total int
	err := a.ro(r, func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qCount, status).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qList, p.Limit, p.Offset, status)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCampaign(rows, false)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

func loadCampaign(ctx context.Context, tx tenancy.TenantTx, id int64) (Campaign, error) {
	c, err := scanCampaign(tx.QueryRow(ctx, qOne, id), true)
	if err != nil {
		return c, notFound(err)
	}
	if c.Audience == "selected" && len(c.CustomerIDs) > 0 {
		rows, err := tx.Query(ctx, qSelectedRows, c.CustomerIDs)
		if err != nil {
			return c, err
		}
		defer rows.Close()
		for rows.Next() {
			var x AudienceRow
			if err := rows.Scan(&x.ID, &x.Name, &x.Email, &x.Phone, &x.Eligible); err != nil {
				return c, err
			}
			c.Customers = append(c.Customers, x)
		}
		return c, rows.Err()
	}
	return c, nil
}

func (a *API) get(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var c Campaign
	err = a.ro(r, func(tx tenancy.TenantTx) error {
		c, err = loadCampaign(r.Context(), tx, id)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

type campaignIn struct {
	Name        string  `json:"name"`
	Subject     string  `json:"subject"`
	HTML        string  `json:"html"`
	Audience    string  `json:"audience"`
	CustomerIDs []int64 `json:"customerIds"`
}

func parseCampaign(r *http.Request) (campaignIn, error) {
	var in campaignIn
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return in, err
	}
	fields := map[string]string{}
	var err error
	if in.Name, err = oneLine("name", in.Name, 120, "Give the campaign a name."); err != nil {
		fields["name"] = apperrMsg(err)
	}
	if in.Subject, err = oneLine("subject", in.Subject, 200, "Write a subject line."); err != nil {
		fields["subject"] = apperrMsg(err)
	}
	if in.HTML, err = cleanHTML(in.HTML); err != nil {
		fields["html"] = apperrMsg(err)
	}
	if in.Audience == "" {
		in.Audience = "selected"
	}
	if in.Audience != "all" && in.Audience != "selected" {
		fields["audience"] = "Choose all agreeing customers or selected customers."
	}
	if in.Audience == "all" {
		in.CustomerIDs = nil
	}
	if len(in.CustomerIDs) > MaxRecipients {
		fields["customerIds"] = fmt.Sprintf("Choose at most %d customers.", MaxRecipients)
	}
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(in.CustomerIDs))
	for _, id := range in.CustomerIDs {
		if id <= 0 {
			fields["customerIds"] = "Unknown customer."
			break
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	in.CustomerIDs = ids
	if len(fields) > 0 {
		return in, apperr.Validation(fields)
	}
	return in, nil
}

func apperrMsg(err error) string {
	if e, ok := apperr.As(err); ok {
		for _, m := range e.Fields {
			return m
		}
		return e.Message
	}
	return "Not valid."
}

func (a *API) create(w http.ResponseWriter, r *http.Request) {
	in, err := parseCampaign(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var c Campaign
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		var id int64
		if err := tx.QueryRow(r.Context(), qInsert, in.Name, in.Subject, in.HTML, in.Audience, in.CustomerIDs, principal(r).UserID).Scan(&id); err != nil {
			return err
		}
		m := a.meta(r, "campaign.create", "email_campaign", id)
		m.After = map[string]any{"name": in.Name, "audience": in.Audience, "customers": len(in.CustomerIDs)}
		if err := audit.Write(r.Context(), tx, m); err != nil {
			return err
		}
		c, err = loadCampaign(r.Context(), tx, id)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
}

func errNotDraft(status string) error {
	if status == "scheduled" {
		return apperr.Conflict("campaign_scheduled", "This campaign is scheduled. Unschedule it to change it.")
	}
	return apperr.Conflict("campaign_sent", "This campaign has already been sent and cannot be changed. Make a copy instead.")
}

func (a *API) update(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	in, err := parseCampaign(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var c Campaign
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		var status string
		if err := tx.QueryRow(r.Context(), qLock, id).Scan(&status); err != nil {
			return notFound(err)
		}
		if status != "draft" {
			return errNotDraft(status)
		}
		if _, err := tx.Exec(r.Context(), qUpdate, id, in.Name, in.Subject, in.HTML, in.Audience, in.CustomerIDs); err != nil {
			return err
		}
		m := a.meta(r, "campaign.update", "email_campaign", id)
		m.After = map[string]any{"name": in.Name, "audience": in.Audience, "customers": len(in.CustomerIDs)}
		if err := audit.Write(r.Context(), tx, m); err != nil {
			return err
		}
		c, err = loadCampaign(r.Context(), tx, id)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

func (a *API) remove(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		var status string
		if err := tx.QueryRow(r.Context(), qLock, id).Scan(&status); err != nil {
			return notFound(err)
		}
		tag, err := tx.Exec(r.Context(), qDelete, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.Conflict("campaign_has_history", "Only drafts can be deleted; a sent campaign stays in the history.")
		}
		return audit.Write(r.Context(), tx, a.meta(r, "campaign.delete", "email_campaign", id))
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --------------------------------------------------------------- sending

// Sender is the shop's mail server as campaigns see it.
type Sender struct {
	Ready      bool   `json:"ready"`
	Reason     string `json:"reason,omitempty"`
	FromEmail  string `json:"fromEmail"`
	DailyCap   int    `json:"dailyCap"`
	SentLast24 int    `json:"sentLast24h"`
}

const qSender = `SELECT s.enabled, s.status, s.from_email::text, s.daily_cap,
	(SELECT count(*) FROM email_outbox WHERE status = 'sent' AND sent_via = 'tenant' AND sent_at > now() - interval '24 hours')
	FROM tenant_email_settings s WHERE s.id = 1`

// loadSender reads the shop's own SMTP settings (never the password).
func loadSender(ctx context.Context, tx tenancy.TenantTx) (Sender, error) {
	var s Sender
	var enabled bool
	var status string
	err := tx.QueryRow(ctx, qSender).Scan(&enabled, &status, &s.FromEmail, &s.DailyCap, &s.SentLast24)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		s.Reason = "Set up your shop's own email in Settings → Email first. Campaigns are sent only from your own email account."
		return s, nil
	case err != nil:
		return s, err
	case !enabled:
		s.Reason = "Your shop's email is turned off. Turn it on in Settings → Email."
	case status != "ok":
		s.Reason = "Your shop's email has not passed a test send yet, or it is failing. Send a test from Settings → Email."
	default:
		s.Ready = true
	}
	return s, nil
}

func (a *API) send(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var in struct {
		SendAt *time.Time `json:"sendAt"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	now := a.now()
	at := now
	if in.SendAt != nil && in.SendAt.After(now.Add(time.Minute)) {
		if in.SendAt.After(now.Add(MaxAhead)) {
			httpx.WriteError(w, r, apperr.Invalid("sendAt", "Schedule at most 90 days ahead."))
			return
		}
		at = in.SendAt.UTC().Truncate(time.Minute)
	}
	var c Campaign
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		var status string
		if err := tx.QueryRow(r.Context(), qLock, id).Scan(&status); err != nil {
			return notFound(err)
		}
		if status != "draft" {
			return errNotDraft(status)
		}
		s, err := loadSender(r.Context(), tx)
		if err != nil {
			return err
		}
		if !s.Ready {
			return apperr.Conflict("campaign_no_sender", s.Reason)
		}
		cur, err := loadCampaign(r.Context(), tx, id)
		if err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(r.Context(), qAudienceCount, cur.Audience, cur.CustomerIDs).Scan(&n); err != nil {
			return err
		}
		switch {
		case n == 0:
			return apperr.Conflict("campaign_no_recipients", "None of the chosen customers can get offers by email. Only customers with an email address who agreed to offers can.")
		case n > MaxRecipients:
			return apperr.Conflict("campaign_too_many", fmt.Sprintf("A campaign can go to at most %d customers; %d agree to offers. Choose customers instead.", MaxRecipients, n))
		}
		var started int
		if err := tx.QueryRow(r.Context(), qStartedToday, at).Scan(&started); err != nil {
			return err
		}
		if started >= MaxPerDay {
			return apperr.Conflict("campaign_daily_limit", fmt.Sprintf("A shop can send at most %d campaigns a day. Schedule this one for tomorrow.", MaxPerDay))
		}
		if _, err := tx.Exec(r.Context(), qSchedule, id, at, principal(r).UserID); err != nil {
			return err
		}
		m := a.meta(r, "campaign.send", "email_campaign", id)
		m.After = map[string]any{"sendAt": at, "customers": n}
		if err := audit.Write(r.Context(), tx, m); err != nil {
			return err
		}
		c, err = loadCampaign(r.Context(), tx, id)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	a.kick(r, at)
	httpx.WriteJSON(w, http.StatusOK, c)
}

// cancel unschedules a scheduled campaign (back to a draft) or stops one
// that is sending (the customers not yet emailed are skipped).
func (a *API) cancel(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var c Campaign
	stopped := false
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		var status string
		if err := tx.QueryRow(r.Context(), qLock, id).Scan(&status); err != nil {
			return notFound(err)
		}
		switch status {
		case "scheduled":
			if _, err := tx.Exec(r.Context(), qUnschedule, id); err != nil {
				return err
			}
		case "sending":
			stopped = true
			if _, err := tx.Exec(r.Context(), qStop, id); err != nil {
				return err
			}
			if _, err := tx.Exec(r.Context(), qStopRecips, id); err != nil {
				return err
			}
			if _, err := tx.Exec(r.Context(), qStopOutbox, fmt.Sprintf("campaign:%d:%%", id)); err != nil {
				return err
			}
		default:
			return apperr.Conflict("campaign_not_active", "Only a scheduled or sending campaign can be stopped.")
		}
		m := a.meta(r, "campaign.cancel", "email_campaign", id)
		m.Before = map[string]any{"status": status}
		if err := audit.Write(r.Context(), tx, m); err != nil {
			return err
		}
		var err error
		c, err = loadCampaign(r.Context(), tx, id)
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if stopped {
		a.kick(r, a.now()) // records the cancelled emails
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

const (
	qUserEmail  = `SELECT email::text, name FROM users WHERE id = $1 AND email IS NOT NULL AND deleted_at IS NULL`
	qTestsAgo   = `SELECT count(*) FROM email_outbox WHERE kind = 'campaign_test' AND created_at > now() - interval '1 hour'`
	qCampaignID = `SELECT id FROM email_campaigns WHERE id = $1`
)

// test emails the campaign to the signed-in user (only to themselves, so
// the shop's mailbox cannot be used to mail anyone else).
func (a *API) test(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var to string
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qCampaignID, id).Scan(&id); err != nil {
			return notFound(err)
		}
		s, err := loadSender(r.Context(), tx)
		if err != nil {
			return err
		}
		if !s.Ready {
			return apperr.Conflict("campaign_no_sender", s.Reason)
		}
		var n int
		if err := tx.QueryRow(r.Context(), qTestsAgo).Scan(&n); err != nil {
			return err
		}
		if n >= TestsPerHour {
			return apperr.RateLimited(apperr.CodeRateLimited, time.Hour)
		}
		var name string
		if err := tx.QueryRow(r.Context(), qUserEmail, principal(r).UserID).Scan(&to, &name); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Conflict("campaign_test_no_email", "Your user account has no email address.")
			}
			return err
		}
		_, err = outbox.Enqueue(r.Context(), tx, outbox.Item{Key: fmt.Sprintf("campaign_test:%d:%d:%d", id, principal(r).UserID, a.now().UnixNano()),
			Kind: outbox.KindCampaignTest, To: to, ToName: name, Template: Template, Policy: outbox.PolicyTenantOnly,
			Data: map[string]any{"campaign_id": id, "test": true}})
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"to": to})
}

// ------------------------------------------------------------- recipients

// Recipient is one customer of a sent campaign.
type Recipient struct {
	CustomerID int64      `json:"customerId"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Status     string     `json:"status"`
	Error      *string    `json:"error"`
	QueuedAt   *time.Time `json:"queuedAt"`
	DoneAt     *time.Time `json:"doneAt"`
}

const (
	qRecipCount = `SELECT count(*) FROM email_campaign_recipients WHERE campaign_id = $1 AND ($2 = '' OR status = $2 OR ($2 = 'waiting' AND status IN ('pending','queued')))
		AND ($3 = '' OR name ILIKE $3 OR email::text ILIKE $3)`
	qRecipList = `SELECT customer_id, name, email::text, status, error, queued_at, done_at FROM email_campaign_recipients
		WHERE campaign_id = $1 AND ($4 = '' OR status = $4 OR ($4 = 'waiting' AND status IN ('pending','queued')))
		AND ($5 = '' OR name ILIKE $5 OR email::text ILIKE $5)
		ORDER BY name, customer_id LIMIT $2 OFFSET $3`
)

func likePattern(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return ""
	}
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

func (a *API) recipients(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p := httpx.ParsePage(r, a.d.MaxRows)
	status := r.URL.Query().Get("status")
	if status != "waiting" && !slices.Contains(RecipientStatuses, status) {
		status = ""
	}
	like := likePattern(r.URL.Query().Get("search"))
	var out []Recipient
	var total int
	err = a.ro(r, func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qCampaignID, id).Scan(&id); err != nil {
			return notFound(err)
		}
		if err := tx.QueryRow(r.Context(), qRecipCount, id, status, like).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qRecipList, id, p.Limit, p.Offset, status, like)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var x Recipient
			if err := rows.Scan(&x.CustomerID, &x.Name, &x.Email, &x.Status, &x.Error, &x.QueuedAt, &x.DoneAt); err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

// --------------------------------------------------------------- audience

// AudienceRow is a customer who can be chosen.
type AudienceRow struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Eligible bool   `json:"eligible"`
}

const (
	qAudCount = `SELECT count(*) FROM customers c WHERE ` + eligible + ` AND ($1 = '' OR c.name ILIKE $1 OR c.email::text ILIKE $1 OR c.phone ILIKE $1)`
	qAudList  = `SELECT c.id, c.name, c.email::text, coalesce(c.phone, ''), true FROM customers c WHERE ` + eligible + `
		AND ($3 = '' OR c.name ILIKE $3 OR c.email::text ILIKE $3 OR c.phone ILIKE $3) ORDER BY c.name, c.id LIMIT $1 OFFSET $2`
)

// audience lists the customers who can get campaign email (agreed to
// offers, have an email address, not unsubscribed, active).
func (a *API) audience(w http.ResponseWriter, r *http.Request) {
	p := httpx.ParsePage(r, a.d.MaxRows)
	like := likePattern(r.URL.Query().Get("search"))
	var out []AudienceRow
	var total int
	err := a.ro(r, func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qAudCount, like).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), qAudList, p.Limit, p.Offset, like)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var x AudienceRow
			if err := rows.Scan(&x.ID, &x.Name, &x.Email, &x.Phone, &x.Eligible); err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteList(w, p, out, total)
}

// --------------------------------------------------------------- overview

// Overview is the campaigns page's header: the sender, who can be
// emailed, and the last 30 days.
type Overview struct {
	Sender       Sender `json:"sender"`
	Eligible     int    `json:"eligible"`     // customers who can get campaign email
	Customers    int    `json:"customers"`    // customers with an email address
	Unsubscribed int    `json:"unsubscribed"` // in the last 30 days
	Last30       Stats  `json:"last30"`       // campaign emails in the last 30 days
	Campaigns30  int    `json:"campaigns30"`  // campaigns started in the last 30 days
	MaxPerDay    int    `json:"maxPerDay"`
	MaxRecips    int    `json:"maxRecipients"`
	BatchPerMin  int    `json:"perMinute"`
}

const qOverview = `SELECT
	(SELECT count(*) FROM customers c WHERE ` + eligible + `),
	(SELECT count(*) FROM customers WHERE email IS NOT NULL AND deleted_at IS NULL),
	(SELECT count(*) FROM customers WHERE unsubscribed_at > now() - interval '30 days' AND deleted_at IS NULL),
	(SELECT count(*) FROM email_campaigns WHERE started_at > now() - interval '30 days'),
	count(r.campaign_id), count(*) FILTER (WHERE r.status IN ('pending','queued')), count(*) FILTER (WHERE r.status = 'sent'),
	count(*) FILTER (WHERE r.status = 'failed'), count(*) FILTER (WHERE r.status = 'bounced'),
	count(*) FILTER (WHERE r.status = 'skipped')
	FROM email_campaign_recipients r JOIN email_campaigns k ON k.id = r.campaign_id AND k.started_at > now() - interval '30 days'`

func (a *API) overview(w http.ResponseWriter, r *http.Request) {
	o := Overview{MaxPerDay: MaxPerDay, MaxRecips: MaxRecipients, BatchPerMin: BatchSize}
	err := a.ro(r, func(tx tenancy.TenantTx) error {
		var err error
		if o.Sender, err = loadSender(r.Context(), tx); err != nil {
			return err
		}
		s := &o.Last30
		return tx.QueryRow(r.Context(), qOverview).Scan(&o.Eligible, &o.Customers, &o.Unsubscribed, &o.Campaigns30,
			&s.Total, &s.Waiting, &s.Sent, &s.Failed, &s.Bounced, &s.Skipped)
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, o)
}

// ---------------------------------------------------------------- preview

const qShop = `SELECT business_name, coalesce(address, ''), coalesce(phone, ''), coalesce(email::text, '') FROM settings WHERE id = 1`

func loadShop(ctx context.Context, tx tenancy.TenantTx) (Shop, error) {
	var s Shop
	err := tx.QueryRow(ctx, qShop).Scan(&s.Name, &s.Address, &s.Phone, &s.Email)
	return s, err
}

// preview renders an email as a customer would get it, with a sample
// name, and returns the cleaned HTML that would be saved.
func (a *API) preview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Subject string `json:"subject"`
		HTML    string `json:"html"`
		Name    string `json:"name"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	subject, err := oneLine("subject", in.Subject, 200, "")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	clean, err := cleanHTML(in.HTML)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	name, err := oneLine("name", in.Name, 120, "")
	if err != nil || name == "" {
		name = "Asha Sharma"
	}
	var shop Shop
	if err := a.ro(r, func(tx tenancy.TenantTx) error {
		var err error
		shop, err = loadShop(r.Context(), tx)
		return err
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	m := Render(Message{Subject: subject, HTML: clean, Name: name, Shop: shop})
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"subject": m.Subject, "html": m.HTML, "text": m.Text, "clean": clean})
}

// ---------------------------------------------------------------- templates

// SavedTemplate is a shop's own template; Design a ready-made one.
type SavedTemplate struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Subject   string    `json:"subject"`
	HTML      string    `json:"html"`
	CreatedBy string    `json:"createdBy"`
	UpdatedAt time.Time `json:"updatedAt"`
}

const (
	qTplList = `SELECT t.id, t.name, t.subject, t.html, coalesce(u.name, 'Unknown'), t.updated_at FROM email_templates t
		LEFT JOIN users u ON u.id = t.created_by WHERE t.deleted_at IS NULL ORDER BY t.name, t.id LIMIT 200`
	qTplCount  = `SELECT count(*) FROM email_templates WHERE deleted_at IS NULL`
	qTplInsert = `INSERT INTO email_templates (name, subject, html, created_by) VALUES ($1, $2, $3, NULLIF($4, 0)) RETURNING id, updated_at`
	qTplUpdate = `UPDATE email_templates SET name = $2, subject = $3, html = $4, updated_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING updated_at`
	qTplDelete = `UPDATE email_templates SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`
	maxSaved   = 100
)

func (a *API) templates(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Ready []Design        `json:"ready"`
		Saved []SavedTemplate `json:"saved"`
	}{Ready: Designs, Saved: []SavedTemplate{}}
	err := a.ro(r, func(tx tenancy.TenantTx) error {
		rows, err := tx.Query(r.Context(), qTplList)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t SavedTemplate
			if err := rows.Scan(&t.ID, &t.Name, &t.Subject, &t.HTML, &t.CreatedBy, &t.UpdatedAt); err != nil {
				return err
			}
			out.Saved = append(out.Saved, t)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func parseTemplate(r *http.Request) (SavedTemplate, error) {
	var in struct {
		Name    string `json:"name"`
		Subject string `json:"subject"`
		HTML    string `json:"html"`
	}
	var t SavedTemplate
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return t, err
	}
	fields := map[string]string{}
	var err error
	if t.Name, err = oneLine("name", in.Name, 120, "Give the template a name."); err != nil {
		fields["name"] = apperrMsg(err)
	}
	if t.Subject, err = oneLine("subject", in.Subject, 200, "Write a subject line."); err != nil {
		fields["subject"] = apperrMsg(err)
	}
	if t.HTML, err = cleanHTML(in.HTML); err != nil {
		fields["html"] = apperrMsg(err)
	}
	if len(fields) > 0 {
		return t, apperr.Validation(fields)
	}
	return t, nil
}

func (a *API) createTemplate(w http.ResponseWriter, r *http.Request) {
	t, err := parseTemplate(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		var n int
		if err := tx.QueryRow(r.Context(), qTplCount).Scan(&n); err != nil {
			return err
		}
		if n >= maxSaved {
			return apperr.Conflict("template_limit", fmt.Sprintf("A shop can keep at most %d templates. Delete one first.", maxSaved))
		}
		if err := tx.QueryRow(r.Context(), qTplInsert, t.Name, t.Subject, t.HTML, principal(r).UserID).Scan(&t.ID, &t.UpdatedAt); err != nil {
			return err
		}
		return audit.Write(r.Context(), tx, a.meta(r, "campaign_template.create", "email_template", t.ID))
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, t)
}

func (a *API) updateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t, err := parseTemplate(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	t.ID = id
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		if err := tx.QueryRow(r.Context(), qTplUpdate, id, t.Name, t.Subject, t.HTML).Scan(&t.UpdatedAt); err != nil {
			return notFound(err)
		}
		return audit.Write(r.Context(), tx, a.meta(r, "campaign_template.update", "email_template", id))
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, t)
}

func (a *API) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	err = a.rw(r, func(tx tenancy.TenantTx) error {
		tag, err := tx.Exec(r.Context(), qTplDelete, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound()
		}
		return audit.Write(r.Context(), tx, a.meta(r, "campaign_template.delete", "email_template", id))
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ------------------------------------------------------------ unsubscribe

// unsubToken reads the token from ?t= (the link and the one-click POST).
func unsubToken(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("t"))
}

type unsubInfo struct {
	Unsubscribed
	Shop string `json:"shop"`
}

func (a *API) unsubscribeInfo(w http.ResponseWriter, r *http.Request) {
	var out unsubInfo
	err := a.ro(r, func(tx tenancy.TenantTx) error {
		var err error
		if _, out.Unsubscribed, err = LookupToken(r.Context(), tx, unsubToken(r)); err != nil {
			return err
		}
		shop, err := loadShop(r.Context(), tx)
		out.Shop = shop.Name
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (a *API) unsubscribe(w http.ResponseWriter, r *http.Request) {
	var out unsubInfo
	err := a.rw(r, func(tx tenancy.TenantTx) error {
		var err error
		meta := audit.Entry{IP: a.d.Network.ClientIP(r), UserAgent: r.UserAgent(), RequestID: httpx.RequestID(r.Context())}
		if out.Unsubscribed, err = Unsubscribe(r.Context(), tx, unsubToken(r), meta); err != nil {
			return err
		}
		shop, err := loadShop(r.Context(), tx)
		out.Shop = shop.Name
		return err
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}
