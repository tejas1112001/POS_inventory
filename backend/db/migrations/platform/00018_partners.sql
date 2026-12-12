-- Marketing partner program (docs/PARTNER_PROGRAM.md): partner
-- applications and accounts, their sign-in, the businesses they refer,
-- commission rules, commissions on verified subscription payments, and
-- payouts. Everything lives in the platform schema; the Super Admin console
-- manages it and partners see only their own rows (internal/partners).

-- +goose Up

-- Commission rules. A rule's terms never change once created (make a new
-- rule instead), and every commission keeps a copy of what it used.
-- A percentage rule can have tiers: the rate rises with the partner's
-- number of successful customers (internal/partners, Rule.TierFor).
-- gst_bp: subscription payments include GST at this rate, and the
-- commission is worked out on the amount without it. hold_days: a
-- commission can be approved only this long after the payment, so refunds
-- are known first.
CREATE TABLE platform.partner_commission_rules (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
  kind text NOT NULL CHECK (kind IN ('fixed','percent')),
  fixed_minor bigint CHECK (fixed_minor BETWEEN 1 AND 100000000),   -- paise, up to ₹10 lakh
  percent_bp int CHECK (percent_bp BETWEEN 1 AND 10000),             -- basis points: 1000 = 10%
  tiers jsonb CHECK (jsonb_typeof(tiers) = 'array'),                 -- [{name, minCustomers, percentBp}], first at 0
  payments text NOT NULL CHECK (payments IN ('first','first_n','every','months')),
  max_payments int CHECK (max_payments BETWEEN 2 AND 120),
  months int CHECK (months BETWEEN 1 AND 60),                        -- from the shop's first paid invoice
  hold_days int NOT NULL DEFAULT 30 CHECK (hold_days BETWEEN 0 AND 180),
  gst_bp int NOT NULL DEFAULT 1800 CHECK (gst_bp BETWEEN 0 AND 2800),
  active boolean NOT NULL DEFAULT true,
  is_default boolean NOT NULL DEFAULT false,
  note text CHECK (length(note) <= 500),
  created_by bigint REFERENCES platform.platform_users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((kind = 'fixed') = (fixed_minor IS NOT NULL)),
  CHECK ((kind = 'percent') = (percent_bp IS NOT NULL)),
  CHECK (tiers IS NULL OR kind = 'percent'),
  CHECK ((payments = 'first_n') = (max_payments IS NOT NULL)),
  CHECK ((payments = 'months') = (months IS NOT NULL)),
  CHECK (active OR NOT is_default)
);
CREATE UNIQUE INDEX partner_commission_rules_default_uq ON platform.partner_commission_rules ((true)) WHERE is_default;

-- The launch terms (owner, 2026-12-12): Bronze 20%, Silver 25% from 10
-- successful customers, Gold 30% from 25, for 12 months of each referred
-- shop, on the payment without 18% GST, approvable after 30 days.
INSERT INTO platform.partner_commission_rules (name, kind, percent_bp, tiers, payments, months, hold_days, gst_bp, is_default, note)
VALUES ('Bronze, Silver, Gold', 'percent', 2000,
  '[{"name":"Bronze","minCustomers":0,"percentBp":2000},{"name":"Silver","minCustomers":10,"percentBp":2500},{"name":"Gold","minCustomers":25,"percentBp":3000}]',
  'months', 12, 30, 1800, true, 'Launch terms.');

