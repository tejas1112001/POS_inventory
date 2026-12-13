# Marketing partner program

Status 2026-12-12: live on mintobill.com (commit c67681e, release 20261212204941-c67681e; Go 1.27.5 follow-up 8742a8e is the current release). The launch commission terms (section 2) were added on 2026-12-12.

People outside the company (agents, accountants, IT dealers, distributors) refer shops to MintoBill. They earn a commission once a shop they referred pays for its subscription.

## 1. Flow

1. **Apply.** A visitor reads `/partners` and applies at `/partners/apply`. After the form they get a 6-digit code by email and enter it to prove the address is theirs. Only then is the application stored with status `pending`. The applicant gets an acknowledgement email, and the inbox at `CONTACT_EMAIL` gets an alert.
2. **Review.** In the console (Partners › Applications), staff approve or reject the application.
   - Approval gives the partner an ID (`MBP` + 6 characters) and emails a one-time link to set a password, valid 7 days. The console also shows the link once, so staff can send it on WhatsApp.
   - Rejection sends a polite email. The reason stays internal.
3. **Sign in.** The partner sets a password (`/partners/set-password#token=…`). They then use `/partners/login` and `/partners/dashboard`.
4. **Refer.** A partner refers shops in two ways:
   - **The form in the dashboard:** business name, owner, mobile, optional email, city, category, outlets, demo interest and notes.
   - **The referral link `https://<domain>/?ref=MBP…`:** the site remembers the code for 30 days, and a demo request sent from the contact page becomes a lead with source `link`. The ntfy alert shows the partner code.
5. **Duplicates.** A mobile number or email that is already an open lead, of any partner, is refused. The partner sees "already referred" but never whose lead it is. Lost, rejected and expired leads free the number again.
   - **Self-referrals.** A partner cannot add their own mobile number or email; the answer is "you cannot refer your own business". Another partner's own number gets the ordinary "already referred" answer, so it does not reveal who is a partner. A demo request through a referral link with any partner's number or email adds no lead.
6. **Follow up.** In Partners › Leads, staff move a lead through new → contacted → demo scheduled → demo done → trial, or mark it lost or rejected. They can set a demo date and a note the partner sees.
7. **Link the shop.** When the lead becomes a shop, staff link it by slug in the lead dialog. Each shop links to at most one lead.
   - **Referral tracking period, 30 days.** The shop must have been created after the lead was added and at most 30 days after it. A shop that existed before the referral cannot be linked. An open lead with no linked shop 30 days after it was added becomes `expired` (hourly job), which frees its number. Staff cannot reopen an expired lead by hand, but they can still link a shop that was created within the 30 days; that brings the lead back to `trial`.
   - **Self-referrals.** A shop whose owner email, or a contact saved in the console, has the partner's mobile number or email cannot be linked.
   - Lost and rejected leads cannot be linked. Rejected leads never earn, even if a shop was linked before.
