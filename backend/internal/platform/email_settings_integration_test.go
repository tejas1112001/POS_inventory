//go:build integration

package platform_test

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tejas1112001/POS_inventory/backend/internal/mailer"
	"github.com/tejas1112001/POS_inventory/backend/internal/mailer/smtptest"
	"github.com/tejas1112001/POS_inventory/backend/internal/security"
)

// The Email settings page: a login is saved only after a real test email,
// the password is encrypted and never returned, the sender uses the saved
// login at once, and held-up emails are reported and sent again.
func TestEmailSettings(t *testing.T) {
	ctx := context.Background()
	const user, pass, hidden = "sender@gmail.com", "abcdefghijklmnop", "abcdefgh"
	srv := smtptest.Start(t, smtptest.Options{Mode: smtptest.StartTLS, User: user, Pass: pass, Names: []string{"smtp.gmail.com"}, Host: "127.0.0.2"})
	mailRoots = srv.RootCAs
	mailGuard = mailer.Guard{Allow: []netip.Addr{netip.MustParseAddr("127.0.0.2")}, DialFunc: smtptest.PortDialer(srv.Port),
		Resolver: smtptest.StaticResolver{"smtp.gmail.com": {netip.MustParseAddr("127.0.0.2")}, "smtp.inside.test": {netip.MustParseAddr("10.0.0.5")}}}
	t.Cleanup(func() { mailGuard, mailRoots = mailer.Guard{}, nil })

	e := newEnv(t)
	admin := tdb.Admin(t)
	root := rootSession(t, e)
	s := e.mfaLogin(t, rootEmail, newPW, root.secret)
	clear := func() {
		_, err := admin.Exec(ctx, `DELETE FROM platform.email_settings`)
		require.NoError(t, err)
		_, err = admin.Exec(ctx, `DELETE FROM platform.email_outbox WHERE idempotency_key LIKE 'es-%'`)
		require.NoError(t, err)
	}
	clear()
	t.Cleanup(clear)
	call := func(method, path string, body any) resp {
		return e.do(req{method: method, path: "/email-settings" + path, token: s.token, body: body})
	}
	form := func(over map[string]any) map[string]any {
		m := map[string]any{"host": "smtp.gmail.com", "port": 587, "username": user, "password": "abcd efgh ijkl mnop", "fromEmail": user}
		for k, v := range over {
			m[k] = v
		}
		return m
	}
	field := func(r resp, k string) string {
		f, _ := r.Body["fields"].(map[string]any)
		v, _ := f[k].(string)
		return v
	}

	v := call("GET", "", nil)
	require.Equal(t, 200, v.Code, v.Raw)
	require.Equal(t, "none", v.Body["source"])
	require.False(t, e.mail.Ready(ctx))
	require.Equal(t, 409, call("POST", "/test", map[string]any{}).Code, "nothing to test")
	require.Equal(t, 403, call("PUT", "", form(nil)).Code, "a fresh authenticator code first")
	e.advance(31 * time.Second)
	require.Equal(t, 200, e.do(req{method: "POST", path: "/auth/step-up", token: s.token,
		body: map[string]string{"code": security.TOTPCode(root.secret, e.clock())}}).Code)

	// Mistakes change nothing.
	for name, c := range map[string]struct {
		over  map[string]any
		field string
	}{
		"internal name":      {map[string]any{"host": "mailpit"}, "host"},
		"internal address":   {map[string]any{"host": "smtp.inside.test", "fromEmail": "x@y.test"}, "host"},
		"unknown host":       {map[string]any{"host": "smtp.nowhere.test"}, "host"},
		"port 25":            {map[string]any{"port": 25}, "port"},
		"no username":        {map[string]any{"username": ""}, "username"},
		"no password":        {map[string]any{"password": ""}, "password"},
		"wrong password":     {map[string]any{"password": "wrong-password"}, "password"},
		"other Gmail From":   {map[string]any{"fromEmail": "no-reply@pos.test"}, "fromEmail"},
		"line break in From": {map[string]any{"fromEmail": "a@b.test\r\nBcc: c@d.test"}, "fromEmail"},
	} {
		r := call("PUT", "", form(c.over))
		require.Equal(t, 400, r.Code, "%s: %s", name, r.Raw)
		require.NotEmpty(t, field(r, c.field), "%s: %s", name, r.Raw)
	}
	require.Equal(t, "none", call("GET", "", nil).Body["source"])
	require.Empty(t, srv.Messages())

	// The right login: a test email to the admin, then saved (the spaces
	// Google shows in an app password are dropped).
	ok := call("PUT", "", form(map[string]any{"host": " SMTP.gmail.com. "}))
	require.Equal(t, 200, ok.Code, ok.Raw)
	require.Equal(t, "console", ok.Body["source"])
	require.Equal(t, "smtp.gmail.com", ok.Body["host"])
	require.NotContains(t, ok.Raw, hidden)
	require.Len(t, srv.Messages(), 1)
	require.Equal(t, []string{rootEmail}, srv.Messages()[0].To)
	var leaks int
	require.NoError(t, admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM platform.email_settings x WHERE row_to_json(x)::text LIKE '%abcdefgh%')
		+ (SELECT count(*) FROM platform.platform_audit_log a WHERE row_to_json(a)::text LIKE '%abcdefgh%' OR row_to_json(a)::text LIKE '%wrong-password%')`).Scan(&leaks))
	require.Zero(t, leaks, "the password is nowhere in clear text")

	// The worker's sender uses it at once, with its From address.
	require.True(t, e.mail.Ready(ctx))
	_, err := e.mail.Send(ctx, mailer.Message{From: mailer.Address{Name: "POS Test", Email: "server@pos.test"},
		To: []mailer.Address{{Email: "ravi@example.org"}}, Subject: "Hello", TextBody: "Hi", MessageID: "x@pos.test"})
	require.NoError(t, err)
	require.Equal(t, user, srv.Messages()[1].From)

	// The saved password stays for the same server and username only.
	require.Equal(t, 200, call("PUT", "", form(map[string]any{"password": ""})).Code)
	moved := call("PUT", "", form(map[string]any{"password": "", "host": "smtp.nowhere.test"}))
	require.Equal(t, 400, moved.Code)
	require.NotEmpty(t, field(moved, "password"), "never sent to another server")

	// Emails held up by the old login: reported, then sent again.
	_, err = admin.Exec(ctx, `INSERT INTO platform.email_outbox (idempotency_key, kind, to_addr, template, template_data, status, attempts, last_error_class, last_error, next_retry_at, created_at)
		VALUES ('es-1', 'platform_notice', 'a@b.test', 'ops_alert', '{}', 'failed', 3, 'auth', 'smtp_535: Username and Password not accepted', now() + interval '1 hour', now() + interval '1 minute'),
		       ('es-2', 'platform_notice', 'a@b.test', 'ops_alert', '{}', 'dead', 8, 'auth', 'smtp_535: Username and Password not accepted', now(), now() + interval '1 minute'),
		       ('es-3', 'platform_notice', 'a@b.test', 'ops_alert', '{}', 'dead', 1, 'permanent', 'smtp_550: no such user', now(), now() + interval '1 minute')`)
	require.NoError(t, err)
	h := call("GET", "", nil).Body["health"].(map[string]any)
	require.Equal(t, true, h["failing"])
	require.EqualValues(t, 1, h["notSent"], "a wrong address is not a login problem")
	require.Contains(t, h["problem"], "refused this username or password")
	require.Equal(t, 200, call("POST", "/resend", map[string]any{}).Code)
	var again, dead int
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'pending' AND attempts = 0 AND next_retry_at <= now()), count(*) FILTER (WHERE status = 'dead')
		FROM platform.email_outbox WHERE idempotency_key LIKE 'es-%'`).Scan(&again, &dead))
	require.Equal(t, []int{2, 1}, []int{again, dead})
	require.Equal(t, false, call("GET", "", nil).Body["health"].(map[string]any)["failing"])

	// A test to any address; then nothing to go back to on this server.
	require.Equal(t, 200, call("POST", "/test", map[string]any{"to": "me@example.org"}).Code)
	require.Equal(t, 400, call("POST", "/test", map[string]any{"to": "not an address"}).Code)
	require.Equal(t, 409, call("DELETE", "", nil).Code)

	// With a login in the server file, removing goes back to it.
	mailServer = mailer.Server{Host: "relay.internal", Port: 25, TLS: mailer.TLSNone, Username: "file-user"}
	t.Cleanup(func() { mailServer = mailer.Server{} })
	e2 := newEnv(t)
	e.h = e2.h
	back := call("DELETE", "", nil)
	require.Equal(t, 200, back.Code, back.Raw)
	require.Equal(t, "server", back.Body["source"])
	require.Equal(t, "file-user", back.Body["username"])
}
