# Billing Design — Razorpay SaaS Subscriptions

| | |
|---|---|
| Status | Phase 1: full design, revised 2026-10-15 after review. Phase 2 builds the minimum (§9) |
| Decided | Trial 14 d, grace 7 d, read-only 30 d, deletion 90 d (Q-14). Plans and prices are set later by the owner through the Super Admin console; none are hard-coded |
| Provider | Razorpay Subscriptions API, INR, behind `BillingProvider` |
| Rule | Only a **verified webhook** (or a server-side reconcile pull) changes subscription status. Client-side "payment done" is never trusted |
| Separation | SaaS billing (platform ↔ tenant) is completely separate from POS payments (tenant ↔ shop customer) |

---

## 1. Interfaces

```go
// internal/billing
type BillingProvider interface {
    CreateCustomer(ctx context.Context, t TenantRef, email, name string) (providerCustomerID string, err error)
    CreateSubscription(ctx context.Context, req CreateSubscriptionReq) (Subscription, error) // returns short_url for checkout
    ChangePlan(ctx context.Context, providerSubID, newProviderPlanID string, at ChangeAt) (Subscription, error)
    CancelSubscription(ctx context.Context, providerSubID string, atPeriodEnd bool) error
    FetchSubscription(ctx context.Context, providerSubID string) (Subscription, error)       // reconcile
    ListInvoices(ctx context.Context, providerSubID string) ([]Invoice, error)
    VerifyWebhook(rawBody []byte, headers http.Header) (Event, error)                        // signature + parse
}

// internal/payments  (tenant POS payments, recorded only)
type PaymentProvider interface {
    Name() string                                  // "manual" (cash/card/UPI recorded) by default
    Capture(ctx context.Context, p PaymentIntent) (PaymentResult, error)
}
```

Razorpay implementation: plain `net/http` client with Basic auth (`RAZORPAY_KEY_ID:RAZORPAY_KEY_SECRET`), 10 s timeout, retries only on idempotent GETs. We **don't** use `razorpay-go` (v1.4.1): we need only ~6 REST calls, and a thin typed client is easier to test, keeps the dependency tree small, and lets us control timeouts and logging (no secret leakage). Key/secret/webhook secret come from env or the secret manager, are never logged and are never returned by any API.

## 2. Platform tables

```sql
CREATE TABLE platform.plans (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code text NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9_]{2,40}$'),
  name text NOT NULL,
  price_minor bigint NOT NULL CHECK (price_minor >= 0),  -- paise
  currency char(3) NOT NULL DEFAULT 'INR',
  billing_interval text NOT NULL CHECK (billing_interval IN ('monthly','yearly')),
  razorpay_plan_id text UNIQUE,
  trial_days int NOT NULL DEFAULT 14,
  limits jsonb NOT NULL,        -- {"max_stores":1,"max_users":3,"max_products":500,"max_emails_per_day":300,"max_storage_mb":500}
  features jsonb NOT NULL,      -- {"reports_export":true,"public_shop":true,"tenant_smtp":true,"custom_domain":false,"multi_store":false}
  is_public boolean NOT NULL DEFAULT true, is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE platform.subscriptions (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  tenant_id text NOT NULL UNIQUE REFERENCES platform.tenants(id),   -- one current subscription per tenant
  plan_id bigint NOT NULL REFERENCES platform.plans(id),
  provider text NOT NULL DEFAULT 'razorpay',
  provider_customer_id text, provider_subscription_id text UNIQUE,
  status text NOT NULL CHECK (status IN ('trialing','active','past_due','grace','suspended',
                                         'cancelled','expired','read_only')),
  provider_status text,                        -- raw Razorpay status for diagnostics
  trial_end timestamptz, current_period_start timestamptz, current_period_end timestamptz,
  grace_end timestamptz, cancel_at_period_end boolean NOT NULL DEFAULT false, cancelled_at timestamptz,
  last_event_at timestamptz,                   -- created_at of the last applied provider event (ordering guard)
  checkout_short_url text,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON platform.subscriptions (status, current_period_end);
CREATE INDEX ON platform.subscriptions (status, trial_end);

CREATE TABLE platform.invoices (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  tenant_id text NOT NULL REFERENCES platform.tenants(id),
  subscription_id bigint REFERENCES platform.subscriptions(id),
  provider_invoice_id text NOT NULL UNIQUE,
  amount_minor bigint NOT NULL, currency char(3) NOT NULL,
  status text NOT NULL,                        -- issued | paid | partially_paid | cancelled | expired
  issued_at timestamptz, paid_at timestamptz, short_url text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE platform.billing_events (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  provider text NOT NULL DEFAULT 'razorpay',
  event_id text NOT NULL,                      -- x-razorpay-event-id
  event_type text NOT NULL,
  provider_created_at timestamptz,             -- payload.created_at (covered by the signature)
  signature_valid boolean NOT NULL,
  payload jsonb,                               -- stored only if signature_valid; PII-minimized
  received_at timestamptz NOT NULL DEFAULT now(),
  processed_at timestamptz, outcome text, error text,
  UNIQUE (provider, event_id)
);
```

