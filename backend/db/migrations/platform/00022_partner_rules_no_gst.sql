-- Subscription prices do not include GST (owner, 2026-12-15: MintoBill has
-- no GST registration), so commissions are worked out on the full payment.
-- This corrects the launch rule from 00018 and any rule made with its old
-- default. Commissions already made keep their own copy of the terms.

-- +goose Up
ALTER TABLE platform.partner_commission_rules ALTER COLUMN gst_bp SET DEFAULT 0;
UPDATE platform.partner_commission_rules SET gst_bp = 0, updated_at = now() WHERE gst_bp > 0;

-- +goose Down
-- The rules' old rates are not kept: only the column default goes back.
ALTER TABLE platform.partner_commission_rules ALTER COLUMN gst_bp SET DEFAULT 1800;
