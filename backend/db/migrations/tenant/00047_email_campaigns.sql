-- Customer email campaigns (docs/EMAIL_CAMPAIGNS.md). A shop emails offers
-- and greetings to its own customers who agreed to them
-- (customers.marketing_consent), through its own SMTP only.
--
-- customers.unsubscribed_at: the customer used an email's unsubscribe
-- link (consent is turned off at the same time; giving it again clears it).
--
-- email_templates: the shop's own saved designs (the ready-made ones live
-- in the code).
--
-- email_campaigns: one email to a list of customers. Its subject and HTML
-- are kept as sent (the HTML is cleaned by the app before it is saved).
-- draft -> scheduled -> sending -> sent; draft or scheduled -> cancelled;
-- sending -> cancelled stops the customers not yet queued.
--
-- email_campaign_recipients: one row per customer, with the address and
-- name copied when the campaign is sent. pending: not yet queued; queued:
-- in email_outbox (key "campaign:<campaign>:<customer>"); sent: accepted
-- by the shop's mail server; failed: not sent after the retries; bounced:
-- the server refused the address or the message; skipped: not sent
-- (unsubscribed or no longer agreeing, or the campaign was stopped).
-- token_hash: SHA-256 of the unsubscribe link's token (set when queued).

-- files.purpose campaign_image: a picture uploaded for campaign emails,
-- served publicly (emails are read outside the app).

-- +goose Up
ALTER TABLE files DROP CONSTRAINT files_purpose_check,
  ADD CONSTRAINT files_purpose_check CHECK (purpose IN ('tenant_logo','store_logo','store_banner','product_image',
    'customer_image','user_image','category_image','brand_image','supplier_image','receipt','export','campaign_image'));
ALTER TABLE customers ADD COLUMN unsubscribed_at timestamptz;
CREATE INDEX customers_marketing_idx ON customers (id) WHERE marketing_consent AND email IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE email_templates (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
  subject text NOT NULL CHECK (length(subject) BETWEEN 1 AND 200),
  html text NOT NULL CHECK (length(html) BETWEEN 1 AND 200000),
  created_by bigint REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);

CREATE TABLE email_campaigns (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
  subject text NOT NULL CHECK (length(subject) BETWEEN 1 AND 200),
  html text NOT NULL CHECK (length(html) BETWEEN 1 AND 200000),
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','scheduled','sending','sent','cancelled')),
  audience text NOT NULL DEFAULT 'selected' CHECK (audience IN ('all','selected')),
  selected bigint[] NOT NULL DEFAULT '{}' CHECK (cardinality(selected) <= 5000),
  scheduled_at timestamptz,
  started_at timestamptz,
  finished_at timestamptz,
  created_by bigint REFERENCES users(id),
  sent_by bigint REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (status <> 'scheduled' OR scheduled_at IS NOT NULL)
);
CREATE INDEX email_campaigns_active_idx ON email_campaigns (scheduled_at) WHERE status IN ('scheduled','sending');
CREATE INDEX email_campaigns_created_idx ON email_campaigns (created_at DESC, id DESC);

CREATE TABLE email_campaign_recipients (
  campaign_id bigint NOT NULL REFERENCES email_campaigns(id) ON DELETE CASCADE,
  customer_id bigint NOT NULL REFERENCES customers(id),
  email citext NOT NULL,
  name text NOT NULL,
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','queued','sent','failed','bounced','skipped')),
  token_hash bytea UNIQUE CHECK (length(token_hash) = 32),
  error text CHECK (length(error) <= 500),
  queued_at timestamptz,
  done_at timestamptz,
  PRIMARY KEY (campaign_id, customer_id)
);
CREATE INDEX email_campaign_recipients_open_idx ON email_campaign_recipients (campaign_id) WHERE status IN ('pending','queued');
CREATE INDEX email_campaign_recipients_customer_idx ON email_campaign_recipients (customer_id);

-- +goose Down
DROP TABLE email_campaign_recipients;
DROP TABLE email_campaigns;
DROP TABLE email_templates;
DROP INDEX customers_marketing_idx;
ALTER TABLE customers DROP COLUMN unsubscribed_at;
UPDATE files SET deleted_at = now() WHERE purpose = 'campaign_image' AND deleted_at IS NULL;
ALTER TABLE files DROP CONSTRAINT files_purpose_check,
  ADD CONSTRAINT files_purpose_check CHECK (purpose IN ('tenant_logo','store_logo','store_banner','product_image',
    'customer_image','user_image','category_image','brand_image','supplier_image','receipt','export')) NOT VALID;