No card/UPI/bank details are ever stored. Razorpay's hosted checkout collects them.

## 3. Lifecycle

```
             trial ends,                     charge fails            grace_end passes /
 [trialing] ──no payment──▶ [read_only*]    [active] ──(pending)──▶ [past_due → grace] ──(halted)──▶ [suspended]
     │ first charge                ▲            ▲  │ charged                │ charged                  │ charged / manual
     └──(authenticated/activated)──┼────────────┘  └──(cancelled)──▶ [cancelled]──period end──▶ [read_only]
                                   │                                                                  │
                                   └───────────────── reactivated (charged / super admin) ◀────────────┘
 [read_only] ──READ_ONLY_DAYS──▶ [pending_deletion] ──RETENTION──▶ [eligible] ──Super Admin step-up──▶ [deleted]
```
\* Trial expiry without payment goes to `read_only` (data visible, writes blocked) instead of a hard lock, so owners can still subscribe. Configurable.

Pay first (Dec 2026): a shop created with `startMode: pay_first` starts `read_only` with no `trial_end`, and opens with its first payment. Its deletion clock starts at creation. The 24-hour wait after a trial applies only when a payment method is set up at the provider, not when the payment window was only opened.

**One access rule** (TENANCY §5 step 5 enforces exactly this table):

| Tenant status | Login/refresh | Reads | Writes (POS, sales…) | Billing routes (`GET /api/billing/subscription`, `POST /api/billing/checkout`) |
|---|---|---|---|---|
| trialing, active | ✔ | ✔ | ✔ | ✔ |
| past_due / grace | ✔ + banner | ✔ | ✔ | ✔ |
| cancelled (paid period still running) | ✔ + banner | ✔ | ✔ until `current_period_end`, then the job sets `read_only` | ✔ (resubscribe) |
| read_only | ✔ + banner | ✔ | ✘ `403 TENANT_READ_ONLY` | ✔ **exempt from the read-only gate**, so the owner can pay to return |
| suspended | **✘** (`403 TENANT_SUSPENDED`), refresh tokens rejected | ✘ | ✘ | ✘ (no session). Payment via the Razorpay link in the email (Q-11, §10) |
| pending_deletion | ✘ | ✘ | ✘ | ✘ (Super Admin can restore) |

The billing routes still need `billing:view` / `billing:manage` (owner by default), and they are blocked for impersonation sessions.

**Timeline (Q-14, starting point confirmed in O-4):** trial 14 days → if unpaid, `read_only`. Charge failure → `past_due`/`grace` for 7 days → `suspended`. Day 0 of the restriction clock is the day the tenant first becomes `read_only` **or** `suspended`. Day 30 (`READ_ONLY_DAYS`): → `pending_deletion` (no login; a final export is taken). Day 90 (`RETENTION_DAYS`, counted from day 0): **eligible for deletion only**. No automatic drop in v1 (O-4): warning emails, a verified final export, then a Super Admin deletes with step-up and typed confirmation (OPERATIONS §6.4). Paying at any point before day 90 returns the tenant to `active` (a Super Admin restores from `pending_deletion`).

Event → transition mapping (applied only if `event.created_at >= subscriptions.last_event_at`, otherwise logged as `stale_ignored`):

