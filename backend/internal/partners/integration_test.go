//go:build integration

package partners_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/httpx"
	"github.com/tejas1112001/POS_inventory/backend/internal/partners"
	"github.com/tejas1112001/POS_inventory/backend/internal/platform"
	"github.com/tejas1112001/POS_inventory/backend/internal/security"
	"github.com/tejas1112001/POS_inventory/backend/internal/tenancy"
	"github.com/tejas1112001/POS_inventory/backend/internal/testdb"
)

var (
	tdb    *testdb.DB
	rootID int64
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	var err error
	if tdb, err = testdb.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	_ = tdb.Stop(ctx)
	os.Exit(code)
}

type env struct {
	t        *testing.T
	svc      *partners.Service
	sessions *tenancy.Sessions
	h        http.Handler
	admin    platform.Actor
	ipSeq    atomic.Int64
	mails    atomic.Int64
	ahead    atomic.Int64 // the service clock runs this far ahead (nanoseconds)
}

// later moves the service clock d ahead of the real one.
func (e *env) later(d time.Duration) { e.ahead.Store(int64(d)) }

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t}
	if rootID == 0 { // only the first admin can be bootstrapped
		var err error
		rootID, err = platform.BootstrapSuperAdmin(context.Background(), tdb.MigratorDSN, "root@platform.test", "Root",
			"initial-bootstrap-pass-x9", security.NewHasher(security.Argon2Params{MemoryKiB: 8 * 1024, Time: 1, Threads: 1}, 2))
		require.NoError(t, err)
	}
	e.admin = platform.Actor{UserID: rootID, Email: "root@platform.test", Name: "Root", Role: platform.RoleSuperAdmin}
	sessions := tenancy.NewSessions(tdb.AppPool(t, 4), 5*time.Second, nil, nil)
	e.sessions = sessions
	e.svc = partners.NewService(partners.Config{
		Sessions: sessions, Hasher: security.NewHasher(security.Argon2Params{MemoryKiB: 8 * 1024, Time: 1, Threads: 1}, 4),
		BaseDomain: "pos.test", PublicScheme: "http", PlatformName: "MintoBill", InboxEmail: "inbox@pos.test",
		MailQueued: func(context.Context) { e.mails.Add(1) },
		Now:        func() time.Time { return time.Now().Add(time.Duration(e.ahead.Load())) },
	})
	n := httpx.Network{BaseDomain: "pos.test"}
	hh := partners.NewHTTP(e.svc, n, nil)
	e.h = httpx.NewRouter(httpx.RouterDeps{
		Logger: slog.New(slog.DiscardHandler), Network: n, Health: httpx.NewHealth(time.Second), RequestTimeout: 10 * time.Second,
		Platform: func(chi.Router) {}, Tenant: func(chi.Router) {}, ApexAPI: hh.Mount,
	})
	return e
}

type resp struct {
	Code   int
	Body   map[string]any
	List   []map[string]any
	Raw    string
	Cookie *http.Cookie
}

