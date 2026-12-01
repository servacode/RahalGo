-- ══════════════════════════════════════════════════════════════════════
-- طلب سكّر الدوام قبل نهاية دوام المنصّة (قرار المالك ٢٠٢٦-١٢-٠١)
-- ══════════════════════════════════════════════════════════════════════
--
-- «السائق مايقدر يسكر دوامه بوقت الدوام لنهاية الدوام» — وإذا عنده ظرف «يرسل طلب والادارة تقبل
-- اغلاق الدوام». صفّ لكل طلب، وطلب واحد معلّق للكابتن بالأكثر.

CREATE TABLE IF NOT EXISTS driver_shift_close_requests (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason       text NOT NULL CHECK (length(btrim(reason)) BETWEEN 2 AND 500),
    status       text NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    decided_at   timestamptz,
    decided_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    note         text
);

CREATE UNIQUE INDEX IF NOT EXISTS driver_shift_close_requests_one_pending
    ON driver_shift_close_requests (driver_id) WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS driver_shift_close_requests_created
    ON driver_shift_close_requests (created_at DESC);