| Razorpay event | Transition |
|---|---|
| `subscription.authenticated` | record provider ids; stays `trialing` (or → `active` if no trial) |
| `subscription.activated` | → `active`; set period |
| `subscription.charged` | → `active`; extend `current_period_end`; clear grace; upsert invoice; payment receipt (once per invoice) |
| `subscription.pending` | → `past_due`; `grace_end = now + GRACE_DAYS` (only set once per incident) → "payment failed" notice |
| `subscription.halted` | → `suspended` if `now ≥ grace_end`, else stay `grace` (job suspends at `grace_end`). How a halted subscription comes back is unverified (§10) |
| `subscription.cancelled` | → `cancelled`; `read_only` at period end (job) |
| `subscription.completed` | → `expired` → `read_only` |
| `subscription.paused` / `resumed` | → `read_only` / `active` |
| `subscription.updated` | update plan/period fields only |
| `invoice.paid`, `invoice.expired` | upsert invoice |
| `payment.failed` | log only (the subscription events drive state) |

All transitions go through one function `billing.Apply(tx, sub, event)` with a table-driven transition matrix, unit-tested for every (state, event) pair, including illegal ones.

**Plan limits** (server-side, from the active plan, cached 60 s): stores, users, products, emails/day, storage. Checked in the service layer inside the tenant transaction, with `pg_advisory_xact_lock(hashtextextended('<tenant>:limit:<resource>',0))` so two concurrent creates can't both pass. Over limit → `403 PLAN_LIMIT_REACHED`. Downgrade below current usage: allowed, but creation stays blocked until usage is under the limit. Nothing is deleted. Feature flags (`reports_export`, `public_shop`, `tenant_smtp`, `custom_domain`) → `403 FEATURE_NOT_IN_PLAN`.

## 4. Webhook `/api/platform/webhooks/razorpay`

Served only on the admin host (Razorpay is configured with `https://admin.<BASE_DOMAIN>/api/platform/webhooks/razorpay`).

1. Rate limit (per source IP, 600/min) and body cap 256 KiB. Optionally restrict to Razorpay's published webhook IPs at the proxy.
2. Read the **raw body** bytes before any JSON parsing.
3. `expected = hex(HMAC-SHA256(RAZORPAY_WEBHOOK_SECRET, rawBody))`; compare with the `X-Razorpay-Signature` header using `hmac.Equal` (constant time). Missing/invalid → `400`, store a `billing_events` row with `signature_valid=false` and **no payload**, increment `pos_webhook_signature_failures_total` (alert).
4. Dedupe: `INSERT INTO billing_events (event_id = header x-razorpay-event-id, …) ON CONFLICT DO NOTHING RETURNING id`. No row returned → duplicate → `200` immediately (Razorpay may deliver the same event more than once).
5. Staleness: Razorpay's signature has no timestamp, but `payload.created_at` is inside the signed body. Events older than `WEBHOOK_MAX_AGE` (72 h) are stored with outcome `stale` and **not applied**; the reconcile job pulls the truth from the API instead. Out-of-order events are handled by the `last_event_at` guard.
6. Apply in one platform transaction: lock subscription `FOR UPDATE`, `billing.Apply`, update `tenants.status`, write `platform_audit_log` (actor `system:razorpay`), enqueue notifications (outbox in the same tx), `NOTIFY tenant_changed`.
7. Respond `200` quickly. Heavy work (emails) is async. On internal error → `500` so Razorpay retries; the event row stays with `processed_at IS NULL` and the retry is picked up idempotently.

**Pull** (`internal/billing/pull.go`, 2026-12-13): the server fetches the subscription and its invoices and applies them as a synthetic event through the same `Apply`. It runs after the payment popup (`POST /api/billing/confirm`), before every checkout (so nobody pays twice) and in the hourly **reconcile job**. It applies payments and, since 2026-12-14, bad news too: `pending` (a renewal failed; Razorpay retries once a day for 3 days), `halted` (it gave up), `cancelled`, `completed`, `paused`. So the grace period starts within an hour of a failed renewal without any webhook. **What is paid comes from the paid invoices, not from the subscription's dates:** in test mode (2026-12-14) Razorpay kept a subscription `active` after a failed charge and moved `current_end` on to months nobody had paid. So the period ends with the newest paid invoice (`settle`); an invoice after it that stays open for 24 hours counts as `halted` even when Razorpay says active. Other differences are only reported in the Super Admin billing view. A row changed by a webhook or an operator during the fetch is left alone.