-- One row per application. A pending or rejected application has no
-- partner code; approval assigns one and lets the partner set a password.
CREATE TABLE platform.partners (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code text UNIQUE CHECK (code ~ '^MBP[0-9A-Z]{6}$'),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','suspended')),
  name text NOT NULL CHECK (length(name) BETWEEN 2 AND 120),
  phone text NOT NULL CHECK (phone ~ '^[6-9][0-9]{9}$'),
  email extensions.citext NOT NULL CHECK (length(email) BETWEEN 3 AND 254),
  city text NOT NULL CHECK (length(city) BETWEEN 2 AND 80),
  state text NOT NULL CHECK (length(state) BETWEEN 2 AND 60),
  partner_type text NOT NULL CHECK (partner_type IN ('individual','agency','consultant','accountant','it_reseller','distributor','other')),
  experience text NOT NULL CHECK (experience IN ('none','lt1','1to3','3to5','gt5')),
  company text CHECK (length(company) <= 120),
  categories text[] NOT NULL CHECK (cardinality(categories) BETWEEN 1 AND 20),
  social_url text CHECK (length(social_url) <= 300),
  approach text NOT NULL CHECK (length(approach) BETWEEN 10 AND 2000),
  review_note text CHECK (length(review_note) <= 500),
  reviewed_by bigint REFERENCES platform.platform_users(id),
  reviewed_at timestamptz,
  rule_id bigint REFERENCES platform.partner_commission_rules(id),   -- NULL: the default rule
  password_hash text,
  failed_logins int NOT NULL DEFAULT 0,
  locked_until timestamptz,
  password_changed_at timestamptz,
  last_login_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (status IN ('pending','rejected') OR code IS NOT NULL)
);
-- One live application or account per email and per mobile number.
CREATE UNIQUE INDEX partners_email_uq ON platform.partners (email) WHERE status <> 'rejected';
CREATE UNIQUE INDEX partners_phone_uq ON platform.partners (phone) WHERE status <> 'rejected';
CREATE INDEX partners_status_idx ON platform.partners (status, created_at DESC);

-- One-time links to set a password (after approval) or reset it. Only the
-- SHA-256 of a token is stored.
CREATE TABLE platform.partner_tokens (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  partner_id bigint NOT NULL REFERENCES platform.partners(id),
  purpose text NOT NULL CHECK (purpose IN ('setup','reset')),
  via text NOT NULL CHECK (via IN ('copy','email')),
  token_hash bytea NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  used_at timestamptz,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX partner_tokens_partner_idx ON platform.partner_tokens (partner_id);

-- Partner portal sessions (opaque cookie; only the hash is stored).
CREATE TABLE platform.partner_sessions (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  partner_id bigint NOT NULL REFERENCES platform.partners(id),
  token_hash bytea NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  ip inet,
  user_agent text CHECK (length(user_agent) <= 400)
);
CREATE INDEX partner_sessions_partner_idx ON platform.partner_sessions (partner_id) WHERE revoked_at IS NULL;

-- Businesses a partner referred: from the partner's form or from a demo
-- request sent through the partner's referral link. A mobile number (and
-- an email, when given) can be an open lead of one partner only. A lead
-- that has no shop 30 days after it was added becomes expired (the
-- referral tracking period), which frees the number again.
CREATE TABLE platform.partner_leads (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  partner_id bigint NOT NULL REFERENCES platform.partners(id),
  source text NOT NULL CHECK (source IN ('form','link')),
  business_name text NOT NULL CHECK (length(business_name) BETWEEN 1 AND 120),
  owner_name text NOT NULL CHECK (length(owner_name) BETWEEN 1 AND 120),
  phone text NOT NULL CHECK (phone ~ '^[6-9][0-9]{9}$'),
  email extensions.citext CHECK (length(email) <= 254),
  city text CHECK (length(city) <= 80),
  category text CHECK (category ~ '^[a-z_]{2,30}$'),
  outlets int CHECK (outlets BETWEEN 1 AND 500),
  demo text NOT NULL CHECK (demo IN ('yes','later','no')),
  notes text CHECK (length(notes) <= 1000),
  status text NOT NULL DEFAULT 'new' CHECK (status IN
    ('new','contacted','demo_scheduled','demo_done','trial','subscribed','lost','rejected','expired')),
  status_note text CHECK (length(status_note) <= 500),   -- shown to the partner
  demo_at timestamptz,
  tenant_id text UNIQUE REFERENCES platform.tenants(id),  -- the shop this lead became
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (source = 'link' OR (city IS NOT NULL AND category IS NOT NULL AND outlets IS NOT NULL))
);
CREATE UNIQUE INDEX partner_leads_phone_uq ON platform.partner_leads (phone) WHERE status NOT IN ('lost','rejected','expired');
CREATE UNIQUE INDEX partner_leads_email_uq ON platform.partner_leads (email) WHERE email IS NOT NULL AND status NOT IN ('lost','rejected','expired');
CREATE INDEX partner_leads_partner_idx ON platform.partner_leads (partner_id, created_at DESC);
CREATE INDEX partner_leads_status_idx ON platform.partner_leads (status, created_at DESC);

