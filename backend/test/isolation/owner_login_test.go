//go:build integration

package isolation

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The console's owner login card: the state of the owner's email and
// password, and sending the email again.
func TestConsoleOwnerLogin(t *testing.T) {
	ctx := context.Background()
	l := billingTenant(t, "owner-login")
	tok := superAdmin(t)
	path := "/api/platform/tenants/" + tenants[l].ID + "/owner-login"
	get := func() map[string]any {
		r := do(t, rq{method: "GET", host: adminHost, path: path, token: tok})
		require.Equal(t, 200, r.Code, r.Raw)
		return r.Body
	}
	resend := func() resp { return do(t, rq{method: "POST", host: adminHost, path: path + "/resend", token: tok}) }
	mail := func() map[string]any { return get()["mail"].(map[string]any) }
	sent := func() bool { return mail()["status"] == "sent" }
	exec := func(sql string) {
		_, err := admin(t).Exec(ctx, sql, tenants[l].ID)
		require.NoError(t, err)
	}
	// As if the last email and click were long ago.
	later := func() {
		exec(`UPDATE platform.email_outbox SET sent_at = sent_at - interval '5 minutes', created_at = created_at - interval '5 minutes'
			WHERE template = 'tenant_welcome' AND template_data->>'tenant_id' = $1`)
		exec(`UPDATE platform.platform_audit_log SET at = at - interval '5 minutes' WHERE target_tenant = $1 AND action = 'tenant.owner_login_resend'`)
	}
	welcomes := func() (n int) {
		require.NoError(t, admin(t).QueryRow(ctx, `SELECT count(*) FROM platform.email_outbox
			WHERE template = 'tenant_welcome' AND template_data->>'tenant_id' = $1`, tenants[l].ID).Scan(&n))
		return n
	}

	require.Eventually(t, sent, 20*time.Second, 100*time.Millisecond)
	v := get()
	require.Equal(t, tenants[l].OwnerEmail, v["email"])
	require.Equal(t, false, v["passwordSet"])
	require.Equal(t, "invite", mail()["kind"])
	require.Equal(t, 429, resend().Code, "it went out just now")

	// Sent again: a second email with a working link; then a pause.
	later()
	r := resend()
	require.Equal(t, 200, r.Code, r.Raw)
	require.NotContains(t, r.Raw, "token", "the console never sees the link")
	require.Equal(t, 2, welcomes())
	require.Eventually(t, sent, 20*time.Second, 100*time.Millisecond)
	require.Equal(t, 429, resend().Code)

	// An email waiting for its next try goes out now, not twice.
	later()
	exec(`UPDATE platform.email_outbox SET status = 'failed', sent_at = NULL, next_retry_at = now() + interval '1 hour', last_error = 'try again later'
		WHERE id = (SELECT max(id) FROM platform.email_outbox WHERE template = 'tenant_welcome' AND template_data->>'tenant_id' = $1)`)
	require.Equal(t, "try again later", mail()["error"])
	require.NotNil(t, mail()["nextTryAt"])
	require.Equal(t, 200, resend().Code)
	require.Equal(t, 2, welcomes())
	require.Eventually(t, sent, 20*time.Second, 100*time.Millisecond)

	// With a password set, the owner gets a reset link instead.
	later()
	ownerLogin(t, l)
	require.Equal(t, true, get()["passwordSet"])
	require.NotNil(t, get()["lastLoginAt"])
	r = resend()
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, "reset", r.Body["mail"].(map[string]any)["kind"])
	require.Equal(t, 2, welcomes())
	waitMailSubject(t, tenants[l].OwnerEmail, "password")

	require.Equal(t, 404, do(t, rq{method: "GET", host: adminHost, path: "/api/platform/tenants/not-a-tenant/owner-login", token: tok}).Code)
}
