//go:build integration

package platform_test

import (
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/tejas1112001/POS_inventory/backend/internal/apperr"
	"github.com/tejas1112001/POS_inventory/backend/internal/authtoken"
	"github.com/tejas1112001/POS_inventory/backend/internal/platform"
)

// consoleSpec is the expected access rule for one console route, taken
// from PHASE1_DESIGN §7.1 (roles) and §7.2 (step-up), not from the code.
type consoleSpec struct {
	public bool            // no token (sign-in flow)
	roles  map[string]bool // roles that may call it; nil = any signed-in user
	stepUp bool
}

const (
	sa  = platform.RoleSuperAdmin
	ba  = platform.RoleBillingAdmin
	sup = platform.RoleSupport
)

func roles(rs ...string) map[string]bool {
	m := map[string]bool{}
	for _, r := range rs {
		m[r] = true
	}
	return m
}

var consoleMatrix = map[string]consoleSpec{
	"POST /auth/login":              {public: true},
	"POST /auth/mfa/verify":         {public: true},
	"POST /auth/mfa/enroll":         {public: true},
	"POST /auth/mfa/enroll/confirm": {public: true},
	"POST /auth/password/change":    {public: true}, // challenge or signed-in session, checked inside
	"POST /auth/invite/accept":      {public: true}, // the invite token is the credential
	"POST /auth/refresh":            {public: true}, // cookie + CSRF
	"POST /auth/logout":             {public: true}, // cookie + CSRF

	"GET /me":            {},
	"POST /auth/step-up": {},

	// tenants:view = all three roles.
	"GET /tenants":      {roles: roles(sa, ba, sup)},
	"GET /tenants/{id}": {roles: roles(sa, ba, sup)},
	// tenants:create / edit / slug = super_admin; slug needs step-up.
	"POST /tenants":                         {roles: roles(sa)},
	"PATCH /tenants/{id}":                   {roles: roles(sa)},
	"POST /tenants/{id}/slug":               {roles: roles(sa), stepUp: true},
	"POST /tenants/{id}/business-type":      {roles: roles(sa), stepUp: true}, // industry P1: tenants:edit + step-up
	"POST /tenants/{id}/provisioning/retry": {roles: roles(sa)},
	"POST /tenants/{id}/owner-invite":       {roles: roles(sa), stepUp: true},
	// The owner's sign-in state and sending the email again: it goes only to
	// the owner's own address and shows no link, so no step-up.
	"GET /tenants/{id}/owner-login":         {roles: roles(sa, ba, sup)},
	"POST /tenants/{id}/owner-login/resend": {roles: roles(sa)},
	// UI S9: overview, contacts and notes. Reading: tenants:view (all three
	// roles); changing: tenants:edit (super_admin). No step-up: they touch
	// no tenant data and change no access.
	"GET /tenants/{id}/overview":          {roles: roles(sa, ba, sup)},
	"GET /tenants/{id}/contacts":          {roles: roles(sa, ba, sup)},
	"GET /tenants/{id}/notes":             {roles: roles(sa, ba, sup)},
	"POST /tenants/{id}/contacts":         {roles: roles(sa)},
	"PUT /tenants/{id}/contacts/{cid}":    {roles: roles(sa)},
	"DELETE /tenants/{id}/contacts/{cid}": {roles: roles(sa)},
	"POST /tenants/{id}/notes":            {roles: roles(sa)},
	// Overrides (S9 security note): read with tenants:view; change only as
	// super_admin (tenants:override) with step-up.
	"GET /override-keys":                        {roles: roles(sa, ba, sup)},
	"GET /business-types":                       {roles: roles(sa, ba, sup)},
	"GET /tenants/{id}/overrides":               {roles: roles(sa, ba, sup)},
	"POST /tenants/{id}/overrides":              {roles: roles(sa), stepUp: true},
	"POST /tenants/{id}/overrides/{oid}/revoke": {roles: roles(sa), stepUp: true},
	// Platform users (S10 item 1): platform_users:manage = super_admin;
	// every change needs step-up.
	"GET /platform-users":                   {roles: roles(sa)},
	"POST /platform-users":                  {roles: roles(sa), stepUp: true},
	"POST /platform-users/{uid}/invite":     {roles: roles(sa), stepUp: true},
	"POST /platform-users/{uid}/role":       {roles: roles(sa), stepUp: true},
	"POST /platform-users/{uid}/deactivate": {roles: roles(sa), stepUp: true},
	"POST /platform-users/{uid}/reactivate": {roles: roles(sa), stepUp: true},
	"POST /platform-users/{uid}/reset-mfa":  {roles: roles(sa), stepUp: true},
	// suspend / reactivate: super_admin and billing_admin, step-up.
	"POST /tenants/{id}/suspend":    {roles: roles(sa, ba), stepUp: true},
	"POST /tenants/{id}/reactivate": {roles: roles(sa, ba), stepUp: true},
	// delete / restore: super_admin, step-up.
	"DELETE /tenants/{id}":                 {roles: roles(sa), stepUp: true},
	"POST /tenants/{id}/restore":           {roles: roles(sa), stepUp: true},
	"GET /tenants/{id}/deletion":           {roles: roles(sa, ba, sup)},
	"POST /tenants/{id}/finalise-deletion": {roles: roles(sa), stepUp: true},
	// export / restore-test: super_admin, both with step-up (§7.1; restore
	// tests since the owner's decision of 2026-11-02).
	"POST /tenants/{id}/exports":       {roles: roles(sa), stepUp: true},
	"GET /tenants/{id}/exports":        {roles: roles(sa)},
	"POST /tenants/{id}/restore-tests": {roles: roles(sa), stepUp: true},
	"GET /tenants/{id}/restore-tests":  {roles: roles(sa)},
	// plans:manage = super_admin, billing_admin; the plan list is also
	// readable with billing:view (support).
	"GET /plans":        {roles: roles(sa, ba, sup)},
	"POST /plans":       {roles: roles(sa, ba)},
	"PATCH /plans/{id}": {roles: roles(sa, ba)},
	// billing:view = all three; manage = super_admin, billing_admin.
	"GET /tenants/{id}/billing":                     {roles: roles(sa, ba, sup)},
	"GET /billing/expiring":                         {roles: roles(sa, ba, sup)},
	"GET /billing/past-due":                         {roles: roles(sa, ba, sup)},
	"GET /billing/invoices":                         {roles: roles(sa, ba, sup)},
	"GET /billing/drift":                            {roles: roles(sa, ba, sup)},
	"POST /tenants/{id}/subscription":               {roles: roles(sa, ba), stepUp: true},
	"GET /tenants/{id}/subscription/preview":        {roles: roles(sa, ba)},
	"POST /tenants/{id}/subscription/cancel-change": {roles: roles(sa, ba), stepUp: true},
	"POST /tenants/{id}/subscription/extend-trial":  {roles: roles(sa, ba)},
	"POST /tenants/{id}/subscription/grace":         {roles: roles(sa, ba)},
	"POST /tenants/{id}/subscription/cancel":        {roles: roles(sa, ba), stepUp: true},
	// audit: everyone (own actions or all).
	"GET /audit": {roles: roles(sa, ba, sup)},
	// The platform's own email login: super_admin; changing it needs step-up.
	"GET /email-settings":         {roles: roles(sa)},
	"PUT /email-settings":         {roles: roles(sa), stepUp: true},
	"DELETE /email-settings":      {roles: roles(sa), stepUp: true},
	"POST /email-settings/test":   {roles: roles(sa)},
	"POST /email-settings/resend": {roles: roles(sa)},
	// Partner program (docs/PARTNER_PROGRAM.md): partners:view = all three;
	// manage and payouts = super_admin, billing_admin; step-up for rules,
	// commission approvals, cancellations and payouts.
	"GET /partners":                          {roles: roles(sa, ba, sup)},
	"GET /partners/{pid}":                    {roles: roles(sa, ba, sup)},
	"POST /partners/{pid}/approve":           {roles: roles(sa, ba)},
	"POST /partners/{pid}/reject":            {roles: roles(sa, ba)},
	"POST /partners/{pid}/suspend":           {roles: roles(sa, ba)},
	"POST /partners/{pid}/reactivate":        {roles: roles(sa, ba)},
	"POST /partners/{pid}/setup-link":        {roles: roles(sa, ba)},
	"PUT /partners/{pid}/rule":               {roles: roles(sa, ba), stepUp: true},
	"GET /partner-leads":                     {roles: roles(sa, ba, sup)},
	"PATCH /partner-leads/{lid}":             {roles: roles(sa, ba)},
	"POST /partner-leads/{lid}/link":         {roles: roles(sa, ba)},
	"GET /partner-rules":                     {roles: roles(sa, ba, sup)},
	"POST /partner-rules":                    {roles: roles(sa, ba), stepUp: true},
	"PATCH /partner-rules/{rid}":             {roles: roles(sa, ba), stepUp: true},
	"GET /partner-commissions":               {roles: roles(sa, ba, sup)},
	"POST /partner-commissions/sync":         {roles: roles(sa, ba)},
	"POST /partner-commissions/approve":      {roles: roles(sa, ba), stepUp: true},
	"POST /partner-commissions/{cid}/cancel": {roles: roles(sa, ba), stepUp: true},
	"POST /partner-commissions/{cid}/refund": {roles: roles(sa, ba), stepUp: true},
	"GET /partner-payouts":                   {roles: roles(sa, ba, sup)},
	"POST /partner-payouts":                  {roles: roles(sa, ba), stepUp: true},
	"GET /partner-report":                    {roles: roles(sa, ba, sup)},
}

