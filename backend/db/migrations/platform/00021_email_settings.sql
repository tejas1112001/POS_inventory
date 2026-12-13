-- MintoBill's own email login, set on the console's Email settings page
-- (internal/platformmail). No row: the server's environment (SMTP_*) is used.

-- +goose Up
CREATE TABLE platform.email_settings (
  id int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  host text NOT NULL CHECK (length(host) BETWEEN 1 AND 253),
  port int NOT NULL CHECK (port IN (465, 587)),
  username text NOT NULL CHECK (length(username) BETWEEN 1 AND 254),
  password_ciphertext bytea NOT NULL,   -- envelope-encrypted; never returned
  password_dek_wrapped bytea NOT NULL,
  key_id text NOT NULL,
  from_email extensions.citext NOT NULL CHECK (length(from_email) BETWEEN 3 AND 254),
  last_success_at timestamptz,          -- last test email that went out
  updated_by text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- New tables get pos_platform DML through the default privileges from 00001.

-- +goose Down
DROP TABLE platform.email_settings;