## 5. Checkout flow (tenant owner)
1. Owner (`billing:manage`) clicks Subscribe/Change plan → `POST /api/billing/checkout {planCode}`.
2. Server first pulls the shop's earlier subscription: paid → `409` and the shop is active; unpaid and still fitting (same plan and first-charge date) → used again; unpaid and outdated → replaced and cancelled at Razorpay. Otherwise it creates the customer if missing and a subscription for `plans.razorpay_plan_id` (`notes: {tenant_id}`). It returns `{url, keyId, subscriptionId, email}` (the key ID is public).
3. The browser opens Razorpay's popup (checkout.js) with them, then calls `POST /api/billing/confirm`, which sends nothing and answers `active`, `scheduled` (first charge at trial end) or `waiting` from Razorpay's own data. **The browser's word never changes a status.** Without a `keyId` (fake provider) it goes to `url`. Razorpay's hosted `short_url` page showed "Hosted page is not available" on the test account.
   The popup's script, frames and calls are allowed by the security policy of the `/billing` document only (`cspBilling`), with `Cross-Origin-Opener-Policy: same-origin-allow-popups` for the bank's window. A user who came to Billing from a menu link gets one page reload when they click Subscribe.
   **Overdue** (`past_due`, `grace`): while Razorpay retries (`pending`), `POST /api/billing/update-card` returns the same subscription and the popup opens with `subscription_card_change`, which charges the overdue invoice to the new card. Once `halted` (or counted as such), the shop starts the plan again (checkout) and the old subscription is cancelled; the new period starts on the day of payment. With the popup on, overdue emails link to the shop, not to the hosted page. The platform inbox is told about every failed payment and suspension; a suspended owner gets in again with "Apply grace" in the console.
