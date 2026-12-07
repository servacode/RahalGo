-- ══════════════════════════════════════════════════════════════════════
-- أجرة التوصيل حسب منطقة التغطية، و«صاروا طلبين» (قرار المالك 2026-12-06)
-- ══════════════════════════════════════════════════════════════════════
--
-- منطقة قريبة 150 وبعيدة 200 (بالليرة الجديدة)، وطلب من متجرين يزيد رسم المصدر الإضافي.
-- المفتاح delivery.zone_fees_enabled (افتراضه مطفي) يقرّر؛ مطفي = الأجرة متل اليوم بالضبط.
--
-- zone_fee عمود جديد لا القديم delivery_fee: القديم فيه أرقام قديمة ما حدا بيقراها من
-- 2026-10-04، ولو انقرا هلق كان طلع بأرقام ما حدا حطّها. صفر = ما إلها أجرة خاصة.
ALTER TABLE delivery_zones
    ADD COLUMN IF NOT EXISTS zone_fee bigint NOT NULL DEFAULT 0 CHECK (zone_fee >= 0);

-- طلب واتساب انعمل بلا موقع الزبون والمفتاح شغّال: أجرته أجرة اليوم لحد ما يوصل الموقع،
-- ووقتها بتصير أجرة المنطقة (إذا ما عدّلها المكتب بإيده).
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS zone_fee_pending boolean NOT NULL DEFAULT false;

-- «صاروا طلبين»: الزيادة المطبّقة هلق على أجرة الطلب، وصفر = طلب واحد. «رجع طلب واحد» بيطرحها.
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS split_fee bigint NOT NULL DEFAULT 0 CHECK (split_fee >= 0);

-- طلب الكابتن «صاروا طلبين» — الأجرة ما بتتغيّر لحد ما الإدارة توافق. طلب معلّق واحد لكل طلب.
CREATE TABLE IF NOT EXISTS order_split_requests (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id     uuid NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    driver_id    uuid REFERENCES users(id) ON DELETE SET NULL,
    status       text NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    -- الزيادة كما انحسبت لحظة الموافقة
    extra        bigint NOT NULL DEFAULT 0 CHECK (extra >= 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    decided_at   timestamptz,
    decided_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    note         text
);

CREATE UNIQUE INDEX IF NOT EXISTS order_split_requests_one_pending
    ON order_split_requests (order_id) WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS order_split_requests_created
    ON order_split_requests (created_at DESC);