// do calls /api/partners<path> on the main address; csrf adds the
// same-origin headers the portal sends.
func (e *env) do(method, path string, body any, cookie string, csrf bool) resp {
	e.t.Helper()
	var b io.Reader
	if body != nil {
		j, _ := json.Marshal(body)
		b = bytes.NewReader(j)
	}
	r := httptest.NewRequest(method, "http://pos.test/api/partners"+path, b)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	r.RemoteAddr = fmt.Sprintf("198.51.100.%d:4000", e.ipSeq.Add(1)%250+1)
	if csrf {
		r.Header.Set("Origin", "http://pos.test")
		r.Header.Set("X-Requested-With", "fetch")
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: partners.CookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	out := resp{Code: rec.Code, Raw: rec.Body.String()}
	if strings.HasPrefix(strings.TrimSpace(out.Raw), "[") {
		_ = json.Unmarshal(rec.Body.Bytes(), &out.List)
	} else {
		_ = json.Unmarshal(rec.Body.Bytes(), &out.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == partners.CookieName {
			out.Cookie = c
		}
	}
	return out
}

func application(email, phone string) map[string]any {
	return map[string]any{"name": "Asha Patil", "phone": phone, "email": email, "city": "Pune", "state": "Maharashtra",
		"partnerType": "consultant", "experience": "1to3", "categories": []string{"pharmacy", "grocery"},
		"approach": "I visit medical and grocery shops in Pune every week."}
}

func (e *env) partnerID(email string) int64 {
	e.t.Helper()
	var id int64
	require.NoError(e.t, tdb.Admin(e.t).QueryRow(context.Background(), `SELECT id FROM platform.partners WHERE email = $1 AND status <> 'rejected'`, email).Scan(&id))
	return id
}

func tokenOf(t *testing.T, link string) string {
	t.Helper()
	_, tok, ok := strings.Cut(link, "#token=")
	require.True(t, ok, link)
	return tok
}

func codeOf(r resp) string { s, _ := r.Body["code"].(string); return s }

// emailCode asks for an email code for app and issues it as the mail
// worker does; it returns the request ID and the code.
func (e *env) emailCode(app map[string]any) (requestID, code string) {
	e.t.Helper()
	ctx := context.Background()
	r := e.do("POST", "/apply/code", app, "", true)
	require.Equal(e.t, 200, r.Code, r.Raw)
	requestID, _ = r.Body["requestId"].(string)
	require.NotEmpty(e.t, requestID)
	var id int64
	require.NoError(e.t, tdb.Admin(e.t).QueryRow(ctx, `SELECT (template_data->>'codeId')::bigint FROM platform.email_outbox
		WHERE template = 'partner_code' ORDER BY id DESC LIMIT 1`).Scan(&id))
	return requestID, e.issue(id)
}

// issue makes the code of request id.
func (e *env) issue(id int64) string {
	e.t.Helper()
	var code string
	require.NoError(e.t, e.sessions.InPlatformTx(context.Background(), tenancy.TxOptions{Access: tenancy.ReadWrite}, func(tx tenancy.PlatformTx) error {
		var err error
		code, _, err = partners.IssueEmailCode(context.Background(), tx, id, time.Now().Add(time.Duration(e.ahead.Load())))
		return err
	}))
	return code
}

// with copies app and adds the email code fields.
func with(app map[string]any, requestID, code string) map[string]any {
	out := maps.Clone(app)
	out["requestId"], out["code"] = requestID, code
	return out
}

// apply sends an application with its email code.
func (e *env) apply(app map[string]any) resp {
	e.t.Helper()
	id, code := e.emailCode(app)
	return e.do("POST", "/apply", with(app, id, code), "", true)
}

// approved applies, approves and signs in a partner; it returns the
// session cookie and the partner ID.
func (e *env) approved(email, phone, password string) (string, int64) {
	e.t.Helper()
	r := e.apply(application(email, phone))
	require.Equal(e.t, 200, r.Code, r.Raw)
	id := e.partnerID(email)
	link, err := e.svc.Approve(context.Background(), e.admin, id, "", partners.Meta{})
	require.NoError(e.t, err)
	r = e.do("POST", "/auth/password/setup", map[string]string{"token": tokenOf(e.t, link.Link), "password": password}, "", true)
	require.Equal(e.t, 200, r.Code, r.Raw)
	return r.Cookie.Value, id
}

func TestPartnerProgram(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	admin := tdb.Admin(t)

	// ---- apply
	app := application("asha@example.com", "+91 98765 43210")
	r := e.do("POST", "/apply", app, "", false)
	require.Equal(t, 403, r.Code, "no CSRF headers")
	r = e.do("POST", "/apply", map[string]any{"name": "A", "categories": []string{"jewellery"}}, "", true)
	require.Equal(t, 400, r.Code, r.Raw)
	require.Contains(t, r.Body["fields"], "categories")
	r = e.do("POST", "/apply", app, "", true)
	require.Equal(t, 400, r.Code, "no email code")
	require.Contains(t, r.Body["fields"], "code")
	r = e.apply(app)
	require.Equal(t, 200, r.Code, r.Raw)
	r = e.do("POST", "/apply/code", application("other@example.com", "9876543210"), "", true)
	require.Equal(t, 409, r.Code, "same mobile number: %s", r.Raw)
	spam := application("bot@example.com", "9000000001")
	spam["website"] = "http://spam"
	r = e.do("POST", "/apply", spam, "", true)
	require.Equal(t, 200, r.Code)
	var n int
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM platform.partners WHERE email = 'bot@example.com'`).Scan(&n))
	require.Zero(t, n, "the spam trap stores nothing")
	r = e.do("POST", "/apply/code", spam, "", true)
	require.Equal(t, 200, r.Code)
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM platform.email_outbox WHERE to_addr = 'bot@example.com'`).Scan(&n))
	require.Zero(t, n, "the spam trap sends nothing")
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM platform.email_outbox WHERE template IN ('partner_notice','ops_alert')`).Scan(&n))
	require.Equal(t, 2, n, "applicant confirmation + inbox notice")

	pid := e.partnerID("asha@example.com")
	r = e.do("POST", "/auth/login", map[string]string{"email": "asha@example.com", "password": "anything-at-all"}, "", true)
	require.Equal(t, 401, r.Code, "pending applicants cannot sign in")

	// ---- approve, set password, sign in
	link, err := e.svc.Approve(ctx, e.admin, pid, "Met in person", partners.Meta{})
	require.NoError(t, err)
	_, err = e.svc.Approve(ctx, e.admin, pid, "", partners.Meta{})
	require.Error(t, err, "approve twice")
	p, err := e.svc.GetPartner(ctx, pid)
	require.NoError(t, err)
	require.True(t, partners.ValidCode(*p.Code), *p.Code)
	require.Equal(t, "http://pos.test/?ref="+*p.Code, p.ReferralLink)
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM platform.email_outbox WHERE template = 'partner_link' AND to_addr = 'asha@example.com'`).Scan(&n))
	require.Equal(t, 1, n, "set-password email queued")

	tok := tokenOf(t, link.Link)
	r = e.do("POST", "/auth/password/setup", map[string]string{"token": tok, "password": "short"}, "", true)
	require.Equal(t, 400, r.Code, r.Raw)
	r = e.do("POST", "/auth/password/setup", map[string]string{"token": tok, "password": "monsoon-lantern-42"}, "", true)
	require.Equal(t, 200, r.Code, r.Raw)
	require.NotNil(t, r.Cookie)
	require.True(t, r.Cookie.HttpOnly)
	require.True(t, r.Cookie.Secure)
	require.Equal(t, http.SameSiteStrictMode, r.Cookie.SameSite)
	require.NotContains(t, r.Raw, r.Cookie.Value)
	r = e.do("POST", "/auth/password/setup", map[string]string{"token": tok, "password": "monsoon-lantern-43"}, "", true)
	require.Equal(t, 400, r.Code, "a link works once")

	r = e.do("POST", "/auth/login", map[string]string{"email": "ASHA@example.com", "password": "monsoon-lantern-42"}, "", true)
	require.Equal(t, 200, r.Code, r.Raw)
	sess := r.Cookie.Value

	r = e.do("GET", "/me", nil, sess, false)
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, *p.Code, r.Body["code"])
	require.Equal(t, p.ReferralLink, r.Body["referralLink"])
	require.Equal(t, 401, e.do("GET", "/me", nil, "", false).Code)
	require.Equal(t, 401, e.do("GET", "/me", nil, "forged-session", false).Code)

	// ---- leads and duplicate protection
	lead := map[string]any{"businessName": "Shree Medical", "ownerName": "Ravi Shinde", "phone": "98200 12345", "city": "Nashik",
		"category": "pharmacy", "outlets": 2, "demo": "yes"}
	r = e.do("POST", "/leads", lead, sess, false)
	require.Equal(t, 403, r.Code, "lead submission needs CSRF headers")
	r = e.do("POST", "/leads", lead, sess, true)
	require.Equal(t, 201, r.Code, r.Raw)
	leadID := int64(r.Body["id"].(float64))
	r = e.do("POST", "/leads", lead, sess, true)
	require.Equal(t, 409, r.Code, "same number again: %s", r.Raw)

	other, otherID := e.approved("vik@example.com", "9123456780", "harbour-violet-88")
	lead2 := map[string]any{"businessName": "Another name", "ownerName": "Ravi", "phone": "+919820012345", "city": "Pune",
		"category": "grocery", "outlets": 1, "demo": "later"}
	r = e.do("POST", "/leads", lead2, other, true)
	require.Equal(t, 409, r.Code, "another partner cannot claim the same business")
	require.NotContains(t, r.Raw, "Asha", "the other partner is not named")

	// Self-referrals: a partner's own number, or another partner's.
	own := map[string]any{"businessName": "My Own Shop", "ownerName": "Asha", "phone": "9876543210", "city": "Pune",
		"category": "grocery", "outlets": 1, "demo": "yes"}
	r = e.do("POST", "/leads", own, sess, true)
	require.Equal(t, 409, r.Code, r.Raw)
	require.Contains(t, r.Raw, "your own business")
	own["phone"], own["email"] = "9000011111", "ASHA@example.com"
	require.Equal(t, 409, e.do("POST", "/leads", own, sess, true).Code, "own email")
	own["phone"], own["email"] = "9123456780", ""
	r = e.do("POST", "/leads", own, sess, true)
	require.Equal(t, 409, r.Code, "another partner's own number")
	require.NotContains(t, r.Raw, "own business", "answered like any business already referred")

	// Referral link demo requests.
	added, err := e.svc.RecordReferral(ctx, partners.Referral{Code: *p.Code, Name: "Meena", Business: "Meena Kirana",
		Phone: "+91 9811111111", Email: "meena@example.com", Message: "City: Pune\nSells: Grocery"})
	require.NoError(t, err)
	require.True(t, added)
	added, err = e.svc.RecordReferral(ctx, partners.Referral{Code: *p.Code, Name: "Meena", Phone: "9811111111"})
	require.NoError(t, err)
	require.False(t, added, "duplicate")
	added, err = e.svc.RecordReferral(ctx, partners.Referral{Code: "MBP222222", Name: "X", Phone: "9822222222"})
	require.NoError(t, err)
	require.False(t, added, "unknown code")
	added, err = e.svc.RecordReferral(ctx, partners.Referral{Code: *p.Code, Name: "Asha", Phone: "+91 98765 43210"})
	require.NoError(t, err)
	require.False(t, added, "the partner's own number through their own link")

	r = e.do("GET", "/leads", nil, sess, false)
	require.Equal(t, 200, r.Code)
	require.Len(t, r.List, 2)
	r = e.do("GET", "/leads", nil, other, false)
	require.Empty(t, r.List, "a partner sees only their own leads")

	// ---- the lead becomes a shop that pays (the launch rule is the default)
	shop, err := tdb.CreateTenant(ctx, testdb.TenantSpec{Slug: "shree-medical", Status: "trialing"})
	require.NoError(t, err)
	_, err = e.svc.LinkLead(ctx, e.admin, leadID, "no-such-shop", partners.Meta{})
	require.Error(t, err)
	_, err = admin.Exec(ctx, `UPDATE platform.tenants SET owner_email = 'asha@example.com' WHERE id = $1`, shop.ID)
	require.NoError(t, err)
	_, err = e.svc.LinkLead(ctx, e.admin, leadID, "shree-medical", partners.Meta{})
	require.ErrorContains(t, err, "own business", "the shop's owner is the partner")
	_, err = admin.Exec(ctx, `UPDATE platform.tenants SET owner_email = 'ravi@shree.test' WHERE id = $1`, shop.ID)
	require.NoError(t, err)
	l, err := e.svc.LinkLead(ctx, e.admin, leadID, "shree-medical", partners.Meta{})
	require.NoError(t, err)
	require.Equal(t, "trial", l.Status)

	invoice := func(tenantID, ref string, status string, paid int64, at string) {
		_, err := admin.Exec(ctx, `INSERT INTO platform.invoices (tenant_id, provider, provider_invoice_id, amount_minor, amount_paid_minor, currency, status, issued_at, paid_at)
			VALUES ($1, 'fake', $2, $3, $3, 'INR', $4, now(), `+at+`)`, tenantID, ref, paid, status)
		require.NoError(t, err)
	}
	invoice(shop.ID, "inv_1", "paid", 299900, "now() + interval '1 minute'")
	invoice(shop.ID, "inv_2", "paid", 49900, "now() + interval '31 days'")
	invoice(shop.ID, "inv_3", "paid", 49900, "now() + interval '62 days'")
	invoice(shop.ID, "inv_late", "paid", 49900, "now() + interval '1 minute' + interval '12 months'")
	invoice(shop.ID, "inv_4", "issued", 0, "NULL")

	res, err := e.svc.SyncCommissions(ctx)
	require.NoError(t, err)
	require.Equal(t, partners.SyncResult{Created: 3, Subscribed: 1}, res, "12 months of payments earn; the 13th month does not")
	res, err = e.svc.SyncCommissions(ctx)
	require.NoError(t, err)
	require.Zero(t, res.Created, "a second run adds nothing")

	_, err = e.svc.LinkLead(ctx, e.admin, leadID, "", partners.Meta{})
	require.Error(t, err, "a lead with commissions keeps its shop")

	r = e.do("GET", "/dashboard", nil, sess, false)
	require.Equal(t, 200, r.Code, r.Raw)
	require.EqualValues(t, 2, r.Body["leads"])
	require.EqualValues(t, 1, r.Body["converted"])
	money := r.Body["money"].(map[string]any)
	// ₹2,999 without GST is ₹2,541.52 → 20% = ₹508.30; ₹499 → ₹84.57 each.
	require.EqualValues(t, 50830+8457+8457, money["earned"])
	require.EqualValues(t, 50830+8457+8457, money["onHold"], "all three are in the 30-day hold")
	require.EqualValues(t, 0, money["paid"])
	require.EqualValues(t, 50000, r.Body["minPayout"])
	require.EqualValues(t, 0, r.Body["customers"], "no payment is past its hold yet")
	tier := r.Body["tier"].(map[string]any)
	require.Equal(t, "Bronze", tier["name"])
	require.EqualValues(t, 10, tier["toNext"])
	require.Equal(t, "Silver", tier["next"].(map[string]any)["name"])
	require.Len(t, r.Body["months"], 6)

	r = e.do("GET", "/commissions", nil, sess, false)
	require.Len(t, r.List, 3)
	require.NotContains(t, r.Raw, "shree-medical", "partners do not see the shop address")
	byNo := map[int]int64{}
	for _, c := range r.List {
		require.Equal(t, "Bronze", c["tier"])
		require.EqualValues(t, 1800, c["gstBp"])
		byNo[int(c["paymentNo"].(float64))] = int64(c["id"].(float64))
	}
	c1, c2, c3 := byNo[1], byNo[2], byNo[3]

	// ---- the refund hold, approval and the ₹500 minimum
	got, err := e.svc.ApproveCommissions(ctx, e.admin, []int64{c1, c2, c3}, partners.Meta{})
	require.NoError(t, err)
	require.Zero(t, got, "still in the hold")
	e.later(100 * 24 * time.Hour)
	_, err = e.svc.CreatePayout(ctx, e.admin, partners.PayoutInput{PartnerID: pid, CommissionIDs: []int64{c1}, Method: "upi", Reference: "UTR123",
		PaidOn: time.Now().Format(time.DateOnly)}, partners.Meta{})
	require.Error(t, err, "pending commissions cannot be paid")
	got, err = e.svc.ApproveCommissions(ctx, e.admin, []int64{c1, c2, c3}, partners.Meta{})
	require.NoError(t, err)
	require.Equal(t, 3, got)
	e.later(0)
	_, err = e.svc.CreatePayout(ctx, e.admin, partners.PayoutInput{PartnerID: otherID, CommissionIDs: []int64{c1}, Method: "upi", Reference: "UTR123",
		PaidOn: time.Now().Format(time.DateOnly)}, partners.Meta{})
	require.Error(t, err, "another partner's commission")
	_, err = e.svc.CreatePayout(ctx, e.admin, partners.PayoutInput{PartnerID: pid, CommissionIDs: []int64{c2}, Method: "upi", Reference: "UTR123",
		PaidOn: time.Now().Format(time.DateOnly)}, partners.Meta{})
	require.ErrorContains(t, err, "at least ₹500.00", "₹84.57 is below the minimum")
	payout, err := e.svc.CreatePayout(ctx, e.admin, partners.PayoutInput{PartnerID: pid, CommissionIDs: []int64{c1}, Method: "upi", Reference: "UTR123",
		PaidOn: time.Now().Format(time.DateOnly)}, partners.Meta{})
	require.NoError(t, err)
	require.EqualValues(t, 50830, payout.AmountMinor)
	require.Error(t, e.svc.CancelCommission(ctx, e.admin, c1, "mistake", partners.Meta{}), "paid commissions stay")

	// ---- refunds
	_, err = e.svc.RecordRefund(ctx, e.admin, c1, partners.RefundInput{AmountMinor: 300000, Note: "Refund"}, partners.Meta{})
	require.Error(t, err, "more than was paid")
	rr, err := e.svc.RecordRefund(ctx, e.admin, c1, partners.RefundInput{AmountMinor: 299900, Note: "Shop asked for a refund"}, partners.Meta{})
	require.NoError(t, err)
	require.Equal(t, partners.RefundResult{Status: "paid", AmountMinor: 50830, Recover: 50830}, rr, "paid: taken from the next payout")
	rr, err = e.svc.RecordRefund(ctx, e.admin, c2, partners.RefundInput{AmountMinor: 24950, Note: "Half refunded"}, partners.Meta{})
	require.NoError(t, err)
	require.Equal(t, partners.RefundResult{Status: "approved", AmountMinor: 4228}, rr, "unpaid: lowered")
	rr, err = e.svc.RecordRefund(ctx, e.admin, c3, partners.RefundInput{AmountMinor: 49900, Note: "Plan cancelled"}, partners.Meta{})
	require.NoError(t, err)
	require.Equal(t, "cancelled", rr.Status, "refunded in full before payout")
	_, err = e.svc.RecordRefund(ctx, e.admin, c3, partners.RefundInput{AmountMinor: 1, Note: "again"}, partners.Meta{})
	require.Error(t, err, "cancelled already")

	_, err = e.svc.CreatePayout(ctx, e.admin, partners.PayoutInput{PartnerID: pid, CommissionIDs: []int64{c2}, Method: "upi", Reference: "UTR124",
		PaidOn: time.Now().Format(time.DateOnly)}, partners.Meta{})
	require.ErrorContains(t, err, "refunds to recover")

	r = e.do("GET", "/dashboard", nil, sess, false)
	money = r.Body["money"].(map[string]any)
	require.EqualValues(t, 50830+4228, money["earned"])
	require.EqualValues(t, 4228, money["approved"])
	require.EqualValues(t, 50830, money["paid"])
	require.EqualValues(t, 50830, money["deductions"])
	require.EqualValues(t, 0, r.Body["customers"], "the one unrefunded payment is still in its hold")
	e.later(65 * 24 * time.Hour) // the session would have ended by then: ask the service
	dash, err := e.svc.Dashboard(ctx, partners.Principal{PartnerID: pid})
	require.NoError(t, err)
	require.Equal(t, 1, dash.Customers, "past its hold, the shop is a successful customer")
	e.later(0)
	r = e.do("GET", "/commissions", nil, sess, false)
	require.Contains(t, r.Raw, "Refunded: Plan cancelled", "the partner sees why")
	r = e.do("GET", "/payouts", nil, sess, false)
	require.Len(t, r.List, 1)
	require.Equal(t, "UTR123", r.List[0]["reference"])

	rep, err := e.svc.Report(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, rep.Applications["approved"])
	require.EqualValues(t, 50830, rep.Money.Paid)
	require.EqualValues(t, 50830, rep.Money.Deductions)

	// ---- lead updates by the console
	_, err = e.svc.UpdateLead(ctx, e.admin, leadID, partners.LeadPatch{Status: ptr("lost")}, partners.Meta{})
	require.Error(t, err, "a shop that paid stays subscribed")
	leads, err := e.svc.ListLeads(ctx, "new", pid, "meena")
	require.NoError(t, err)
	require.Len(t, leads, 1, "the referral-link lead")
	require.Equal(t, "link", leads[0].Source)
	require.Equal(t, "Pune", *leads[0].City, "city read from the demo form")
	demo := time.Now().Add(48 * time.Hour)
	upd, err := e.svc.UpdateLead(ctx, e.admin, leads[0].ID, partners.LeadPatch{Status: ptr("demo_scheduled"), StatusNote: ptr("Demo on Friday"), DemoAt: &demo}, partners.Meta{})
	require.NoError(t, err)
	require.Equal(t, "demo_scheduled", upd.Status)
	_, err = e.svc.UpdateLead(ctx, e.admin, leads[0].ID, partners.LeadPatch{Status: ptr("subscribed")}, partners.Meta{})
	require.Error(t, err, "subscribed is never set by hand")
	r = e.do("GET", "/leads", nil, sess, false)
	require.Contains(t, r.Raw, "Demo on Friday", "the partner sees the status note")

	// ---- a higher tier: the partner's own rule, 10% then 20% from 1 customer
	tiered, err := e.svc.CreateRule(ctx, e.admin, partners.RuleInput{Name: "Test tiers", Kind: "percent", Payments: "every", GSTBP: ptr(0),
		Tiers: []partners.Tier{{Name: "Start", MinCustomers: 0, PercentBP: 1000}, {Name: "Plus", MinCustomers: 1, PercentBP: 2000}}}, partners.Meta{})
	require.NoError(t, err)
	require.NoError(t, e.svc.SetPartnerRule(ctx, e.admin, pid, &tiered.ID, partners.Meta{}))
	meena, err := tdb.CreateTenant(ctx, testdb.TenantSpec{Slug: "meena-kirana", Status: "trialing"})
	require.NoError(t, err)
	l, err = e.svc.LinkLead(ctx, e.admin, leads[0].ID, "meena-kirana", partners.Meta{})
	require.NoError(t, err)
	require.Equal(t, "trial", l.Status)
	invoice(meena.ID, "inv_m1", "paid", 100000, "now() + interval '70 days'")
	res, err = e.svc.SyncCommissions(ctx)
	require.NoError(t, err)
	// Payments without a commission are judged by the rule in force when the
	// job runs: the new rule pays on every payment, so Shree Medical's 13th
	// month earns now too.
	require.Equal(t, 2, res.Created)
	list, err := e.svc.ListCommissions(ctx, "pending", pid)
	require.NoError(t, err)
	require.Len(t, list, 2)
	for _, c := range list {
		require.Equal(t, "Plus", *c.Tier, "Shree Medical counted as a successful customer by then")
		if c.BusinessName == "Meena Kirana" {
			require.EqualValues(t, 20000, c.AmountMinor)
		} else {
			require.EqualValues(t, 9980, c.AmountMinor)
		}
	}

	// ---- the 30-day referral window
	old, err := tdb.CreateTenant(ctx, testdb.TenantSpec{Slug: "old-shop", Status: "active"})
	require.NoError(t, err)
	r = e.do("POST", "/leads", map[string]any{"businessName": "Old Shop", "ownerName": "Kiran", "phone": "9833300000", "city": "Pune",
		"category": "general", "outlets": 1, "demo": "no"}, sess, true)
	require.Equal(t, 201, r.Code, r.Raw)
	oldLead := int64(r.Body["id"].(float64))
	_, err = e.svc.LinkLead(ctx, e.admin, oldLead, old.Slug, partners.Meta{})
	require.ErrorContains(t, err, "before the referral", "an existing shop is not a referral")

	e.later(31 * 24 * time.Hour)
	res, err = e.svc.SyncCommissions(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, res.Expired, "the old-shop lead got no shop in 30 days")
	e.later(0)
	_, err = e.svc.UpdateLead(ctx, e.admin, oldLead, partners.LeadPatch{Status: ptr("contacted")}, partners.Meta{})
	require.Error(t, err, "expired leads are not reopened by hand")
	r = e.do("POST", "/leads", map[string]any{"businessName": "Old Shop", "ownerName": "Kiran", "phone": "9833300000", "city": "Pune",
		"category": "general", "outlets": 1, "demo": "no"}, other, true)
	require.Equal(t, 201, r.Code, "the number is free again: %s", r.Raw)

	// ---- suspension ends sessions
	require.NoError(t, e.svc.SetSuspended(ctx, e.admin, pid, true, "Under review", partners.Meta{}))
	require.Equal(t, 401, e.do("GET", "/me", nil, sess, false).Code)
	r = e.do("POST", "/auth/login", map[string]string{"email": "asha@example.com", "password": "monsoon-lantern-42"}, "", true)
	require.Equal(t, 403, r.Code, r.Raw)
	require.NoError(t, e.svc.SetSuspended(ctx, e.admin, pid, false, "", partners.Meta{}))

	// ---- logout
	r = e.do("POST", "/auth/logout", nil, other, true)
	require.Equal(t, 204, r.Code)
	require.Equal(t, 401, e.do("GET", "/me", nil, other, false).Code)

	// ---- lockout after 10 wrong passwords
	for i := range partners.LockoutAfter {
		r = e.do("POST", "/auth/login", map[string]string{"email": "vik@example.com", "password": fmt.Sprintf("wrong-%d", i)}, "", true)
		require.Equal(t, 401, r.Code, r.Raw)
	}
	r = e.do("POST", "/auth/login", map[string]string{"email": "vik@example.com", "password": "harbour-violet-88"}, "", true)
	require.Equal(t, 429, r.Code, r.Raw)
	require.Equal(t, apperr.CodeAccountLocked, codeOf(r))

	// ---- forgot password: same answer for everyone, email only for partners
	for _, em := range []string{"asha@example.com", "nobody@example.com"} {
		r = e.do("POST", "/auth/password/forgot", map[string]string{"email": em}, "", true)
		require.Equal(t, 200, r.Code)
	}
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM platform.email_outbox WHERE template = 'partner_link'
		AND template_data->>'purpose' = 'reset'`).Scan(&n))
	require.Equal(t, 1, n)

	// ---- everything was audited
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM platform.platform_audit_log WHERE action LIKE 'partner.%'`).Scan(&n))
	require.GreaterOrEqual(t, n, 10)
}