4. For suspended tenants (no login, Q-11), the "payment failed / suspended" emails contain a Razorpay-hosted payment link (no app session needed). Which link that is (the existing subscription's link, the pending invoice's `short_url`, or a new subscription's `short_url`) depends on the test-mode result in §10.

## 6. Notifications (scheduled job, deduplicated)

Daily job at `BILLING_NOTIFY_HOUR` (default 03:30 UTC = 09:00 IST). Each notice writes `platform.notification_log (tenant_id, kind, period_key)` with a **unique** constraint in the same transaction as the outbox row, so re-runs and multiple workers can't send duplicates.

| Kind | When | period_key | Channel |
|---|---|---|---|
| `trial_ending_7/3/1` | `trial_end - now` crosses 7/3/1 days | `trial_end::date` | email (owner + billing email) + banner |
| `subscription_ending_7/3/1` | `cancel_at_period_end` and `current_period_end` crosses 7/3/1 | `current_period_end::date` | email + banner |
| `renewal_upcoming` | an automatic payment is 3 days away (the renewal, or the first payment after a trial with the payment set up; not when cancelled) | the payment date | email with plan, date and amount; banner from 7 days before, only for users with `billing:manage` |
| `payment_receipt` | an invoice is stored as paid for the first time (first payment, renewal, plan change; by webhook or by asking the provider) | invoice id | email: plan, amount, paid on, valid until, next payment, payment and invoice IDs. Not a GST invoice. `CONTACT_EMAIL` gets a short copy |
| `payment_failed` | `subscription.pending` | grace incident start date | email + banner |
| `grace_ending` | 1 day before `grace_end` | `grace_end::date` | email + banner |
| `suspended` | → suspended | suspension timestamp | email |
| `reactivated` | suspended/read_only → active (not the first payment of a pay-first shop) | reactivation timestamp | email + banner |

- Sent via **platform SMTP** to the owner (and billing contact).
- In-app banner: `GET /api/notifications/banners` merges the billing banner (derived from status) and platform announcements; per-user dismissal (except for critical billing banners).
- Super Admin: "Expiring soon" (trials/periods ending ≤ 7 d) and "Past due" lists, plus a manual reminder action (rate-limited 1/day/tenant, audited).

Dates in billing emails and banners are Indian dates: Razorpay's periods end at midnight there.

## 7. Super Admin billing capabilities
Assign/change plan (provider `ChangePlan`, or local-only for comped plans), extend trial (`trial_end += n`, audited, reason required), apply grace (`grace_end = …`), cancel (step-up), view invoices + Razorpay status, run reconcile. Every action → platform audit log with before/after.

## 8. Security checklist
- Raw-body HMAC-SHA256, `hmac.Equal`, secret from env only, ≥ 16 random chars enforced at startup.
- Idempotency by `x-razorpay-event-id` (unique), out-of-order guard, staleness window, rate limit, body cap.
- Webhook endpoint has no auth cookies, no CORS, and does not reflect input.
- Status changes only from verified events or provider pulls. `POST /api/billing/checkout` never activates anything.
- Amounts in integer paise in platform tables; no floats.
- Tests (Phase 3): bad/missing signature, body tampered after signing, duplicate event, out-of-order events, stale event, each lifecycle transition, grace → suspension job, notification dedupe across two workers, plan-limit races (parallel creates at the limit).

## 9. Phase 2 minimum
Tables + migrations; `BillingProvider` interface + Razorpay create/fetch/cancel + `VerifyWebhook`; webhook endpoint with all checks; transition matrix; plan-limit enforcement (stores, users, products, emails/day); scheduled notifications (trial/subscription ending, payment failed, suspended, reactivated); Super Admin: create/edit plans (prices set by the owner), assign plan, extend trial, expiring/past-due lists; tenant: subscription view + checkout link + banners. Deferred: proration UI, coupons, GST invoices for the SaaS itself (Razorpay invoices cover it initially), custom domains.

## 10. Verify in Razorpay test mode (before step 16 is built)

These behaviours decide code paths, and I could not confirm them from the documentation alone. Each one is checked in a Razorpay test account, and the results go into `docs/spikes/RAZORPAY_TEST_MODE.md` before the billing step starts.

| # | Question | Why it matters | Code path depending on it |
|---|---|---|---|
| R1 | **Can a `halted` subscription be revived by paying?** Pay the pending invoice's `short_url` (and separately the subscription's own link) from the emailed link. Does it go back to `active`, and which events fire (`subscription.charged`, `subscription.activated`, `subscription.resumed`, `invoice.paid`)? | Q-11: a suspended tenant cannot log in and must be able to pay from the email | **Revivable**: the suspended email carries that link and the webhook reactivates. **Not revivable**: the lifecycle job creates a **new** subscription for the same plan, cancels the halted one, emails the new `short_url`, and the first charge on it reactivates the tenant |
| R2 | After revival (or a new subscription), what are `current_start`/`current_end`? Does the billing anchor reset? | Period dates drive `read_only` and reminders | Period mapping in `billing.Apply` |
| R3 | How many retries happen, at what interval, before `pending` → `halted`? Can test mode trigger it (failure test cards, UPI failure VPA)? | Grace timing vs Razorpay's own retries | `GRACE_DAYS` default and the `halted` rule |
| R4 | Does a trial created with a future `start_at` fire `subscription.authenticated` at mandate setup, and is there an authorisation charge or refund for cards, UPI Autopay and eMandate? | Trial → active transition | `authenticated` handling |
| R5 | Is `x-razorpay-event-id` present on every webhook, and `created_at` in every payload, in test mode? | Dedupe and ordering guard | `billing_events` uniqueness, `last_event_at` |
| R6 | Webhook retry behaviour after a `500` or timeout: how often, for how long, and is the webhook auto-disabled after repeated failures? | Our "return 500 to get a retry" rule | Alerting and reconcile frequency |
| R7 | Are plan changes (`PATCH /subscriptions/:id`) allowed for UPI Autopay and eMandate, or only for cards? | Upgrade/downgrade path | `ChangePlan` vs cancel + new subscription |
| R7a | (S10 item 2, built against the fake provider) For `PATCH /subscriptions/:id` with `schedule_change_at=now`: the pro-rated amount charged on an upgrade, and which events fire (`subscription.updated`? `subscription.charged`?). With `schedule_change_at=cycle_end`: is the change applied at the cycle end, which event carries the new `plan_id`, and does `POST /subscriptions/:id/cancel_scheduled_changes` really keep the old plan? Is a plan with another `period` accepted (we refuse monthly↔yearly)? Plan IDs must match `plans.razorpay_plan_id` | Upgrade now / downgrade at period end / cancel a scheduled change | `billing.ChangePlanTx`, `saveSub` clearing `pending_plan_id`, the reconcile job (S10 item 3) |
| R8 | `cancel_at_cycle_end=1`: which event fires and when; does the subscription stay `active` until the end? | `cancelled` state handling | Lifecycle job |
| R9 | Does Razorpay send its own customer emails for the subscription (`notify_info`), and can they be turned off? | Avoid double emails next to ours | Notification set |
| R10 | Shortest plan period usable in test mode (daily needs an interval of at least 7?) to watch real renewals | Practical renewal testing | Test plan |
| R11 | Are `subscription.paused`/`resumed` available on our account? | Mapping to `read_only`/`active` | Transition matrix |

R1 is the important one. Both branches are designed above; the test result picks one, and I will report it before building step 16.
