package partners

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/platform"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

func audit(ctx context.Context, tx tenancy.PlatformTx, a platform.Actor, m Meta, action, target string, before, after map[string]any) error {
	return platform.WriteAudit(ctx, tx, platform.AuditEntry{ActorID: a.UserID, ActorEmail: a.Email, Action: action, Target: target,
		Before: before, After: after, IP: m.IP, UserAgent: m.UserAgent, RequestID: m.RequestID})
}

func reasonText(s string, required bool) (string, error) {
	v, ok := cleanText(s, 0, 500)
	if !ok {
		return "", apperr.Invalid("note", "Use up to 500 characters.")
	}
	if required && v == "" {
		return "", apperr.Invalid("note", "Give a short reason.")
	}
	return v, nil
}

// Partner is an application or partner account as the console sees it.
type Partner struct {
	ID          int64      `json:"id"`
	Code        *string    `json:"code"`
	Status      string     `json:"status"`
	Name        string     `json:"name"`
	Phone       string     `json:"phone"`
	Email       string     `json:"email"`
	City        string     `json:"city"`
	State       string     `json:"state"`
	PartnerType string     `json:"partnerType"`
	Experience  string     `json:"experience"`
	Company     *string    `json:"company"`
	Categories  []string   `json:"categories"`
	SocialURL   *string    `json:"socialUrl"`
	Approach    string     `json:"approach"`
	ReviewNote  *string    `json:"reviewNote"`
	ReviewedBy  *string    `json:"reviewedBy"`
	ReviewedAt  *time.Time `json:"reviewedAt"`
	RuleID      *int64     `json:"ruleId"`
	PasswordSet bool       `json:"passwordSet"`
	LastLoginAt *time.Time `json:"lastLoginAt"`
	Leads       int        `json:"leads"`
	Converted   int        `json:"converted"`
	Earned      int64      `json:"earned"`
	Unpaid      int64      `json:"unpaid"` // pending + approved
	Paid        int64      `json:"paid"`
	CreatedAt   time.Time  `json:"createdAt"`
	// EmailVerifiedAt is when the applicant entered the emailed code (nil:
	// applied before codes existed).
	EmailVerifiedAt *time.Time `json:"emailVerifiedAt"`
	// ReferralLink is set on the detail of an approved partner.
	ReferralLink string `json:"referralLink,omitempty"`
}

const qPartners = `SELECT p.id, p.code, p.status, p.name, p.phone, p.email, p.email_verified_at, p.city, p.state, p.partner_type, p.experience, p.company,
	p.categories, p.social_url, p.approach, p.review_note, u.email::text, p.reviewed_at, p.rule_id, p.password_hash IS NOT NULL, p.last_login_at,
	(SELECT count(*) FROM platform.partner_leads l WHERE l.partner_id = p.id),
	(SELECT count(*) FROM platform.partner_leads l WHERE l.partner_id = p.id AND l.status = 'subscribed'),
	(SELECT coalesce(sum(amount_minor), 0) FROM platform.partner_commissions c WHERE c.partner_id = p.id AND c.status <> 'cancelled'),
	(SELECT coalesce(sum(amount_minor), 0) FROM platform.partner_commissions c WHERE c.partner_id = p.id AND c.status IN ('pending','approved')),
	(SELECT coalesce(sum(amount_minor), 0) FROM platform.partner_commissions c WHERE c.partner_id = p.id AND c.status = 'paid'),
	p.created_at
	FROM platform.partners p LEFT JOIN platform.platform_users u ON u.id = p.reviewed_by`

func scanPartner(row pgx.Row) (Partner, error) {
	var p Partner
	err := row.Scan(&p.ID, &p.Code, &p.Status, &p.Name, &p.Phone, &p.Email, &p.EmailVerifiedAt, &p.City, &p.State, &p.PartnerType, &p.Experience, &p.Company,
		&p.Categories, &p.SocialURL, &p.Approach, &p.ReviewNote, &p.ReviewedBy, &p.ReviewedAt, &p.RuleID, &p.PasswordSet, &p.LastLoginAt,
		&p.Leads, &p.Converted, &p.Earned, &p.Unpaid, &p.Paid, &p.CreatedAt)
	return p, err
}