func ptr[T any](v T) *T { return &v }

// An application is stored only with the code emailed to its address.
func TestApplyEmailCode(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	admin := tdb.Admin(t)
	stored := func(email string) (n int) {
		t.Helper()
		require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM platform.partners WHERE email = $1`, email).Scan(&n))
		return n
	}
	wrongFor := func(code string) string {
		if code == "000000" {
			return "111111"
		}
		return "000000"
	}

	// The right code stores the application as verified; the code is single use.
	app := application("code1@example.com", "9811100001")
	r := e.do("POST", "/apply/code", app, "", false)
	require.Equal(t, 403, r.Code, "no CSRF headers")
	r = e.do("POST", "/apply/code", map[string]any{"name": "A"}, "", true)
	require.Equal(t, 400, r.Code, "the form is checked before any email is sent")
	id, code := e.emailCode(app)
	require.Zero(t, stored("code1@example.com"), "nothing is stored before the code")
	var toName *string
	require.NoError(t, admin.QueryRow(ctx, `SELECT to_name FROM platform.email_outbox WHERE template = 'partner_code' AND to_addr = 'code1@example.com'`).Scan(&toName))
	require.Nil(t, toName, "no applicant text goes to an unproven address")

	r = e.do("POST", "/apply", with(app, id, wrongFor(code)), "", true)
	require.Equal(t, 400, r.Code, r.Raw)
	require.Contains(t, r.Body["fields"], "code")
	r = e.do("POST", "/apply", with(app, "someone-elses-request", code), "", true)
	require.Equal(t, 400, r.Code, "the code works only with its request")
	r = e.do("POST", "/apply", with(application("victim@example.com", "9811100009"), id, code), "", true)
	require.Equal(t, 400, r.Code, "the code works only for its address")
	require.Zero(t, stored("victim@example.com"))
	r = e.do("POST", "/apply", with(app, id, " "+code[:3]+" "+code[3:]), "", true)
	require.Equal(t, 200, r.Code, r.Raw)
	p, err := e.svc.GetPartner(ctx, e.partnerID("code1@example.com"))
	require.NoError(t, err)
	require.NotNil(t, p.EmailVerifiedAt)
	r = e.do("POST", "/apply", with(application("code1@example.com", "9811100008"), id, code), "", true)
	require.Equal(t, 400, r.Code, "a code works once")

	// Five wrong codes end the request, even for the right code.
	app = application("code2@example.com", "9811100002")
	id, code = e.emailCode(app)
	for range partners.EmailCodeTries {
		r = e.do("POST", "/apply", with(app, id, wrongFor(code)), "", true)
		require.Equal(t, 400, r.Code, r.Raw)
	}
	r = e.do("POST", "/apply", with(app, id, code), "", true)
	require.Equal(t, 400, r.Code, "too many wrong codes")
	require.Zero(t, stored("code2@example.com"))

	// One code a minute and five an hour for an address; codes expire.
	r = e.do("POST", "/apply/code", app, "", true)
	require.Equal(t, 429, r.Code, "asked again within a minute")
	for i := 1; i < partners.EmailCodesPerHr; i++ {
		e.later(time.Duration(i) * 2 * time.Minute)
		id, code = e.emailCode(app)
	}
	e.later(10 * time.Minute)
	r = e.do("POST", "/apply/code", app, "", true)
	require.Equal(t, 429, r.Code, "five codes an hour")
	e.later(8*time.Minute + partners.EmailCodeTTL + time.Second)
	r = e.do("POST", "/apply", with(app, id, code), "", true)
	require.Equal(t, 400, r.Code, "expired")
	e.later(2 * time.Hour)
	r = e.apply(app)
	require.Equal(t, 200, r.Code, r.Raw)

	// The hourly job clears old codes.
	e.later(48 * time.Hour)
	_, err = e.svc.SyncCommissions(ctx)
	require.NoError(t, err)
	var n int
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM platform.partner_email_codes`).Scan(&n))
	require.Zero(t, n)
}

// Every partner type is stored and reaches the console as it was chosen.
func TestPartnerTypes(t *testing.T) {
	e := newEnv(t)
	for i, v := range partners.PartnerTypes {
		email := fmt.Sprintf("type%d@example.com", i)
		app := application(email, fmt.Sprintf("97000000%02d", i))
		app["partnerType"] = v
		r := e.apply(app)
		require.Equal(t, 200, r.Code, "%s: %s", v, r.Raw)
		p, err := e.svc.GetPartner(context.Background(), e.partnerID(email))
		require.NoError(t, err)
		require.Equal(t, v, p.PartnerType)
	}
}
