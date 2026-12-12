# Customer email campaigns

A shop emails offers, festival greetings and news to its own customers,
from its own email account. Built 2026-12-12.

## Decisions (owner, 2026-12-12)

- **Only customers who agreed.** The customer form has "Agrees to receive
  offers by email" (`customers.marketing_consent`, which existed unused).
  Existing customers start unticked. The walk-in customer can never agree.
  This follows India's DPDP Act 2023 and the Gmail/Yahoo bulk-sender rules.
- **Honest statuses.** A shop's mail server (Gmail, Zoho, …) only says
  whether it *accepted* an email. So there is no "Delivered":
  - **Sent**: the mail server accepted it. It can still land in spam, or
    bounce later as a reply in the shop's mailbox.
  - **Failed**: not sent after the retries (server down, login failing).
  - **Bounced**: the server refused the address or the message (a 5xx
    reply while sending).
  - **Skipped**: not sent (unsubscribed or no longer agreeing by the time it
    was due, or the campaign was stopped).
  - **Waiting**: not sent yet.

## Defaults chosen

- **The shop's own email only.** Campaign mail uses the new sender policy
  `tenant_only`: never the platform's server, whatever the shop's
  "fall back to platform" setting, so one shop's marketing cannot hurt the
  platform's sending reputation. A shop must set up and pass a test send in
  Settings → Email before it can send a campaign. The existing SMTP code is
  unchanged; the worker only gained the `tenant_only` branch.
- **Limits.** At most 5,000 customers per campaign, 10 campaigns started per
  24 hours, 10 test emails an hour, 100 saved templates, 200 KB of HTML.
  Campaign emails count against the shop's own SMTP daily cap (default
  300); when it is used up they wait (no retry used) and go on the next day.
- **Receipts first.** At most 25 campaign emails of a shop wait in the
  outbox at once (a tick every minute queues the next ones), so receipts and
  other mail are never stuck behind a big campaign.
- **Custom HTML is cleaned** on save (allow-list of layout tags and
  attributes; no scripts, event handlers, forms, frames, `javascript:` links
  or CSS tricks; pictures only over http(s) or the shop's own uploads). The
  preview runs in a sandboxed frame.
- **Unsubscribe.** Every email has a footer the shop cannot remove (why the
  customer gets it, the shop's address and phone, an Unsubscribe link) and
  the RFC 8058 one-click headers (`List-Unsubscribe`,
  `List-Unsubscribe-Post`). The link opens `/unsubscribe?t=…` on the shop's
  address; opening it changes nothing, the button does (mail scanners open
  links). Unsubscribing turns consent off, records `unsubscribed_at`, skips
  the customer's waiting campaign emails and writes an audit entry. Ticking
  consent again (the customer agreed again) clears it.

## How it works

- Tables (tenant migration 00047): `email_campaigns`,
  `email_campaign_recipients`, `email_templates`; `customers.unsubscribed_at`;
  file purpose `campaign_image` (public, for pictures in emails).
- A campaign is `draft` → `scheduled` (send now = scheduled for now) →
  `sending` → `sent`. Unschedule turns a scheduled one back into a draft.
  Stopping a sending one marks it `cancelled` (shown as "Stopped") and skips
  the customers not yet emailed.
- The customers are chosen when the campaign **starts**, not when it is
  saved: everyone who agrees ("All who agreed") or the chosen ones who still
  agree.
- Job `campaign_tick` (River, per shop): records what the mailer did,
  starts due campaigns, queues the next emails, closes finished campaigns,
  and asks for the next tick (every minute while sending, or at the next
  scheduled time). The hourly `campaign_sweep` ticks every shop, so a lost
  job only delays a campaign.
- Each email goes through the existing outbox (`kind = campaign`, key
  `campaign:<campaign>:<customer>`), so retries, the daily cap, the lease
  and the dispatch trigger are the same as for receipts. The worker builds
  the message from the campaign at send time (`template = campaign`) and
  cancels it if the campaign was stopped or the customer unsubscribed.
- Merge fields: `{{name}}` (customer) and `{{shop}}` (shop name), in the
  subject and the body.
- Tenant isolation: everything is in the shop's own schema and read through
  its own session; a campaign can only reach that shop's customers, and the
  unsubscribe token is looked up in the shop of the host it was opened on.

## Permissions

New: `campaigns:view`, `campaigns:manage` (drafts, templates, pictures),
`campaigns:send` (send, schedule, stop, test). Owner and admin have them;
billers do not (a role can be given them). Editing the consent tick needs
`customers:edit`.

## API (tenant host)

| Route | Permission |
|---|---|
| `GET /api/campaigns` (`?status&page&limit`) | view |
| `GET /api/campaigns/overview` | view |
| `GET /api/campaigns/audience` (`?search&page&limit`) | view |
| `POST /api/campaigns/preview` | view |
| `GET /api/campaigns/{id}`, `GET /api/campaigns/{id}/recipients` | view |
| `POST /api/campaigns`, `PUT/DELETE /api/campaigns/{id}` | manage |
| `GET/POST /api/campaign-templates`, `PUT/DELETE /api/campaign-templates/{id}` | view / manage |
| `POST /api/campaigns/{id}/send` (`{sendAt?}`), `/cancel`, `/test` | send |
| `GET/POST /api/public/unsubscribe?t=` | public (30/min per IP; POST allowed for read-only shops) |

## Not done

- Opens and clicks are not tracked (no tracking pixels or link rewriting).
- Late bounces (reply emails) are not read; that needs access to the
  shop's mailbox (IMAP).
- The plan feature `tenant_smtp` is still not enforced anywhere; campaigns
  only need a working shop SMTP.
