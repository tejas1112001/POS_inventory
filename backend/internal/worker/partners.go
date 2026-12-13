package worker

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/mailer"
	"github.com/tejas1112001/POS_inventory/backend/internal/mailtmpl"
	"github.com/tejas1112001/POS_inventory/backend/internal/partners"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// deliverPartnerLink emails a partner's set-password or reset link. As for
// console invites, the emailed token is issued now, at send time, so no
// clear token is ever stored; nothing is sent when the partner is no
// longer approved or the link would already have expired.
func (m *Mailer) deliverPartnerLink(ctx context.Context, r row) outcome {
	var d partners.LinkMail
	if err := json.Unmarshal(r.data, &d); err != nil || d.PartnerID <= 0 || (d.Purpose != "setup" && d.Purpose != "reset") {
		return outcome{status: "dead", class: "permanent", detail: "bad partner link data"}
	}
	if !d.ExpiresAt.After(time.Now()) {
		return outcome{status: "cancel", detail: "link expired"}
	}
	var name, token string
	err := m.c.Jobs.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		if err := tx.QueryRow(ctx, `SELECT name FROM platform.partners WHERE id = $1 AND status = 'approved'`, d.PartnerID).Scan(&name); err != nil {
			return err
		}
		var err error
		token, err = partners.IssueToken(ctx, tx, d.PartnerID, d.Purpose, "email", d.ExpiresAt)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return outcome{status: "cancel", detail: "partner not approved"}
	}
	if err != nil {
		return outcome{status: "retry", class: "transient", detail: "partner lookup failed", retryAt: time.Now().Add(backoff(r.attempts))}
	}
	rendered, err := mailtmpl.RenderPartnerLink(mailtmpl.PartnerLink{PlatformName: m.c.PlatformName, Name: name, Reset: d.Purpose == "reset",
		Link: partners.LinkURL(m.c.PublicScheme, m.c.BaseDomain, m.c.PublicPort, token), Expires: humanize(time.Until(d.ExpiresAt))})
	if err != nil {
		return outcome{status: "dead", class: "permanent", detail: "template failed"}
	}
	return m.sendPlatformNotice(ctx, r, rendered, mailer.Address{})
}

// deliverPartnerCode emails the code that proves an applicant's address.
// The code is made now, at send time, so no clear code is ever stored.
func (m *Mailer) deliverPartnerCode(ctx context.Context, r row) outcome {
	var d partners.CodeMail
	if err := json.Unmarshal(r.data, &d); err != nil || d.CodeID <= 0 {
		return outcome{status: "dead", class: "permanent", detail: "bad partner code data"}
	}
	var (
		code    string
		expires time.Time
	)
	err := m.c.Jobs.InPlatformTx(ctx, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		var err error
		code, expires, err = partners.IssueEmailCode(ctx, tx, d.CodeID, time.Now())
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return outcome{status: "cancel", detail: "code expired or used"}
	}
	if err != nil {
		return outcome{status: "retry", class: "transient", detail: "partner code not issued", retryAt: time.Now().Add(backoff(r.attempts))}
	}
	rendered, err := mailtmpl.RenderPartnerCode(mailtmpl.PartnerCode{PlatformName: m.c.PlatformName, Code: code,
		Expires: humanize(time.Until(expires).Round(time.Minute))})
	if err != nil {
		return outcome{status: "dead", class: "permanent", detail: "template failed"}
	}
	return m.sendPlatformNotice(ctx, r, rendered, mailer.Address{})
}

// deliverPartnerNotice emails a short notice to an applicant or partner.
func (m *Mailer) deliverPartnerNotice(ctx context.Context, r row) outcome {
	var d partners.NoticeMail
	if err := json.Unmarshal(r.data, &d); err != nil || d.Heading == "" {
		return outcome{status: "dead", class: "permanent", detail: "bad notice data"}
	}
	rendered, err := mailtmpl.RenderPartnerNotice(m.c.PlatformName, mailtmpl.PlatformUserNotice{Name: d.Name, Heading: d.Heading, Lines: d.Lines})
	if err != nil {
		return outcome{status: "dead", class: "permanent", detail: "template failed"}
	}
	return m.sendPlatformNotice(ctx, r, rendered, mailer.Address{})
}