// likePattern escapes q for ILIKE '%q%'.
func likePattern(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return ""
	}
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// ListPartners lists applications and partners. status filters ("" = all);
// q searches name, email, phone, city and code.
func (s *Service) ListPartners(ctx context.Context, status, q string) ([]Partner, error) {
	if status != "" && !slices.Contains([]string{StatusPending, StatusApproved, StatusRejected, StatusSuspended}, status) {
		return nil, apperr.Invalid("status", "Unknown status.")
	}
	out := []Partner{}
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		rows, err := tx.Query(ctx, qPartners+` WHERE ($1 = '' OR p.status = $1)
			AND ($2 = '' OR p.name ILIKE $2 OR p.email::text ILIKE $2 OR p.phone LIKE $2 OR p.city ILIKE $2 OR coalesce(p.code, '') ILIKE $2)
			ORDER BY p.created_at DESC, p.id DESC LIMIT 1000`, status, likePattern(q))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanPartner(rows)
			if err != nil {
				return err
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

// PartnerDetail is one partner with their leads, commissions and payouts.
type PartnerDetail struct {
	Partner
	Rule        *Rule        `json:"rule"`
	Customers   int          `json:"customers"` // successful customers now
	Tier        *TierStatus  `json:"tier"`
	Deductions  int64        `json:"deductions"` // refunds to take from the next payout
	Leads       []Lead       `json:"leadList"`
	Commissions []Commission `json:"commissions"`
	Payouts     []Payout     `json:"payouts"`
	Months      []MonthRow   `json:"months"`
}

// GetPartner returns a partner's detail.
func (s *Service) GetPartner(ctx context.Context, id int64) (PartnerDetail, error) {
	var out PartnerDetail
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		p, err := scanPartner(tx.QueryRow(ctx, qPartners+` WHERE p.id = $1`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		out.Partner = p
		if p.Code != nil {
			out.ReferralLink = s.ReferralLink(*p.Code)
		}
		if out.Rule, err = ruleFor(ctx, tx, id); err != nil {
			return err
		}
		if out.Customers, err = customersAt(ctx, tx, id, s.now()); err != nil {
			return err
		}
		out.Tier = tierStatus(out.Rule, out.Customers)
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(amount_minor), 0) FROM platform.partner_adjustments WHERE partner_id = $1 AND payout_id IS NULL`,
			id).Scan(&out.Deductions); err != nil {
			return err
		}
		out.Leads = []Lead{}
		rows, err := tx.Query(ctx, qLeads+` WHERE l.partner_id = $1 ORDER BY l.created_at DESC, l.id DESC LIMIT 1000`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			l, err := scanLead(rows)
			if err != nil {
				rows.Close()
				return err
			}
			out.Leads = append(out.Leads, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, qCommissions+` WHERE c.partner_id = $1 ORDER BY c.created_at DESC, c.id DESC LIMIT 1000`, id); err != nil {
			return err
		}
		if out.Commissions, err = collectCommissions(rows, false); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, qPayouts+` WHERE o.partner_id = $1 ORDER BY o.paid_on DESC, o.id DESC LIMIT 500`, id); err != nil {
			return err
		}
		if out.Payouts, err = collectPayouts(rows, false); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, qMonths, id, s.now()); err != nil {
			return err
		}
		defer rows.Close()
		out.Months, err = scanMonths(rows)
		return err
	})
	return out, err
}

// lockPartner loads a partner row for update.
func lockPartner(ctx context.Context, tx tenancy.PlatformTx, id int64) (status, name, email string, err error) {
	err = tx.QueryRow(ctx, `SELECT status, name, email FROM platform.partners WHERE id = $1 FOR UPDATE`, id).Scan(&status, &name, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.NotFound()
	}
	return
}

// SetupLink is returned once to the admin who approves (or re-sends): a
// copy of the set-password link. The emailed link is a separate token.
type SetupLink struct {
	Link      string    `json:"setupLink"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// issueSetup revokes open links, issues the copy link and queues the email.
func (s *Service) issueSetup(ctx context.Context, tx tenancy.PlatformTx, id int64, name, email string) (SetupLink, error) {
	if _, err := tx.Exec(ctx, `UPDATE platform.partner_tokens SET revoked_at = now() WHERE partner_id = $1 AND used_at IS NULL AND revoked_at IS NULL`, id); err != nil {
		return SetupLink{}, err
	}
	expires := s.now().Add(SetupLinkTTL)
	tok, err := IssueToken(ctx, tx, id, "setup", "copy", expires)
	if err != nil {
		return SetupLink{}, err
	}
	if err := s.queueLink(ctx, tx, id, email, name, "setup", expires); err != nil {
		return SetupLink{}, err
	}
	return SetupLink{Link: LinkURL(s.cfg.PublicScheme, s.cfg.BaseDomain, s.cfg.PublicPort, tok), ExpiresAt: expires}, nil
}

// Approve approves a pending application: it gets a partner code, and the
// applicant an email with a set-password link.
func (s *Service) Approve(ctx context.Context, a platform.Actor, id int64, note string, m Meta) (SetupLink, error) {
	note, err := reasonText(note, false)
	if err != nil {
		return SetupLink{}, err
	}
	var out SetupLink
	err = s.rw(ctx, func(tx tenancy.PlatformTx) error {
		status, name, email, err := lockPartner(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != StatusPending {
			return apperr.Conflict(apperr.CodeInvalidState, "Only a pending application can be approved.")
		}
		var code string
		for range 5 {
			code = newCode()
			var taken bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM platform.partners WHERE code = $1)`, code).Scan(&taken); err != nil {
				return err
			}
			if !taken {
				break
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partners SET status = 'approved', code = $2, review_note = NULLIF($3, ''),
			reviewed_by = $4, reviewed_at = now(), updated_at = now() WHERE id = $1`, id, code, note, a.UserID); err != nil {
			return err
		}
		if out, err = s.issueSetup(ctx, tx, id, name, email); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.approve", fmt.Sprintf("partner:%d", id), map[string]any{"status": status},
			map[string]any{"status": StatusApproved, "code": code, "note": note})
	})
	if err == nil {
		s.mailQueued(ctx)
	}
	return out, err
}

// Reject rejects a pending application and tells the applicant.
func (s *Service) Reject(ctx context.Context, a platform.Actor, id int64, note string, m Meta) error {
	note, err := reasonText(note, true)
	if err != nil {
		return err
	}
	err = s.rw(ctx, func(tx tenancy.PlatformTx) error {
		status, name, email, err := lockPartner(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != StatusPending {
			return apperr.Conflict(apperr.CodeInvalidState, "Only a pending application can be rejected.")
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partners SET status = 'rejected', review_note = $2, reviewed_by = $3, reviewed_at = now(),
			updated_at = now() WHERE id = $1`, id, note, a.UserID); err != nil {
			return err
		}
		if err := queueMail(ctx, tx, fmt.Sprintf("partner-rejected:%d", id), email, name, NoticeTemplate, NoticeMail{
			Name: name, Heading: "About your partner application",
			Lines: []string{
				"Thank you for your interest in the " + s.cfg.PlatformName + " partner program.",
				"We are not able to approve your application at this time.",
				"You are welcome to apply again later, or reply to this email if you have questions.",
			},
		}); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.reject", fmt.Sprintf("partner:%d", id), map[string]any{"status": status},
			map[string]any{"status": StatusRejected, "note": note})
	})
	if err == nil {
		s.mailQueued(ctx)
	}
	return err
}

// SetSuspended pauses an approved partner (ending their sessions) or
// reactivates a suspended one. A paused partner earns no new commissions
// until reactivated; payments in between are picked up then.
func (s *Service) SetSuspended(ctx context.Context, a platform.Actor, id int64, suspend bool, note string, m Meta) error {
	note, err := reasonText(note, suspend)
	if err != nil {
		return err
	}
	return s.rw(ctx, func(tx tenancy.PlatformTx) error {
		status, _, _, err := lockPartner(ctx, tx, id)
		if err != nil {
			return err
		}
		from, to, action := StatusApproved, StatusSuspended, "partner.suspend"
		if !suspend {
			from, to, action = StatusSuspended, StatusApproved, "partner.reactivate"
		}
		if status != from {
			return apperr.Conflict(apperr.CodeInvalidState, "The partner is "+status+".")
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partners SET status = $2, updated_at = now() WHERE id = $1`, id, to); err != nil {
			return err
		}
		if suspend {
			if _, err := tx.Exec(ctx, `UPDATE platform.partner_sessions SET revoked_at = now() WHERE partner_id = $1 AND revoked_at IS NULL`, id); err != nil {
				return err
			}
		}
		return audit(ctx, tx, a, m, action, fmt.Sprintf("partner:%d", id), map[string]any{"status": status}, map[string]any{"status": to, "note": note})
	})
}

// ResendSetup issues a new set-password link (old links stop working).
func (s *Service) ResendSetup(ctx context.Context, a platform.Actor, id int64, m Meta) (SetupLink, error) {
	var out SetupLink
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		status, name, email, err := lockPartner(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != StatusApproved {
			return apperr.Conflict(apperr.CodeInvalidState, "Only an approved partner can get a set-password link.")
		}
		if out, err = s.issueSetup(ctx, tx, id, name, email); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.setup_link", fmt.Sprintf("partner:%d", id), nil, nil)
	})
	if err == nil {
		s.mailQueued(ctx)
	}
	return out, err
}

// SetPartnerRule gives a partner their own rule (nil: the default rule).
func (s *Service) SetPartnerRule(ctx context.Context, a platform.Actor, id int64, ruleID *int64, m Meta) error {
	return s.rw(ctx, func(tx tenancy.PlatformTx) error {
		if _, _, _, err := lockPartner(ctx, tx, id); err != nil {
			return err
		}
		if ruleID != nil {
			var active bool
			err := tx.QueryRow(ctx, `SELECT active FROM platform.partner_commission_rules WHERE id = $1`, *ruleID).Scan(&active)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
				return apperr.Invalid("ruleId", "Choose an active rule.")
			}
			if err != nil {
				return err
			}
		}
		var before *int64
		if err := tx.QueryRow(ctx, `SELECT rule_id FROM platform.partners WHERE id = $1`, id).Scan(&before); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partners SET rule_id = $2, updated_at = now() WHERE id = $1`, id, ruleID); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.rule_set", fmt.Sprintf("partner:%d", id), map[string]any{"ruleId": before}, map[string]any{"ruleId": ruleID})
	})
}

// ---------------------------------------------------------------- leads

// AdminLead is a lead with its partner and linked shop.
type AdminLead struct {
	Lead
	PartnerID   int64   `json:"partnerId"`
	PartnerCode string  `json:"partnerCode"`
	PartnerName string  `json:"partnerName"`
	TenantID    *string `json:"tenantId"`
	TenantSlug  *string `json:"tenantSlug"`
}

const qAdminLeads = `SELECT l.id, l.source, l.business_name, l.owner_name, l.phone, l.email, l.city, l.category, l.outlets, l.demo,
	l.notes, l.status, l.status_note, l.demo_at, t.status,
	(SELECT coalesce(sum(c.amount_minor), 0) FROM platform.partner_commissions c WHERE c.lead_id = l.id AND c.status <> 'cancelled'),
	l.created_at, l.updated_at, p.id, coalesce(p.code, ''), p.name, l.tenant_id, t.slug::text
	FROM platform.partner_leads l JOIN platform.partners p ON p.id = l.partner_id LEFT JOIN platform.tenants t ON t.id = l.tenant_id`

func scanAdminLead(row pgx.Row) (AdminLead, error) {
	var l AdminLead
	err := row.Scan(&l.ID, &l.Source, &l.BusinessName, &l.OwnerName, &l.Phone, &l.Email, &l.City, &l.Category, &l.Outlets, &l.Demo,
		&l.Notes, &l.Status, &l.StatusNote, &l.DemoAt, &l.ShopStatus, &l.Earned, &l.CreatedAt, &l.UpdatedAt,
		&l.PartnerID, &l.PartnerCode, &l.PartnerName, &l.TenantID, &l.TenantSlug)
	return l, err
}

// ListLeads lists leads of every partner. status and partnerID filter (""
// and 0 = all); q searches business, owner, phone, city and partner code.
func (s *Service) ListLeads(ctx context.Context, status string, partnerID int64, q string) ([]AdminLead, error) {
	if status != "" && !slices.Contains(LeadStatuses, status) {
		return nil, apperr.Invalid("status", "Unknown status.")
	}
	out := []AdminLead{}
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		rows, err := tx.Query(ctx, qAdminLeads+` WHERE ($1 = '' OR l.status = $1) AND ($2 = 0 OR l.partner_id = $2)
			AND ($3 = '' OR l.business_name ILIKE $3 OR l.owner_name ILIKE $3 OR l.phone LIKE $3 OR coalesce(l.city, '') ILIKE $3
			  OR coalesce(p.code, '') ILIKE $3)
			ORDER BY l.created_at DESC, l.id DESC LIMIT 1000`, status, partnerID, likePattern(q))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			l, err := scanAdminLead(rows)
			if err != nil {
				return err
			}
			out = append(out, l)
		}
		return rows.Err()
	})
	return out, err
}

// LeadPatch changes a lead's progress. StatusNote is shown to the partner.
type LeadPatch struct {
	Status     *string    `json:"status"`
	StatusNote *string    `json:"statusNote"`
	DemoAt     *time.Time `json:"demoAt"`
	ClearDemo  bool       `json:"clearDemo"`
}

// UpdateLead applies a patch. "subscribed" is set by the commission run
// once a linked shop has paid, never by hand.
func (s *Service) UpdateLead(ctx context.Context, a platform.Actor, id int64, in LeadPatch, m Meta) (AdminLead, error) {
	var out AdminLead
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		before, err := scanAdminLead(tx.QueryRow(ctx, qAdminLeads+` WHERE l.id = $1 FOR UPDATE OF l`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		status, note, demoAt := before.Status, before.StatusNote, before.DemoAt
		if in.Status != nil && *in.Status != before.Status {
			if !slices.Contains(LeadStatuses, *in.Status) {
				return apperr.Invalid("status", "Unknown status.")
			}
			if *in.Status == "subscribed" {
				return apperr.Invalid("status", "A lead becomes subscribed on its own once its linked shop has paid.")
			}
			if before.Status == "subscribed" {
				return apperr.Conflict(apperr.CodeInvalidState, "This shop has paid; its lead stays subscribed.")
			}
			if before.Status == "expired" {
				return apperr.Conflict(apperr.CodeInvalidState,
					"This referral expired. It opens again only by linking a shop that was created within 30 days of the referral.")
			}
			status = *in.Status
		}
		if in.StatusNote != nil {
			v, ok := cleanText(*in.StatusNote, 0, 500)
			if !ok {
				return apperr.Invalid("statusNote", "Use up to 500 characters.")
			}
			note = nullIfEmpty(v)
		}
		if in.ClearDemo {
			demoAt = nil
		} else if in.DemoAt != nil {
			demoAt = in.DemoAt
		}
		_, err = tx.Exec(ctx, `UPDATE platform.partner_leads SET status = $2, status_note = $3, demo_at = $4, updated_at = now() WHERE id = $1`,
			id, status, note, demoAt)
		if isUnique(err, "") {
			return apperr.Conflict(apperr.CodeConflict, "Another open lead has this mobile number or email, so this one cannot be reopened.")
		}
		if err != nil {
			return err
		}
		if out, err = scanAdminLead(tx.QueryRow(ctx, qAdminLeads+` WHERE l.id = $1`, id)); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.lead_update", "partner_lead:"+strconv.FormatInt(id, 10),
			map[string]any{"status": before.Status, "statusNote": before.StatusNote, "demoAt": before.DemoAt},
			map[string]any{"status": out.Status, "statusNote": out.StatusNote, "demoAt": out.DemoAt})
	})
	return out, err
}

// LinkLead links a lead to the shop it became (by slug), or unlinks it
// (empty slug). Commissions follow the linked shop's paid invoices. A lead
// with commissions cannot be unlinked or moved.
func (s *Service) LinkLead(ctx context.Context, a platform.Actor, id int64, slug string, m Meta) (AdminLead, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	var out AdminLead
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		before, err := scanAdminLead(tx.QueryRow(ctx, qAdminLeads+` WHERE l.id = $1 FOR UPDATE OF l`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		var commissions int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM platform.partner_commissions WHERE lead_id = $1`, id).Scan(&commissions); err != nil {
			return err
		}
		if commissions > 0 {
			return apperr.Conflict(apperr.CodeInvalidState, "This lead already has commissions, so its shop cannot change.")
		}
		var tenantID, tenantStatus *string
		if slug != "" {
			if before.Status == "lost" || before.Status == "rejected" {
				return apperr.Conflict(apperr.CodeInvalidState, "This lead is closed. Reopen it before linking a shop.")
			}
			var (
				tid, tst, ownerEmail string
				created              time.Time
			)
			err := tx.QueryRow(ctx, `SELECT id, status, owner_email::text, created_at FROM platform.tenants
				WHERE slug = $1 AND status NOT IN ('deleted','pending_deletion')`, slug).Scan(&tid, &tst, &ownerEmail, &created)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Invalid("slug", "No shop has this address.")
			}
			if err != nil {
				return err
			}
			// The referral tracking period: the shop must be new, made after
			// the referral and within LeadWindow of it.
			if created.Before(before.CreatedAt) {
				return apperr.Invalid("slug", "This shop was created before the referral, so it cannot be credited to it.")
			}
			if created.After(before.CreatedAt.Add(LeadWindow)) {
				return apperr.Invalid("slug", "This shop was created more than 30 days after the referral, so the referral has expired.")
			}
			if self, err := ownShop(ctx, tx, before.PartnerID, tid, ownerEmail); err != nil {
				return err
			} else if self {
				return apperr.Invalid("slug", "This shop's owner contact is the partner's own mobile number or email. Partners cannot refer their own business.")
			}
			tenantID, tenantStatus = &tid, &tst
		}
		status := before.Status
		if tenantStatus != nil && (status == "expired" || slices.Contains([]string{"new", "contacted", "demo_scheduled", "demo_done"}, status)) {
			status = "trial"
		}
		_, err = tx.Exec(ctx, `UPDATE platform.partner_leads SET tenant_id = $2, status = $3, updated_at = now() WHERE id = $1`, id, tenantID, status)
		if isUnique(err, "partner_leads_tenant_id_key") {
			return apperr.Invalid("slug", "This shop is already linked to another lead.")
		}
		if isUnique(err, "") {
			return apperr.Conflict(apperr.CodeConflict, "After this referral expired, the business was referred again. Link the shop to the newer lead.")
		}
		if err != nil {
			return err
		}
		if out, err = scanAdminLead(tx.QueryRow(ctx, qAdminLeads+` WHERE l.id = $1`, id)); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.lead_link", "partner_lead:"+strconv.FormatInt(id, 10),
			map[string]any{"tenantId": before.TenantID}, map[string]any{"tenantId": tenantID})
	})
	return out, err
}

