-- Payment methods managed by each shop (Settings, Payments). The fixed
-- lists in the CHECKs become a format check, as 00034 did for modules and
-- reasons: the list now lives in payment_methods and the code checks it.
--
-- payment_methods.code is what sale_payments.method and
-- customer_payments.method store. It never changes and a method is never
-- deleted, only turned off, so old sales always resolve. The methods the
-- till offers by itself (exchange, store_credit) are not in the table.
--
-- method_name is a copy of the method's name when the payment was made, so
-- renaming a method does not rewrite old receipts. NULL on rows from before
-- this migration: they keep the built-in label of their code.

-- +goose Up
CREATE TABLE payment_methods (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]{0,19}$' AND code NOT IN ('exchange', 'store_credit')),
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 40),
  icon text NOT NULL DEFAULT 'wallet' CHECK (icon ~ '^[a-z][a-z0-9_]{0,39}$'),
  active boolean NOT NULL DEFAULT true,
  ask_reference boolean NOT NULL DEFAULT false,
  sort_order integer NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT payment_methods_cash_on CHECK (code <> 'cash' OR active)
);
CREATE UNIQUE INDEX payment_methods_name_idx ON payment_methods (lower(name));

INSERT INTO payment_methods (code, name, icon, active, ask_reference, sort_order) VALUES
  ('cash', 'Cash', 'cash', true, false, 1),
  ('upi', 'UPI', 'upi', true, false, 2),
  ('card', 'Card', 'card', true, false, 3),
  ('credit', 'Credit', 'credit', true, false, 4),
  ('cheque', 'Cheque', 'cheque', false, true, 5),
  ('deposit', 'Deposit', 'bank', false, true, 6),
  ('points', 'Points', 'points', false, false, 7);

ALTER TABLE sale_payments
  DROP CONSTRAINT sale_payments_method_check,
  ADD CONSTRAINT sale_payments_method_check CHECK (method ~ '^[a-z][a-z0-9_]{0,19}$'),
  ADD COLUMN method_name text CHECK (length(method_name) BETWEEN 1 AND 40);
ALTER TABLE customer_payments
  DROP CONSTRAINT customer_payments_method_check,
  ADD CONSTRAINT customer_payments_method_check CHECK (method ~ '^[a-z][a-z0-9_]{0,19}$'),
  ADD COLUMN method_name text CHECK (length(method_name) BETWEEN 1 AND 40);

-- "cash+upi+…": up to 12 codes of 20 characters.
ALTER TABLE sales
  DROP CONSTRAINT sales_payment_method_check,
  ADD CONSTRAINT sales_payment_method_check CHECK (length(payment_method) <= 300);

-- +goose Down
-- Fails if a payment with a method of the shop's own has been taken since.
ALTER TABLE sales
  DROP CONSTRAINT sales_payment_method_check,
  ADD CONSTRAINT sales_payment_method_check CHECK (length(payment_method) <= 40);
ALTER TABLE customer_payments
  DROP COLUMN method_name,
  DROP CONSTRAINT customer_payments_method_check,
  ADD CONSTRAINT customer_payments_method_check CHECK (method IN ('cash','upi','card','cheque','deposit'));
ALTER TABLE sale_payments
  DROP COLUMN method_name,
  DROP CONSTRAINT sale_payments_method_check,
  ADD CONSTRAINT sale_payments_method_check
    CHECK (method IN ('cash','upi','card','credit','cheque','deposit','points','exchange','store_credit'));
DROP TABLE payment_methods;
