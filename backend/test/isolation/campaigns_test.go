//go:build integration

package isolation

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
)

// Email campaigns (docs/EMAIL_CAMPAIGNS.md): only customers who agreed to
// offers, only through the shop's own SMTP, honest statuses, a working
// unsubscribe link, and nothing crosses to another shop.

func campaignTenant(t *testing.T, l string) tenancy.Tenant {
	t.Helper()
	tn, err := theApp.Registry().ByID(context.Background(), tenants[l].ID)
	require.NoError(t, err)
	return tn
}

// tickUntil ticks the shop's campaigns until the campaign has the status.
func tickUntil(t *testing.T, l string, tok string, id any, status string) resp {
	t.Helper()
	tn := campaignTenant(t, l)
	deadline := time.Now().Add(30 * time.Second)
	var c resp
	for time.Now().Before(deadline) {
		_, err := theApp.Worker().Maintenance().TickCampaigns(context.Background(), tn, time.Now())
		require.NoError(t, err)
		c = get(t, tenants[l].Host, fmt.Sprintf("/api/campaigns/%v", id), tok)
		require.Equal(t, 200, c.Code, c.Raw)
		if c.Body["status"] == status && c.Body["stats"].(map[string]any)["waiting"] == float64(0) {
			return c
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("campaign %v not %s: %s", id, status, c.Raw)
	return c
}

func TestEmailCampaigns(t *testing.T) {
	ctx := context.Background()
	// A shop of its own, so a and b keep their mail settings.
	l := billingTenant(t, "campaign-shop")
	tok, _ := ownerLogin(t, l)
	host := tenants[l].Host
	smtpSrv.FailAt("AUTH", "")
	smtpSrv.FailAt("RCPT", "")
	smtpSrv.FailAt("DATA", "")
	sb := smtpBody()
	sb["fromName"] = "Camp Shop"
	require.Equal(t, 200, do(t, rq{method: "PUT", host: host, path: "/api/settings/email", token: tok, body: sb}).Code)
	require.Equal(t, true, do(t, rq{method: "POST", host: host, path: "/api/settings/email/test", token: tok, body: map[string]any{}}).Body["ok"])
	require.Equal(t, 200, do(t, rq{method: "PUT", host: host, path: "/api/settings", token: tok, body: map[string]any{"businessName": "Camp Shop"}}).Code)
	call := func(method, path string, body any) resp {
		return do(t, rq{method: method, host: host, path: path, token: tok, body: body})
	}
	stamp := time.Now().UnixNano()
	customer := func(name, email string, consent bool) float64 {
		body := map[string]any{"name": fmt.Sprintf("%s %d", name, stamp), "phone": "9800000001", "email": email, "marketingConsent": consent}
		r := call("POST", "/api/customers", body)
		require.Equal(t, 201, r.Code, r.Raw)
		require.Equal(t, consent, r.Body["marketingConsent"])
		return r.Body["id"].(float64)
	}
	ravi := uniqueAddr("camp-ravi")
	meena := uniqueAddr("camp-meena")
	cRavi := customer("Ravi", ravi, true)
	cMeena := customer("Meena", meena, true)
	cNo := customer("Noconsent", uniqueAddr("camp-no"), false)
	customer("Nomail", "", true)

	// The other shop's agreeing customer: its ID means nothing in this shop.
	// A second shop of its own (a and b keep their customer counts).
	o := billingTenant(t, "campaign-other")
	atok, _ := ownerLogin(t, o)
	aCust := do(t, rq{method: "POST", host: tenants[o].Host, path: "/api/customers", token: atok,
		body: map[string]any{"name": fmt.Sprintf("Other shop %d", stamp), "phone": "9800000001", "email": uniqueAddr("camp-a"), "marketingConsent": true}})
	require.Equal(t, 201, aCust.Code, aCust.Raw)

	// Only agreeing customers with an address can be chosen.
	aud := get(t, host, "/api/campaigns/audience?page=1&limit=50&search="+url.QueryEscape(fmt.Sprint(stamp)), tok)
	require.Equal(t, 200, aud.Code, aud.Raw)
	require.Equal(t, float64(2), aud.Body["pagination"].(map[string]any)["total"], aud.Raw)
	require.Contains(t, aud.Raw, ravi)
	require.NotContains(t, aud.Raw, "Noconsent")
	require.NotContains(t, aud.Raw, "Other shop")

	// Validation and cleaning.
	bad := call("POST", "/api/campaigns", map[string]any{"name": "x", "subject": "a\r\nBcc: x@evil.test", "html": "<script>x()</script>"})
	require.Equal(t, 400, bad.Code, bad.Raw)
	require.Contains(t, bad.Raw, "subject")
	require.Contains(t, bad.Raw, "html")
	c := call("POST", "/api/campaigns", map[string]any{"name": "Diwali", "subject": "Happy Diwali {{name}}",
		"html": `<p onclick="x()">Dear {{name}}, love from {{shop}}</p><script>steal()</script>`, "audience": "selected",
		"customerIds": []any{cRavi, cMeena, cNo, aCust.Body["id"]}})
	require.Equal(t, 201, c.Code, c.Raw)
	require.Equal(t, "draft", c.Body["status"])
	require.Equal(t, `<p>Dear {{name}}, love from {{shop}}</p>`, c.Body["html"])
	id := c.Body["id"]
	pv := call("POST", "/api/campaigns/preview", map[string]any{"subject": "Hi {{name}}", "html": c.Body["html"]})
	require.Equal(t, 200, pv.Code, pv.Raw)
	require.Equal(t, "Hi Asha Sharma", pv.Body["subject"])
	require.Contains(t, pv.Body["html"], "Dear Asha Sharma, love from Camp Shop")
	require.Contains(t, pv.Body["html"], "Unsubscribe")

	// The other shop has no SMTP of its own: it cannot send (never through the platform).
	ac := do(t, rq{method: "POST", host: tenants[o].Host, path: "/api/campaigns", token: atok,
		body: map[string]any{"name": "A", "subject": "A", "html": "<p>A</p>", "audience": "all"}})
	require.Equal(t, 201, ac.Code, ac.Raw)
	as := do(t, rq{method: "POST", host: tenants[o].Host, path: fmt.Sprintf("/api/campaigns/%v/send", ac.Body["id"]), token: atok, body: map[string]any{}})
	require.Equal(t, 409, as.Code, as.Raw)
	require.Contains(t, as.Raw, "campaign_no_sender")
	// The other shop's campaign with the same number is its own (each shop has
	// its own tables); B's never shows there.
	require.NotContains(t, get(t, tenants[o].Host, fmt.Sprintf("/api/campaigns/%v", id), atok).Raw, "Diwali")
	require.NotContains(t, get(t, tenants[o].Host, "/api/campaigns", atok).Raw, "Diwali")

	// Send now: the agreeing customers get it from the shop's own mailbox.
	s := call("POST", fmt.Sprintf("/api/campaigns/%v/send", id), map[string]any{})
	require.Equal(t, 200, s.Code, s.Raw)
	require.Equal(t, "scheduled", s.Body["status"])
	require.Equal(t, 409, call("PUT", fmt.Sprintf("/api/campaigns/%v", id), map[string]any{"name": "x", "subject": "x", "html": "<p>x</p>"}).Code,
		"a scheduled campaign is not edited")
	done := tickUntil(t, l, tok, id, "sent")
	stats := done.Body["stats"].(map[string]any)
	require.Equal(t, float64(2), stats["total"], done.Raw)
	require.Equal(t, float64(2), stats["sent"], done.Raw)
	m := waitMail(t, smtpSrv, ravi)
	require.Equal(t, `"Camp Shop" <shop@iso-b.test>`, m.Header.Get("From"))
	require.Contains(t, m.Header.Get("Subject"), "Happy Diwali Ravi")
	require.Contains(t, m.HTML, "love from Camp Shop")
	require.NotContains(t, m.HTML, "steal()")
	require.Equal(t, "List-Unsubscribe=One-Click", m.Header.Get("List-Unsubscribe-Post"))
	lu := m.Header.Get("List-Unsubscribe")
	require.Regexp(t, `^<http://`+strings.ReplaceAll(host, ".", `\.`)+`/api/public/unsubscribe\?t=[A-Za-z0-9_-]+>$`, lu)
	require.Contains(t, m.Text, "Unsubscribe: http://"+host+"/unsubscribe?t=")
	require.False(t, gotMail(platSrv, ravi), "never through the platform")
	waitMail(t, smtpSrv, meena)
	rec := get(t, host, fmt.Sprintf("/api/campaigns/%v/recipients?page=1&limit=10", id), tok)
	require.Equal(t, 200, rec.Code)
	require.Contains(t, rec.Raw, `"status":"sent"`)
	require.NotContains(t, rec.Raw, "Noconsent")

	// The unsubscribe link (one-click POST, as Gmail sends it).
	u, err := url.Parse(strings.Trim(lu, "<>"))
	require.NoError(t, err)
	token := u.Query().Get("t")
	require.Equal(t, 404, get(t, tenants[o].Host, "/api/public/unsubscribe?t="+token, "").Code, "another shop's link")
	info := get(t, host, "/api/public/unsubscribe?t="+token, "")
	require.Equal(t, 200, info.Code, info.Raw)
	require.Equal(t, false, info.Body["unsubscribed"])
	require.Equal(t, "Camp Shop", info.Body["shop"])
	require.Regexp(t, `^ca\*\*\*@example\.test$`, info.Body["email"])
	un := do(t, rq{method: "POST", host: host, path: "/api/public/unsubscribe?t=" + token})
	require.Equal(t, 200, un.Code, un.Raw)
	require.Equal(t, true, un.Body["unsubscribed"])
	require.Equal(t, 404, do(t, rq{method: "POST", host: host, path: "/api/public/unsubscribe?t=wrong"}).Code)
	cr := get(t, host, fmt.Sprintf("/api/customers/%v", cRavi), tok)
	if cr.Code == 200 {
		require.Equal(t, false, cr.Body["marketingConsent"])
		require.Equal(t, true, cr.Body["unsubscribed"])
	}
	var consent bool
	require.NoError(t, admin(t).QueryRow(ctx, `SELECT marketing_consent FROM `+schema(l)+`.customers WHERE id = $1`, int64(cRavi)).Scan(&consent))
	require.False(t, consent)

	// A refused address is Bounced; Ravi (unsubscribed) is left out.
	c2 := call("POST", "/api/campaigns", map[string]any{"name": "Sale", "subject": "Sale", "html": "<p>Sale</p>",
		"audience": "selected", "customerIds": []any{cRavi, cMeena}})
	require.Equal(t, 201, c2.Code, c2.Raw)
	smtpSrv.FailAt("RCPT", "550 5.1.1 no such user")
	require.Equal(t, 200, call("POST", fmt.Sprintf("/api/campaigns/%v/send", c2.Body["id"]), map[string]any{}).Code)
	bounced := tickUntil(t, l, tok, c2.Body["id"], "sent")
	smtpSrv.FailAt("RCPT", "")
	st := bounced.Body["stats"].(map[string]any)
	require.Equal(t, float64(1), st["total"], bounced.Raw)
	require.Equal(t, float64(1), st["bounced"], bounced.Raw)
	require.Equal(t, float64(0), st["sent"])
	rec = get(t, host, fmt.Sprintf("/api/campaigns/%v/recipients?status=bounced", c2.Body["id"]), tok)
	require.Contains(t, rec.Raw, "smtp_550")

	// Scheduled for later: nothing goes now; unscheduling makes it a draft again.
	c3 := call("POST", "/api/campaigns", map[string]any{"name": "Later", "subject": "Later", "html": "<p>Later</p>", "audience": "all"})
	require.Equal(t, 201, c3.Code)
	at := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	sc := call("POST", fmt.Sprintf("/api/campaigns/%v/send", c3.Body["id"]), map[string]any{"sendAt": at})
	require.Equal(t, 200, sc.Code, sc.Raw)
	_, err = theApp.Worker().Maintenance().TickCampaigns(ctx, campaignTenant(t, l), time.Now())
	require.NoError(t, err)
	require.Equal(t, "scheduled", get(t, host, fmt.Sprintf("/api/campaigns/%v", c3.Body["id"]), tok).Body["status"])
	require.Equal(t, 409, call("DELETE", fmt.Sprintf("/api/campaigns/%v", c3.Body["id"]), nil).Code, "not while scheduled")
	cancel := call("POST", fmt.Sprintf("/api/campaigns/%v/cancel", c3.Body["id"]), map[string]any{})
	require.Equal(t, 200, cancel.Code, cancel.Raw)
	require.Equal(t, "draft", cancel.Body["status"])
	require.Equal(t, 204, call("DELETE", fmt.Sprintf("/api/campaigns/%v", c3.Body["id"]), nil).Code)
	require.Equal(t, 409, call("DELETE", fmt.Sprintf("/api/campaigns/%v", id), nil).Code, "a sent campaign stays in the history")

	// Templates: ready-made ones plus the shop's own, cleaned.
	tp := call("POST", "/api/campaign-templates", map[string]any{"name": "Mine", "subject": "S", "html": `<p>T</p><iframe src="x"></iframe>`})
	require.Equal(t, 201, tp.Code, tp.Raw)
	require.Equal(t, "<p>T</p>", tp.Body["html"])
	tl := get(t, host, "/api/campaign-templates", tok)
	require.Equal(t, 200, tl.Code)
	require.Len(t, tl.Body["ready"], 5)
	require.Contains(t, tl.Raw, `"name":"Mine"`)
	require.NotContains(t, get(t, tenants[o].Host, "/api/campaign-templates", atok).Raw, `"name":"Mine"`)
	require.Equal(t, 204, call("DELETE", fmt.Sprintf("/api/campaign-templates/%v", tp.Body["id"]), nil).Code)

	// The overview and history.
	ov := get(t, host, "/api/campaigns/overview", tok)
	require.Equal(t, 200, ov.Code, ov.Raw)
	require.Equal(t, true, ov.Body["sender"].(map[string]any)["ready"])
	require.GreaterOrEqual(t, ov.Body["unsubscribed"].(float64), float64(1))
	hist := get(t, host, "/api/campaigns?page=1&limit=20&status=sent", tok)
	require.Equal(t, 200, hist.Code)
	require.Contains(t, hist.Raw, `"name":"Diwali"`)
}
