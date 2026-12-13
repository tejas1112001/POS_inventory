-- Partner applications prove their email address (docs/PARTNER_PROGRAM.md):
-- the website emails a 6-digit code, and the application is stored only
-- with the right code.

-- +goose Up

-- When the applicant entered the code. NULL: applied before codes existed.
ALTER TABLE platform.partners ADD COLUMN email_verified_at timestamptz;

-- One row per code asked for. request_hash is the SHA-256 of a random ID
-- only the asking browser has, so nobody else can use up its tries.
-- code_hash is set when the mail worker sends the code: the clear code is
-- never stored. The hourly partner job deletes rows after a day.
CREATE TABLE platform.partner_email_codes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  email extensions.citext NOT NULL CHECK (length(email) BETWEEN 3 AND 254),
  request_hash bytea NOT NULL UNIQUE,
  code_hash bytea,
  attempts int NOT NULL DEFAULT 0,      -- wrong codes entered
  expires_at timestamptz NOT NULL,
  used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX partner_email_codes_email_idx ON platform.partner_email_codes (email, created_at DESC);

-- New tables get pos_platform DML through the default privileges from 00001.

-- +goose Down
DROP TABLE platform.partner_email_codes;
ALTER TABLE platform.partners DROP COLUMN email_verified_at;