// ownShop reports whether a shop's owner contacts (the owner email and
// the contacts saved in the console) include the partner's own mobile
// number or email.
func ownShop(ctx context.Context, tx tenancy.PlatformTx, partnerID int64, tenantID, ownerEmail string) (bool, error) {
	var phone, email string
	if err := tx.QueryRow(ctx, `SELECT phone, email::text FROM platform.partners WHERE id = $1`, partnerID).Scan(&phone, &email); err != nil {
		return false, err
	}
	if strings.EqualFold(ownerEmail, email) {
		return true, nil
	}
	rows, err := tx.Query(ctx, `SELECT coalesce(email::text, ''), coalesce(phone, '') FROM platform.tenant_contacts WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var ce, cp string
		if err := rows.Scan(&ce, &cp); err != nil {
			return false, err
		}
		if n, ok := NormalizeMobile(cp); (ok && n == phone) || (ce != "" && strings.EqualFold(ce, email)) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ---------------------------------------------------------------- money

// ListCommissions lists commissions; status and partnerID filter.
func (s *Service) ListCommissions(ctx context.Context, status string, partnerID int64) ([]Commission, error) {
	if status != "" && !slices.Contains([]string{CommissionPending, CommissionApproved, CommissionPaid, CommissionCancelled}, status) {
		return nil, apperr.Invalid("status", "Unknown status.")
	}
	var out []Commission
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		rows, err := tx.Query(ctx, qCommissions+` WHERE ($1 = '' OR c.status = $1) AND ($2 = 0 OR c.partner_id = $2)
			ORDER BY c.created_at DESC, c.id DESC LIMIT 2000`, status, partnerID)
		if err != nil {
			return err
		}
		out, err = collectCommissions(rows, false)
		return err
	})
	return out, err
}

// ApproveCommissions marks pending commissions approved (ready to pay).
// Commissions still in their refund hold are left pending.
func (s *Service) ApproveCommissions(ctx context.Context, a platform.Actor, ids []int64, m Meta) (int, error) {
	if len(ids) == 0 || len(ids) > 500 {
		return 0, apperr.Invalid("ids", "Choose between 1 and 500 commissions.")
	}
	var n int
	err := s.rw(ctx, func(tx tenancy.PlatformTx) error {
		tag, err := tx.Exec(ctx, `UPDATE platform.partner_commissions SET status = 'approved', approved_by = $2, approved_at = now(), updated_at = now()
			WHERE id = ANY($1) AND status = 'pending' AND hold_until <= $3`, ids, a.UserID, s.now())
		if err != nil {
			return err
		}
		n = int(tag.RowsAffected())
		return audit(ctx, tx, a, m, "partner.commission_approve", "partner_commissions", nil, map[string]any{"ids": ids, "approved": n})
	})
	return n, err
}

// CancelCommission cancels a commission that is not paid yet.
func (s *Service) CancelCommission(ctx context.Context, a platform.Actor, id int64, reason string, m Meta) error {
	reason, err := reasonText(reason, true)
	if err != nil {
		return err
	}
	if len([]rune(reason)) > 300 {
		return apperr.Invalid("note", "Use up to 300 characters.")
	}
	return s.rw(ctx, func(tx tenancy.PlatformTx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM platform.partner_commissions WHERE id = $1 FOR UPDATE`, id).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if status != CommissionPending && status != CommissionApproved {
			return apperr.Conflict(apperr.CodeInvalidState, "Only a pending or approved commission can be cancelled.")
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partner_commissions SET status = 'cancelled', cancel_reason = $2, updated_at = now() WHERE id = $1`,
			id, reason); err != nil {
			return err
		}
		return audit(ctx, tx, a, m, "partner.commission_cancel", fmt.Sprintf("partner_commission:%d", id),
			map[string]any{"status": status}, map[string]any{"status": CommissionCancelled, "reason": reason})
	})
}

// PayoutInput records a payment of approved commissions to one partner.
type PayoutInput struct {
	PartnerID     int64   `json:"partnerId"`
	CommissionIDs []int64 `json:"commissionIds"`
	Method        string  `json:"method"`
	Reference     string  `json:"reference"`
	Note          string  `json:"note"`
	PaidOn        string  `json:"paidOn"` // YYYY-MM-DD
}

// CreatePayout records a payout: every chosen commission must be approved
// and belong to the partner. The payout is their sum less the partner's
// open refund recoveries, and must be at least MinPayoutMinor.
func (s *Service) CreatePayout(ctx context.Context, a platform.Actor, in PayoutInput, m Meta) (Payout, error) {
	f := map[string]string{}
	if len(in.CommissionIDs) == 0 || len(in.CommissionIDs) > 500 {
		f["commissionIds"] = "Choose the approved commissions this payment covers."
	}
	if !slices.Contains(PayoutMethods, in.Method) {
		f["method"] = "Choose how you paid."
	}
	ref, ok := cleanLine(in.Reference, 1, 100)
	if !ok {
		f["reference"] = "Enter the payment reference (UTR, cheque number, ...)."
	}
	note, ok := cleanText(in.Note, 0, 500)
	if !ok {
		f["note"] = "Use up to 500 characters."
	}
	paidOn, err := time.Parse(time.DateOnly, in.PaidOn)
	if err != nil || paidOn.After(s.now().Add(24*time.Hour)) || paidOn.Before(s.now().AddDate(-1, 0, 0)) {
		f["paidOn"] = "Enter the payment date (not in the future, within the last year)."
	}
	if err := apperr.Fields(f); err != nil {
		return Payout{}, err
	}
	var out Payout
	err = s.rw(ctx, func(tx tenancy.PlatformTx) error {
		if status, _, _, err := lockPartner(ctx, tx, in.PartnerID); err != nil {
			return err
		} else if status != StatusApproved && status != StatusSuspended {
			return apperr.Conflict(apperr.CodeInvalidState, "This partner cannot be paid.")
		}
		var (
			n        int
			sum      int64
			currency string
			currs    int
		)
		if err := tx.QueryRow(ctx, `SELECT count(*), coalesce(sum(amount_minor), 0), coalesce(min(currency), ''), count(DISTINCT currency)
			FROM (SELECT amount_minor, currency FROM platform.partner_commissions
			      WHERE id = ANY($1) AND partner_id = $2 AND status = 'approved' FOR UPDATE) c`,
			in.CommissionIDs, in.PartnerID).Scan(&n, &sum, &currency, &currs); err != nil {
			return err
		}
		if n != len(slices.Compact(slices.Sorted(slices.Values(in.CommissionIDs)))) {
			return apperr.Invalid("commissionIds", "Every commission must be approved, unpaid and belong to this partner.")
		}
		if currs != 1 {
			return apperr.Invalid("commissionIds", "Pay commissions of one currency at a time.")
		}
		var deducted int64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(amount_minor), 0) FROM (SELECT amount_minor FROM platform.partner_adjustments
			WHERE partner_id = $1 AND payout_id IS NULL AND currency = $2 FOR UPDATE) a`, in.PartnerID, currency).Scan(&deducted); err != nil {
			return err
		}
		if net := sum - deducted; net < MinPayoutMinor {
			msg := fmt.Sprintf("A payout must be at least %s. These commissions come to %s", rupees(MinPayoutMinor), rupees(sum))
			if deducted > 0 {
				msg += fmt.Sprintf(", less %s of refunds to recover", rupees(deducted))
			}
			return apperr.Invalid("commissionIds", msg+".")
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO platform.partner_payouts (partner_id, amount_minor, deducted_minor, currency, method, reference, note, paid_on, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9) RETURNING id`,
			in.PartnerID, sum-deducted, deducted, currency, in.Method, ref, note, paidOn, a.UserID).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partner_commissions SET status = 'paid', payout_id = $2, updated_at = now()
			WHERE id = ANY($1) AND partner_id = $3 AND status = 'approved'`, in.CommissionIDs, id, in.PartnerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE platform.partner_adjustments SET payout_id = $2 WHERE partner_id = $1 AND payout_id IS NULL AND currency = $3`,
			in.PartnerID, id, currency); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, qPayouts+` WHERE o.id = $1`, id)
		if err != nil {
			return err
		}
		list, err := collectPayouts(rows, false)
		if err != nil {
			return err
		}
		out = list[0]
		return audit(ctx, tx, a, m, "partner.payout", fmt.Sprintf("partner:%d", in.PartnerID), nil,
			map[string]any{"payoutId": id, "amountMinor": sum - deducted, "deductedMinor": deducted, "currency": currency, "method": in.Method, "commissions": n})
	})
	return out, err
}

// ListPayouts lists payouts (partnerID 0 = all).
func (s *Service) ListPayouts(ctx context.Context, partnerID int64) ([]Payout, error) {
	var out []Payout
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		rows, err := tx.Query(ctx, qPayouts+` WHERE ($1 = 0 OR o.partner_id = $1) ORDER BY o.paid_on DESC, o.id DESC LIMIT 2000`, partnerID)
		if err != nil {
			return err
		}
		out, err = collectPayouts(rows, false)
		return err
	})
	return out, err
}

// Report is the program overview.
type Report struct {
	Applications map[string]int `json:"applications"` // by status
	Leads        map[string]int `json:"leads"`        // by status
	Money        Money          `json:"money"`
	Months       []MonthRow     `json:"months"`
	Top          []Partner      `json:"partners"` // approved and suspended partners, most earned first
}

// Report returns the program's numbers.
func (s *Service) Report(ctx context.Context) (Report, error) {
	out := Report{Applications: map[string]int{}, Leads: map[string]int{}, Months: []MonthRow{}, Top: []Partner{}}
	err := s.ro(ctx, func(tx tenancy.PlatformTx) error {
		collect := func(rows pgx.Rows, into map[string]int) error {
			defer rows.Close()
			for rows.Next() {
				var k string
				var n int
				if err := rows.Scan(&k, &n); err != nil {
					return err
				}
				into[k] = n
			}
			return rows.Err()
		}
		rows, err := tx.Query(ctx, `SELECT status, count(*) FROM platform.partners GROUP BY status`)
		if err != nil {
			return err
		}
		if err := collect(rows, out.Applications); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, `SELECT status, count(*) FROM platform.partner_leads GROUP BY status`); err != nil {
			return err
		}
		if err := collect(rows, out.Leads); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT
			coalesce(sum(amount_minor) FILTER (WHERE status <> 'cancelled'), 0),
			coalesce(sum(amount_minor) FILTER (WHERE status = 'pending'), 0),
			coalesce(sum(amount_minor) FILTER (WHERE status = 'pending' AND hold_until > $1), 0),
			coalesce(sum(amount_minor) FILTER (WHERE status = 'approved'), 0),
			coalesce(sum(amount_minor) FILTER (WHERE status = 'paid'), 0),
			(SELECT coalesce(sum(amount_minor), 0) FROM platform.partner_adjustments WHERE payout_id IS NULL)
			FROM platform.partner_commissions`, s.now()).Scan(&out.Money.Earned, &out.Money.Pending, &out.Money.OnHold, &out.Money.Approved,
			&out.Money.Paid, &out.Money.Deductions); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `WITH m AS (
			SELECT generate_series(date_trunc('month', $1::timestamptz) - interval '11 months', date_trunc('month', $1::timestamptz), interval '1 month') AS month)
			SELECT to_char(m.month, 'YYYY-MM'),
			  (SELECT count(*) FROM platform.partner_leads l WHERE date_trunc('month', l.created_at) = m.month),
			  (SELECT count(*) FROM platform.partner_leads l WHERE l.status = 'subscribed' AND date_trunc('month', l.created_at) = m.month),
			  (SELECT coalesce(sum(c.amount_minor), 0) FROM platform.partner_commissions c WHERE c.status <> 'cancelled'
			     AND date_trunc('month', c.created_at) = m.month)
			FROM m ORDER BY m.month`, s.now())
		if err != nil {
			return err
		}
		if out.Months, err = scanMonths(rows); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		// Ordered by earned (column 23), then leads (21).
		if rows, err = tx.Query(ctx, qPartners+` WHERE p.status IN ('approved','suspended') ORDER BY 23 DESC, 21 DESC, 1 LIMIT 200`); err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanPartner(rows)
			if err != nil {
				return err
			}
			out.Top = append(out.Top, p)
		}
		return rows.Err()
	})
	return out, err
}
