-- ══════════════════════════════════════════════════════════════════════
-- سؤال العمولة عند الاستلام (قرار المالك ٢٠٢٦-١٢-٠٢) — orders/store_commission_ask.go
-- ══════════════════════════════════════════════════════════════════════
--
-- صفٌّ لكل طلب: جواب الكابتن لحظة «استلمت»، وما اقتُطع من دين المتجر، وما صُحِّح بعد التسليم.
-- ولا مال هنا — القيود تقع عند التسليم في التسوية نفسها.

CREATE TABLE IF NOT EXISTS order_store_commissions (
    order_id     uuid PRIMARY KEY REFERENCES orders(id) ON DELETE CASCADE,
    -- المتجر التابع، وفارغ: محل مو تابع إلنا
    merchant_id  uuid REFERENCES merchants(id) ON DELETE SET NULL,
    driver_id    uuid REFERENCES users(id) ON DELETE SET NULL,
    answer       text NOT NULL CHECK (answer IN ('full', 'partial', 'refused', 'forgot',
                                                 'other_yes', 'other_no', 'not_asked')),
    -- المعروض للكابتن بعملة البضاعة: العمولة، ودين المتجر المقتطع معها، وما أخذه فعلاً
    currency     text NOT NULL DEFAULT 'SYP' CHECK (currency IN ('SYP', 'USD')),
    cut          bigint NOT NULL DEFAULT 0 CHECK (cut >= 0),
    debt_cut     bigint NOT NULL DEFAULT 0 CHECK (debt_cut >= 0),
    received     bigint NOT NULL DEFAULT 0 CHECK (received >= 0),
    -- ما قُيّد عند التسليم (بالليرة): العمولة كاملة، وما تحقق منها، وما سُدَّ من دين المتجر
    booked_full     bigint,
    booked_realized bigint,
    debt_taken   bigint NOT NULL DEFAULT 0 CHECK (debt_taken >= 0),
    -- صافي تصحيحات الصندوق بعد التسليم
    box_fix      bigint NOT NULL DEFAULT 0,
    corrections  int NOT NULL DEFAULT 0,
    corrected_by uuid REFERENCES users(id) ON DELETE SET NULL,
    corrected_at timestamptz,
    correction_reason text,
    answered_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS order_store_commissions_merchant
    ON order_store_commissions (merchant_id, answered_at DESC) WHERE merchant_id IS NOT NULL;

ALTER TABLE driver_cash_entries DROP CONSTRAINT IF EXISTS driver_cash_entries_kind_check;
ALTER TABLE driver_cash_entries ADD CONSTRAINT driver_cash_entries_kind_check
    CHECK (kind IN ('order_collection', 'settlement', 'adjustment', 'commission_waived',
                    'recipient_cash_returned', 'collection_reversed', 'store_commission_fix'));

ALTER TABLE financial_obligations DROP CONSTRAINT IF EXISTS financial_obligations_cause_check;
ALTER TABLE financial_obligations ADD CONSTRAINT financial_obligations_cause_check
    CHECK (cause IN (
        'refund_merchant_earning',
        'refund_rep_commission',
        'returned_goods',
        'legacy_opening',
        'merchant_delivery_fee',
        'penalty_remainder',
        'dispute_remainder',
        'failed_order_driver',
        'delivery_failed_recipient',
        'refund_rep_share',
        'waived_rep_commission',
        'undelivered_order',
        'order_edit',
        'whatsapp_order_commission',
        'store_commission_unpaid'));
