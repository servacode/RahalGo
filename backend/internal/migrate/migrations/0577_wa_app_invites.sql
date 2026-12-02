-- ══════════════════════════════════════════════════════════════════════
-- دعوة تطبيق رحّال غو لزبون الواتساب غير المسجّل (قرار المالك ٢٠٢٦-١٢-٠٢)
-- ══════════════════════════════════════════════════════════════════════
--
-- بعد تسليم طلب واتساب لرقمٍ ما عنده حساب: رسالةٌ برابط غوغل بلاي **مرّة وحدة لكلّ رقم**.

CREATE TABLE IF NOT EXISTS wa_app_invites (
    phone      text PRIMARY KEY,
    order_id   uuid REFERENCES orders(id) ON DELETE SET NULL,
    sent_at    timestamptz NOT NULL DEFAULT now()
);