8. **Commissions.** Every hour the worker (`partner_commissions` job) reads `platform.invoices` of linked shops that are `paid`, have `amount_paid_minor > 0` and were paid after the lead was created. Invoices become paid only through the payment provider's signed webhook or the reconcile job.
   - The lead is marked `subscribed`; staff cannot set this status by hand.
   - One commission is created per invoice, at most, with the rule used saved on it (rate, tier, GST rate, the partner's successful customers then). Staff can also run the job with "Run now".
   - A payment with no commission yet is judged by the rule in force when the job runs. So a new partner rule, or a new default, also applies to payments the old rule did not pay for.
   - A cancelled subscription stops its invoices, so its commissions stop too.
9. **Hold.** Each commission has `hold_until` = the payment time + the rule's hold days (30). It cannot be approved before then, so refunds are known first.
10. **Refunds.** Billing does not record refunds yet. After refunding a shop with the payment provider, staff record the refund on the commission (Partners › Commissions › Refund, with step-up), as the amount the shop got back with GST and a reason the partner sees.
    - A pending or approved commission is lowered to the rule's share of what is left, or cancelled ("Refunded: …") when nothing is left.
    - A paid commission keeps its amount. The difference goes into `partner_adjustments` and is taken from the partner's next payout.
11. **Pay.** Staff approve commissions past their hold, then record a payout (UPI, bank transfer, cheque, cash, or other; a reference is required) that covers approved commissions of one partner. Those commissions become `paid`, and the partner's open refund recoveries are deducted (`deducted_minor`). **The amount paid must be at least ₹500**; smaller balances wait. A pending or approved commission can be cancelled with a reason, and the partner sees the reason.

## 2. Commission rules

The migration seeds one default rule with the **launch terms** (owner, 2026-12-12):

| Tier | Rate | From |
| --- | --- | --- |
| Bronze | 20% | the first customer |
| Silver | 25% | 10 successful customers |
| Gold | 30% | 25 successful customers |

- Paid on every subscription payment of a referred shop for **12 months** from its first payment after the referral. A yearly plan's one payment earns once.
- Worked out on the payment **without 18% GST**: plan prices include GST, so the base is the amount paid ÷ 1.18, rounded down to the paisa. For example, ₹499 → ₹422.88 → Bronze ₹84.57.
- **Successful customer:** a referred shop with a commission that is not cancelled, is past its hold and was not refunded in full. The tier is set by the count **when each payment is made**. A higher tier applies to the next payments of all the partner's shops; refunds can bring the count down again.
- **30-day hold** before approval; **₹500 minimum payout**; **30-day referral tracking period** (section 1).
- The public page (`landing/src/content/partners.js`) states these terms. Keep it in step if the default rule changes.

Rule options:

- A rule is a **fixed amount** or a **percentage** of the payment without GST (the rule's GST rate, 0 to 28%; 0 when prices exclude GST). A percentage rule can have **2 to 5 tiers**: names, the successful customers each needs (the first at 0), and rates. It pays on the **first payment**, the **first N payments** (2 to 120), **every payment**, or **payments in the first N months** (1 to 60) of a referred shop, after a **hold** of 0 to 180 days.
- One rule can be the **default**. A partner can be given their own rule, which then applies instead of the default.
- A rule's terms never change after it is created. To change rates, make a new rule and make it the default. Existing commissions keep the rule they were made with.
- Suspended partners earn nothing while suspended. Payments made in that time are picked up if they are reactivated.

## 3. Security

- **Partner sign-in** is separate from shop and console sign-in.
  - Passwords are argon2id with at least 10 characters.
  - Sessions use an opaque cookie `__Host-mbp` (HttpOnly, Secure, SameSite Strict) that lasts 7 days, or 24 hours idle.
  - After 10 failed logins an account locks for 15 minutes.
- **Writes** need `X-Requested-With: fetch` and a same-origin `Origin`. Every endpoint is rate-limited.
- **Email codes** for applications work for 10 minutes and once.
  - After 5 wrong codes, the applicant must ask for a new one. An address gets at most one code a minute and 5 an hour.
  - A code works only with the request ID held by the browser that asked for it, so nobody else can use up its tries.
  - The mail worker makes the code when it sends the email. The database holds only its hash, and the hourly partner job deletes the rows after a day.
  - The code email carries no applicant text, since the address may belong to someone else.
  - The console shows **Email verified** on each application. Applications from before 00019 show "No".
  - The mobile number is not verified; staff call it before approving.
- **Set-password (7 days) and reset (1 hour) tokens** are one-time, hashed in the database, and sent in the URL fragment so they never reach server logs. Setting a password ends the partner's other sessions.
- **Console permissions** (`platform/perms.go`):

  | Permission | Allows | Roles |
  | --- | --- | --- |
  | `partners:view` | See the module | super admin, billing admin, support |
  | `partners:manage` | Applications, partners, leads | super admin, billing admin |
  | `partners:payouts` | Rules, commissions, payouts | super admin, billing admin |

  Money actions also need a fresh authenticator code (step-up): rules, approving, cancelling or refunding commissions, payouts, and a partner's rule. Every console action is written to the platform audit log.
- **Search engines:** portal pages (`/partners/login`, `/forgot`, `/set-password`, `/dashboard`) are `noindex` and left out of the sitemap. `/partners` and `/partners/apply` are indexed.

## 4. Where it lives

| Part | Files |
| --- | --- |
| Database | `backend/db/migrations/platform/00018_partners.sql`: partners, partner tokens and sessions, leads, commission rules (with the seeded launch rule), commissions, payouts, refund adjustments. `00019_partner_email_codes.sql`: email codes, `partners.email_verified_at`. `00020_partner_types.sql`: the partner type list is checked in the code (`PartnerTypes`), not in the database |
| Backend | `backend/internal/partners/` (service, admin, commissions, HTTP), `worker/partners.go`, `mailtmpl/partners.go` |
| Wiring | `app/app.go`; `httpx/router.go` (`ApexAPI`); `platform/http.go` (`ConsoleModule`); `landing/forms.go` (`ref` on the demo form) |
| Website | `landing/src/pages/Partners*.jsx`, `content/partners.js`, `lib/partnerApi.js`, `lib/referral.js`, `components/partners/FormKit.jsx` |
| Console | `frontend/admin-console/src/pages/Partners.jsx`, `PartnerDetail.jsx`, `lib/partners.js` |

### Partner API (main domain, `/api/partners`)

| Method | Path | Notes |
| --- | --- | --- |
| POST | `/apply/code` | Public, 10 per hour per IP. Checks the form and emails the code; returns `requestId` |
| POST | `/apply` | Public, 30 per hour per IP. The form with `requestId` and `code` |
| POST | `/auth/login`, `/auth/logout` | |
| POST | `/auth/password/setup`, `/auth/password/forgot` | |
| GET | `/me`, `/dashboard`, `/leads`, `/commissions`, `/payouts` | Partner cookie |
| POST | `/leads` | Partner cookie, 50 per day |

### Console API (`admin.` host, `/api/platform`)

| Method | Path |
| --- | --- |
| GET | `/partners`, `/partners/{id}` |
| POST | `/partners/{id}/approve`, `/reject`, `/suspend`, `/reactivate`, `/setup-link` |
| PUT | `/partners/{id}/rule` |
| GET, PATCH | `/partner-leads`, `/partner-leads/{id}` |
| POST | `/partner-leads/{id}/link` |
| GET, POST, PATCH | `/partner-rules`, `/partner-rules/{id}` |
| GET | `/partner-commissions` |
| POST | `/partner-commissions/sync`, `/approve`, `/{id}/cancel`, `/{id}/refund` |
| GET, POST | `/partner-payouts` |
| GET | `/partner-report` |

## 5. Before going live

- The launch rule is seeded as the default. Local databases that ran the earlier 00018 need it re-applied (`goose down` then `up` for 00018, which drops partner data).
- Refunds: whoever refunds a shop in the payment provider must also record it in Partners › Commissions.
- Tax: check with the CA about TDS on commission payments and GST invoices from GST-registered partners.
- Check the program text on `/partners` (benefits, FAQs) with the owner.
- Make sure `CONTACT_EMAIL` and outgoing email work on the server, since applicants need the emailed code to apply and partners get their set-password link by email. The console also shows the link.