-- Money paid out to a partner (recorded by an admin after paying).
-- amount_minor is what was paid: the commissions it covers less
-- deducted_minor, the refund recoveries taken from it.
CREATE TABLE platform.partner_payouts (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  partner_id bigint NOT NULL REFERENCES platform.partners(id),
  amount_minor bigint NOT NULL CHECK (amount_minor > 0),
  deducted_minor bigint NOT NULL DEFAULT 0 CHECK (deducted_minor >= 0),
  currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  method text NOT NULL CHECK (method IN ('upi','bank_transfer','cheque','cash','other')),
  reference text NOT NULL CHECK (length(reference) BETWEEN 1 AND 100),
  note text CHECK (length(note) <= 500),
  paid_on date NOT NULL,
  created_by bigint NOT NULL REFERENCES platform.platform_users(id),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX partner_payouts_partner_idx ON platform.partner_payouts (partner_id, paid_on DESC);

-- One commission per paid subscription invoice of a referred shop. It
-- starts pending (earned, waiting for a check), can be approved from
-- hold_until, then is paid in a payout; an admin can cancel it with a
-- reason. gross_minor is the amount paid (GST included), base_minor that
-- amount without GST; refunded_minor is the part of gross_minor refunded
-- to the shop, recorded by an admin. tier and customers: the partner's tier
-- and successful customers when the payment was made.
CREATE TABLE platform.partner_commissions (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  partner_id bigint NOT NULL REFERENCES platform.partners(id),
  lead_id bigint NOT NULL REFERENCES platform.partner_leads(id),
  tenant_id text NOT NULL REFERENCES platform.tenants(id),
  invoice_id bigint NOT NULL UNIQUE REFERENCES platform.invoices(id),
  rule_id bigint NOT NULL REFERENCES platform.partner_commission_rules(id),
  kind text NOT NULL CHECK (kind IN ('fixed','percent')),
  fixed_minor bigint,
  percent_bp int,
  gst_bp int NOT NULL CHECK (gst_bp BETWEEN 0 AND 2800),
  tier text CHECK (length(tier) BETWEEN 1 AND 20),
  customers int CHECK (customers >= 0),
  payment_no int NOT NULL CHECK (payment_no >= 1),
  gross_minor bigint NOT NULL CHECK (gross_minor > 0),
  base_minor bigint NOT NULL CHECK (base_minor BETWEEN 0 AND gross_minor),
  refunded_minor bigint NOT NULL DEFAULT 0 CHECK (refunded_minor BETWEEN 0 AND gross_minor),
  amount_minor bigint NOT NULL CHECK (amount_minor > 0),
  hold_until timestamptz NOT NULL,
  currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','paid','cancelled')),
  payout_id bigint REFERENCES platform.partner_payouts(id),
  approved_by bigint REFERENCES platform.platform_users(id),
  approved_at timestamptz,
  cancel_reason text CHECK (length(cancel_reason) <= 300),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK ((status = 'paid') = (payout_id IS NOT NULL)),
  CHECK (status <> 'cancelled' OR cancel_reason IS NOT NULL)
);
CREATE INDEX partner_commissions_partner_idx ON platform.partner_commissions (partner_id, created_at DESC);
CREATE INDEX partner_commissions_status_idx ON platform.partner_commissions (status, created_at DESC);

-- Money to take back from a partner: a refund on a commission that was
-- already paid. The next payout deducts it (payout_id is then set).
CREATE TABLE platform.partner_adjustments (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  partner_id bigint NOT NULL REFERENCES platform.partners(id),
  commission_id bigint NOT NULL REFERENCES platform.partner_commissions(id),
  amount_minor bigint NOT NULL CHECK (amount_minor > 0),            -- to recover
  currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 300),
  payout_id bigint REFERENCES platform.partner_payouts(id),
  created_by bigint NOT NULL REFERENCES platform.platform_users(id),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX partner_adjustments_open_idx ON platform.partner_adjustments (partner_id) WHERE payout_id IS NULL;

-- New tables get pos_platform DML through the default privileges from 00001.

-- +goose Down
DROP TABLE platform.partner_adjustments;
DROP TABLE platform.partner_commissions;
DROP TABLE platform.partner_payouts;
DROP TABLE platform.partner_leads;
DROP TABLE platform.partner_sessions;
DROP TABLE platform.partner_tokens;
DROP TABLE platform.partners;
DROP TABLE platform.partner_commission_rules;
