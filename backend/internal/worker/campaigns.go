package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/riverqueue/river"

	"github.com/tejas1112001/POS_inventory/backend/internal/campaigns"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Email campaigns (docs/EMAIL_CAMPAIGNS.md). A campaign job ticks one
// shop's campaigns: it starts the due ones and queues the next few emails,
// then asks for the next tick (every minute while one is sending, or at
// the next scheduled time). The hourly sweep ticks every shop, so a lost
// job only delays a campaign.

// JobCampaignSweep is the hourly sweep's periodic job name.
const JobCampaignSweep = "campaign_sweep"

// CampaignArgs ticks one shop's campaigns. At (Unix minutes) is part of
// the arguments so that ticks for different minutes do not collapse into
// one, while several asks for the same minute do.
type CampaignArgs struct {
	TenantID string `json:"tenant_id"`
	At       int64  `json:"at"`
}

// Kind implements river.JobArgs.
func (CampaignArgs) Kind() string { return "campaign_tick" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (CampaignArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueTenantMaintenance, UniqueOpts: unique(), MaxAttempts: 3}
}

type campaignWorker struct {
	river.WorkerDefaults[CampaignArgs]
	w *Worker
}

func (k *campaignWorker) Work(ctx context.Context, job *river.Job[CampaignArgs]) error {
	t, err := k.w.cfg.Registry.ByID(ctx, job.Args.TenantID)
	if err != nil {
		return nil // tenant gone or not active
	}
	res, err := k.w.maint.TickCampaigns(ctx, t, time.Now())
	if err != nil {
		return k.w.observe("campaign_tick", err)
	}
	if res.Next != nil {
		k.w.CampaignsDue(ctx, t, *res.Next)
	}
	return nil
}

func (k *campaignWorker) Timeout(*river.Job[CampaignArgs]) time.Duration { return 5 * time.Minute }

// CampaignsDue asks for a tick of the shop's campaigns at the given time.
func (w *Worker) CampaignsDue(ctx context.Context, t tenancy.Tenant, at time.Time) {
	at = at.Truncate(time.Minute)
	opts := &river.InsertOpts{ScheduledAt: at}
	if _, err := w.client.Insert(ctx, CampaignArgs{TenantID: t.ID, At: at.Unix() / 60}, opts); err != nil {
		w.cfg.Log.WarnContext(ctx, "campaign tick not queued; the hourly sweep will pick it up",
			slog.String("tenant_id", t.ID), slog.Any("err", err))
	}
}

// TickCampaigns runs one tick for one shop, in its session.
func (m *Maintenance) TickCampaigns(ctx context.Context, t tenancy.Tenant, now time.Time) (campaigns.TickResult, error) {
	var res campaigns.TickResult
	err := m.Jobs.InTenantTx(ctx, t, tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.TenantTx) error {
		var err error
		res, err = campaigns.Tick(ctx, tx, now)
		return err
	})
	if err == nil && (res.Started > 0 || res.Queued > 0 || res.Finished > 0) {
		m.Log.InfoContext(ctx, "campaigns ticked", slog.String("tenant_id", t.ID), slog.Int("started", res.Started),
			slog.Int("queued", res.Queued), slog.Int("finished", res.Finished))
	}
	return res, err
}

// SweepCampaigns ticks every shop once and asks for the next ticks.
func (m *Maintenance) SweepCampaigns(ctx context.Context, due func(context.Context, tenancy.Tenant, time.Time)) (int64, error) {
	return m.eachTenant(ctx, JobCampaignSweep, func(ctx context.Context, t tenancy.Tenant) (int64, error) {
		res, err := m.TickCampaigns(ctx, t, time.Now())
		if err != nil {
			return 0, err
		}
		if res.Next != nil && due != nil {
			due(ctx, t, *res.Next)
		}
		return int64(res.Queued), nil
	})
}

// buildCampaign renders one campaign email (or a test) for its customer.
func (m *Mailer) buildCampaign(ctx context.Context, st *tenantState, r row, c *content) error {
	var d campaigns.EmailData
	if err := json.Unmarshal(r.data, &d); err != nil || d.CampaignID <= 0 || (!d.Test && (d.CustomerID <= 0 || d.Token == "")) {
		return fmt.Errorf("%w: bad campaign data", errCancel)
	}
	var subject, html string
	if err := m.c.Jobs.InTenantTx(ctx, st.t, tenancy.TxOptions{Access: tenancy.ReadOnly}, func(tx tenancy.TenantTx) error {
		var err error
		subject, html, err = campaigns.ForEmail(ctx, tx, d)
		return err
	}); err != nil {
		if errors.Is(err, campaigns.ErrNotNeeded) {
			return fmt.Errorf("%w: campaign stopped or customer unsubscribed", errCancel)
		}
		return err
	}
	base := m.tenantURL(st.t)
	token := d.Token
	if d.Test {
		token = "test"
		subject = "[Test] " + subject
	}
	shop := campaigns.Shop{Name: st.biz.Name}
	for _, f := range []struct {
		dst *string
		v   *string
	}{{&shop.Address, st.biz.Address}, {&shop.Phone, st.biz.Phone}, {&shop.Email, st.biz.Email}} {
		if f.v != nil {
			*f.dst = *f.v
		}
	}
	q := url.Values{"t": {token}}.Encode()
	name := c.to.Name
	if d.Test {
		name = "Asha Sharma" // a sample, so the merge fields show
	}
	c.rendered = campaigns.Render(campaigns.Message{Subject: subject, HTML: html, Name: name, Shop: shop,
		BaseURL: base, Unsubscribe: base + "/unsubscribe?" + q})
	if !d.Test {
		// RFC 8058 one-click unsubscribe (Gmail and Yahoo bulk-sender rules).
		c.headers = map[string]string{
			"List-Unsubscribe":      "<" + base + "/api/public/unsubscribe?" + q + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		}
	}
	return nil
}
