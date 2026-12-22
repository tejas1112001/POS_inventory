-- Shop expenses for the Profit & loss report (docs/PROFIT_LOSS_REPORT.md):
-- rent, salaries, electricity and the like. A new table, empty; nothing
-- else changes.
--
-- store_id NULL is an expense of the whole shop (it is shown only when the
-- report covers all stores). spent_on is a calendar day in the shop's time
-- zone. A deleted expense keeps its row (deleted_at) so the audit log can
-- still name it.

-- +goose Up
CREATE TABLE expenses (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  spent_on date NOT NULL,
  category text NOT NULL CHECK (length(category) BETWEEN 1 AND 60),
  amount numeric(18,4) NOT NULL CHECK (amount > 0),
  store_id bigint REFERENCES stores(id),
  note text CHECK (length(note) <= 500),
  created_by bigint REFERENCES users(id),
  updated_by bigint REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE INDEX expenses_spent_idx ON expenses (spent_on DESC) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE expenses;