// consoleRoutes walks the console router as mounted in posd.
func consoleRoutes(t *testing.T, e *env) []string {
	t.Helper()
	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) { e.ph.Mount(api) })
	var out []string
	require.NoError(t, chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(strings.TrimPrefix(route, "/api/platform"), "/")
		out = append(out, method+" "+route)
		return nil
	}))
	sort.Strings(out)
	return out
}

func codeOf(r resp) string { s, _ := r.Body["code"].(string); return s }

func TestConsoleRouteMatrix(t *testing.T) {
	e := newEnv(t)
	root := rootSession(t, e)
	sessions := map[string]session{
		sa:  e.mfaLogin(t, rootEmail, newPW, root.secret), // a fresh session: no step-up yet
		ba:  e.mfaLogin(t, "matrix-billing@platform.test", "matrix-billing-pass-321", addUser(t, e, "matrix-billing@platform.test", ba, "matrix-billing-pass-321")),
		sup: e.mfaLogin(t, "matrix-support@platform.test", "matrix-support-pass-321", addUser(t, e, "matrix-support@platform.test", sup, "matrix-support-pass-321")),
	}

	// The table and the router list the same routes.
	routes := consoleRoutes(t, e)
	want := make([]string, 0, len(consoleMatrix))
	for k := range consoleMatrix {
		want = append(want, k)
	}
	sort.Strings(want)
	require.Equal(t, want, routes, "every console route needs a row in consoleMatrix (and every row a route)")

	// A tenant token is signed with a different key and audience.
	tenantTok, _, err := e.tenSign.Sign("admin.pos.test", "1", authtoken.Claims{TenantID: "abcdefghij"})
	require.NoError(t, err)

	const ghost = "zzzzzzzzzz" // a well-formed tenant ID that does not exist
	checked := 0
	for _, key := range routes {
		spec := consoleMatrix[key]
		method, pattern, _ := strings.Cut(key, " ")
		id := ghost
		if strings.HasPrefix(pattern, "/plans/") {
			id = "999999"
		}
		path := strings.ReplaceAll(pattern, "{id}", id)
		var body any
		if method != http.MethodGet {
			body = map[string]any{}
		}
		if spec.public {
			r := e.do(req{method: method, path: path, body: body})
			require.NotEqual(t, 404, r.Code, "%s exists", key)
			require.Less(t, r.Code, 500, "%s: %s", key, r.Raw)
			continue
		}
		for name, tok := range map[string]string{"no token": "", "tenant token": tenantTok, "garbage": "x.y.z"} {
			r := e.do(req{method: method, path: path, body: body, token: tok})
			require.Equal(t, 401, r.Code, "%s with %s: %s", key, name, r.Raw)
		}
		for role, s := range sessions {
			r := e.do(req{method: method, path: path, body: body, token: s.token})
			switch {
			case spec.roles != nil && !spec.roles[role]:
				require.Equal(t, 403, r.Code, "%s as %s: %s", key, role, r.Raw)
				require.Equal(t, apperr.CodeForbidden, codeOf(r), "%s as %s", key, role)
			case spec.stepUp:
				require.Equal(t, 403, r.Code, "%s as %s without step-up: %s", key, role, r.Raw)
				require.Equal(t, apperr.CodeStepUpRequired, codeOf(r), "%s as %s", key, role)
			default:
				// Allowed: the request reaches the handler (a missing tenant,
				// plan or field is the handler's answer).
				require.NotContains(t, []string{apperr.CodeUnauthenticated, apperr.CodeForbidden, apperr.CodeStepUpRequired}, codeOf(r),
					"%s as %s: %s", key, role, r.Raw)
				require.Less(t, r.Code, 500, "%s as %s: %s", key, role, r.Raw)
			}
		}
		checked++
	}
	t.Logf("console matrix: %d routes, %d protected x 3 roles", len(routes), checked)
}
